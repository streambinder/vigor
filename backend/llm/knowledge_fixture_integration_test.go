//go:build integration

package llm

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/llm/rag"
	"github.com/streambinder/vigor/model"
)

// integrationKnowledgeFixture is the shipped knowledge core loaded
// from the knowledge JSON (cycle 024): the eval grid and the
// scenario suite run the same context and node-mapped facts the
// production bootstrap ships, ranked deterministically (pinned
// primary core first, then slug order) instead of by embedding.
type integrationKnowledgeFixture struct {
	methodologies []model.Methodology
	goals         []model.Goal
	knowledge     NodeKnowledge
}

var (
	integrationKnowledgeOnce    sync.Once
	integrationKnowledgeCache   integrationKnowledgeFixture
	integrationKnowledgeLoadErr error
)

func loadIntegrationKnowledge() (integrationKnowledgeFixture, error) {
	integrationKnowledgeOnce.Do(func() {
		integrationKnowledgeCache, integrationKnowledgeLoadErr = readIntegrationKnowledge()
	})
	return integrationKnowledgeCache, integrationKnowledgeLoadErr
}

func readIntegrationKnowledge() (integrationKnowledgeFixture, error) {
	dir := filepath.Join("..", "..", "knowledge", "features")
	read := func(name string, target any) error {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, target)
	}

	var methodologyRows []struct {
		ID               string                 `json:"id"`
		Name             string                 `json:"name"`
		Description      string                 `json:"description"`
		DurationBased    bool                   `json:"duration_based"`
		ExercisesPerHour model.ExerciseDensity  `json:"exercises_per_hour"`
		Work             model.MethodologyWork  `json:"work"`
		Context          model.KnowledgeContext `json:"context"`
	}
	if err := read("methodologies.json", &methodologyRows); err != nil {
		return integrationKnowledgeFixture{}, err
	}
	fixture := integrationKnowledgeFixture{}
	for _, row := range methodologyRows {
		methodology := model.Methodology{
			ID: row.ID, Name: row.Name, Description: row.Description,
			DurationBased: row.DurationBased,
		}
		if err := methodology.SetWork(row.Work); err != nil {
			return integrationKnowledgeFixture{}, err
		}
		if err := methodology.SetExercisesPerHour(row.ExercisesPerHour); err != nil {
			return integrationKnowledgeFixture{}, err
		}
		if err := methodology.SetContext(row.Context); err != nil {
			return integrationKnowledgeFixture{}, err
		}
		fixture.methodologies = append(fixture.methodologies, methodology)
	}
	if err := read("goals.json", &fixture.goals); err != nil {
		return integrationKnowledgeFixture{}, err
	}
	var types []model.ExerciseType
	if err := read("types.json", &types); err != nil {
		return integrationKnowledgeFixture{}, err
	}
	var flags []model.ExerciseFlag
	if err := read("flags.json", &flags); err != nil {
		return integrationKnowledgeFixture{}, err
	}
	var muscles []model.Muscle
	if err := read("muscles.json", &muscles); err != nil {
		return integrationKnowledgeFixture{}, err
	}
	var facts []model.Fact
	if err := read("facts.json", &facts); err != nil {
		return integrationKnowledgeFixture{}, err
	}
	byNode := make(map[pipeline.GenerationStep][]model.Fact, len(pipeline.NodeFactCaps))
	for node := range pipeline.NodeFactCaps {
		if ranked := rag.RankNodeFacts(facts, node, nil, nil); len(ranked) > 0 {
			byNode[node] = ranked
		}
	}
	fixture.knowledge = NodeKnowledge{
		FactsByNode: byNode,
		Types:       types,
		Flags:       flags,
		Muscles:     muscles,
	}
	return fixture, nil
}

func integrationKnowledge(t *testing.T) integrationKnowledgeFixture {
	t.Helper()
	fixture, err := loadIntegrationKnowledge()
	if err != nil {
		t.Fatalf("load integration knowledge: %v", err)
	}
	if len(fixture.methodologies) != 9 || len(fixture.goals) != 8 ||
		len(fixture.knowledge.Types) != 5 || len(fixture.knowledge.Flags) != 9 ||
		len(fixture.knowledge.Muscles) != 7 || len(fixture.knowledge.FactsByNode) == 0 {
		t.Fatalf("integration knowledge fixture incomplete: %+v", fixture)
	}
	return fixture
}

func integrationMethodologyByID(t *testing.T, id string) model.Methodology {
	t.Helper()
	for _, methodology := range integrationKnowledge(t).methodologies {
		if methodology.ID == id {
			return methodology
		}
	}
	t.Fatalf("methodology %s missing from knowledge fixture", id)
	return model.Methodology{}
}
