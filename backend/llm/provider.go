package llm

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

var (
	ErrLLMQuery     = errors.New("llm query failed")
	ErrLLMTruncated = errors.New("llm response truncated")
	ErrLLMUnmarshal = errors.New("llm unmarshal failed")
)

// methodologyCoverage counts how many work exercises are compatible with each methodology.
// an exercise is compatible when the methodology declaration
// admits it as work (cycle 049 loaded mobility included).
func methodologyCoverage(exercises []model.Exercise, methodologies []model.Methodology) map[string]int {
	counts := make(map[string]int, len(methodologies))
	for _, m := range methodologies {
		work := m.GetWork()
		for _, ex := range exercises {
			if work.AdmitsWorkExercise(ex) {
				counts[m.ID]++
			}
		}
	}
	return counts
}

// muscleCoverage counts how many exercises in the (already equipment-filtered) work pool
// train each muscle. the strategy node uses this to avoid nominating primary muscles the
// available equipment can't actually service (e.g. no hinge/glute options with only a bar).
func muscleCoverage(exercises []model.Exercise) map[string]int {
	counts := make(map[string]int)
	for _, ex := range exercises {
		for _, muscle := range ex.Muscles {
			counts[muscle]++
		}
	}
	return counts
}

type Stage string

const (
	StageReasoning Stage = "reasoning"
)

var reasoningProviders = []LLM{}

