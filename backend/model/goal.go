package model

import (
	"time"

	"github.com/lib/pq"
	"github.com/pgvector/pgvector-go"
	"gorm.io/datatypes"
)

// Goal defines available fitness goals with multilingual aliases and training recommendations.
type Goal struct {
	ID                  string            `gorm:"type:varchar(255);primaryKey" json:"id"`
	Description         string            `gorm:"type:text" json:"description,omitempty"`
	Aliases             pq.StringArray    `gorm:"type:text[]" json:"aliases,omitempty"`
	SessionsPerWeek     pq.Int32Array     `gorm:"type:int[]" json:"sessions_per_week,omitempty"`
	SessionDurationMins pq.Int32Array     `gorm:"type:int[]" json:"session_duration_mins,omitempty"`
	MethodologyWeights  datatypes.JSONMap `gorm:"type:jsonb" json:"methodology_weights,omitempty"`
	PreferredHours      pq.Int32Array     `gorm:"type:int[]" json:"preferred_hours,omitempty"`
	Context             datatypes.JSON    `gorm:"type:jsonb;column:context" json:"context,omitempty"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

type GoalEmbedding struct {
	ID        uint            `gorm:"primaryKey" json:"id"`
	Text      string          `gorm:"type:text;not null;uniqueIndex:idx_goal_text" json:"text"`
	Embedding pgvector.Vector `gorm:"type:vector(768)" json:"-"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	GoalID string `gorm:"type:varchar(255);not null;index:idx_goal_embedding" json:"goal_id"`
	Goal   Goal   `gorm:"foreignKey:GoalID;references:ID" json:"goal"`
}

// GetContext decodes the structured decision context.
func (g Goal) GetContext() KnowledgeContext {
	return ParseKnowledgeContext(g.Context)
}

// SetContext encodes the structured decision context.
func (g *Goal) SetContext(ctx KnowledgeContext) error {
	data, err := MarshalKnowledgeContext(ctx)
	if err != nil {
		return err
	}
	g.Context = data
	return nil
}
