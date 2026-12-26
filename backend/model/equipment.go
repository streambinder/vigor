package model

import (
	"time"

	"github.com/lib/pq"
	"github.com/pgvector/pgvector-go"
)

// Equipment defines available exercise equipment with multilingual
// aliases. Equipment is flat (cycle 034): there is no parent, no
// generic category, and no expansion. An exercise mentions zero or
// more equipment ids it needs; a gym declares equipment ids; the
// exercise is servable exactly when every id it mentions is
// declared. A dedicated entry is a machine that serves one
// movement, with explicit dedicated and loadable traits from the
// catalog data.
type Equipment struct {
	ID        string            `gorm:"type:varchar(255);primaryKey" json:"id"`
	Names     map[string]string `gorm:"type:jsonb;serializer:json" json:"names,omitempty"`
	Aliases   pq.StringArray    `gorm:"type:text[]" json:"aliases,omitempty"`
	Dedicated bool              `gorm:"not null;default:false" json:"dedicated,omitempty"`
	Loadable  bool              `gorm:"not null;default:false" json:"loadable,omitempty"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	Exercises []Exercise `gorm:"many2many:exercise_equipment;" json:"exercises,omitempty"`
}

// CatalogLanguages are the ten catalog languages, English first:
// the canonical record language plus the nine overlays.
func CatalogLanguages() []string {
	return append([]string{"en"}, OverlayLanguages...)
}

// LoadableEquipmentIDs is the set of equipment ids whose trait
// requires selecting a load, read from the catalog data.
func LoadableEquipmentIDs(catalog []Equipment) map[string]bool {
	loadable := make(map[string]bool)
	for _, entry := range catalog {
		if entry.Loadable {
			loadable[entry.ID] = true
		}
	}
	return loadable
}

type EquipmentEmbedding struct {
	ID        uint            `gorm:"primaryKey" json:"id"`
	Text      string          `gorm:"type:text;not null;uniqueIndex:idx_equipment_text" json:"text"`
	Embedding pgvector.Vector `gorm:"type:vector(768)" json:"-"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	EquipmentID string    `gorm:"type:varchar(255);not null;index:idx_equipment_embedding" json:"equipment_id"`
	Equipment   Equipment `gorm:"foreignKey:EquipmentID;references:ID" json:"equipment"`
}
