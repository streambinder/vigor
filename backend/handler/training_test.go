package handler

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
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
		{"pool empty", &service.PoolEmptyError{}, "pool_empty"},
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

func TestTrainingErrorMessagePoolEmpty(t *testing.T) {
	err := &service.PoolEmptyError{Muscles: []string{"shoulders"}}
	if got := trainingErrorMessage(err); got != err.Error() {
		t.Errorf("trainingErrorMessage = %q, want %q", got, err.Error())
	}
}

// TestTrainingErrorPoolEmptyStatus maps the typed pool-empty
// error to a 400 carrying its message (cycle 073), and an
// unknown error to the default 500.
func TestTrainingErrorPoolEmptyStatus(t *testing.T) {
	app := fiber.New()
	app.Get("/pool-empty", func(c *fiber.Ctx) error {
		return trainingError(c, &service.PoolEmptyError{Muscles: []string{"shoulders"}})
	})
	app.Get("/unknown", func(c *fiber.Ctx) error {
		return trainingError(c, errors.New("boom"))
	})
	for path, want := range map[string]int{
		"/pool-empty": http.StatusBadRequest,
		"/unknown":    http.StatusInternalServerError,
	} {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("GET %s status = %d, want %d (body %s)", path, resp.StatusCode, want, body)
		}
		if path == "/pool-empty" && !strings.Contains(string(body), "no trainable exercise") {
			t.Errorf("GET %s body = %s, want the pool-empty message", path, body)
		}
	}
}
