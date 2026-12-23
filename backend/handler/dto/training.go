package dto

import "github.com/streambinder/vigor/model"

// PostTrainingRequest represents the request for POST /training
type PostTrainingRequest struct {
	Duration  int      `json:"duration"`
	Equipment []string `json:"equipment"`
	Gym       string   `json:"gym"`
	// Prompt is analyzed by the derivation node: it fills only the tuning
	// parameters the request left unset, explicit choices stay authoritative.
	// linked http(s) articles are fetched and folded into the derivation.
	Prompt             string   `json:"prompt"`
	Partners           []string `json:"partners"`
	SkipWarmupCooldown bool     `json:"skipWarmupCooldown"`
	Methodology        string   `json:"methodology"`
	Goals              []string `json:"goals"`
	Muscles            []string `json:"muscles"`
	// Type is the requested training Type (free_weights,
	// machines_cables, bodyweight, bands, special). Empty means
	// no Type is set and the generation picks one automatically.
	// An unknown value is a 400.
	Type string `json:"type"`
	// Flags are the requested transversal traits (plyometric,
	// ballistic, ...). Every requested flag must be present on the
	// work exercises. An unknown value is a 400.
	Flags []string `json:"flags"`
	// DisableGymPrompt opts this generation out of the selected
	// gym's stored prompt (cycle 022, Q-004). Default false: the
	// gym prompt applies.
	DisableGymPrompt bool `json:"disableGymPrompt"`
	// DisableDefaultPrompt opts this generation out of the
	// stored default (sticky) prompt, which otherwise composes
	// server-side into the request part. Default false: the
	// sticky prompt applies.
	DisableDefaultPrompt bool `json:"disableDefaultPrompt"`
	// StillSoreMuscles are the muscle groups the user declares
	// still sore at generation start (cycle 025). Each value must
	// be one of the seven canonical groups; an unknown value is
	// a 400. Empty means no declaration.
	StillSoreMuscles []string `json:"stillSoreMuscles,omitempty"`
}

// PostTrainingResponse represents the response for POST /training
type PostTrainingResponse model.Training

// GetTrainingResponse represents the response for GET /training
type GetTrainingResponse struct {
	Trainings []model.Training `json:"trainings"`
}

// PartnerInfo represents a partner with user display info.
type PartnerInfo struct {
	ID         string `json:"id"`
	TrainingID string `json:"training_id"`
	UserID     string `json:"user_id"`
	FirstName  string `json:"first_name"`
	LastName   string `json:"last_name"`
	CreatedAt  string `json:"created_at"`
}

// NewPartnerInfo creates a PartnerInfo from a model.Partner with preloaded User.Profile.
func NewPartnerInfo(p model.Partner) PartnerInfo {
	return PartnerInfo{
		ID:         p.ID.String(),
		TrainingID: p.TrainingID.String(),
		UserID:     p.UserID.String(),
		FirstName:  p.User.Profile.FirstName,
		LastName:   p.User.Profile.LastName,
		CreatedAt:  p.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

// GetTrainingPartnersResponse represents the response for GET /training/partners/:id
type GetTrainingPartnersResponse struct {
	Partners []PartnerInfo `json:"partners"`
}

// DeleteTrainingResponse represents the response for DELETE /training/:id
type DeleteTrainingResponse struct {
	Message string `json:"message"`
}

// PostTrainingCompleteRequest represents the request for POST /training/complete/:id
type PostTrainingCompleteRequest struct {
	Quality          *bool                           `json:"quality"`
	QualityReason    string                          `json:"qualityReason"`
	Message          string                          `json:"message"`
	ActivityFeedback map[string]string               `json:"activityFeedback"`
	ActivityActuals  map[string]model.ActivityActual `json:"activityActuals"`
	ActivityReports  []string                        `json:"activityReports"`
	CompletedIn      *int                            `json:"completedIn"`
	// MuscleChallenge is the per-muscle challenge score (cycle
	// 025): muscle group ID to 0 (barely challenged), 1 (right,
	// the neutral default) or 2 (at the limit). Keys outside the
	// seven canonical groups and values outside 0..2 are a 400;
	// neutral entries are not stored. JointPainMuscles is the
	// joint-pain exception flag, validated the same way and
	// deduplicated. A nil field leaves the stored value
	// untouched on update; an empty one clears it.
	MuscleChallenge  map[string]int `json:"muscleChallenge,omitempty" dart:"Map<String, int>"`
	JointPainMuscles []string       `json:"jointPainMuscles,omitempty"`
}

// PostTrainingCompleteResponse represents the response for POST /training/complete/:id
type PostTrainingCompleteResponse struct {
	Message  string         `json:"message"`
	Training model.Training `json:"training"`
}

// PostTrainingPartnerRequest represents the request for POST /training/partner/:id
type PostTrainingPartnerRequest struct {
	Partner string `json:"partner"`
}

// PostTrainingPartnerResponse represents the response for POST /training/partner/:id
type PostTrainingPartnerResponse struct {
	Message string `json:"message"`
}

// PostTrainingCopyRequest represents the request for POST /training/copy/:id
type PostTrainingCopyRequest struct {
	Target string `json:"target"`
}

// PostTrainingCopyResponse represents the response for POST /training/copy/:id
type PostTrainingCopyResponse model.Training

// PostTrainingRefineRequest represents the request for POST /training/refine/:id
type PostTrainingRefineRequest struct {
	Critique string `json:"critique"`
}

// PostTrainingRefineResponse represents the response for POST /training/refine/:id
type PostTrainingRefineResponse model.Training

// PostReportRequest represents the request for POST /report
type PostReportRequest struct {
	TrainingID string `json:"training_id"`
	Content    string `json:"content"`
}

// PostReportResponse represents the response for POST /report
type PostReportResponse model.Report
