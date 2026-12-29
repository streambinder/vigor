package health

import (
	"math/rand"
	"testing"
	"time"

	"github.com/streambinder/vigor/lifecycle/profiles"
)

func testProfile(mode string) profiles.Profile {
	return profiles.Profile{
		ID: "test", HealthMode: mode, WeightKG: 74,
		SleepMean: 7.6, SleepSD: 0.6, HRVMean: 48, HRVCV: 0.18,
		RestingHRMean: 56, RestingHRSD: 3, StepsMean: 8500,
	}
}

var testDate = time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)

func TestGenerateRich(t *testing.T) {
	day := Generate(testProfile("rich"), testDate, Modifiers{ExternalKind: "run"}, rand.New(rand.NewSource(42)))
	if day.Metric == nil || day.Metric.SleepHours == nil || day.Metric.RestingHR == nil || day.Metric.HRVRMSSD == nil {
		t.Fatalf("rich metric incomplete: %+v", day.Metric)
	}
	if day.Metric.Date != "2027-01-04" {
		t.Errorf("metric date %q", day.Metric.Date)
	}
	if *day.Metric.SleepHours < 3 || *day.Metric.SleepHours > 11 ||
		*day.Metric.RestingHR < 35 || *day.Metric.RestingHR > 110 ||
		*day.Metric.HRVRMSSD < 5 || *day.Metric.HRVRMSSD > 200 {
		t.Errorf("metric out of bounds: %+v", day.Metric)
	}
	if day.SleepQuality < 0 || day.SleepQuality > 1 {
		t.Errorf("sleep quality %v", day.SleepQuality)
	}
	if len(day.Sessions) != 1 || day.Sessions[0].ExerciseType != "running" ||
		day.Sessions[0].AvgHR == nil || day.Sessions[0].EndedAt <= day.Sessions[0].StartedAt {
		t.Errorf("external session: %+v", day.Sessions)
	}
	if day.Weight == nil || day.Weight.KG < 70 || day.Weight.KG > 78 {
		t.Errorf("weight: %+v", day.Weight)
	}
	// Deterministic under the same seed.
	again := Generate(testProfile("rich"), testDate, Modifiers{ExternalKind: "run"}, rand.New(rand.NewSource(42)))
	if *again.Metric.SleepHours != *day.Metric.SleepHours || again.Sessions[0].StartedAt != day.Sessions[0].StartedAt {
		t.Error("same seed diverged")
	}
}

func TestGenerateModes(t *testing.T) {
	rng := func() *rand.Rand { return rand.New(rand.NewSource(5)) }
	disconnected := Generate(testProfile("disconnected"), testDate, Modifiers{ExternalKind: "run"}, rng())
	if disconnected.Metric != nil || len(disconnected.Sessions) != 0 || disconnected.Weight != nil {
		t.Errorf("disconnected emitted data: %+v", disconnected)
	}
	if disconnected.SleepQuality <= 0 {
		t.Error("disconnected lost latent sleep quality")
	}
	gap := Generate(testProfile("rich"), testDate, Modifiers{ExternalKind: "run", DeviceGap: true}, rng())
	if gap.Metric != nil || len(gap.Sessions) != 0 || gap.Weight != nil {
		t.Errorf("device gap emitted data: %+v", gap)
	}
	sleepOnly := Generate(testProfile("sleep-only"), testDate, Modifiers{}, rng())
	if sleepOnly.Metric == nil || sleepOnly.Metric.SleepHours == nil ||
		sleepOnly.Metric.HRVRMSSD != nil || sleepOnly.Metric.RestingHR != nil || sleepOnly.Weight != nil {
		t.Errorf("sleep-only: %+v weight %+v", sleepOnly.Metric, sleepOnly.Weight)
	}
	phone := Generate(testProfile("phone-only"), testDate, Modifiers{ExternalKind: "walk"}, rng())
	if phone.Metric != nil || phone.Weight != nil || len(phone.Sessions) != 1 ||
		phone.Sessions[0].ExerciseType != "walking" || phone.Sessions[0].AvgHR != nil {
		t.Errorf("phone-only: %+v", phone)
	}
	sparse := Generate(testProfile("sparse"), testDate, Modifiers{}, rng())
	if sparse.Metric == nil {
		t.Error("sparse without missingness emitted no metric")
	}
	empty := Generate(testProfile(""), testDate, Modifiers{}, nil)
	if empty.Metric == nil {
		t.Error("empty mode with nil rng emitted no metric")
	}
}

