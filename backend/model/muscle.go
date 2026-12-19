package model

import (
	"time"

	"github.com/lib/pq"
	"gorm.io/datatypes"
)

// Muscle defines available muscle groups with multilingual aliases.
type Muscle struct {
	ID      string         `gorm:"type:varchar(255);primaryKey" json:"id"`
	Aliases pq.StringArray `gorm:"type:text[]" json:"aliases,omitempty"`
	Context datatypes.JSON `gorm:"type:jsonb;column:context" json:"context,omitempty"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// GetContext decodes the structured decision context.
func (m Muscle) GetContext() KnowledgeContext {
	return ParseKnowledgeContext(m.Context)
}

// SetContext encodes the structured decision context.
func (m *Muscle) SetContext(ctx KnowledgeContext) error {
	data, err := MarshalKnowledgeContext(ctx)
	if err != nil {
		return err
	}
	m.Context = data
	return nil
}
