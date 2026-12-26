package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/mail"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/token"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var (
	ErrInvalidEmail             = errors.New("invalid email")
	ErrInvalidToken             = errors.New("invalid or expired link")
	ErrMailNotConfigured        = mail.ErrNotConfigured
	ErrGoogleEmailUnverified    = errors.New("google email not verified")
	ErrAccountConflict          = errors.New("account conflict")
	ErrLinkConflict             = errors.New("identity linked to another account")
	ErrLinkConfirmationRequired = errors.New("link confirmation required")
	ErrFreshSignInRequired      = errors.New("fresh sign-in required")
)

const (
	verifyTokenLifetime  = 24 * time.Hour
	resetTokenLifetime   = 60 * time.Minute
	pendingLifetime      = 7 * 24 * time.Hour
	mailCooldown         = 15 * time.Minute
	mailPerAddressDay    = 3
	mailPerIPHour        = 5
	mailPerIPDay         = 20
	mailGlobalDay        = 100
	loginAttemptsPerPair = 10
	loginAttemptWindow   = 15 * time.Minute
	freshSignInWindow    = 15 * time.Minute
)

// mailProviderOverride lets tests capture mail through a fake
// generic provider.
var mailProviderOverride mail.Provider

// nowFunc lets tests move time.
var nowFunc = time.Now

var (
	lastGlobalCapLog time.Time
	globalCapLogMu   sync.Mutex
)

// NormalizeEmail trims and lowercases an address. No other
// rewriting applies.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validEmail(email string) bool {
	if len(email) == 0 || len(email) > 254 || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	local, domain, found := strings.Cut(email, "@")
	if !found || local == "" || len(local) > 64 || strings.Contains(domain, "@") {
		return false
	}
	if strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return false
	}
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if label == "" || len(label) > 63 ||
			strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	tld := labels[len(labels)-1]
	if len(tld) < 2 {
		return false
	}
	for _, r := range tld {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

// addressKey is the keyed hash of a normalized address for the
// ledger, token, suppression, and attempt tables.
func addressKey(email string) string {
	key := strings.TrimSpace(os.Getenv("MAIL_HASH_KEY"))
	if key == "" {
		key = os.Getenv("JWT_SECRET")
	}
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(email))
	return hex.EncodeToString(mac.Sum(nil))
}

func lockTx(tx *gorm.DB, key string) {
	if tx.Dialector.Name() == "postgres" {
		_ = tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", key).Error
	}
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate key")
}

// findUserByEmail resolves a normalized address against stored
// rows, case-insensitively. Stored duplicates that differ only
// by case fail closed as ambiguous.
func findUserByEmail(db *gorm.DB, email string) (user model.User, found bool, ambiguous bool, err error) {
	var users []model.User
	if err := db.Where("lower(email) = ?", email).Limit(2).Find(&users).Error; err != nil {
		return user, false, false, err
	}
	switch len(users) {
	case 0:
		return user, false, false, nil
	case 1:
		return users[0], true, false, nil
	default:
		return user, false, true, nil
	}
}

func mailConfig() (mail.Config, error) {
	cfg, err := mail.FromEnv()
	if err != nil {
		log.Error().Str("class", "mail_not_configured").Msg("authentication mail configuration invalid")
		return cfg, ErrMailNotConfigured
	}
	return cfg, nil
}

type sendRequest struct {
	purpose  mail.Purpose
	email    string
	language string
	clientIP string
	pending  *model.PendingRegistration
	userID   *uuid.UUID
}

