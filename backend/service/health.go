package service

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	sleepWindowDays      = 30
	recoveryWindowDays   = 60
	sessionWindowDays    = 10
	sessionRetentionDays = 35
	dataRecencyMaxDays   = 3
	externalWorkoutDays  = 7
	enrichmentMaxDays    = 35
)

// excludedWorkoutTypes is the denylist of Health Connect workout types that
// never count as training (cycle 019): walking, rest or recovery markers,
// non-physical activities, and precision skills with marginal exertion.
// Every other type counts by default, including future enum values.
var excludedWorkoutTypes = map[string]bool{
	"ARCHERY":                  true,
	"BOWLING":                  true,
	"COOLDOWN":                 true,
	"CURLING":                  true,
	"EQUESTRIAN_SPORTS":        true,
	"FISHING":                  true,
	"GUIDED_BREATHING":         true,
	"GOLF":                     true,
	"HUNTING":                  true,
	"PARAGLIDING":              true,
	"PLAY":                     true,
	"PREPARATION_AND_RECOVERY": true,
	"SCUBA_DIVING":             true,
	"STAIRS":                   true,
	"UNDERWATER_DIVING":        true,
	"WALKING":                  true,
	"WALKING_TREADMILL":        true,
	"WHEELCHAIR_WALK_PACE":     true,
}

// IsExcludedWorkoutType reports whether a Health Connect workout type never
// counts as training (cycle 019). A type not in the exclusion list counts
// by default, including future enum values.
func IsExcludedWorkoutType(exerciseType string) bool {
	return excludedWorkoutTypes[exerciseType]
}

