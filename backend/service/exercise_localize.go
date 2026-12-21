package service

import (
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
)

// exerciseLocalizer localizes exercise snapshots into one profile
// language (cycle 027). Localization happens only at the snapshot
// border — generation, refine, shuffle and flow — so pools, the
// DAG, the judge and matching keep the canonical English name.
// The translations are read once per snapshot batch from the
// image-owned exercise_translations table; the backend never
// writes or migrates it. English, a missing row, an empty field
// and a failed read all fall back to the canonical record per
// field, so a knowledge image without translations still serves.
type exerciseLocalizer struct {
	lang         string
	translations map[string]*model.ExerciseTranslation
}

// newExerciseLocalizer loads the translations for the given
// exercises in the profile language. English needs no read.
func newExerciseLocalizer(profileLanguage string, exerciseIDs []string) *exerciseLocalizer {
	localizer := &exerciseLocalizer{lang: model.LanguageCode(profileLanguage)}
	if localizer.lang == "en" || len(exerciseIDs) == 0 {
		return localizer
	}
	var rows []model.ExerciseTranslation
	if err := database.Knowledge.
		Where("lang = ? AND exercise_id IN ?", localizer.lang, exerciseIDs).
		Find(&rows).Error; err != nil {
		log.Warn().Err(err).Str("lang", localizer.lang).
			Msg("exercise translations unreadable, snapshots stay English")
		return localizer
	}
	localizer.translations = make(map[string]*model.ExerciseTranslation, len(rows))
	for i := range rows {
		localizer.translations[rows[i].ExerciseID] = &rows[i]
	}
	return localizer
}

// localize returns the exercise copy the snapshot carries: the
// translated name and instructions where present, English per
// field otherwise. The Detail JSON shape is unchanged.
func (localizer *exerciseLocalizer) localize(exercise model.Exercise) model.Exercise {
	if localizer == nil || localizer.lang == "en" {
		return exercise
	}
	return exercise.Localized(localizer.translations[exercise.ID])
}