// dispatchMail reserves a send under every cap, runs mutate
// inside the reservation transaction, then calls the provider.
// It reports whether mail actually left. Every refusal is
// silent to the caller, which answers generically.
func dispatchMail(cfg mail.Config, req sendRequest, mutate func(tx *gorm.DB) error) (bool, error) {
	now := nowFunc()
	key := addressKey(req.email)
	var tokenRow model.EmailToken
	var ledgerRow model.EmailSendLedger
	var rawToken string
	reserved := false

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		lockTx(tx, "mail-address:"+key)
		lockTx(tx, "mail-global")

		// Opportunistic expiry cleanup keeps the tables bounded.
		_ = tx.Where("created_at < ?", now.Add(-30*24*time.Hour)).Delete(&model.EmailSendLedger{}).Error
		_ = tx.Where("expires_at < ? AND consumed_at IS NULL", now).Delete(&model.EmailToken{}).Error

		var suppressed int64
		if err := tx.Model(&model.EmailSuppression{}).
			Where("address_key = ?", key).Count(&suppressed).Error; err != nil {
			return err
		}
		if suppressed > 0 {
			return nil
		}

		var addressDay, ipHour, ipDay, globalDay int64
		dayAgo := now.Add(-24 * time.Hour)
		if err := tx.Model(&model.EmailSendLedger{}).
			Where("address_key = ? AND created_at > ?", key, dayAgo).
			Count(&addressDay).Error; err != nil {
			return err
		}
		if addressDay >= mailPerAddressDay {
			return nil
		}
		var lastSend model.EmailSendLedger
		err := tx.Where("address_key = ?", key).
			Order("created_at DESC").First(&lastSend).Error
		if err == nil && now.Sub(lastSend.CreatedAt) < mailCooldown {
			return nil
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := tx.Model(&model.EmailSendLedger{}).
			Where("client_ip = ? AND created_at > ?", req.clientIP, now.Add(-time.Hour)).
			Count(&ipHour).Error; err != nil {
			return err
		}
		if ipHour >= mailPerIPHour {
			return nil
		}
		if err := tx.Model(&model.EmailSendLedger{}).
			Where("client_ip = ? AND created_at > ?", req.clientIP, dayAgo).
			Count(&ipDay).Error; err != nil {
			return err
		}
		if ipDay >= mailPerIPDay {
			return nil
		}
		if err := tx.Model(&model.EmailSendLedger{}).
			Where("created_at > ?", dayAgo).Count(&globalDay).Error; err != nil {
			return err
		}
		if globalDay >= mailGlobalDay {
			globalCapLogMu.Lock()
			if now.Sub(lastGlobalCapLog) >= time.Hour {
				lastGlobalCapLog = now
				log.Error().Str("class", "mail_global_cap").Msg("authentication mail global cap reached")
			}
			globalCapLogMu.Unlock()
			return nil
		}

		if mutate != nil {
			if err := mutate(tx); err != nil {
				return err
			}
		}

		// One live link per address and purpose: the new token
		// invalidates every earlier one.
		if err := tx.Model(&model.EmailToken{}).
			Where("address_key = ? AND purpose = ? AND consumed_at IS NULL", key, string(req.purpose)).
			Update("consumed_at", now).Error; err != nil {
			return err
		}

		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return err
		}
		rawToken = base64.RawURLEncoding.EncodeToString(raw)
		sum := sha256.Sum256([]byte(rawToken))
		lifetime := verifyTokenLifetime
		if req.purpose == mail.PurposeReset {
			lifetime = resetTokenLifetime
		}
		tokenRow = model.EmailToken{
			Purpose:    string(req.purpose),
			TokenHash:  hex.EncodeToString(sum[:]),
			AddressKey: key,
			UserID:     req.userID,
			ExpiresAt:  now.Add(lifetime),
			CreatedAt:  now,
		}
		if req.pending != nil {
			tokenRow.PendingID = &req.pending.ID
		}
		if err := tx.Create(&tokenRow).Error; err != nil {
			return err
		}
		ledgerRow = model.EmailSendLedger{
			AddressKey: key,
			Purpose:    string(req.purpose),
			ClientIP:   req.clientIP,
			CreatedAt:  now,
		}
		if err := tx.Create(&ledgerRow).Error; err != nil {
			return err
		}
		reserved = true
		return nil
	})
	if err != nil {
		return false, err
	}
	if !reserved {
		return false, nil
	}

	path := "/auth/verify"
	if req.purpose == mail.PurposeReset {
		path = "/auth/reset"
	}
	link := cfg.FrontendURL + path + "#token=" + rawToken
	provider := mailProviderOverride
	if provider == nil {
		// The configuration was validated before dispatch, so
		// selection cannot fail here; an error would still take
		// the provider-error path below, never a fake send.
		provider, _ = mail.NewProvider(cfg)
	}
	var sendErr error
	if provider == nil {
		sendErr = ErrMailNotConfigured
	} else {
		sendErr = provider.Send(context.Background(), mail.Message{
			To:             req.email,
			Purpose:        req.purpose,
			Language:       req.language,
			Link:           link,
			IdempotencyKey: "vigor-" + string(req.purpose) + "-" + tokenRow.ID.String(),
		})
	}
	if sendErr != nil {
		// No ledger send stands for a provider error, and the
		// token dies with the failed mail.
		log.Error().Str("class", "mail_provider_error").
			Str("purpose", string(req.purpose)).Msg("authentication mail send failed")
		_ = database.DB.Delete(&model.EmailSendLedger{}, "id = ?", ledgerRow.ID).Error
		_ = database.DB.Model(&model.EmailToken{}).
			Where("id = ?", tokenRow.ID).Update("consumed_at", nowFunc()).Error
		return false, nil
	}
	return true, nil
}

