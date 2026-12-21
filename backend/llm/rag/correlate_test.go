package rag

import (
	"context"
	"testing"
)

// CorrelateMentions returns per-area candidates with catalog facts:
// exercise candidates from the per-language embeddings, alias
// candidates from the alias rows, equipment with served exercises.
func TestCorrelateMentions(t *testing.T) {
	requireEmbeddingStub(t)
	db := fakeKnowledge(t, &fakeKnowledgeConnector{})
	useKnowledge(t, db)
	out, err := CorrelateMentions(context.Background(), []string{"tapis roulant"})
	if err != nil {
		t.Fatal(err)
	}
	candidates := out["tapis roulant"]
	var exercise, equipment bool
	for _, candidate := range candidates {
		switch candidate.Area {
		case "exercise":
			exercise = true
			if candidate.ID == "squat" && candidate.Name != "Squat" {
				t.Errorf("exercise candidate = %+v, want enriched name", candidate)
			}
		case "equipment":
			if candidate.ID == "treadmill" {
				equipment = true
				if candidate.Score != 1 || candidate.ServedCount != 1 ||
					len(candidate.Served) != 1 || candidate.Served[0].ID != "squat" {
					t.Errorf("equipment candidate = %+v, want exact score and served squat", candidate)
				}
			}
		}
	}
	if !exercise || !equipment {
		t.Errorf("candidates = %+v, want exercise and equipment areas", candidates)
	}
	if out, err := CorrelateMentions(context.Background(), nil); out != nil || err != nil {
		t.Errorf("empty mentions = %v, %v, want nil", out, err)
	}
	// a knowledge failure surfaces, never a silent empty correlation
	db = fakeKnowledge(t, &fakeKnowledgeConnector{failOn: "alias_embeddings"})
	useKnowledge(t, db)
	if _, err := CorrelateMentions(context.Background(), []string{"tapis roulant"}); err == nil {
		t.Error("correlate must surface alias query errors")
	}
	db = fakeKnowledge(t, &fakeKnowledgeConnector{failOn: "exercise_embeddings"})
	useKnowledge(t, db)
	if _, err := CorrelateMentions(context.Background(), []string{"tapis roulant"}); err == nil {
		t.Error("correlate must surface exercise query errors")
	}
}
