package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/profiles"
)

// liveGym is one gym in the simulated app state.
type liveGym struct {
	name      string
	equipment []string
	prompt    string
	variants  map[string][]float64
}

// liveState is the simulated app state the actor edits and
// generation reads (cycle 088): gyms with equipment, prompts
// and modifier variants, the app-local default gym, and the
// visible profile fields. It seeds from the profile; goals
// cap at the backend maximum so the actor never plans
// against a goal the backend did not receive.
type liveState struct {
	profile         profiles.Profile
	gyms            []liveGym
	defaultGym      string
	originalDefault string
	maxGoals        int
	vocab           actor.Vocabulary
	weighted        []string
	served          []string
	servedSet       map[string]bool
	// defaultOverride redirects a gym choice planned before a
	// default switch, for the rest of that week: the plan
	// named the old default, the app would open on the new.
	defaultOverrideFrom string
	defaultOverrideTo   string
	defaultOverrideWeek int
	// adhoc is a custom location awaiting its session;
	// deleteNext is the ad hoc gym to delete the day after.
	adhoc       string
	deleteNext  string
	skipToggled bool
	customName  string
	// Generation-variant state (cycle 089): the guarantee
	// queue progress, the live plan lifecycle, the last
	// completed training a copy clones, and the weekly
	// target recommended duration a later session trains.
	variantDone         map[string]bool
	variantAttempts     map[string]int
	planActive          bool
	planArchived        bool
	planCreated         bool
	planRestored        bool
	lastTrainingID      string
	lastExerciseIDs     []string
	recommendedDuration int
	refineRepeats       int
	swapRepeats         int
}

func newLiveState(p profiles.Profile, maxGoals int, vocab actor.Vocabulary, weighted []string) *liveState {
	profile := p
	if maxGoals > 0 && len(profile.Goals) > maxGoals {
		profile.Goals = append([]string(nil), profile.Goals[:maxGoals]...)
	}
	state := &liveState{
		profile: profile, maxGoals: maxGoals, vocab: vocab,
		weighted: weighted, servedSet: map[string]bool{},
		customName:      "Custom gym",
		variantDone:     map[string]bool{},
		variantAttempts: map[string]int{},
		planActive:      p.HasPlan,
	}
	for _, gym := range p.Gyms {
		equipment := gym.Equipment
		if len(equipment) == 0 {
			equipment = profiles.Bundles[gym.Bundle]
		}
		state.gyms = append(state.gyms, liveGym{
			name: gym.Bundle, equipment: append([]string(nil), equipment...),
			prompt: gym.Prompt, variants: gym.ModifierVariants,
		})
	}
	if p.DefaultGym >= 0 && p.DefaultGym < len(state.gyms) {
		state.defaultGym = state.gyms[p.DefaultGym].name
	} else if len(state.gyms) > 0 {
		state.defaultGym = state.gyms[0].name
	}
	state.originalDefault = state.defaultGym
	return state
}

// actorProfile is the visible profile as the actor sees it
// this week: live gyms, favorites, prompts and profile
// fields, goals already capped at the backend maximum.
func (s *liveState) actorProfile() profiles.Profile {
	profile := s.profile
	profile.Gyms = make([]profiles.Gym, len(s.gyms))
	profile.DefaultGym = 0
	for i, gym := range s.gyms {
		profile.Gyms[i] = profiles.Gym{
			Bundle: gym.name, Prompt: gym.prompt,
			Equipment:        append([]string(nil), gym.equipment...),
			ModifierVariants: gym.variants,
		}
		if gym.name == s.defaultGym {
			profile.DefaultGym = i
		}
	}
	return profile
}

func (s *liveState) gym(name string) *liveGym {
	for i := range s.gyms {
		if s.gyms[i].name == name {
			return &s.gyms[i]
		}
	}
	return nil
}

// resolveGym picks the gym a train day generates at: a
// pending ad hoc location first, then a default switch made
// after the week was planned, then the intention gym, then
// the live default. Travel bundles without a live gym keep
// their bundle equipment.
func (s *liveState) resolveGym(intention actor.DayIntention, weekStart int) (string, []string, map[string][]float64) {
	name := intention.Gym
	if s.adhoc != "" {
		name = s.adhoc
	} else if name == "" {
		name = s.defaultGym
	} else if name == s.defaultOverrideFrom && weekStart == s.defaultOverrideWeek {
		name = s.defaultOverrideTo
	}
	if gym := s.gym(name); gym != nil {
		return name, append([]string(nil), gym.equipment...), gym.variants
	}
	if equipment, ok := profiles.Bundles[name]; ok {
		return name, append([]string(nil), equipment...), nil
	}
	gym := s.gym(s.defaultGym)
	if gym == nil {
		return name, nil, nil
	}
	return gym.name, append([]string(nil), gym.equipment...), gym.variants
}