// Register starts a pending registration and sends the
// verification mail. The answer is generic for every address
// state; only invalid input and missing mail configuration
// return an error. Closed registrations refuse before any
// validation or lookup, so the refusal separates no address
// state and sends no mail.
func Register(email, password, language, clientIP string) error {
	if !RegistrationsEnabled() {
		return ErrRegistrationsDisabled
	}
	email = NormalizeEmail(email)
	if !validEmail(email) {
		return ErrInvalidEmail
	}
	if err := validatePassword(email, password); err != nil {
		return err
	}
	// Hash before any lookup, so timing does not separate a new
	// address from a registered one.
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	if mail.KillSwitchFromEnv() {
		return nil
	}
	cfg, err := mailConfig()
	if err != nil {
		return err
	}
	now := nowFunc()
	_ = database.DB.Where("email = ? AND expires_at < ?", email, now).
		Delete(&model.PendingRegistration{}).Error

	_, found, ambiguous, err := findUserByEmail(database.DB, email)
	if err != nil {
		return err
	}
	if ambiguous {
		log.Error().Str("class", "mixed_case_duplicate").Msg("registration refused for ambiguous address")
		return nil
	}
	if found {
		// A verified account, or a legacy unverified one: no
		// mail, no pending row. A planted registration never
		// arms a password on an existing account.
		return nil
	}

	pending := model.PendingRegistration{
		Email:        email,
		PasswordHash: hash,
		Language:     mail.NormalizeLanguage(language),
		ExpiresAt:    now.Add(pendingLifetime),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	// Resolve the pending row first so the token can reference
	// it; the reservation transaction re-checks every cap before
	// the row is written or replaced.
	var existing model.PendingRegistration
	err = database.DB.Where("email = ?", email).First(&existing).Error
	if err == nil {
		pending.ID = existing.ID
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	_, err = dispatchMail(cfg, sendRequest{
		purpose:  mail.PurposeVerify,
		email:    email,
		language: pending.Language,
		clientIP: clientIP,
		pending:  &pending,
	}, func(tx *gorm.DB) error {
		if pending.ID != uuid.Nil {
			// Duplicate registration past the cooldown replaces
			// the password and extends the pending row.
			return tx.Model(&model.PendingRegistration{}).
				Where("id = ?", pending.ID).
				Updates(map[string]any{
					"password_hash": hash,
					"language":      pending.Language,
					"expires_at":    pending.ExpiresAt,
				}).Error
		}
		if err := tx.Create(&pending).Error; err != nil {
			if isUniqueViolation(err) {
				// A parallel registration won. Its mail stands;
				// this request answers generically.
				return errPendingRace
			}
			return err
		}
		return nil
	})
	if errors.Is(err, errPendingRace) {
		return nil
	}
	return err
}

var errPendingRace = errors.New("pending registration race")

// ResendVerification sends a fresh verification mail for a
// pending registration, under the same caps.
func ResendVerification(email, clientIP string) error {
	email = NormalizeEmail(email)
	if !validEmail(email) {
		return ErrInvalidEmail
	}
	if mail.KillSwitchFromEnv() {
		return nil
	}
	cfg, err := mailConfig()
	if err != nil {
		return err
	}
	var pending model.PendingRegistration
	err = database.DB.Where("email = ? AND expires_at > ?", email, nowFunc()).
		First(&pending).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = dispatchMail(cfg, sendRequest{
		purpose:  mail.PurposeVerify,
		email:    email,
		language: pending.Language,
		clientIP: clientIP,
		pending:  &pending,
	}, nil)
	return err
}

var profileLanguageByCode = map[string]string{
	"en": "english", "it": "italiano", "es": "español",
	"fr": "français", "de": "deutsch", "pt": "português",
	"ru": "русский", "zh": "中文", "ja": "日本語", "ko": "한국어",
}

// VerifyEmail consumes a verification token. The status is
// "verified" for a fresh account and "already_registered" when
// the address gained an account while the registration waited.
func VerifyEmail(rawToken string) (string, error) {
	sum := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(sum[:])
	now := nowFunc()
	status := "verified"

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.EmailToken{}).
			Where("token_hash = ? AND purpose = ? AND consumed_at IS NULL AND expires_at > ?",
				tokenHash, string(mail.PurposeVerify), now).
			Update("consumed_at", now)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrInvalidToken
		}
		var tokenRow model.EmailToken
		if err := tx.Where("token_hash = ?", tokenHash).First(&tokenRow).Error; err != nil {
			return err
		}
		if tokenRow.PendingID == nil {
			return ErrInvalidToken
		}
		var pending model.PendingRegistration
		err := tx.Where("id = ? AND expires_at > ?", *tokenRow.PendingID, now).
			First(&pending).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}

		_, found, ambiguous, err := findUserByEmail(tx, pending.Email)
		if err != nil {
			return err
		}
		if found || ambiguous {
			// The address gained an account meanwhile. The
			// planted password never lands on it.
			status = "already_registered"
			return tx.Delete(&model.PendingRegistration{}, "id = ?", pending.ID).Error
		}

		verifiedAt := now
		user := model.User{
			Email:           pending.Email,
			EmailVerifiedAt: &verifiedAt,
			Profile: model.Profile{
				Language: profileLanguageByCode[mail.NormalizeLanguage(pending.Language)],
				Data:     datatypes.JSON([]byte("{}")),
			},
		}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		identity := model.Identity{
			UserID:          user.ID,
			Provider:        "local",
			PasswordHash:    pending.PasswordHash,
			EmailVerifiedAt: &verifiedAt,
		}
		if err := tx.Create(&identity).Error; err != nil {
			return err
		}
		return tx.Delete(&model.PendingRegistration{}, "id = ?", pending.ID).Error
	})
	if err != nil {
		if isUniqueViolation(err) {
			// A parallel sign-in created the account first.
			_ = database.DB.Model(&model.EmailToken{}).
				Where("token_hash = ? AND consumed_at IS NULL", tokenHash).
				Update("consumed_at", now).Error
			return "already_registered", nil
		}
		return "", err
	}
	return status, nil
}

