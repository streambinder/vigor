package dto

import (
	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
)

// PostSchedaRequest represents the request for POST /scheda
type PostSchedaRequest struct {
	Name  string            `json:"name"`
	GymID uuid.UUID         `json:"gym_id"`
	Days  []model.SchedaDay `json:"days"`
}

// PostSchedaResponse represents the response for POST /scheda
type PostSchedaResponse struct {
	Message string       `json:"message"`
	Scheda  model.Scheda `json:"scheda"`
}

// GetSchedeResponse represents the response for GET /scheda
type GetSchedeResponse struct {
	Schede []model.Scheda `json:"schede"`
}

// GetSchedaResponse represents the response for GET /scheda/:id
type GetSchedaResponse model.Scheda

// PutSchedaRequest represents the request for PUT /scheda/:id
type PutSchedaRequest struct {
	Name     *string            `json:"name,omitempty"`
	GymID    *uuid.UUID         `json:"gym_id,omitempty"`
	Archived *bool              `json:"archived,omitempty"`
	Days     *[]model.SchedaDay `json:"days,omitempty"`
}

// PutSchedaResponse represents the response for PUT /scheda/:id
type PutSchedaResponse struct {
	Message string       `json:"message"`
	Scheda  model.Scheda `json:"scheda"`
}

// PostSchedaGenerateRequest represents the request for
// POST /scheda/:id/generate. An empty day proposes the next
// day in sequence.
type PostSchedaGenerateRequest struct {
	DayID string `json:"day_id,omitempty"`
}

// PostSchedaGenerateResponse represents the response for
// POST /scheda/:id/generate: a training, or a postpone
// proposal at very low readiness.
type PostSchedaGenerateResponse struct {
	Training *model.Training       `json:"training,omitempty"`
	Postpone *model.SchedaPostpone `json:"postpone,omitempty"`
}

// ExerciseCatalogItem is one picker row of GET /exercises/catalog.
type ExerciseCatalogItem struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Aliases        []string `json:"aliases,omitempty"`
	Equipment      []string `json:"equipment"`
	PrimaryMuscles []string `json:"primary_muscles"`
	Mode           string   `json:"mode"`
	Type           string   `json:"type"`
	Loadable       bool     `json:"loadable,omitempty"`
}

// GetExerciseCatalogResponse represents the response for
// GET /exercises/catalog
type GetExerciseCatalogResponse struct {
	Exercises []ExerciseCatalogItem `json:"exercises"`
}
