package service

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/ride-sharing/platform/services/ride-service/internal/model"
	"github.com/ride-sharing/platform/services/ride-service/internal/repository"
	"github.com/ride-sharing/platform/services/ride-service/internal/saga"
	"github.com/rs/zerolog"
)

var (
	ErrRideNotFound        = errors.New("ride not found")
	ErrInvalidStatus       = errors.New("invalid ride status")
	ErrNoDriversAvailable  = errors.New("no drivers available")
	ErrRideAlreadyActive   = errors.New("customer already has an active ride")
	ErrDriverNotAssigned   = errors.New("driver not assigned to this ride")
	ErrNotAuthorized       = errors.New("not authorized for this ride")
)

type RideService interface {
	RequestRide(ctx context.Context, req RequestRideRequest) (*model.Ride, error)
	GetRide(ctx context.Context, rideID, userID uuid.UUID, userType string) (*model.Ride, error)
	ListRides(ctx context.Context, userID uuid.UUID, userType string, status []model.RideStatus, limit, offset int) ([]*model.Ride, int, error)
	CancelRide(ctx context.Context, rideID, userID uuid.UUID, userType string, reason model.CancellationReason) error
	RateRide(ctx context.Context, rideID, userID uuid.UUID, userType string, rating int, feedback string) error

	// Driver actions
	AcceptRide(ctx context.Context, rideID, driverID uuid.UUID) error
	StartRide(ctx context.Context, rideID, driverID uuid.UUID, lat, lng float64) error
	CompleteRide(ctx context.Context, rideID, driverID uuid.UUID, lat, lng float64, distanceMeters, durationSeconds int64) error
	RejectRide(ctx context.Context, rideID, driverID uuid.UUID, reason string) error
	GetAssignedRides(ctx context.Context, driverID uuid.UUID, status []model.RideStatus) ([]*model.Ride, error)

	// Real-time
	StreamRideUpdates(ctx context.Context, rideID, userID uuid.UUID, userType string) (<-chan *model.RideLocationUpdate, error)

	// Admin
	GetRideStats(ctx context.Context, from, to time.Time) (*model.RideStats, error)
}

type RequestRideRequest struct {
	CustomerID      uuid.UUID
	PickupLat       float64
	PickupLng       float64
	PickupAddress   string
	DropoffLat      float64
	DropoffLng      float64
	DropoffAddress  string
	PaymentMethodID *string
	VehicleType     string
	IdempotencyKey  string
}

type rideService struct {
	rideRepo      repository.RideRepository
	eventRepo     repository.RideEventRepository
	sagaRepo      repository.RideSagaRepository
	matchingRepo  repository.RideMatchingRepository
	sagaOrch      saga.SagaOrchestrator
	redis         *redis.Client
	logger        *zerolog.Logger
	matchingCfg   MatchingConfig
}

type MatchingConfig struct {
	SearchRadiusKm     float64
	MaxDriversToNotify int
	ResponseTimeoutSec int
	BaseFare           int64
	PerKmRate          int64
	PerMinuteRate      int64
}

func NewRideService(
	rideRepo repository.RideRepository,
	eventRepo repository.RideEventRepository,
	sagaRepo repository.RideSagaRepository,
	matchingRepo repository.RideMatchingRepository,
	sagaOrch saga.SagaOrchestrator,
	redisClient *redis.Client,
	logger *zerolog.Logger,
	matchingCfg MatchingConfig,
) RideService {
	return &rideService{
		rideRepo:     rideRepo,
		eventRepo:    eventRepo,
		sagaRepo:     sagaRepo,
		matchingRepo: matchingRepo,
		sagaOrch:     sagaOrch,
		redis:        redisClient,
		logger:       logger,
		matchingCfg:  matchingCfg,
	}
}

