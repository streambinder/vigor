package model

import (
	"time"

	"github.com/lib/pq"
	"gorm.io/datatypes"
)

// ExerciseType is one entry of the Type vocabulary: the exercise
// modality, the resistance source a training Type is built on.
// The vocabulary lives in knowledge/features/types.json; the
// bootstrap seeds it and validates exercises against it.
type ExerciseType struct {
	ID      string         `gorm:"type:varchar(255);primaryKey" json:"id"`
	Aliases pq.StringArray `gorm:"type:text[]" json:"aliases,omitempty"`
	Context datatypes.JSON `gorm:"type:jsonb;column:context" json:"context,omitempty"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// ExerciseFlag is one entry of the Flags vocabulary: a transversal
// trait an exercise may carry (plyometric, ballistic, ...). The
// vocabulary lives in knowledge/features/flags.json; the bootstrap
// seeds it and validates exercises against it.
type ExerciseFlag struct {
	ID      string         `gorm:"type:varchar(255);primaryKey" json:"id"`
	Aliases pq.StringArray `gorm:"type:text[]" json:"aliases,omitempty"`
	Context datatypes.JSON `gorm:"type:jsonb;column:context" json:"context,omitempty"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// GetContext decodes the structured decision context.
func (t ExerciseType) GetContext() KnowledgeContext {
	return ParseKnowledgeContext(t.Context)
}

// SetContext encodes the structured decision context.
func (t *ExerciseType) SetContext(ctx KnowledgeContext) error {
	data, err := MarshalKnowledgeContext(ctx)
	if err != nil {
		return err
	}
	t.Context = data
	return nil
}

// GetContext decodes the structured decision context.
func (f ExerciseFlag) GetContext() KnowledgeContext {
	return ParseKnowledgeContext(f.Context)
}

// SetContext encodes the structured decision context.
func (f *ExerciseFlag) SetContext(ctx KnowledgeContext) error {
	data, err := MarshalKnowledgeContext(ctx)
	if err != nil {
		return err
	}
	f.Context = data
	return nil
}
