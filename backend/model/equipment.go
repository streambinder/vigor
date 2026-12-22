package model

import (
	"time"

	"github.com/lib/pq"
	"github.com/pgvector/pgvector-go"
)

// Equipment defines available exercise equipment with multilingual
// aliases. A dedicated entry is a machine that serves one movement
// (cycle 029): it carries structured names in every catalog
// language, an optional one-level generic parent, and explicit
// dedicated and loadable traits. Generic equipment serves many
// movements. Declaring a generic parent in a gym serves its
// dedicated children too; declaring a dedicated machine serves only
// that machine.
type Equipment struct {
	ID        string            `gorm:"type:varchar(255);primaryKey" json:"id"`
	Names     map[string]string `gorm:"type:jsonb;serializer:json" json:"names,omitempty"`
	Aliases   pq.StringArray    `gorm:"type:text[]" json:"aliases,omitempty"`
	Parent    string            `gorm:"type:varchar(255);not null;default:''" json:"parent,omitempty"`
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

// ExpandEquipment returns the servable equipment ids for a declared
// list: the declared ids plus the dedicated children of every
// declared generic parent. The declared list itself is never
// rewritten; expansion is a query-time footprint semantic only, and
// it never runs in reverse (a dedicated machine does not satisfy
// its generic parent).
func ExpandEquipment(declared []string, catalog []Equipment) []string {
	servable := make([]string, 0, len(declared))
	seen := make(map[string]bool, len(declared))
	for _, id := range declared {
		if id != "" && !seen[id] {
			seen[id] = true
			servable = append(servable, id)
		}
	}
	for _, entry := range catalog {
		if entry.Parent != "" && seen[entry.Parent] && !seen[entry.ID] {
			seen[entry.ID] = true
			servable = append(servable, entry.ID)
		}
	}
	return servable
}

// EquipmentParents maps each dedicated equipment id to its generic
// parent, for exclusion and footprint predicates that read an
// exercise's equipment list.
func EquipmentParents(catalog []Equipment) map[string]string {
	parents := make(map[string]string)
	for _, entry := range catalog {
		if entry.Parent != "" {
			parents[entry.ID] = entry.Parent
		}
	}
	return parents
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
