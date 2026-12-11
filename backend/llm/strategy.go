package llm

import (
	"fmt"
	"os"
	"sync"
)

// InferenceStrategy selects how inference queries run:
// in parallel, as today, or one at a time.
type InferenceStrategy string

const (
	// InferenceStrategyParallel runs queries concurrently, as today.
	InferenceStrategyParallel InferenceStrategy = "parallel"
	// InferenceStrategySerial runs queries one at a time.
	InferenceStrategySerial InferenceStrategy = "serial"
)

// inferenceStrategy holds the strategy chosen at startup.
// read once by ValidateInferenceStrategy, never per query.
var inferenceStrategy = InferenceStrategyParallel

// inferenceMu serializes all inference queries when the
// strategy is serial. it is global on purpose: the
// bottleneck is the upstream, not one provider instance.
var inferenceMu sync.Mutex

// ValidateInferenceStrategy reads VIGOR_INFERENCE_STRATEGY once
// and stores the chosen strategy. call at startup to fail fast
// instead of on first request.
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
	return nil
}
