package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/event"
	"github.com/streambinder/vigor/llm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/llm/rag"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/util"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	recentTrainingDays       = 14
	recentTrainingMaxResults = 5
	// anchorTrainingMaxResults is the long anchor window
	// (cycle 079): the last 24 completed sessions with no age
	// limit, for anchor, rating, and avoid extraction only.
	anchorTrainingMaxResults = 24
	maxGenerationRetries     = 2
)

// generationLoopBackBudget bounds the wall clock a generation may
// spend before it stops looping back for a correction attempt:
// past the budget the best judged attempt is served with its
// residual recorded, as at the retry cap. One attempt with an
// LLM-backed decision model measures about 100 s (64-72 s of
// decision calls plus 36-51 s of reasoning calls), so 150 s
// admits one loop-back after a typical first attempt and cuts
// the third attempt that used to stretch a generation to about
// four minutes. The first attempt always runs to completion,
// however slow: the budget only gates starting another attempt,
// and only when a judged attempt exists to serve. It is a
// constant, not configuration: the value follows the measured
// attempt latency, and a deployment knob would drift from it.
const generationLoopBackBudget = 150 * time.Second

// loopBackBudget is the budget the generation loop reads; tests
// shrink it to exercise the over-budget serve without waiting.
var loopBackBudget = generationLoopBackBudget

const maxPromptLength = 1000

var (
	ErrTrainingNotFound         = errors.New("training not found")
	ErrUserNotFound             = errors.New("user not found")
	ErrAccessDenied             = errors.New("access denied")
	ErrCannotAddSelf            = errors.New("cannot add yourself as partner")
	ErrPartnerExists            = errors.New("partner already added")
	ErrInvalidGym               = errors.New("gym not found")
	ErrDurationRequired         = errors.New("duration is required")
	ErrDurationOutOfRange       = errors.New("duration must be between 10 and 180 minutes")
	ErrPromptTooLong            = errors.New("prompt exceeds maximum length")
	ErrMalformedTraining        = errors.New("malformed generated training")
	ErrGenerationCancelled      = errors.New("generation cancelled")
	ErrTrainingNotCompleted     = errors.New("training not completed")
	ErrInvalidActivityActuals   = errors.New("invalid activity actuals")
	ErrCritiqueRequired         = errors.New("critique is required")
	ErrTrainingAlreadyCompleted = errors.New("training already completed")
	ErrFetchResource            = errors.New("could not fetch linked resource")
	ErrInvalidMuscleFeedback    = model.ErrInvalidMuscleFeedback
	ErrInvalidExerciseType      = errors.New("unknown training type")
	ErrInvalidExerciseFlag      = errors.New("unknown training flag")
)

// TypeUnavailableError reports a requested training Type with no
// servable exercise for the user's equipment, listing the Types
// that are available instead. The handler maps it to a 400 carrying
// the message, so the client can offer the available Types.
type TypeUnavailableError struct {
	Requested string
	Available []string
}

func (e *TypeUnavailableError) Error() string {
	return fmt.Sprintf("training type %q has no exercise for this equipment; available types: %s", e.Requested, strings.Join(e.Available, ", "))
}

// FlagUnavailableError reports declared training Flags with no
// servable exercise for the requested Type and equipment,
// listing the Types that are available instead. The handler maps
// it to a 400 carrying the message, like the Type error. Derived
// flags never raise it: an unservable derived flag drops instead
// (cycle 068), because an inference must not make generation
// impossible.
type FlagUnavailableError struct {
	Requested []string
	Type      string
	Available []string
}

func (e *FlagUnavailableError) Error() string {
	return fmt.Sprintf("training flags %q have no exercise for this type and equipment; available types: %s", strings.Join(e.Requested, ", "), strings.Join(e.Available, ", "))
}

// PoolEmptyError reports a work pool with no trainable exercise
// after every typed pre-check passed (cycle 073): the declared
// combination retrieves zero exercises under the primary-muscle,
// recency, and difficulty filters the pre-checks do not count.
// Binding names each dimension whose single relaxation would
// serve exercises, with its count, and MinPool is the servable
// minimum a relaxation must reach to fill the session shape,
// so the client can offer a correction that actually serves.
// An empty Binding means no single relaxation serves any, or
// an explicit program resolved to no exercise. The handler
// maps it to a 400 carrying the message, like the type and
// flag errors. An internal or derived binding dimension whose
// relaxation reaches the minimum never raises it: it drops and
// retrieval runs again, because an inference must not make
// generation impossible (cycle 068); below the minimum it
// raises it like a declared dimension, because dropping into a
// pool that cannot fill the shape only moves the failure into
// generation.
type PoolEmptyError struct {
	Binding     []rag.PoolRelaxation
	MinPool     int
	Methodology string
	Type        string
	Flags       []string
	Muscles     []string
}

func (e *PoolEmptyError) Error() string {
	if len(e.Binding) == 0 {
		return "no trainable exercise in the exercise pool for this combination; no single relaxation serves any"
	}
	parts := make([]string, 0, len(e.Binding))
	for _, relaxation := range e.Binding {
		parts = append(parts, fmt.Sprintf("relaxing %s serves %d", relaxation.Dimension, relaxation.Count))
	}
	msg := "no trainable exercise in the exercise pool for this combination; " + strings.Join(parts, ", ")
	if e.MinPool > 0 {
		msg += fmt.Sprintf("; servable minimum %d", e.MinPool)
	}
	return msg
}

// poolDropState is the retrieval filter state one pool-empty
// diagnosis can relax from inside the service (cycle 073):
// the recency exclusion and the dimensions derivation filled.
// Declared dimensions are not droppable here; they return the
// typed error for the caller to correct.
type poolDropState struct {
	exclusions         []string
	muscles            []string
	flags              []string
	exerciseType       string
	methodology        string
	methodologyData    *model.Methodology
	derivedMuscles     bool
	derivedFlags       bool
	derivedType        bool
	derivedMethodology bool
}

// drop relaxes the first internal or derived binding dimension,
// in diagnosis order, whose measured count reaches the
// servable minimum, and reports the dimension and its count.
// A relaxation below the minimum never drops.
func (s *poolDropState) drop(binding []rag.PoolRelaxation, minPool int) (string, int) {
	for _, relaxation := range binding {
		if relaxation.Count < minPool {
			continue
		}
		switch {
		case relaxation.Dimension == "recency" && len(s.exclusions) > 0:
			s.exclusions = nil
		case relaxation.Dimension == "muscles" && s.derivedMuscles:
			s.muscles = nil
			s.derivedMuscles = false
		case relaxation.Dimension == "flags" && s.derivedFlags:
			s.flags = nil
			s.derivedFlags = false
		case relaxation.Dimension == "type" && s.derivedType:
			s.exerciseType = ""
			s.derivedType = false
		case relaxation.Dimension == "methodology" && s.derivedMethodology:
			s.methodology = ""
			s.methodologyData = nil
			s.derivedMethodology = false
		default:
			continue
		}
		return relaxation.Dimension, relaxation.Count
	}
	return "", 0
}

// poolTables is every lookup the generation derives from the
// retrieved pools: validation IDs, weighted stations, modes,
// modifier validity, served-muscle labels, and the judge
// catalog view. One builder serves the first retrieval and
// the bounded re-retrieval after a derived servable-pool drop
// (cycle 077), so no table keeps judging the pool a drop
// replaced.
type poolTables struct {
	validExerciseIDs    map[string]string
	weightedExerciseIDs map[string]bool
	exerciseModes       map[string]string
	validModifierIDs    map[string]bool
	weightedModifierIDs map[string]bool
	exerciseMuscles     map[string][]string
	judgeAvailable      []string
	judgeExercises      map[string]model.Exercise
}

func buildPoolTables(work, warmup, cooldown, elementCatalog, pinned []model.Exercise, modifiers []model.Modifier) poolTables {
	allExerciseIDs := make([]string, 0, len(work)+len(warmup)+len(cooldown))
	tables := poolTables{
		weightedExerciseIDs: make(map[string]bool),
		exerciseModes:       make(map[string]string),
		validModifierIDs:    make(map[string]bool, len(modifiers)+1),
		weightedModifierIDs: make(map[string]bool),
		exerciseMuscles:     make(map[string][]string, len(work)),
		judgeAvailable:      make([]string, 0, len(work)),
		judgeExercises:      make(map[string]model.Exercise),
	}
	for _, e := range work {
		allExerciseIDs = append(allExerciseIDs, e.ID)
		tables.exerciseModes[e.ID] = e.Mode
		if e.Loadable {
			tables.weightedExerciseIDs[e.ID] = true
		}
		tables.judgeAvailable = append(tables.judgeAvailable, e.Name)
	}
	for _, e := range warmup {
		allExerciseIDs = append(allExerciseIDs, e.ID)
		tables.exerciseModes[e.ID] = e.Mode
	}
	for _, e := range cooldown {
		allExerciseIDs = append(allExerciseIDs, e.ID)
		tables.exerciseModes[e.ID] = e.Mode
	}
	tables.validExerciseIDs = util.CanonicalExerciseIDs(allExerciseIDs)
	for _, m := range modifiers {
		tables.validModifierIDs[m.ID] = true
		if m.IsWeighted {
			tables.weightedModifierIDs[m.ID] = true
		}
	}
	tables.validModifierIDs[WeightModifier] = true
	tables.weightedModifierIDs[WeightModifier] = true
	// every pool a served work exercise can come from, so the
	// impacted-muscle labels equal the union of the served
	// exercises' catalogued muscles (cycle 041); an opener or
	// pin served from the element catalog still declares its
	// mode, so validation and opener restore read it (cycle
	// 069)
	for _, pool := range [][]model.Exercise{work, elementCatalog, pinned} {
		for _, ex := range pool {
			tables.exerciseMuscles[ex.ID] = ex.Muscles
			if _, known := tables.exerciseModes[ex.ID]; !known {
				tables.exerciseModes[ex.ID] = ex.Mode
			}
			// a pin kept despite missing equipment serves
			// from the element catalog (cycle 083): it is a
			// valid served exercise, loadable included, or
			// validation rejects the session it asked for.
			allExerciseIDs = append(allExerciseIDs, ex.ID)
			if ex.Loadable {
				tables.weightedExerciseIDs[ex.ID] = true
			}
		}
	}
	tables.validExerciseIDs = util.CanonicalExerciseIDs(allExerciseIDs)
	for _, pool := range [][]model.Exercise{work, warmup, cooldown, elementCatalog, pinned} {
		for _, ex := range pool {
			tables.judgeExercises[ex.ID] = ex
		}
	}
	return tables
}

// servableDropDimension picks the derived dimension a
// servable-pool-empty diagnosis drops inside the service
// (cycle 077): the first derived dimension in declared order
// whose measured relaxation reaches the servable minimum.
// A declared dimension, and a derived one below the minimum,
// never drops here; the typed error returns for the caller to
// correct, as in cycle 073.
func servableDropDimension(empty *llm.ServablePoolEmptyError, derived map[string]bool) (string, int) {
	counts := make(map[string]int, len(empty.Binding))
	for _, relaxation := range empty.Binding {
		if relaxation.Count > counts[relaxation.Dimension] {
			counts[relaxation.Dimension] = relaxation.Count
		}
	}
	for _, dimension := range []string{"muscles", "flags", "type", "methodology"} {
		if derived[dimension] && counts[dimension] >= empty.MinPool && counts[dimension] > 0 {
			return dimension, counts[dimension]
		}
	}
	return "", 0
}

// poolDimensionLists names the retrieval dimensions that
// narrowed the pool and the derived subset, the provenance
// the servable-pool diagnosis reads (cycle 077).
func poolDimensionLists(muscles, flags []string, exerciseType, methodology string, derivedMuscles, derivedFlags, derivedType, derivedMethodology bool) (present, derived []string) {
	present = []string{}
	derived = []string{}
	for _, entry := range []struct {
		dimension string
		set       bool
		derived   bool
	}{
		{"muscles", len(muscles) > 0, derivedMuscles},
		{"flags", len(flags) > 0, derivedFlags},
		{"type", exerciseType != "", derivedType},
		{"methodology", methodology != "", derivedMethodology},
	} {
		if entry.set {
			present = append(present, entry.dimension)
			if entry.derived {
				derived = append(derived, entry.dimension)
			}
		}
	}
	return present, derived
}

// dropDerived clears one derived dimension from the filter
// state and from the derivation that filled it, so neither
// retrieval nor the DAG elements re-claim it (cycle 077).
func (s *poolDropState) dropDerived(dimension string, derivation *promptDerivation) {
	switch dimension {
	case "muscles":
		s.muscles, s.derivedMuscles = nil, false
		if derivation != nil {
			derivation.derived.Muscles = nil
		}
	case "flags":
		s.flags, s.derivedFlags = nil, false
		if derivation != nil {
			derivation.derived.Flags = nil
		}
	case "type":
		s.exerciseType, s.derivedType = "", false
		if derivation != nil {
			derivation.derived.Type = ""
		}
	case "methodology":
		s.methodology, s.methodologyData, s.derivedMethodology = "", nil, false
		if derivation != nil {
			derivation.derived.Methodology = ""
		}
	}
}

// poolEmptyFromServable converts the harness servable-pool
// diagnosis into the service typed error the handler and the
// lifecycle adapter already read (cycle 077): same binding
// dimensions, same counts, same servable minimum.
func poolEmptyFromServable(empty *llm.ServablePoolEmptyError, methodology, exerciseType string, flags, muscles []string) *PoolEmptyError {
	binding := make([]rag.PoolRelaxation, 0, len(empty.Binding))
	for _, relaxation := range empty.Binding {
		binding = append(binding, rag.PoolRelaxation{
			Dimension: relaxation.Dimension, Count: relaxation.Count,
		})
	}
	return &PoolEmptyError{
		Binding: binding, MinPool: empty.MinPool,
		Methodology: methodology, Type: exerciseType,
		Flags: flags, Muscles: muscles,
	}
}

// sanitizeSummaryAfterDrop re-sanitizes the derived summary
// against the dimensions still standing after a derived drop
// and rebuilds the retrieval prompt, so copy never claims the
// dropped dimension (cycle 077). Without a derivation the
// prompt stands.
func sanitizeSummaryAfterDrop(derivation *promptDerivation, goals, muscles, equipment []string, methodology, exerciseType string, flags, articles []string, originalPrompt, prompt string) string {
	if derivation == nil {
		return prompt
	}
	derivation.derived.Summary = llm.SanitizeDerivedSummary(
		derivation.derived.Summary, llm.DeclaredParams{
			Goals: goals, Muscles: muscles, Equipment: equipment,
			Methodology: methodology, Type: exerciseType, Flags: flags,
		})
	return promptRetrievalQuery(derivation.derived.Summary, articles, originalPrompt)
}

