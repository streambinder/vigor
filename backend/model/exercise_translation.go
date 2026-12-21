package model

import (
	"strings"
	"time"

	"github.com/lib/pq"
)

// ExerciseTranslation is the localized name and instructions of one
// catalog exercise in one language (cycle 027). The table is
// image-owned like the stills: the knowledge bootstrap is the only
// writer, derived from the per-exercise language overlays, and the
// backend only reads it to localize snapshots. A missing row or an
// empty field falls back to the canonical English record per field.
type ExerciseTranslation struct {
	ExerciseID   string         `gorm:"type:varchar(255);primaryKey;column:exercise_id" json:"exercise_id"`
	Lang         string         `gorm:"type:varchar(8);primaryKey;column:lang" json:"lang"`
	Name         string         `gorm:"type:text;not null;default:''" json:"name"`
	Instructions pq.StringArray `gorm:"type:text[]" json:"instructions"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

func (ExerciseTranslation) TableName() string { return "exercise_translations" }

// OverlayLanguages are the non-English catalog languages, in the
// fixed order the knowledge loader walks the overlays. English is
// the canonical record and never an overlay.
var OverlayLanguages = []string{"it", "es", "fr", "de", "pt", "ru", "zh", "ja", "ko"}

// profileLanguageCodes maps the profile language, stored as its
// native name, to the ISO code the catalog overlays use. The app
// carries the same map for its locales; the backend needs it to
// localize snapshots (cycle 027).
var profileLanguageCodes = map[string]string{
	"english":   "en",
	"italiano":  "it",
	"español":   "es",
	"français":  "fr",
	"deutsch":   "de",
	"português": "pt",
	"русский":   "ru",
	"中文":        "zh",
	"日本語":       "ja",
	"한국어":       "ko",
}

// LanguageCode resolves a profile language to its ISO code. A
// value that already is a known code passes through; anything else
// resolves to English, the fallback language.
func LanguageCode(profileLanguage string) string {
	language := strings.ToLower(strings.TrimSpace(profileLanguage))
	if code, ok := profileLanguageCodes[language]; ok {
		return code
	}
	if language == "en" {
		return "en"
	}
	for _, overlay := range OverlayLanguages {
		if language == overlay {
			return overlay
		}
	}
	return "en"
}

// Localized returns a copy of the exercise with the translation's
// name and instructions applied per field: an empty translated
// name keeps the English name, and translated instructions apply
// only when they carry the same step count as the English ones,
// so a partial or stale overlay never mixes languages inside one
// field and never blanks it. The receiver is unchanged, so pool
// exercises keep the canonical English name.
func (exercise Exercise) Localized(translation *ExerciseTranslation) Exercise {
	if translation == nil {
		return exercise
	}
	localized := exercise
	if strings.TrimSpace(translation.Name) != "" {
		localized.Name = translation.Name
	}
	if len(translation.Instructions) > 0 &&
		len(translation.Instructions) == len(exercise.Instructions) {
		complete := true
		for _, step := range translation.Instructions {
			if strings.TrimSpace(step) == "" {
				complete = false
				break
			}
		}
		if complete {
			localized.Instructions = translation.Instructions
		}
	}
	return localized
}