// RequestPasswordReset sends a reset mail to a verified account
// with a password. Every other address sends nothing and the
// answer stays generic.
func RequestPasswordReset(email, clientIP string) error {
	email = NormalizeEmail(email)
	if !validEmail(email) {
		return ErrInvalidEmail
	}
	if mail.KillSwitchFromEnv() {
		return nil
	}
	cfg, err := mailConfig()
	if err != nil {
		return err
	}
	user, found, ambiguous, err := findUserByEmail(database.DB, email)
	if err != nil {
		return err
	}
	if !found || ambiguous || user.EmailVerifiedAt == nil {
		return nil
	}
	var identity model.Identity
	err = database.DB.Where("user_id = ? AND provider = ?", user.ID, "local").
		First(&identity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	language := "en"
	var profile model.Profile
	if err := database.DB.Where("user_id = ?", user.ID).First(&profile).Error; err == nil {
		language = mail.NormalizeLanguage(profile.Language)
	}
	_, err = dispatchMail(cfg, sendRequest{
		purpose:  mail.PurposeReset,
		email:    NormalizeEmail(user.Email),
		language: language,
		clientIP: clientIP,
		userID:   &user.ID,
	}, nil)
	return err
}

// ConfirmPasswordReset consumes a reset token, sets the new
// password, and revokes every refresh token of the user.
func ConfirmPasswordReset(rawToken, password string) error {
	sum := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(sum[:])
	now := nowFunc()

	var tokenRow model.EmailToken
	err := database.DB.Where(
		"token_hash = ? AND purpose = ? AND consumed_at IS NULL AND expires_at > ?",
		tokenHash, string(mail.PurposeReset), now).First(&tokenRow).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrInvalidToken
	}
	if err != nil {
		return err
	}
	if tokenRow.UserID == nil {
		return ErrInvalidToken
	}
	var user model.User
	if err := database.DB.First(&user, "id = ?", *tokenRow.UserID).Error; err != nil {
		return ErrInvalidToken
	}
	if err := validatePassword(NormalizeEmail(user.Email), password); err != nil {
		return err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.EmailToken{}).
			Where("token_hash = ? AND purpose = ? AND consumed_at IS NULL AND expires_at > ?",
				tokenHash, string(mail.PurposeReset), now).
			Update("consumed_at", now)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrInvalidToken
		}
		if err := tx.Model(&model.Identity{}).
			Where("user_id = ? AND provider = ?", user.ID, "local").
			Update("password_hash", hash).Error; err != nil {
			return err
		}
		return token.RevokeAllRefreshTokens(tx, user.ID, "")
	})
}