// refreshRequestAfterDrop points the DAG request at the
// re-retrieved pool and the dimensions still standing after a
// derived drop, with a fresh resume: the precompute read the
// replaced pool, so no node result carries over (cycle 077).
func refreshRequestAfterDrop(req *llm.TrainingGenerationRequest, work []model.Exercise, modifiers []model.Modifier, methodologyData *model.Methodology, muscles, flags []string, exerciseType, prompt string, present, derived []string) {
	req.WorkExercises = work
	req.Modifiers = modifiers
	req.Methodology = methodologyData
	req.Muscles = muscles
	req.Type = exerciseType
	req.Flags = flags
	req.UserPrompt = prompt
	req.PoolDimensions = present
	req.DerivedPoolDimensions = derived
	req.Resume = &llm.TrainingDAGResume{}
}

// servableDropPlan is one derived drop ready to apply: the
// dimension, its measured servable count, the filter state
// with the dimension cleared, and the rebuilt retrieval
// prompt.
type servableDropPlan struct {
	dimension string
	count     int
	state     poolDropState
	prompt    string
}

// planServableDrop decides the derived drop a servable-pool
// diagnosis allows (cycle 077): false when no derived
// dimension reaches the minimum or the drop bound is spent,
// so the typed error returns instead. A planned drop clears
// the dimension from the state and the derivation and
// re-sanitizes the summary in the same step, so the loop
// applies one consistent correction.
func planServableDrop(empty *llm.ServablePoolEmptyError, state poolDropState, derivation *promptDerivation, goals, equipment, articles []string, originalPrompt, prompt string, drops int) (servableDropPlan, bool) {
	dimension, count := servableDropDimension(empty, map[string]bool{
		"muscles": state.derivedMuscles, "flags": state.derivedFlags,
		"type": state.derivedType, "methodology": state.derivedMethodology,
	})
	if dimension == "" || drops >= 4 {
		return servableDropPlan{}, false
	}
	state.dropDerived(dimension, derivation)
	prompt = sanitizeSummaryAfterDrop(derivation, goals, state.muscles, equipment,
		state.methodology, state.exerciseType, state.flags, articles, originalPrompt, prompt)
	return servableDropPlan{dimension: dimension, count: count, state: state, prompt: prompt}, true
}

// refreshPoolDerived rebuilds every pool-derived view on a
// re-retrieved pool (cycle 077): applicable modifiers, the
// LLM modifier list, and the validation and judge tables.
func refreshPoolDerived(work, warmup, cooldown, elementCatalog, pinned []model.Exercise, allModifiers []model.Modifier) (poolTables, []model.Modifier, []model.Modifier) {
	modifiers := filterApplicableModifiers(allModifiers, work)
	tables := buildPoolTables(work, warmup, cooldown, elementCatalog, pinned, modifiers)
	return tables, modifiers, stripWeightModifier(modifiers)
}

// servableRetryState is the generation state one applied
// derived drop hands back to the loop: the re-retrieved pool
// and every view derived from it.
type servableRetryState struct {
	work      []model.Exercise
	tables    poolTables
	modifiers []model.Modifier
	llm       []model.Modifier
	present   []string
	derived   []string
}

// runServableDrop applies one planned derived drop (cycle
// 077): retrieval runs again under the dimensions still
// standing, element exercises re-inject, the pool-derived
// views refresh, and the DAG request points at the new pool.
// A re-retrieval that empties the retrieved pool itself
// returns the cycle 073 typed diagnosis of the new
// combination instead of a retry state.
func runServableDrop(plan servableDropPlan, retrieve func() ([]model.Exercise, error), diagnose func() ([]rag.PoolRelaxation, error), elementCatalog, warmup, cooldown, pinned, favorites []model.Exercise, equipmentIDs []string, allModifiers []model.Modifier, req *llm.TrainingGenerationRequest, minPool int) (servableRetryState, *PoolEmptyError, error) {
	work, err := retrieve()
	if err != nil {
		return servableRetryState{}, nil, err
	}
	if !trainablePool(work) {
		binding, diagErr := diagnose()
		if diagErr != nil {
			return servableRetryState{}, nil, diagErr
		}
		return servableRetryState{}, &PoolEmptyError{
			Binding: binding, MinPool: minPool,
			Methodology: plan.state.methodology, Type: plan.state.exerciseType,
			Flags: plan.state.flags, Muscles: plan.state.muscles,
		}, nil
	}
	work = injectElementExercises(work, elementCatalog, equipmentIDs)
	// servable favorites re-join the re-retrieved pool under
	// the dimensions still standing (cycle 084).
	work = injectFavoriteExercises(work, favorites, equipmentIDs,
		plan.state.exerciseType, plan.state.flags)
	tables, modifiers, llmModifiers := refreshPoolDerived(work, warmup, cooldown, elementCatalog, pinned, allModifiers)
	present, derived := poolDimensionLists(plan.state.muscles, plan.state.flags,
		plan.state.exerciseType, plan.state.methodology,
		plan.state.derivedMuscles, plan.state.derivedFlags,
		plan.state.derivedType, plan.state.derivedMethodology)
	refreshRequestAfterDrop(req, work, llmModifiers, plan.state.methodologyData,
		plan.state.muscles, plan.state.flags, plan.state.exerciseType, plan.prompt, present, derived)
	return servableRetryState{
		work: work, tables: tables, modifiers: modifiers,
		llm: llmModifiers, present: present, derived: derived,
	}, nil, nil
}

// servableDropDecision is the whole correction choice for a
// servable-pool-empty diagnosis (cycle 077): a planned derived
// drop when one reaches the minimum inside the bound, or the
// typed pool-empty error for the caller and the lifecycle
// re-plan. Exactly one of the two results stands.
func servableDropDecision(empty *llm.ServablePoolEmptyError, state poolDropState, derivation *promptDerivation, goals, equipment, articles []string, originalPrompt, prompt string, drops int) (servableDropPlan, *PoolEmptyError) {
	plan, planned := planServableDrop(empty, state, derivation, goals, equipment, articles, originalPrompt, prompt, drops)
	if planned {
		return plan, nil
	}
	return servableDropPlan{}, poolEmptyFromServable(empty, state.methodology, state.exerciseType, state.flags, state.muscles)
}

// poolCandidatesFunc is the catalog candidate source the
// servable-pool diagnosis counts retrieval relaxations
// through (cycle 077). It reads the live filter state through
// pointers, so a bounded re-retrieval after a derived drop
// diagnoses against the dimensions still standing.
func poolCandidatesFunc(equipmentIDs []string, methodologyData **model.Methodology, exerciseType *string, flags, muscles, recencyExclusions *[]string, proficiencies map[string]float64, proficiencyMargin float64) func(string) ([]model.Exercise, error) {
	return func(dimension string) ([]model.Exercise, error) {
		var work model.MethodologyWork
		if *methodologyData != nil {
			work = (*methodologyData).GetWork()
		}
		return rag.PoolCandidates(rag.PoolFilters{
			Equipment: equipmentIDs, Work: work, Type: *exerciseType,
			Flags: *flags, Muscles: *muscles, ExcludeIDs: *recencyExclusions,
			Proficiencies: proficiencies, ProficiencyMargin: proficiencyMargin,
		}, dimension)
	}
}

// values reads the filter state back into the generation
// variables after a planned drop applies (cycle 077).
func (s poolDropState) values() (muscles, flags []string, exerciseType, methodology string, methodologyData *model.Methodology, derivedMuscles, derivedFlags, derivedType, derivedMethodology bool) {
	return s.muscles, s.flags, s.exerciseType, s.methodology, s.methodologyData,
		s.derivedMuscles, s.derivedFlags, s.derivedType, s.derivedMethodology
}

// trainablePool reports whether the retrieved pool carries at
// least one exercise with a muscle, the targeting node's
// precondition.
func trainablePool(exercises []model.Exercise) bool {
	for _, exercise := range exercises {
		if len(exercise.Muscles) > 0 {
			return true
		}
	}
	return false
}

// promptDerivation holds the result of deriving the tuning parameters of a
// prompted request upfront, along with the catalogs the DAG needs to apply
// and reference the derivation.
type promptDerivation struct {
	derived        pipeline.DerivedParams
	step           model.ModelStep
	candidates     []llm.MovementCandidate
	allGoals       []model.Goal
	validMuscles   []string
	validEquipment []string
	validTypes     []model.ExerciseType
	validFlags     []model.ExerciseFlag
	knowledge      llm.NodeKnowledge
	tracker        *llm.KnowledgeTracker
}

// derivePromptParams runs the DAG derive params node before pool retrieval,
// so the derivation drives the exercise search rather than following it.
func derivePromptParams(ctx context.Context, promptText, gymPrompt string, articles []string, declared llm.DeclaredParams, onProgress llm.DAGProgressFunc) (*promptDerivation, error) {
	methodologies, err := rag.RetrieveAllMethodologies()
	if err != nil {
		return nil, err
	}
	var allGoals []model.Goal
	if err := database.Knowledge.Find(&allGoals).Error; err != nil {
		return nil, err
	}
	var allMuscles []model.Muscle
	if err := database.Knowledge.Find(&allMuscles).Error; err != nil {
		return nil, err
	}
	var allEquipment []model.Equipment
	if err := database.Knowledge.Find(&allEquipment).Error; err != nil {
		return nil, err
	}
	var allTypes []model.ExerciseType
	if err := database.Knowledge.Find(&allTypes).Error; err != nil {
		return nil, err
	}
	var allFlags []model.ExerciseFlag
	if err := database.Knowledge.Find(&allFlags).Error; err != nil {
		return nil, err
	}
	movementCandidates, err := loadMovementCandidates()
	if err != nil {
		return nil, err
	}

	knowledge, err := loadNodeKnowledge(nil, nil, promptText+" "+gymPrompt)
	if err != nil {
		return nil, err
	}
	derivation := &promptDerivation{
		knowledge:      knowledge,
		tracker:        llm.NewKnowledgeTracker(),
		candidates:     movementCandidates,
		allGoals:       allGoals,
		validMuscles:   make([]string, len(allMuscles)),
		validEquipment: make([]string, len(allEquipment)),
		validTypes:     allTypes,
		validFlags:     allFlags,
	}
	for i, m := range allMuscles {
		derivation.validMuscles[i] = m.ID
	}
	for i, e := range allEquipment {
		derivation.validEquipment[i] = e.ID
	}

	derivation.derived, derivation.step, err = llm.DeriveFreeTextParams(ctx, llm.DeriveRequest{
		Declared:           declared,
		FreeText:           promptText,
		GymPrompt:          gymPrompt,
		Articles:           articles,
		Methodologies:      methodologies,
		AllGoals:           allGoals,
		ValidMuscles:       derivation.validMuscles,
		ValidEquipment:     derivation.validEquipment,
		ValidTypes:         derivation.validTypes,
		ValidFlags:         derivation.validFlags,
		MovementCandidates: movementCandidates,
		Correlator:         rag.CorrelateMentions,
		Knowledge:          derivation.knowledge,
		Tracker:            derivation.tracker,
	})
	if err != nil {
		return nil, err
	}
	if onProgress != nil {
		onProgress(pipeline.ProgressEvent{Step: pipeline.StepDeriveParams})
	}
	return derivation, nil
}

// loadMovementCandidates loads the catalog movements an explicit
// program can pin: canonical name plus aliases, from the knowledge
// data. Explicit-element correlation reads the alias embedding
// rows directly and needs no vocabulary load.
func loadMovementCandidates() ([]llm.MovementCandidate, error) {
	var allExercises []model.Exercise
	if err := database.Knowledge.Select("name", "aliases").Find(&allExercises).Error; err != nil {
		return nil, err
	}
	candidates := make([]llm.MovementCandidate, len(allExercises))
	for i, ex := range allExercises {
		candidates[i] = llm.MovementCandidateFor(ex)
	}
	return candidates, nil
}

// composeStickyPrompt joins the stored default prompt and
// today's custom prompt into the request text the derivation
// reads: the sticky part first, the custom part after it, the
// same composition the modal pre-fill produced when the user
// typed the request after the stored text. Either part alone
// stands as itself.
func composeStickyPrompt(sticky, custom string) string {
	sticky = strings.TrimSpace(sticky)
	custom = strings.TrimSpace(custom)
	switch {
	case sticky == "":
		return custom
	case custom == "":
		return sticky
	default:
		return sticky + "\n\n" + custom
	}
}

// promptRetrievalQuery builds the exercise pool retrieval text for a prompted
// request: the derived program schema plus the distilled text of any linked
// articles, with the user's own prompt keeping retrieval weight.
func promptRetrievalQuery(summary string, articles []string, prompt string) string {
	var parts []string
	if summary != "" {
		parts = append(parts, summary)
	}
	parts = append(parts, articles...)
	if prompt != "" {
		parts = append(parts, prompt)
	}
	return strings.Join(parts, "\n\n")
}

// injectElementExercises joins the catalog exercises behind matched
// explicit elements to the work pool when the equipment can serve
// them, so the soft pin has something to pin. An exercise the
// equipment cannot serve stays out; it remains in the element
// catalog the DAG receives, so the hard floor records the equipment
// reason and substitutes same-muscle work. An empty equipment list
// serves everything, mirroring the retrieval filter. A loaded
// mobility pin joins the pool (cycle 049): the user asked for it
// by name. An unloaded mobility pin stays out and substitutes.
func injectElementExercises(pool, catalog []model.Exercise, equipmentIDs []string) []model.Exercise {
	inPool := make(map[string]bool, len(pool))
	for _, ex := range pool {
		inPool[ex.ID] = true
	}
	servable := make(map[string]bool, len(equipmentIDs))
	for _, id := range equipmentIDs {
		servable[id] = true
	}
	for _, ex := range catalog {
		if inPool[ex.ID] || (ex.IsMobility && !ex.Loadable) {
			continue
		}
		equipmentOK := true
		for _, eq := range ex.Equipment {
			if len(equipmentIDs) > 0 && !servable[eq] {
				equipmentOK = false
			}
		}
		if equipmentOK {
			pool = append(pool, ex)
			inPool[ex.ID] = true
		}
	}
	return pool
}

