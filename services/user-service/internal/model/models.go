package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type Customer struct {
	ID        uuid.UUID `db:"id" json:"id"`
	UserID    uuid.UUID `db:"user_id" json:"user_id"`
	FirstName string    `db:"first_name" json:"first_name"`
	LastName  string    `db:"last_name" json:"last_name"`
	Phone     *string   `db:"phone" json:"phone,omitempty"`
	AvatarURL *string   `db:"avatar_url" json:"avatar_url,omitempty"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

type DriverProfile struct {
	ID                uuid.UUID `db:"id" json:"id"`
	UserID            uuid.UUID `db:"user_id" json:"user_id"`
	LicenseNumber     string    `db:"license_number" json:"license_number"`
	LicenseExpiry     string    `db:"license_expiry" json:"license_expiry"`
	VehicleID         *string   `db:"vehicle_id" json:"vehicle_id,omitempty"`
	VehicleType       *string   `db:"vehicle_type" json:"vehicle_type,omitempty"`
	VehiclePlate      *string   `db:"vehicle_plate" json:"vehicle_plate,omitempty"`
	VehicleColor      *string   `db:"vehicle_color" json:"vehicle_color,omitempty"`
	VehicleYear       *int32    `db:"vehicle_year" json:"vehicle_year,omitempty"`
	VerificationStatus string   `db:"verification_status" json:"verification_status"`
	CreatedAt         time.Time `db:"created_at" json:"created_at"`
	UpdatedAt         time.Time `db:"updated_at" json:"updated_at"`
}

const (
	VerificationPending  = "pending"
	VerificationApproved = "approved"
	VerificationRejected = "rejected"
	VerificationExpired  = "expired"
)

type CustomerPreferences struct {
	UserID              uuid.UUID      `db:"user_id" json:"user_id"`
	PreferredVehicle    *string        `db:"preferred_vehicle" json:"preferred_vehicle,omitempty"`
	NotificationEnabled bool           `db:"notification_enabled" json:"notification_enabled"`
	Language            string         `db:"language" json:"language"`
	Currency            string         `db:"currency" json:"currency"`
	Metadata            pgtype.JSONB   `db:"metadata" json:"metadata"`
	CreatedAt           time.Time      `db:"created_at" json:"created_at"`
	UpdatedAt           time.Time      `db:"updated_at" json:"updated_at"`
}