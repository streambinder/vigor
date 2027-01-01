package dto

// PostActivityAlternativeRequest represents the request for
// POST /activity/alternative/:id: the performed exercise
// standing in the edit modal, excluded so asking again moves
// on from it (cycle 080).
type PostActivityAlternativeRequest struct {
	ExcludeExerciseID string `json:"exclude_exercise_id,omitempty"`
}

// PostActivityAlternativeResponse represents the response
// for POST /activity/alternative/:id: one random alternative
// as a catalog item, plus the slot dose on a plan training.
// The proposal is not written; the client records the pick
// as an override.
type PostActivityAlternativeResponse struct {
	Exercise ExerciseCatalogItem `json:"exercise"`
	Reps     *int                `json:"reps,omitempty"`
	Duration *int                `json:"duration,omitempty"`
	Rest     *int                `json:"rest,omitempty"`
	WeightKg *float64            `json:"weight_kg,omitempty"`
}
