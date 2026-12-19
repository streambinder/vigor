package rag

import (
	"fmt"
	"math"
	"sort"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm/embedding"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// RankNodeFacts ranks the facts mapped to one node (cycle 024,
// Q-006): the pinned core of the primary node first in slug
// order, then semantic
// similarity to the query inside the node, slug order breaking
// ties. Facts mapped elsewhere never enter, and there is no
// generic fallback: a node with no mapped fact gets none. A nil
// query vector ranks by slug alone, the deterministic eval form.
func RankNodeFacts(facts []model.Fact, node pipeline.GenerationStep, query []float32, vectors map[uuid.UUID][]float32) []model.Fact {
	cap := pipeline.NodeFactCaps[node]
	if cap <= 0 {
		return nil
	}
	var pinned, rest []model.Fact
	for _, fact := range facts {
		if !fact.ServesNode(string(node)) {
			continue
		}
		if fact.Pinned && fact.PrimaryNode == string(node) {
			pinned = append(pinned, fact)
		} else {
			rest = append(rest, fact)
		}
	}
	sort.Slice(pinned, func(i, j int) bool { return pinned[i].Slug < pinned[j].Slug })
	sort.Slice(rest, func(i, j int) bool {
		si := cosineSimilarity(query, vectors[rest[i].ID])
		sj := cosineSimilarity(query, vectors[rest[j].ID])
		if si != sj {
			return si > sj
		}
		return rest[i].Slug < rest[j].Slug
	})
	ranked := append(pinned, rest...)
	if len(ranked) > cap {
		ranked = ranked[:cap]
	}
	return ranked
}

func cosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		normA += float64(a[i]) * float64(a[i])
		normB += float64(b[i]) * float64(b[i])
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

// RetrieveNodeFacts loads the mapped core once and ranks it per
// node against the profile/prompt query embedding. The core is
// small by design, so one load plus in-memory ranking beats a
// query per node and keeps pinned facts unconditional.
func RetrieveNodeFacts(profiles []model.Profile, goals []string, prompt string) (map[pipeline.GenerationStep][]model.Fact, error) {
	var facts []model.Fact
	if err := database.Knowledge.Order("slug").Find(&facts).Error; err != nil {
		return nil, fmt.Errorf("failed to load mapped facts: %w", err)
	}
	var embeddings []model.FactEmbedding
	if err := database.Knowledge.Find(&embeddings).Error; err != nil {
		return nil, fmt.Errorf("failed to load fact embeddings: %w", err)
	}
	vectors := make(map[uuid.UUID][]float32, len(embeddings))
	for _, row := range embeddings {
		vectors[row.FactID] = row.Embedding.Slice()
	}
	query, err := embedding.GenVector(GenProfile(profiles, goals, nil, nil, prompt))
	if err != nil {
		return nil, err
	}
	byNode := make(map[pipeline.GenerationStep][]model.Fact, len(pipeline.NodeFactCaps))
	for node := range pipeline.NodeFactCaps {
		if ranked := RankNodeFacts(facts, node, query, vectors); len(ranked) > 0 {
			byNode[node] = ranked
		}
	}
	return byNode, nil
}
