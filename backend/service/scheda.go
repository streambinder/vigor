package service

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/llm"
	"github.com/streambinder/vigor/llm/pipeline"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var (
	ErrSchedaNotFound    = errors.New("scheda not found")
	ErrSchedaArchived    = errors.New("scheda is archived")
	ErrSchedaDayNotFound = errors.New("scheda day not found")
	ErrSchedaGymNotFound = errors.New("scheda gym not found")
)

// Readiness bands for scheda generation (cycle 028): readiness
// scales load only, never sets or reps. Below the postpone
// score the generator proposes to postpone the scheda day and
// persists nothing; the scheda is never cut in silence.
const (
	schedaPostponeScore   = 35
	schedaCautiousScore   = 50
	schedaFullScore       = 70
	schedaCautiousFactor  = 0.9
	schedaModerateFactor  = 0.95
	schedaHistoryDays     = 90
	schedaHistoryMaxRows  = 60
	schedaSectionRestSecs = 60
)

// schedaCatalogSets loads the catalog ID sets validation reads.
func schedaCatalogSets() (exercises, modifiers map[string]bool, err error) {
	var exerciseIDs []string
	if err := database.Knowledge.Model(&model.Exercise{}).Pluck("id", &exerciseIDs).Error; err != nil {
		return nil, nil, err
	}
	exercises = make(map[string]bool, len(exerciseIDs))
	for _, id := range exerciseIDs {
		exercises[id] = true
	}
	var modifierIDs []string
	if err := database.Knowledge.Model(&model.Modifier{}).Pluck("id", &modifierIDs).Error; err != nil {
		return nil, nil, err
	}
	modifiers = make(map[string]bool, len(modifierIDs)+1)
	for _, id := range modifierIDs {
		modifiers[id] = true
	}
	modifiers[WeightModifier] = true
	return exercises, modifiers, nil
}

// assignSchedaIDs fills missing element identities. The builder
// sends stable IDs on edit; a missing ID is a new element.
func assignSchedaIDs(days []model.SchedaDay) {
	assign := func(id *string) {
		if strings.TrimSpace(*id) == "" {
			*id = uuid.NewString()
		}
	}
	for i := range days {
		assign(&days[i].ID)
		blocks := []*model.SchedaBlock{}
		for j := range days[i].Warmup {
			blocks = append(blocks, &days[i].Warmup[j])
		}
		for j := range days[i].Work {
			assign(&days[i].Work[j].ID)
			for k := range days[i].Work[j].Blocks {
				blocks = append(blocks, &days[i].Work[j].Blocks[k])
			}
		}
		for j := range days[i].Cooldown {
			blocks = append(blocks, &days[i].Cooldown[j])
		}
		for _, block := range blocks {
			assign(&block.ID)
			for j := range block.Slots {
				assign(&block.Slots[j].ID)
			}
		}
	}
}

func validateSchedaInput(userID uuid.UUID, name string, gymID uuid.UUID, days []model.SchedaDay) error {
	if gymID == uuid.Nil {
		return ErrSchedaGymNotFound
	}
	if _, err := GetGym(userID, gymID); err != nil {
		return ErrSchedaGymNotFound
	}
	exercises, modifiers, err := schedaCatalogSets()
	if err != nil {
		return err
	}
	return model.ValidateScheda(name, days, exercises, modifiers)
}

// CreateScheda persists a new scheda for its owner.
func CreateScheda(userID uuid.UUID, name string, gymID uuid.UUID, days []model.SchedaDay) (model.Scheda, error) {
	assignSchedaIDs(days)
	if err := validateSchedaInput(userID, name, gymID, days); err != nil {
		return model.Scheda{}, err
	}
	scheda := model.Scheda{
		Name:   strings.TrimSpace(name),
		Days:   datatypes.NewJSONType(days),
		UserID: userID,
		GymID:  gymID,
	}
	if err := database.DB.Create(&scheda).Error; err != nil {
		return model.Scheda{}, err
	}
	scheda.NextDayID = model.NextSchedaDayID(days, "")
	return scheda, nil
}

// lastCompletedSchedaDayID reads the rotation pointer: the day
// identity of the last completed training of this scheda.
func lastCompletedSchedaDayID(userID, schedaID uuid.UUID) string {
	var training model.Training
	err := database.DB.
		Select("scheda_day_id").
		Where("user_id = ? AND scheda_id = ? AND completed_at IS NOT NULL", userID, schedaID).
		Order("completed_at DESC").
		First(&training).Error
	if err != nil {
		return ""
	}
	return training.SchedaDayID
}

