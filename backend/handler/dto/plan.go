package dto

import (
	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
)

// PostPlanRequest represents the request for POST /plan
type PostPlanRequest struct {
	Name string          `json:"name"`
	Days []model.PlanDay `json:"days"`
}

// PostPlanResponse represents the response for POST /plan
type PostPlanResponse struct {
	Message string     `json:"message"`
	Plan    model.Plan `json:"plan"`
}

// GetPlansResponse represents the response for GET /plan
type GetPlansResponse struct {
	Plans []model.Plan `json:"plans"`
}

// GetPlanResponse represents the response for GET /plan/:id
type GetPlanResponse model.Plan

// PutPlanRequest represents the request for PUT /plan/:id
type PutPlanRequest struct {
	Name     *string          `json:"name,omitempty"`
	Archived *bool            `json:"archived,omitempty"`
	Days     *[]model.PlanDay `json:"days,omitempty"`
}

// PutPlanResponse represents the response for PUT /plan/:id
type PutPlanResponse struct {
	Message string     `json:"message"`
	Plan    model.Plan `json:"plan"`
}

// PostPlanGenerateRequest represents the request for
// POST /plan/:id/generate. An empty day proposes the next
// day in sequence. GymID is session context for the
// generated training only, never a plan property.
type PostPlanGenerateRequest struct {
	DayID string     `json:"day_id,omitempty"`
	GymID *uuid.UUID `json:"gym_id,omitempty"`
}

// PostPlanGenerateResponse represents the response for
// POST /plan/:id/generate: a training, or a postpone
// proposal at very low readiness.
type PostPlanGenerateResponse struct {
	Training *model.Training     `json:"training,omitempty"`
	Postpone *model.PlanPostpone `json:"postpone,omitempty"`
}

// ExerciseCatalogItem is one picker row of GET /exercise.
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

// GetExercisesResponse represents the response for
// GET /exercise
type GetExercisesResponse struct {
	Exercises []ExerciseCatalogItem `json:"exercises"`
}

// PostSharePlanResponse represents the response for
// POST /plan/share/:id
type PostSharePlanResponse struct {
	Token string `json:"token"`
	URL   string `json:"url"`
}

// SharedPlan is the public view of a shared plan template:
// name and days, plus the referenced catalog exercises. No
// owner, no history state.
type SharedPlan struct {
	Name      string                `json:"name"`
	Days      []model.PlanDay       `json:"days"`
	Exercises []ExerciseCatalogItem `json:"exercises"`
}

// GetSharedPlanResponse represents the response for
// GET /plan/shared/:token
type GetSharedPlanResponse struct {
	Plan SharedPlan `json:"plan"`
}

// PostClaimSharedPlanResponse represents the response for
// POST /plan/shared/:token/claim
type PostClaimSharedPlanResponse struct {
	Plan model.Plan `json:"plan"`
}
