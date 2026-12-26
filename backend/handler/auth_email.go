package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/handler/dto"
	"github.com/streambinder/vigor/handler/middleware"
	"github.com/streambinder/vigor/mail"
	"github.com/streambinder/vigor/service"
)

// genericMailMessage is the one answer for every mail-sending
// request, whatever the address state.
const genericMailMessage = "If the address can receive mail, a message is on its way."

// emailAuthGate closes the whole email surface while mail is
// not enabled: the routes answer as if they did not exist,
// and no mail can leave. The state derives from the mandatory
// mail configuration inside the mail package, so a deploy can
// land before the mail parameters of the instance exist and
// the surface opens when they do. The webhook stays outside
// the gate, so bounce and complaint suppressions keep
// landing whenever the configuration can verify them.
func emailAuthGate(c *fiber.Ctx) error {
	if !mail.Enabled() {
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "not found"})
	}
	return c.Next()
}

// registrationsGate refuses registration while registrations
// are closed on this instance. It runs before the mail gate
// on the register route, so closed registrations answer the
// same 403 whether the mail surface is open or closed. The
// service check behind it stays authoritative.
func registrationsGate(c *fiber.Ctx) error {
	if !service.RegistrationsEnabled() {
		return c.Status(http.StatusForbidden).
			JSON(fiber.Map{"error": "registrations are disabled"})
	}
	return c.Next()
}

// getAuthConfig tells the app whether the email surface
// exists on this instance and whether new accounts may
// register. It reports the derived states only, never
// configuration values or completeness detail.
func getAuthConfig(c *fiber.Ctx) error {
	return c.JSON(dto.GetAuthConfigResponse{
		EmailAuthEnabled:     mail.Enabled(),
		RegistrationsEnabled: service.RegistrationsEnabled(),
	})
}

func initEmailAuth(app *fiber.App) {
	app.Get("/auth/config", getAuthConfig)
	app.Post("/register", registrationsGate, emailAuthGate, postRegister)
	app.Post("/auth/email/resend", emailAuthGate, postResendVerification)
	app.Post("/auth/email/verify", emailAuthGate, postVerifyEmail)
	app.Post("/auth/password/reset", emailAuthGate, postResetRequest)
	app.Post("/auth/password/reset/confirm", emailAuthGate, postResetConfirm)
	app.Get("/auth/identities", emailAuthGate, middleware.Authorized(), getIdentities)
	app.Post("/auth/password", emailAuthGate, middleware.Authorized(), postSetPassword)
	app.Post("/auth/email/webhook", postMailWebhook)
}

func mailErrorResponse(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, service.ErrRegistrationsDisabled):
		return c.Status(http.StatusForbidden).
			JSON(fiber.Map{"error": "registrations are disabled"})
	case errors.Is(err, service.ErrInvalidEmail),
		errors.Is(err, service.ErrInvalidPassword):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request"})
	case errors.Is(err, service.ErrMailNotConfigured):
		middleware.Log(c).Error().Str("class", "mail_not_configured").
			Msg("authentication mail is not configured")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "mail is not configured"})
	default:
		middleware.Log(c).Error().Str("class", "mail_request").Msg("authentication mail request failed")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "request failed"})
	}
}

func postRegister(c *fiber.Ctx) error {
	var req dto.PostRegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	if err := service.Register(req.Email, req.Password, req.Language, c.IP()); err != nil {
		return mailErrorResponse(c, err)
	}
	return c.JSON(dto.PostGenericMailResponse{Message: genericMailMessage})
}

func postResendVerification(c *fiber.Ctx) error {
	var req dto.PostResendVerificationRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	if err := service.ResendVerification(req.Email, c.IP()); err != nil {
		return mailErrorResponse(c, err)
	}
	return c.JSON(dto.PostGenericMailResponse{Message: genericMailMessage})
}

func postVerifyEmail(c *fiber.Ctx) error {
	var req dto.PostVerifyEmailRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	status, err := service.VerifyEmail(req.Token)
	if err != nil {
		if errors.Is(err, service.ErrInvalidToken) {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid or expired link"})
		}
		middleware.Log(c).Error().Str("class", "verify_email").Msg("email verification failed")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "request failed"})
	}
	return c.JSON(dto.PostVerifyEmailResponse{Status: status})
}