func withNextDay(userID uuid.UUID, scheda model.Scheda) model.Scheda {
	scheda.NextDayID = model.NextSchedaDayID(
		scheda.Days.Data(), lastCompletedSchedaDayID(userID, scheda.ID))
	return scheda
}

// GetSchede lists the owner's schede with the proposed next
// day each. Archived schede stay listed for the library; the
// generation selector filters them out.
func GetSchede(userID uuid.UUID) ([]model.Scheda, error) {
	var schede []model.Scheda
	if err := database.DB.Where("user_id = ?", userID).
		Order("created_at").Find(&schede).Error; err != nil {
		return nil, err
	}
	for i := range schede {
		schede[i] = withNextDay(userID, schede[i])
	}
	return schede, nil
}

// GetScheda reads one scheda of the owner.
func GetScheda(userID, schedaID uuid.UUID) (model.Scheda, error) {
	var scheda model.Scheda
	if err := database.DB.First(&scheda, "id = ? AND user_id = ?", schedaID, userID).Error; err != nil {
		return model.Scheda{}, ErrSchedaNotFound
	}
	return withNextDay(userID, scheda), nil
}

// UpdateSchedaParams carries the editable scheda fields. A nil
// field leaves the stored value untouched.
type UpdateSchedaParams struct {
	Name     *string
	GymID    *uuid.UUID
	Archived *bool
	Days     *[]model.SchedaDay
}

// UpdateScheda edits a scheda in use. Edits apply to future
// generations only; generated snapshots never rewrite.
func UpdateScheda(userID, schedaID uuid.UUID, params UpdateSchedaParams) (model.Scheda, error) {
	var scheda model.Scheda
	if err := database.DB.First(&scheda, "id = ? AND user_id = ?", schedaID, userID).Error; err != nil {
		return model.Scheda{}, ErrSchedaNotFound
	}
	name := scheda.Name
	if params.Name != nil {
		name = *params.Name
	}
	gymID := scheda.GymID
	if params.GymID != nil {
		gymID = *params.GymID
	}
	days := scheda.Days.Data()
	if params.Days != nil {
		days = *params.Days
		assignSchedaIDs(days)
	}
	if err := validateSchedaInput(userID, name, gymID, days); err != nil {
		return model.Scheda{}, err
	}
	scheda.Name = strings.TrimSpace(name)
	scheda.GymID = gymID
	scheda.Days = datatypes.NewJSONType(days)
	if params.Archived != nil {
		scheda.Archived = *params.Archived
	}
	if err := database.DB.Save(&scheda).Error; err != nil {
		return model.Scheda{}, err
	}
	return withNextDay(userID, scheda), nil
}

// schedaReadinessFactor maps a readiness score to the load
// factor. No score means no scaling: absent data invents
// nothing.
func schedaReadinessFactor(score *int) float64 {
	if score == nil {
		return 1
	}
	switch {
	case *score >= schedaFullScore:
		return 1
	case *score >= schedaCautiousScore:
		return schedaModerateFactor
	default:
		return schedaCautiousFactor
	}
}

// schedaDefaultRest fills an absent rest from the dose, inside
// the rest ranges the methodology knowledge declares: heavy
// low-rep work rests longest, high-rep work shortest.
func schedaDefaultRest(alt model.SchedaAlternative) int {
	switch {
	case alt.Duration > 0:
		return 60
	case alt.Reps < 6:
		return 120
	case alt.Reps <= 12:
		return 90
	default:
		return 60
	}
}

func schedaServable(ex model.Exercise, gymEquipment map[string]bool) bool {
	for _, equipment := range ex.Equipment {
		if !gymEquipment[equipment] {
			return false
		}
	}
	return true
}

func schedaFlagged(ex model.Exercise, flagged map[string]bool) bool {
	for _, muscle := range ex.PrimaryMuscles {
		if flagged[muscle] {
			return true
		}
	}
	return false
}

