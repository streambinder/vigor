package model

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/pgvector/pgvector-go"
)

// FactArea defines the type of fitness knowledge.
type FactArea string

const (
	AreaTechnique    FactArea = "technique"    // Exercise form, movement execution, cueing, movement patterns
	AreaProgramming  FactArea = "programming"  // Training design, splits, periodization, progression, volume/intensity
	AreaPerformance  FactArea = "performance"  // Strength, power, endurance, speed, agility development
	AreaRecovery     FactArea = "recovery"     // Sleep, rest, recovery modalities, stress management, deload
	AreaInjury       FactArea = "injury"       // Prevention, rehabilitation, pain management
	AreaMobility     FactArea = "mobility"     // Flexibility, range of motion, joint health, movement quality
	AreaConditioning FactArea = "conditioning" // Energy-system work, intervals, aerobic capacity
	AreaPhysiology   FactArea = "physiology"   // Body systems, adaptation, energy systems, muscle function
	AreaBiomechanics FactArea = "biomechanics" // Movement mechanics, force production, joint function, leverage
	AreaPsychology   FactArea = "psychology"   // Motivation, adherence, mindset, goal setting, mental training
	AreaAssessment   FactArea = "assessment"   // Testing, measurement, tracking, biofeedback, standards
	AreaEquipment    FactArea = "equipment"    // Proper use, selection, and application of training tools
)

// FactNodes is the closed vocabulary of DAG nodes a fact can be
// mapped to (cycle 024, Q-006). A fact reaches only its primary
// node and its secondary nodes; there is no generic fallback.
var FactNodes = map[string]bool{
	"DERIVE_PARAMS": true, "ANALYZE_RECOVERY": true,
	"REVIEW_HISTORY": true, "CHECK_CONSTRAINTS": true,
	"PICK_TYPE": true, "PICK_STRATEGY": true,
	"TARGET_MUSCLES": true, "SELECT_EXERCISES": true,
	"PROGRAM_LOAD": true, "SELECT_POSES": true,
	"PROGRAM_FLOW": true, "WRITE_COPY": true,
	"REFINE_TRAINING": true,
}

// FactAreas is the closed area vocabulary of the mapped core.
// Nutrition and supplement claims are out of generation in any
// area (Q-004), so no nutrition area exists.
var FactAreas = map[FactArea]bool{
	AreaTechnique: true, AreaProgramming: true,
	AreaPerformance: true, AreaRecovery: true,
	AreaInjury: true, AreaMobility: true,
	AreaConditioning: true, AreaPhysiology: true,
	AreaBiomechanics: true, AreaPsychology: true,
	AreaAssessment: true, AreaEquipment: true,
}

// EvidenceLevels is the closed evidence-level vocabulary.
var EvidenceLevels = map[string]bool{
	"meta_analysis": true, "systematic_review": true,
	"randomized_trial": true, "cohort": true,
	"position_stand": true, "review": true, "guideline": true,
}

var factSlugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Fact stores one atomic operational claim of the mapped knowledge
// core. The stable identity is Slug, the "id" of the knowledge
// JSON; the UUID stays the database key and never reaches JSON.
// Reference carries no uniqueness: distinct claims from one source
// are distinct facts.
type Fact struct {
	ID        uuid.UUID      `gorm:"type:uuid;default:uuid_generate_v4();primaryKey" json:"-"`
	Slug      string         `gorm:"type:varchar(128);not null;default:'';uniqueIndex:idx_knowledge_slug" json:"id"`
	Reference string         `gorm:"type:varchar(255);not null;index:idx_knowledge_reference" json:"reference"`
	Area      FactArea       `gorm:"type:varchar(50);not null;index:idx_knowledge_area" json:"area"`
	Tags      pq.StringArray `gorm:"type:text[];index:idx_knowledge_tags,type:gin" json:"tags"`
	Content   string         `gorm:"type:text;not null" json:"content"`
	// PrimaryNode is the DAG node this fact informs first;
	// SecondaryNodes are the other nodes it may reach.
	PrimaryNode    string         `gorm:"type:varchar(64);not null;default:'';index:idx_knowledge_primary_node" json:"primary_node"`
	SecondaryNodes pq.StringArray `gorm:"type:text[]" json:"secondary_nodes,omitempty"`
	// Applicability names the conditions under which a node can
	// act on the claim; Population and Limits bound the evidence.
	Applicability pq.StringArray `gorm:"type:text[]" json:"applicability,omitempty"`
	EvidenceLevel string         `gorm:"type:varchar(64);not null;default:''" json:"evidence_level"`
	Population    string         `gorm:"type:text;not null;default:''" json:"population"`
	Limits        string         `gorm:"type:text;not null;default:''" json:"limits"`
	// Pinned facts are the structural core a node always sees,
	// before semantic ranking fills the rest of its cap.
	Pinned bool `gorm:"not null;default:false" json:"pinned,omitempty"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// ServesNode reports whether the fact is mapped to the node.
func (f Fact) ServesNode(node string) bool {
	if f.PrimaryNode == node {
		return true
	}
	for _, secondary := range f.SecondaryNodes {
		if secondary == node {
			return true
		}
	}
	return false
}

// Validate checks the mapped-core shape: stable slug, known area,
// node and evidence vocabularies, and the bounded claim fields.
func (f Fact) Validate() error {
	if !factSlugPattern.MatchString(f.Slug) {
		return fmt.Errorf("fact id %q is not a stable kebab slug", f.Slug)
	}
	if strings.TrimSpace(f.Content) == "" {
		return fmt.Errorf("fact %s has empty content", f.Slug)
	}
	if strings.TrimSpace(f.Reference) == "" {
		return fmt.Errorf("fact %s has empty reference", f.Slug)
	}
	if !FactAreas[f.Area] {
		return fmt.Errorf("fact %s has unknown area %q", f.Slug, f.Area)
	}
	if !FactNodes[f.PrimaryNode] {
		return fmt.Errorf("fact %s has unknown primary node %q", f.Slug, f.PrimaryNode)
	}
	for _, node := range f.SecondaryNodes {
		if !FactNodes[node] {
			return fmt.Errorf("fact %s has unknown secondary node %q", f.Slug, node)
		}
		if node == f.PrimaryNode {
			return fmt.Errorf("fact %s repeats its primary node as secondary", f.Slug)
		}
	}
	if !EvidenceLevels[f.EvidenceLevel] {
		return fmt.Errorf("fact %s has unknown evidence level %q", f.Slug, f.EvidenceLevel)
	}
	if strings.TrimSpace(f.Population) == "" || strings.TrimSpace(f.Limits) == "" {
		return fmt.Errorf("fact %s needs population and limits", f.Slug)
	}
	return nil
}

type FactEmbedding struct {
	ID        uuid.UUID       `gorm:"type:uuid;default:uuid_generate_v4();primaryKey" json:"id"`
	Text      string          `gorm:"type:text;not null" json:"text"`
	Embedding pgvector.Vector `gorm:"type:vector(768)" json:"-"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	FactID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_fact_embedding" json:"fact_id"`
	Fact   Fact      `gorm:"foreignKey:FactID;references:ID" json:"fact"`
}
