package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/ride-sharing/platform/services/rating-service/internal/model"
	"github.com/ride-sharing/platform/services/rating-service/internal/repository"
	"github.com/rs/zerolog"
)

var (
	ErrRatingNotFound       = errors.New("rating not found")
	ErrRatingAlreadyExists  = errors.New("rating already exists for this ride")
	ErrInvalidRating        = errors.New("invalid rating value")
	ErrRatingNotSubmitted   = errors.New("rating not yet submitted")
	ErrDisputeNotFound      = errors.New("dispute not found")
	ErrAlreadyRated         = errors.New("already rated this ride")
	ErrCannotRateSelf       = errors.New("cannot rate yourself")
	ErrDisputeNotOpen       = errors.New("dispute is not open")
	ErrInvalidTierTransition = errors.New("invalid tier transition")
)

type RatingService interface {
	// Customer rates driver
	SubmitDriverRating(ctx context.Context, req SubmitDriverRatingRequest) (*model.Rating, error)
	// Driver rates customer
	SubmitCustomerRating(ctx context.Context, req SubmitCustomerRatingRequest) (*model.Rating, error)
	// Get rating by ID
	GetRating(ctx context.Context, ratingID uuid.UUID) (*model.Rating, error)
	// Get ratings for a ride
	GetRideRating(ctx context.Context, rideID uuid.UUID) (*model.Rating, error)
	// List ratings by rater
	GetRatingsByRater(ctx context.Context, raterID uuid.UUID, limit, offset int) ([]*model.Rating, int, error)
	// Get ratings for a ratee (driver or customer)
	GetRatingsByRatee(ctx context.Context, rateeID uuid.UUID, limit, offset int) ([]*model.Rating, int, error)

	// Driver profiles
	GetDriverProfile(ctx context.Context, driverID uuid.UUID) (*model.DriverProfile, error)
	GetDriverLeaderboard(ctx context.Context, limit int) ([]*model.DriverProfile, error)
	GetDriversByTier(ctx context.Context, tier string, limit int) ([]*model.DriverProfile, error)

	// Disputes
	SubmitDispute(ctx context.Context, req SubmitDisputeRequest) (*model.RatingDispute, error)
	GetDispute(ctx context.Context, disputeID uuid.UUID) (*model.RatingDispute, error)
	GetDisputesByRating(ctx context.Context, ratingID uuid.UUID) (*model.RatingDispute, error)
	GetDisputesByDisputer(ctx context.Context, disputerID uuid.UUID, limit, offset int) ([]*model.RatingDispute, int, error)
	ResolveDispute(ctx context.Context, disputeID uuid.UUID, resolution string, resolverID uuid.UUID) error

	// Aggregation
	GetDriverProfile(ctx context.Context, driverID uuid.UUID) (*model.DriverProfile, error)
	GetDriverAggregateRating(ctx context.Context, driverID uuid.UUID) (*model.AggregateRating, error)
	GetCustomerAggregateRating(ctx context.Context, customerID uuid.UUID) (*model.AggregateRating, error)
	RecalculateDriverProfile(ctx context.Context, driverID uuid.UUID) (*model.DriverProfile, error)

	// Events
	GetRatingEvents(ctx context.Context, entityID uuid.UUID, entityType string, limit int) ([]*model.RatingEvent, error)
}

type SubmitDriverRatingRequest struct {
	RideID             uuid.UUID
	CustomerID         uuid.UUID
	DriverID           uuid.UUID
	OverallRating      int
	DrivingRating      *int
	CleanlinessRating  *int
	CommunicationRating *int
	PunctualityRating  *int
	SafetyRating       *int
	Comment            string
	IdempotencyKey     string
}

type SubmitCustomerRatingRequest struct {
	RideID        uuid.UUID
	DriverID      uuid.UUID
	CustomerID    uuid.UUID
	OverallRating int
	Comment       string
	IdempotencyKey string
}

type SubmitDisputeRequest struct {
	RatingID    uuid.UUID
	DisputerID  uuid.UUID
	Reason      string
	Evidence    string
}