type TrainingGenerationRequest struct {
	Profiles             []model.Profile
	Goals                []model.Goal
	WorkExercises        []model.Exercise
	WarmupExercises      []model.Exercise
	CooldownExercises    []model.Exercise
	PinnedExercises      []model.Exercise // explicit-program pins, subset of WorkExercises
	EquipmentIDs         []string
	Modifiers            []model.Modifier
	ModifierVariants     map[string][]float64
	FavoriteExercises    []model.Exercise
	FavoriteEquipmentIDs []string
	Methodology          *model.Methodology
	// DeclaredMethodology and DeclaredType are what the user
	// set outside the prompt, captured before derivation filled
	// the gaps (cycle 041). DeclaredKnown marks the capture: a
	// caller that supplies it owns provenance, and an empty
	// declared value means Auto, never preselected. Callers
	// that do not supply it keep the legacy capture from the
	// request fields at DAG entry.
	DeclaredMethodology string
	DeclaredType        string
	// DeclaredMuscles are the target muscles the user
	// preselected, captured with the same provenance (cycle
	// 060). Muscles the derivation inferred never enter it.
	DeclaredMuscles []string
	DeclaredKnown   bool
	Methodologies   []model.Methodology
	Muscles         []string // user-selected target muscles, empty when not specified
	// StillSoreMuscles are the muscle groups the user declared
	// still sore at generation start (cycle 025), canonical group
	// IDs. Empty means no declaration: the generation behaves
	// exactly as before the cycle.
	StillSoreMuscles []string
	UserPrompt       string
	Duration         int
	RecentTrainings  []model.Training
	RecentFeedback   map[uuid.UUID]model.TrainingFeedback
	// AnchorTrainings and AnchorFeedback are the long anchor
	// window (cycle 079): the last 24 completed sessions with
	// no age limit, for anchor, rating, and avoid extraction
	// only. History state, challenge, joint pain, and load
	// state keep the recent window. Empty falls back to the
	// recent window.
	AnchorTrainings []model.Training
	AnchorFeedback  map[uuid.UUID]model.TrainingFeedback
	// Knowledge is the mapped context/facts pipeline (cycle 024):
	// facts filtered and capped per node, small-vocabulary context.
	Knowledge NodeKnowledge
	// Tracker accumulates knowledge provenance across the derive
	// pre-step and the DAG; nil creates a fresh one in the DAG.
	Tracker            *KnowledgeTracker
	SkipWarmupCooldown bool
	HealthSnapshot     *model.HealthSnapshot
	RecentHR           map[uuid.UUID]*model.HealthExerciseSession
	RecentExerciseIDs  []string
	// RecentCatalog resolves the exercises of the recent
	// trainings against the catalog for the load-state
	// derivation (cycle 031), whatever pool generation retrieved.
	// PartnerGeneration marks the request boundary for load
	// restraint: partner generation derives no restraint, the
	// same boundary the health snapshot follows (Q-009). Solo
	// generation restrains by default.
	RecentCatalog     []model.Exercise
	PartnerGeneration bool
	// LoadClasses are the declared load classes from the
	// knowledge database (cycle 037). The service fails loud
	// when the table cannot be read or is empty (cycle 041);
	// an empty slice here declares no load targets.
	LoadClasses []model.LoadClass

	// FreeText, when non-empty, marks the request as prompt-analyzed: the derive
	// params pre-step deduces the tuning parameters from the raw prompt
	// (and the distilled text of any linked articles) before the other layers.
	// the derivation only fills the parameters the request left unset.
	FreeText       string
	Articles       []string
	AllGoals       []model.Goal // full goal catalog, to resolve derived goal IDs
	ValidMuscles   []string     // muscle IDs the derivation may output
	ValidEquipment []string     // equipment IDs the derivation may output
	// Type is the requested training Type; empty means no Type
	// is set and the pick-type step chooses one.
	Type string
	// Flags are the requested transversal traits.
	Flags []string
	// ValidTypes and ValidFlags are the Type and Flags vocabularies
	// the derivation may output.
	ValidTypes []model.ExerciseType
	ValidFlags []model.ExerciseFlag
	// PoolDimensions names the retrieval dimensions that narrowed
	// the work pool (muscles, flags, type, methodology), and
	// DerivedPoolDimensions the subset derivation filled rather
	// than the user declaring (cycle 077). The service owns the
	// provenance: a type the pick-type step chose never narrowed
	// retrieval and never enters the list, and a derived
	// dimension the service already dropped leaves it. Callers
	// that supply neither keep the legacy reading: every set
	// dimension counts as declared.
	PoolDimensions        []string
	DerivedPoolDimensions []string
	// PoolCandidates returns the catalog exercises retrieval
	// would serve with one pool dimension relaxed, so the
	// servable-pool diagnosis counts a retrieval relaxation
	// through the same servable predicates the loop reads
	// (cycle 077). Nil leaves retrieval relaxations unmeasured.
	PoolCandidates func(dimension string) ([]model.Exercise, error)
	// Derived caches the derivation across generator retries: the pre-step
	// fills it on first run, later attempts reuse it without a new LLM call
	Derived *pipeline.DerivedParams
	// DerivedStep carries the derivation step when the service layer derived
	// upfront (so the generated execution still reports the pre-step)
	DerivedStep *model.ModelStep
	// GymPrompt is the per-gym prompt part (cycle 022, Q-001),
	// composed server-side after the request part and ranked below
	// it. Empty when no gym prompt applies (none stored, opt-out).
	GymPrompt string
	// ElementCatalog carries the catalog exercises behind matched
	// elements the pool may not serve, so a hard floor can
	// substitute same-muscle work. Correlator correlates extracted
	// mentions against the knowledge alias rows when the DAG runs
	// the derivation itself.
	ElementCatalog []model.Exercise
	Correlator     pipeline.MentionCorrelator
	// RetryFeedback describes why the previous generation attempt for
	// this same request failed, in the words of the stage that rejected
	// it. The selection and load nodes receive it as an explicit
	// correction note; empty on the first attempt. Without it a retry
	// re-rolls the same models on the same prompts and repeats the
	// same failure.
	RetryFeedback string
	// Resume carries the completed node results of a previous
	// attempt, so a finalization loop-back re-runs only the
	// restart node and the nodes downstream of it, reusing the
	// upstream results as they stand. The service owns one resume
	// per generation and passes the same pointer on every attempt;
	// GenTrainingDAG fills it in as nodes complete, including on
	// failure, and reads it back when RestartNode is set. Nil
	// means a fresh generation: every node runs.
	Resume *TrainingDAGResume
	// Conversation is the one server-issued conversation of
	// the generation, opened by the generation entry and
	// reused across attempts. Nil runs single queries.
	Conversation *GenerationConversation
	// RestartNode names the DAG node a loop-back attempt restarts
	// from, chosen by the decision model ranking the nodes of the
	// failed attempt. Empty re-runs the whole DAG.
	RestartNode pipeline.GenerationStep
}

