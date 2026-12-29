package vigor_test

import (
	"testing"
	"time"

	"github.com/streambinder/vigor/lifecycle/athlete"
	"github.com/streambinder/vigor/lifecycle/engine"
	"github.com/streambinder/vigor/lifecycle/health"
	"github.com/streambinder/vigor/lifecycle/profiles"
	"github.com/streambinder/vigor/lifecycle/vigor"
)

func TestFakeAdapter(t *testing.T) {
	profile, _ := profiles.ByID("woman-returning")
	fake := vigor.NewFake()
	if fake.Name() != "fake" {
		t.Fatal(fake.Name())
	}
	start := time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)
	if err := fake.Setup(profile, start); err != nil {
		t.Fatal(err)
	}
	fake.SetClock(start.AddDate(0, 0, 1))
	if err := fake.SyncHealth(health.Day{}, time.UTC); err != nil {
		t.Fatal(err)
	}
	readiness, err := fake.Readiness(time.UTC)
	if err != nil || readiness == nil {
		t.Fatalf("readiness %v %v", readiness, err)
	}
	served, err := fake.Generate(engine.GenerateRequest{DurationMin: 40, Equipment: profiles.Bundles["home-dumbbells-bands"]})
	if err != nil || len(served.Activities) == 0 || served.TrainingID == "" {
		t.Fatalf("served %+v err %v", served, err)
	}
	if served.Training == nil || served.Training.CalculateDuration() <= 0 {
		t.Fatalf("fake served structure: %+v", served.Training)
	}
	for _, act := range served.Activities {
		if act.RestSec != 120 || act.RestAfterSec != 120 || act.WorkSec != 48 {
			t.Errorf("fake backend values: %+v", act)
		}
	}
	if err := fake.Complete(served, athlete.Execution{Quality: true}, "", true); err != nil {
		t.Fatal(err)
	}
	if fake.Completions != 1 || !fake.LastSubmitFeedback {
		t.Errorf("fake completion record: %+v", fake)
	}
	disconnected, _ := profiles.ByID("no-health-calisthenics")
	_ = fake.Setup(disconnected, start)
	readiness, err = fake.Readiness(time.UTC)
	if err != nil || readiness != nil {
		t.Fatalf("disconnected readiness %v %v", readiness, err)
	}
}

func TestRealAdapterSetupFailsLoudWithoutEnv(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("KNOWLEDGE_URL", "")
	t.Setenv("OPENAI_ENDPOINT", "")
	t.Setenv("OPENROUTER_MODELS", "")
	profile, _ := profiles.ByID("young-novice")
	real := vigor.NewReal()
	if real.Name() != "real" {
		t.Fatal(real.Name())
	}
	real.SetClock(time.Now())
	err := real.Setup(profile, time.Now())
	if err == nil {
		t.Fatal("expected environment error")
	}
}

func TestFakeGenerateVariants(t *testing.T) {
	profile, _ := profiles.ByID("no-health-calisthenics")
	fake := vigor.NewFake()
	if err := fake.Setup(profile, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, req := range []engine.GenerateRequest{
		{DurationMin: 20, SkipWarmup: true},
		{DurationMin: 60, Type: "bands", Equipment: []string{"resistance band"}},
		{DurationMin: 0},
	} {
		served, err := fake.Generate(req)
		if err != nil || len(served.Activities) == 0 {
			t.Fatalf("generate %+v: %v", req, err)
		}
	}
}