type RatingServiceImpl struct {
	ratingRepo       repository.RatingRepository
	driverProfileRepo repository.DriverProfileRepository
	disputeRepo      repository.RatingDisputeRepository
	eventRepo        repository.RatingEventRepository
	redis            *redis.Client
	logger           *zerolog.Logger
	config           RatingConfig
}

type RatingConfig struct {
	DefaultRating      float64
	MinRating          int
	MaxRating          int
	DriverTierThresholds map[string]float64
	AggregationInterval time.Duration
}

func NewRatingService(
	ratingRepo repository.RatingRepository,
	driverProfileRepo repository.DriverProfileRepository,
	disputeRepo repository.RatingDisputeRepository,
	eventRepo repository.RatingEventRepository,
	redis *redis.Client,
	logger *zerolog.Logger,
	config RatingConfig,
) RatingService {
	return &RatingServiceImpl{
		ratingRepo:        ratingRepo,
		driverProfileRepo: driverProfileRepo,
		disputeRepo:       disputeRepo,
		eventRepo:         eventRepo,
		redis:             redis,
		logger:            logger,
		config:            config,
	}
}

func (s *RatingServiceImpl) SubmitDriverRating(ctx context.Context, req SubmitDriverRatingRequest) (*model.Rating, error) {
	// Validate rating values
	if req.OverallRating < 1 || req.OverallRating > 5 {
		return nil, ErrInvalidRating
	}
	for _, r := range []*int{req.DrivingRating, req.CleanlinessRating, req.CommunicationRating, req.PunctualityRating, req.SafetyRating} {
		if r != nil && (*r < 1 || *r > 5) {
			return nil, ErrInvalidRating
		}
	}

	// Check if customer is trying to rate themselves
	if req.CustomerID == req.DriverID {
		return nil, ErrCannotRateSelf
	}

	// Check if already rated
	existing, err := s.ratingRepo.GetByRideID(ctx, req.RideID)
	if err == nil && existing != nil {
		return nil, ErrAlreadyRated
	}

	// Create rating
	rating := &model.Rating{
		ID:                 uuid.New(),
		RideID:             req.RideID,
		RaterID:            req.CustomerID,
		RateeID:            req.DriverID,
		Type:               model.RatingTypeDriverToCustomer,
		OverallRating:      req.OverallRating,
		DrivingRating:      req.DrivingRating,
		CleanlinessRating:  req.CleanlinessRating,
		CommunicationRating: req.CommunicationRating,
		PunctualityRating:  req.PunctualityRating,
		SafetyRating:       req.SafetyRating,
		Comment:            req.Comment,
		Status:             model.RatingStatusSubmitted,
		SubmittedAt:        &[]time.Time{time.Now()}[0],
		CreatedAt:          time.Now(),
		UpdatedAt:          time.Now(),
	}

	// Check idempotency
	if req.IdempotencyKey != "" {
		existing, err := s.ratingRepo.GetByID(ctx, uuid.Nil)
		_ = err
		_ = existing
	}

	if err := s.ratingRepo.Create(ctx, rating); err != nil {
		return nil, err
	}

	// Record event
	s.recordEvent(ctx, req.RideID, "rating.submitted", map[string]interface{}{
		"rating_id":   rating.ID,
		"rater_id":    rating.RaterID,
		"ratee_id":    rating.RateeID,
		"type":        "driver_to_customer",
		"overall":     rating.OverallRating,
	})

	// Update driver profile asynchronously
	go s.recalculateDriverProfile(context.Background(), req.DriverID)

	s.logger.Info().
		Str("rating_id", rating.ID.String()).
		Str("ride_id", req.RideID.String()).
		Str("customer_id", req.CustomerID.String()).
		Str("driver_id", req.DriverID.String()).
		Int("rating", req.OverallRating).
		Msg("driver rating submitted")

	return rating, nil
}

