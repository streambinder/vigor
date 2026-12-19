package service

import (
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm"
	"github.com/streambinder/vigor/llm/rag"
	"github.com/streambinder/vigor/model"
)

// loadNodeKnowledge assembles the mapped knowledge of one
// generation (cycle 024): facts ranked per node, plus the small
// vocabularies whose context the selecting nodes inject.
func loadNodeKnowledge(profiles []model.Profile, goals []string, prompt string) (llm.NodeKnowledge, error) {
	factsByNode, err := rag.RetrieveNodeFacts(profiles, goals, prompt)
	if err != nil {
		return llm.NodeKnowledge{}, err
	}
	var types []model.ExerciseType
	if err := database.Knowledge.Order("id").Find(&types).Error; err != nil {
		return llm.NodeKnowledge{}, err
	}
	var flags []model.ExerciseFlag
	if err := database.Knowledge.Order("id").Find(&flags).Error; err != nil {
		return llm.NodeKnowledge{}, err
	}
	var muscles []model.Muscle
	if err := database.Knowledge.Order("id").Find(&muscles).Error; err != nil {
		return llm.NodeKnowledge{}, err
	}
	return llm.NodeKnowledge{
		FactsByNode: factsByNode,
		Types:       types,
		Flags:       flags,
		Muscles:     muscles,
	}, nil
}

// usedFromReferences rebuilds the used fact claims a persisted
// training carries in its references, for refine provenance.
func usedFromReferences(training *model.Training) model.UsedKnowledge {
	var used model.UsedKnowledge
	for _, ref := range training.References.Data() {
		used.Facts = append(used.Facts, model.FactClaim{
			Node: ref.Node, FactID: ref.FactID,
			Claim: ref.Excerpt, Reference: ref.URL,
		})
	}
	return used
}