func (s *rideService) RequestRide(ctx context.Context, req RequestRideRequest) (*model.Ride, error) {
	// Check idempotency
	if req.IdempotencyKey != "" {
		key := "ride:idempotency:" + req.IdempotencyKey
		existing, err := s.redis.Get(ctx, key).Result()
		if err == nil && existing != "" {
			// Return existing ride
			rideID, _ := uuid.Parse(existing)
			return s.rideRepo.GetByID(ctx, rideID)
		}
	}

	// Check if customer already has an active ride
	activeRides, _, err := s.rideRepo.GetByCustomerID(ctx, req.CustomerID, 1, 0)
	if err == nil && len(activeRides) > 0 {
		ride := activeRides[0]
		if ride.Status != model.RideStatusCompleted && ride.Status != model.RideStatusCancelled {
			return nil, ErrRideAlreadyActive
		}
	}

	// Calculate estimated fare
	fare := s.calculateFare(req.PickupLat, req.PickupLng, req.DropoffLat, req.DropoffLng)

	// Create ride
	ride := &model.Ride{
		ID:              uuid.New(),
		CustomerID:      req.CustomerID,
		Status:          model.RideStatusRequested,
		PickupLat:       req.PickupLat,
		PickupLng:       req.PickupLng,
		PickupAddress:   req.PickupAddress,
		DropoffLat:      req.DropoffLat,
		DropoffLng:      req.DropoffLng,
		DropoffAddress:  req.DropoffAddress,
		FareAmount:      fare.TotalAmount,
		FareCurrency:    fare.Currency,
		PaymentMethodID: req.PaymentMethodID,
		PaymentStatus:   "pending",
		RequestedAt:     time.Now(),
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	}

	if err := s.rideRepo.Create(ctx, ride); err != nil {
		s.logger.Error().Err(err).Msg("failed to create ride")
		return nil, err
	}

	// Store idempotency key
	if req.IdempotencyKey != "" {
		key := "ride:idempotency:" + req.IdempotencyKey
		s.redis.Set(ctx, key, ride.ID.String(), 24*time.Hour)
	}

	// Create matching request
	matchingReq := &model.MatchingRequest{
		RideID:          ride.ID,
		PickupLat:       req.PickupLat,
		PickupLng:       req.PickupLng,
		DropoffLat:      req.DropoffLat,
		DropoffLng:      req.DropoffLng,
		VehicleType:     req.VehicleType,
		SearchRadiusKm:  s.matchingCfg.SearchRadiusKm,
		MaxDrivers:      s.matchingCfg.MaxDriversToNotify,
		ResponseTimeout: s.matchingCfg.ResponseTimeoutSec,
	}

	if err := s.matchingRepo.CreateMatchingRequest(ctx, matchingReq); err != nil {
		s.logger.Error().Err(err).Msg("failed to create matching request")
	}

	// Start saga orchestration
	if err := s.sagaOrch.StartRideSaga(ctx, ride, matchingReq); err != nil {
		s.logger.Error().Err(err).Str("ride_id", ride.ID.String()).Msg("failed to start saga")
		// Don't fail the request - saga will handle compensation
	}

	s.logger.Info().
		Str("ride_id", ride.ID.String()).
		Str("customer_id", req.CustomerID.String()).
		Msg("ride requested")

	return ride, nil
}

func (s *rideService) GetRide(ctx context.Context, rideID, userID uuid.UUID, userType string) (*model.Ride, error) {
	ride, err := s.rideRepo.GetByID(ctx, rideID)
	if err != nil {
		return nil, err
	}

	// Authorization check
	if !s.canAccessRide(ride, userID, userType) {
		return nil, ErrNotAuthorized
	}

	return ride, nil
}

func (s *rideService) ListRides(ctx context.Context, userID uuid.UUID, userType string, statuses []model.RideStatus, limit, offset int) ([]*model.Ride, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	var rides []*model.Ride
	var total int
	var err error

	if userType == "driver" {
		rides, total, err = s.rideRepo.GetByDriverID(ctx, userID, limit, offset)
	} else {
		rides, total, err = s.rideRepo.GetByCustomerID(ctx, userID, limit, offset)
	}

	if err != nil {
		return nil, 0, err
	}

	// Filter by status if provided
	if len(statuses) > 0 {
		filtered := make([]*model.Ride, 0)
		for _, ride := range rides {
			for _, status := range statuses {
				if ride.Status == status {
					filtered = append(filtered, ride)
					break
				}
			}
		}
		rides = filtered
		total = len(rides)
	}

	return rides, total, nil
}

