package llm

import (
	"fmt"
	"os"
	"strconv"
)

// InferenceStrategy selects how inference queries run:
// in parallel, bounded by the global semaphore, or one
// at a time.
type InferenceStrategy string

const (
	// InferenceStrategyParallel runs queries concurrently,
	// up to the configured capacity.
	InferenceStrategyParallel InferenceStrategy = "parallel"
	// InferenceStrategySerial runs queries one at a time.
	InferenceStrategySerial InferenceStrategy = "serial"
)

// defaultInferenceConcurrency bounds parallel inference
// when VIGOR_INFERENCE_CONCURRENCY is unset.
const defaultInferenceConcurrency = 4

// inferenceStrategy holds the strategy chosen at startup.
// read once by ValidateInferenceStrategy, never per query.
var inferenceStrategy = InferenceStrategyParallel

// inferenceSem bounds the inference queries in flight. it
// is global on purpose: the bottleneck is the upstream,
// not one provider instance. ValidateInferenceStrategy
// rebuilds it at startup with the configured capacity.
var inferenceSem = make(chan struct{}, defaultInferenceConcurrency)

// ValidateInferenceStrategy reads VIGOR_INFERENCE_STRATEGY
// and VIGOR_INFERENCE_CONCURRENCY once and stores the
// chosen strategy and semaphore capacity. call at startup
// to fail fast instead of on first request. the serial
// strategy keeps capacity one; the concurrency value is
// still validated, so a bad value never hides behind the
// strategy.
func ValidateInferenceStrategy() error {
	switch value := os.Getenv("VIGOR_INFERENCE_STRATEGY"); value {
	case "":
		inferenceStrategy = InferenceStrategyParallel
	case string(InferenceStrategyParallel):
		inferenceStrategy = InferenceStrategyParallel
	case string(InferenceStrategySerial):
		inferenceStrategy = InferenceStrategySerial
	default:
		return fmt.Errorf("invalid VIGOR_INFERENCE_STRATEGY %q: must be %q or %q", value, InferenceStrategyParallel, InferenceStrategySerial)
	}

	capacity := defaultInferenceConcurrency
	if value := os.Getenv("VIGOR_INFERENCE_CONCURRENCY"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed <= 0 {
			return fmt.Errorf("invalid VIGOR_INFERENCE_CONCURRENCY %q: must be a positive integer", value)
		}
		capacity = parsed
	}
	if inferenceStrategy == InferenceStrategySerial {
		capacity = 1
	}
	inferenceSem = make(chan struct{}, capacity)
	return nil
}
