package service

import (
	"errors"
	"os"
	"strings"
)

// ErrRegistrationsDisabled reports a refused account creation
// while registrations are closed on this instance.
var ErrRegistrationsDisabled = errors.New("registrations are disabled")

// RegistrationsEnabled reports whether new accounts may
// register. The state derives from REGISTRATIONS_ENABLED on
// each call: absent and the true spellings keep registrations
// open, the false spellings close them, and an invalid value
// closes them too, so a typo never reopens registrations.
// Existing sign-in never reads this state.
func RegistrationsEnabled() bool {
	enabled, _ := registrationsState()
	return enabled
}

// RegistrationsEnvInvalid reports whether
// REGISTRATIONS_ENABLED holds a value outside the accepted
// spellings. Startup logs it; the gate stays closed.
func RegistrationsEnvInvalid() bool {
	_, invalid := registrationsState()
	return invalid
}

func registrationsState() (enabled, invalid bool) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("REGISTRATIONS_ENABLED"))) {
	case "", "1", "true", "yes":
		return true, false
	case "0", "false", "no":
		return false, false
	default:
		return false, true
	}
}
