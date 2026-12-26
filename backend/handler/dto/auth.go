package dto

import "time"

// GetAuthConfigResponse represents GET /auth/config. The
// derived mail state tells the app whether the email surface
// exists on this instance, and the registrations state tells
// it whether new accounts may register; old clients never
// call it and keep Google only.
type GetAuthConfigResponse struct {
	EmailAuthEnabled     bool `json:"email_auth_enabled"`
	RegistrationsEnabled bool `json:"registrations_enabled"`
}

// PostRegisterRequest represents the request for POST /register
type PostRegisterRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Language string `json:"language"`
}

// PostGenericMailResponse is the identical answer for every
// mail-sending request, whatever the address state.
type PostGenericMailResponse struct {
	Message string `json:"message"`
}

// PostResendVerificationRequest represents POST /auth/email/resend
type PostResendVerificationRequest struct {
	Email string `json:"email"`
}

// PostVerifyEmailRequest represents POST /auth/email/verify
type PostVerifyEmailRequest struct {
	Token string `json:"token"`
}

// PostVerifyEmailResponse represents the verification outcome
type PostVerifyEmailResponse struct {
	Status string `json:"status"`
}

// PostResetRequestRequest represents POST /auth/password/reset
type PostResetRequestRequest struct {
	Email string `json:"email"`
}

// PostResetConfirmRequest represents POST /auth/password/reset/confirm
type PostResetConfirmRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// IdentityInfo is one linked sign-in method
type IdentityInfo struct {
	Provider  string    `json:"provider"`
	Verified  bool      `json:"verified"`
	CreatedAt time.Time `json:"created_at"`
}

// GetIdentitiesResponse represents GET /auth/identities
type GetIdentitiesResponse struct {
	Identities []IdentityInfo `json:"identities"`
}

// PostSetPasswordRequest represents POST /auth/password
type PostSetPasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
	RefreshToken    string `json:"refresh_token"`
}

// PostLinkGoogleRequest represents POST /auth/google/link
type PostLinkGoogleRequest struct {
	IDToken          string `json:"id_token"`
	ConfirmDifferent bool   `json:"confirm_different"`
}

// PostLinkGoogleResponse represents the linking outcome. The
// Google email rides along only when confirmation is required,
// so the interface can name the address the user just proved.
type PostLinkGoogleResponse struct {
	Status      string `json:"status"`
	GoogleEmail string `json:"google_email,omitempty"`
}