// noteServed records served exercise IDs: a later favorite
// add chooses an exercise the user actually trained.
func (s *liveState) noteServed(ids []string) {
	for _, id := range ids {
		if id != "" && !s.servedSet[id] {
			s.servedSet[id] = true
			s.served = append(s.served, id)
		}
	}
}

// apply disposes one state action: live validation first (a
// rejected proposal applies nothing and is not an error),
// then the live mutation, then adapter persistence. An
// adapter error rolls the live state back and fails loud.
func (s *liveState) apply(action actor.StateAction, adapter Adapter, weekStart int) (bool, error) {
	backup := s.snapshot()
	if !s.mutate(action, weekStart) {
		return false, nil
	}
	if err := adapter.ApplyState(action, s.actorProfile()); err != nil {
		s.restore(backup)
		return false, fmt.Errorf("apply state action %s: %w", action.Kind, err)
	}
	return true, nil
}

type stateSnapshot struct {
	profile    profiles.Profile
	gyms       []liveGym
	defaultGym string
	adhoc      string
}

func (s *liveState) snapshot() stateSnapshot {
	gyms := make([]liveGym, len(s.gyms))
	for i, gym := range s.gyms {
		gyms[i] = gym
		gyms[i].equipment = append([]string(nil), gym.equipment...)
	}
	profile := s.profile
	profile.Goals = append([]string(nil), s.profile.Goals...)
	profile.Limitations = append([]string(nil), s.profile.Limitations...)
	profile.Conditions = append([]string(nil), s.profile.Conditions...)
	profile.FavoriteExercises = append([]string(nil), s.profile.FavoriteExercises...)
	profile.FavoriteEquipment = append([]string(nil), s.profile.FavoriteEquipment...)
	profile.Injuries = append([]profiles.Injury(nil), s.profile.Injuries...)
	return stateSnapshot{
		profile: profile, gyms: gyms,
		defaultGym: s.defaultGym, adhoc: s.adhoc,
	}
}

func (s *liveState) restore(snap stateSnapshot) {
	s.profile, s.gyms = snap.profile, snap.gyms
	s.defaultGym, s.adhoc = snap.defaultGym, snap.adhoc
}

