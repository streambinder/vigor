package llm

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/dm"
	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Cycle 078 regression, one generation: a historical feedback
// row still carrying a bad evaluation in the live columns
// produces no rated-bad text in the history summary, facts, or
// decision state, and anchors and progressions identical to
// the same fixture without the evaluation.
func TestHistoryNodeIgnoresHistoricalEvaluation(t *testing.T) {
	training := actualsTraining()
	db, err := gorm.Open(sqlite.Open(
		"file:"+uuid.NewString()+"?mode=memory&cache=shared"),
		&gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()
	if err := db.Exec(`CREATE TABLE training_feedbacks (
		id TEXT PRIMARY KEY, training_id TEXT NOT NULL,
		user_id TEXT NOT NULL, quality BOOLEAN,
		quality_reason TEXT, message TEXT,
		activity_feedback TEXT, activity_actuals TEXT,
		muscle_challenge TEXT, joint_pain_muscles TEXT,
		created_at DATETIME, updated_at DATETIME)`).Error; err != nil {
		t.Fatalf("create table: %v", err)
	}
	if err := db.Exec(`INSERT INTO training_feedbacks
		(id, training_id, user_id, quality, quality_reason,
		 message, activity_feedback)
		VALUES (?, ?, ?, 0, 'awful session', 'felt heavy',
		 '{"bench-press":"too_hard"}')`,
		uuid.NewString(), training.ID.String(),
		uuid.NewString()).Error; err != nil {
		t.Fatalf("insert historical row: %v", err)
	}
	var historical model.TrainingFeedback
	if err := db.First(&historical).Error; err != nil {
		t.Fatalf("scan historical row: %v", err)
	}

	run := func(fb model.TrainingFeedback) (string, string, string, any, any) {
		fake := &fakeDecisionClient{answers: map[string]dm.Answer{}}
		installFakeDecisionClient(t, fake)
		result, _, err := runHistoryNode(
			context.Background(), "", []model.Training{training},
			map[uuid.UUID]model.TrainingFeedback{training.ID: fb},
			nil, nil, nil, nil, NewKnowledgeTracker())
		if err != nil {
			t.Fatalf("runHistoryNode: %v", err)
		}
		state := ""
		if len(fake.lastStates) > 0 {
			state = fake.lastStates[len(fake.lastStates)-1]
		}
		return result.Summary, historyFacts(result), state,
			result.Anchors, result.Progressions
	}

	summary, facts, state, anchors, progressions := run(historical)
	for _, text := range []string{summary, facts, state} {
		for _, banned := range []string{"rated bad", "awful", "quality"} {
			if strings.Contains(text, banned) {
				t.Fatalf("evaluation leaked %q into %q", banned, text)
			}
		}
	}
	plain := model.TrainingFeedback{
		Message:          "felt heavy",
		ActivityFeedback: datatypes.JSON(`{"bench-press":"too_hard"}`),
	}
	summary2, facts2, state2, anchors2, progressions2 := run(plain)
	if summary != summary2 || facts != facts2 || state != state2 {
		t.Fatalf("history differs: %q/%q %q/%q %q/%q",
			summary, summary2, facts, facts2, state, state2)
	}
	if !reflect.DeepEqual(anchors, anchors2) ||
		!reflect.DeepEqual(progressions, progressions2) {
		t.Fatalf("anchors/progressions differ: %+v %+v vs %+v %+v",
			anchors, progressions, anchors2, progressions2)
	}
}