// reasoning effort levels, as understood by openrouter.
// gemini 3.x models snap unsupported levels to the nearest one they know and have
// thinking enabled by default, so effortMinimal is the floor — not an off switch.
const (
	effortMinimal = "minimal"
	effortLow     = "low"
	effortMedium  = "medium"
)

// queryOpts carries the per-call knobs. grouped rather than passed positionally
// because effort/schema are set on a minority of the call sites.
type queryOpts struct {
	// ctx carries the caller's cancellation (a user cancelling a
	// generation): a nil ctx means the call is not cancellable and
	// only the timeout applies.
	ctx context.Context
	// conversation is the generation conversation this query
	// binds to, passed explicitly by the node. nil means a
	// single query outside a generation.
	conversation *GenerationConversation
	temperature  float64
	maxTokens    int
	topP         float64
	effort       string
	schema       *model.JSONSchemaFormat
	timeout      time.Duration
}

// LLM defines the interface for language model providers.
// the returned step carries model, prompt, output and usage, so callers record it as is.
type LLM interface {
	query(prompt model.LLMPrompt, opts queryOpts) (model.LLMStep, error)
}

// ValidateProviders checks that the reasoning pool has at least one provider.
// call at startup to fail fast instead of on first request.
func ValidateProviders() error {
	if len(reasoningProviders) == 0 {
		return fmt.Errorf("no LLM providers configured for reasoning stage")
	}
	return nil
}

// getLLM selects a provider from the reasoning pool.
// if modelName is non-empty, returns that specific provider (for retry consistency).
// otherwise picks randomly from the pool.
func getLLM(stage Stage, modelName string) LLM {
	pool := reasoningProviders
	if len(pool) == 0 {
		log.Fatal().Str("stage", string(stage)).Msg("no LLMs available for stage")
	}
	if modelName != "" {
		for _, p := range pool {
			if oai, ok := p.(*OpenAI); ok && oai.model == modelName {
				return p
			}
		}
		log.Warn().Str("stage", string(stage)).Str("model", modelName).Msg("requested model not found in pool, falling back to random")
	}
	return pool[rand.Intn(len(pool))]
}

type FlowGenerationRequest struct {
	Profile           model.Profile
	Muscles           []string
	MusclesFromRecent bool
	Exercises         []model.Exercise
	Knowledge         NodeKnowledge
	// MobilityContext is the shared mobility methodology context
	// the flow nodes may read (Q-010); nil when unavailable.
	MobilityContext    *model.KnowledgeContext
	UserPrompt         string
	Duration           int // minutes
	CorrectionHint     string
	LastReasoningModel string
	// CorrectionNode names the single node the CorrectionHint is
	// addressed to on a retry; empty means the hint goes to the nodes
	// that can act on it (selection and programming), the training
	// pattern for RetryFeedback. The service sets it from the failed
	// node named in the previous attempt's error.
	CorrectionNode pipeline.GenerationStep
	// Conversation is the one server-issued conversation of
	// the generation, opened by the generation entry and
	// reused across attempts. Nil runs single queries.
	Conversation *GenerationConversation

	// Resume carries the completed node results of a previous
	// attempt, so a retry re-runs only the failed node and the nodes
	// downstream of it (FR-006). The service owns one resume per
	// generation and passes the same pointer on every attempt;
	// GenFlowDAG fills it in as nodes complete, including on
	// failure, and reads it back on the next attempt. Nil means a
	// fresh generation: every node runs.
	Resume *FlowDAGResume

	// Jev-node inputs for the flow DAG, filled by the service.
	HealthSnapshot  *model.HealthSnapshot
	RecentTrainings []model.Training
	RecentFeedback  map[uuid.UUID]model.TrainingFeedback
	RecentHR        map[uuid.UUID]*model.HealthExerciseSession
	RecentFlows     []model.FlowSession
}

// flowLLMOutput mirrors the LLM-facing schema: the flat poses slice
// the PROGRAM_FLOW node emits under the strict FlowSessionSchema.
type flowLLMOutput struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	FactIDs     []string         `json:"fact_ids"`
	FactIndices []int            `json:"fact_indices"`
	Poses       []model.FlowPose `json:"poses"`
}
