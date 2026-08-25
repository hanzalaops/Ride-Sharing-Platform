package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/ride-sharing/platform/services/driver-service/internal/model"
	"github.com/ride-sharing/platform/services/driver-service/internal/repository"
	"github.com/rs/zerolog"
)

var (
	ErrDriverNotFound      = errors.New("driver not found")
	ErrInvalidStatus       = errors.New("invalid status transition")
	ErrDriverAlreadyOnline = errors.New("driver already online")
	ErrDriverNotOnline     = errors.New("driver not online")
	ErrDriverOnTrip        = errors.New("driver currently on a trip")
	ErrAssignmentNotFound  = errors.New("assignment not found")
	ErrAssignmentExpired   = errors.New("assignment expired")
	ErrAlreadyAssigned     = errors.New("driver already assigned to a ride")
)

type DriverAvailabilityService interface {
	GoOnline(ctx context.Context, driverID uuid.UUID, vehicleID, vehicleType string) (*model.DriverAvailability, error)
	GoOffline(ctx context.Context, driverID uuid.UUID) (*model.DriverAvailability, error)
	GetAvailability(ctx context.Context, driverID uuid.UUID) (*model.DriverAvailability, error)
	GetOnlineDrivers(ctx context.Context, vehicleType string) ([]*model.DriverAvailability, error)
	StartShift(ctx context.Context, driverID uuid.UUID) (*model.DriverShift, error)
	EndShift(ctx context.Context, driverID uuid.UUID) (*model.DriverShift, error)
	GetShiftHistory(ctx context.Context, driverID uuid.UUID, limit int) ([]*model.DriverShift, error)
}

type DriverLocationService interface {
	UpdateLocation(ctx context.Context, loc *model.DriverLocation) error
	GetLocation(ctx context.Context, driverID uuid.UUID) (*model.DriverLocation, error)
	GetNearbyDrivers(ctx context.Context, lat, lng float64, radiusKm float64, vehicleType string, limit int) ([]*model.DriverLocation, error)
}

type RideAssignmentService interface {
	CreateAssignment(ctx context.Context, rideID, driverID uuid.UUID, timeoutSec int) (*model.RideAssignment, error)
	GetAssignment(ctx context.Context, assignmentID uuid.UUID) (*model.RideAssignment, error)
	GetPendingAssignments(ctx context.Context, driverID uuid.UUID) ([]*model.RideAssignment, error)
	AcceptAssignment(ctx context.Context, assignmentID, driverID uuid.UUID) (*model.RideAssignment, error)
	RejectAssignment(ctx context.Context, assignmentID, driverID uuid.UUID) (*model.RideAssignment, error)
	ExpireOldAssignments(ctx context.Context) (int64, error)
	CompleteAssignment(ctx context.Context, rideID uuid.UUID) error
}

type DriverEarningsService interface {
	RecordEarnings(ctx context.Context, earnings *model.DriverEarnings) error
	GetEarnings(ctx context.Context, driverID uuid.UUID, date string) (*model.DriverEarnings, error)
	GetEarningsHistory(ctx context.Context, driverID uuid.UUID, from, to string) ([]*model.DriverEarnings, error)
	GetTotalEarnings(ctx context.Context, driverID uuid.UUID) (int64, error)
}

type driverAvailabilityService struct {
	availRepo  repository.DriverAvailabilityRepository
	shiftRepo  repository.DriverShiftRepository
	assignRepo repository.RideAssignmentRepository
	logger     *zerolog.Logger
}

func NewDriverAvailabilityService(
	availRepo repository.DriverAvailabilityRepository,
	shiftRepo repository.DriverShiftRepository,
	assignRepo repository.RideAssignmentRepository,
	logger *zerolog.Logger,
) DriverAvailabilityService {
	return &driverAvailabilityService{
		availRepo:  availRepo,
		shiftRepo:  shiftRepo,
		assignRepo: assignRepo,
		logger:     logger,
	}
}

