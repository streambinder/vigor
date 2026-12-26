package model

import "testing"

func TestDoseExtraction(t *testing.T) {
	activity := Activity{Reps: 8, WeightKg: 40}
	proposed := activity.ProposedDose()
	if proposed != (Dose{WeightKg: 40, Reps: 8}) {
		t.Fatalf("proposed = %+v", proposed)
	}

	// no recorded actual: the performed dose is the proposal
	actual, performed := activity.ActualDose(ActivityActual{}, false)
	if !performed || actual != proposed {
		t.Fatalf("unrecorded actual = %+v performed %v", actual, performed)
	}

	// a recorded deviation replaces only its own field
	weight := 30.0
	actual, performed = activity.ActualDose(ActivityActual{WeightKg: &weight}, true)
	if !performed || actual != (Dose{WeightKg: 30, Reps: 8}) {
		t.Fatalf("recorded actual = %+v performed %v", actual, performed)
	}
	if !actual.Below(proposed) {
		t.Fatal("30kg performed must read below the 40kg proposal")
	}

	// a skipped activity was not performed
	if _, performed := activity.ActualDose(ActivityActual{Skipped: true}, true); performed {
		t.Fatal("skipped activity must not report an actual dose")
	}

	// one dimension lower and another higher is not below
	mixed := Dose{WeightKg: 30, Reps: 12}
	if mixed.Below(proposed) {
		t.Fatal("mixed dose must not read below the proposal")
	}
	if proposed.Below(proposed) {
		t.Fatal("a dose is not below itself")
	}
	if (Dose{Duration: 30}).Below(Dose{Duration: 45}) != true {
		t.Fatal("shorter duration must read below")
	}
}

func TestDoseAboveAndZero(t *testing.T) {
	if !(Dose{WeightKg: 40}).Above(Dose{WeightKg: 30, Reps: 99}) {
		t.Fatal("weight decides first")
	}
	if !(Dose{Reps: 12}).Above(Dose{Reps: 8, Duration: 99}) {
		t.Fatal("reps decide second")
	}
	if !(Dose{Duration: 45}).Above(Dose{Duration: 30}) {
		t.Fatal("duration decides last")
	}
	if (Dose{Reps: 8}).Above(Dose{Reps: 8}) {
		t.Fatal("equal doses are not above")
	}
	if !(Dose{}).IsZero() || (Dose{Reps: 1}).IsZero() {
		t.Fatal("zero check wrong")
	}
}
