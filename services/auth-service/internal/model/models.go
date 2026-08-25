package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type User struct {
	ID           uuid.UUID      `db:"id" json:"id"`
	Email        string         `db:"email" json:"email"`
	Phone        *string        `db:"phone" json:"phone,omitempty"`
	PasswordHash string         `db:"password_hash" json:"-"`
	Role         string         `db:"role" json:"role"`
	EmailVerified bool          `db:"email_verified" json:"email_verified"`
	PhoneVerified  bool         `db:"phone_verified" json:"phone_verified"`
	IsActive     bool           `db:"is_active" json:"is_active"`
	LastLoginAt  *time.Time     `db:"last_login_at" json:"last_login_at,omitempty"`
	CreatedAt    time.Time      `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time      `db:"updated_at" json:"updated_at"`
	DeletedAt    *time.Time     `db:"deleted_at" json:"deleted_at,omitempty"`
}

type RefreshToken struct {
	ID        uuid.UUID `db:"id" json:"id"`
	UserID    uuid.UUID `db:"user_id" json:"user_id"`
	TokenHash string    `db:"token_hash" json:"-"`
	UserAgent *string   `db:"user_agent" json:"user_agent,omitempty"`
	IPAddress *string   `db:"ip_address" json:"ip_address,omitempty"`
	ExpiresAt time.Time `db:"expires_at" json:"expires_at"`
	RevokedAt *time.Time `db:"revoked_at" json:"revoked_at,omitempty"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

type APIKey struct {
	ID        uuid.UUID      `db:"id" json:"id"`
	Name      string         `db:"name" json:"name"`
	KeyHash   string         `db:"key_hash" json:"-"`
	KeyPrefix string         `db:"key_prefix" json:"key_prefix"`
	ServiceName string       `db:"service_name" json:"service_name"`
	Scopes    pgtype.TextArray `db:"scopes" json:"scopes"`
	ExpiresAt *time.Time     `db:"expires_at" json:"expires_at,omitempty"`
	LastUsedAt *time.Time    `db:"last_used_at" json:"last_used_at,omitempty"`
	CreatedAt time.Time      `db:"created_at" json:"created_at"`
	RevokedAt *time.Time     `db:"revoked_at" json:"revoked_at,omitempty"`
}

type OryIdentity struct {
	ID            uuid.UUID      `db:"id" json:"id"`
	Traits        pgtype.JSONB   `db:"traits" json:"traits"`
	SchemaID      string         `db:"schema_id" json:"schema_id"`
	State         string         `db:"state" json:"state"`
	StateChangedAt *time.Time    `db:"state_changed_at" json:"state_changed_at,omitempty"`
	CreatedAt     time.Time      `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time      `db:"updated_at" json:"updated_at"`
}

const (
	RoleCustomer = "customer"
	RoleDriver   = "driver"
	RoleAdmin    = "admin"
)