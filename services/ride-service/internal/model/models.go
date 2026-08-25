package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type RideStatus string

const (
	RideStatusRequested     RideStatus = "requested"
	RideStatusMatched       RideStatus = "matched"
	RideStatusAccepted      RideStatus = "accepted"
	RideStatusArrived       RideStatus = "arrived"
	RideStatusStarted       RideStatus = "started"
	RideStatusCompleted     RideStatus = "completed"
	RideStatusCancelled     RideStatus = "cancelled"
	RideStatusDisputed      RideStatus = "disputed"
)

type CancellationReason string

const (
	CancellationReasonCustomerChangedMind   CancellationReason = "customer_changed_mind"
	CancellationReasonDriverTookTooLong     CancellationReason = "driver_took_too_long"
	CancellationReasonDriverCancelled       CancellationReason = "driver_cancelled"
	CancellationReasonNoDriversAvailable    CancellationReason = "no_drivers_available"
	CancellationReasonSystemError           CancellationReason = "system_error"
	CancellationReasonSafety                CancellationReason = "safety"
)

type Ride struct {
	ID              uuid.UUID        `db:"id" json:"id"`
	CustomerID      uuid.UUID        `db:"customer_id" json:"customer_id"`
	DriverID        *uuid.UUID       `db:"driver_id" json:"driver_id,omitempty"`
	Status          RideStatus       `db:"status" json:"status"`
	PickupLat       float64          `db:"pickup_lat" json:"pickup_lat"`
	PickupLng       float64          `db:"pickup_lng" json:"pickup_lng"`
	PickupAddress   string           `db:"pickup_address" json:"pickup_address"`
	DropoffLat      float64          `db:"dropoff_lat" json:"dropoff_lat"`
	DropoffLng      float64          `db:"dropoff_lng" json:"dropoff_lng"`
	DropoffAddress  string           `db:"dropoff_address" json:"dropoff_address"`
	FareAmount      int64            `db:"fare_amount" json:"fare_amount"` // cents
	FareCurrency    string           `db:"fare_currency" json:"fare_currency"`
	DistanceMeters  *int64           `db:"distance_meters" json:"distance_meters,omitempty"`
	DurationSeconds *int64           `db:"duration_seconds" json:"duration_seconds,omitempty"`
	RequestedAt     time.Time        `db:"requested_at" json:"requested_at"`
	MatchedAt       *time.Time       `db:"matched_at" json:"matched_at,omitempty"`
	AcceptedAt      *time.Time       `db:"accepted_at" json:"accepted_at,omitempty"`
	ArrivedAt       *time.Time       `db:"arrived_at" json:"arrived_at,omitempty"`
	StartedAt       *time.Time       `db:"started_at" json:"started_at,omitempty"`
	CompletedAt     *time.Time       `db:"completed_at" json:"completed_at,omitempty"`
	CancelledAt     *time.Time       `db:"cancelled_at" json:"cancelled_at,omitempty"`
	CancellationReason *CancellationReason `db:"cancellation_reason" json:"cancellation_reason,omitempty"`
	CancelledBy     string           `db:"cancelled_by" json:"cancelled_by,omitempty"`
	PaymentMethodID *string          `db:"payment_method_id" json:"payment_method_id,omitempty"`
	PaymentStatus   string           `db:"payment_status" json:"payment_status"`
	Rating          *RideRating      `db:"-" json:"rating,omitempty"`
	CreatedAt       time.Time        `db:"created_at" json:"created_at"`
	UpdatedAt       time.Time        `db:"updated_at" json:"updated_at"`
}

type RideRating struct {
	RideID           uuid.UUID `db:"ride_id" json:"ride_id"`
	DriverRating     int       `db:"driver_rating" json:"driver_rating"`       // 1-5
	CustomerRating   int       `db:"customer_rating" json:"customer_rating"`   // 1-5
	DriverFeedback   string    `db:"driver_feedback" json:"driver_feedback"`
	CustomerFeedback string    `db:"customer_feedback" json:"customer_feedback"`
	RatedAt          time.Time `db:"rated_at" json:"rated_at"`
}

