package llm

import (
	"fmt"
	"strings"

	"github.com/streambinder/vigor/model"
)

// Servable pool emptied after retrieval (cycle 077). Retrieval
// predicates and servable predicates are two filter sets over
// two pools: cycle 073 diagnoses the retrieved pool emptying,
// and this gate diagnoses the servable pool emptying after
// retrieval returned trainable stations. An exclusion, a
// contraindicated pattern, the avoid list, a rested primary,
// or an exclusive subset can remove the last stations of a
// pool retrieval narrowed by a derived or declared flag, type,
// muscle set, or methodology. Before this gate the loop
// started on an empty search pool and died at the turn cap as
// an opaque malformed generation, with no typed error for the
// service or the lifecycle re-plan to correct one dimension.

// ServablePoolRelaxation is one binding dimension of a
// servable-pool-empty diagnosis and the distinct servable
// stations relaxing it alone would serve.
type ServablePoolRelaxation struct {
	Dimension string
	Count     int
}

// ServablePoolEmptyError reports a servable work pool with no
// station for every candidate methodology, after retrieval
// returned a trainable pool. Binding names each dimension
// whose single relaxation would serve stations, with its
// count under the same servable predicates the loop reads,
// and MinPool is the cycle 073 servable minimum a relaxation
// must reach to fill the session shape. Derived names the
// retrieval dimensions derivation filled: a derived dimension
// whose relaxation reaches the minimum drops inside the
// service and retrieval runs again, because an inference must
// not make generation impossible (cycle 068); a declared one
// returns the typed pool-empty error for the caller to
// correct. Exclusions and contraindications never drop: they
// are the user's standing word and a safety signal.
type ServablePoolEmptyError struct {
	Binding []ServablePoolRelaxation
	MinPool int
	Derived []string
}

func (e *ServablePoolEmptyError) Error() string {
	if len(e.Binding) == 0 {
		return "no servable exercise in the work pool for this combination; no single relaxation serves any"
	}
	parts := make([]string, 0, len(e.Binding))
	for _, relaxation := range e.Binding {
		parts = append(parts, fmt.Sprintf("relaxing %s serves %d", relaxation.Dimension, relaxation.Count))
	}
	msg := "no servable exercise in the work pool for this combination; " + strings.Join(parts, ", ")
	if e.MinPool > 0 {
		msg += fmt.Sprintf("; servable minimum %d", e.MinPool)
	}
	return msg
}

// candidateMethodologies is the methodology set the loop can
// choose from: the preselected one, or every methodology when
// none is preselected. No methodology at all reads as one nil
// candidate, the methodology-less servable pool.
func (env *harnessEnv) candidateMethodologies() []*model.Methodology {
	if env.req.Methodology != nil {
		return []*model.Methodology{env.req.Methodology}
	}
	candidates := make([]*model.Methodology, 0, len(env.req.Methodologies))
	for i := range env.req.Methodologies {
		candidates = append(candidates, &env.req.Methodologies[i])
	}
	if len(candidates) == 0 {
		return []*model.Methodology{nil}
	}
	return candidates
}

// stationCount counts the distinct non-opener stations of one
// servable pool, the shape pool definition of cycle 071: a
// pinned opener sits outside the block shape and never counts
// as a work station the session can fill from.
func (env *harnessEnv) stationCount(pool []model.Exercise) int {
	opener := env.resolution.openerPinIDs()
	seen := make(map[string]bool, len(pool))
	count := 0
	for _, ex := range pool {
		if !opener[ex.ID] && !seen[ex.ID] {
			seen[ex.ID] = true
			count++
		}
	}
	return count
}

// servableStations counts the distinct servable stations one
// candidate pool serves under the best candidate methodology,
// with one dimension relaxed.
func (env *harnessEnv) servableStations(pool []model.Exercise, relax string, methodologies []*model.Methodology) int {
	best := 0
	for _, methodology := range methodologies {
		if count := env.stationCount(env.servablePool(methodology, pool, relax)); count > best {
			best = count
		}
	}
	return best
}