// schedaSimilar finds a servable, unflagged catalog exercise
// sharing a primary muscle and the mechanic of the prescribed
// one. Order is deterministic: exercise ID.
func schedaSimilar(
	prescribed model.Exercise,
	catalog map[string]model.Exercise,
	gymEquipment, flagged map[string]bool,
) (model.Exercise, bool) {
	var ids []string
	for id, ex := range catalog {
		if id == prescribed.ID || ex.Mechanic != prescribed.Mechanic {
			continue
		}
		if !slices.ContainsFunc(ex.PrimaryMuscles, func(muscle string) bool {
			return slices.Contains(prescribed.PrimaryMuscles, muscle)
		}) {
			continue
		}
		if !schedaServable(ex, gymEquipment) || schedaFlagged(ex, flagged) {
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return model.Exercise{}, false
	}
	sort.Strings(ids)
	return catalog[ids[0]], true
}

type schedaResolution struct {
	routines   []model.Routine
	choices    []model.SchedaChoice
	deviations []model.SchedaDeviation
	muscles    []string
}

// resolveSchedaDay resolves one day template to training
// routines. Pure extraction over its inputs, so the targeted
// cells run without a database.
func resolveSchedaDay(
	day model.SchedaDay,
	gymEquipment map[string]bool,
	catalog map[string]model.Exercise,
	anchors []pipeline.LoadAnchor,
	classes []model.LoadClass,
	bodyweightKg float64,
	readinessFactor float64,
	flagged map[string]bool,
) schedaResolution {
	anchorByExercise := make(map[string]pipeline.LoadAnchor, len(anchors))
	for _, anchor := range anchors {
		anchorByExercise[anchor.ExerciseID] = anchor
	}
	res := schedaResolution{}
	muscleSeen := make(map[string]bool)

	resolveBlock := func(block model.SchedaBlock) (model.Block, bool) {
		out := model.Block{Repeats: block.Repeats, Rest: schedaSectionRestSecs}
		if block.Rest != nil {
			out.Rest = *block.Rest
		}
		for _, slot := range block.Slots {
			activity, ok := resolveSchedaSlot(
				slot, gymEquipment, catalog, anchorByExercise,
				anchors, classes, bodyweightKg, readinessFactor,
				flagged, &res)
			if ok {
				out.Activities = append(out.Activities, activity)
			}
		}
		return out, len(out.Activities) > 0
	}
	resolveArea := func(areaType string, blocks []model.SchedaBlock) {
		routine := model.Routine{Type: areaType}
		for _, block := range blocks {
			if resolved, ok := resolveBlock(block); ok {
				routine.Blocks = append(routine.Blocks, resolved)
			}
		}
		if len(routine.Blocks) > 0 {
			res.routines = append(res.routines, routine)
		}
	}

	resolveArea("warmup", day.Warmup)
	for _, section := range day.Work {
		resolveArea("work", section.Blocks)
	}
	resolveArea("cooldown", day.Cooldown)

	for i := range res.routines {
		if i < len(res.routines)-1 {
			res.routines[i].Rest = schedaSectionRestSecs
		}
		for _, block := range res.routines[i].Blocks {
			for _, activity := range block.Activities {
				if res.routines[i].Type != "work" {
					continue
				}
				for _, muscle := range catalog[activity.ExerciseID].PrimaryMuscles {
					if !muscleSeen[muscle] {
						muscleSeen[muscle] = true
						res.muscles = append(res.muscles, muscle)
					}
				}
			}
		}
	}
	return res
}

func resolveSchedaSlot(
	slot model.SchedaSlot,
	gymEquipment map[string]bool,
	catalog map[string]model.Exercise,
	anchorByExercise map[string]pipeline.LoadAnchor,
	anchors []pipeline.LoadAnchor,
	classes []model.LoadClass,
	bodyweightKg float64,
	readinessFactor float64,
	flagged map[string]bool,
	res *schedaResolution,
) (model.Activity, bool) {
	type candidate struct {
		alt       model.SchedaAlternative
		exercise  model.Exercise
		servable  bool
		flagged   bool
		performed bool
		score     int
	}
	candidates := make([]candidate, 0, len(slot.Alternatives))
	for _, alt := range slot.Alternatives {
		ex := catalog[alt.ExerciseID]
		c := candidate{
			alt:       alt,
			exercise:  ex,
			servable:  schedaServable(ex, gymEquipment),
			flagged:   schedaFlagged(ex, flagged),
			performed: anchorByExercise[alt.ExerciseID].Performed,
		}
		if c.servable {
			c.score += 100
		}
		if !c.flagged {
			c.score += 50
		}
		if c.performed {
			c.score += 10
		}
		candidates = append(candidates, c)
	}
	best := 0
	for i := range candidates {
		if candidates[i].score > candidates[best].score {
			best = i
		}
	}
	chosen := candidates[best]

	reason := model.SchedaChoiceFirst
	switch {
	case len(candidates) == 1:
		reason = model.SchedaChoiceOnlyAlternative
	case chosen.servable && slices.ContainsFunc(candidates, func(c candidate) bool { return !c.servable }):
		reason = model.SchedaChoiceEquipment
	case chosen.performed && slices.ContainsFunc(candidates, func(c candidate) bool { return !c.performed }):
		reason = model.SchedaChoiceHistory
	}

	alt := chosen.alt
	exercise := chosen.exercise
	if chosen.flagged || !chosen.servable {
		kind := model.SchedaDeviationSubstitute
		devReason := "equipment"
		if chosen.flagged {
			devReason = "safety"
		}
		if similar, ok := schedaSimilar(exercise, catalog, gymEquipment, flagged); ok {
			res.deviations = append(res.deviations, model.SchedaDeviation{
				SlotID: slot.ID, ExerciseID: alt.ExerciseID, Kind: kind,
				Reason: devReason, ReplacementID: similar.ID,
			})
			exercise = similar
			alt.ExerciseID = similar.ID
			reason = model.SchedaChoiceSimilar
		} else {
			res.deviations = append(res.deviations, model.SchedaDeviation{
				SlotID: slot.ID, ExerciseID: alt.ExerciseID,
				Kind: model.SchedaDeviationSkip, Reason: devReason,
			})
			return model.Activity{}, false
		}
	}
	res.choices = append(res.choices, model.SchedaChoice{
		SlotID: slot.ID, ExerciseID: alt.ExerciseID, Reason: reason,
	})

	weight := schedaLoad(alt, exercise, anchorByExercise, anchors,
		classes, catalog, bodyweightKg)
	weight = math.Round(weight*readinessFactor*2) / 2

	rest := schedaDefaultRest(alt)
	if alt.Rest != nil {
		rest = *alt.Rest
	}
	return model.Activity{
		ExerciseID:   alt.ExerciseID,
		Reps:         alt.Reps,
		Duration:     alt.Duration,
		WeightKg:     weight,
		Modifiers:    alt.Modifiers,
		Rest:         rest,
		SchedaSlotID: slot.ID,
	}, true
}

// schedaLoad fills the load of one alternative: a prescribed
// weight anchors the first generation, then the load engine
// progresses from actuals. No anchor and no prescription read
// the load engine prior. No target leaves the load at zero:
// absent data invents nothing.
func schedaLoad(
	alt model.SchedaAlternative,
	exercise model.Exercise,
	anchorByExercise map[string]pipeline.LoadAnchor,
	anchors []pipeline.LoadAnchor,
	classes []model.LoadClass,
	catalog map[string]model.Exercise,
	bodyweightKg float64,
) float64 {
	anchor, hasAnchor := anchorByExercise[alt.ExerciseID]
	if alt.WeightKg != nil && !(hasAnchor && anchor.Performed) {
		return *alt.WeightKg
	}
	if exercise.Loadable && alt.Reps > 0 {
		if target, ok := llm.ExtractLoadTarget(
			alt.ExerciseID, alt.Reps, catalog, anchors, classes, bodyweightKg,
		); ok {
			return target.WeightKg
		}
	}
	if alt.WeightKg != nil {
		return *alt.WeightKg
	}
	return 0
}

// GenerateSchedaTraining resolves one scheda day into a
// persisted training, or returns a postpone proposal at very
// low readiness. An empty dayID proposes the next day in
// sequence; a forced day overrides without penalty.
func GenerateSchedaTraining(
	userID, schedaID uuid.UUID,
	dayID string,
	loc *time.Location,
) (*model.Training, *model.SchedaPostpone, error) {
	if calibrating, err := isUserCalibrating(userID); err != nil {
		return nil, nil, err
	} else if calibrating {
		return nil, nil, ErrCalibrating
	}
	scheda, err := GetScheda(userID, schedaID)
	if err != nil {
		return nil, nil, err
	}
	if scheda.Archived {
		return nil, nil, ErrSchedaArchived
	}
	gym, err := GetGym(userID, scheda.GymID)
	if err != nil {
		return nil, nil, ErrSchedaGymNotFound
	}
	days := scheda.Days.Data()
	if dayID == "" {
		dayID = scheda.NextDayID
	}
	day, ok := model.FindSchedaDay(days, dayID)
	if !ok {
		return nil, nil, ErrSchedaDayNotFound
	}

	var profile model.Profile
	if err := database.DB.First(&profile, "user_id = ?", userID).Error; err != nil {
		return nil, nil, err
	}

	var readinessScore *int
	if resp, err := GetReadinessToday(userID, loc, false); err == nil && resp != nil {
		readinessScore = &resp.Score
	}
	if readinessScore != nil && *readinessScore < schedaPostponeScore {
		return nil, &model.SchedaPostpone{
			ReadinessScore: *readinessScore, DayID: day.ID,
		}, nil
	}

	var catalogRows []model.Exercise
	if err := database.Knowledge.Find(&catalogRows).Error; err != nil {
		return nil, nil, err
	}
	catalog := make(map[string]model.Exercise, len(catalogRows))
	for _, ex := range catalogRows {
		catalog[ex.ID] = ex
	}

	var history []model.Training
	if err := database.DB.
		Preload("Routines", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Preload("Routines.Blocks.Activities", func(db *gorm.DB) *gorm.DB { return db.Order("position") }).
		Where("user_id = ? AND completed_at > ?", userID,
			time.Now().Add(-time.Hour*24*schedaHistoryDays)).
		Order("completed_at DESC").
		Limit(schedaHistoryMaxRows).
		Find(&history).Error; err != nil {
		return nil, nil, err
	}
	feedback := batchFeedback(userID, history)
	anchors := llm.CollectLoadAnchors(history, feedback)

	flagged := make(map[string]bool)
	if len(history) > 0 {
		if fb, ok := feedback[history[0].ID]; ok {
			for _, muscle := range fb.JointPain() {
				flagged[muscle] = true
			}
		}
		if history[0].CompletedAt != nil &&
			time.Since(*history[0].CompletedAt) < 48*time.Hour {
			for _, muscle := range history[0].StillSoreMuscles.Data() {
				flagged[muscle] = true
			}
		}
	}

	var classes []model.LoadClass
	if err := database.Knowledge.Find(&classes).Error; err != nil {
		log.Warn().Err(err).Msg("scheda load class resolution failed")
		classes = nil
	}

	gymEquipment := make(map[string]bool, len(gym.Equipment))
	for _, equipment := range gym.Equipment {
		gymEquipment[equipment] = true
	}
	res := resolveSchedaDay(day, gymEquipment, catalog, anchors,
		classes, profile.Weight, schedaReadinessFactor(readinessScore), flagged)
	if len(res.routines) == 0 {
		return nil, nil, ErrSchedaDayNotFound
	}

	name := scheda.Name
	if strings.TrimSpace(day.Label) != "" {
		name = scheda.Name + " — " + day.Label
	}
	snapshot := day
	training := &model.Training{
		Name:             name,
		Description:      name,
		Methodology:      "scheda",
		Routines:         res.routines,
		Muscles:          res.muscles,
		UserID:           userID,
		GymID:            &gym.ID,
		Gym:              &gym,
		SchedaID:         &scheda.ID,
		SchedaDayID:      day.ID,
		SchedaSnapshot:   datatypes.NewJSONType(&snapshot),
		SchedaDeviations: datatypes.NewJSONType(res.deviations),
		SchedaChoices:    datatypes.NewJSONType(res.choices),
	}
	training.Equipment = mergeSelectedExerciseEquipment(
		training, usedActivityModifiers(training))
	training.Duration = training.CalculateDuration()

	for i := range training.Routines {
		training.Routines[i].Position = i
		for j := range training.Routines[i].Blocks {
			training.Routines[i].Blocks[j].Position = j
			for k := range training.Routines[i].Blocks[j].Activities {
				training.Routines[i].Blocks[j].Activities[k].Position = k
			}
		}
	}
	var snapshotIDs []string
	for _, routine := range training.Routines {
		for _, block := range routine.Blocks {
			for _, activity := range block.Activities {
				snapshotIDs = append(snapshotIDs, activity.ExerciseID)
			}
		}
	}
	localizer := newExerciseLocalizer(profile.Language, snapshotIDs)
	for i := range training.Routines {
		for j := range training.Routines[i].Blocks {
			for k := range training.Routines[i].Blocks[j].Activities {
				activity := &training.Routines[i].Blocks[j].Activities[k]
				localized := localizer.localize(catalog[activity.ExerciseID])
				activity.Name = localized.Name
				if exerciseJSON, err := json.Marshal(localized); err == nil {
					activity.Detail = exerciseJSON
				}
			}
		}
	}

	if err := database.DB.Create(training).Error; err != nil {
		return nil, nil, err
	}
	return training, nil, nil
}

// GetExerciseCatalog lists the catalog for the scheda builder
// picker, localized to the profile language. The picker searches
// client-side over name, aliases and ID.
func GetExerciseCatalog(userID uuid.UUID) ([]model.Exercise, error) {
	var profile model.Profile
	if err := database.DB.First(&profile, "user_id = ?", userID).Error; err != nil {
		return nil, err
	}
	var exercises []model.Exercise
	if err := database.Knowledge.Order("id").Find(&exercises).Error; err != nil {
		return nil, err
	}
	ids := make([]string, len(exercises))
	for i, ex := range exercises {
		ids[i] = ex.ID
	}
	localizer := newExerciseLocalizer(profile.Language, ids)
	for i := range exercises {
		exercises[i] = localizer.localize(exercises[i])
	}
	return exercises, nil
}