// injectFavoriteExercises joins the servable profile favorites
// to the work pool (cycle 084): a favorite the retrieval
// similarity, quota, or proficiency filters dropped still
// reaches selection when the session can serve it. Servable
// here is equipment subset (an empty list is unrestricted,
// mirroring retrieval), Type match when one stands (an auto
// Type filters later at pick-type), and every requested flag
// carried. Contraindications, avoid, rest, methodology
// admission, and the prompt subset filter downstream in the
// servable pool and the candidate filter, so a favorite those
// hard rules bar is never forced. Injection is presence, not
// survival: no quota pins a favorite into the session.
func injectFavoriteExercises(pool, favorites []model.Exercise, equipmentIDs []string, exerciseType string, flags []string) []model.Exercise {
	inPool := make(map[string]bool, len(pool))
	for i := range pool {
		inPool[pool[i].ID] = true
	}
	servable := make(map[string]bool, len(equipmentIDs))
	for _, id := range equipmentIDs {
		servable[id] = true
	}
	for _, ex := range favorites {
		if inPool[ex.ID] {
			for i := range pool {
				if pool[i].ID == ex.ID {
					pool[i].Favorite = true
				}
			}
			continue
		}
		if exerciseType != "" && ex.Type != exerciseType {
			continue
		}
		ok := true
		for _, eq := range ex.Equipment {
			if len(equipmentIDs) > 0 && !servable[eq] {
				ok = false
			}
		}
		carried := make(map[string]bool, len(ex.Flags))
		for _, flag := range ex.Flags {
			carried[flag] = true
		}
		for _, flag := range flags {
			if !carried[flag] {
				ok = false
			}
		}
		if ok {
			ex.Favorite = true
			pool = append(pool, ex)
			inPool[ex.ID] = true
		}
	}
	return pool
}

// validateExerciseType rejects an unknown training Type. Only the
// empty string means no preference.
func validateExerciseType(exerciseType string) error {
	if exerciseType == "" {
		return nil
	}
	var count int64
	if err := database.Knowledge.Model(&model.ExerciseType{}).Where("id = ?", exerciseType).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return ErrInvalidExerciseType
	}
	return nil
}

// validateExerciseFlags rejects unknown training Flags. Duplicates
// are harmless and collapse before the check.
func validateExerciseFlags(flags []string) error {
	if len(flags) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(flags))
	unique := make([]string, 0, len(flags))
	for _, flag := range flags {
		if !seen[flag] {
			seen[flag] = true
			unique = append(unique, flag)
		}
	}
	var count int64
	if err := database.Knowledge.Model(&model.ExerciseFlag{}).Where("id IN ?", unique).Count(&count).Error; err != nil {
		return err
	}
	if count != int64(len(unique)) {
		return ErrInvalidExerciseFlag
	}
	return nil
}

// applyEffectiveBlockShape folds the recorded effective
// block shape into the service gate extraction (cycle 071):
// the recorded activities and repeats ranges and the scaler
// maximum replace the declared extraction, then the prompt
// repeats cap narrows them (cycle 052), so a user cap still
// wins over the widened effective maximum. The service
// cannot recompute the servable pool (the avoid list, rested
// primaries, and exclusions are generation-internal), so the
// record is the parity mechanism. No record, and an explicit
// program, leave the declared extraction standing; the cap
// narrowing is the one the declared ranges always took.
func applyEffectiveBlockShape(
	record *pipeline.BlockShapeRecord,
	explicitProgram bool,
	activitiesPerBlock, blockRepeats model.CountRange,
	maxBlockRepeats, repeatsCap int,
) (model.CountRange, model.CountRange, int) {
	if !explicitProgram && record != nil && record.ActivitiesMax > 0 {
		activitiesPerBlock = model.CountRange{Min: record.ActivitiesMin, Max: record.ActivitiesMax}
		if record.RepeatsMax > 0 {
			blockRepeats = model.CountRange{Min: record.RepeatsMin, Max: record.RepeatsMax}
			maxBlockRepeats = record.RepeatsMax
		}
	}
	if repeatsCap > 0 && !explicitProgram {
		if maxBlockRepeats == 0 || repeatsCap < maxBlockRepeats {
			maxBlockRepeats = repeatsCap
		}
		if blockRepeats.Max == 0 || repeatsCap < blockRepeats.Max {
			blockRepeats.Max = repeatsCap
		}
		if blockRepeats.Min > repeatsCap {
			blockRepeats.Min = repeatsCap
		}
	}
	return activitiesPerBlock, blockRepeats, maxBlockRepeats
}

