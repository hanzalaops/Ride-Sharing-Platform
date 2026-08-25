package model

import (
	"time"

	"github.com/google/uuid"
)

type DriverLocation struct {
	DriverID  uuid.UUID `json:"driver_id"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Heading   float64   `json:"heading"`    // degrees 0-360
	Speed     float64   `json:"speed"`      // km/h
	Accuracy  float64   `json:"accuracy"`   // meters
	Timestamp time.Time `json:"timestamp"`
}

type LocationUpdate struct {
	DriverID  uuid.UUID `json:"driver_id"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Heading   float64   `json:"heading"`
	Speed     float64   `json:"speed"`
	Accuracy  float64   `json:"accuracy"`
	Timestamp time.Time `json:"timestamp"`
	RideID    *uuid.UUID `json:"ride_id,omitempty"`
}

type RideTracking struct {
	RideID        uuid.UUID `json:"ride_id"`
	DriverID      uuid.UUID `json:"driver_id"`
	DriverLat     float64   `json:"driver_lat"`
	DriverLng     float64   `json:"driver_lng"`
	DriverHeading float64   `json:"driver_heading"`
	DriverSpeed   float64   `json:"driver_speed"`
	ETASeconds    int       `json:"eta_seconds"`
	Status        string    `json:"status"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type LocationSubscription struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	UserType  string    `json:"user_type"` // customer, driver
	RideID    uuid.UUID `json:"ride_id"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Active    bool      `json:"active"`
}

type WebSocketMessage struct {
	Type    string      `json:"type"`
	Payload interface{} `json:"payload"`
}

type LocationBroadcast struct {
	DriverID  uuid.UUID `json:"driver_id"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Heading   float64   `json:"heading"`
	Speed     float64   `json:"speed"`
	Timestamp time.Time `json:"timestamp"`
}

type ConnectionStats struct {
	TotalConnections    int   `json:"total_connections"`
	DriverConnections   int   `json:"driver_connections"`
	CustomerConnections int   `json:"customer_connections"`
	MessagesPerSecond   int64 `json:"messages_per_second"`
	BroadcastLatencyMs  int64 `json:"broadcast_latency_ms"`
}