// ParseTimezone parses an IANA timezone string into a *time.Location.
// returns error if timezone is empty or invalid - callers should reject requests
// rather than silently defaulting to UTC (which causes data attribution bugs).
func ParseTimezone(tz string) (*time.Location, error) {
	if tz == "" {
		return nil, fmt.Errorf("timezone is required")
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	return loc, nil
}

func median(values []float64) float64 {
	sorted := make([]float64, len(values))
	copy(sorted, values)
	sort.Float64s(sorted)
	n := len(sorted)
	if n%2 == 0 {
		return (sorted[n/2-1] + sorted[n/2]) / 2
	}
	return sorted[n/2]
}

func clampFloat(v, min, max float64) float64 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// clampFloatOrZero preserves zero (meaning "not reported") but clamps nonzero values
func clampFloatOrZero(v, min, max float64) float64 {
	if v == 0 {
		return 0
	}
	return clampFloat(v, min, max)
}

func clampInt(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// clampIntOrZero preserves zero (meaning "not reported") but clamps nonzero values
func clampIntOrZero(v, min, max int) int {
	if v == 0 {
		return 0
	}
	return clampInt(v, min, max)
}

// SyncHealthData ingests raw health data from the client, aggregates metrics,
// upserts exercise sessions, correlates HR samples, and enriches trainings.
// loc is the client's timezone (from X-Timezone header) used for date attribution.
func SyncHealthData(userID uuid.UUID, req model.HealthSyncRequest, loc *time.Location) (*model.HealthSyncResponse, error) {
	now := clock.Now().UTC()
	sleepCutoff := now.AddDate(0, 0, -sleepWindowDays)
	recoveryCutoff := now.AddDate(0, 0, -recoveryWindowDays)
	// unlinked external sessions are retained 35 days (cycle 019): the
	// 4-week history needs at least 28 days, plus 7 days of late-sync
	// margin. Sessions already deleted under the old 10-day rule stay
	// deleted; no schema migration is needed, only this constant.
	sessionCutoff := now.AddDate(0, 0, -sessionRetentionDays)

	database.MaintainHealth(database.DB)

	// payload size limits — silently truncate oversized payloads
	const maxMetrics = 61
	const maxSessions = 100
	const maxWeights = 1
	if len(req.Metrics) > maxMetrics {
		req.Metrics = req.Metrics[:maxMetrics]
	}
	if len(req.Sessions) > maxSessions {
		req.Sessions = req.Sessions[:maxSessions]
	}
	if len(req.Weights) > maxWeights {
		req.Weights = req.Weights[:maxWeights]
	}

	log.Info().
		Int("metrics", len(req.Metrics)).
		Int("sessions", len(req.Sessions)).
		Int("weights", len(req.Weights)).
		Msg("health sync request received")

	resp := &model.HealthSyncResponse{
		MetricsSynced:  len(req.Metrics),
		SessionsSynced: len(req.Sessions),
	}

	if err := database.DB.Transaction(func(tx *gorm.DB) error {
		// 1. upsert daily metrics, split per metric group so each table
		// only ever holds its own retention window
		for _, m := range req.Metrics {
			date, err := time.Parse("2006-01-02", m.Date)
			if err != nil {
				log.Warn().Str("date", m.Date).Msg("invalid metric date, skipping")
				continue
			}
			if date.After(now) {
				log.Warn().Str("date", m.Date).Msg("metric date out of bounds, skipping")
				continue
			}
			if !date.Before(sleepCutoff) {
				sleep := model.HealthSleepDaily{
					UserID:     userID,
					Date:       date,
					SleepHours: clampFloatOrZero(m.SleepHours, 0, 16),
					SyncedAt:   now,
				}
				if err := tx.Clauses(clause.OnConflict{
					Columns: []clause.Column{{Name: "user_id"}, {Name: "date"}},
					DoUpdates: clause.Set{
						{Column: clause.Column{Name: "sleep_hours"}, Value: gorm.Expr("GREATEST(EXCLUDED.sleep_hours, health_sleep_daily.sleep_hours)")},
						{Column: clause.Column{Name: "synced_at"}, Value: gorm.Expr("EXCLUDED.synced_at")},
					},
				}).Create(&sleep).Error; err != nil {
					return err
				}
			}
			if !date.Before(recoveryCutoff) {
				recovery := model.HealthRecoveryDaily{
					UserID:    userID,
					Date:      date,
					RestingHR: clampIntOrZero(m.RestingHR, 25, 220),
					HRVRMSSD:  clampFloatOrZero(m.HRVRMSSD, 1, 300),
					SyncedAt:  now,
				}
				if err := tx.Clauses(clause.OnConflict{
					Columns: []clause.Column{{Name: "user_id"}, {Name: "date"}},
					DoUpdates: clause.Set{
						{Column: clause.Column{Name: "resting_hr"}, Value: gorm.Expr("GREATEST(EXCLUDED.resting_hr, health_recovery_daily.resting_hr)")},
						{Column: clause.Column{Name: "hrv_rmssd"}, Value: gorm.Expr("GREATEST(EXCLUDED.hrv_rmssd, health_recovery_daily.hrv_rmssd)")},
						{Column: clause.Column{Name: "synced_at"}, Value: gorm.Expr("EXCLUDED.synced_at")},
					},
				}).Create(&recovery).Error; err != nil {
					return err
				}
			}
		}

		// 2. upsert exercise sessions; the client sends avg/max HR only,
		// raw HR samples never leave the device
		for _, sess := range req.Sessions {
			if sess.HCRecordID == "" {
				continue
			}
			startedAt := time.UnixMilli(sess.StartedAt).UTC()
			endedAt := time.UnixMilli(sess.EndedAt).UTC()
			if startedAt.After(now) || startedAt.Before(sessionCutoff) {
				log.Warn().Str("record_id", sess.HCRecordID).Msg("session timestamp out of bounds, skipping")
				continue
			}
			if endedAt.Before(startedAt) {
				log.Warn().Str("record_id", sess.HCRecordID).Msg("session ended_at before started_at, skipping")
				continue
			}
			entry := model.HealthExerciseSession{
				ID:           uuid.New(),
				UserID:       userID,
				SourceApp:    sess.SourceApp,
				ExerciseType: sess.ExerciseType,
				StartedAt:    startedAt,
				EndedAt:      endedAt,
				AvgHR:        sess.AvgHR,
				MaxHR:        sess.MaxHR,
				HCRecordID:   sess.HCRecordID,
				SyncedAt:     now,
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "user_id"}, {Name: "hc_record_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"source_app", "exercise_type", "started_at", "ended_at", "avg_hr", "max_hr", "synced_at"}),
			}).Create(&entry).Error; err != nil {
				return err
			}
		}

		// 3. keep only the latest weight, straight on the profile
		if err := applyLatestWeight(tx, userID, req.Weights, now); err != nil {
			return err
		}

		// 4. process deletions from health connect changes API
		if len(req.DeletedRecordIDs) > 0 {
			if err := tx.Where("user_id = ? AND hc_record_id IN ?", userID, req.DeletedRecordIDs).
				Delete(&model.HealthExerciseSession{}).Error; err != nil {
				return err
			}
		}

		// unlinked external workouts age out after the retention window;
		// sessions linked to a Vigor training stay with the training
		if err := tx.Where("user_id = ? AND training_id IS NULL AND started_at < ?", userID, sessionCutoff).
			Delete(&model.HealthExerciseSession{}).Error; err != nil {
			return err
		}

		// 5. training enrichment
		return enrichTrainings(tx, userID)
	}); err != nil {
		return nil, err
	}

	// count totals and date ranges stored in DB
	var totalSessions int64
	database.DB.Model(&model.HealthExerciseSession{}).Where("user_id = ?", userID).Count(&totalSessions)
	resp.TotalMetrics = countHealthDays(userID)
	resp.TotalSessions = int(totalSessions)

	populateDateRanges(userID, &resp.MetricsFrom, &resp.MetricsTo, &resp.SessionsFrom, &resp.SessionsTo)

	return resp, nil
}

// GetHealthStats returns total counts of stored metrics and sessions for a user.
func GetHealthStats(userID uuid.UUID) (*model.HealthStatsResponse, error) {
	var totalSessions int64
	database.DB.Model(&model.HealthExerciseSession{}).Where("user_id = ?", userID).Count(&totalSessions)
	resp := &model.HealthStatsResponse{
		TotalMetrics:  countHealthDays(userID),
		TotalSessions: int(totalSessions),
	}
	populateDateRanges(userID, &resp.MetricsFrom, &resp.MetricsTo, &resp.SessionsFrom, &resp.SessionsTo)
	return resp, nil
}

// GetHealthManifest returns, per metric group, the dates already on the
// server inside that group's window, so the client only pulls what is
// missing for each metric.
func GetHealthManifest(userID uuid.UUID) (*model.HealthManifestResponse, error) {
	now := clock.Now().UTC()
	datesFor := func(modelObj any, days int) ([]string, error) {
		var dates []struct{ Date time.Time }
		if err := database.DB.Model(modelObj).
			Where("user_id = ? AND date > ?", userID, now.AddDate(0, 0, -days)).
			Select("date").Order("date DESC").Scan(&dates).Error; err != nil {
			return nil, err
		}
		out := make([]string, 0, len(dates))
		for _, d := range dates {
			out = append(out, d.Date.Format("2006-01-02"))
		}
		return out, nil
	}

	sleepDates, err := datesFor(&model.HealthSleepDaily{}, sleepWindowDays)
	if err != nil {
		return nil, err
	}
	recoveryDates, err := datesFor(&model.HealthRecoveryDaily{}, recoveryWindowDays)
	if err != nil {
		return nil, err
	}

	var sessionDates []struct {
		StartedAt time.Time `gorm:"column:started_at"`
	}
	sessionSet := make([]string, 0)
	if err := database.DB.Model(&model.HealthExerciseSession{}).
		Where("user_id = ? AND started_at > ?", userID, now.AddDate(0, 0, -sessionRetentionDays)).
		Select("started_at").Scan(&sessionDates).Error; err == nil {
		seen := make(map[string]struct{})
		for _, sd := range sessionDates {
			k := sd.StartedAt.UTC().Format("2006-01-02")
			if _, ok := seen[k]; !ok {
				seen[k] = struct{}{}
				sessionSet = append(sessionSet, k)
			}
		}
	}

	return &model.HealthManifestResponse{
		SleepDates:    sleepDates,
		RecoveryDates: recoveryDates,
		SessionDates:  sessionSet,
	}, nil
}

// populateDateRanges queries min/max dates for metrics and sessions
func populateDateRanges(userID uuid.UUID, metricsFrom, metricsTo, sessionsFrom, sessionsTo *string) {
	var mRange struct{ MinDate, MaxDate *time.Time }
	database.DB.Model(&model.HealthRecoveryDaily{}).
		Where("user_id = ?", userID).
		Select("MIN(date) as min_date, MAX(date) as max_date").
		Scan(&mRange)
	if mRange.MinDate != nil {
		*metricsFrom = mRange.MinDate.Format("2006-01-02")
		// MaxDate can be nil while MinDate is set when the driver
		// cannot scan the aggregate back (sqlite returns MIN/MAX time
		// aggregates as strings); never dereference it unchecked.
		if mRange.MaxDate != nil {
			*metricsTo = mRange.MaxDate.Format("2006-01-02")
		}
	}

	var sRange struct{ MinDate, MaxDate *time.Time }
	database.DB.Model(&model.HealthExerciseSession{}).
		Where("user_id = ?", userID).
		Select("MIN(started_at) as min_date, MAX(started_at) as max_date").
		Scan(&sRange)
	if sRange.MinDate != nil {
		*sessionsFrom = sRange.MinDate.Format(time.RFC3339)
		if sRange.MaxDate != nil {
			*sessionsTo = sRange.MaxDate.Format(time.RFC3339)
		}
	}
}

func countHealthDays(userID uuid.UUID) int {
	var sleepCount, recoveryCount int64
	database.DB.Model(&model.HealthSleepDaily{}).Where("user_id = ?", userID).Count(&sleepCount)
	database.DB.Model(&model.HealthRecoveryDaily{}).Where("user_id = ?", userID).Count(&recoveryCount)
	if recoveryCount > sleepCount {
		return int(recoveryCount)
	}
	return int(sleepCount)
}

// workoutFamily groups the counted workout types (cycle 019) by the kind
// of training they are: strength, cardio, mobility, or general (plausible
// for any methodology, e.g. team sports). Excluded types have no family
// and never link; unknown types count by default and link as general.
var workoutFamily = func() map[string]string {
	families := map[string][]string{
		"strength": {
			"BARRE", "BOXING", "CALISTHENICS", "CLIMBING", "CORE_TRAINING",
			"FENCING", "FUNCTIONAL_STRENGTH_TRAINING", "GYMNASTICS", "KICKBOXING",
			"MARTIAL_ARTS", "PILATES", "ROCK_CLIMBING", "STEP_TRAINING",
			"STRENGTH_TRAINING", "TRADITIONAL_STRENGTH_TRAINING", "WEIGHTLIFTING",
			"WRESTLING",
		},
		"cardio": {
			"BIKING", "BIKING_STATIONARY", "CROSS_COUNTRY_SKIING",
			"DOWNHILL_SKIING", "ELLIPTICAL", "HAND_CYCLING", "HIKING",
			"ICE_SKATING", "JUMP_ROPE", "PADDLE_SPORTS", "ROWING", "ROWING_MACHINE",
			"RUNNING", "RUNNING_TREADMILL", "SAILING", "SKATING", "SKIING",
			"SNOWBOARDING", "SNOWSHOEING", "STAIR_CLIMBING", "STAIR_CLIMBING_MACHINE",
			"SURFING", "SWIMMING", "SWIMMING_OPEN_WATER", "SWIMMING_POOL",
			"WATER_FITNESS",
		},
		"mobility": {
			"CARDIO_DANCE", "DANCING", "FLEXIBILITY", "MIND_AND_BODY",
			"SOCIAL_DANCE", "TAI_CHI", "YOGA",
		},
		"general": {
			"AMERICAN_FOOTBALL", "AUSTRALIAN_FOOTBALL", "BADMINTON",
			"BASEBALL", "BASKETBALL", "CRICKET", "CROSS_TRAINING", "DISC_SPORTS",
			"FITNESS_GAMING", "FRISBEE_DISC", "HANDBALL",
			"HIGH_INTENSITY_INTERVAL_TRAINING", "HOCKEY", "LACROSSE", "MIXED_CARDIO",
			"PICKLEBALL", "RACQUETBALL", "RUGBY", "SNOW_SPORTS", "SOCCER",
			"SOFTBALL", "SQUASH", "TABLE_TENNIS", "TENNIS", "TRACK_AND_FIELD",
			"VOLLEYBALL", "WATER_POLO", "WATER_SPORTS", "WHEELCHAIR",
			"WHEELCHAIR_RUN_PACE",
		},
	}
	out := make(map[string]string, 80)
	for family, types := range families {
		for _, typ := range types {
			out[typ] = family
		}
	}
	return out
}()

// methodologyFamilies lists the workout families plausible for each Vigor
// methodology (cycle 019, R5). An empty or unknown methodology only
// accepts general types.
var methodologyFamilies = map[string][]string{
	"strength":  {"strength", "general"},
	"supersets": {"strength", "general"},
	"endurance": {"cardio", "general"},
	"circuit":   {"strength", "cardio", "general"},
	"hiit":      {"strength", "cardio", "general"},
	"emom":      {"strength", "cardio", "general"},
	"amrap":     {"strength", "cardio", "general"},
	"for_time":  {"strength", "cardio", "general"},
	"mobility":  {"mobility", "general"},
}

// isPlausibleForMethodology reports whether an external session of the
// given type could be the same session as a Vigor training of the given
// methodology. Excluded types (e.g. walking) are never plausible.
func isPlausibleForMethodology(exerciseType, methodology string) bool {
	if IsExcludedWorkoutType(exerciseType) {
		return false
	}
	family, ok := workoutFamily[exerciseType]
	if !ok {
		family = "general" // unknown type counts by default, links as general
	}
	for _, allowed := range methodologyFamilies[methodology] {
		if family == allowed {
			return true
		}
	}
	// empty or unknown methodology: general only
	return family == "general"
}

// windowsLinkable reports whether a Vigor training window and an external
// session window are the same session (cycle 019, R5): time overlap of at
// least 50% of the shorter window, or — when the windows do not overlap —
// a gap of at most 30 minutes (midnight crossover, watch starting late).
// A zero-duration training window is a point and can only link by the gap.
func windowsLinkable(trainStart, trainEnd, sessStart, sessEnd time.Time) bool {
	overlapStart := trainStart
	if sessStart.After(overlapStart) {
		overlapStart = sessStart
	}
	overlapEnd := trainEnd
	if sessEnd.Before(overlapEnd) {
		overlapEnd = sessEnd
	}
	if overlap := overlapEnd.Sub(overlapStart); overlap > 0 {
		shorter := trainEnd.Sub(trainStart)
		if sessDur := sessEnd.Sub(sessStart); sessDur < shorter {
			shorter = sessDur
		}
		if shorter <= 0 {
			return false
		}
		return overlap*2 >= shorter
	}
	var gap time.Duration
	if !sessEnd.After(trainStart) {
		gap = trainStart.Sub(sessEnd)
	} else {
		gap = sessStart.Sub(trainEnd)
	}
	return gap <= 30*time.Minute
}

// enrichTrainings matches unlinked exercise sessions to completed Vigor trainings.
// a session links to a training when their time windows link (overlap of at
// least 50% of the shorter window, or a gap of at most 30 minutes) and the
// session type is plausible for the training methodology. Matching is
// one-to-one; among candidates the closest duration wins. The link is
// timezone-free by construction: it compares absolute windows, so a
// midnight crossover links instead of falling on two different days.
func enrichTrainings(tx *gorm.DB, userID uuid.UUID) error {
	enrichmentCutoff := clock.Now().UTC().AddDate(0, 0, -enrichmentMaxDays)

	var unlinkedSessions []model.HealthExerciseSession
	if err := tx.Where("user_id = ? AND training_id IS NULL AND started_at > ?", userID, enrichmentCutoff).
		Find(&unlinkedSessions).Error; err != nil {
		return err
	}

	// load completed trainings accessible to the user and not yet linked to any
	// session owned by that user.
	var trainings []model.Training
	if err := tx.Where(
		`(user_id = ? OR id IN (SELECT training_id FROM partners WHERE user_id = ?))
		AND completed_at IS NOT NULL AND completed_at > ?
		AND id NOT IN (SELECT training_id FROM health_exercise_sessions WHERE training_id IS NOT NULL AND user_id = ?)`,
		userID, userID, enrichmentCutoff, userID,
	).Find(&trainings).Error; err != nil {
		return err
	}

	if len(trainings) == 0 || len(unlinkedSessions) == 0 {
		return nil
	}

	type trainingWindow struct {
		training model.Training
		start    time.Time
		end      time.Time
		dur      time.Duration
	}
	windows := make([]trainingWindow, 0, len(trainings))
	for _, t := range trainings {
		dur := time.Duration(t.Duration) * time.Second
		if t.CompletedIn != nil && *t.CompletedIn > 0 {
			dur = time.Duration(*t.CompletedIn) * time.Second
		}
		if dur < 0 {
			dur = 0
		}
		end := *t.CompletedAt
		windows = append(windows, trainingWindow{t, end.Add(-dur), end, dur})
	}

	matched := map[uuid.UUID]bool{}
	for _, session := range unlinkedSessions {
		sessionDur := session.EndedAt.Sub(session.StartedAt)

		// among linkable candidates, pick the one with closest duration match
		bestIdx := -1
		bestDiff := time.Duration(1<<63 - 1)
		for i, w := range windows {
			if matched[w.training.ID] {
				continue
			}
			if !isPlausibleForMethodology(session.ExerciseType, w.training.Methodology) {
				continue
			}
			if !windowsLinkable(w.start, w.end, session.StartedAt, session.EndedAt) {
				continue
			}
			diff := sessionDur - w.dur
			if diff < 0 {
				diff = -diff
			}
			if diff < bestDiff {
				bestDiff = diff
				bestIdx = i
			}
		}

		if bestIdx >= 0 {
			if err := tx.Model(&model.HealthExerciseSession{}).
				Where("id = ?", session.ID).
				Update("training_id", windows[bestIdx].training.ID).Error; err != nil {
				return err
			}
			matched[windows[bestIdx].training.ID] = true
		}
	}

	return nil
}

// linkHealthSessions retries the external-session link outside a health
// sync: when a training completes (or its completed_in changes) after the
// sessions already synced, the link must not wait for the next sync.
func linkHealthSessions(userID uuid.UUID) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		return enrichTrainings(tx, userID)
	})
}