// mutate applies the live-state half of an action and
// reports whether it applied.
func (s *liveState) mutate(action actor.StateAction, weekStart int) bool {
	switch action.Kind {
	case "gym-create", "custom-location":
		if action.Gym == "" || len(action.Equipment) == 0 || s.gym(action.Gym) != nil {
			return false
		}
		s.gyms = append(s.gyms, liveGym{
			name: action.Gym, equipment: dedupe(action.Equipment),
			prompt: action.Text, variants: action.ModifierVariants,
		})
		if action.Kind == "custom-location" {
			s.adhoc = action.Gym
		}
	case "gym-equipment":
		gym := s.gym(action.Gym)
		if gym == nil || len(action.Equipment) == 0 {
			return false
		}
		gym.equipment = dedupe(action.Equipment)
	case "gym-delete":
		gym := s.gym(action.Gym)
		if gym == nil || len(s.gyms) <= 1 {
			return false
		}
		kept := s.gyms[:0]
		for _, candidate := range s.gyms {
			if candidate.name != action.Gym {
				kept = append(kept, candidate)
			}
		}
		s.gyms = kept
		if s.defaultGym == action.Gym {
			s.defaultGym = s.gyms[0].name
		}
		if s.adhoc == action.Gym {
			s.adhoc = ""
		}
	case "gym-default":
		if s.gym(action.Gym) == nil || s.defaultGym == action.Gym {
			return false
		}
		s.defaultOverrideFrom = s.defaultGym
		s.defaultOverrideTo = action.Gym
		s.defaultOverrideWeek = weekStart
		s.defaultGym = action.Gym
	case "gym-prompt":
		gym := s.gym(action.Gym)
		if gym == nil || gym.prompt == action.Text {
			return false
		}
		gym.prompt = action.Text
	case "gym-modifier-variants":
		gym := s.gym(action.Gym)
		if gym == nil || len(action.ModifierVariants) == 0 {
			return false
		}
		gym.variants = action.ModifierVariants
		for modifier := range action.ModifierVariants {
			if !containsString(gym.equipment, modifier) {
				gym.equipment = append(gym.equipment, modifier)
			}
		}
		sort.Strings(gym.equipment)
	case "sticky-prompt":
		if action.Text == "" || s.profile.DefaultPrompt == action.Text {
			return false
		}
		s.profile.DefaultPrompt = action.Text
	case "favorite-exercise-add":
		if action.Exercise == "" ||
			containsString(s.profile.FavoriteExercises, action.Exercise) {
			return false
		}
		s.profile.FavoriteExercises = append(s.profile.FavoriteExercises, action.Exercise)
	case "favorite-exercise-remove":
		if !containsString(s.profile.FavoriteExercises, action.Exercise) ||
			len(s.profile.FavoriteExercises) <= 1 {
			return false
		}
		s.profile.FavoriteExercises = removeString(s.profile.FavoriteExercises, action.Exercise)
	case "favorite-equipment-add":
		if len(action.Equipment) != 1 ||
			containsString(s.profile.FavoriteEquipment, action.Equipment[0]) {
			return false
		}
		s.profile.FavoriteEquipment = append(s.profile.FavoriteEquipment, action.Equipment[0])
	case "favorite-equipment-remove":
		if len(action.Equipment) != 1 ||
			!containsString(s.profile.FavoriteEquipment, action.Equipment[0]) ||
			len(s.profile.FavoriteEquipment) <= 1 {
			return false
		}
		s.profile.FavoriteEquipment = removeString(s.profile.FavoriteEquipment, action.Equipment[0])
	case "profile-goals":
		goals := dedupe(action.Values)
		if len(goals) == 0 || (s.maxGoals > 0 && len(goals) > s.maxGoals) ||
			equalStrings(goals, s.profile.Goals) {
			return false
		}
		s.profile.Goals = goals
	case "profile-limitations":
		values := dedupe(action.Values)
		if len(values) == 0 || equalStrings(values, s.profile.Limitations) {
			return false
		}
		s.profile.Limitations = values
	case "profile-conditions":
		values := dedupe(action.Values)
		if len(values) == 0 || equalStrings(values, s.profile.Conditions) {
			return false
		}
		s.profile.Conditions = values
	case "profile-injury":
		if action.Text == "" {
			return false
		}
		for _, injury := range s.profile.Injuries {
			if injury.Description == action.Text {
				return false
			}
		}
		s.profile.Injuries = append(s.profile.Injuries,
			profiles.Injury{Description: action.Text})
	default:
		return false
	}
	return true
}

