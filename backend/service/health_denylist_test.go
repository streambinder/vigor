package service

import (
	"testing"
)

// The 18 types the ratified spec excludes from training counts
// (amended 17/12/2026: OTHER counts now, see below).
var excludedWorkoutTypeList = []string{
	"ARCHERY", "BOWLING", "COOLDOWN", "CURLING", "EQUESTRIAN_SPORTS",
	"FISHING", "GUIDED_BREATHING", "GOLF", "HUNTING", "PARAGLIDING",
	"PLAY", "PREPARATION_AND_RECOVERY", "SCUBA_DIVING", "STAIRS",
	"UNDERWATER_DIVING", "WALKING", "WALKING_TREADMILL", "WHEELCHAIR_WALK_PACE",
}

// The 81 types the ratified spec counts as training.
var countedWorkoutTypeList = []string{
	"AMERICAN_FOOTBALL", "AUSTRALIAN_FOOTBALL", "BADMINTON", "BARRE",
	"BASEBALL", "BASKETBALL", "BIKING", "BIKING_STATIONARY", "BOXING",
	"CALISTHENICS", "CARDIO_DANCE", "CLIMBING", "CORE_TRAINING", "CRICKET",
	"CROSS_COUNTRY_SKIING", "CROSS_TRAINING", "DANCING", "DISC_SPORTS",
	"DOWNHILL_SKIING", "ELLIPTICAL", "FENCING", "FITNESS_GAMING",
	"FLEXIBILITY", "FRISBEE_DISC", "FUNCTIONAL_STRENGTH_TRAINING",
	"GYMNASTICS", "HANDBALL", "HAND_CYCLING",
	"HIGH_INTENSITY_INTERVAL_TRAINING", "HIKING", "HOCKEY", "ICE_SKATING",
	"JUMP_ROPE", "KICKBOXING", "LACROSSE", "MARTIAL_ARTS", "MIND_AND_BODY",
	"MIXED_CARDIO", "OTHER", "PADDLE_SPORTS", "PICKLEBALL", "PILATES", "RACQUETBALL",
	"ROCK_CLIMBING", "ROWING", "ROWING_MACHINE", "RUGBY", "RUNNING",
	"RUNNING_TREADMILL", "SAILING", "SKATING", "SKIING", "SNOWBOARDING",
	"SNOWSHOEING", "SNOW_SPORTS", "SOCCER", "SOCIAL_DANCE", "SOFTBALL",
	"SQUASH", "STAIR_CLIMBING", "STAIR_CLIMBING_MACHINE", "STEP_TRAINING",
	"STRENGTH_TRAINING", "SURFING", "SWIMMING", "SWIMMING_OPEN_WATER",
	"SWIMMING_POOL", "TABLE_TENNIS", "TAI_CHI", "TENNIS", "TRACK_AND_FIELD",
	"TRADITIONAL_STRENGTH_TRAINING", "VOLLEYBALL", "WATER_FITNESS",
	"WATER_POLO", "WATER_SPORTS", "WEIGHTLIFTING", "WHEELCHAIR",
	"WHEELCHAIR_RUN_PACE", "WRESTLING", "YOGA",
}

func TestIsExcludedWorkoutType(t *testing.T) {
	if len(excludedWorkoutTypes) != 18 {
		t.Fatalf("excludedWorkoutTypes = %d entries, want 18", len(excludedWorkoutTypes))
	}
	if len(countedWorkoutTypeList) != 81 {
		t.Fatalf("countedWorkoutTypeList = %d entries, want 81", len(countedWorkoutTypeList))
	}
	// every known type is either excluded or counted, never both, never neither
	seen := make(map[string]bool)
	for _, typ := range excludedWorkoutTypeList {
		if !excludedWorkoutTypes[typ] {
			t.Errorf("excluded list entry %q missing from excludedWorkoutTypes", typ)
		}
		seen[typ] = true
	}
	for _, typ := range countedWorkoutTypeList {
		if seen[typ] {
			t.Errorf("type %q is both excluded and counted", typ)
		}
		seen[typ] = true
	}
	if len(seen) != 99 {
		t.Errorf("excluded + counted cover %d types, want 99", len(seen))
	}

	for _, typ := range excludedWorkoutTypeList {
		if !IsExcludedWorkoutType(typ) {
			t.Errorf("IsExcludedWorkoutType(%q) = false, want true", typ)
		}
	}
	for _, typ := range countedWorkoutTypeList {
		if IsExcludedWorkoutType(typ) {
			t.Errorf("IsExcludedWorkoutType(%q) = true, want false", typ)
		}
	}
	// OTHER counts (amendment 17/12/2026: a real workout recorded by
	// Google Health as unclassifiable is still a workout).
	if IsExcludedWorkoutType("OTHER") {
		t.Error("IsExcludedWorkoutType(OTHER) = true, want false")
	}
}

func TestIsExcludedWorkoutType_UnknownCountsByDefault(t *testing.T) {
	if IsExcludedWorkoutType("FUTURE_SPORT_XYZ") {
		t.Error("IsExcludedWorkoutType(unknown) = true, want false (unknown counts by default)")
	}

	if IsExcludedWorkoutType("RUNNING") {
		t.Error("IsExcludedWorkoutType(RUNNING) = true, want false")
	}
}