func (s *rideService) CancelRide(ctx context.Context, rideID, userID uuid.UUID, userType string, reason model.CancellationReason) error {
	ride, err := s.rideRepo.GetByID(ctx, rideID)
	if err != nil {
		return err
	}

	if !s.canAccessRide(ride, userID, userType) {
		return ErrNotAuthorized
	}

	// Check if ride can be cancelled
	if ride.Status == model.RideStatusCompleted || ride.Status == model.RideStatusCancelled {
		return ErrInvalidStatus
	}

	cancelledBy := userType
	return s.sagaOrch.HandleCancellation(ctx, rideID, reason, cancelledBy)
}

func (s *rideService) RateRide(ctx context.Context, rideID, userID uuid.UUID, userType string, rating int, feedback string) error {
	if rating < 1 || rating > 5 {
		return errors.New("rating must be between 1 and 5")
	}

	ride, err := s.rideRepo.GetByID(ctx, rideID)
	if err != nil {
		return err
	}

	if ride.Status != model.RideStatusCompleted {
		return ErrInvalidStatus
	}

	if !s.canAccessRide(ride, userID, userType) {
		return ErrNotAuthorized
	}

	rideRating := &model.RideRating{
		RideID:     rideID,
		RatedAt:    time.Now(),
	}

	if userType == "customer" {
		rideRating.DriverRating = rating
		rideRating.DriverFeedback = feedback
	} else {
		rideRating.CustomerRating = rating
		rideRating.CustomerFeedback = feedback
	}

	return s.rideRepo.SetRating(ctx, rideID, rideRating)
}

func (s *rideService) AcceptRide(ctx context.Context, rideID, driverID uuid.UUID) error {
	ride, err := s.rideRepo.GetByID(ctx, rideID)
	if err != nil {
		return err
	}

	if ride.DriverID == nil || *ride.DriverID != driverID {
		return ErrDriverNotAssigned
	}

	if ride.Status != model.RideStatusMatched {
		return ErrInvalidStatus
	}

	return s.sagaOrch.HandleDriverResponse(ctx, rideID, driverID, true)
}

func (s *rideService) StartRide(ctx context.Context, rideID, driverID uuid.UUID, lat, lng float64) error {
	ride, err := s.rideRepo.GetByID(ctx, rideID)
	if err != nil {
		return err
	}

	if ride.DriverID == nil || *ride.DriverID != driverID {
		return ErrDriverNotAssigned
	}

	if ride.Status != model.RideStatusAccepted && ride.Status != model.RideStatusArrived {
		return ErrInvalidStatus
	}

	// Update pickup location to actual driver location
	if err := s.rideRepo.UpdateLocation(ctx, rideID, lat, lng); err != nil {
		return err
	}

	return s.sagaOrch.HandleTripStart(ctx, rideID, driverID)
}

func (s *rideService) CompleteRide(ctx context.Context, rideID, driverID uuid.UUID, lat, lng float64, distanceMeters, durationSeconds int64) error {
	ride, err := s.rideRepo.GetByID(ctx, rideID)
	if err != nil {
		return err
	}

	if ride.DriverID == nil || *ride.DriverID != driverID {
		return ErrDriverNotAssigned
	}

	if ride.Status != model.RideStatusStarted {
		return ErrInvalidStatus
	}

	// Update dropoff location
	if err := s.rideRepo.UpdateLocation(ctx, rideID, lat, lng); err != nil {
		return err
	}

	// Calculate final fare based on actual distance/time
	fare := s.calculateFareFromActual(ride, distanceMeters, durationSeconds)

	return s.sagaOrch.HandleTripComplete(ctx, rideID, driverID, fare)
}

func (s *rideService) RejectRide(ctx context.Context, rideID, driverID uuid.UUID, reason string) error {
	ride, err := s.rideRepo.GetByID(ctx, rideID)
	if err != nil {
		return err
	}

	if ride.DriverID == nil || *ride.DriverID != driverID {
		return ErrDriverNotAssigned
	}

	if ride.Status != model.RideStatusMatched {
		return ErrInvalidStatus
	}

	return s.sagaOrch.HandleDriverResponse(ctx, rideID, driverID, false)
}

