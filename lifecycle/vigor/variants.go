package vigor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/service"

	"github.com/streambinder/vigor/lifecycle/engine"
)

// Variant disposes one generation variant through the
// backend service layer as-is (cycle 089). No product
// logic is duplicated: flow, refine, alternative, copy,
// partner add, plan lifecycle, progress read and delete
// are the service paths the app calls.
func (r *Real) Variant(req engine.VariantRequest) (engine.VariantResult, error) {
	switch req.Kind {
	case "flow":
		return r.flowVariant(req)
	case "progress-read":
		return r.progressVariant()
	case "plan-create":
		return r.planCreateVariant(req)
	case "plan-edit":
		return r.planEditVariant(req)
	case "plan-archive":
		return r.planArchiveVariant(true)
	case "plan-restore":
		return r.planArchiveVariant(false)
	case "refine":
		requestJSON, _ := json.Marshal(map[string]any{"lifecycle": true})
		refined, err := service.RefineTraining(
			r.userID, req.TrainingID, req.Text, requestJSON)
		if err != nil {
			return engine.VariantResult{}, generationError(err)
		}
		served, err := r.served(refined, false)
		if err != nil {
			return engine.VariantResult{}, err
		}
		return engine.VariantResult{
			Served: &served, TrainingID: served.TrainingID,
			Detail: "refined training served",
		}, nil
	case "copy-training":
		clone, err := service.CopyTraining(
			r.userID, req.TrainingID, r.userID.String())
		if err != nil {
			return engine.VariantResult{}, err
		}
		// The clone record carries no routines until read
		// back through the trainings list the app opens.
		full, err := r.trainingByID(clone.ID.String())
		if err != nil {
			return engine.VariantResult{}, err
		}
		served, err := r.served(full, false)
		if err != nil {
			return engine.VariantResult{}, err
		}
		return engine.VariantResult{
			Served: &served, TrainingID: served.TrainingID,
			Detail: "own training cloned",
		}, nil
	case "alternative-random":
		alternative, err := service.RandomAlternativeFor(
			r.userID, req.ActivityID, req.ExerciseID)
		if err != nil {
			return engine.VariantResult{}, err
		}
		return engine.VariantResult{
			ExerciseID:  alternative.Exercise.ID,
			Reps:        alternative.Reps,
			DurationSec: alternative.Duration,
			RestSec:     alternative.Rest,
			WeightKG:    alternative.WeightKg,
			Detail:      "random alternative proposed",
		}, nil
	case "partner-add":
		if r.partnerID == uuid.Nil {
			return engine.VariantResult{},
				fmt.Errorf("partner-add: no social seed partner")
		}
		if err := service.AddTrainingPartner(
			r.userID, req.TrainingID, r.partnerID.String()); err != nil {
			return engine.VariantResult{}, err
		}
		partners, err := service.GetTrainingPartners(r.userID, req.TrainingID)
		if err != nil {
			return engine.VariantResult{}, err
		}
		if len(partners) == 0 {
			return engine.VariantResult{},
				fmt.Errorf("partner-add: partner not on the training")
		}
		return engine.VariantResult{
			Metrics: map[string]float64{
				"partner_count": float64(len(partners)),
			},
			Detail: "partner added after generation",
		}, nil
	case "delete-training":
		if _, err := service.DeleteTraining(r.userID, req.TrainingID); err != nil {
			return engine.VariantResult{}, err
		}
		if _, err := r.trainingByID(req.TrainingID); err == nil {
			return engine.VariantResult{},
				fmt.Errorf("delete-training: training still listed")
		}
		return engine.VariantResult{
			TrainingID: req.TrainingID, Detail: "training deleted",
		}, nil
	default:
		return engine.VariantResult{},
			fmt.Errorf("unknown variant kind %q", req.Kind)
	}
}

// trainingByID reads one training back through the list
// surface the app opens.
func (r *Real) trainingByID(id string) (*model.Training, error) {
	trainings, err := service.GetTrainings(r.userID)
	if err != nil {
		return nil, err
	}
	for i := range trainings {
		if trainings[i].ID.String() == id {
			return &trainings[i], nil
		}
	}
	return nil, fmt.Errorf("training %s not listed", id)
}