// DisconnectHealth deletes all health data for a user and sets a disconnected flag.
func DisconnectHealth(userID uuid.UUID) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&model.HealthExerciseSession{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&model.HealthSleepDaily{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&model.HealthRecoveryDaily{}).Error; err != nil {
			return err
		}
		return tx.Model(&model.Profile{}).Where("user_id = ?", userID).Update("health_disconnected", true).Error
	})
}

// GetHealthSnapshot computes on-demand baselines and returns a snapshot for prompt injection.
// Returns nil when no data is available or data is stale (>3 days old).
func GetHealthSnapshot(userID uuid.UUID, loc *time.Location) (*model.HealthSnapshot, error) {
	nowLocal := clock.Now().UTC().In(loc)
	sleepCutoff := nowLocal.AddDate(0, 0, -sleepWindowDays).Format("2006-01-02")
	recoveryCutoff := nowLocal.AddDate(0, 0, -recoveryWindowDays).Format("2006-01-02")

	var sleepRows []model.HealthSleepDaily
	if err := database.DB.Where("user_id = ? AND date > ?", userID, sleepCutoff).
		Order("date DESC").Find(&sleepRows).Error; err != nil {
		return nil, err
	}
	var recoveryRows []model.HealthRecoveryDaily
	if err := database.DB.Where("user_id = ? AND date > ?", userID, recoveryCutoff).
		Order("date DESC").Find(&recoveryRows).Error; err != nil {
		return nil, err
	}
	if len(sleepRows) == 0 && len(recoveryRows) == 0 {
		return nil, nil
	}

	// data recency check: the freshest row of either group must be within 3 days
	freshest := time.Time{}
	if len(sleepRows) > 0 {
		freshest = sleepRows[0].Date
	}
	if len(recoveryRows) > 0 && recoveryRows[0].Date.After(freshest) {
		freshest = recoveryRows[0].Date
	}
	if clock.Now().Sub(freshest).Hours()/24 > float64(dataRecencyMaxDays) {
		return nil, nil
	}

	byDate := make(map[string]*model.HealthDailyMetric)
	merge := func(date time.Time) *model.HealthDailyMetric {
		k := date.Format("2006-01-02")
		m, ok := byDate[k]
		if !ok {
			m = &model.HealthDailyMetric{Date: date}
			byDate[k] = m
		}
		return m
	}
	for _, r := range sleepRows {
		merge(r.Date).SleepHours = r.SleepHours
	}
	for _, r := range recoveryRows {
		m := merge(r.Date)
		m.RestingHR = r.RestingHR
		m.HRVRMSSD = r.HRVRMSSD
	}

	// today = freshest merged day; presence comes from that day's values,
	// so a metric the device stopped reporting reads as absent, not as
	// its last known value
	var today *model.HealthDailyMetric
	for _, m := range byDate {
		if today == nil || m.Date.After(today.Date) {
			today = m
		}
	}
	if today == nil {
		return nil, nil
	}

	snapshot := &model.HealthSnapshot{
		SleepHours:   today.SleepHours,
		HRVRMSSD:     today.HRVRMSSD,
		RestingHR:    today.RestingHR,
		BaselineDays: len(sleepRows),
		RecoveryDays: len(recoveryRows),
		// 0 means "not reported" for these metrics (see ingest clamp), not a real reading —
		// devices often sync sleep but omit HRV/RHR. mark presence so the prompt can
		// skip absent metrics instead of rendering a spurious extreme "0".
		SleepPresent: today.SleepHours > 0,
		HRVPresent:   today.HRVRMSSD > 0,
		RHRPresent:   today.RestingHR > 0,
	}

	var sleepSamples []float64
	for _, r := range sleepRows {
		if r.SleepHours > 0 {
			sleepSamples = append(sleepSamples, r.SleepHours)
		}
	}
	if len(sleepSamples) > 0 {
		snapshot.SleepBaseline = median(sleepSamples)
		if snapshot.SleepBaseline > 0 {
			snapshot.SleepDeviation = (snapshot.SleepHours - snapshot.SleepBaseline) / snapshot.SleepBaseline * 100
		}
	}

	// HRV: log-transform daily RMSSD, compare the trailing 7-day average
	// against the preceding 28-day reference in SD units
	type hrvPoint struct {
		daysAgo int
		ln      float64
		raw     float64
	}
	var points []hrvPoint
	todayDate := today.Date
	for _, r := range recoveryRows {
		if r.HRVRMSSD <= 0 {
			continue
		}
		points = append(points, hrvPoint{
			daysAgo: int(todayDate.Sub(r.Date).Hours() / 24),
			ln:      math.Log(r.HRVRMSSD),
			raw:     r.HRVRMSSD,
		})
	}
	if len(points) > 0 {
		var recentLn, refLn []float64
		var recentRaw, allRaw []float64
		for _, pt := range points {
			allRaw = append(allRaw, pt.raw)
			if pt.daysAgo < 7 {
				recentLn = append(recentLn, pt.ln)
				recentRaw = append(recentRaw, pt.raw)
			} else if pt.daysAgo < 35 {
				refLn = append(refLn, pt.ln)
			}
		}
		snapshot.HRVBaseline = median(allRaw)
		if len(recentRaw) > 0 {
			snapshot.HRVRecentAvg = median(recentRaw)
			if snapshot.HRVBaseline > 0 {
				snapshot.HRVDeviation = (snapshot.HRVRecentAvg - snapshot.HRVBaseline) / snapshot.HRVBaseline * 100
			}
		}
		if len(recentLn) >= 3 && len(refLn) >= 7 {
			meanRecent := mean(recentLn)
			meanRef := mean(refLn)
			sd := stdDev(refLn, meanRef)
			if sd > 0 {
				snapshot.HRVZScore = (meanRecent - meanRef) / sd
				snapshot.HRVHasZScore = true
				snapshot.HRVBaseline = math.Exp(meanRef)
			}
		}
	}

	// RHR: baseline median over the recovery window, deviation of the
	// trailing 3-day average in bpm
	var rhrSamples, rhrRecent []float64
	for _, r := range recoveryRows {
		if r.RestingHR <= 0 {
			continue
		}
		rhrSamples = append(rhrSamples, float64(r.RestingHR))
		if int(todayDate.Sub(r.Date).Hours()/24) < 3 {
			rhrRecent = append(rhrRecent, float64(r.RestingHR))
		}
	}
	if len(rhrSamples) > 0 {
		snapshot.RHRBaseline = median(rhrSamples)
		if snapshot.RHRBaseline > 0 {
			snapshot.RHRDeviation = (float64(snapshot.RestingHR) - snapshot.RHRBaseline) / snapshot.RHRBaseline * 100
		}
		if len(rhrRecent) > 0 {
			snapshot.RHRDeviationBpm = mean(rhrRecent) - snapshot.RHRBaseline
		}
	}

	// external workouts (last 7 days, unlinked to Vigor trainings)
	externalCutoff := clock.Now().UTC().AddDate(0, 0, -externalWorkoutDays)
	var externalSessions []model.HealthExerciseSession
	if err := database.DB.Where("user_id = ? AND training_id IS NULL AND started_at > ?", userID, externalCutoff).
		Order("started_at DESC").
		Find(&externalSessions).Error; err != nil {
		log.Warn().Err(err).Msg("failed to query external workouts")
	}

	for _, sess := range externalSessions {
		// excluded types (e.g. recorded walks) never count anywhere
		// (cycle 019, R4/R6/R7); the readiness load follows from this
		// list, so it drops the walk load too.
		if IsExcludedWorkoutType(sess.ExerciseType) {
			continue
		}
		daysAgo := int(clock.Now().Sub(sess.StartedAt).Hours() / 24)
		durationMins := int(sess.EndedAt.Sub(sess.StartedAt).Minutes())
		snapshot.ExternalWorkouts = append(snapshot.ExternalWorkouts, model.ExternalWorkoutSummary{
			DaysAgo:      daysAgo,
			HoursAgo:     clock.Now().Sub(sess.EndedAt).Hours(),
			ExerciseType: sess.ExerciseType,
			DurationMins: durationMins,
			AvgHR:        sess.AvgHR,
			MaxHR:        sess.MaxHR,
		})
	}

	return snapshot, nil
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func stdDev(values []float64, meanValue float64) float64 {
	if len(values) < 2 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		d := v - meanValue
		sum += d * d
	}
	return math.Sqrt(sum / float64(len(values)-1))
}

