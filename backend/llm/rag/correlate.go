package rag

import (
	"context"
	"fmt"
	"sort"

	"github.com/pgvector/pgvector-go"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm/embedding"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
)

// correlateTopK bounds the alias candidates returned per mention
// and area: enough for the decision model to interpret among,
// small enough to stay a choice, not a catalog dump.
const correlateTopK = 5

// CorrelateMentions correlates verbatim prompt mentions against
// the knowledge alias rows: the mentions batch-embed once, each
// area returns its top candidates by cosine score, and exercise
// and equipment candidates carry the catalog facts resolution
// needs (equipment, pattern, muscles, served exercises). The
// caller owns the score gate and the interpretation; this layer
// only retrieves.
func CorrelateMentions(ctx context.Context, mentions []string) (map[string][]pipeline.AliasCandidate, error) {
	if len(mentions) == 0 {
		return nil, nil
	}
	vectors, err := embedding.GenVectors(mentions)
	if err != nil {
		return nil, fmt.Errorf("embed mentions: %w", err)
	}
	areas := []string{"equipment", "muscle", "methodology", "pattern"}
	out := make(map[string][]pipeline.AliasCandidate, len(mentions))
	for i, mention := range mentions {
		var candidates []pipeline.AliasCandidate
		exercises, err := exerciseCandidates(ctx, vectors[i])
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, exercises...)
		for _, area := range areas {
			rows, err := aliasCandidates(ctx, area, vectors[i])
			if err != nil {
				return nil, err
			}
			candidates = append(candidates, rows...)
		}
		sort.SliceStable(candidates, func(a, b int) bool {
			return candidates[a].Score > candidates[b].Score
		})
		out[mention] = candidates
	}
	if err := enrichCandidates(out); err != nil {
		return nil, err
	}
	return out, nil
}

// exerciseCandidates returns the best-scoring distinct exercises
// for one mention vector over the per-language exercise embeddings
// (cycle 027): the localized name and instructions of every
// language are the correlation substrate, so no parallel exercise
// alias index is built.
func exerciseCandidates(ctx context.Context, vector []float32) ([]pipeline.AliasCandidate, error) {
	var rows []struct {
		ExerciseID string
		Lang       string
		Distance   float64
	}
	err := database.Knowledge.WithContext(ctx).
		Table("exercise_embeddings").
		Select("DISTINCT ON (exercise_id) exercise_id, lang, embedding <=> ? AS distance",
			pgvector.NewVector(vector)).
		Order("exercise_id, distance ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("correlate exercise embeddings: %w", err)
	}
	sort.SliceStable(rows, func(a, b int) bool { return rows[a].Distance < rows[b].Distance })
	if len(rows) > correlateTopK {
		rows = rows[:correlateTopK]
	}
	candidates := make([]pipeline.AliasCandidate, 0, len(rows))
	for _, row := range rows {
		candidates = append(candidates, pipeline.AliasCandidate{
			Area: "exercise", ID: row.ExerciseID, Name: row.ExerciseID,
			Text: row.Lang, Score: 1 - row.Distance,
		})
	}
	return candidates, nil
}

// aliasCandidates returns the best-scoring distinct entities of
// one area for one mention vector.
func aliasCandidates(ctx context.Context, area string, vector []float32) ([]pipeline.AliasCandidate, error) {
	var rows []struct {
		EntityID string
		Text     string
		Distance float64
	}
	err := database.Knowledge.WithContext(ctx).
		Table("alias_embeddings").
		Select("DISTINCT ON (entity_id) entity_id, text, embedding <=> ? AS distance",
			pgvector.NewVector(vector)).
		Where("area = ?", area).
		Order("entity_id, distance ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("correlate %s aliases: %w", area, err)
	}
	sort.SliceStable(rows, func(a, b int) bool { return rows[a].Distance < rows[b].Distance })
	if len(rows) > correlateTopK {
		rows = rows[:correlateTopK]
	}
	candidates := make([]pipeline.AliasCandidate, 0, len(rows))
	for _, row := range rows {
		candidates = append(candidates, pipeline.AliasCandidate{
			Area: area, ID: row.EntityID, Name: row.EntityID,
			Text: row.Text, Score: 1 - row.Distance,
		})
	}
	return candidates, nil
}

// enrichCandidates fills the catalog facts of exercise and
// equipment candidates in two batched queries: an exercise
// candidate gains its name, equipment, patterns and muscles; an
// equipment candidate gains the count and the gentlest exercises
// it serves.
func enrichCandidates(out map[string][]pipeline.AliasCandidate) error {
	exerciseIDs := make(map[string]bool)
	equipmentIDs := make(map[string]bool)
	for _, candidates := range out {
		for _, candidate := range candidates {
			switch candidate.Area {
			case "exercise":
				exerciseIDs[candidate.ID] = true
			case "equipment":
				equipmentIDs[candidate.ID] = true
			}
		}
	}
	exercises := make(map[string]model.Exercise)
	if len(exerciseIDs) > 0 {
		ids := make([]string, 0, len(exerciseIDs))
		for id := range exerciseIDs {
			ids = append(ids, id)
		}
		var rows []model.Exercise
		if err := database.Knowledge.Where("id IN ?", ids).Find(&rows).Error; err != nil {
			return fmt.Errorf("correlate exercise facts: %w", err)
		}
		for _, row := range rows {
			exercises[row.ID] = row
		}
	}
	served := make(map[string][]model.Exercise)
	if len(equipmentIDs) > 0 {
		ids := make([]string, 0, len(equipmentIDs))
		for id := range equipmentIDs {
			ids = append(ids, id)
		}
		var rows []model.Exercise
		if err := database.Knowledge.
			Joins("JOIN exercise_equipment ON exercise_equipment.exercise_id = exercises.id").
			Where("exercise_equipment.equipment_id IN ?", ids).
			Find(&rows).Error; err != nil {
			return fmt.Errorf("correlate equipment facts: %w", err)
		}
		for _, row := range rows {
			for _, equipment := range row.Equipment {
				if equipmentIDs[equipment] {
					served[equipment] = append(served[equipment], row)
				}
			}
		}
	}
	for mention, candidates := range out {
		for i := range candidates {
			candidate := &candidates[i]
			switch candidate.Area {
			case "exercise":
				if ex, ok := exercises[candidate.ID]; ok {
					candidate.Name = ex.Name
					candidate.Equipment = []string(ex.Equipment)
					candidate.Patterns = []string(ex.MovementPattern)
					candidate.Muscles = []string(ex.PrimaryMuscles)
					candidate.Difficulty = ex.Difficulty
				}
			case "equipment":
				rows := served[candidate.ID]
				candidate.ServedCount = len(rows)
				sort.SliceStable(rows, func(a, b int) bool {
					return rows[a].Difficulty < rows[b].Difficulty
				})
				for _, ex := range rows {
					if len(candidate.Served) >= correlateTopK {
						break
					}
					candidate.Served = append(candidate.Served, pipeline.AliasCandidate{
						Area: "exercise", ID: ex.ID, Name: ex.Name,
						Equipment: []string(ex.Equipment), Patterns: []string(ex.MovementPattern),
						Muscles: []string(ex.PrimaryMuscles), Difficulty: ex.Difficulty,
					})
				}
			}
		}
		out[mention] = candidates
	}
	return nil
}
