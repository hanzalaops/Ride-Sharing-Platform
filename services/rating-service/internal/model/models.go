package model

import (
	"time"

	"github.com/google/uuid"
)

type RatingType string

const (
	RatingTypeDriverToCustomer RatingType = "driver_to_customer"
	RatingTypeCustomerToDriver RatingType = "customer_to_driver"
)

type RatingStatus string

const (
	RatingStatusPending  RatingStatus = "pending"
	RatingStatusSubmitted RatingStatus = "submitted"
	RatingStatusDisputed  RatingStatus = "disputed"
	RatingStatusResolved  RatingStatus = "resolved"
)

type RatingDimension string

const (
	DimensionOverall      RatingDimension = "overall"
	DimensionDriving      RatingDimension = "driving"
	DimensionCleanliness  RatingDimension = "cleanliness"
	DimensionCommunication RatingDimension = "communication"
	DimensionPunctuality  RatingDimension = "punctuality"
	DimensionSafety       RatingDimension = "safety"
)

type Rating struct {
	ID              uuid.UUID       `db:"id" json:"id"`
	RideID          uuid.UUID       `db:"ride_id" json:"ride_id"`
	RaterID         uuid.UUID       `db:"rater_id" json:"rater_id"`
	RateeID         uuid.UUID       `db:"ratee_id" json:"ratee_id"`
	Type            RatingType      `db:"type" json:"type"`
	OverallRating   int             `db:"overall_rating" json:"overall_rating"`
	DrivingRating   *int            `db:"driving_rating" json:"driving_rating,omitempty"`
	CleanlinessRating *int          `db:"cleanliness_rating" json:"cleanliness_rating,omitempty"`
	CommunicationRating *int        `db:"communication_rating" json:"communication_rating,omitempty"`
	PunctualityRating *int          `db:"punctuality_rating" json:"punctuality_rating,omitempty"`
	SafetyRating    *int            `db:"safety_rating" json:"safety_rating,omitempty"`
	Comment         string          `db:"comment" json:"comment"`
	Status          RatingStatus    `db:"status" json:"status"`
	SubmittedAt     *time.Time      `db:"submitted_at" json:"submitted_at,omitempty"`
	CreatedAt       time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt       time.Time       `db:"updated_at" json:"updated_at"`
}

type AggregateRating struct {
	EntityID        uuid.UUID          `json:"entity_id"`
	EntityType      string             `json:"entity_type"` // "driver" or "customer"
	OverallAverage  float64            `json:"overall_average"`
	TotalRatings    int64              `json:"total_ratings"`
	RatingDistribution map[int]int64   `json:"rating_distribution"` // 1-5 stars
	DimensionAverages map[string]float64 `json:"dimension_averages"`
	LastUpdated     time.Time          `json:"last_updated"`
}

type DriverTier string

const (
	TierBronze   DriverTier = "bronze"
	TierSilver   DriverTier = "silver"
	TierGold     DriverTier = "gold"
	TierPlatinum DriverTier = "platinum"
)

type DriverProfile struct {
	DriverID        uuid.UUID    `db:"driver_id" json:"driver_id"`
	CurrentTier     DriverTier   `db:"current_tier" json:"current_tier"`
	OverallRating   float64      `db:"overall_rating" json:"overall_rating"`
	TotalRatings    int64        `db:"total_ratings" json:"total_ratings"`
	DrivingAvg      float64      `db:"driving_avg" json:"driving_avg"`
	CleanlinessAvg  float64      `db:"cleanliness_avg" json:"cleanliness_avg"`
	CommunicationAvg float64     `db:"communication_avg" json:"communication_avg"`
	PunctualityAvg  float64      `db:"punctuality_avg" json:"punctuality_avg"`
	SafetyAvg       float64      `db:"safety_avg" json:"safety_avg"`
	CompletedRides  int64        `db:"completed_rides" json:"completed_rides"`
	CancelledRides  int64        `db:"cancelled_rides" json:"cancelled_rides"`
	LastCalculated  time.Time    `db:"last_calculated" json:"last_calculated"`
	CreatedAt       time.Time    `db:"created_at" json:"created_at"`
	UpdatedAt       time.Time    `db:"updated_at" json:"updated_at"`
}

type RatingDispute struct {
	ID          uuid.UUID     `db:"id" json:"id"`
	RatingID    uuid.UUID     `db:"rating_id" json:"rating_id"`
	DisputerID  uuid.UUID     `db:"disputer_id" json:"disputer_id"`
	Reason      string        `db:"reason" json:"reason"`
	Evidence    string        `db:"evidence" json:"evidence"`
	Status      DisputeStatus `db:"status" json:"status"`
	Resolution  string        `db:"resolution" json:"resolution"`
	ResolvedBy  *uuid.UUID    `db:"resolved_by" json:"resolved_by,omitempty"`
	ResolvedAt  *time.Time    `db:"resolved_at" json:"resolved_at,omitempty"`
	CreatedAt   time.Time     `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time     `db:"updated_at" json:"updated_at"`
}

type DisputeStatus string

const (
	DisputeStatusOpen      DisputeStatus = "open"
	DisputeStatusReview    DisputeStatus = "under_review"
	DisputeStatusResolved  DisputeStatus = "resolved"
	DisputeStatusRejected  DisputeStatus = "rejected"
)

type RatingEvent struct {
	EventID    string                 `json:"event_id"`
	EventType  string                 `json:"event_type"`
	Timestamp  time.Time              `json:"timestamp"`
	Payload    map[string]interface{} `json:"payload"`
}

const (
	EventRatingSubmitted    = "rating.submitted"
	EventRatingDisputed     = "rating.disputed"
	EventRatingResolved     = "rating.resolved"
	EventDriverTierChanged  = "driver.tier_changed"
)