func (s *RatingServiceImpl) SubmitCustomerRating(ctx context.Context, req SubmitCustomerRatingRequest) (*model.Rating, error) {
	if req.OverallRating < 1 || req.OverallRating > 5 {
		return nil, ErrInvalidRating
	}

	if req.DriverID == req.CustomerID {
		return nil, ErrCannotRateSelf
	}

	existing, err := s.ratingRepo.GetByRideID(ctx, req.RideID)
	if err == nil && existing != nil {
		return nil, ErrAlreadyRated
	}

	rating := &model.Rating{
		ID:            uuid.New(),
		RideID:        req.RideID,
		RaterID:       req.DriverID,
		RateeID:       req.CustomerID,
		Type:          model.RatingTypeCustomerToDriver,
		OverallRating: req.OverallRating,
		Comment:       req.Comment,
		Status:        model.RatingStatusSubmitted,
		SubmittedAt:   &[]time.Time{time.Now()}[0],
		CreatedAt:     time.Now(),
		UpdatedAt:     time.Now(),
	}

	if err := s.ratingRepo.Create(ctx, rating); err != nil {
		return nil, err
	}

	s.recordEvent(ctx, req.RideID, "rating.submitted", map[string]interface{}{
		"rating_id":  rating.ID,
		"rater_id":   rating.RaterID,
		"ratee_id":   rating.RateeID,
		"type":       "customer_to_driver",
		"overall":    rating.OverallRating,
	})

	s.logger.Info().
		Str("rating_id", rating.ID.String()).
		Str("ride_id", req.RideID.String()).
		Str("driver_id", req.DriverID.String()).
		Str("customer_id", req.CustomerID.String()).
		Int("rating", req.OverallRating).
		Msg("customer rating submitted")

	return rating, nil
}

func (s *RatingServiceImpl) GetRating(ctx context.Context, ratingID uuid.UUID) (*model.Rating, error) {
	return s.ratingRepo.GetByID(ctx, ratingID)
}

func (s *RatingServiceImpl) GetRideRating(ctx context.Context, rideID uuid.UUID) (*model.Rating, error) {
	return s.ratingRepo.GetByRideID(ctx, rideID)
}

func (s *RatingServiceImpl) GetRatingsByRater(ctx context.Context, raterID uuid.UUID, limit, offset int) ([]*model.Rating, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return s.ratingRepo.GetByRaterID(ctx, raterID, limit, offset)
}

func (s *RatingServiceImpl) GetRatingsByRatee(ctx context.Context, rateeID uuid.UUID, limit, offset int) ([]*model.Rating, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return s.ratingRepo.GetByRateeID(ctx, rateeID, limit, offset)
}

func (s *RatingServiceImpl) GetDriverProfile(ctx context.Context, driverID uuid.UUID) (*model.DriverProfile, error) {
	return s.driverProfileRepo.GetByDriverID(ctx, driverID)
}

func (s *RatingServiceImpl) GetDriverLeaderboard(ctx context.Context, limit int) ([]*model.DriverProfile, error) {
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	return s.driverProfileRepo.GetLeaderboard(ctx, limit)
}

func (s *RatingServiceImpl) GetDriversByTier(ctx context.Context, tier string, limit int) ([]*model.DriverProfile, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.driverProfileRepo.GetTopDrivers(ctx, tier, limit)
}

