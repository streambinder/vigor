package service

import (
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
)

const (
	ProficiencyHalfLife     = 30.0 // days after which proficiency decays to 50%
	MinProficiencyRetention = 0.3  // minimum fraction of proficiency retained (floor)
)

// GetProficiencies returns decayed proficiencies per muscle group for a user.
func GetProficiencies(userID uuid.UUID) (map[string]float64, error) {
	var records []struct {
		Muscle     string
		MaxValue   float64
		LastSeenAt time.Time
	}

	// decay from most-recent demonstration, not from when the peak was achieved.
	// a user who keeps training chest at difficulty 40 (below their peak of 60) should
	// not have their peak treated as 60+ days stale just because they never re-hit it.
	err := database.DB.Raw(`
		SELECT muscle,
		       MAX(value)      AS max_value,
		       MAX(created_at) AS last_seen_at
		FROM proficiencies
		WHERE user_id = ?
		GROUP BY muscle
	`, userID).Scan(&records).Error
	if err != nil {
		return nil, err
	}

	now := time.Now()
	result := make(map[string]float64)
	for _, r := range records {
		result[r.Muscle] = DecayProficiency(r.MaxValue, r.LastSeenAt, now)
	}
	return result, nil
}

// GetAverageProficiencies returns the average proficiency per muscle group across multiple users.
// for partnered workouts this balances exercises for mixed proficiency levels.
func GetAverageProficiencies(userIDs []uuid.UUID) (map[string]float64, error) {
	if len(userIDs) == 0 {
		return make(map[string]float64), nil
	}
	if len(userIDs) == 1 {
		return GetProficiencies(userIDs[0])
	}

	allProficiencies := make([]map[string]float64, 0, len(userIDs))
	for _, userID := range userIDs {
		proficiencies, err := GetProficiencies(userID)
		if err != nil {
			return nil, err
		}
		allProficiencies = append(allProficiencies, proficiencies)
	}
	return averageProficiencies(allProficiencies), nil
}

// averageProficiencies computes the average proficiency per muscle group,
// only including muscles where all users have proficiency data.
func averageProficiencies(allProficiencies []map[string]float64) map[string]float64 {
	muscleSums := make(map[string]float64)
	muscleCounts := make(map[string]int)
	for _, proficiencies := range allProficiencies {
		for muscle, value := range proficiencies {
			muscleSums[muscle] += value
			muscleCounts[muscle]++
		}
	}

	result := make(map[string]float64)
	for muscle, sum := range muscleSums {
		if muscleCounts[muscle] == len(allProficiencies) {
			result[muscle] = sum / float64(len(allProficiencies))
		}
	}
	return result
}

// GetProficiencyCalibration returns calibration count per muscle group
// as distinct completed trainings that produced proficiency records for each muscle.
func GetProficiencyCalibration(userID uuid.UUID) (map[string]int, error) {
	var counts []struct {
		Muscle string
		Count  int
	}

	err := database.DB.Raw(`
		SELECT muscle, COUNT(DISTINCT training_id) as count
		FROM proficiencies
		WHERE user_id = ?
		GROUP BY muscle
	`, userID).Scan(&counts).Error
	if err != nil {
		return nil, err
	}

	result := make(map[string]int)
	for _, c := range counts {
		result[c.Muscle] = c.Count
	}
	return result, nil
}

// GetTrainingsCompleteCount returns the number of completed trainings for a user,
// including trainings they own and trainings where they participated as a partner.
// Valid unlinked external sessions count too (cycle 019). This is a
// lifetime session total: unlike the weekly counters, which count
// training days, every session counts here.
func GetTrainingsCompleteCount(userID uuid.UUID) (int, error) {
	var ownedCount, partneredCount int64
	if err := database.DB.Model(&model.Training{}).
		Where("user_id = ? AND completed_at IS NOT NULL", userID).
		Count(&ownedCount).Error; err != nil {
		return 0, err
	}
	if err := database.DB.Model(&model.Partner{}).
		Joins("JOIN trainings ON trainings.id = partners.training_id").
		Where("partners.user_id = ? AND trainings.completed_at IS NOT NULL", userID).
		Count(&partneredCount).Error; err != nil {
		return 0, err
	}
	var external []model.HealthExerciseSession
	if err := database.DB.Where("user_id = ? AND training_id IS NULL", userID).
		Find(&external).Error; err != nil {
		return 0, err
	}
	externalCount := 0
	for _, s := range external {
		if !IsExcludedWorkoutType(s.ExerciseType) {
			externalCount++
		}
	}
	return int(ownedCount+partneredCount) + externalCount, nil
}