func (s *rideService) GetAssignedRides(ctx context.Context, driverID uuid.UUID, statuses []model.RideStatus) ([]*model.Ride, error) {
	return s.rideRepo.GetByDriverID(ctx, driverID, 100, 0)
}

func (s *rideService) StreamRideUpdates(ctx context.Context, rideID, userID uuid.UUID, userType string) (<-chan *model.RideLocationUpdate, error) {
	ride, err := s.rideRepo.GetByID(ctx, rideID)
	if err != nil {
		return nil, err
	}

	if !s.canAccessRide(ride, userID, userType) {
		return nil, ErrNotAuthorized
	}

	// Subscribe to Redis channel for real-time updates
	channel := "ride:updates:" + rideID.String()
	pubsub := s.redis.Subscribe(ctx, channel)
	ch := pubsub.Channel()

	updates := make(chan *model.RideLocationUpdate, 10)

	go func() {
		defer close(updates)
		for msg := range ch {
			// Parse location update
			var update model.RideLocationUpdate
			// In real implementation, parse JSON from msg.Payload
			updates <- &update
		}
	}()

	return updates, nil
}

func (s *rideService) GetRideStats(ctx context.Context, from, to time.Time) (*model.RideStats, error) {
	// In real implementation, query aggregated stats from database
	return &model.RideStats{
		TotalRides:           0,
		CompletedRides:       0,
		CancelledRides:       0,
		AvgFare:              0,
		AvgRideDurationSec:   0,
		AvgDriverArrivalSec:  0,
		CompletionRate:       0,
	}, nil
}

func (s *rideService) calculateFare(pickupLat, pickupLng, dropoffLat, dropoffLng float64) *model.RideFare {
	// Haversine formula for distance
	distance := haversineDistance(pickupLat, pickupLng, dropoffLat, dropoffLng)
	distanceKm := distance / 1000.0

	// Estimate duration (assume 30 km/h average)
	durationMinutes := distanceKm / 30.0 * 60.0

	baseFare := s.matchingCfg.BaseFare
	distanceFare := int64(distanceKm * float64(s.matchingCfg.PerKmRate))
	timeFare := int64(durationMinutes * float64(s.matchingCfg.PerMinuteRate))

	total := baseFare + distanceFare + timeFare

	return &model.RideFare{
		BaseAmount:      baseFare,
		DistanceAmount:  distanceFare,
		TimeAmount:      timeFare,
		SurgeMultiplier: 100,
		DiscountAmount:  0,
		TotalAmount:     total,
		Currency:        "USD",
	}
}

func (s *rideService) calculateFareFromActual(ride *model.Ride, distanceMeters, durationSeconds int64) *model.RideFare {
	distanceKm := float64(distanceMeters) / 1000.0
	durationMinutes := float64(durationSeconds) / 60.0

	baseFare := s.matchingCfg.BaseFare
	distanceFare := int64(distanceKm * float64(s.matchingCfg.PerKmRate))
	timeFare := int64(durationMinutes * float64(s.matchingCfg.PerMinuteRate))

	total := baseFare + distanceFare + timeFare

	return &model.RideFare{
		BaseAmount:      baseFare,
		DistanceAmount:  distanceFare,
		TimeAmount:      timeFare,
		SurgeMultiplier: 100,
		DiscountAmount:  0,
		TotalAmount:     total,
		Currency:        "USD",
	}
}

func (s *rideService) canAccessRide(ride *model.Ride, userID uuid.UUID, userType string) bool {
	if userType == "customer" {
		return ride.CustomerID == userID
	}
	if userType == "driver" {
		return ride.DriverID != nil && *ride.DriverID == userID
	}
	// Admin can access all
	return userType == "admin"
}

func haversineDistance(lat1, lng1, lat2, lng2 float64) float64 {
	const R = 6371000 // Earth radius in meters

	dLat := (lat2 - lat1) * math.Pi / 180
	dLng := (lng2 - lng1) * math.Pi / 180

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*
			math.Sin(dLng/2)*math.Sin(dLng/2)

	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return R * c
}