// Login authenticates a verified user with email and password.
// Every failure returns the same error after one hash
// comparison, and attempts cap per IP and address pair.
func Login(email, password, clientIP string) (accessToken, refreshToken string, err error) {
	email = NormalizeEmail(email)
	now := nowFunc()
	key := addressKey(email)

	_ = database.DB.Where("created_at < ?", now.Add(-24*time.Hour)).
		Delete(&model.AuthAttempt{}).Error
	var attempts int64
	if err := database.DB.Model(&model.AuthAttempt{}).
		Where("address_key = ? AND client_ip = ? AND created_at > ?",
			key, clientIP, now.Add(-loginAttemptWindow)).
		Count(&attempts).Error; err != nil {
		return "", "", err
	}
	if attempts >= loginAttemptsPerPair {
		dummyPasswordCompare(password)
		return "", "", ErrInvalidCredentials
	}
	_ = database.DB.Create(&model.AuthAttempt{
		AddressKey: key,
		ClientIP:   clientIP,
		CreatedAt:  now,
	}).Error

	if !validEmail(email) {
		dummyPasswordCompare(password)
		return "", "", ErrInvalidCredentials
	}
	user, found, ambiguous, err := findUserByEmail(database.DB, email)
	if err != nil {
		return "", "", err
	}
	if !found || ambiguous || user.EmailVerifiedAt == nil {
		dummyPasswordCompare(password)
		return "", "", ErrInvalidCredentials
	}
	var identity model.Identity
	err = database.DB.Where("user_id = ? AND provider = ?", user.ID, "local").
		First(&identity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		dummyPasswordCompare(password)
		return "", "", ErrInvalidCredentials
	}
	if err != nil {
		return "", "", err
	}
	ok, legacy := verifyPassword(identity.PasswordHash, password)
	if !ok {
		return "", "", ErrInvalidCredentials
	}
	if legacy {
		if hash, err := hashPassword(password); err == nil {
			_ = database.DB.Model(&model.Identity{}).
				Where("id = ?", identity.ID).
				Update("password_hash", hash).Error
		}
	}
	return token.GenerateTokens(database.DB, user.ID)
}