func GenerateTraining(ctx context.Context, userID uuid.UUID, duration int, equipment []string, gymID, prompt string, partners []string, skipWarmupCooldown bool, methodology string, goals []string, muscles []string, stillSoreMuscles []string, exerciseType string, flags []string, disableGymPrompt bool, disableDefaultPrompt bool, request []byte, loc *time.Location, onProgress llm.DAGProgressFunc) (*model.Training, error) {
	// declared provenance (cycle 041): what the user set in the
	// form, captured before derivation fills the gaps, so the
	// copy never narrates a derived choice as preselected.
	declaredMethodology, declaredType := methodology, exerciseType
	declaredMuscles := append([]string{}, muscles...)
	// the loop-back budget clock starts with the request, so the
	// derivation and retrieval time counts against it too: the
	// budget bounds the wait the user perceives, not one phase.
	generationStart := time.Now()
	// the still-sore declaration (cycle 025) validates before any
	// expensive work: an unknown muscle group is a client error.
	// It is feedback, not a tuning parameter.
	stillSore, err := model.NormalizeMuscleList(stillSoreMuscles)
	if err != nil {
		return nil, err
	}

	// a non-empty prompt runs through the analyzer, which fills only the
	// tuning parameters the user left unset; explicit choices stay
	// authoritative
	analyze := strings.TrimSpace(prompt) != ""

	// the selected gym loads before derivation: its stored prompt
	// composes server-side after the request part (cycle 022,
	// Q-001), ranked below it. The per-generation opt-out (Q-004)
	// suppresses the gym part; partner generation composes the
	// owner's gym prompt once.
	var gym *model.Gym
	if gymID != "" {
		gymUUID, err := uuid.Parse(gymID)
		if err != nil {
			return nil, err
		}
		if err := database.DB.First(&gym, "id = ? AND user_id = ?", gymUUID, userID).Error; err != nil {
			return nil, ErrInvalidGym
		}
	}
	gymPrompt := ""
	if gym != nil && !disableGymPrompt {
		gymPrompt = strings.TrimSpace(gym.Prompt)
	}
	if gymPrompt != "" {
		analyze = true
	}

	// the stored default prompt (the sticky prompt) composes
	// server-side into the request part, ahead of today's custom
	// prompt, at the rank it always held inside the request text.
	// The modal check opts out per generation, like the gym
	// prompt check; partner generation composes the owner's
	// sticky prompt once.
	var requestorProfile model.Profile
	if err := database.DB.First(&requestorProfile, "user_id = ?", userID).Error; err != nil {
		return nil, ErrUserNotFound
	}
	stickyPrompt := ""
	if !disableDefaultPrompt {
		stickyPrompt = strings.TrimSpace(requestorProfile.Prompt)
	}
	if stickyPrompt != "" {
		analyze = true
	}

	if duration <= 0 {
		return nil, ErrDurationRequired
	}
	if duration < 10 || duration > 180 {
		return nil, ErrDurationOutOfRange
	}
	if len(prompt) > maxPromptLength {
		return nil, ErrPromptTooLong
	}

	// an unknown Type or Flag is a client error, rejected before any
	// expensive work (article fetch, LLM derivation, retrieval).
	if err := validateExerciseType(exerciseType); err != nil {
		return nil, err
	}
	if err := validateExerciseFlags(flags); err != nil {
		return nil, err
	}

	// prompted requests: fetch any linked articles (hard fetch failures are
	// fatal to the request), then deduce the tuning parameters the user did
	// not set. this happens before pool retrieval so the candidate pools
	// already reflect the analyzed request: the retrieval text embeds the
	// derived schema alongside the raw prompt, and the equipment/muscle
	// filters come from the derivation where the user left gaps
	var derivation *promptDerivation
	var articles []string
	// provenance of the tuning parameters derivation may fill:
	// a derived Type or flag is the engine's inference and drops
	// when unservable; a declared one is the user's choice and
	// fails fast instead (cycle 068).
	derivedType := false
	derivedFlags := false
	derivedMuscles := false
	derivedMethodology := false
	originalPrompt := composeStickyPrompt(stickyPrompt, prompt)
	if analyze {
		for _, url := range util.ExtractURLs(originalPrompt) {
			text, err := util.FetchResource(url)
			if err != nil {
				log.Warn().Err(err).Str("url", url).Msg("prompt resource fetch failed")
				return nil, ErrFetchResource
			}
			if len(text) < util.MinArticleLength {
				log.Warn().Str("url", url).Int("length", len(text)).Msg("article extraction yielded no usable content; deriving from prompt alone")
				continue
			}
			articles = append(articles, text)
		}

		// declared fields win over the same field derived from
		// prompt text; the gym's own equipment list is declared
		// too, so a summary naming only the opener machines
		// never narrows it downstream.
		declared := llm.DeclaredParams{
			Goals: goals, Muscles: muscles, Equipment: equipment,
			Methodology: methodology, Type: exerciseType, Flags: flags,
		}
		if len(declared.Equipment) == 0 && gym != nil {
			declared.Equipment = gym.Equipment
		}
		var err error
		derivation, err = derivePromptParams(ctx, originalPrompt, gymPrompt, articles, declared, onProgress)
		if err != nil {
			return nil, err
		}
		if len(equipment) == 0 && gymID == "" && len(derivation.derived.Equipment) > 0 {
			equipment = derivation.derived.Equipment
		}
		if len(muscles) == 0 && len(derivation.derived.Muscles) > 0 {
			// subset scope (cycle 052): an exclusive ask narrows
			// retrieval to the subset, an emphasis keeps the
			// global pool so coverage has candidates.
			switch derivation.derived.Constraints.SubsetMode {
			case "exclusive":
				muscles = derivation.derived.Constraints.SubsetMuscles
			case "emphasis":
			default:
				muscles = derivation.derived.Muscles
			}
			derivedMuscles = len(muscles) > 0
		}
		// goals derive from today's request only: a gym-only
		// derivation carries no goal evidence, and the profile
		// goals below stay authoritative for it.
		if len(goals) == 0 && strings.TrimSpace(originalPrompt) != "" &&
			len(derivation.derived.Goals) > 0 {
			goals = derivation.derived.Goals
		}
		if methodology == "" && derivation.derived.Methodology != "" {
			methodology = derivation.derived.Methodology
			derivedMethodology = true
		}
		if exerciseType == "" && derivation.derived.Type != "" {
			exerciseType = derivation.derived.Type
			derivedType = true
		}
		if len(flags) == 0 && len(derivation.derived.Flags) > 0 {
			flags = derivation.derived.Flags
			derivedFlags = true
		}
		if derivation.derived.SkipWarmupCooldown {
			skipWarmupCooldown = true
		}
		// when the derivation picked one program out of several in the
		// linked text, the retrieval query draws on that program alone,
		// never on the blended whole.
		if derivation.derived.ProgramText != "" {
			articles = []string{derivation.derived.ProgramText}
		}
	}

	profiles := []model.Profile{requestorProfile}
	var partnerUserIDs []uuid.UUID

	for _, partner := range partners {
		partnerID, err := uuid.Parse(partner)
		if err != nil {
			return nil, err
		}
		var user model.User
		if err := database.DB.Preload("Profile").First(&user, "id = ?", partnerID).Error; err != nil {
			return nil, ErrUserNotFound
		}
		profiles = append(profiles, user.Profile)
		partnerUserIDs = append(partnerUserIDs, user.ID)
	}

	// use provided goals if any, otherwise fall back to profile goals (deduplicated across partners)
	effectiveGoals := goals
	if len(effectiveGoals) == 0 {
		seen := make(map[string]bool)
		for _, profile := range profiles {
			for _, goal := range profile.Goals() {
				if !seen[goal] {
					seen[goal] = true
					effectiveGoals = append(effectiveGoals, goal)
				}
			}
		}
	}

	if len(equipment) == 0 && gym != nil {
		equipment = gym.Equipment
	}
	// strip partner equipment from user input - it's dynamically added based on partner count
	equipment = stripPartnerEquipment(equipment)

	if derivation != nil {
		// the summary enters the retrieval query and, through
		// it, every downstream prompt: sanitize it against the
		// effective declared fields first, profile goals
		// included, so it can never contradict them at prompt
		// rank. A segment restating the effective value stays.
		derivation.derived.Summary = llm.SanitizeDerivedSummary(
			derivation.derived.Summary, llm.DeclaredParams{
				Goals: effectiveGoals, Muscles: muscles, Equipment: equipment,
				Methodology: methodology, Type: exerciseType, Flags: flags,
			})
		prompt = promptRetrievalQuery(derivation.derived.Summary, articles, originalPrompt)
	}

	var equipmentIDs []string
	if len(equipment) > 0 {
		matchedEquipment, err := rag.RetrieveEquipment(equipment)
		if err != nil {
			return nil, err
		}
		for _, eq := range matchedEquipment {
			equipmentIDs = append(equipmentIDs, eq.ID)
		}
	}

	// dynamically add partner equipment when training has 2+ participants
	if len(partnerUserIDs) > 0 {
		equipmentIDs = append(equipmentIDs, PartnerEquipment)
	}

	// use average proficiency across owner + partners for exercise filtering
	allUserIDs := append([]uuid.UUID{userID}, partnerUserIDs...)
	proficiencies, err := GetAverageProficiencies(allUserIDs)
	if err != nil {
		return nil, err
	}
	trainingsComplete, err := GetTrainingsCompleteCount(userID)
	if err != nil {
		return nil, err
	}

	methodologyData, err := rag.RetrieveMethodology(methodology)
	if err != nil {
		return nil, err
	}

	methodologies, err := rag.RetrieveAllMethodologies()
	if err != nil {
		return nil, err
	}

	goalData, err := rag.RetrieveGoals(effectiveGoals)
	if err != nil {
		return nil, err
	}

	proficiencyMargin := ProgressiveMargin(trainingsComplete)

	var allFavoriteExercises, allFavoriteEquipment []string
	for _, profile := range profiles {
		allFavoriteExercises = append(allFavoriteExercises, profile.FavoriteExercises()...)
		allFavoriteEquipment = append(allFavoriteEquipment, profile.FavoriteEquipment()...)
	}

	// load exercise IDs from recent trainings upfront to exclude from retrieval pool
	var recentExerciseIDs []string
	{
		var recentActivityRows []struct{ ExerciseID string }
		database.DB.Raw(`
			SELECT DISTINCT a.exercise_id
			FROM activities a
			JOIN blocks b ON b.id = a.block_id
			JOIN routines r ON r.id = b.routine_id
			JOIN trainings t ON t.id = r.training_id
			WHERE t.user_id = ? AND t.completed_at > ? AND t.completed_at IS NOT NULL
		`, requestorProfile.UserID, clock.Now().Add(-time.Hour*24*recentTrainingDays)).Scan(&recentActivityRows)
		for _, row := range recentActivityRows {
			recentExerciseIDs = append(recentExerciseIDs, row.ExerciseID)
		}
		// A swapped exercise was performed recently too (cycle
		// 043): its performed ID joins the exclusion list. The
		// proposed exercise swapped away stays recent as well,
		// because it was proposed and the exclusion guards
		// against re-proposing what the user just declined.
		recentExerciseIDs = append(recentExerciseIDs,
			recentPerformedExerciseIDs(requestorProfile.UserID,
				clock.Now().Add(-time.Hour*24*recentTrainingDays))...)
		// A removed duplicate done recently excludes its survivor
		// (cycle 029 merge map), or the same movement re-enters
		// the pool under the surviving name.
		recentExerciseIDs = database.ResolveExerciseIDs(recentExerciseIDs)
	}

	// the recent window and the long anchor window load before
	// retrieval (cycle 079): the recency exemption reads the
	// anchor facts and the fresh challenge, and the history
	// node extracts anchors from the long window while history
	// state, challenge, joint pain, and load state keep the
	// recent window.
	recentTrainings, err := loadCompletedTrainings(
		requestorProfile.UserID,
		clock.Now().Add(-time.Hour*24*recentTrainingDays),
		recentTrainingMaxResults)
	if err != nil {
		return nil, err
	}
	recentFeedback := batchFeedback(userID, recentTrainings)
	anchorTrainings, err := loadCompletedTrainings(
		requestorProfile.UserID, time.Time{},
		anchorTrainingMaxResults)
	if err != nil {
		return nil, err
	}
	anchorFeedback := batchFeedback(userID, anchorTrainings)
	// catalog resolution for the recent-load derivation (cycle
	// 031) and the anchor priors (cycle 079): both windows
	// count the same work whatever pool generation retrieved.
	// A resolution failure degrades to the pool fallback
	// inside the DAG, never blocks generation.
	mergedFeedback := make(map[uuid.UUID]model.TrainingFeedback,
		len(recentFeedback)+len(anchorFeedback))
	for id, fb := range anchorFeedback {
		mergedFeedback[id] = fb
	}
	for id, fb := range recentFeedback {
		mergedFeedback[id] = fb
	}
	recentCatalog, catalogErr := catalogExercisesFor(
		append(append([]model.Training{}, recentTrainings...),
			anchorTrainings...), mergedFeedback)
	if catalogErr != nil {
		log.Warn().Err(catalogErr).Msg("recent catalog resolution failed")
	}
	// an anchored exercise under a fresh challenge 0 leaves
	// the recency exclusion (cycle 079), like a favorite:
	// contraindications, the avoid list, and rest still win
	// downstream in the DAG.
	anchorExemptions := database.ResolveExerciseIDs(
		llm.AnchorRecencyExemptions(anchorTrainings, anchorFeedback,
			recentCatalog,
			llm.FreshChallenge(recentTrainings, recentFeedback), nil))

	// an explicit program retrieves its own pool: the named movements drive the
	// search (pinned catalog matches plus unfiltered semantic neighbors), while
	// every classic filter — equipment, muscles, methodology, proficiency,
	// recency — becomes a way to starve a requested movement out of the pool
	// an explicit program carries its own session length: the requested
	// duration neither scales nor bounds it
	explicitProgram := analyze && derivation.derived.ExplicitProgram && len(derivation.derived.Movements) > 0

	var workExercises []model.Exercise
	var pinnedExercises []model.Exercise
	// the recency exclusion stands for every retrieval of this
	// generation, the first one and the bounded re-retrieval
	// after a derived servable-pool drop (cycle 077)
	var recencyExclusions []string
	if explicitProgram {
		workExercises, pinnedExercises, err = rag.RetrieveExplicitProgramExercises(derivation.derived.Movements)
	} else {
		// a requested Type with no servable exercise for this
		// equipment fails fast with the available Types, instead of
		// letting the retrieval return an empty pool downstream.
		// RetrieveMethodology returns nil with no error when no
		// methodology was given or derived, so the mobility-only
		// flag reads through a nil guard.
		{
			var work model.MethodologyWork
			if methodologyData != nil {
				work = methodologyData.GetWork()
			}
			available, availErr := rag.AvailableExerciseTypes(equipmentIDs, work)
			if availErr != nil {
				return nil, availErr
			}
			var availableIDs []string
			for _, t := range available {
				availableIDs = append(availableIDs, t.ID)
			}
			if exerciseType != "" {
				found := false
				for _, t := range available {
					if t.ID == exerciseType {
						found = true
						break
					}
				}
				if !found {
					if !derivedType {
						return nil, &TypeUnavailableError{Requested: exerciseType, Available: availableIDs}
					}
					// a derived Type no exercise can serve drops:
					// the inference never makes generation
					// impossible (cycle 068).
					log.Warn().Str("derived_type", exerciseType).Msg("derived training type has no servable exercise, dropping it")
					exerciseType = ""
				}
			}
			if len(flags) > 0 {
				servable, countErr := rag.ServableWorkCount(equipmentIDs, work, exerciseType, flags)
				if countErr != nil {
					return nil, countErr
				}
				if servable == 0 {
					if !derivedFlags {
						return nil, &FlagUnavailableError{Requested: flags, Type: exerciseType, Available: availableIDs}
					}
					// derived flags no exercise can serve drop
					// whole, for the same reason; the summary
					// re-sanitizes against the effective
					// parameters so the copy never claims them.
					log.Warn().Strs("derived_flags", flags).Str("type", exerciseType).Msg("derived training flags have no servable exercise, dropping them")
					flags = nil
					if derivation != nil {
						derivation.derived.Summary = llm.SanitizeDerivedSummary(
							derivation.derived.Summary, llm.DeclaredParams{
								Goals: effectiveGoals, Muscles: muscles, Equipment: equipment,
								Methodology: methodology, Type: exerciseType, Flags: flags,
							})
						prompt = promptRetrievalQuery(derivation.derived.Summary, articles, originalPrompt)
					}
				}
			}
		}
		// retrieval can still empty the pool under the filters
		// the pre-checks do not count (cycle 073): primary
		// muscle, recency exclusion, proficiency and methodology
		// difficulty. An empty pool diagnoses its binding
		// dimensions with their servable counts; an internal or
		// derived binding dimension whose relaxation reaches the
		// servable minimum drops and retrieval runs again,
		// bounded by the five droppable dimensions, while a
		// declared one, or an internal or derived one below the
		// minimum, returns the typed error before the DAG
		// instead of the opaque targeting failure after
		// identical retries or a generation on a pool that
		// cannot fill the session shape.
		exclusions := recentExclusions(recentExerciseIDs,
			append(database.ResolveExerciseIDs(allFavoriteExercises),
				anchorExemptions...))
		recencyExclusions = exclusions
		for drops := 0; ; drops++ {
			if ctx.Err() != nil {
				return nil, ErrGenerationCancelled
			}
			workExercises, err = rag.RetrieveWorkExercises(profiles, effectiveGoals, equipmentIDs, proficiencies, proficiencyMargin, methodologyData, muscles, exerciseType, flags, prompt, allFavoriteExercises, exclusions, duration)
			if err != nil {
				return nil, err
			}
			if trainablePool(workExercises) {
				break
			}
			var work model.MethodologyWork
			if methodologyData != nil {
				work = methodologyData.GetWork()
			}
			binding, diagErr := rag.DiagnosePoolEmpty(rag.PoolFilters{
				Equipment: equipmentIDs, Work: work, Type: exerciseType,
				Flags: flags, Muscles: muscles, ExcludeIDs: exclusions,
				Proficiencies: proficiencies, ProficiencyMargin: proficiencyMargin,
			})
			if diagErr != nil {
				return nil, diagErr
			}
			minPool := llm.ServablePoolMinimum(methodologyData, duration)
			dropped := ""
			droppedCount := 0
			if drops < 5 {
				state := poolDropState{
					exclusions: exclusions, muscles: muscles, flags: flags,
					exerciseType: exerciseType, methodology: methodology,
					methodologyData:    methodologyData,
					derivedMuscles:     derivedMuscles,
					derivedFlags:       derivedFlags,
					derivedType:        derivedType,
					derivedMethodology: derivedMethodology,
				}
				dropped, droppedCount = state.drop(binding, minPool)
				exclusions, muscles, flags = state.exclusions, state.muscles, state.flags
				recencyExclusions = exclusions
				exerciseType, methodology = state.exerciseType, state.methodology
				methodologyData = state.methodologyData
				derivedMuscles, derivedFlags = state.derivedMuscles, state.derivedFlags
				derivedType, derivedMethodology = state.derivedType, state.derivedMethodology
			}
			if dropped == "" {
				return nil, &PoolEmptyError{
					Binding: binding, MinPool: minPool,
					Methodology: methodology,
					Type:        exerciseType, Flags: flags, Muscles: muscles,
				}
			}
			log.Warn().Str("dimension", dropped).
				Int("servable", droppedCount).Int("servable_minimum", minPool).
				Msg("exercise pool empty, dropping internal or derived binding dimension")
			if derivation != nil {
				derivation.derived.Summary = llm.SanitizeDerivedSummary(
					derivation.derived.Summary, llm.DeclaredParams{
						Goals: effectiveGoals, Muscles: muscles, Equipment: equipment,
						Methodology: methodology, Type: exerciseType, Flags: flags,
					})
				prompt = promptRetrievalQuery(derivation.derived.Summary, articles, originalPrompt)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if explicitProgram && !trainablePool(workExercises) {
		return nil, &PoolEmptyError{Methodology: methodology, Type: exerciseType, Flags: flags, Muscles: muscles}
	}
	// explicit-element exercises (cycle 022, R4): a matched element
	// the retrieval pool missed joins the pool when the equipment
	// can serve it, so the soft pin has something to pin. When the
	// equipment cannot serve it, the exercise stays out and the DAG
	// records the hard floor with a same-muscle substitution.
	var elementCatalog []model.Exercise
	if derivation != nil && !explicitProgram {
		var ids []string
		seenID := make(map[string]bool)
		for _, element := range derivation.derived.Elements {
			if element.Kind != "opener" && element.Kind != "exercise" && element.Kind != "finisher" {
				continue
			}
			for _, id := range elementExerciseIDs(element) {
				if !seenID[id] {
					seenID[id] = true
					ids = append(ids, id)
				}
			}
		}
		if len(ids) > 0 {
			if err := database.Knowledge.Where("id IN ?", ids).Find(&elementCatalog).Error; err != nil {
				return nil, err
			}
			workExercises = injectElementExercises(workExercises, elementCatalog, equipmentIDs)
		}
	}

	warmupExercises, err := rag.RetrieveWarmupExercises()
	if err != nil {
		return nil, err
	}

	// resolve target muscles for cooldown retrieval (cooldown stretches match worked muscles)
	targetMuscles := muscles
	if len(targetMuscles) == 0 {
		var allMuscles []model.Muscle
		if err := database.Knowledge.Find(&allMuscles).Error; err != nil {
			return nil, err
		}
		targetMuscles = make([]string, len(allMuscles))
		for i, m := range allMuscles {
			targetMuscles[i] = m.ID
		}
	}

	cooldownExercises, err := rag.RetrieveCooldownExercises(targetMuscles)
	if err != nil {
		return nil, err
	}
	log.Info().
		Int("work_count", len(workExercises)).
		Int("warmup_count", len(warmupExercises)).
		Int("cooldown_count", len(cooldownExercises)).
		Msg("queried exercises from database")

	allModifiers, err := rag.RetrieveUserModifiers(equipment)
	if err != nil {
		return nil, err
	}

	// filter modifiers to only those applicable to retrieved exercises
	modifiers := filterApplicableModifiers(allModifiers, workExercises)

	// strip weight modifier from LLM input — it's auto-attached post-generation
	llmModifiers := stripWeightModifier(modifiers)

	favoriteExercises, err := rag.RetrieveFavoriteExercises(database.ResolveExerciseIDs(allFavoriteExercises))
	if err != nil {
		return nil, err
	}
	favoriteEquipment, err := rag.RetrieveEquipment(allFavoriteEquipment)
	if err != nil {
		return nil, err
	}
	var favoriteEquipmentIDs []string
	for _, eq := range favoriteEquipment {
		favoriteEquipmentIDs = append(favoriteEquipmentIDs, eq.ID)
	}
	// favorite soft bias (cycle 084): servable favorites join
	// the work pool before the pool tables build, so validation
	// and the judge read the same pool selection reads. An
	// explicit program is literal and takes no injection.
	if !explicitProgram {
		workExercises = injectFavoriteExercises(workExercises,
			favoriteExercises, equipmentIDs, exerciseType, flags)
		modifiers = filterApplicableModifiers(allModifiers, workExercises)
		llmModifiers = stripWeightModifier(modifiers)
	}

	var knowledge llm.NodeKnowledge
	var tracker *llm.KnowledgeTracker
	if derivation != nil {
		knowledge, tracker = derivation.knowledge, derivation.tracker
	} else {
		knowledge, err = loadNodeKnowledge(profiles, effectiveGoals, prompt)
		if err != nil {
			return nil, err
		}
		tracker = llm.NewKnowledgeTracker()
	}
	log.Info().Int("nodes", len(knowledge.FactsByNode)).Msg("queried mapped facts from database")

	// health snapshot: nil for partner trainings (M2), nil when no data available
	var healthSnapshot *model.HealthSnapshot
	if len(partnerUserIDs) == 0 {
		healthSnapshot, _ = GetHealthSnapshot(userID, loc)
	}

	// HR aggregates for recent trainings: batch query for [HISTORY] section enrichment
	recentHR := make(map[uuid.UUID]*model.HealthExerciseSession)
	if len(recentTrainings) > 0 {
		trainingIDs := make([]uuid.UUID, len(recentTrainings))
		for i, t := range recentTrainings {
			trainingIDs[i] = t.ID
		}
		var sessions []model.HealthExerciseSession
		database.DB.Select("training_id, avg_hr, max_hr").
			Where("user_id = ? AND training_id IN ?", userID, trainingIDs).
			Find(&sessions)
		for i := range sessions {
			if sessions[i].TrainingID != nil {
				recentHR[*sessions[i].TrainingID] = &sessions[i]
			}
		}
	}

	// build the pool-derived lookup tables before the
	// generation loop; a derived servable-pool drop rebuilds
	// them on the re-retrieved pool through the same builder
	// (cycle 077)
	tables := buildPoolTables(workExercises, warmupExercises, cooldownExercises, elementCatalog, pinnedExercises, modifiers)

	validRoutineTypes := map[string]bool{"work": true}
	if !skipWarmupCooldown {
		validRoutineTypes["warmup"] = true
		validRoutineTypes["cooldown"] = true
	}

	// extract modifier variants from gym (if present) for LLM prompt
	var modifierVariants map[string][]float64
	if gym != nil {
		modifierVariants = gym.ModifierVariants.Data()
	}

	// declared load classes (cycle 037): a read failure or an
	// empty table fails loud (cycle 041). Degrading to zero
	// targets in silence serves invented loads that look
	// priced; the knowledge state is broken, not optional.
	var loadClasses []model.LoadClass
	if err := database.Knowledge.Find(&loadClasses).Error; err != nil {
		return nil, fmt.Errorf("load class resolution: %w", err)
	}
	if len(loadClasses) == 0 {
		return nil, fmt.Errorf("load class resolution: knowledge table is empty")
	}

	poolDimensions, derivedPoolDimensions := poolDimensionLists(muscles, flags, exerciseType, methodology,
		derivedMuscles, derivedFlags, derivedType, derivedMethodology)
	dagRequest := llm.TrainingGenerationRequest{
		Profiles:             profiles,
		Goals:                goalData,
		WorkExercises:        workExercises,
		WarmupExercises:      warmupExercises,
		CooldownExercises:    cooldownExercises,
		PinnedExercises:      pinnedExercises,
		EquipmentIDs:         equipmentIDs,
		Modifiers:            llmModifiers,
		ModifierVariants:     modifierVariants,
		FavoriteExercises:    favoriteExercises,
		FavoriteEquipmentIDs: favoriteEquipmentIDs,
		Methodology:          methodologyData,
		DeclaredMethodology:  declaredMethodology,
		DeclaredType:         declaredType,
		DeclaredMuscles:      declaredMuscles,
		DeclaredKnown:        true,
		Methodologies:        methodologies,
		Muscles:              muscles,
		StillSoreMuscles:     stillSore,
		Type:                 exerciseType,
		Flags:                flags,
		UserPrompt:           prompt,
		Duration:             duration,
		RecentTrainings:      recentTrainings,
		RecentFeedback:       recentFeedback,
		AnchorTrainings:      anchorTrainings,
		AnchorFeedback:       anchorFeedback,
		Knowledge:            knowledge,
		Tracker:              tracker,
		ValidTypes:           knowledge.Types,
		ValidFlags:           knowledge.Flags,
		SkipWarmupCooldown:   skipWarmupCooldown,
		HealthSnapshot:       healthSnapshot,
		RecentHR:             recentHR,
		RecentExerciseIDs:    recentExerciseIDs,
		RecentCatalog:        recentCatalog,
		PartnerGeneration:    len(partnerUserIDs) > 0,
		LoadClasses:          loadClasses,
		GymPrompt:            gymPrompt,
		ElementCatalog:       elementCatalog,
		Correlator:           rag.CorrelateMentions,
		Resume:               &llm.TrainingDAGResume{},
		// the servable-pool diagnosis provenance and candidate
		// source (cycle 077): the callback reads the live filter
		// state, so a bounded re-retrieval after a derived drop
		// diagnoses against the dimensions still standing
		PoolDimensions:        poolDimensions,
		DerivedPoolDimensions: derivedPoolDimensions,
		PoolCandidates: poolCandidatesFunc(equipmentIDs, &methodologyData, &exerciseType,
			&flags, &muscles, &recencyExclusions, proficiencies, proficiencyMargin),
	}
	if analyze {
		// the params were derived upfront (before pool retrieval), filling
		// only the gaps the user left; hand both the derivation and its step
		// to the DAG so it skips re-deriving
		dagRequest.FreeText = originalPrompt
		dagRequest.Articles = articles
		dagRequest.AllGoals = derivation.allGoals
		dagRequest.ValidMuscles = derivation.validMuscles
		dagRequest.ValidEquipment = derivation.validEquipment
		dagRequest.ValidTypes = derivation.validTypes
		dagRequest.ValidFlags = derivation.validFlags
		dagRequest.Derived = &derivation.derived
		dagRequest.DerivedStep = &derivation.step
	}

	// a guided request carries no free text: the judge still needs
	// the ask in words, so the tuning parameters render as the
	// request the adherence criterion judges against.
	judgeRequest := originalPrompt
	if strings.TrimSpace(judgeRequest) == "" {
		judgeRequest = fmt.Sprintf(
			"Guided request: %d minutes, methodology %q, muscles %s, goals %s, type %q, flags %s.",
			duration, methodology, strings.Join(muscles, ", "),
			strings.Join(effectiveGoals, ", "), exerciseType, strings.Join(flags, ", "))
	}

	llmStart := time.Now()
	var training *model.Training
	var steps []model.ModelStep
	var actualMuscles []string
	// totalled across attempts, like llmStart, so a retried generation reports what it really cost
	var usage model.LLMUsage
	// the failure the previous attempt ended with, fed back into the
	// next attempt's prompts (empty on the first attempt)
	var retryFeedback string
	// the DAG node the next attempt restarts from, ranked by the
	// decision model when finalization rejected the previous
	// attempt; empty re-runs the whole DAG
	var pendingRestart pipeline.GenerationStep
	// the best judge-blocked attempt so far (cycle 023, Q-004): at
	// the cap it is served with its residual violations recorded,
	// instead of looping or failing a generation the judge only
	// found wanting.
	type judgedAttempt struct {
		training      *model.Training
		steps         []model.ModelStep
		actualMuscles []string
		findings      []pipeline.JudgeFinding
		score         float64
	}
	var best *judgedAttempt
	serveBest := func(reason string) {
		training, steps, actualMuscles = best.training, best.steps, best.actualMuscles
		appendResidualNotes(steps, llm.MarkResidual(best.findings, reason))
	}
	// serveBestIfOverBudget stops the loop-back once the time
	// budget is spent and a judged attempt exists to serve: the
	// generation ends with the best attempt and its residual
	// instead of starting an attempt the user would wait minutes
	// for. Without a judged attempt there is nothing to serve, so
	// the retry cap alone bounds the loop.
	serveBestIfOverBudget := func() bool {
		if best == nil || time.Since(generationStart) <= loopBackBudget {
			return false
		}
		log.Warn().
			Dur("elapsed", time.Since(generationStart)).
			Dur("budget", loopBackBudget).
			Int("findings", len(best.findings)).
			Msg("loop-back time budget spent; serving the best judged attempt with its residual recorded")
		serveBest("loop-back time budget spent; best attempt served, pin and reservation wins stand")
		return true
	}

	// rankRestart asks the decision model which DAG node produced
	// the finalization defect, records the ranking on the attempt
	// trajectory, arms the restart for the next attempt and tells
	// the client why the generation went back and from where. A
	// ranking failure fails the loop-back closed: no node code
	// picks instead.
	rankRestart := func(attempt int, judgeInput llm.JudgeInput, findings []pipeline.JudgeFinding, gateViolations []string, failedStep pipeline.GenerationStep) error {
		// a harness attempt loops back into the loop itself
		// (cycle 065): the decision-model precompute stands,
		// the findings ride the retry feedback, and no restart
		// ranking runs — there is no node to rank.
		for _, step := range steps {
			if step.Step == string(pipeline.StepHarnessLoop) {
				pendingRestart = pipeline.StepHarnessLoop
				retryFeedback += "\nThe next attempt reuses the decision-model precompute unchanged " +
					"and re-runs the generation loop: fix the defect there, do not " +
					"repeat the rejected program."
				if onProgress != nil {
					notice := llm.FinalizationNoticeFor(findings, pipeline.StepHarnessLoop, attempt+1)
					onProgress(pipeline.ProgressEvent{Step: failedStep, Notice: &notice})
				}
				log.Warn().Int("attempt", attempt+1).
					Msg("finalization loop-back re-runs the harness loop")
				return nil
			}
		}
		ranking, err := llm.RankRestartNode(ctx, judgeInput, findings, gateViolations)
		ranking.Step.Position = len(steps)
		steps = append(steps, ranking.Step)
		usage.Cost += ranking.Cost
		if err != nil {
			return err
		}
		pendingRestart = ranking.Node
		retryFeedback += "\n" + ranking.Line() +
			". The next attempt reuses every upstream result unchanged " +
			"and re-runs from that node: fix the defect there, do not " +
			"repeat the rejected program."
		if onProgress != nil {
			notice := llm.FinalizationNoticeFor(findings, ranking.Node, attempt+1)
			onProgress(pipeline.ProgressEvent{Step: failedStep, Notice: &notice})
		}
		log.Warn().Int("attempt", attempt+1).
			Str("restart_node", string(ranking.Node)).
			Msg("finalization loop-back restarts from the ranked node")
		return nil
	}

	// one server-issued conversation per generation (cycle 058):
	// opened here, reused by every attempt, deleted at generation
	// end also on error and cancellation. an open failure degrades
	// the generation to chat completions without failing it.
	conversation := llm.OpenGenerationConversation(ctx)
	defer conversation.Close(ctx)
	dagRequest.Conversation = conversation
	// derived servable-pool drops (cycle 077) bound by the four
	// droppable dimensions, each dropping at most once
	servableDrops := 0

	for attempt := 0; attempt <= maxGenerationRetries; attempt++ {
		if ctx.Err() != nil {
			return nil, ErrGenerationCancelled
		}
		var err error
		// a retry re-runs the DAG with the previous attempt's failure
		// attached, so the nodes can correct the exact rejection instead
		// of re-rolling the same prompts and repeating it
		dagRequest.RetryFeedback = retryFeedback
		dagRequest.RestartNode = pendingRestart
		pendingRestart = ""
		training, steps, err = llm.GenTrainingDAG(ctx, dagRequest, onProgress)
		if dagRequest.Resume.Derived != nil {
			dagRequest.Derived = dagRequest.Resume.Derived
			dagRequest.DerivedStep = dagRequest.Resume.DerivedStep
		}
		for _, step := range steps {
			usage.Add(step.LLM.Data().Usage)
		}
		if err != nil {
			if ctx.Err() != nil {
				persistFailedTrajectory(request, steps, ErrGenerationCancelled.Error())
				return nil, ErrGenerationCancelled
			}
			// a servable pool emptied after retrieval (cycle
			// 077) is a deterministic rejection: no identical
			// retry runs. A derived dimension whose measured
			// relaxation reaches the servable minimum drops,
			// retrieval runs again with the derivation and its
			// elements standing, and the attempt retries,
			// bounded by the four droppable dimensions. A
			// declared dimension returns the typed pool-empty
			// error with the binding counts, for the caller
			// and the lifecycle re-plan to correct.
			var servableEmpty *llm.ServablePoolEmptyError
			if errors.As(err, &servableEmpty) {
				plan, typedEmpty := servableDropDecision(servableEmpty, poolDropState{
					muscles: muscles, flags: flags,
					exerciseType: exerciseType, methodology: methodology,
					methodologyData:    methodologyData,
					derivedMuscles:     derivedMuscles,
					derivedFlags:       derivedFlags,
					derivedType:        derivedType,
					derivedMethodology: derivedMethodology,
				}, derivation, effectiveGoals, equipment, articles, originalPrompt, prompt, servableDrops)
				if typedEmpty != nil {
					persistFailedTrajectory(request, steps, err.Error())
					return nil, typedEmpty
				}
				servableDrops++
				muscles, flags, exerciseType, methodology, methodologyData,
					derivedMuscles, derivedFlags, derivedType, derivedMethodology = plan.state.values()
				prompt = plan.prompt
				log.Warn().Str("dimension", plan.dimension).
					Int("servable", plan.count).Int("servable_minimum", servableEmpty.MinPool).
					Msg("servable pool empty, dropping derived binding dimension and re-retrieving")
				retry, poolEmpty, dropErr := runServableDrop(plan,
					func() ([]model.Exercise, error) {
						return rag.RetrieveWorkExercises(profiles, effectiveGoals, equipmentIDs, proficiencies, proficiencyMargin, methodologyData, muscles, exerciseType, flags, prompt, allFavoriteExercises, recencyExclusions, duration)
					},
					func() ([]rag.PoolRelaxation, error) {
						var work model.MethodologyWork
						if methodologyData != nil {
							work = methodologyData.GetWork()
						}
						return rag.DiagnosePoolEmpty(rag.PoolFilters{
							Equipment: equipmentIDs, Work: work, Type: exerciseType,
							Flags: flags, Muscles: muscles, ExcludeIDs: recencyExclusions,
							Proficiencies: proficiencies, ProficiencyMargin: proficiencyMargin,
						})
					},
					elementCatalog, warmupExercises, cooldownExercises, pinnedExercises,
					favoriteExercises, equipmentIDs, allModifiers, &dagRequest,
					llm.ServablePoolMinimum(methodologyData, duration))
				if dropErr != nil {
					return nil, dropErr
				}
				if poolEmpty != nil {
					persistFailedTrajectory(request, steps, err.Error())
					return nil, poolEmpty
				}
				workExercises, tables = retry.work, retry.tables
				modifiers, llmModifiers = retry.modifiers, retry.llm
				poolDimensions, derivedPoolDimensions = retry.present, retry.derived
				retryFeedback = ""
				pendingRestart = ""
				attempt--
				continue
			}
			legacy := model.LegacyPrompt(steps)
			failureEvent := event.TrainingGenerationFailureEvent{
				Event:            event.Event{Time: time.Now()},
				ReasoningModel:   legacy.Reasoning.Model,
				StructuringModel: legacy.Structuring.Model,
				Reason:           "llm_error",
				Message:          err.Error(),
			}
			persistFailedTrajectory(request, steps, err.Error())
			retryFeedback = err.Error()
			if attempt < maxGenerationRetries {
				if serveBestIfOverBudget() {
					break
				}
				log.Warn().
					Interface("event", failureEvent).
					Int("attempt", attempt+1).
					Int("max_attempts", maxGenerationRetries+1).
					Err(err).Msg("DAG generation failed, retrying")
				continue
			}
			if best != nil {
				// a judge-blocked but valid attempt beats a
				// failed generation at the cap (Q-004)
				log.Warn().Err(err).Msg("DAG failed at the cap; serving the best judged attempt with its residual recorded")
				serveBest("loop-back cap reached; best attempt served, pin and reservation wins stand")
				break
			}
			log.Error().
				Interface("event", failureEvent).
				Err(err).Msg("training generation failed")
			if errors.Is(err, llm.ErrDegenerateGeneration) || errors.Is(err, llm.ErrHarnessNoCommit) {
				return nil, ErrMalformedTraining
			}
			return nil, err
		}

		// reps-vs-duration mode is a property of the chosen methodology (knowledge data),
		// resolved from the record rather than a hardcoded map
		durationBased := false
		cardioWorkAllowed := false
		mobilityOnly := false
		loadedMobilityAllowed := false
		minCompoundRestSeconds := 0
		loadKind := ""
		restStepSeconds := 0
		maxBlockRepeats := 0
		var activitiesPerBlock, blockRepeats model.CountRange
		for i := range methodologies {
			if methodologies[i].ID == training.Methodology {
				durationBased = methodologies[i].DurationBased
				work := methodologies[i].GetWork()
				cardioWorkAllowed = work.AllowsCardioWork
				mobilityOnly = work.MobilityOnly
				loadedMobilityAllowed = work.AllowsLoadedMobilityWork
				minCompoundRestSeconds = work.MinCompoundRestSeconds
				loadKind = work.Load.Kind
				if !explicitProgram {
					restStepSeconds = work.RestStepSeconds
					maxBlockRepeats = work.Repeats.Max
					activitiesPerBlock = work.ActivitiesPerBlock
					blockRepeats = work.Repeats
				}
				break
			}
		}

		// the recorded effective shape replaces the declared
		// extraction (cycle 071), so the service gate and
		// scaler judge the identical range validate judged;
		// prompt caps then narrow it (cycle 052) and still
		// win. No record leaves the declared ranges standing.
		promptConstraints := llm.ConstraintsFromSteps(steps)
		activitiesPerBlock, blockRepeats, maxBlockRepeats = applyEffectiveBlockShape(
			llm.EffectiveBlockShapeFromSteps(steps), explicitProgram,
			activitiesPerBlock, blockRepeats, maxBlockRepeats,
			promptConstraints.RepeatsCap())

		// duration-kind load rules (cycles 054, 055): the
		// targets extraction priced ride the load step, and a
		// weighted station without one emits weight 0 by
		// design, so the missing-weight validation exempts
		// it, explicit programs included. A targeted station
		// still must carry its weight; a load an explicit
		// program prescribes on an untargeted station stands
		// as emitted.
		loadTargets := llm.LoadTargetsFromSteps(steps)
		attemptWeightedIDs := tables.weightedExerciseIDs
		if loadKind == model.LoadKindDuration {
			targeted := make(map[string]bool, len(loadTargets))
			for _, target := range loadTargets {
				targeted[target.ExerciseID] = true
			}
			attemptWeightedIDs = make(map[string]bool, len(tables.weightedExerciseIDs))
			for id := range tables.weightedExerciseIDs {
				if targeted[id] {
					attemptWeightedIDs[id] = true
				}
			}
		}

		// the recorded elements declare the opener and pins
		// the shared finalization protects, so prepare does
		// not rescale what validate already judged.
		elements, conflicts, patterns, accommodations, summary, decisionReasons := llm.JudgeContextFromSteps(steps)
		openerMinutes, pinIDs := openerAndPinIDs(elements)
		validationErr := prepareGeneratedTraining(training, generatedValidationContext{
			validExerciseIDs:      tables.validExerciseIDs,
			exerciseModes:         tables.exerciseModes,
			validModifierIDs:      tables.validModifierIDs,
			validRoutineTypes:     validRoutineTypes,
			weightedModifierIDs:   tables.weightedModifierIDs,
			weightedExerciseIDs:   attemptWeightedIDs,
			durationBased:         durationBased,
			stripNonWork:          skipWarmupCooldown,
			requireWarmupCooldown: !skipWarmupCooldown,
			targetMinutes:         duration,
			enforceDuration:       !explicitProgram,
			restStepSeconds:       restStepSeconds,
			maxBlockRepeats:       maxBlockRepeats,
			openerMinutes:         openerMinutes,
			pinIDs:                pinIDs,
		})

		actualMuscles = servedMuscles(training, tables.exerciseMuscles)

		if validationErr != nil {
			ve := validationErr.(*model.ValidationError)
			legacy := model.LegacyPrompt(steps)
			failureEvent := event.TrainingGenerationFailureEvent{
				Event:            event.Event{Time: time.Now()},
				ReasoningModel:   legacy.Reasoning.Model,
				StructuringModel: legacy.Structuring.Model,
				Reason:           ve.Reason(),
				Message:          ve.Error(),
			}
			persistFailedTrajectory(request, steps, ve.Reason()+": "+ve.Error())
			retryFeedback = ve.Reason() + ": " + ve.Error()

			if attempt < maxGenerationRetries {
				if serveBestIfOverBudget() {
					break
				}
				log.Warn().
					Interface("event", failureEvent).
					Int("attempt", attempt+1).
					Int("max_attempts", maxGenerationRetries+1).
					Err(validationErr).Msg("generated training validation failed, retrying")
				continue
			}
			if best != nil {
				log.Warn().Err(validationErr).Msg("validation failed at the cap; serving the best judged attempt with its residual recorded")
				serveBest("loop-back cap reached; best attempt served, pin and reservation wins stand")
				break
			}
			log.Error().
				Interface("event", failureEvent).
				Err(validationErr).Msg("generated training validation failed after all retries")
			return nil, ErrMalformedTraining
		}

		// adversarial final step (cycle 023): the deterministic
		// gate first, then the cross-family judge, blocking from
		// the first deploy (Q-008 as amended). Gate and judge
		// steps ride the attempt trajectory (R8).
		explicitPinIDs := make([]string, 0, len(pinnedExercises))
		for _, pin := range pinnedExercises {
			explicitPinIDs = append(explicitPinIDs, pin.ID)
		}
		judgeInput := llm.JudgeInput{
			ConversationID:          conversation.ID(),
			Request:                 judgeRequest,
			GymPrompt:               gymPrompt,
			Conditions:              llm.ConditionsText(profiles),
			DurationMinutes:         duration,
			Training:                training,
			Exercises:               tables.judgeExercises,
			EquipmentIDs:            equipmentIDs,
			Elements:                elements,
			Conflicts:               conflicts,
			Constraints:             promptConstraints,
			DecisionReasons:         decisionReasons,
			ContraindicatedPatterns: patterns,
			Accommodations:          accommodations,
			ExplicitProgram:         explicitProgram,
			ExplicitPinIDs:          explicitPinIDs,
			CardioWorkAllowed:       cardioWorkAllowed,
			MobilityOnly:            mobilityOnly,
			LoadedMobilityAllowed:   loadedMobilityAllowed,
			LoadKind:                loadKind,
			LoadTargets:             loadTargets,
			MinCompoundRestSeconds:  minCompoundRestSeconds,
			RestStepSeconds:         restStepSeconds,
			ActivitiesPerBlock:      activitiesPerBlock,
			BlockRepeats:            blockRepeats,
			SelectionSummary:        summary,
			Available:               tables.judgeAvailable,
			UsedKnowledge:           training.UsedKnowledge,
		}
		gate := llm.DeterministicGate(judgeInput)
		gateStep := gate.Step()
		gateStep.Position = len(steps)
		steps = append(steps, gateStep)
		if !gate.Passed {
			// gate failure routes to correction without the
			// judge, as validation failure does (R2)
			gateFailure := "deterministic_gate: " + strings.Join(gate.Violations, "; ")
			retryFeedback = gateFailure
			if attempt < maxGenerationRetries {
				if serveBestIfOverBudget() {
					break
				}
				if err := rankRestart(attempt, judgeInput, nil, gate.Violations, pipeline.StepDeterministicGate); err != nil {
					persistFailedTrajectory(request, steps, err.Error())
					if best != nil {
						serveBest("restart ranking failed; best attempt served, pin and reservation wins stand")
						break
					}
					log.Error().Err(err).Msg("restart ranking failed after gate rejection; generation fails closed")
					return nil, err
				}
				persistFailedTrajectory(request, steps, gateFailure)
				log.Warn().Int("attempt", attempt+1).
					Int("max_attempts", maxGenerationRetries+1).
					Str("gate_failure", gateFailure).
					Msg("deterministic gate failed, retrying")
				continue
			}
			persistFailedTrajectory(request, steps, gateFailure)
			if best != nil {
				serveBest("loop-back cap reached; best attempt served, pin and reservation wins stand")
				break
			}
			log.Error().Str("gate_failure", gateFailure).
				Msg("deterministic gate failed after all retries")
			return nil, ErrMalformedTraining
		}

		judge, judgeErr := llm.JudgeTraining(ctx, judgeInput)
		judge.Step.Position = len(steps)
		steps = append(steps, judge.Step)
		usage.Cost += judge.Cost
		if judgeErr != nil {
			// judge failure fails closed (Q-005): no unjudged
			// serve, the same rule every Jev node follows. A
			// previously judged attempt at the cap is judged,
			// so serving it with its residual stands.
			if ctx.Err() != nil {
				persistFailedTrajectory(request, steps, ErrGenerationCancelled.Error())
				return nil, ErrGenerationCancelled
			}
			persistFailedTrajectory(request, steps, judgeErr.Error())
			retryFeedback = judgeErr.Error()
			if attempt < maxGenerationRetries {
				if serveBestIfOverBudget() {
					break
				}
				log.Warn().Int("attempt", attempt+1).
					Int("max_attempts", maxGenerationRetries+1).
					Err(judgeErr).Msg("adversarial judge failed, retrying")
				continue
			}
			if best != nil {
				serveBest("loop-back cap reached; best attempt served, pin and reservation wins stand")
				break
			}
			log.Error().Err(judgeErr).Msg("adversarial judge failed after all retries; generation fails closed")
			return nil, judgeErr
		}
		if len(judge.Findings) == 0 {
			break
		}
		if len(llm.BlockingFindings(judge.Findings)) == 0 {
			// minor findings only: the attempt is served at
			// once with the residual recorded in its judge
			// step (severity included), never paying a whole
			// loop-back attempt for a coherence-class defect.
			appendResidualNotes(steps, llm.MarkResidual(judge.Findings,
				"minor findings only; served without loop-back"))
			log.Warn().Int("findings", len(judge.Findings)).
				Msg("adversarial judge raised minor findings only; serving the attempt with its residual recorded")
			break
		}

		// blocked: structured findings loop back to the
		// responsible steps (Q-003), cap 2 loop-backs (Q-004),
		// and the time budget cuts the loop-back earlier when
		// it is spent. The failed trajectory persists only
		// when the attempt really loops back: a served attempt
		// is recorded by its own trajectory, not as a failure.
		if score := llm.JudgeScore(judge.Findings); best == nil || score < best.score {
			best = &judgedAttempt{
				training:      training,
				steps:         steps,
				actualMuscles: append([]string{}, actualMuscles...),
				findings:      judge.Findings,
				score:         score,
			}
		}
		if attempt < maxGenerationRetries {
			if serveBestIfOverBudget() {
				break
			}
			retryFeedback = llm.JudgeFeedback(judge.Findings, judgeInput)
			if err := rankRestart(attempt, judgeInput, judge.Findings, nil, pipeline.StepAdversarialJudge); err != nil {
				persistFailedTrajectory(request, steps, err.Error())
				serveBest("restart ranking failed; best attempt served, pin and reservation wins stand")
				break
			}
			persistFailedTrajectory(request, steps,
				"adversarial_judge: "+retryFeedback)
			log.Warn().Int("attempt", attempt+1).
				Int("max_attempts", maxGenerationRetries+1).
				Int("findings", len(judge.Findings)).
				Msg("adversarial judge blocked the attempt, looping back")
			continue
		}
		log.Warn().Int("findings", len(best.findings)).
			Msg("adversarial judge cap reached; serving the best attempt with its residual recorded")
		serveBest("loop-back cap reached; best attempt served, pin and reservation wins stand")
		break
	}

	// a cancellation that landed during the final attempt must not
	// deliver a training the user already abandoned
	if ctx.Err() != nil {
		persistFailedTrajectory(request, steps, ErrGenerationCancelled.Error())
		return nil, ErrGenerationCancelled
	}

	legacy := model.LegacyPrompt(steps)
	log.Info().
		Interface("event", event.TrainingGenerationEvent{
			LatencyEvent: event.LatencyEvent{
				Event:   event.Event{Time: time.Now()},
				Latency: time.Since(llmStart),
			},
			ReasoningModel:   legacy.Reasoning.Model,
			StructuringModel: legacy.Structuring.Model,
			PromptTokens:     usage.PromptTokens,
			CachedTokens:     usage.CachedTokens,
			CompletionTokens: usage.CompletionTokens,
			ReasoningTokens:  usage.ReasoningTokens,
			Cost:             usage.Cost,
		}).Msg("training generated")

	training.UserID = requestorProfile.UserID
	// description is now generated by LLM in the JSON schema
	// health influence would need to be parsed from reasoning text if needed

	// references are the used facts only (cycle 024, Q-008):
	// injected-but-uncited facts never become references.
	training.References = datatypes.NewJSONType(training.UsedKnowledge.References())
	training.FactIndices = nil

	training.Trajectory = &model.Trajectory{Steps: steps}
	if len(request) > 0 {
		training.Trajectory.Request = request
	}
	training.Trajectory.Summarize()
	if gym != nil {
		training.GymID = &gym.ID
		training.Gym = gym
	}
	// the persisted equipment is what the session itself uses: the gear
	// its programmed exercises require plus the modifiers actually
	// applied to its activities — never the gym's whole inventory or
	// every modifier the catalog carries.
	training.Equipment = mergeSelectedExerciseEquipment(training, usedActivityModifiers(training))
	training.Goals = effectiveGoals
	training.Muscles = actualMuscles
	// the stored request is the user's own prompt: the retrieval query
	// enriched with the derivation is an internal detail
	training.Request = originalPrompt

	for i := range training.Routines {
		training.Routines[i].Position = i
		for j := range training.Routines[i].Blocks {
			training.Routines[i].Blocks[j].Position = j
			for k := range training.Routines[i].Blocks[j].Activities {
				training.Routines[i].Blocks[j].Activities[k].Position = k
			}
		}
	}

	var snapshotIDs []string
	for i := range training.Routines {
		for j := range training.Routines[i].Blocks {
			for k := range training.Routines[i].Blocks[j].Activities {
				snapshotIDs = append(snapshotIDs,
					training.Routines[i].Blocks[j].Activities[k].ExerciseID)
			}
		}
	}
	localizer := newExerciseLocalizer(requestorProfile.Language, snapshotIDs)
	for i := range training.Routines {
		for j := range training.Routines[i].Blocks {
			for k := range training.Routines[i].Blocks[j].Activities {
				activity := &training.Routines[i].Blocks[j].Activities[k]
				var exercise model.Exercise
				if err := database.Knowledge.First(&exercise, "id = ?", activity.ExerciseID).Error; err != nil {
					log.Error().Err(err).Str("exercise", activity.ExerciseID).Msg("failed to query exercise from database")
				}
				snapshot := localizer.localize(exercise)
				activity.Name = snapshot.Name
				if exerciseJSON, err := json.Marshal(snapshot); err == nil {
					activity.Detail = exerciseJSON
				}
			}
		}
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&training).Error; err != nil {
			return err
		}
		for _, partnerUserID := range partnerUserIDs {
			partner := model.Partner{
				TrainingID: training.ID,
				UserID:     partnerUserID,
			}
			if err := tx.Create(&partner).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return training, nil
}

// appendResidualNotes records the residual judge violations on
// the served attempt's judge step (cycle 023, Q-004): the cap
// serves the best attempt, and the criterion it still violates is
// in its trajectory, never in silence.
func appendResidualNotes(steps []model.ModelStep, findings []pipeline.JudgeFinding) {
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].Step != string(pipeline.StepAdversarialJudge) {
			continue
		}
		payload := steps[i].DM.Data()
		payload.Notes = append(payload.Notes, llm.ResidualNotes(findings)...)
		steps[i].DM = datatypes.NewJSONType(payload)
		return
	}
}

// persistFailedTrajectory keeps the record of a generation attempt that
// produced no training: the steps the attempt ran and the error that
// ended it, so a retry streak stays auditable attempt by attempt. The
// write is best-effort: a persistence failure is logged and never masks
// the generation error the caller is about to receive.
func persistFailedTrajectory(request []byte, steps []model.ModelStep, errText string) {
	trajectory := model.Trajectory{Steps: steps, Error: errText}
	if len(request) > 0 {
		trajectory.Request = request
	}
	trajectory.Summarize()
	if err := database.DB.Create(&trajectory).Error; err != nil {
		log.Error().Err(err).Msg("failed to persist failed generation trajectory")
	}
}

// GetTrainings retrieves all trainings for a user.
func GetTrainings(userID uuid.UUID) ([]model.Training, error) {
	var trainings []model.Training
	err := database.DB.
		Preload("Gym").
		Preload("Routines", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks.Activities", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Trajectory.Steps", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Where("user_id = ? OR id IN (SELECT training_id FROM partners WHERE user_id = ?)", userID, userID).
		Order("(completed_at IS NOT NULL), COALESCE(completed_at, created_at) desc").
		Find(&trainings).Error
	if err != nil {
		return trainings, err
	}

	PopulateHasHealthSession(trainings, userID)
	return trainings, nil
}

// GetTrainingPartners returns partners for a training.
func GetTrainingPartners(userID uuid.UUID, trainingID string) ([]model.Partner, error) {
	var training model.Training
	if err := database.DB.First(&training, "id = ? AND (user_id = ? OR id IN (SELECT training_id FROM partners WHERE user_id = ?))", trainingID, userID, userID).Error; err != nil {
		return nil, ErrTrainingNotFound
	}

	var partners []model.Partner
	err := database.DB.Preload("User.Profile").Where("training_id = ?", trainingID).Find(&partners).Error
	return partners, err
}

// DeleteTraining deletes a training or removes partner association.
func DeleteTraining(userID uuid.UUID, trainingID string) (isOwner bool, err error) {
	var training model.Training
	if err := database.DB.First(&training, "id = ?", trainingID).Error; err != nil {
		return false, ErrTrainingNotFound
	}

	if training.UserID == userID {
		if err := database.DB.Delete(&training).Error; err != nil {
			return true, err
		}
		return true, nil
	}

	result := database.DB.Where("training_id = ? AND user_id = ?", trainingID, userID).Delete(&model.Partner{})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, ErrTrainingNotFound
	}
	return false, nil
}

// CompleteTraining marks a training as completed and records the calling user's feedback.
func CompleteTraining(userID uuid.UUID, trainingID string, message string, activityFeedback map[string]string, activityActuals map[string]model.ActivityActual, activityReports []string, completedIn *int, muscleChallenge map[string]int, jointPainMuscles []string) (*model.Training, error) {
	var training model.Training
	if err := database.DB.
		Preload("Gym").
		Preload("Routines", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks.Activities", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		First(&training, "id = ? AND (user_id = ? OR id IN (SELECT training_id FROM partners WHERE user_id = ?))", trainingID, userID, userID).Error; err != nil {
		return nil, ErrTrainingNotFound
	}

	activityActuals, err := validateActivityActuals(&training, activityActuals)
	if err != nil {
		return nil, err
	}
	if _, err := model.NormalizeMuscleChallenge(muscleChallenge); err != nil {
		return nil, err
	}
	if _, err := model.NormalizeMuscleList(jointPainMuscles); err != nil {
		return nil, err
	}

	now := clock.Now().UTC()
	training.CompletedAt = &now
	training.CompletedIn = completedIn

	if err := database.DB.Save(&training).Error; err != nil {
		return nil, err
	}

	// external sessions may already be synced: link them now instead of
	// waiting for the next health sync
	if err := linkHealthSessions(userID); err != nil {
		log.Error().Err(err).Msg("failed to link health sessions on completion")
	}

	// upsert per-user feedback
	activityFeedbackJSON, _ := json.Marshal(activityFeedback)
	if err := upsertTrainingFeedback(userID, training.ID, message, activityFeedbackJSON, marshalActivityActuals(activityActuals), muscleChallenge, jointPainMuscles); err != nil {
		return nil, err
	}
	if err := recordFeedbackSwapDeviations(&training, userID, activityActuals); err != nil {
		return nil, err
	}

	if len(activityReports) > 0 {
		for _, activityID := range activityReports {
			report := model.Report{
				Content:    "Flag",
				TrainingID: &training.ID,
				ActivityID: &activityID,
				UserID:     userID,
			}
			database.DB.Create(&report)
		}
	}

	// record proficiencies for submitting user only
	if err := recordUserProficiencies(&training, userID, activityFeedback, activityActuals); err != nil {
		log.Error().Err(err).Msg("failed to record proficiencies")
	}

	loadTrainingTrajectory(&training)

	return &training, nil
}

// UpdateTrainingFeedback updates feedback on an already-completed training for the calling user.
func UpdateTrainingFeedback(userID uuid.UUID, trainingID string, message string, activityFeedback map[string]string, activityActuals map[string]model.ActivityActual, completedIn *int, muscleChallenge map[string]int, jointPainMuscles []string) (*model.Training, error) {
	var training model.Training
	if err := database.DB.
		Preload("Gym").
		Preload("Routines", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks.Activities", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		First(&training, "id = ? AND (user_id = ? OR id IN (SELECT training_id FROM partners WHERE user_id = ?))", trainingID, userID, userID).Error; err != nil {
		return nil, ErrTrainingNotFound
	}

	if training.CompletedAt == nil {
		return nil, ErrTrainingNotCompleted
	}

	activityActuals, err := validateActivityActuals(&training, activityActuals)
	if err != nil {
		return nil, err
	}
	if _, err := model.NormalizeMuscleChallenge(muscleChallenge); err != nil {
		return nil, err
	}
	if _, err := model.NormalizeMuscleList(jointPainMuscles); err != nil {
		return nil, err
	}

	if completedIn != nil {
		training.CompletedIn = completedIn
		if err := database.DB.Model(&training).Update("completed_in", completedIn).Error; err != nil {
			return nil, err
		}
		// the inferred training window moved: retry the external link
		if err := linkHealthSessions(userID); err != nil {
			log.Error().Err(err).Msg("failed to link health sessions on feedback update")
		}
	}

	// upsert per-user feedback
	activityFeedbackJSON, _ := json.Marshal(activityFeedback)
	if err := upsertTrainingFeedback(userID, training.ID, message, activityFeedbackJSON, marshalActivityActuals(activityActuals), muscleChallenge, jointPainMuscles); err != nil {
		return nil, err
	}
	if err := recordFeedbackSwapDeviations(&training, userID, activityActuals); err != nil {
		return nil, err
	}

	// delete old proficiencies for this user+training, then re-record.
	// An update without actuals leaves the stored record standing,
	// so proficiency re-reads it instead of losing a recorded swap.
	proficiencyActuals := activityActuals
	if proficiencyActuals == nil {
		if stored, err := GetUserFeedback(userID, training.ID.String()); err == nil && stored != nil {
			proficiencyActuals = stored.Actuals()
		}
	}
	database.DB.Where("training_id = ? AND user_id = ?", training.ID, userID).Delete(&model.Proficiency{})
	if err := recordUserProficiencies(&training, userID, activityFeedback, proficiencyActuals); err != nil {
		log.Error().Err(err).Msg("failed to record proficiencies")
	}

	loadTrainingTrajectory(&training)

	return &training, nil
}

// loadTrainingTrajectory fills the training's trajectory (with its
// ordered steps) for endpoints returning the training after a write,
// where the initial fetch skipped preloads to keep Save side-effect free.
func loadTrainingTrajectory(training *model.Training) {
	var trajectory model.Trajectory
	if err := database.DB.
		Preload("Steps", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Where("training_id = ?", training.ID).
		First(&trajectory).Error; err != nil {
		log.Error().Err(err).Str("training", training.ID.String()).Msg("failed to load training trajectory")
		return
	}
	trajectory.Summarize()
	training.Trajectory = &trajectory
}

// validateActivityActuals checks that every recorded actual names
// an activity of the training and carries no negative value. A
// swapped actual (cycle 043) names a performed catalog exercise:
// the ID must exist in the knowledge catalog, a swap never
// combines with skipped, and the performed dose is explicit, so
// reps or duration must be present. A swap to the proposed
// exercise itself normalizes away. The returned map is the
// record to store; the input is never mutated.
func validateActivityActuals(
	training *model.Training,
	actuals map[string]model.ActivityActual,
) (map[string]model.ActivityActual, error) {
	if len(actuals) == 0 {
		return actuals, nil
	}
	proposed := make(map[string]string)
	for _, routine := range training.Routines {
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				proposed[activity.ID] = activity.ExerciseID
			}
		}
	}
	normalized := make(map[string]model.ActivityActual, len(actuals))
	var swappedIDs []string
	for activityID, actual := range actuals {
		proposedID, known := proposed[activityID]
		if !known {
			return nil, ErrInvalidActivityActuals
		}
		if actual.Reps != nil && *actual.Reps < 0 {
			return nil, ErrInvalidActivityActuals
		}
		if actual.Duration != nil && *actual.Duration < 0 {
			return nil, ErrInvalidActivityActuals
		}
		if actual.WeightKg != nil && *actual.WeightKg < 0 {
			return nil, ErrInvalidActivityActuals
		}
		if actual.Rest != nil && *actual.Rest < 0 {
			return nil, ErrInvalidActivityActuals
		}
		if actual.ExerciseID == proposedID {
			actual.ExerciseID = ""
		}
		if actual.ExerciseID != "" {
			if actual.Skipped {
				return nil, ErrInvalidActivityActuals
			}
			if actual.Reps == nil && actual.Duration == nil {
				return nil, ErrInvalidActivityActuals
			}
			swappedIDs = append(swappedIDs, actual.ExerciseID)
		}
		normalized[activityID] = actual
	}
	if len(swappedIDs) > 0 {
		var found []string
		if err := database.Knowledge.Model(&model.Exercise{}).
			Where("id IN ?", swappedIDs).Pluck("id", &found).Error; err != nil {
			return nil, fmt.Errorf("validate performed exercises: %w", err)
		}
		known := make(map[string]bool, len(found))
		for _, id := range found {
			known[id] = true
		}
		for _, id := range swappedIDs {
			if !known[id] {
				return nil, ErrInvalidActivityActuals
			}
		}
	}
	return normalized, nil
}

// loadCompletedTrainings loads the latest completed
// trainings of one user, most recent first, with routines,
// blocks, and activities. A zero since reads no age limit:
// the long anchor window (cycle 079). A set since bounds the
// recent window.
func loadCompletedTrainings(
	userID uuid.UUID,
	since time.Time,
	limit int,
) ([]model.Training, error) {
	query := database.DB.
		// trajectory steps carry the recorded load targets
		// with scaling provenance (cycle 085), so anchor
		// extraction reads the brake behind a scaled serve.
		Preload("Trajectory.Steps", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks.Activities", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Where("user_id = ? AND completed_at IS NOT NULL", userID)
	if !since.IsZero() {
		query = query.Where("completed_at > ?", since)
	}
	var trainings []model.Training
	if err := query.Order("completed_at desc").
		Limit(limit).Find(&trainings).Error; err != nil {
		return nil, err
	}
	return trainings, nil
}

// recentExclusions is the recent-window exclusion list the
// retrieval pool reads (cycle 064): favorite exercises are
// exempt, so a favorite performed recently stays selectable
// and its progression compounds on re-exposure instead of
// rotating away for the whole window. Anchored exercises
// under a fresh challenge 0 exempt the same way (cycle 079).
// The recent list the generation request carries is
// unchanged; only the pool exclusion narrows. Type,
// equipment, and proficiency rules in retrieval apply to
// exempt exercises exactly as before.
func recentExclusions(recentIDs, favoriteIDs []string) []string {
	if len(favoriteIDs) == 0 {
		return recentIDs
	}
	favorites := make(map[string]bool, len(favoriteIDs))
	for _, id := range favoriteIDs {
		favorites[id] = true
	}
	exclusions := make([]string, 0, len(recentIDs))
	for _, id := range recentIDs {
		if !favorites[id] {
			exclusions = append(exclusions, id)
		}
	}
	return exclusions
}

// recentPerformedExerciseIDs extracts the swapped performed
// exercise IDs from the user's recent feedback actuals
// (cycle 043), so a substitute performed recently is excluded
// from retrieval like any recent exercise.
func recentPerformedExerciseIDs(userID uuid.UUID, since time.Time) []string {
	var rows []struct{ ActivityActuals []byte }
	database.DB.Raw(`
		SELECT tf.activity_actuals
		FROM training_feedbacks tf
		JOIN trainings t ON t.id = tf.training_id
		WHERE tf.user_id = ? AND t.completed_at > ? AND t.completed_at IS NOT NULL
	`, userID, since).Scan(&rows)
	seen := make(map[string]bool)
	var ids []string
	for _, row := range rows {
		var actuals map[string]model.ActivityActual
		if err := json.Unmarshal(row.ActivityActuals, &actuals); err != nil {
			continue
		}
		for _, actual := range actuals {
			if actual.ExerciseID != "" && !seen[actual.ExerciseID] {
				seen[actual.ExerciseID] = true
				ids = append(ids, actual.ExerciseID)
			}
		}
	}
	sort.Strings(ids)
	return ids
}

// feedbackSwapReason marks the plan deviations derived from
// owner feedback (cycle 043), so a re-save replaces exactly
// that set and never the shuffle or safety record.
const feedbackSwapReason = "feedback"

// deriveFeedbackSwapDeviations recomputes the feedback-derived
// swap deviations of a plan training from the owner's actuals:
// one deviation per swapped slot, deduplicated, in slot order.
// Deviations recorded at generation or shuffle stand.
func deriveFeedbackSwapDeviations(
	training *model.Training,
	actuals map[string]model.ActivityActual,
) []model.PlanDeviation {
	kept := make([]model.PlanDeviation, 0, len(training.PlanDeviations.Data()))
	for _, deviation := range training.PlanDeviations.Data() {
		if deviation.Reason != feedbackSwapReason {
			kept = append(kept, deviation)
		}
	}
	seen := make(map[string]bool)
	var derived []model.PlanDeviation
	for _, routine := range training.Routines {
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				actual, recorded := actuals[activity.ID]
				if !recorded || activity.PlanSlotID == "" ||
					!actual.Swapped(activity.ExerciseID) {
					continue
				}
				key := activity.PlanSlotID + "\x00" + actual.ExerciseID
				if seen[key] {
					continue
				}
				seen[key] = true
				derived = append(derived, model.PlanDeviation{
					SlotID:        activity.PlanSlotID,
					ExerciseID:    activity.ExerciseID,
					Kind:          model.PlanDeviationSwap,
					Reason:        feedbackSwapReason,
					ReplacementID: actual.ExerciseID,
				})
			}
		}
	}
	sort.Slice(derived, func(i, j int) bool {
		if derived[i].SlotID != derived[j].SlotID {
			return derived[i].SlotID < derived[j].SlotID
		}
		return derived[i].ReplacementID < derived[j].ReplacementID
	})
	return append(kept, derived...)
}