type RideEvent struct {
	ID            uuid.UUID      `db:"id" json:"id"`
	RideID        uuid.UUID      `db:"ride_id" json:"ride_id"`
	EventType     string         `db:"event_type" json:"event_type"`
	EventData     pgtype.JSONB   `db:"event_data" json:"event_data"`
	Sequence      int            `db:"sequence" json:"sequence"`
	CreatedAt     time.Time      `db:"created_at" json:"created_at"`
}

type RideLocationUpdate struct {
	RideID      uuid.UUID `json:"ride_id"`
	DriverID    uuid.UUID `json:"driver_id"`
	Latitude    float64   `json:"latitude"`
	Longitude   float64   `json:"longitude"`
	Heading     float64   `json:"heading"`
	Speed       float64   `json:"speed"`
	Timestamp   time.Time `json:"timestamp"`
}

type RideFare struct {
	BaseAmount      int64  `json:"base_amount"`
	DistanceAmount  int64  `json:"distance_amount"`
	TimeAmount      int64  `json:"time_amount"`
	SurgeMultiplier int64  `json:"surge_multiplier"` // 100 = 1.0x
	DiscountAmount  int64  `json:"discount_amount"`
	TotalAmount     int64  `json:"total_amount"`
	Currency        string `json:"currency"`
}

type MatchingRequest struct {
	RideID           uuid.UUID `json:"ride_id"`
	PickupLat        float64   `json:"pickup_lat"`
	PickupLng        float64   `json:"pickup_lng"`
	DropoffLat       float64   `json:"dropoff_lat"`
	DropoffLng       float64   `json:"dropoff_lng"`
	VehicleType      string    `json:"vehicle_type"`
	SearchRadiusKm   float64   `json:"search_radius_km"`
	MaxDrivers       int       `json:"max_drivers"`
	ResponseTimeout  int       `json:"response_timeout_sec"`
}

type MatchingResult struct {
	DriverID     uuid.UUID `json:"driver_id"`
	DistanceMeters float64 `json:"distance_meters"`
	ETASeconds   int       `json:"eta_seconds"`
}

// Saga state for ride lifecycle
type SagaState string

const (
	SagaStatePending       SagaState = "pending"
	SagaStateInProgress    SagaState = "in_progress"
	SagaStateCompleted     SagaState = "completed"
	SagaStateCompensating  SagaState = "compensating"
	SagaStateFailed        SagaState = "failed"
)

type SagaStep string

const (
	SagaStepMatchDriver    SagaStep = "match_driver"
	SagaStepNotifyDriver   SagaStep = "notify_driver"
	SagaStepDriverResponse SagaStep = "driver_response"
	SagaStepStartTrip      SagaStep = "start_trip"
	SagaStepCompleteTrip   SagaStep = "complete_trip"
	SagaStepProcessPayment SagaStep = "process_payment"
	SagaStepSendNotification SagaStep = "send_notification"
)

type RideSaga struct {
	ID              uuid.UUID       `db:"id" json:"id"`
	RideID          uuid.UUID       `db:"ride_id" json:"ride_id"`
	CurrentStep     SagaStep        `db:"current_step" json:"current_step"`
	State           SagaState       `db:"state" json:"state"`
	StepData        pgtype.JSONB    `db:"step_data" json:"step_data"`
	CompensationData pgtype.JSONB   `db:"compensation_data" json:"compensation_data"`
	RetryCount      int             `db:"retry_count" json:"retry_count"`
	StartedAt       time.Time       `db:"started_at" json:"started_at"`
	CompletedAt     *time.Time      `db:"completed_at" json:"completed_at,omitempty"`
	CreatedAt       time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt       time.Time       `db:"updated_at" json:"updated_at"`
)