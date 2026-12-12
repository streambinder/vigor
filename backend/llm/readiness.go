package llm

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/streambinder/vigor/dm"
	dmprompt "github.com/streambinder/vigor/dm/prompt"
	"github.com/streambinder/vigor/model"
)

// readinessLevels is the rubric of the readiness score, from worst to
// best, as rendered by dmprompt.ReadinessLevels (one level per line).
// The decision model answers with a probability-weighted position
// on this scale; code maps the position to readiness 0-100.
var readinessLevels = strings.Split(dmprompt.ReadinessLevels(), "\n")

// readinessLiftKnots is the piecewise mapping from the Jev raw fraction
// (raw score divided by levels - 1) to readiness 0-100, from the
// post-gate tuning (cycle 010, benchmark.md). It lifts the low-mid
// range where Jev punishes single signals hardest, and keeps the
// ceiling below 100.
var readinessLiftKnots = [][2]float64{{0, 0}, {0.25, 32}, {0.5, 56}, {0.75, 79}, {1, 94}}

// readinessScore maps a Jev raw score to readiness 0-100.
func readinessScore(raw float64) int {
	f := raw / float64(len(readinessLevels)-1)
	if f <= 0 {
		return 0
	}
	if f >= 1 {
		return int(readinessLiftKnots[len(readinessLiftKnots)-1][1])
	}
	for i := 1; i < len(readinessLiftKnots); i++ {
		x0, y0 := readinessLiftKnots[i-1][0], readinessLiftKnots[i-1][1]
		x1, y1 := readinessLiftKnots[i][0], readinessLiftKnots[i][1]
		if f <= x1 {
			return int(math.Round(y0 + (f-x0)/(x1-x0)*(y1-y0)))
		}
	}
	return 0
}

// GenReadiness scores how ready the user is to train today, from the recovery
// snapshot and the recent Vigor sessions. The decision model judges the
// state against the rubric; code maps the score to 0-100. The response
// carries the score only: the level mapping and the summary live in the
// app (cycle 010, A-006). A failed decision call fails the probe: no
// fallback, no invented score.
func GenReadiness(snapshot *model.HealthSnapshot, recentTrainings []model.Training) (*model.ReadinessResponse, model.ModelStep, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	answers, step, err := decide(ctx, dmprompt.ReadinessUser(snapshot, recentTrainings), []dm.Question{{
		ID:           "readiness",
		Kind:         dm.KindScore,
		Instructions: dmprompt.ReadinessInstructions(),
		Levels:       readinessLevels,
	}})
	if err != nil {
		return nil, step, fmt.Errorf("readiness decision: %w", err)
	}
	raw := answers["readiness"].Score
	if raw < 0 || raw > float64(len(readinessLevels)-1) {
		return nil, step, fmt.Errorf("readiness score %v outside rubric of %d levels", raw, len(readinessLevels))
	}
	score := readinessScore(raw)
	return &model.ReadinessResponse{Score: score}, step, nil
}