// recordFeedbackSwapDeviations stores the derived deviations
// for a plan training. Only the owner's feedback writes them,
// mirroring the owner-only plan shuffle: the plan is never
// shared, and a partner's performed record is their own. A nil
// actuals payload leaves the stored record untouched, as the
// feedback upsert does.
func recordFeedbackSwapDeviations(
	training *model.Training,
	userID uuid.UUID,
	actuals map[string]model.ActivityActual,
) error {
	if training.PlanID == nil || training.UserID != userID || actuals == nil {
		return nil
	}
	deviations := deriveFeedbackSwapDeviations(training, actuals)
	if err := database.DB.Model(&model.Training{}).
		Where("id = ?", training.ID).
		Update("plan_deviations", datatypes.NewJSONType(deviations)).Error; err != nil {
		return err
	}
	training.PlanDeviations = datatypes.NewJSONType(deviations)
	return nil
}

// marshalActivityActuals encodes the actuals for storage. A nil map
// stays nil, so an update that carries no actuals leaves the stored
// record untouched.
func marshalActivityActuals(actuals map[string]model.ActivityActual) []byte {
	if actuals == nil {
		return nil
	}
	data, _ := json.Marshal(actuals)
	return data
}

// upsertTrainingFeedback creates or updates a per-user feedback row.
// The conditional columns follow the activity-actuals rule: a nil
// payload leaves the stored value untouched on conflict, a non-nil
// one (empty included) replaces it. Challenge stores deviations
// only; joint pain stores the deduplicated canonical list.
func upsertTrainingFeedback(userID, trainingID uuid.UUID, message string, activityFeedbackJSON, activityActualsJSON []byte, muscleChallenge map[string]int, jointPainMuscles []string) error {
	challenge, err := model.NormalizeMuscleChallenge(muscleChallenge)
	if err != nil {
		return err
	}
	jointPain, err := model.NormalizeMuscleList(jointPainMuscles)
	if err != nil {
		return err
	}
	fb := model.TrainingFeedback{
		TrainingID:       trainingID,
		UserID:           userID,
		Message:          message,
		ActivityFeedback: activityFeedbackJSON,
		ActivityActuals:  activityActualsJSON,
	}
	if challenge != nil {
		fb.MuscleChallenge = datatypes.NewJSONType(challenge)
	}
	if jointPain != nil {
		fb.JointPainMuscles = datatypes.NewJSONType(jointPain)
	}
	columns := []string{"message", "activity_feedback", "updated_at"}
	if activityActualsJSON != nil {
		columns = append(columns, "activity_actuals")
	}
	if challenge != nil {
		columns = append(columns, "muscle_challenge")
	}
	if jointPain != nil {
		columns = append(columns, "joint_pain_muscles")
	}
	return database.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "training_id"}, {Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns(columns),
	}).Create(&fb).Error
}

