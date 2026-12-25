package model

import (
	"time"

	"github.com/google/uuid"
)

// PendingRegistration holds a registration that waits for mail
// verification. No user row exists before verification.
type PendingRegistration struct {
	ID           uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"-"`
	Email        string    `gorm:"uniqueIndex;not null" json:"-"`
	PasswordHash string    `gorm:"not null" json:"-"`
	Language     string    `gorm:"not null;default:'en'" json:"-"`
	ExpiresAt    time.Time `gorm:"not null;index" json:"-"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// EmailToken is a single-use verification or reset token. Only
// the hash of the token is stored.
type EmailToken struct {
	ID         uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"-"`
	Purpose    string     `gorm:"not null;index:idx_email_token_address_purpose" json:"-"`
	TokenHash  string     `gorm:"uniqueIndex;not null" json:"-"`
	AddressKey string     `gorm:"not null;index:idx_email_token_address_purpose" json:"-"`
	PendingID  *uuid.UUID `gorm:"type:uuid;index" json:"-"`
	UserID     *uuid.UUID `gorm:"type:uuid;index" json:"-"`
	ExpiresAt  time.Time  `gorm:"not null;index" json:"-"`
	ConsumedAt *time.Time `json:"-"`

	CreatedAt time.Time `json:"-"`
}

// EmailSendLedger records actual authentication mail sends for
// the anti-abuse caps. It stores a keyed address hash only.
type EmailSendLedger struct {
	ID         uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"-"`
	AddressKey string    `gorm:"not null;index:idx_email_send_address_time" json:"-"`
	Purpose    string    `gorm:"not null" json:"-"`
	ClientIP   string    `gorm:"not null;index:idx_email_send_ip_time" json:"-"`
	CreatedAt  time.Time `gorm:"index:idx_email_send_address_time;index:idx_email_send_ip_time;index" json:"-"`
}

// EmailSuppression blocks authentication mail to an address after
// a hard bounce or a spam complaint.
type EmailSuppression struct {
	ID         uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"-"`
	AddressKey string    `gorm:"uniqueIndex;not null" json:"-"`
	Reason     string    `gorm:"not null" json:"-"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// AuthAttempt records one password login attempt for the
// per-IP-and-address cap. It stores a keyed address hash only.
type AuthAttempt struct {
	ID         uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"-"`
	AddressKey string    `gorm:"not null;index:idx_auth_attempt_pair_time" json:"-"`
	ClientIP   string    `gorm:"not null;index:idx_auth_attempt_pair_time" json:"-"`
	CreatedAt  time.Time `gorm:"index:idx_auth_attempt_pair_time;index" json:"-"`
}