// GetExerciseSessionForTraining returns the linked exercise session for a training, if any.
func GetExerciseSessionForTraining(trainingID, userID uuid.UUID) (*model.HealthExerciseSession, error) {
	var sessions []model.HealthExerciseSession
	if err := database.DB.Where("training_id = ? AND user_id = ?", trainingID, userID).Find(&sessions).Error; err != nil {
		return nil, err
	}

	if len(sessions) == 0 {
		return nil, nil
	}
	if len(sessions) == 1 {
		return &sessions[0], nil
	}

	return &sessions[0], nil
}

// GetHealthDaily returns the last 7 days of health metrics and unlinked exercise sessions.
func GetHealthDaily(userID uuid.UUID, loc *time.Location) (*model.HealthDailyResponse, error) {
	now := clock.Now().UTC().In(loc)
	today := now.Format("2006-01-02")

	var sleepRows []model.HealthSleepDaily
	if err := database.DB.Where("user_id = ? AND date >= ?", userID, today).
		Order("date DESC").Find(&sleepRows).Error; err != nil {
		return nil, err
	}
	var recoveryRows []model.HealthRecoveryDaily
	if err := database.DB.Where("user_id = ? AND date >= ?", userID, today).
		Order("date DESC").Find(&recoveryRows).Error; err != nil {
		return nil, err
	}

	byDate := make(map[string]*model.HealthDailyMetric)
	order := make([]string, 0)
	merge := func(date time.Time) *model.HealthDailyMetric {
		k := date.Format("2006-01-02")
		m, ok := byDate[k]
		if !ok {
			m = &model.HealthDailyMetric{Date: date}
			byDate[k] = m
			order = append(order, k)
		}
		return m
	}
	for _, r := range sleepRows {
		merge(r.Date).SleepHours = r.SleepHours
	}
	for _, r := range recoveryRows {
		m := merge(r.Date)
		m.RestingHR = r.RestingHR
		m.HRVRMSSD = r.HRVRMSSD
	}
	sort.Strings(order)
	metrics := make([]model.HealthDailyMetric, 0, len(order))
	for i := len(order) - 1; i >= 0; i-- {
		metrics = append(metrics, *byDate[order[i]])
	}

	var sessions []model.HealthExerciseSession
	if err := database.DB.Where("user_id = ? AND training_id IS NULL AND started_at > ?", userID, now.AddDate(0, 0, -sessionWindowDays)).
		Order("started_at DESC").
		Find(&sessions).Error; err != nil {
		return nil, err
	}

	return &model.HealthDailyResponse{
		Metrics:  metrics,
		Sessions: sessions,
	}, nil
}

// PopulateHasHealthSession sets HasHealthSession on each training by checking
// for linked health_exercise_sessions owned by the requesting user.
func PopulateHasHealthSession(trainings []model.Training, userID uuid.UUID) {
	if len(trainings) == 0 {
		return
	}

	trainingIDs := make([]uuid.UUID, 0, len(trainings))
	for _, t := range trainings {
		trainingIDs = append(trainingIDs, t.ID)
	}

	var linkedIDs []uuid.UUID
	database.DB.Model(&model.HealthExerciseSession{}).
		Where("training_id IN ? AND user_id = ?", trainingIDs, userID).
		Distinct("training_id").
		Pluck("training_id", &linkedIDs)

	linkedSet := make(map[uuid.UUID]bool, len(linkedIDs))
	for _, id := range linkedIDs {
		linkedSet[id] = true
	}

	for i := range trainings {
		trainings[i].HasHealthSession = linkedSet[trainings[i].ID]
	}
}
