// Package health generates one simulated day of health data from a
// profile: sleep, resting heart rate and HRV metrics, external sessions
// and weight, bounded to plausible values and shaped by the profile
// health mode and missingness. The latent sleep quality is always
// returned for the engine, even when no device records it.
package health

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/streambinder/vigor/lifecycle/profiles"
)

// Metric is one day of summary health metrics. A nil field was not
// recorded that day.
type Metric struct {
	Date       string
	SleepHours *float64
	RestingHR  *float64
	HRVRMSSD   *float64
}

// Session is one external workout recorded by a device or phone.
type Session struct {
	RecordID, SourceApp, ExerciseType string
	StartedAt, EndedAt                int64
	AvgHR, MaxHR                      *int
}

// Weight is one body-weight measurement.
type Weight struct {
	RecordID, SourceApp string
	MeasuredAt          int64
	KG                  float64
}

// Day is the generated health data of one simulated day. SleepQuality is
// the latent 0-1 sleep quality, present in every mode.
type Day struct {
	Metric       *Metric
	Sessions     []Session
	Weight       *Weight
	SleepQuality float64
}

// Modifiers are the life circumstances the engine quantifies for the day.
type Modifiers struct {
	PoorSleep, Illness, Stress, Travel bool
	ExternalKind                       string
	DeviceGap                          bool
}

const sourceApp = "health-sync"

// Generate emits the health day for a profile and date. The health mode
// decides what exists: disconnected emits nothing, sleep-only emits sleep
// without HRV or resting HR, phone-only emits external sessions without a
// metric, and rich or sparse emit everything subject to missingness. A
// device gap suppresses every record. All draws come from rng; a nil rng
// uses a fixed seed so the call stays deterministic.
func Generate(p profiles.Profile, date time.Time, mods Modifiers, rng *rand.Rand) Day {
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}
	sleepHours := latentSleep(p, mods, rng)
	day := Day{SleepQuality: sleepQuality(sleepHours, mods)}
	mode := strings.ToLower(strings.TrimSpace(p.HealthMode))
	if mode == "disconnected" || mode == "none" || mode == "off" || mods.DeviceGap {
		return day
	}
	missing := clamp01(p.MissingProb)
	if mode != "phone-only" {
		day.Metric = metric(p, date, mods, mode, sleepHours, missing, rng)
	}
	if mods.ExternalKind != "" {
		day.Sessions = []Session{externalSession(p, date, mods.ExternalKind, mode, rng)}
	}
	if mode != "phone-only" && mode != "sleep-only" && p.WeightKG > 0 && rng.Float64() >= missing {
		kg := clamp(p.WeightKG+rng.NormFloat64()*0.3, 30, 300)
		measured := time.Date(date.Year(), date.Month(), date.Day(), 7, 0, 0, 0, date.Location())
		day.Weight = &Weight{
			RecordID:   fmt.Sprintf("%s-%s-weight", p.ID, date.Format("2006-01-02")),
			SourceApp:  sourceApp,
			MeasuredAt: measured.Unix(),
			KG:         round1(kg),
		}
	}
	return day
}

// latentSleep draws the night sleep duration from the profile baseline,
// shortened by the day modifiers and bounded to plausible values.
func latentSleep(p profiles.Profile, mods Modifiers, rng *rand.Rand) float64 {
	mean := p.SleepMean
	if mean <= 0 {
		mean = 7.5
	}
	sd := p.SleepSD
	if sd <= 0 {
		sd = 0.7
	}
	hours := mean + rng.NormFloat64()*sd
	if mods.PoorSleep {
		hours -= 1.5
	}
	if mods.Illness {
		hours -= 1
	}
	if mods.Stress {
		hours -= 0.6
	}
	if mods.Travel {
		hours -= 0.8
	}
	return clamp(hours, 3, 11)
}

// sleepQuality maps latent sleep to 0-1, further reduced by illness and
// stress.
func sleepQuality(hours float64, mods Modifiers) float64 {
	quality := clamp01((hours - 4) / 4)
	if mods.Illness {
		quality *= 0.7
	}
	if mods.Stress {
		quality *= 0.85
	}
	return quality
}