func dedupe(values []string) []string {
	out := []string{}
	for _, value := range values {
		if value != "" && !containsString(out, value) {
			out = append(out, value)
		}
	}
	return out
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func removeString(list []string, drop string) []string {
	out := []string{}
	for _, item := range list {
		if item != drop {
			out = append(out, item)
		}
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// guaranteeActions returns the seeded state actions due on a
// day (cycle 088, declared in the spec): fixed simulated
// days in a run of at least 30 days, built from the live
// state and vocabularies so every profile exercises the same
// features with realistic values. Actor-proposed actions the
// same day apply first; a guarantee action that no longer
// fits the live state is rebuilt from it here.
func (s *liveState) guaranteeActions(day, days int) []actor.StateAction {
	if days < 30 {
		return nil
	}
	switch day {
	case 2:
		if s.gym(s.customName) != nil {
			return nil
		}
		return []actor.StateAction{
			{
				Kind: "gym-create", Gym: s.customName,
				Equipment: s.customEquipment(), ModifierVariants: s.variants(),
			},
			{Kind: "gym-default", Gym: s.customName},
		}
	case 5:
		actions := []actor.StateAction{}
		if equipment := s.editedEquipment(); equipment != nil {
			actions = append(actions, actor.StateAction{
				Kind: "gym-equipment", Gym: s.customName, Equipment: equipment,
			})
		}
		if gym := s.gym(s.customName); gym != nil {
			actions = append(actions, actor.StateAction{
				Kind: "gym-prompt", Gym: s.customName,
				Text: appendPrompt(gym.prompt, s.favoriteSentence()),
			})
		}
		return actions
	case 8:
		return []actor.StateAction{{
			Kind: "sticky-prompt",
			Text: appendPrompt(s.profile.DefaultPrompt, s.favoriteSentence()),
		}}
	case 11:
		actions := []actor.StateAction{}
		if exercise := s.newFavoriteExercise(); exercise != "" {
			actions = append(actions, actor.StateAction{
				Kind: "favorite-exercise-add", Exercise: exercise,
			})
		}
		if equipment := s.newFavoriteEquipment(); equipment != "" {
			actions = append(actions, actor.StateAction{
				Kind: "favorite-equipment-add", Equipment: []string{equipment},
			})
		}
		return actions
	case 13:
		actions := []actor.StateAction{}
		if len(s.profile.FavoriteExercises) > 1 {
			actions = append(actions, actor.StateAction{
				Kind:     "favorite-exercise-remove",
				Exercise: s.profile.FavoriteExercises[0],
			})
		}
		if len(s.profile.FavoriteEquipment) > 1 {
			actions = append(actions, actor.StateAction{
				Kind:      "favorite-equipment-remove",
				Equipment: []string{s.profile.FavoriteEquipment[0]},
			})
		}
		return actions
	case 16:
		if goals := s.rotatedGoals(); goals != nil {
			return []actor.StateAction{{Kind: "profile-goals", Values: goals}}
		}
	case 18:
		return []actor.StateAction{
			{Kind: "profile-limitations", Values: appendUnique(
				s.profile.Limitations,
				"progress load gradually and avoid painful movements")},
			{Kind: "profile-conditions", Values: appendUnique(
				s.profile.Conditions, "recovering from a minor strain")},
			{Kind: "profile-injury", Text: "minor strain, recovering"},
		}
	case 21:
		actions := []actor.StateAction{}
		if s.defaultGym != s.originalDefault && s.gym(s.originalDefault) != nil {
			actions = append(actions, actor.StateAction{
				Kind: "gym-default", Gym: s.originalDefault,
			})
		}
		if s.gym(s.customName) != nil {
			actions = append(actions, actor.StateAction{
				Kind: "gym-delete", Gym: s.customName,
			})
		}
		return actions
	case 24:
		name := "Ad hoc location"
		if s.gym(name) != nil {
			return nil
		}
		return []actor.StateAction{{
			Kind: "custom-location", Gym: name,
			Equipment: s.adhocEquipment(),
		}}
	}
	return nil
}

// eventActions maps an accepted life event to its real state
// effect (cycle 088): goal-change rotates the goals,
// gym-change switches the default gym (creating the custom
// gym first when the profile has one gym), and
// equipment-unavailable removes one non-favorite equipment
// item from the default gym.
func (s *liveState) eventActions(event string) []actor.StateAction {
	switch event {
	case "goal-change":
		if goals := s.rotatedGoals(); goals != nil {
			return []actor.StateAction{{Kind: "profile-goals", Values: goals}}
		}
	case "gym-change":
		for _, gym := range s.gyms {
			if gym.name != s.defaultGym {
				return []actor.StateAction{{Kind: "gym-default", Gym: gym.name}}
			}
		}
		if s.gym(s.customName) == nil {
			return []actor.StateAction{
				{
					Kind: "gym-create", Gym: s.customName,
					Equipment: s.customEquipment(), ModifierVariants: s.variants(),
				},
				{Kind: "gym-default", Gym: s.customName},
			}
		}
	case "equipment-unavailable":
		gym := s.gym(s.defaultGym)
		if gym == nil {
			return nil
		}
		for i := len(gym.equipment) - 1; i >= 0; i-- {
			item := gym.equipment[i]
			if len(gym.equipment) > 3 &&
				!containsString(s.profile.FavoriteEquipment, item) {
				return []actor.StateAction{{
					Kind: "gym-equipment",
					Gym:  gym.name, Equipment: removeString(gym.equipment, item),
				}}
			}
		}
	}
	return nil
}

// customEquipment is a realistic subset of the default gym:
// favorite equipment stays, every third other item goes, and
// the weighted modifiers with declared variants join as
// selected equipment, as the app gym form records them.
func (s *liveState) customEquipment() []string {
	gym := s.gym(s.defaultGym)
	if gym == nil {
		return nil
	}
	out := []string{}
	other := 0
	for _, item := range gym.equipment {
		if containsString(s.profile.FavoriteEquipment, item) {
			out = append(out, item)
			continue
		}
		other++
		if other%3 != 0 {
			out = append(out, item)
		}
	}
	if len(out) < 3 {
		out = append([]string(nil), gym.equipment...)
	}
	for modifier := range s.variants() {
		if !containsString(out, modifier) {
			out = append(out, modifier)
		}
	}
	sort.Strings(out)
	return out
}

// variants declares selectable weights for up to three
// weighted modifiers from the knowledge vocabulary.
func (s *liveState) variants() map[string][]float64 {
	if len(s.weighted) == 0 {
		return nil
	}
	out := map[string][]float64{}
	for _, modifier := range s.weighted[:min(3, len(s.weighted))] {
		out[modifier] = []float64{2.5, 5, 7.5, 10}
	}
	return out
}

// editedEquipment adds back one original-default item the
// custom gym lacks, or removes one non-favorite item.
func (s *liveState) editedEquipment() []string {
	custom := s.gym(s.customName)
	original := s.gym(s.originalDefault)
	if custom == nil || original == nil {
		return nil
	}
	for _, item := range original.equipment {
		if !containsString(custom.equipment, item) {
			return append(append([]string(nil), custom.equipment...), item)
		}
	}
	for i := len(custom.equipment) - 1; i >= 0; i-- {
		item := custom.equipment[i]
		if len(custom.equipment) > 3 &&
			!containsString(s.profile.FavoriteEquipment, item) {
			return removeString(custom.equipment, item)
		}
	}
	return nil
}

// adhocEquipment is the ad hoc location subset: favorite
// equipment plus every second other item of the default gym.
func (s *liveState) adhocEquipment() []string {
	gym := s.gym(s.defaultGym)
	if gym == nil {
		return nil
	}
	out := []string{}
	other := 0
	for _, item := range gym.equipment {
		if containsString(s.profile.FavoriteEquipment, item) {
			out = append(out, item)
			continue
		}
		other++
		if other%2 == 1 {
			out = append(out, item)
		}
	}
	if len(out) == 0 {
		out = append([]string(nil), gym.equipment...)
	}
	sort.Strings(out)
	return out
}

// favoriteSentence names a favorite exercise in prompt text,
// the adherence element the oracle judges after the edit.
func (s *liveState) favoriteSentence() string {
	if len(s.profile.FavoriteExercises) == 0 {
		return "Keep the session joint-friendly."
	}
	name := strings.ReplaceAll(s.profile.FavoriteExercises[0], "-", " ")
	return fmt.Sprintf("Always include %s when possible.", name)
}

func appendPrompt(prompt, sentence string) string {
	if strings.Contains(prompt, sentence) {
		return prompt + " Keep progressing gradually."
	}
	if prompt == "" {
		return sentence
	}
	return prompt + " " + sentence
}

// newFavoriteExercise picks a served exercise that is not a
// favorite yet, else a vocabulary exercise in rotation.
func (s *liveState) newFavoriteExercise() string {
	for _, id := range s.served {
		if !containsString(s.profile.FavoriteExercises, id) {
			return id
		}
	}
	for _, id := range s.vocab.Exercises {
		if !containsString(s.profile.FavoriteExercises, id) {
			return id
		}
	}
	return ""
}

// newFavoriteEquipment picks default-gym equipment that is
// not a favorite yet.
func (s *liveState) newFavoriteEquipment() string {
	gym := s.gym(s.defaultGym)
	if gym == nil {
		return ""
	}
	for _, item := range gym.equipment {
		if !containsString(s.profile.FavoriteEquipment, item) &&
			!containsString(s.vocab.Modifiers, item) {
			return item
		}
	}
	return ""
}

// rotatedGoals replaces the last goal with the first
// vocabulary goal not already declared, within the backend
// cap. Without a vocabulary it reverses the declared order.
func (s *liveState) rotatedGoals() []string {
	goals := append([]string(nil), s.profile.Goals...)
	if len(goals) == 0 {
		return nil
	}
	for _, goal := range s.vocab.Goals {
		if !containsString(goals, goal) {
			goals[len(goals)-1] = goal
			return goals
		}
	}
	if len(goals) > 1 {
		for i, j := 0, len(goals)-1; i < j; i, j = i+1, j-1 {
			goals[i], goals[j] = goals[j], goals[i]
		}
		return goals
	}
	return nil
}

func appendUnique(list []string, value string) []string {
	if containsString(list, value) {
		return append(append([]string(nil), list...), value+" (updated)")
	}
	return append(append([]string(nil), list...), value)
}