func (s *driverAvailabilityService) GoOnline(ctx context.Context, driverID uuid.UUID, vehicleID, vehicleType string) (*model.DriverAvailability, error) {
	avail, err := s.availRepo.GetAvailability(ctx, driverID)
	if err != nil && !errors.Is(err, repository.ErrDriverNotFound) {
		return nil, err
	}

	if avail != nil {
		if avail.Status == "online" {
			return nil, ErrDriverAlreadyOnline
		}
		if avail.Status == "on_trip" {
			return nil, ErrDriverOnTrip
		}
	}

	// Create new availability if not exists
	if avail == nil {
		avail = &model.DriverAvailability{
			DriverID:    driverID,
			VehicleID:   vehicleID,
			VehicleType: vehicleType,
		}
	}

	avail.Status = "online"
	avail.VehicleID = vehicleID
	avail.VehicleType = vehicleType

	if err := s.availRepo.SetAvailability(ctx, avail); err != nil {
		return nil, err
	}

	// Start shift
	shift := &model.DriverShift{
		ID:        uuid.New(),
		DriverID:  driverID,
		StartedAt: time.Now(),
	}
	if err := s.shiftRepo.Create(ctx, shift); err != nil {
		s.logger.Error().Err(err).Msg("failed to create shift")
	}

	s.logger.Info().Str("driver_id", driverID.String()).Msg("driver went online")
	return avail, nil
}

func (s *driverAvailabilityService) GoOffline(ctx context.Context, driverID uuid.UUID) (*model.DriverAvailability, error) {
	avail, err := s.availRepo.GetAvailability(ctx, driverID)
	if err != nil {
		return nil, err
	}

	if avail.Status == "offline" {
		return avail, nil
	}

	if avail.Status == "on_trip" {
		return nil, ErrDriverOnTrip
	}

	avail.Status = "offline"
	avail.CurrentRideID = nil

	if err := s.availRepo.SetAvailability(ctx, avail); err != nil {
		return nil, err
	}

	// End shift
	activeShift, err := s.shiftRepo.GetActiveShift(ctx, driverID)
	if err == nil && activeShift != nil {
		onlineDuration := time.Since(activeShift.StartedAt).Seconds()
		activeShift.EndedAt = &time.Time{}
		*activeShift.EndedAt = time.Now()
		activeShift.TotalOnlineSec = int64(onlineDuration)
		s.shiftRepo.EndShift(ctx, activeShift.ID)
	}

	s.logger.Info().Str("driver_id", driverID.String()).Msg("driver went offline")
	return avail, nil
}

func (s *driverAvailabilityService) GetAvailability(ctx context.Context, driverID uuid.UUID) (*model.DriverAvailability, error) {
	return s.availRepo.GetAvailability(ctx, driverID)
}

func (s *driverAvailabilityService) GetOnlineDrivers(ctx context.Context, vehicleType string) ([]*model.DriverAvailability, error) {
	return s.availRepo.GetOnlineDrivers(ctx, vehicleType)
}

func (s *driverAvailabilityService) StartShift(ctx context.Context, driverID uuid.UUID) (*model.DriverShift, error) {
	activeShift, err := s.shiftRepo.GetActiveShift(ctx, driverID)
	if err == nil && activeShift != nil {
		return activeShift, nil
	}

	shift := &model.DriverShift{
		ID:        uuid.New(),
		DriverID:  driverID,
		StartedAt: time.Now(),
	}
	if err := s.shiftRepo.Create(ctx, shift); err != nil {
		return nil, err
	}

	return shift, nil
}

func (s *driverAvailabilityService) EndShift(ctx context.Context, driverID uuid.UUID) (*model.DriverShift, error) {
	activeShift, err := s.shiftRepo.GetActiveShift(ctx, driverID)
	if err != nil {
		return nil, err
	}

	onlineDuration := time.Since(activeShift.StartedAt).Seconds()
	activeShift.EndedAt = &time.Time{}
	*activeShift.EndedAt = time.Now()
	activeShift.TotalOnlineSec = int64(onlineDuration)

	if err := s.shiftRepo.EndShift(ctx, activeShift.ID); err != nil {
		return nil, err
	}

	return activeShift, nil
}

func (s *driverAvailabilityService) GetShiftHistory(ctx context.Context, driverID uuid.UUID, limit int) ([]*model.DriverShift, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.shiftRepo.GetShiftsByDriver(ctx, driverID, limit)
}

type driverLocationService struct {
	locRepo repository.DriverLocationRepository
	availRepo repository.DriverAvailabilityRepository
	logger    *zerolog.Logger
}

func NewDriverLocationService(
	locRepo repository.DriverLocationRepository,
	availRepo repository.DriverAvailabilityRepository,
	logger *zerolog.Logger,
) DriverLocationService {
	return &driverLocationService{
		locRepo:   locRepo,
		availRepo: availRepo,
		logger:    logger,
	}
}

