package model

import "time"

// ExerciseMerge is one deduplicated catalog record: the removed id
// resolves to the survivor id in every reader (cycle 029). The map
// is knowledge data versioned with the catalog; historical training
// snapshots are never rewritten.
type ExerciseMerge struct {
	Removed  string `gorm:"type:varchar(255);primaryKey;column:removed" json:"removed"`
	Survivor string `gorm:"type:varchar(255);not null;column:survivor" json:"survivor"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

func (ExerciseMerge) TableName() string { return "exercise_merges" }

// MergeMap indexes merges by removed id.
func MergeMap(merges []ExerciseMerge) map[string]string {
	out := make(map[string]string, len(merges))
	for _, merge := range merges {
		out[merge.Removed] = merge.Survivor
	}
	return out
}

// ResolveMergedID maps a possibly historical exercise id to its
// catalog survivor. An id the map does not name resolves to itself.
// The bootstrap validates that the map has no chains, so one step
// is the whole resolution.
func ResolveMergedID(id string, merges map[string]string) string {
	if survivor, ok := merges[id]; ok && survivor != "" {
		return survivor
	}
	return id
}

// ResolveMergedIDs maps a list of possibly historical ids,
// deduplicating after resolution and preserving order.
func ResolveMergedIDs(ids []string, merges map[string]string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		resolved := ResolveMergedID(id, merges)
		if resolved != "" && !seen[resolved] {
			seen[resolved] = true
			out = append(out, resolved)
		}
	}
	return out
}
