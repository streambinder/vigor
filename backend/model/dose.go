package model

// Dose is one activity dose: the proposed dose an activity
// carries, or the actual dose the user performed. A feedback
// rating rates the proposed dose, never the actual dose
// (cycle 035); the two stay separate values everywhere so no
// reader merges them again. Server-only extraction type.
type Dose struct {
	WeightKg float64 `json:"-"`
	Reps     int     `json:"-"`
	Duration int     `json:"-"`
}

// ProposedDose extracts the dose the activity proposes.
func (a Activity) ProposedDose() Dose {
	return Dose{WeightKg: a.WeightKg, Reps: a.Reps, Duration: a.Duration}
}

// ActualDose extracts the dose the user performed for the
// activity: recorded actual fields replace the proposed
// values, unrecorded fields keep them. A skipped activity
// was not performed and reports no actual dose. A swapped
// actual performed a different exercise (cycle 043): its
// unrecorded dimensions are absent, never inherited from
// the proposal it replaced.
func (a Activity) ActualDose(actual ActivityActual, recorded bool) (Dose, bool) {
	dose := a.ProposedDose()
	if !recorded {
		return dose, true
	}
	if actual.Skipped {
		return Dose{}, false
	}
	if actual.Swapped(a.ExerciseID) {
		dose = Dose{}
	}
	if actual.Reps != nil {
		dose.Reps = *actual.Reps
	}
	if actual.Duration != nil {
		dose.Duration = *actual.Duration
	}
	if actual.WeightKg != nil {
		dose.WeightKg = *actual.WeightKg
	}
	return dose, true
}

// Below reports whether the dose is below the other dose:
// at least one dimension lower and no dimension higher. This
// is the extraction that tells a rating the user already
// corrected in the gym from one still standing at the
// proposed dose.
func (d Dose) Below(other Dose) bool {
	lower := d.WeightKg < other.WeightKg ||
		d.Reps < other.Reps ||
		d.Duration < other.Duration
	higher := d.WeightKg > other.WeightKg ||
		d.Reps > other.Reps ||
		d.Duration > other.Duration
	return lower && !higher
}

// Above reports whether the dose exceeds the other dose in
// the lexicographic order weight, reps, duration. It picks
// the top proposed set of an exercise inside one session.
func (d Dose) Above(other Dose) bool {
	if d.WeightKg != other.WeightKg {
		return d.WeightKg > other.WeightKg
	}
	if d.Reps != other.Reps {
		return d.Reps > other.Reps
	}
	return d.Duration > other.Duration
}

// IsZero reports whether the dose carries no dimension.
func (d Dose) IsZero() bool {
	return d.WeightKg == 0 && d.Reps == 0 && d.Duration == 0
}
