//go:generate go run github.com/valyala/quicktemplate/qtc@v1.8.0 -skipLineComments -dir=llm/prompt
//go:generate go run github.com/valyala/quicktemplate/qtc@v1.8.0 -skipLineComments -dir=dm/prompt
//go:generate go run github.com/valyala/quicktemplate/qtc@v1.8.0 -skipLineComments -dir=llm/rag
//go:generate sh -c "cd tools/codegen && go run . -models ../../model -output ../../../app/lib/models"
//go:generate sh -c "cd tools/codegen && go run . -models ../../handler/dto -output ../../../app/lib/dto -model-import ../models/"
//go:generate sh -c "cd ../app && dart run build_runner build"
package main

import (
	"os"
	_ "time/tzdata"

	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/event"
	"github.com/streambinder/vigor/handler"
	"github.com/streambinder/vigor/llm"
	"github.com/streambinder/vigor/mail"
	"github.com/streambinder/vigor/service"
)

func main() {
	sinkCleanup, err := event.Init()
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to initialize event sink")
	}
	defer sinkCleanup()

	if err := database.Init(); err != nil {
		log.Fatal().Err(err).Msg("Failed to initialize database")
	}

	// The email surface derives from the mandatory mail
	// configuration. Absent configuration is the expected
	// state before the mail parameters of the instance exist:
	// log it and start. A partial configuration is an operator
	// error: log the variable classes loud, keep the surface
	// closed, and never take Google sign-in down with it.
	state := mail.CurrentState()
	switch {
	case state.Enabled:
		log.Info().Msg("email authentication is enabled")
	case state.Partial:
		log.Error().Str("class", "mail_not_configured").
			Strs("variables", state.Invalid).
			Msg("authentication mail configuration is incomplete; email authentication is disabled")
	default:
		log.Info().Msg("email authentication is disabled: mail is not configured")
	}
	if state.KillSwitchInvalid {
		log.Error().Str("class", "mail_kill_switch_invalid").
			Msg("MAIL_KILL_SWITCH holds an invalid value")
	}

	// Closed registrations refuse account creation only.
	// Existing sign-in never depends on the variable, and an
	// invalid value fails closed instead of reopening
	// registrations on a typo.
	switch {
	case service.RegistrationsEnvInvalid():
		log.Error().Str("class", "registrations_env_invalid").
			Msg("REGISTRATIONS_ENABLED holds an invalid value; registrations are disabled")
	case !service.RegistrationsEnabled():
		log.Info().Msg("registrations are disabled")
	}

	if err := llm.ValidateInferenceStrategy(); err != nil {
		log.Fatal().Err(err).Msg("Failed to validate inference strategy")
	}

	if err := llm.ValidateProviders(); err != nil {
		log.Fatal().Err(err).Msg("Failed to validate LLM providers")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8000"
	}

	app := handler.Init()
	if err := app.Listen(":" + port); err != nil {
		log.Fatal().Err(err).Str("port", port).Msg("Failed to start server")
	}
}