// flowVariant exercises the flow surface in app order:
// generate, list, complete, generate, delete, list. The
// second generation is the deletable pending session.
func (r *Real) flowVariant(req engine.VariantRequest) (engine.VariantResult, error) {
	duration := req.DurationMin
	if duration == 0 {
		duration = 15
	}
	requestJSON, _ := json.Marshal(map[string]any{"lifecycle": true})
	generate := func() (*model.FlowSession, error) {
		var lastErr error
		for attempt := 0; attempt < generationAttempts; attempt++ {
			session, err := service.GenerateFlow(
				context.Background(), r.userID, duration,
				req.Muscles, req.Text, requestJSON)
			if err == nil {
				return session, nil
			}
			lastErr = err
			if !errors.Is(err, service.ErrMalformedFlow) {
				return nil, err
			}
		}
		return nil, lastErr
	}
	return r.flowSequence(duration, generate)
}

// flowSequence is the flow surface order over one generate
// step, split so hermetic tests drive the sequence on
// sqlite without a model provider.
func (r *Real) flowSequence(
	duration int, generate func() (*model.FlowSession, error),
) (engine.VariantResult, error) {
	first, err := generate()
	if err != nil {
		return engine.VariantResult{}, generationError(err)
	}
	listed, err := service.GetFlowSessions(r.userID)
	if err != nil {
		return engine.VariantResult{}, err
	}
	if !flowListed(listed, first.ID) {
		return engine.VariantResult{},
			fmt.Errorf("flow: generated session not listed")
	}
	completed, err := service.CompleteFlowSession(r.userID, first.ID.String())
	if err != nil {
		return engine.VariantResult{}, err
	}
	if completed.CompletedAt == nil {
		return engine.VariantResult{},
			fmt.Errorf("flow: completion not recorded")
	}
	second, err := generate()
	if err != nil {
		return engine.VariantResult{}, generationError(err)
	}
	if err := service.DeleteFlowSession(r.userID, second.ID.String()); err != nil {
		return engine.VariantResult{}, err
	}
	listed, err = service.GetFlowSessions(r.userID)
	if err != nil {
		return engine.VariantResult{}, err
	}
	if flowListed(listed, second.ID) {
		return engine.VariantResult{},
			fmt.Errorf("flow: deleted session still listed")
	}
	// The stored flow duration is total hold seconds; the
	// oracle band is minutes.
	poses, _ := first.GetPoses()
	return engine.VariantResult{
		TrainingID: first.ID.String(),
		Metrics: map[string]float64{
			"flow_duration_min": float64(first.Duration) / 60,
			"flow_pose_count":   float64(len(poses)),
			"flow_listed_count": float64(len(listed)),
			"flow_completed":    1,
			"flow_deleted":      1,
		},
		Detail: "flow generate/list/complete/delete/list",
	}, nil
}

func flowListed(sessions []model.FlowSession, id uuid.UUID) bool {
	for _, session := range sessions {
		if session.ID == id {
			return true
		}
	}
	return false
}

// generationAttempts mirrors the engine session retry bound
// for flow generation.
const generationAttempts = 3

// progressVariant reads the weekly target and progress
// surfaces the app home shows (cycle 089): recommended
// duration and sessions, current-week progress, history,
// training counts and the pending feedback count as served.
func (r *Real) progressVariant() (engine.VariantResult, error) {
	target, err := service.GetWeeklyTarget(r.userID, r.loc)
	if err != nil {
		return engine.VariantResult{}, err
	}
	progress, err := service.GetProgress(r.userID)
	if err != nil {
		return engine.VariantResult{}, err
	}
	trainings, err := service.GetTrainings(r.userID)
	if err != nil {
		return engine.VariantResult{}, err
	}
	return engine.VariantResult{
		Metrics: map[string]float64{
			"recommended_duration_min": float64(target.Recommendation.SessionDurationMins[0]),
			"recommended_duration_max": float64(target.Recommendation.SessionDurationMins[1]),
			"recommended_sessions_min": float64(target.Recommendation.SessionsPerWeek[0]),
			"recommended_sessions_max": float64(target.Recommendation.SessionsPerWeek[1]),
			"current_week_days":        float64(target.CurrentWeek.DaysCompleted),
			"history_weeks":            float64(len(target.History)),
			"progress_trainings":       float64(progress.Trainings),
			"progress_partnered":       float64(progress.TrainingsPartnered),
			"pending_feedback_count":   float64(len(progress.PendingFeedback)),
			"history_trainings":        float64(len(trainings)),
		},
		Detail: "weekly target, progress and history read",
	}, nil
}