// IdentityInfo is one linked sign-in method, safe to list.
type IdentityInfo struct {
	Provider  string
	Verified  bool
	CreatedAt time.Time
}

// ListIdentities returns the linked identities of a user. It
// never carries a password hash or a provider subject.
func ListIdentities(userID uuid.UUID) ([]IdentityInfo, error) {
	var identities []model.Identity
	if err := database.DB.Where("user_id = ?", userID).
		Order("created_at ASC").Find(&identities).Error; err != nil {
		return nil, err
	}
	result := make([]IdentityInfo, 0, len(identities))
	for _, identity := range identities {
		result = append(result, IdentityInfo{
			Provider:  identity.Provider,
			Verified:  identity.EmailVerifiedAt != nil,
			CreatedAt: identity.CreatedAt,
		})
	}
	return result, nil
}

// SetPassword sets a first password or changes the current one
// from an authenticated session. A first password needs a fresh
// sign-in. A change needs the current password and revokes
// every other refresh token.
func SetPassword(userID uuid.UUID, authTime time.Time, currentPassword, newPassword, keepRefreshToken string) error {
	var user model.User
	if err := database.DB.First(&user, "id = ?", userID).Error; err != nil {
		return ErrInvalidCredentials
	}
	if err := validatePassword(NormalizeEmail(user.Email), newPassword); err != nil {
		return err
	}
	var identity model.Identity
	err := database.DB.Where("user_id = ? AND provider = ?", userID, "local").
		First(&identity).Error
	hasPassword := err == nil
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	if hasPassword {
		if ok, _ := verifyPassword(identity.PasswordHash, currentPassword); !ok {
			return ErrInvalidCredentials
		}
	} else if authTime.IsZero() || nowFunc().Sub(authTime) > freshSignInWindow {
		return ErrFreshSignInRequired
	}

	hash, err := hashPassword(newPassword)
	if err != nil {
		return err
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		if hasPassword {
			if err := tx.Model(&model.Identity{}).
				Where("id = ?", identity.ID).
				Update("password_hash", hash).Error; err != nil {
				return err
			}
		} else {
			created := model.Identity{
				UserID:          userID,
				Provider:        "local",
				PasswordHash:    hash,
				EmailVerifiedAt: user.EmailVerifiedAt,
			}
			if err := tx.Create(&created).Error; err != nil {
				if isUniqueViolation(err) {
					return ErrAccountConflict
				}
				return err
			}
		}
		return token.RevokeAllRefreshTokens(tx, userID, keepRefreshToken)
	})
}

// SuppressAddress records a hard bounce or complaint for an
// address. The local gate stops the next send attempt.
func SuppressAddress(email, reason string) error {
	email = NormalizeEmail(email)
	if !validEmail(email) {
		return nil
	}
	key := addressKey(email)
	var existing model.EmailSuppression
	err := database.DB.Where("address_key = ?", key).First(&existing).Error
	if err == nil {
		return database.DB.Model(&model.EmailSuppression{}).
			Where("id = ?", existing.ID).Update("reason", reason).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	err = database.DB.Create(&model.EmailSuppression{
		AddressKey: key,
		Reason:     reason,
	}).Error
	if isUniqueViolation(err) {
		return nil
	}
	return err
}
