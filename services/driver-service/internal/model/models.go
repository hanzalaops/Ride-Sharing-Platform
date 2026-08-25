package model

import (
	"time"

	"github.com/google/uuid"
)

type DriverAvailability struct {
	DriverID     uuid.UUID `json:"driver_id"`
	Status       string    `json:"status"` // offline, online, on_trip
	VehicleID    string    `json:"vehicle_id"`
	VehicleType  string    `json:"vehicle_type"`
	CurrentRideID *uuid.UUID `json:"current_ride_id,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type DriverLocation struct {
	DriverID  uuid.UUID `json:"driver_id"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Heading   float64   `json:"heading"`    // degrees 0-360
	Speed     float64   `json:"speed"`      // km/h
	Accuracy  float64   `json:"accuracy"`   // meters
	Timestamp time.Time `json:"timestamp"`
}

type DriverStatus string

const (
	DriverStatusOffline  DriverStatus = "offline"
	DriverStatusOnline   DriverStatus = "online"
	DriverStatusOnTrip   DriverStatus = "on_trip"
)

type DriverShift struct {
	ID        uuid.UUID `json:"id"`
	DriverID  uuid.UUID `json:"driver_id"`
	StartedAt time.Time `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
	TotalOnlineSec int64 `json:"total_online_sec"`
	TotalRides int      `json:"total_rides"`
	TotalEarnings int64 `json:"total_earnings"` // in cents
}

type RideAssignment struct {
	ID           uuid.UUID `json:"id"`
	RideID       uuid.UUID `json:"ride_id"`
	DriverID     uuid.UUID `json:"driver_id"`
	Status       string    `json:"status"` // pending, accepted, rejected, expired, completed
	AssignedAt   time.Time `json:"assigned_at"`
	RespondedAt  *time.Time `json:"responded_at,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"`
}

const (
	AssignmentStatusPending   = "pending"
	AssignmentStatusAccepted  = "accepted"
	AssignmentStatusRejected  = "rejected"
	AssignmentStatusExpired   = "expired"
	AssignmentStatusCompleted = "completed"
)

type DriverEarnings struct {
	DriverID     uuid.UUID `json:"driver_id"`
	Date         string    `json:"date"` // YYYY-MM-DD
	RideCount    int       `json:"ride_count"`
	GrossAmount  int64     `json:"gross_amount"`   // in cents
	PlatformFee  int64     `json:"platform_fee"`   // in cents
	NetAmount    int64     `json:"net_amount"`     // in cents
	Currency     string    `json:"currency"`
}