func (s *driverLocationService) UpdateLocation(ctx context.Context, loc *model.DriverLocation) error {
	// Verify driver is online
	avail, err := s.availRepo.GetAvailability(ctx, loc.DriverID)
	if err != nil {
		return err
	}

	if avail.Status != "online" {
		return ErrDriverNotOnline
	}

	return s.locRepo.UpdateLocation(ctx, loc)
}

func (s *driverLocationService) GetLocation(ctx context.Context, driverID uuid.UUID) (*model.DriverLocation, error) {
	return s.locRepo.GetLocation(ctx, driverID)
}

func (s *driverLocationService) GetNearbyDrivers(ctx context.Context, lat, lng float64, radiusKm float64, vehicleType string, limit int) ([]*model.DriverLocation, error) {
	if radiusKm <= 0 {
		radiusKm = 5.0
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	return s.locRepo.GetNearbyDrivers(ctx, lat, lng, radiusKm, vehicleType, limit)
}

type rideAssignmentService struct {
	assignRepo repository.RideAssignmentRepository
	availRepo  repository.DriverAvailabilityRepository
	logger     *zerolog.Logger
}

func NewRideAssignmentService(
	assignRepo repository.RideAssignmentRepository,
	availRepo repository.DriverAvailabilityRepository,
	logger *zerolog.Logger,
) RideAssignmentService {
	return &rideAssignmentService{
		assignRepo: assignRepo,
		availRepo:  availRepo,
		logger:     logger,
	}
}

func (s *rideAssignmentService) CreateAssignment(ctx context.Context, rideID, driverID uuid.UUID, timeoutSec int) (*model.RideAssignment, error) {
	// Check driver availability
	avail, err := s.availRepo.GetAvailability(ctx, driverID)
	if err != nil {
		return nil, err
	}

	if avail.Status != "online" {
		return nil, ErrDriverNotOnline
	}

	if avail.CurrentRideID != nil {
		return nil, ErrAlreadyAssigned
	}

	// Check for existing pending assignment for this ride
	existing, err := s.assignRepo.GetPendingByRide(ctx, rideID)
	if err == nil && len(existing) > 0 {
		// Check if this driver already has a pending assignment for this ride
		for _, a := range existing {
			if a.DriverID == driverID {
				return a, nil // Already assigned
			}
		}
	}

	assignment := &model.RideAssignment{
		ID:         uuid.New(),
		RideID:     rideID,
		DriverID:   driverID,
		Status:     model.AssignmentStatusPending,
		AssignedAt: time.Now(),
		ExpiresAt:  time.Now().Add(time.Duration(timeoutSec) * time.Second),
	}

	if err := s.assignRepo.Create(ctx, assignment); err != nil {
		return nil, err
	}

	// Update driver availability to show they have a pending assignment
	// (but not on_trip yet - only when accepted)
	s.logger.Info().
		Str("assignment_id", assignment.ID.String()).
		Str("ride_id", rideID.String()).
		Str("driver_id", driverID.String()).
		Msg("ride assignment created")

	return assignment, nil
}

func (s *rideAssignmentService) GetAssignment(ctx context.Context, assignmentID uuid.UUID) (*model.RideAssignment, error) {
	return s.assignRepo.GetByID(ctx, assignmentID)
}

func (s *rideAssignmentService) GetPendingAssignments(ctx context.Context, driverID uuid.UUID) ([]*model.RideAssignment, error) {
	return s.assignRepo.GetPendingByDriver(ctx, driverID)
}

func (s *rideAssignmentService) AcceptAssignment(ctx context.Context, assignmentID, driverID uuid.UUID) (*model.RideAssignment, error) {
	assignment, err := s.assignRepo.GetByID(ctx, assignmentID)
	if err != nil {
		return nil, err
	}

	if assignment.DriverID != driverID {
		return nil, ErrAssignmentNotFound
	}

	if assignment.Status != model.AssignmentStatusPending {
		return nil, ErrAssignmentExpired
	}

	if time.Now().After(assignment.ExpiresAt) {
		s.assignRepo.UpdateStatus(ctx, assignmentID, model.AssignmentStatusExpired)
		return nil, ErrAssignmentExpired
	}

	// Update assignment status
	if err := s.assignRepo.UpdateStatus(ctx, assignmentID, model.AssignmentStatusAccepted); err != nil {
		return nil, err
	}

	// Update driver availability to on_trip
	if err := s.availRepo.UpdateStatus(ctx, driverID, model.DriverStatusOnTrip, &assignment.RideID); err != nil {
		s.logger.Error().Err(err).Msg("failed to update driver status to on_trip")
	}

	// Expire other pending assignments for this ride
	otherAssignments, _ := s.assignRepo.GetPendingByRide(ctx, assignment.RideID)
	for _, a := range otherAssignments {
		if a.ID != assignmentID {
			s.assignRepo.UpdateStatus(ctx, a.ID, model.AssignmentStatusExpired)
		}
	}

	s.logger.Info().
		Str("assignment_id", assignmentID.String()).
		Str("driver_id", driverID.String()).
		Msg("ride assignment accepted")

	assignment.Status = model.AssignmentStatusAccepted
	now := time.Now()
	assignment.RespondedAt = &now
	return assignment, nil
}

func (s *rideAssignmentService) RejectAssignment(ctx context.Context, assignmentID, driverID uuid.UUID) (*model.RideAssignment, error) {
	assignment, err := s.assignRepo.GetByID(ctx, assignmentID)
	if err != nil {
		return nil, err
	}

	if assignment.DriverID != driverID {
		return nil, ErrAssignmentNotFound
	}

	if assignment.Status != model.AssignmentStatusPending {
		return nil, ErrAssignmentExpired
	}

	if err := s.assignRepo.UpdateStatus(ctx, assignmentID, model.AssignmentStatusRejected); err != nil {
		return nil, err
	}

	s.logger.Info().
		Str("assignment_id", assignmentID.String()).
		Str("driver_id", driverID.String()).
		Msg("ride assignment rejected")

	assignment.Status = model.AssignmentStatusRejected
	now := time.Now()
	assignment.RespondedAt = &now
	return assignment, nil
}

func (s *rideAssignmentService) ExpireOldAssignments(ctx context.Context) (int64, error) {
	return s.assignRepo.ExpireOldAssignments(ctx)
}

func (s *rideAssignmentService) CompleteAssignment(ctx context.Context, rideID uuid.UUID) error {
	// Get all assignments for this ride
	assignments, err := s.assignRepo.GetPendingByRide(ctx, rideID)
	if err != nil {
		return err
	}

	for _, a := range assignments {
		if a.Status == model.AssignmentStatusAccepted {
			s.assignRepo.UpdateStatus(ctx, a.ID, model.AssignmentStatusCompleted)
			// Update driver back to online
			s.availRepo.UpdateStatus(ctx, a.DriverID, model.DriverStatusOnline, nil)
		} else if a.Status == model.AssignmentStatusPending {
			s.assignRepo.UpdateStatus(ctx, a.ID, model.AssignmentStatusExpired)
		}
	}

	return nil
}

type driverEarningsService struct {
	earningsRepo repository.DriverEarningsRepository
	logger       *zerolog.Logger
}

func NewDriverEarningsService(
	earningsRepo repository.DriverEarningsRepository,
	logger *zerolog.Logger,
) DriverEarningsService {
	return &driverEarningsService{
		earningsRepo: earningsRepo,
		logger:       logger,
	}
}

func (s *driverEarningsService) RecordEarnings(ctx context.Context, earnings *model.DriverEarnings) error {
	return s.earningsRepo.UpsertDaily(ctx, earnings)
}

func (s *driverEarningsService) GetEarnings(ctx context.Context, driverID uuid.UUID, date string) (*model.DriverEarnings, error) {
	return s.earningsRepo.GetByDriverAndDate(ctx, driverID, date)
}

func (s *driverEarningsService) GetEarningsHistory(ctx context.Context, driverID uuid.UUID, from, to string) ([]*model.DriverEarnings, error) {
	return s.earningsRepo.GetByDriverAndDateRange(ctx, driverID, from, to)
}

func (s *driverEarningsService) GetTotalEarnings(ctx context.Context, driverID uuid.UUID) (int64, error) {
	earnings, err := s.earningsRepo.GetByDriverAndDateRange(ctx, driverID, "1970-01-01", time.Now().Format("2006-01-02"))
	if err != nil {
		return 0, err
	}

	var total int64
	for _, e := range earnings {
		total += e.NetAmount
	}
	return total, nil
}