// GetPartneredTrainingsCount returns the number of completed partnered trainings,
// including trainings the user owns with partners and trainings where they're a partner.
func GetPartneredTrainingsCount(userID uuid.UUID) (int, error) {
	var ownedWithPartners, asPartner int64
	// trainings user owns that have at least one partner
	if err := database.DB.Model(&model.Training{}).
		Where("user_id = ? AND completed_at IS NOT NULL AND EXISTS (SELECT 1 FROM partners WHERE partners.training_id = trainings.id)", userID).
		Count(&ownedWithPartners).Error; err != nil {
		return 0, err
	}
	// trainings where user participated as partner
	if err := database.DB.Model(&model.Partner{}).
		Joins("JOIN trainings ON trainings.id = partners.training_id").
		Where("partners.user_id = ? AND trainings.completed_at IS NOT NULL", userID).
		Count(&asPartner).Error; err != nil {
		return 0, err
	}
	return int(ownedWithPartners + asPartner), nil
}

// DecayProficiency reduces proficiency based on time since last demonstration.
func DecayProficiency(proficiency float64, demonstratedAt, now time.Time) float64 {
	daysSince := now.Sub(demonstratedAt).Hours() / 24
	if daysSince <= 0 {
		return proficiency
	}
	retention := math.Pow(0.5, daysSince/ProficiencyHalfLife)
	if retention < MinProficiencyRetention {
		retention = MinProficiencyRetention
	}
	return proficiency * retention
}

// ModifierImpact calculates total progression impact from applied modifiers.
func ModifierImpact(modifierIDs []string, weightKg float64, allModifiers map[string]*model.Modifier) float64 {
	if len(modifierIDs) == 0 {
		return 0
	}
	var total float64
	for _, modifierID := range modifierIDs {
		modifier, ok := allModifiers[modifierID]
		if !ok {
			continue
		}
		if modifier.IsWeighted {
			total += modifier.ProgressionImpact * weightKg
		} else {
			total += modifier.ProgressionImpact
		}
	}
	return total
}

// ProgressiveMargin returns a proficiency margin based on completed training count.
// New users get wider margins to ensure exercise variety, gradually tightening
// as we gather enough history for personalized proficiency filtering.
func ProgressiveMargin(completedTrainings int) float64 {
	switch {
	case completedTrainings == 0:
		return 45.0
	case completedTrainings <= 2:
		return 35.0
	case completedTrainings <= 4:
		return 25.0
	default:
		return 15.0
	}
}

// IsPositiveFeedback returns true if the feedback indicates successful completion.
func IsPositiveFeedback(feedback string) bool {
	return feedback != model.FeedbackImpossible &&
		feedback != model.FeedbackTooHard
}

// RecordProficiencies writes proficiency records for a user based
// on training activities. The record follows the performed
// identity (cycle 043): a swapped activity credits the performed
// exercise's difficulty and primary muscle at the actual weight,
// deduplicated by performed identity, and the proposed modifiers
// do not transfer to a different exercise. A skipped activity
// demonstrates nothing and records nothing. The rating still
// gates on the proposed exercise, whose dose it rates.
func RecordProficiencies(userID, trainingID uuid.UUID, activities []*model.Activity, activityFeedback map[string]string, activityActuals map[string]model.ActivityActual, exerciseMap map[string]*model.Exercise, modifierMap map[string]*model.Modifier) error {
	// process activities — collect max effective difficulty per primary muscle within this training
	muscleMax := make(map[string]float64)
	seen := make(map[string]bool)
	for _, activity := range activities {
		actual, recorded := activityActuals[activity.ID]
		if recorded && actual.Skipped {
			continue
		}
		feedback := activityFeedback[activity.ExerciseID]
		if feedback == "" {
			// Feedback keyed by a removed duplicate id resolves
			// to the survivor activity (cycle 029).
			if ex := exerciseMap[activity.ExerciseID]; ex != nil {
				feedback = activityFeedback[ex.ID]
			}
		}
		if !IsPositiveFeedback(feedback) {
			continue
		}

		performedID := actual.PerformedExerciseID(activity.ExerciseID)
		if seen[performedID] {
			continue
		}
		seen[performedID] = true
		exercise := exerciseMap[performedID]
		if exercise == nil || len(exercise.Muscles) == 0 {
			continue
		}
		muscle := exercise.Muscles[0]

		impact := 0.0
		if !actual.Swapped(activity.ExerciseID) {
			weight := activity.WeightKg
			if recorded && actual.WeightKg != nil {
				weight = *actual.WeightKg
			}
			impact = ModifierImpact(activity.Modifiers, weight, modifierMap)
		}
		effective := float64(exercise.Difficulty) + impact
		if effective > muscleMax[muscle] {
			muscleMax[muscle] = effective
		}
	}

	// write one record per muscle: always write to update recency, even if below all-time peak.
	// GetProficiencies uses MAX(value) for the score and MAX(created_at) for decay — so writing
	// a below-peak row is harmless for the score but correctly refreshes the decay clock.
	toInsert := make([]model.Proficiency, 0, len(muscleMax))
	for muscle, effective := range muscleMax {
		toInsert = append(toInsert, model.Proficiency{
			UserID:     userID,
			TrainingID: trainingID,
			Muscle:     muscle,
			Value:      effective,
		})
	}

	if len(toInsert) == 0 {
		return nil
	}
	return database.DB.Create(&toInsert).Error
}