// metric builds the daily summary, applying mode restrictions and
// per-field missingness. It returns nil when nothing was recorded.
func metric(p profiles.Profile, date time.Time, mods Modifiers, mode string, sleepHours, missing float64, rng *rand.Rand) *Metric {
	m := &Metric{Date: date.Format("2006-01-02")}
	if rng.Float64() >= missing {
		hours := round1(sleepHours)
		m.SleepHours = &hours
	}
	if mode != "sleep-only" {
		if p.RestingHRMean > 0 && rng.Float64() >= missing {
			sd := p.RestingHRSD
			if sd <= 0 {
				sd = 3
			}
			hr := p.RestingHRMean + rng.NormFloat64()*sd
			if mods.Illness {
				hr += 8
			}
			if mods.PoorSleep {
				hr += 4
			}
			if mods.Stress {
				hr += 3
			}
			if mods.Travel {
				hr += 3
			}
			hr = round1(clamp(hr, 35, 110))
			m.RestingHR = &hr
		}
		if p.HRVMean > 0 && rng.Float64() >= missing {
			cv := p.HRVCV
			if cv <= 0 {
				cv = 0.2
			}
			hrv := p.HRVMean * math.Exp(rng.NormFloat64()*cv-cv*cv/2)
			if mods.Illness {
				hrv *= 0.65
			}
			if mods.PoorSleep {
				hrv *= 0.8
			}
			if mods.Stress {
				hrv *= 0.85
			}
			if mods.Travel {
				hrv *= 0.9
			}
			hrv = round1(clamp(hrv, 5, 200))
			m.HRVRMSSD = &hrv
		}
	}
	if m.SleepHours == nil && m.RestingHR == nil && m.HRVRMSSD == nil {
		return nil
	}
	return m
}

// externalShape is the generic duration and heart-rate class of an
// external activity kind.
type externalShape struct {
	exerciseType string
	minutes      float64
	avgHR, maxHR int
}

// externalSession builds one external workout record. Kinds map to
// exercise types generically; an unknown kind passes through as its own
// type with a moderate shape. Phone-only mode records no heart rate.
func externalSession(p profiles.Profile, date time.Time, kind, mode string, rng *rand.Rand) Session {
	shape := externalShape{exerciseType: strings.ToLower(kind), minutes: 40, avgHR: 110, maxHR: 140}
	switch strings.ToLower(kind) {
	case "run", "running":
		shape = externalShape{"running", 45, 150, 175}
	case "football", "soccer", "sport":
		shape = externalShape{"football", 75, 145, 180}
	case "yoga", "mobility":
		shape = externalShape{"yoga", 40, 85, 110}
	case "walk", "walking":
		shape = externalShape{"walking", 45, 95, 120}
	case "cycle", "cycling", "bike":
		shape = externalShape{"cycling", 60, 135, 165}
	case "swim", "swimming":
		shape = externalShape{"swimming", 40, 125, 155}
	}
	minutes := shape.minutes * (0.8 + rng.Float64()*0.4)
	startHour := 17 + rng.Intn(3) - 1
	start := time.Date(date.Year(), date.Month(), date.Day(), startHour, rng.Intn(60), 0, 0, date.Location())
	session := Session{
		RecordID:     fmt.Sprintf("%s-%s-%s", p.ID, date.Format("2006-01-02"), shape.exerciseType),
		SourceApp:    sourceApp,
		ExerciseType: shape.exerciseType,
		StartedAt:    start.Unix(),
		EndedAt:      start.Add(time.Duration(minutes) * time.Minute).Unix(),
	}
	if mode != "phone-only" {
		avg := shape.avgHR + rng.Intn(11) - 5
		maxHR := shape.maxHR + rng.Intn(11) - 5
		session.AvgHR = &avg
		session.MaxHR = &maxHR
	}
	return session
}

func clamp(v, lo, hi float64) float64 { return min(max(v, lo), hi) }

func clamp01(v float64) float64 { return clamp(v, 0, 1) }

func round1(v float64) float64 { return math.Round(v*10) / 10 }
