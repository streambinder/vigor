package handler

import (
	"errors"
	"testing"

	"github.com/streambinder/vigor/service"
)

func TestTrainingErrorCode(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"malformed training", service.ErrMalformedTraining, "malformed_training"},
		{"flag unavailable", &service.FlagUnavailableError{Requested: []string{"isometric"}, Available: []string{"bodyweight"}}, "flag_unavailable"},
		{"unknown error", errors.New("boom"), ""},
		{"nil error", nil, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := trainingErrorCode(tt.err); got != tt.want {
				t.Errorf("trainingErrorCode(%v) = %q, want %q", tt.err, got, tt.want)
			}
		})
	}

	flagErr := &service.FlagUnavailableError{Requested: []string{"isometric"}, Available: []string{"bodyweight"}}
	if got := trainingErrorMessage(flagErr); got != flagErr.Error() {
		t.Errorf("trainingErrorMessage(%v) = %q, want %q", flagErr, got, flagErr.Error())
	}
}

func TestTrainingErrorMessageFlagUnavailable(t *testing.T) {
	err := &service.FlagUnavailableError{Requested: []string{"isometric"}, Type: "machines_cables"}
	if got := trainingErrorMessage(err); got != err.Error() {
		t.Errorf("trainingErrorMessage = %q, want %q", got, err.Error())
	}
}