// poolDimensions reads the retrieval dimensions that narrowed
// the pool and the derived subset, from the service provenance
// capture when it supplied one and from the request fields
// otherwise (legacy callers: every set dimension is declared).
func (env *harnessEnv) poolDimensions() (present, derived map[string]bool) {
	present = make(map[string]bool)
	derived = make(map[string]bool)
	if env.req.PoolDimensions != nil {
		for _, dimension := range env.req.PoolDimensions {
			present[dimension] = true
		}
		for _, dimension := range env.req.DerivedPoolDimensions {
			if present[dimension] {
				derived[dimension] = true
			}
		}
		return present, derived
	}
	if len(env.req.Muscles) > 0 {
		present["muscles"] = true
	}
	if len(env.req.Flags) > 0 {
		present["flags"] = true
	}
	if env.req.Type != "" {
		present["type"] = true
	}
	if env.req.Methodology != nil {
		present["methodology"] = true
	}
	return present, derived
}

// servablePoolEmpty diagnoses the servable pool before the
// harness loop. A non-empty pool for any candidate
// methodology returns nil however small it is: cycle 071 caps
// the shape on the pool and cycle 074 on the feasible block,
// and small pools commit today. The servable minimum governs
// only which relaxation counts as a correction. When every
// candidate pool is empty, each present dimension relaxes
// alone and counts the distinct servable stations it would
// serve: the servable dimensions over the retrieved pool, the
// retrieval dimensions over the catalog candidates the
// service supplies, every count through the identical
// servable predicates. A dimension serving nothing is not
// binding and does not report.
func (env *harnessEnv) servablePoolEmpty() (*ServablePoolEmptyError, error) {
	candidates := env.candidateMethodologies()
	if env.servableStations(env.req.WorkExercises, "", candidates) > 0 {
		return nil, nil
	}
	minPool := 0
	for _, methodology := range candidates {
		if minimum := ServablePoolMinimum(methodology, env.workDuration); minPool == 0 || minimum < minPool {
			minPool = minimum
		}
	}
	present, derived := env.poolDimensions()
	diagnosis := &ServablePoolEmptyError{MinPool: minPool}
	for _, dimension := range []string{"muscles", "flags", "type", "methodology"} {
		if derived[dimension] {
			diagnosis.Derived = append(diagnosis.Derived, dimension)
		}
	}
	bind := func(dimension string, count int) {
		if count > 0 {
			diagnosis.Binding = append(diagnosis.Binding,
				ServablePoolRelaxation{Dimension: dimension, Count: count})
		}
	}
	servablePresent := map[string]bool{
		"exclusions": len(env.resolution.exclusions) > 0 ||
			len(env.resolution.excludedID) > 0 || len(env.resolution.excludedMuscles) > 0,
		"contraindications": len(env.effectivePatterns) > 0,
		"avoid":             len(env.history.AvoidExercises) > 0,
		"rested":            len(env.feedback.rest) > 0,
		"subset":            env.promptConstraints.ExclusiveSubset() != nil,
	}
	for _, dimension := range []string{"exclusions", "contraindications", "avoid", "rested", "subset"} {
		if servablePresent[dimension] {
			bind(dimension, env.servableStations(env.req.WorkExercises, dimension, candidates))
		}
	}
	for _, dimension := range []string{"muscles", "flags", "type", "methodology"} {
		if !present[dimension] {
			continue
		}
		if env.req.PoolCandidates == nil {
			if dimension == "methodology" {
				bind(dimension, env.servableStations(env.req.WorkExercises, dimension, candidates))
			}
			continue
		}
		pool, err := env.req.PoolCandidates(dimension)
		if err != nil {
			return nil, fmt.Errorf("servable pool diagnosis, relaxing %s: %w", dimension, err)
		}
		methodologies := candidates
		if dimension == "methodology" {
			// relaxing the methodology serves under every other
			// methodology the loop could choose instead
			methodologies = nil
			for i := range env.req.Methodologies {
				if env.req.Methodology == nil || env.req.Methodologies[i].ID != env.req.Methodology.ID {
					methodologies = append(methodologies, &env.req.Methodologies[i])
				}
			}
			if len(methodologies) == 0 {
				methodologies = []*model.Methodology{nil}
			}
		}
		bind(dimension, env.servableStations(pool, "", methodologies))
	}
	return diagnosis, nil
}
