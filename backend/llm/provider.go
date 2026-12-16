package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/llm/prompt"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

var (
	ErrLLMQuery     = errors.New("llm query failed")
	ErrLLMTruncated = errors.New("llm response truncated")
	ErrLLMUnmarshal = errors.New("llm unmarshal failed")
)

// methodologyCoverage counts how many work exercises are compatible with each methodology.
// an exercise is compatible if its mobility scope matches the methodology's.
func methodologyCoverage(exercises []model.Exercise, methodologies []model.Methodology) map[string]int {
	counts := make(map[string]int, len(methodologies))
	for _, m := range methodologies {
		work := m.GetWork()
		for _, ex := range exercises {
			if ex.IsMobility == work.MobilityOnly {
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
	StageReasoning   Stage = "reasoning"
	StageStructuring Stage = "structuring"

	maxStructuringRetries = 1
)

var (
	reasoningProviders   = []LLM{}
	structuringProviders = []LLM{}
)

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
	Methodologies        []model.Methodology
	Muscles              []string // user-selected target muscles, empty when not specified
	UserPrompt           string
	Duration             int
	RecentTrainings      []model.Training
	RecentFeedback       map[uuid.UUID]model.TrainingFeedback
	Facts                []model.Fact
	SkipWarmupCooldown   bool
	CalibrationGaps      map[string]int
	HealthSnapshot       *model.HealthSnapshot
	RecentHR             map[uuid.UUID]*model.HealthExerciseSession
	RecentExerciseIDs    []string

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
	// Derived caches the derivation across generator retries: the pre-step
	// fills it on first run, later attempts reuse it without a new LLM call
	Derived *pipeline.DerivedParams
	// DerivedStep carries the derivation step when the service layer derived
	// upfront (so the generated execution still reports the pre-step)
	DerivedStep *model.ModelStep
	// RetryFeedback describes why the previous generation attempt for
	// this same request failed, in the words of the stage that rejected
	// it. The selection and load nodes receive it as an explicit
	// correction note; empty on the first attempt. Without it a retry
	// re-rolls the same models on the same prompts and repeats the
	// same failure.
	RetryFeedback string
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
	ctx         context.Context
	temperature float64
	maxTokens   int
	topP        float64
	effort      string
	schema      *model.JSONSchemaFormat
	timeout     time.Duration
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

// getLLM selects a provider from the specified stage pool.
// if modelName is non-empty, returns that specific provider (for retry consistency).
// otherwise picks randomly from the stage's pool.
func getLLM(stage Stage, modelName string) LLM {
	pool := reasoningProviders
	if stage == StageStructuring {
		pool = structuringProviders
	}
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
	Profile              model.Profile
	Muscles              []string
	MusclesFromRecent    bool
	Exercises            []model.Exercise
	Facts                []model.Fact
	UserPrompt           string
	Duration             int // minutes
	CorrectionHint       string
	LastReasoningModel   string
	LastStructuringModel string // GenFlow only; dies with it
	// CorrectionNode names the single node the CorrectionHint is
	// addressed to on a retry; empty means the hint goes to the nodes
	// that can act on it (selection and programming), the training
	// pattern for RetryFeedback. The service sets it from the failed
	// node named in the previous attempt's error.
	CorrectionNode pipeline.GenerationStep

	// Jev-node inputs for the flow DAG, filled by the service.
	HealthSnapshot  *model.HealthSnapshot
	RecentTrainings []model.Training
	RecentFeedback  map[uuid.UUID]model.TrainingFeedback
	RecentHR        map[uuid.UUID]*model.HealthExerciseSession
	RecentFlows     []model.FlowSession
}

// flowLLMOutput mirrors the LLM-facing schema: flat poses slice for unmarshaling structuring output.
type flowLLMOutput struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	FactIndices []int            `json:"fact_indices"`
	Poses       []model.FlowPose `json:"poses"`
}

// GenFlow generates a personalized flow/yoga/stretching session using the same two-stage approach
// as GenTraining: reasoning at high temp, then deterministic schema extraction.
func GenFlow(req FlowGenerationRequest) (*model.FlowSession, []model.ModelStep, error) {
	var steps []model.ModelStep
	pushStep := func(name string, step model.ModelStep) {
		step.Step = name
		step.Position = len(steps)
		steps = append(steps, step)
	}

	// stage 1: reasoning — creative flow design
	reasoningUserMessage := prompt.GenFlowReasoning(
		req.Profile,
		req.Muscles,
		req.MusclesFromRecent,
		req.Exercises,
		req.Facts,
		req.UserPrompt,
		req.Duration,
	)
	if req.CorrectionHint != "" {
		reasoningUserMessage += "\n\nCORRECTION (previous attempt failed server-side validation): " + req.CorrectionHint + ". Fix this issue and regenerate."
	}

	reasoningPrompt := model.LLMPrompt{
		System: prompt.FlowReasoningSystem(),
		User:   reasoningUserMessage,
	}

	reasoningStep, err := getLLM(StageReasoning, req.LastReasoningModel).query(
		reasoningPrompt,
		queryOpts{temperature: 0.8, maxTokens: 10000, topP: 0.9, effort: effortLow, timeout: 120 * time.Second},
	)
	pushStep(model.StepReasoning, model.NewLLMStep(reasoningStep))
	if err != nil {
		return nil, steps, fmt.Errorf("%w (reasoning stage): %w", ErrLLMQuery, err)
	}
	if strings.TrimSpace(reasoningStep.Output) == "" {
		return nil, steps, fmt.Errorf("%w (reasoning stage): empty response", ErrLLMQuery)
	}

	// stage 2: structuring — extract JSON from reasoning
	structuringPrompt := model.LLMPrompt{
		System: prompt.FlowSystem(),
		User:   prompt.GenFlowStructuring(reasoningStep.Output),
	}

	structuringStep, err := getLLM(StageStructuring, req.LastStructuringModel).query(
		structuringPrompt,
		// no effort: 2.5-flash-lite has thinking off by default and this stage only
		// transcribes the reasoning output into the schema — keep it deterministic
		queryOpts{temperature: 0.0, maxTokens: 3000, schema: &model.FlowSessionSchema, timeout: 90 * time.Second},
	)
	pushStep(model.StepStructure, model.NewLLMStep(structuringStep))
	if err != nil {
		return nil, steps, fmt.Errorf("%w (structuring stage): %w", ErrLLMQuery, err)
	}

	var output flowLLMOutput
	if err := json.Unmarshal([]byte(structuringStep.Output), &output); err != nil {
		return nil, steps, fmt.Errorf("%w: %s", ErrLLMUnmarshal, err)
	}

	// marshal poses to JSONB right away — service will hydrate names/details from knowledge DB
	posesJSON, err := json.Marshal(output.Poses)
	if err != nil {
		return nil, steps, fmt.Errorf("%w: marshaling poses: %s", ErrLLMUnmarshal, err)
	}

	// map LLM output → FlowSession; caller populates UserID, Muscles, Request, etc.
	session := &model.FlowSession{
		Name:        output.Name,
		Description: output.Description,
		FactIndices: output.FactIndices,
		Poses:       datatypes.JSON(posesJSON),
	}

	return session, steps, nil
}
