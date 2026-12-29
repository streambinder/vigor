package dto

import "github.com/streambinder/vigor/model"

// PostActivityShuffleResponse represents the response for POST /activity/shuffle/:id
type PostActivityShuffleResponse model.Activity

// PostActivitySwapRequest represents the request for POST /activity/swap/:id
type PostActivitySwapRequest struct {
	ExerciseID string `json:"exercise_id"`
}

// PostActivitySwapResponse represents the response for POST /activity/swap/:id
type PostActivitySwapResponse model.Activity
