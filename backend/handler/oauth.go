package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/handler/dto"
	"github.com/streambinder/vigor/handler/middleware"
	"github.com/streambinder/vigor/service"
	"github.com/streambinder/vigor/token"
	"google.golang.org/api/idtoken"
)

// initOauth registers OAuth authentication routes.
func initOauth(app *fiber.App) {
	// Google sign-in itself is never gated: closed
	// registrations refuse only a fully new account inside
	// the service. Explicit linking belongs to the email
	// surface and closes with it.
	app.Post("/auth/google", postAuthGoogle)
	app.Post("/auth/google/link", emailAuthGate, middleware.Authorized(), postLinkGoogle)
}

type googleIdentity struct {
	subject  string
	email    string
	verified bool
}

var (
	errGoogleNotConfigured = errors.New("google authentication not configured")
	errGoogleInvalidToken  = errors.New("invalid google token")
	errGoogleUpstream      = errors.New("google validation failed")
)

// validateGoogleToken validates an ID token, with a userinfo
// fallback for access tokens. It returns the subject, the
// normalized email, and the verified flag. A missing or false
// verified flag means unverified. A variable so handler tests
// drive the link and sign-in routes without network.
var validateGoogleToken = func(rawToken string) (googleIdentity, error) {
	googleClientID := os.Getenv("GOOGLE_CLIENT_ID")
	if googleClientID == "" {
		return googleIdentity{}, errGoogleNotConfigured
	}

	payload, err := idtoken.Validate(context.Background(), rawToken, googleClientID)
	if err == nil {
		email, _ := payload.Claims["email"].(string)
		subject, _ := payload.Claims["sub"].(string)
		if email == "" || subject == "" {
			return googleIdentity{}, errGoogleInvalidToken
		}
		return googleIdentity{
			subject:  subject,
			email:    service.NormalizeEmail(email),
			verified: claimVerified(payload.Claims["email_verified"]),
		}, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.googleapis.com/oauth2/v2/userinfo", nil)
	if err != nil {
		return googleIdentity{}, errGoogleUpstream
	}
	req.Header.Set("Authorization", "Bearer "+rawToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return googleIdentity{}, errGoogleInvalidToken
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return googleIdentity{}, errGoogleUpstream
	}
	if resp.StatusCode != http.StatusOK {
		return googleIdentity{}, errGoogleInvalidToken
	}
	var userInfo struct {
		ID            string `json:"id"`
		Email         string `json:"email"`
		VerifiedEmail bool   `json:"verified_email"`
	}
	if err := json.Unmarshal(bodyBytes, &userInfo); err != nil {
		return googleIdentity{}, errGoogleUpstream
	}
	if userInfo.Email == "" || userInfo.ID == "" {
		return googleIdentity{}, errGoogleInvalidToken
	}
	return googleIdentity{
		subject:  userInfo.ID,
		email:    service.NormalizeEmail(userInfo.Email),
		verified: userInfo.VerifiedEmail,
	}, nil
}

func claimVerified(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v == "true"
	}
	return false
}

func googleErrorResponse(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, errGoogleNotConfigured):
		middleware.Log(c).Error().Str("class", "google_not_configured").Msg("google authentication not configured")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "Google authentication not configured"})
	case errors.Is(err, errGoogleUpstream):
		middleware.Log(c).Error().Str("class", "google_upstream").Msg("google token validation failed")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "failed to validate token"})
	default:
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid token"})
	}
}

// postAuthGoogle handles POST /auth/google.
func postAuthGoogle(c *fiber.Ctx) error {
	var body struct {
		IDToken string `json:"id_token"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	if body.IDToken == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "id_token is required"})
	}

	identity, err := validateGoogleToken(body.IDToken)
	if err != nil {
		return googleErrorResponse(c, err)
	}

	user, err := service.GoogleSignIn(identity.subject, identity.email, identity.verified)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrRegistrationsDisabled):
			return c.Status(http.StatusForbidden).
				JSON(fiber.Map{"error": "registrations are disabled"})
		case errors.Is(err, service.ErrGoogleEmailUnverified),
			errors.Is(err, service.ErrInvalidCredentials):
			return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid token"})
		case errors.Is(err, service.ErrAccountConflict):
			return c.Status(http.StatusConflict).JSON(fiber.Map{"error": "account conflict"})
		default:
			middleware.Log(c).Error().Str("class", "google_sign_in").Msg("google sign-in failed")
			return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "failed to sign in"})
		}
	}

	accessToken, refreshToken, err := token.GenerateTokens(database.DB, user.ID)
	if err != nil {
		middleware.Log(c).Error().Str("class", "token_generation").Msg("could not generate tokens")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "could not generate tokens"})
	}
	return c.JSON(fiber.Map{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"user":          user,
	})
}

// postLinkGoogle handles POST /auth/google/link.
func postLinkGoogle(c *fiber.Ctx) error {
	var req dto.PostLinkGoogleRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	if req.IDToken == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "id_token is required"})
	}
	identity, err := validateGoogleToken(req.IDToken)
	if err != nil {
		return googleErrorResponse(c, err)
	}
	userID := c.Locals("userID").(uuid.UUID)
	err = service.LinkGoogle(userID, identity.subject, identity.email, identity.verified, req.ConfirmDifferent)
	switch {
	case err == nil:
		return c.JSON(dto.PostLinkGoogleResponse{Status: "linked"})
	case errors.Is(err, service.ErrLinkConfirmationRequired):
		return c.Status(http.StatusConflict).JSON(dto.PostLinkGoogleResponse{
			Status:      "confirmation_required",
			GoogleEmail: identity.email,
		})
	case errors.Is(err, service.ErrLinkConflict):
		return c.Status(http.StatusConflict).JSON(fiber.Map{"error": "identity linked to another account"})
	case errors.Is(err, service.ErrGoogleEmailUnverified),
		errors.Is(err, service.ErrInvalidCredentials):
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid token"})
	default:
		middleware.Log(c).Error().Str("class", "google_link").Msg("google linking failed")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "failed to link identity"})
	}
}