func postResetRequest(c *fiber.Ctx) error {
	var req dto.PostResetRequestRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	if err := service.RequestPasswordReset(req.Email, c.IP()); err != nil {
		return mailErrorResponse(c, err)
	}
	return c.JSON(dto.PostGenericMailResponse{Message: genericMailMessage})
}

func postResetConfirm(c *fiber.Ctx) error {
	var req dto.PostResetConfirmRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	if err := service.ConfirmPasswordReset(req.Token, req.Password); err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidToken):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid or expired link"})
		case errors.Is(err, service.ErrInvalidPassword):
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request"})
		default:
			middleware.Log(c).Error().Str("class", "reset_confirm").Msg("password reset failed")
			return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "request failed"})
		}
	}
	return c.JSON(dto.PostGenericMailResponse{Message: "password updated"})
}

func getIdentities(c *fiber.Ctx) error {
	identities, err := service.ListIdentities(c.Locals("userID").(uuid.UUID))
	if err != nil {
		middleware.Log(c).Error().Str("class", "list_identities").Msg("identity listing failed")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "request failed"})
	}
	result := make([]dto.IdentityInfo, 0, len(identities))
	for _, identity := range identities {
		result = append(result, dto.IdentityInfo{
			Provider:  identity.Provider,
			Verified:  identity.Verified,
			CreatedAt: identity.CreatedAt,
		})
	}
	return c.JSON(dto.GetIdentitiesResponse{Identities: result})
}

func postSetPassword(c *fiber.Ctx) error {
	var req dto.PostSetPasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	authTime, _ := c.Locals("authTime").(time.Time)
	err := service.SetPassword(
		c.Locals("userID").(uuid.UUID), authTime,
		req.CurrentPassword, req.NewPassword, req.RefreshToken)
	switch {
	case err == nil:
		return c.JSON(dto.PostGenericMailResponse{Message: "password updated"})
	case errors.Is(err, service.ErrInvalidPassword):
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request"})
	case errors.Is(err, service.ErrInvalidCredentials):
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid credentials"})
	case errors.Is(err, service.ErrFreshSignInRequired):
		return c.Status(http.StatusForbidden).JSON(fiber.Map{"error": "fresh sign-in required"})
	case errors.Is(err, service.ErrAccountConflict):
		return c.Status(http.StatusConflict).JSON(fiber.Map{"error": "account conflict"})
	default:
		middleware.Log(c).Error().Str("class", "set_password").Msg("password set failed")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "request failed"})
	}
}

// postMailWebhook records hard bounces and spam complaints as
// suppressions. The provider signature guards the endpoint.
func postMailWebhook(c *fiber.Ctx) error {
	cfg, err := mail.FromEnv()
	if err != nil {
		middleware.Log(c).Error().Str("class", "mail_not_configured").
			Msg("mail webhook received without configuration")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "mail is not configured"})
	}
	provider, err := mail.NewProvider(cfg)
	if err != nil {
		middleware.Log(c).Error().Str("class", "mail_not_configured").
			Msg("mail webhook received without a provider")
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "mail is not configured"})
	}
	body := c.Body()
	if err := provider.VerifyWebhook(c.GetReqHeaders(), body); err != nil {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid signature"})
	}
	event, err := provider.ParseWebhookEvent(body)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid event"})
	}

	reason := ""
	switch event.Type {
	case "email.complained":
		reason = "complaint"
	case "email.bounced":
		if event.BounceType == "Permanent" {
			reason = "hard_bounce"
		}
	}
	if reason != "" {
		for _, recipient := range event.Recipients {
			if err := service.SuppressAddress(recipient, reason); err != nil {
				middleware.Log(c).Error().Str("class", "mail_suppression").
					Msg("suppression write failed")
				return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "request failed"})
			}
		}
	}
	return c.JSON(fiber.Map{"message": "ok"})
}