// planCreateVariant creates the mid-run plan from the same
// favorite-derived fixture the seed uses, slot modifiers
// included (cycle 089).
func (r *Real) planCreateVariant(req engine.VariantRequest) (engine.VariantResult, error) {
	if r.planID != uuid.Nil {
		if plan, err := service.GetPlan(r.userID, r.planID); err == nil &&
			!plan.Archived {
			return engine.VariantResult{},
				fmt.Errorf("plan-create: a plan is already active")
		}
	}
	profile := req.Profile
	var catalog []model.Exercise
	if database.Knowledge != nil {
		if err := database.Knowledge.Find(&catalog).Error; err != nil {
			return engine.VariantResult{}, fmt.Errorf("load plan catalog: %w", err)
		}
	}
	name := req.Text
	if name == "" {
		name = "Lifecycle plan"
	}
	days := planDays(profile, catalog, r.modifiers())
	plan, err := service.CreatePlan(r.userID, name, days)
	if err != nil {
		return engine.VariantResult{}, err
	}
	r.planID = plan.ID
	return engine.VariantResult{
		Metrics: map[string]float64{
			"plan_days":           float64(len(days)),
			"plan_slot_modifiers": float64(planSlotModifierCount(days)),
		},
		Detail: "plan created mid-run",
	}, nil
}

// planEditVariant edits the plan in use: the name and one
// prescribed dose move, future generations only.
func (r *Real) planEditVariant(req engine.VariantRequest) (engine.VariantResult, error) {
	plan, err := service.GetPlan(r.userID, r.planID)
	if err != nil {
		return engine.VariantResult{}, err
	}
	days := plan.Days.Data()
	edited := false
	for di := range days {
		for si := range days[di].Work {
			for bi := range days[di].Work[si].Blocks {
				slots := days[di].Work[si].Blocks[bi].Slots
				if len(slots) > 0 && len(slots[0].Alternatives) > 0 &&
					slots[0].Alternatives[0].Reps > 0 {
					slots[0].Alternatives[0].Reps++
					edited = true
				}
			}
		}
	}
	name := req.Text
	if name == "" {
		name = plan.Name + " (edited)"
	}
	updated, err := service.UpdatePlan(r.userID, r.planID,
		service.UpdatePlanParams{Name: &name, Days: &days})
	if err != nil {
		return engine.VariantResult{}, err
	}
	metric := 0.0
	if edited {
		metric = 1
	}
	return engine.VariantResult{
		Metrics: map[string]float64{
			"plan_days":        float64(len(updated.Days.Data())),
			"plan_dose_edited": metric,
		},
		Detail: "plan edited mid-run",
	}, nil
}

// planArchiveVariant archives or restores the plan and
// verifies the state reads back; archiving also proves a
// generation attempt is rejected as archived, the product
// outcome the app surfaces.
func (r *Real) planArchiveVariant(archive bool) (engine.VariantResult, error) {
	updated, err := service.UpdatePlan(r.userID, r.planID,
		service.UpdatePlanParams{Archived: &archive})
	if err != nil {
		return engine.VariantResult{}, err
	}
	if updated.Archived != archive {
		return engine.VariantResult{},
			fmt.Errorf("plan archive state %v, want %v", updated.Archived, archive)
	}
	metrics := map[string]float64{}
	detail := "plan restored mid-run"
	if archive {
		detail = "plan archived mid-run"
		_, _, err := service.GeneratePlanTraining(
			r.userID, r.planID, "", nil, r.loc)
		if errors.Is(err, service.ErrPlanArchived) {
			metrics["archived_generate_rejected"] = 1
		} else if err != nil {
			return engine.VariantResult{}, err
		} else {
			return engine.VariantResult{},
				fmt.Errorf("archived plan generated a training")
		}
	}
	return engine.VariantResult{Metrics: metrics, Detail: detail}, nil
}

// planSlotModifierCount counts slot alternatives carrying a
// modifier prescription.
func planSlotModifierCount(days []model.PlanDay) int {
	count := 0
	for _, day := range days {
		blocks := append([]model.PlanBlock{}, day.Warmup...)
		for _, section := range day.Work {
			blocks = append(blocks, section.Blocks...)
		}
		blocks = append(blocks, day.Cooldown...)
		for _, block := range blocks {
			for _, slot := range block.Slots {
				for _, alternative := range slot.Alternatives {
					count += len(alternative.Modifiers)
				}
			}
		}
	}
	return count
}