// GetUserFeedback returns the calling user's feedback for a training, or nil if none exists.
func GetUserFeedback(userID uuid.UUID, trainingID string) (*model.TrainingFeedback, error) {
	var fb model.TrainingFeedback
	if err := database.DB.First(&fb, "training_id = ? AND user_id = ?", trainingID, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &fb, nil
}

func recordUserProficiencies(training *model.Training, userID uuid.UUID, activityFeedback map[string]string, activityActuals map[string]model.ActivityActual) error {
	var allExercises []model.Exercise
	if err := database.Knowledge.Find(&allExercises).Error; err != nil {
		return err
	}
	exerciseMap := exerciseMapWithMerges(allExercises)

	var allModifiers []model.Modifier
	if err := database.Knowledge.Find(&allModifiers).Error; err != nil {
		return err
	}
	modifierMap := make(map[string]*model.Modifier, len(allModifiers))
	for i := range allModifiers {
		modifierMap[allModifiers[i].ID] = &allModifiers[i]
	}

	return RecordProficiencies(userID, training.ID, training.Activities(), activityFeedback, activityActuals, exerciseMap, modifierMap)
}

// AddTrainingPartner adds a partner to an existing training.
func AddTrainingPartner(userID uuid.UUID, trainingID, partnerStr string) error {
	var training model.Training
	if err := database.DB.First(&training, "id = ? AND user_id = ?", trainingID, userID).Error; err != nil {
		return ErrTrainingNotFound
	}
	if training.PlanID != nil {
		return ErrAccessDenied
	}

	partnerID, err := uuid.Parse(partnerStr)
	if err != nil {
		return err
	}
	var partnerUser model.User
	if err := database.DB.First(&partnerUser, "id = ?", partnerID).Error; err != nil {
		return ErrUserNotFound
	}

	if partnerUser.ID == training.UserID {
		return ErrCannotAddSelf
	}

	partner := model.Partner{
		TrainingID: training.ID,
		UserID:     partnerUser.ID,
	}
	if err := database.DB.Create(&partner).Error; err != nil {
		return ErrPartnerExists
	}
	return nil
}

// CopyTraining deep copies a training to another user.
func CopyTraining(userID uuid.UUID, trainingID, targetStr string) (*model.Training, error) {
	var source model.Training
	if err := database.DB.
		Preload("Routines", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks.Activities", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		First(&source, "id = ?", trainingID).Error; err != nil {
		return nil, ErrTrainingNotFound
	}

	canAccess := source.UserID == userID
	if !canAccess {
		var partner model.Partner
		err := database.DB.First(&partner, "training_id = ? AND user_id = ?", trainingID, userID).Error
		canAccess = err == nil
	}
	if !canAccess {
		return nil, ErrAccessDenied
	}

	targetID, err := uuid.Parse(targetStr)
	if err != nil {
		return nil, err
	}
	if source.PlanID != nil && targetID != source.UserID {
		return nil, ErrAccessDenied
	}
	var targetUser model.User
	if err := database.DB.First(&targetUser, "id = ?", targetID).Error; err != nil {
		return nil, ErrUserNotFound
	}

	clone := source.Clone(targetUser.ID)

	if err := database.DB.Create(&clone).Error; err != nil {
		return nil, err
	}

	return &clone, nil
}

// filterApplicableModifiers returns only modifiers whose patterns match at least one exercise ID.
func filterApplicableModifiers(modifiers []model.Modifier, exercises []model.Exercise) []model.Modifier {
	if len(modifiers) == 0 || len(exercises) == 0 {
		return nil
	}

	var applicable []model.Modifier
	for _, mod := range modifiers {
		if modifierMatchesAnyExercise(mod, exercises) {
			applicable = append(applicable, mod)
		}
	}
	return applicable
}

// usedActivityModifiers collects the modifier IDs the generated
// program actually applies to its activities, in first-use order.
func usedActivityModifiers(training *model.Training) []string {
	seen := make(map[string]bool)
	var used []string
	for _, r := range training.Routines {
		for _, b := range r.Blocks {
			for _, a := range b.Activities {
				for _, m := range a.Modifiers {
					if m != "" && !seen[m] {
						seen[m] = true
						used = append(used, m)
					}
				}
			}
		}
	}
	return used
}

// mergeSelectedExerciseEquipment appends to equipmentIDs any gear the
// training's selected exercises require but the declared list omits, so the
// persisted record never silently drops equipment the session actually
// needs. When nothing is missing the list is returned unchanged.
// servedMuscles is the impacted-muscle label set of a served
// session: exactly the union of the catalogued muscles (primary
// and secondary as declared) of its work exercises, sorted for
// a stable record. Intent never leaks in and no served muscle
// is dropped (cycle 041).
func servedMuscles(training *model.Training, exerciseMuscles map[string][]string) []string {
	set := make(map[string]bool)
	for _, activity := range training.Activities() {
		for _, muscle := range exerciseMuscles[activity.ExerciseID] {
			set[muscle] = true
		}
	}
	muscles := make([]string, 0, len(set))
	for muscle := range set {
		muscles = append(muscles, muscle)
	}
	sort.Strings(muscles)
	return muscles
}

func mergeSelectedExerciseEquipment(training *model.Training, equipmentIDs []string) []string {
	declared := make(map[string]bool, len(equipmentIDs))
	for _, id := range equipmentIDs {
		declared[id] = true
	}
	seen := make(map[string]bool)
	var exerciseIDs []string
	for _, r := range training.Routines {
		for _, b := range r.Blocks {
			for _, a := range b.Activities {
				if a.ExerciseID == "" || seen[a.ExerciseID] {
					continue
				}
				seen[a.ExerciseID] = true
				exerciseIDs = append(exerciseIDs, a.ExerciseID)
			}
		}
	}
	if len(exerciseIDs) == 0 {
		return equipmentIDs
	}
	var exercises []model.Exercise
	if err := database.Knowledge.Where("id IN ?", exerciseIDs).Find(&exercises).Error; err != nil {
		log.Warn().Err(err).Msg("equipment coverage: failed to load selected exercises")
		return equipmentIDs
	}
	merged := append([]string{}, equipmentIDs...)
	for _, ex := range exercises {
		for _, eq := range ex.Equipment {
			if !declared[eq] {
				declared[eq] = true
				merged = append(merged, eq)
				log.Debug().Str("exercise", ex.ID).Str("equipment", eq).Msg("equipment coverage: merged undeclared gear")
			}
		}
	}
	return merged
}

func modifierMatchesAnyExercise(mod model.Modifier, exercises []model.Exercise) bool {
	for _, pattern := range mod.Patterns {
		re, err := regexp.Compile(pattern)
		if err != nil {
			continue
		}
		for _, ex := range exercises {
			if re.MatchString(ex.ID) && !modifierAntipatternMatch(mod, ex.ID) {
				return true
			}
		}
	}
	return false
}

func modifierAntipatternMatch(mod model.Modifier, exerciseID string) bool {
	for _, anti := range mod.Antipatterns {
		if re, err := regexp.Compile(anti); err == nil && re.MatchString(exerciseID) {
			return true
		}
	}
	return false
}

// stripWeightModifier removes the "weight" modifier from a slice since it's auto-attached post-generation.
func stripWeightModifier(modifiers []model.Modifier) []model.Modifier {
	result := make([]model.Modifier, 0, len(modifiers))
	for _, m := range modifiers {
		if m.ID != WeightModifier {
			result = append(result, m)
		}
	}
	return result
}

// UserCanAccessTraining checks if a user is the owner of or a partner on a training.
func UserCanAccessTraining(userID uuid.UUID, trainingID string) bool {
	var training model.Training
	if err := database.DB.Select("user_id").First(&training, "id = ?", trainingID).Error; err != nil {
		return false
	}
	if training.UserID == userID {
		return true
	}
	var partner model.Partner
	return database.DB.First(&partner, "training_id = ? AND user_id = ?", trainingID, userID).Error == nil
}

// elementExerciseIDs returns every catalog exercise an element
// correlated to: its own reading plus each alternative, in mention
// order, so the injection can serve whichever reading resolution
// pins.
func elementExerciseIDs(element pipeline.ExplicitElement) []string {
	var ids []string
	if element.Matched && element.ExerciseID != "" {
		ids = append(ids, element.ExerciseID)
	}
	for _, alt := range element.Alternatives {
		if alt.Matched && alt.ExerciseID != "" {
			ids = append(ids, alt.ExerciseID)
		}
	}
	return ids
}
