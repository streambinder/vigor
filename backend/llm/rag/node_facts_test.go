package rag

import (
	"testing"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

func rankFixtureFact(slug, primary string, pinned bool, secondary ...string) model.Fact {
	return model.Fact{
		ID: uuid.New(), Slug: slug, PrimaryNode: primary,
		SecondaryNodes: secondary, Pinned: pinned,
	}
}

func TestRankNodeFactsFilterPinnedSemanticCap(t *testing.T) {
	pinned := rankFixtureFact("pinned-core", "PROGRAM_LOAD", true)
	near := rankFixtureFact("near-claim", "PROGRAM_LOAD", false)
	far := rankFixtureFact("far-claim", "PROGRAM_LOAD", false)
	secondaryPinned := rankFixtureFact("secondary-pinned", "SELECT_EXERCISES", true, "PROGRAM_LOAD")
	otherNode := rankFixtureFact("other-node", "CHECK_CONSTRAINTS", true)
	facts := []model.Fact{far, otherNode, secondaryPinned, near, pinned}
	vectors := map[uuid.UUID][]float32{
		near.ID:            {1, 0},
		far.ID:             {0, 1},
		secondaryPinned.ID: {0.9, 0.1},
		pinned.ID:          {0, 1},
	}
	ranked := RankNodeFacts(facts, pipeline.StepProgramLoad, []float32{1, 0}, vectors)
	if len(ranked) != 4 {
		t.Fatalf("ranked = %+v, want cap 4 without other-node fact", ranked)
	}
	if ranked[0].Slug != "pinned-core" || ranked[1].Slug != "near-claim" {
		t.Errorf("rank order = %v, want pinned primary core then semantic", ranked)
	}
	for _, fact := range ranked {
		if fact.Slug == "other-node" {
			t.Error("fact mapped to another node leaked into load")
		}
	}
	// Deterministic eval form: no query vector, slug order after
	// the pinned primary core; a secondary pinned fact does not
	// jump the queue at a node it only serves secondarily.
	deterministic := RankNodeFacts(facts, pipeline.StepProgramLoad, nil, nil)
	if deterministic[0].Slug != "pinned-core" || deterministic[1].Slug != "far-claim" {
		t.Errorf("deterministic rank = %v", deterministic)
	}
	if got := RankNodeFacts(facts, pipeline.StepStructure, nil, nil); got != nil {
		t.Errorf("structure facts = %v, want cap 0", got)
	}
	if got := RankNodeFacts(facts, pipeline.StepWriteCopy, nil, nil); len(got) != 0 {
		t.Errorf("copy facts = %v, want no generic fallback", got)
	}
}