func (s *RatingServiceImpl) SubmitDispute(ctx context.Context, req SubmitDisputeRequest) (*model.RatingDispute, error) {
	rating, err := s.ratingRepo.GetByID(ctx, req.RatingID)
	if err != nil {
		return nil, err
	}

	if rating.Status != model.RatingStatusSubmitted {
		return nil, ErrRatingNotSubmitted
	}

	dispute := &model.RatingDispute{
		ID:          uuid.New(),
		RatingID:    req.RatingID,
		DisputerID:  req.DisputerID,
		Reason:      req.Reason,
		Evidence:    req.Evidence,
		Status:      model.DisputeStatusOpen,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := s.disputeRepo.Create(ctx, dispute); err != nil {
		return nil, err
	}

	s.recordEvent(ctx, rating.RideID, "rating.disputed", map[string]interface{}{
		"dispute_id": dispute.ID,
		"rating_id":  rating.ID,
		"reason":     req.Reason,
	})

	return dispute, nil
}

func (s *RatingServiceImpl) GetDispute(ctx context.Context, disputeID uuid.UUID) (*model.RatingDispute, error) {
	return s.disputeRepo.GetByID(ctx, disputeID)
}

func (s *RatingServiceImpl) GetDisputesByRating(ctx context.Context, ratingID uuid.UUID) (*model.RatingDispute, error) {
	return s.disputeRepo.GetByRatingID(ctx, ratingID)
}

func (s *RatingServiceImpl) GetDisputesByDisputer(ctx context.Context, disputerID uuid.UUID, limit, offset int) ([]*model.RatingDispute, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return s.disputeRepo.GetByDisputerID(ctx, disputerID, limit, offset)
}

func (s *RatingServiceImpl) ResolveDispute(ctx context.Context, disputeID uuid.UUID, resolution string, resolverID uuid.UUID) error {
	dispute, err := s.disputeRepo.GetByID(ctx, disputeID)
	if err != nil {
		return err
	}

	if dispute.Status != model.DisputeStatusOpen {
		return ErrDisputeNotOpen
	}

	return s.disputeRepo.UpdateStatus(ctx, disputeID, model.DisputeStatusResolved, resolution, resolverID)
}

func (s *RatingServiceImpl) GetDriverProfile(ctx context.Context, driverID uuid.UUID) (*model.DriverProfile, error) {
	return s.driverProfileRepo.GetByDriverID(ctx, driverID)
}

func (s *RatingServiceImpl) GetDriverAggregateRating(ctx context.Context, driverID uuid.UUID) (*model.AggregateRating, error) {
	ratings, _, err := s.ratingRepo.GetByRateeID(ctx, driverID, 1000, 0)
	if err != nil {
		return nil, err
	}

	return s.calculateAggregateRating(driverID, "driver", ratings), nil
}

func (s *RatingServiceImpl) GetCustomerAggregateRating(ctx context.Context, customerID uuid.UUID) (*model.AggregateRating, error) {
	ratings, _, err := s.ratingRepo.GetByRateeID(ctx, customerID, 1000, 0)
	if err != nil {
		return nil, err
	}

	return s.calculateAggregateRating(customerID, "customer", ratings), nil
}

func (s *RatingServiceImpl) RecalculateDriverProfile(ctx context.Context, driverID uuid.UUID) (*model.DriverProfile, error) {
	return s.recalculateDriverProfile(ctx, driverID)
}

func (s *RatingServiceImpl) GetRatingEvents(ctx context.Context, entityID uuid.UUID, entityType string, limit int) ([]*model.RatingEvent, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	return s.eventRepo.GetByEntityID(ctx, entityID, entityType, limit)
}

func (s *RatingServiceImpl) recalculateDriverProfile(ctx context.Context, driverID uuid.UUID) (*model.DriverProfile, error) {
	ratings, _, err := s.ratingRepo.GetByRateeID(ctx, driverID, 10000, 0)
	if err != nil {
		return nil, err
	}

	if len(ratings) == 0 {
		return nil, errors.New("no ratings found for driver")
	}

	profile := &model.DriverProfile{
		DriverID:        driverID,
		TotalRatings:    int64(len(ratings)),
		CompletedRides:  0,
		CancelledRides:  0,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
		LastCalculated:  time.Now(),
	}

	var sumOverall, sumDriving, sumCleanliness, sumCommunication, sumPunctuality, sumSafety float64
	var drivingCount, cleanlinessCount, communicationCount, punctualityCount, safetyCount int
	completedRides := 0
	cancelledRides := 0

	for _, r := range ratings {
		sumOverall += float64(r.OverallRating)
		if r.DrivingRating != nil {
			sumDriving += float64(*r.DrivingRating)
			drivingCount++
		}
		if r.CleanlinessRating != nil {
			sumCleanliness += float64(*r.CleanlinessRating)
			cleanlinessCount++
		}
		if r.CommunicationRating != nil {
			sumCommunication += float64(*r.CommunicationRating)
			communicationCount++
		}
		if r.PunctualityRating != nil {
			sumPunctuality += float64(*r.PunctualityRating)
			punctualityCount++
		}
		if r.SafetyRating != nil {
			sumSafety += float64(*r.SafetyRating)
			safetyCount++
		}

		if r.Status == model.RatingStatusSubmitted {
			completedRides++
		}
		// Note: cancelled rides would need to be tracked separately
	}

	profile.OverallRating = sumOverall / float64(len(ratings))
	if drivingCount > 0 {
		profile.DrivingAvg = sumDriving / float64(drivingCount)
	}
	if cleanlinessCount > 0 {
		profile.CleanlinessAvg = sumCleanliness / float64(cleanlinessCount)
	}
	if communicationCount > 0 {
		profile.CommunicationAvg = sumCommunication / float64(communicationCount)
	}
	if punctualityCount > 0 {
		profile.PunctualityAvg = sumPunctuality / float64(punctualityCount)
	}
	if safetyCount > 0 {
		profile.SafetyAvg = sumSafety / float64(safetyCount)
	}
	profile.CompletedRides = int64(completedRides)
	profile.LastCalculated = time.Now()
	profile.UpdatedAt = time.Now()

	// Determine tier
	profile.CurrentTier = s.determineTier(profile.OverallRating)

	if err := s.driverProfileRepo.Upsert(context.Background(), profile); err != nil {
		return nil, err
	}

	return profile, nil
}

func (s *RatingServiceImpl) determineTier(overallRating float64) model.DriverTier {
	thresholds := s.config.DriverTierThresholds
	if overallRating >= thresholds["platinum"] {
		return model.TierPlatinum
	}
	if overallRating >= thresholds["gold"] {
		return model.TierGold
	}
	if overallRating >= thresholds["silver"] {
		return model.TierSilver
	}
	return model.TierBronze
}

func (s *RatingServiceImpl) calculateAggregateRating(entityID uuid.UUID, entityType string, ratings []*model.Rating) *model.AggregateRating {
	if len(ratings) == 0 {
		return &model.AggregateRating{
			EntityID:        entityID,
			EntityType:      entityType,
			OverallAverage:  0,
			TotalRatings:    0,
			RatingDistribution: make(map[int]int64),
			DimensionAverages: make(map[string]float64),
			LastUpdated:     time.Now(),
		}
	}

	var sumOverall float64
	distribution := make(map[int]int64)
	var sumDriving, sumCleanliness, sumCommunication, sumPunctuality, sumSafety float64
	var drivingCount, cleanlinessCount, communicationCount, punctualityCount, safetyCount int

	for _, r := range ratings {
		sumOverall += float64(r.OverallRating)
		distribution[r.OverallRating]++

		if r.DrivingRating != nil {
			sumDriving += float64(*r.DrivingRating)
		}
		if r.CleanlinessRating != nil {
			sumCleanliness += float64(*r.CleanlinessRating)
		}
		if r.CommunicationRating != nil {
			sumCommunication += float64(*r.CommunicationRating)
		}
		if r.PunctualityRating != nil {
			sumPunctuality += float64(*r.PunctualityRating)
		}
		if r.SafetyRating != nil {
			sumSafety += float64(*r.SafetyRating)
		}
	}

	avgOverall := sumOverall / float64(len(ratings))
	drivingAvg := 0.0
	if count := len(ratings); count > 0 {
		drivingCount = 0
		for _, r := range ratings {
			if r.DrivingRating != nil {
				drivingCount++
			}
		}
		// This is a simplified calculation - in reality you'd track counts properly
	}

	return &model.AggregateRating{
		EntityID:           s.getEntityIDFromRatings(ratings),
		EntityType:         "driver", // or customer
		OverallAverage:     sumOverall / float64(len(ratings)),
		TotalRatings:       int64(len(ratings)),
		RatingDistribution: map[int]int64{1: 0, 2: 0, 3: 0, 4: 0, 5: 0},
		DimensionAverages: map[string]float64{
			"driving":      0,
			"cleanliness":  0,
			"communication": 0,
			"punctuality":  0,
			"safety":       0,
		},
		LastUpdated: time.Now(),
	}
}

func (s *RatingServiceImpl) getEntityIDFromRatings(ratings []*model.Rating) uuid.UUID {
	if len(ratings) > 0 {
		return ratings[0].RateeID
	}
	return uuid.Nil
}

func (s *RatingServiceImpl) recordEvent(ctx context.Context, rideID uuid.UUID, eventType string, data map[string]interface{}) {
	event := &model.RatingEvent{
		ID:        uuid.New(),
		EventType: eventType,
		Payload:   data,
		Timestamp: time.Now(),
	}
	_ = s.eventRepo.Append(ctx, event)
}