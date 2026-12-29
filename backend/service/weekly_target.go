package service

import (
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
)

const weeklyTargetHistoryWeeks = 4

// GetWeeklyTarget computes the weekly target for a user based on their goals and history.
// loc is the user's timezone: the rolling window and the session days are computed in it.
func GetWeeklyTarget(userID uuid.UUID, loc *time.Location) (model.WeeklyTarget, error) {
	var profile model.Profile
	if err := database.DB.Where("user_id = ?", userID).First(&profile).Error; err != nil {
		return model.WeeklyTarget{}, err
	}

	goalIDs := profile.Goals()
	if len(goalIDs) == 0 {
		return model.WeeklyTarget{Goals: []string{}}, nil
	}

	var goals []model.Goal
	if err := database.Knowledge.Where("id IN ?", goalIDs).Find(&goals).Error; err != nil {
		return model.WeeklyTarget{}, err
	}

	recommendation := SynthesizeRecommendations(goals)
	now := clock.Now().In(loc)
	currentWeek := computeCurrentWeek(userID, loc, now)
	history := computeHistory(userID, recommendation.SessionsPerWeek[0], loc, now)

	return model.WeeklyTarget{
		Goals:          goalIDs,
		Recommendation: recommendation,
		CurrentWeek:    currentWeek,
		History:        history,
	}, nil
}

// SynthesizeRecommendations merges recommendations from multiple goals.
func SynthesizeRecommendations(goals []model.Goal) model.SynthesizedRecommendation {
	if len(goals) == 0 {
		return model.SynthesizedRecommendation{}
	}

	if len(goals) == 1 {
		g := goals[0]
		return model.SynthesizedRecommendation{
			SessionsPerWeek:     [2]int{int(g.SessionsPerWeek[0]), int(g.SessionsPerWeek[1])},
			SessionDurationMins: [2]int{int(g.SessionDurationMins[0]), int(g.SessionDurationMins[1])},
			MethodologyMix:      parseMethodologyWeights(g.MethodologyWeights),
			PreferredHours:      [2]int{int(g.PreferredHours[0]), int(g.PreferredHours[1])},
		}
	}

	var (
		minSessions, maxSessions int
		minDuration, maxDuration int
		minHour, maxHour         = 0, 24
		hasTimePreference        bool
		methodologySum           = make(map[string]float64)
	)

	for i, g := range goals {
		// sessions: take higher bounds
		if i == 0 || int(g.SessionsPerWeek[0]) > minSessions {
			minSessions = int(g.SessionsPerWeek[0])
		}
		if i == 0 || int(g.SessionsPerWeek[1]) > maxSessions {
			maxSessions = int(g.SessionsPerWeek[1])
		}

		// duration: find overlap
		if i == 0 {
			minDuration = int(g.SessionDurationMins[0])
			maxDuration = int(g.SessionDurationMins[1])
		} else {
			if int(g.SessionDurationMins[0]) > minDuration {
				minDuration = int(g.SessionDurationMins[0])
			}
			if int(g.SessionDurationMins[1]) < maxDuration {
				maxDuration = int(g.SessionDurationMins[1])
			}
		}

		// preferred hours: specific beats flexible, conflict → flexible
		isFlexible := g.PreferredHours[0] == 0 && g.PreferredHours[1] == 24
		if !isFlexible {
			if !hasTimePreference {
				minHour = int(g.PreferredHours[0])
				maxHour = int(g.PreferredHours[1])
				hasTimePreference = true
			} else if minHour != int(g.PreferredHours[0]) || maxHour != int(g.PreferredHours[1]) {
				minHour, maxHour = 0, 24
			}
		}

		// methodology: sum weights
		for method, weight := range g.MethodologyWeights {
			if w, ok := weight.(float64); ok {
				methodologySum[method] += w
			}
		}
	}

	// if duration overlap is invalid, average instead
	if minDuration > maxDuration {
		var sumMin, sumMax int
		for _, g := range goals {
			sumMin += int(g.SessionDurationMins[0])
			sumMax += int(g.SessionDurationMins[1])
		}
		minDuration = sumMin / len(goals)
		maxDuration = sumMax / len(goals)
	}

	// normalize methodology weights
	var total float64
	for _, w := range methodologySum {
		total += w
	}
	methodologyMix := make(map[string]float64)
	for method, w := range methodologySum {
		methodologyMix[method] = w / total
	}

	return model.SynthesizedRecommendation{
		SessionsPerWeek:     [2]int{minSessions, maxSessions},
		SessionDurationMins: [2]int{minDuration, maxDuration},
		MethodologyMix:      methodologyMix,
		PreferredHours:      [2]int{minHour, maxHour},
	}
}

func parseMethodologyWeights(weights map[string]any) map[string]float64 {
	result := make(map[string]float64)
	for k, v := range weights {
		if w, ok := v.(float64); ok {
			result[k] = w
		}
	}
	return result
}

