package model

import (
	"time"

	"github.com/pgvector/pgvector-go"
)

// AliasEmbedding is one embedded alias row of a knowledge
// vocabulary area (exercise, equipment, muscle, methodology,
// pattern): the surface form users write, in whatever language the
// data carries, bound to the entity it names. Mention correlation
// queries these rows by cosine score; the area says which
// vocabulary the entity belongs to. One generic table for every
// area, so a new vocabulary joins correlation by adding rows, not
// schema.
type AliasEmbedding struct {
	ID        uint            `gorm:"primaryKey" json:"id"`
	Area      string          `gorm:"type:varchar(32);not null;index:idx_alias_area" json:"area"`
	EntityID  string          `gorm:"type:varchar(255);not null;index:idx_alias_entity" json:"entity_id"`
	Text      string          `gorm:"type:text;not null" json:"text"`
	Embedding pgvector.Vector `gorm:"type:vector(768)" json:"-"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}