func TestGenerateMissingness(t *testing.T) {
	p := testProfile("rich")
	p.MissingProb = 1
	day := Generate(p, testDate, Modifiers{}, rand.New(rand.NewSource(5)))
	if day.Metric != nil || day.Weight != nil {
		t.Errorf("full missingness emitted: %+v %+v", day.Metric, day.Weight)
	}
	p.MissingProb = 0.5
	missing := 0
	for seed := int64(0); seed < 100; seed++ {
		d := Generate(p, testDate, Modifiers{}, rand.New(rand.NewSource(seed)))
		if d.Metric == nil || d.Metric.SleepHours == nil {
			missing++
		}
	}
	if missing == 0 || missing == 100 {
		t.Errorf("missingness never varied: %d/100", missing)
	}
	// Absent baselines stay absent.
	p = testProfile("rich")
	p.HRVMean, p.RestingHRMean, p.WeightKG = 0, 0, 0
	day = Generate(p, testDate, Modifiers{}, rand.New(rand.NewSource(5)))
	if day.Metric == nil || day.Metric.HRVRMSSD != nil || day.Metric.RestingHR != nil || day.Weight != nil {
		t.Errorf("absent baselines: %+v", day)
	}
	// Zero sleep baseline falls back to a plausible night.
	p.SleepMean, p.SleepSD = 0, 0
	day = Generate(p, testDate, Modifiers{}, rand.New(rand.NewSource(5)))
	if day.Metric.SleepHours == nil || *day.Metric.SleepHours < 5 || *day.Metric.SleepHours > 10 {
		t.Errorf("fallback sleep: %+v", day.Metric)
	}
}

func TestGenerateModifiers(t *testing.T) {
	base := Generate(testProfile("rich"), testDate, Modifiers{}, rand.New(rand.NewSource(9)))
	bad := Generate(testProfile("rich"), testDate,
		Modifiers{PoorSleep: true, Illness: true, Stress: true, Travel: true},
		rand.New(rand.NewSource(9)))
	if *bad.Metric.SleepHours >= *base.Metric.SleepHours {
		t.Errorf("modifiers did not shorten sleep: %v vs %v", *bad.Metric.SleepHours, *base.Metric.SleepHours)
	}
	if *bad.Metric.RestingHR <= *base.Metric.RestingHR {
		t.Errorf("modifiers did not raise resting HR: %v vs %v", *bad.Metric.RestingHR, *base.Metric.RestingHR)
	}
	if *bad.Metric.HRVRMSSD >= *base.Metric.HRVRMSSD {
		t.Errorf("modifiers did not lower HRV: %v vs %v", *bad.Metric.HRVRMSSD, *base.Metric.HRVRMSSD)
	}
	if bad.SleepQuality >= base.SleepQuality {
		t.Errorf("sleep quality: %v vs %v", bad.SleepQuality, base.SleepQuality)
	}
}

func TestExternalKinds(t *testing.T) {
	want := map[string]string{
		"run": "running", "football": "football", "yoga": "yoga",
		"walk": "walking", "cycle": "cycling", "swim": "swimming",
		"sport": "football", "mobility": "yoga", "rowing": "rowing",
	}
	for kind, exerciseType := range want {
		day := Generate(testProfile("rich"), testDate, Modifiers{ExternalKind: kind}, rand.New(rand.NewSource(2)))
		if len(day.Sessions) != 1 || day.Sessions[0].ExerciseType != exerciseType {
			t.Errorf("kind %q: %+v", kind, day.Sessions)
		}
		if day.Sessions[0].RecordID == "" || day.Sessions[0].SourceApp == "" {
			t.Errorf("kind %q record identity: %+v", kind, day.Sessions[0])
		}
	}
	none := Generate(testProfile("rich"), testDate, Modifiers{}, rand.New(rand.NewSource(2)))
	if len(none.Sessions) != 0 {
		t.Errorf("no external kind emitted session: %+v", none.Sessions)
	}
}