func computeCurrentWeek(userID uuid.UUID, loc *time.Location, now time.Time) model.WeekProgress {
	weekStart := rollingWeekStart(now)
	weekEnd := weekStart.AddDate(0, 0, 7)
	// the window bounds go to the database as UTC instants: the stored
	// timestamps are UTC, and comparing across representations (e.g. a
	// +01:00 bound against a UTC value) is not chronological.
	weekStartUTC, weekEndUTC := weekStart.UTC(), weekEnd.UTC()

	var trainings []model.Training
	database.DB.
		Where("(user_id = ? OR id IN (SELECT training_id FROM partners WHERE user_id = ?)) AND completed_at >= ? AND completed_at < ? AND completed_at IS NOT NULL",
			userID, userID, weekStartUTC, weekEndUTC).
		Find(&trainings)

	methodologies := make(map[string]bool)
	completedDays := make(map[int]bool)
	externalDays := make(map[int]bool)
	var totalDuration int

	for _, t := range trainings {
		if t.CompletedAt != nil {
			methodologies[t.Methodology] = true
			totalDuration += t.Duration
			completedDays[mondayBasedWeekday(t.CompletedAt.In(loc))] = true
		}
	}

	// valid unlinked external sessions count as real sessions (cycle 019):
	// they add to the completed days and the average duration, but never
	// to the methodologies, which stay Vigor-only.
	externalSessions := validExternalSessions(userID, weekStartUTC, weekEndUTC)
	for _, s := range externalSessions {
		dur := int(s.EndedAt.Sub(s.StartedAt).Seconds())
		if dur < 0 {
			dur = 0
		}
		totalDuration += dur
		day := mondayBasedWeekday(s.StartedAt.In(loc))
		completedDays[day] = true
		externalDays[day] = true
	}

	var methodList []string
	for m := range methodologies {
		methodList = append(methodList, m)
	}

	var dayList []int
	for d := range completedDays {
		dayList = append(dayList, d)
	}

	var externalDayList []int
	for d := range externalDays {
		externalDayList = append(externalDayList, d)
	}

	// the weekly counter counts training days, not sessions: a day with
	// two or more sessions counts once. The average duration stays per
	// session.
	totalSessions := len(trainings) + len(externalSessions)
	avgDuration := 0
	if totalSessions > 0 {
		avgDuration = (totalDuration / totalSessions) / 60
	}

	return model.WeekProgress{
		WeekStart:     weekStart,
		DaysCompleted: len(completedDays),
		// a rolling window ends today, so it has no days left;
		// the field stays in the payload for older apps
		DaysRemaining:     0,
		MethodologiesUsed: methodList,
		AvgDurationMins:   avgDuration,
		CompletedDays:     dayList,
		ExternalDays:      externalDayList,
	}
}

// validExternalSessions returns the unlinked external sessions of counted
// types (cycle 019: not excluded by IsExcludedWorkoutType) starting in
// [start, end). Linked sessions never count: they are the same session as
// the Vigor training they link to.
func validExternalSessions(userID uuid.UUID, start, end time.Time) []model.HealthExerciseSession {
	var sessions []model.HealthExerciseSession
	if err := database.DB.
		Where("user_id = ? AND training_id IS NULL AND started_at >= ? AND started_at < ?",
			userID, start, end).
		Find(&sessions).Error; err != nil {
		return nil
	}
	valid := make([]model.HealthExerciseSession, 0, len(sessions))
	for _, s := range sessions {
		if !IsExcludedWorkoutType(s.ExerciseType) {
			valid = append(valid, s)
		}
	}
	return valid
}

// mondayBasedWeekday converts a timestamp to the 0=Mon, 6=Sun day index.
func mondayBasedWeekday(t time.Time) int {
	dayOfWeek := int(t.Weekday())
	if dayOfWeek == 0 {
		return 6
	}
	return dayOfWeek - 1
}

func computeHistory(userID uuid.UUID, minTarget int, loc *time.Location, now time.Time) []model.WeekSummary {
	currentWeekStart := rollingWeekStart(now)

	var history []model.WeekSummary

	for i := 1; i <= weeklyTargetHistoryWeeks; i++ {
		weekStart := currentWeekStart.AddDate(0, 0, -7*i)
		weekEnd := weekStart.AddDate(0, 0, 7)
		weekStartUTC, weekEndUTC := weekStart.UTC(), weekEnd.UTC()

		var trainings []model.Training
		database.DB.
			Where("(user_id = ? OR id IN (SELECT training_id FROM partners WHERE user_id = ?)) AND completed_at >= ? AND completed_at < ? AND completed_at IS NOT NULL",
				userID, userID, weekStartUTC, weekEndUTC).
			Find(&trainings)

		// history counts training days too: sessions on the same day
		// count once, valid unlinked external sessions included
		// (cycle 019).
		days := make(map[int]bool)
		for _, t := range trainings {
			if t.CompletedAt != nil {
				days[mondayBasedWeekday(t.CompletedAt.In(loc))] = true
			}
		}
		for _, s := range validExternalSessions(userID, weekStartUTC, weekEndUTC) {
			days[mondayBasedWeekday(s.StartedAt.In(loc))] = true
		}
		total := len(days)

		history = append(history, model.WeekSummary{
			WeekStart:     weekStart,
			DaysCompleted: total,
			OnTarget:      total >= minTarget,
		})
	}

	return history
}

// rollingWeekStart returns midnight 6 days before t: the first
// day of the rolling 7-day window that ends today (cycle 040).
func rollingWeekStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()-6, 0, 0, 0, 0, t.Location())
}
