package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/ride-sharing/platform/services/ride-service/internal/model"
	"github.com/rs/zerolog"
)

var (
	ErrRideNotFound       = errors.New("ride not found")
	ErrRideAlreadyExists  = errors.New("ride already exists")
	ErrInvalidStatus      = errors.New("invalid ride status transition")
	ErrSagaNotFound       = errors.New("saga not found")
)

type RideRepository interface {
	Create(ctx context.Context, ride *model.Ride) error
	GetByID(ctx context.Context, id uuid.UUID) (*model.Ride, error)
	GetByCustomerID(ctx context.Context, customerID uuid.UUID, limit, offset int) ([]*model.Ride, int, error)
	GetByDriverID(ctx context.Context, driverID uuid.UUID, limit, offset int) ([]*model.Ride, int, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status model.RideStatus, driverID *uuid.UUID) error
	UpdateLocation(ctx context.Context, rideID uuid.UUID, lat, lng float64) error
	UpdatePaymentStatus(ctx context.Context, rideID uuid.UUID, status string) error
	SetRating(ctx context.Context, rideID uuid.UUID, rating *model.RideRating) error
	List(ctx context.Context, status []model.RideStatus, limit, offset int) ([]*model.Ride, int, error)
}

type RideEventRepository interface {
	Append(ctx context.Context, event *model.RideEvent) error
	GetByRideID(ctx context.Context, rideID uuid.UUID) ([]*model.RideEvent, error)
	GetLastEvent(ctx context.Context, rideID uuid.UUID) (*model.RideEvent, error)
}

type RideSagaRepository interface {
	Create(ctx context.Context, saga *model.RideSaga) error
	GetByID(ctx context.Context, id uuid.UUID) (*model.RideSaga, error)
	GetByRideID(ctx context.Context, rideID uuid.UUID) (*model.RideSaga, error)
	UpdateStep(ctx context.Context, id uuid.UUID, step model.SagaStep, state model.SagaState, stepData, compensationData interface{}) error
	IncrementRetry(ctx context.Context, id uuid.UUID) error
}

type RideMatchingRepository interface {
	CreateMatchingRequest(ctx context.Context, req *model.MatchingRequest) error
	GetMatchingRequest(ctx context.Context, rideID uuid.UUID) (*model.MatchingRequest, error)
	UpdateMatchingResult(ctx context.Context, rideID uuid.UUID, result *model.MatchingResult) error
}

type rideRepository struct {
	db     *pgxpool.Pool
	redis  *redis.Client
	logger *zerolog.Logger
}

func NewRideRepository(db *pgxpool.Pool, redis *redis.Client, logger *zerolog.Logger) RideRepository {
	return &rideRepository{db: db, redis: redis, logger: logger}
}

func (r *rideRepository) Create(ctx context.Context, ride *model.Ride) error {
	query := `
		INSERT INTO rides (id, customer_id, driver_id, status, pickup_lat, pickup_lng, pickup_address,
			dropoff_lat, dropoff_lng, dropoff_address, fare_amount, fare_currency,
			distance_meters, duration_seconds, requested_at, matched_at, accepted_at,
			arrived_at, started_at, completed_at, cancelled_at, cancellation_reason,
			cancelled_by, payment_method_id, payment_status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27)
	`
	_, err := r.db.Exec(ctx, query,
		ride.ID, ride.CustomerID, ride.DriverID, ride.Status,
		ride.PickupLat, ride.PickupLng, ride.PickupAddress,
		ride.DropoffLat, ride.DropoffLng, ride.DropoffAddress,
		ride.FareAmount, ride.FareCurrency,
		ride.DistanceMeters, ride.DurationSeconds,
		ride.RequestedAt, ride.MatchedAt, ride.AcceptedAt,
		ride.ArrivedAt, ride.StartedAt, ride.CompletedAt,
		ride.CancelledAt, ride.CancellationReason, ride.CancelledBy,
		ride.PaymentMethodID, ride.PaymentStatus,
		ride.CreatedAt, ride.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrRideAlreadyExists
		}
		r.logger.Error().Err(err).Msg("failed to create ride")
		return err
	}
	return nil
}

func (r *rideRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.Ride, error) {
	query := `
		SELECT id, customer_id, driver_id, status, pickup_lat, pickup_lng, pickup_address,
			dropoff_lat, dropoff_lng, dropoff_address, fare_amount, fare_currency,
			distance_meters, duration_seconds, requested_at, matched_at, accepted_at,
			arrived_at, started_at, completed_at, cancelled_at, cancellation_reason,
			cancelled_by, payment_method_id, payment_status, created_at, updated_at
		FROM rides WHERE id = $1
	`
	ride := &model.Ride{}
	var driverID sql.NullString
	var distanceMeters, durationSeconds sql.NullInt64
	var matchedAt, acceptedAt, arrivedAt, startedAt, completedAt, cancelledAt sql.NullTime
	var cancellationReason sql.NullString
	var paymentMethodID sql.NullString

	err := r.db.QueryRow(ctx, query, id).Scan(
		&ride.ID, &ride.CustomerID, &driverID, &ride.Status,
		&ride.PickupLat, &ride.PickupLng, &ride.PickupAddress,
		&ride.DropoffLat, &ride.DropoffLng, &ride.DropoffAddress,
		&ride.FareAmount, &ride.FareCurrency,
		&distanceMeters, &durationSeconds,
		&ride.RequestedAt, &matchedAt, &acceptedAt,
		&arrivedAt, &startedAt, &completedAt,
		&cancelledAt, &cancellationReason, &ride.CancelledBy,
		&paymentMethodID, &ride.PaymentStatus,
		&ride.CreatedAt, &ride.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRideNotFound
		}
		r.logger.Error().Err(err).Str("ride_id", id.String()).Msg("failed to get ride")
		return nil, err
	}

	if driverID.Valid {
		if id, err := uuid.Parse(driverID.String); err == nil {
			ride.DriverID = &id
		}
	}
	if distanceMeters.Valid {
		ride.DistanceMeters = &distanceMeters.Int64
	}
	if durationSeconds.Valid {
		ride.DurationSeconds = &durationSeconds.Int64
	}
	if matchedAt.Valid {
		ride.MatchedAt = &matchedAt.Time
	}
	if acceptedAt.Valid {
		ride.AcceptedAt = &acceptedAt.Time
	}
	if arrivedAt.Valid {
		ride.ArrivedAt = &arrivedAt.Time
	}
	if startedAt.Valid {
		ride.StartedAt = &startedAt.Time
	}
	if completedAt.Valid {
		ride.CompletedAt = &completedAt.Time
	}
	if cancelledAt.Valid {
		ride.CancelledAt = &cancelledAt.Time
	}
	if cancellationReason.Valid {
		reason := model.CancellationReason(cancellationReason.String)
		ride.CancellationReason = &reason
	}
	if paymentMethodID.Valid {
		ride.PaymentMethodID = &paymentMethodID.String
	}

	// Load rating if completed
	if ride.Status == model.RideStatusCompleted {
		rating, _ := r.getRating(ctx, ride.ID)
		if rating != nil {
			ride.Rating = rating
		}
	}

	return ride, nil
}

func (r *rideRepository) getRating(ctx context.Context, rideID uuid.UUID) (*model.RideRating, error) {
	query := `SELECT ride_id, driver_rating, customer_rating, driver_feedback, customer_feedback, rated_at FROM ride_ratings WHERE ride_id = $1`
	rating := &model.RideRating{}
	err := r.db.QueryRow(ctx, query, rideID).Scan(
		&rating.RideID, &rating.DriverRating, &rating.CustomerRating,
		&rating.DriverFeedback, &rating.CustomerFeedback, &rating.RatedAt,
	)
	if err != nil {
		return nil, err
	}
	return rating, nil
}

func (r *rideRepository) GetByCustomerID(ctx context.Context, customerID uuid.UUID, limit, offset int) ([]*model.Ride, int, error) {
	countQuery := `SELECT COUNT(*) FROM rides WHERE customer_id = $1`
	var total int
	err := r.db.QueryRow(ctx, countQuery, customerID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := `
		SELECT id, customer_id, driver_id, status, pickup_lat, pickup_lng, pickup_address,
			dropoff_lat, dropoff_lng, dropoff_address, fare_amount, fare_currency,
			distance_meters, duration_seconds, requested_at, matched_at, accepted_at,
			arrived_at, started_at, completed_at, cancelled_at, cancellation_reason,
			cancelled_by, payment_method_id, payment_status, created_at, updated_at
		FROM rides WHERE customer_id = $1 ORDER BY requested_at DESC LIMIT $2 OFFSET $3
	`
	return r.scanRides(ctx, query, customerID, limit, offset, total)
}

func (r *rideRepository) GetByDriverID(ctx context.Context, driverID uuid.UUID, limit, offset int) ([]*model.Ride, int, error) {
	countQuery := `SELECT COUNT(*) FROM rides WHERE driver_id = $1`
	var total int
	err := r.db.QueryRow(ctx, countQuery, driverID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := `
		SELECT id, customer_id, driver_id, status, pickup_lat, pickup_lng, pickup_address,
			dropoff_lat, dropoff_lng, dropoff_address, fare_amount, fare_currency,
			distance_meters, duration_seconds, requested_at, matched_at, accepted_at,
			arrived_at, started_at, completed_at, cancelled_at, cancellation_reason,
			cancelled_by, payment_method_id, payment_status, created_at, updated_at
		FROM rides WHERE driver_id = $1 ORDER BY requested_at DESC LIMIT $2 OFFSET $3
	`
	return r.scanRides(ctx, query, driverID, limit, offset, total)
}

func (r *rideRepository) scanRides(ctx context.Context, query string, arg interface{}, limit, offset int, total int) ([]*model.Ride, int, error) {
	rows, err := r.db.Query(ctx, query, arg, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var rides []*model.Ride
	for rows.Next() {
		ride := &model.Ride{}
		var driverID sql.NullString
		var distanceMeters, durationSeconds sql.NullInt64
		var matchedAt, acceptedAt, arrivedAt, startedAt, completedAt, cancelledAt sql.NullTime
		var cancellationReason sql.NullString
		var paymentMethodID sql.NullString

		err := rows.Scan(
			&ride.ID, &ride.CustomerID, &driverID, &ride.Status,
			&ride.PickupLat, &ride.PickupLng, &ride.PickupAddress,
			&ride.DropoffLat, &ride.DropoffLng, &ride.DropoffAddress,
			&ride.FareAmount, &ride.FareCurrency,
			&distanceMeters, &durationSeconds,
			&ride.RequestedAt, &matchedAt, &acceptedAt,
			&arrivedAt, &startedAt, &completedAt,
			&cancelledAt, &cancellationReason, &ride.CancelledBy,
			&paymentMethodID, &ride.PaymentStatus,
			&ride.CreatedAt, &ride.UpdatedAt,
		)
		if err != nil {
			return nil, 0, err
		}

		if driverID.Valid {
			if id, err := uuid.Parse(driverID.String); err == nil {
				ride.DriverID = &id
			}
		}
		if distanceMeters.Valid {
			ride.DistanceMeters = &distanceMeters.Int64
		}
		if durationSeconds.Valid {
			ride.DurationSeconds = &durationSeconds.Int64
		}
		if matchedAt.Valid {
			ride.MatchedAt = &matchedAt.Time
		}
		if acceptedAt.Valid {
			ride.AcceptedAt = &acceptedAt.Time
		}
		if arrivedAt.Valid {
			ride.ArrivedAt = &arrivedAt.Time
		}
		if startedAt.Valid {
			ride.StartedAt = &startedAt.Time
		}
		if completedAt.Valid {
			ride.CompletedAt = &completedAt.Time
		}
		if cancelledAt.Valid {
			ride.CancelledAt = &cancelledAt.Time
		}
		if cancellationReason.Valid {
			reason := model.CancellationReason(cancellationReason.String)
			ride.CancellationReason = &reason
		}
		if paymentMethodID.Valid {
			ride.PaymentMethodID = &paymentMethodID.String
		}

		rides = append(rides, ride)
	}
	return rides, total, nil
}

func (r *rideRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status model.RideStatus, driverID *uuid.UUID) error {
	// Validate transition
	current, err := r.GetByID(ctx, id)
	if err != nil {
		return err
	}

	if !isValidStatusTransition(current.Status, status) {
		return ErrInvalidStatus
	}

	now := time.Now()
	var query string
	var args []interface{}

	switch status {
	case model.RideStatusMatched:
		query = `UPDATE rides SET status = $2, driver_id = $3, matched_at = $4, updated_at = $4 WHERE id = $1`
		args = []interface{}{id, status, driverID, now}
	case model.RideStatusAccepted:
		query = `UPDATE rides SET status = $2, accepted_at = $3, updated_at = $3 WHERE id = $1`
		args = []interface{}{id, status, now}
	case model.RideStatusArrived:
		query = `UPDATE rides SET status = $2, arrived_at = $3, updated_at = $3 WHERE id = $1`
		args = []interface{}{id, status, now}
	case model.RideStatusStarted:
		query = `UPDATE rides SET status = $2, started_at = $3, updated_at = $3 WHERE id = $1`
		args = []interface{}{id, status, now}
	case model.RideStatusCompleted:
		query = `UPDATE rides SET status = $2, completed_at = $3, updated_at = $3 WHERE id = $1`
		args = []interface{}{id, status, now}
	case model.RideStatusCancelled:
		query = `UPDATE rides SET status = $2, cancelled_at = $3, updated_at = $3 WHERE id = $1`
		args = []interface{}{id, status, now}
	default:
		query = `UPDATE rides SET status = $2, updated_at = $3 WHERE id = $1`
		args = []interface{}{id, status, now}
	}

	result, err := r.db.Exec(ctx, query, args...)
	if err != nil {
		r.logger.Error().Err(err).Str("ride_id", id.String()).Msg("failed to update ride status")
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrRideNotFound
	}

	// Publish event to Redis for real-time updates
	r.publishRideUpdate(ctx, id, status)

	return nil
}

func (r *rideRepository) UpdateLocation(ctx context.Context, rideID uuid.UUID, lat, lng float64) error {
	query := `UPDATE rides SET pickup_lat = $2, pickup_lng = $3, updated_at = $4 WHERE id = $1`
	_, err := r.db.Exec(ctx, query, rideID, lat, lng, time.Now())
	return err
}

func (r *rideRepository) UpdatePaymentStatus(ctx context.Context, rideID uuid.UUID, status string) error {
	query := `UPDATE rides SET payment_status = $2, updated_at = $3 WHERE id = $1`
	_, err := r.db.Exec(ctx, query, rideID, status, time.Now())
	return err
}

func (r *rideRepository) SetRating(ctx context.Context, rideID uuid.UUID, rating *model.RideRating) error {
	query := `
		INSERT INTO ride_ratings (ride_id, driver_rating, customer_rating, driver_feedback, customer_feedback, rated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (ride_id) DO UPDATE SET
			driver_rating = EXCLUDED.driver_rating,
			customer_rating = EXCLUDED.customer_rating,
			driver_feedback = EXCLUDED.driver_feedback,
			customer_feedback = EXCLUDED.customer_feedback,
			rated_at = EXCLUDED.rated_at
	`
	_, err := r.db.Exec(ctx, query,
		rating.RideID, rating.DriverRating, rating.CustomerRating,
		rating.DriverFeedback, rating.CustomerFeedback, rating.RatedAt,
	)
	return err
}

func (r *rideRepository) List(ctx context.Context, statuses []model.RideStatus, limit, offset int) ([]*model.Ride, int, error) {
	query := `SELECT COUNT(*) FROM rides`
	var args []interface{}
	if len(statuses) > 0 {
		query += ` WHERE status = ANY($1)`
		args = append(args, statuses)
	}
	var total int
	err := r.db.QueryRow(ctx, query, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	selectQuery := `
		SELECT id, customer_id, driver_id, status, pickup_lat, pickup_lng, pickup_address,
			dropoff_lat, dropoff_lng, dropoff_address, fare_amount, fare_currency,
			distance_meters, duration_seconds, requested_at, matched_at, accepted_at,
			arrived_at, started_at, completed_at, cancelled_at, cancellation_reason,
			cancelled_by, payment_method_id, payment_status, created_at, updated_at
		FROM rides
	`
	if len(statuses) > 0 {
		selectQuery += ` WHERE status = ANY($1)`
	}
	selectQuery += ` ORDER BY requested_at DESC LIMIT $` + string(rune(len(args)+1)) + ` OFFSET $` + string(rune(len(args)+2))
	args = append(args, limit, offset)

	return r.scanRides(ctx, selectQuery, args, total)
}

func (r *rideRepository) publishRideUpdate(ctx context.Context, rideID uuid.UUID, status model.RideStatus) {
	// Publish to Redis channel for real-time updates
	channel := "ride:updates:" + rideID.String()
	msg := map[string]interface{}{
		"ride_id":  rideID.String(),
		"status":   string(status),
		"timestamp": time.Now().Unix(),
	}
	r.redis.Publish(ctx, channel, msg)
}

func isValidStatusTransition(from, to model.RideStatus) bool {
	validTransitions := map[model.RideStatus]map[model.RideStatus]bool{
		model.RideStatusRequested: {model.RideStatusMatched: true, model.RideStatusCancelled: true},
		model.RideStatusMatched:   {model.RideStatusAccepted: true, model.RideStatusCancelled: true},
		model.RideStatusAccepted:  {model.RideStatusArrived: true, model.RideStatusCancelled: true},
		model.RideStatusArrived:   {model.RideStatusStarted: true, model.RideStatusCancelled: true},
		model.RideStatusStarted:   {model.RideStatusCompleted: true, model.RideStatusCancelled: true},
		model.RideStatusCompleted: {},
		model.RideStatusCancelled: {},
		model.RideStatusDisputed:  {},
	}
	return validTransitions[from][to]
}

func isUniqueViolation(err error) bool {
	var pgErr *pgx.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}

type rideEventRepository struct {
	db     *pgxpool.Pool
	logger *zerolog.Logger
}

func NewRideEventRepository(db *pgxpool.Pool, logger *zerolog.Logger) RideEventRepository {
	return &rideEventRepository{db: db, logger: logger}
}

func (r *rideEventRepository) Append(ctx context.Context, event *model.RideEvent) error {
	query := `
		INSERT INTO ride_events (id, ride_id, event_type, event_data, sequence, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`
	_, err := r.db.Exec(ctx, query,
		event.ID, event.RideID, event.EventType, event.EventData, event.Sequence, event.CreatedAt,
	)
	if err != nil {
		r.logger.Error().Err(err).Str("ride_id", event.RideID.String()).Msg("failed to append ride event")
		return err
	}
	return nil
}

func (r *rideEventRepository) GetByRideID(ctx context.Context, rideID uuid.UUID) ([]*model.RideEvent, error) {
	query := `SELECT id, ride_id, event_type, event_data, sequence, created_at FROM ride_events WHERE ride_id = $1 ORDER BY sequence`
	rows, err := r.db.Query(ctx, query, rideID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []*model.RideEvent
	for rows.Next() {
		e := &model.RideEvent{}
		if err := rows.Scan(&e.ID, &e.RideID, &e.EventType, &e.EventData, &e.Sequence, &e.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}

func (r *rideEventRepository) GetLastEvent(ctx context.Context, rideID uuid.UUID) (*model.RideEvent, error) {
	query := `SELECT id, ride_id, event_type, event_data, sequence, created_at FROM ride_events WHERE ride_id = $1 ORDER BY sequence DESC LIMIT 1`
	e := &model.RideEvent{}
	err := r.db.QueryRow(ctx, query, rideID).Scan(&e.ID, &e.RideID, &e.EventType, &e.EventData, &e.Sequence, &e.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRideNotFound
		}
		return nil, err
	}
	return e, nil
}

type rideSagaRepository struct {
	db     *pgxpool.Pool
	logger *zerolog.Logger
}

func NewRideSagaRepository(db *pgxpool.Pool, logger *zerolog.Logger) RideSagaRepository {
	return &rideSagaRepository{db: db, logger: logger}
}

func (r *rideSagaRepository) Create(ctx context.Context, saga *model.RideSaga) error {
	query := `
		INSERT INTO ride_sagas (id, ride_id, current_step, state, step_data, compensation_data, retry_count, started_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	_, err := r.db.Exec(ctx, query,
		saga.ID, saga.RideID, saga.CurrentStep, saga.State,
		saga.StepData, saga.CompensationData, saga.RetryCount,
		saga.StartedAt, saga.CreatedAt, saga.UpdatedAt,
	)
	if err != nil {
		r.logger.Error().Err(err).Str("ride_id", saga.RideID.String()).Msg("failed to create saga")
		return err
	}
	return nil
}

func (r *rideSagaRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.RideSaga, error) {
	query := `SELECT id, ride_id, current_step, state, step_data, compensation_data, retry_count, started_at, completed_at, created_at, updated_at FROM ride_sagas WHERE id = $1`
	saga := &model.RideSaga{}
	var completedAt sql.NullTime
	err := r.db.QueryRow(ctx, query, id).Scan(
		&saga.ID, &saga.RideID, &saga.CurrentStep, &saga.State,
		&saga.StepData, &saga.CompensationData, &saga.RetryCount,
		&saga.StartedAt, &completedAt, &saga.CreatedAt, &saga.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrSagaNotFound
		}
		return nil, err
	}
	if completedAt.Valid {
		saga.CompletedAt = &completedAt.Time
	}
	return saga, nil
}

func (r *rideSagaRepository) GetByRideID(ctx context.Context, rideID uuid.UUID) (*model.RideSaga, error) {
	query := `SELECT id, ride_id, current_step, state, step_data, compensation_data, retry_count, started_at, completed_at, created_at, updated_at FROM ride_sagas WHERE ride_id = $1`
	saga := &model.RideSaga{}
	var completedAt sql.NullTime
	err := r.db.QueryRow(ctx, query, rideID).Scan(
		&saga.ID, &saga.RideID, &saga.CurrentStep, &saga.State,
		&saga.StepData, &saga.CompensationData, &saga.RetryCount,
		&saga.StartedAt, &completedAt, &saga.CreatedAt, &saga.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrSagaNotFound
		}
		return nil, err
	}
	if completedAt.Valid {
		saga.CompletedAt = &completedAt.Time
	}
	return saga, nil
}

func (r *rideSagaRepository) UpdateStep(ctx context.Context, id uuid.UUID, step model.SagaStep, state model.SagaState, stepData, compensationData interface{}) error {
	query := `
		UPDATE ride_sagas SET current_step = $2, state = $3, step_data = $4, compensation_data = $5, updated_at = $6
		WHERE id = $1
	`
	_, err := r.db.Exec(ctx, query, id, step, state, stepData, compensationData, time.Now())
	if err != nil {
		r.logger.Error().Err(err).Str("saga_id", id.String()).Msg("failed to update saga step")
		return err
	}
	return nil
}

func (r *rideSagaRepository) IncrementRetry(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE ride_sagas SET retry_count = retry_count + 1, updated_at = $2 WHERE id = $1`
	_, err := r.db.Exec(ctx, query, id, time.Now())
	return err
}

type rideMatchingRepository struct {
	db     *pgxpool.Pool
	redis  *redis.Client
	logger *zerolog.Logger
}

func NewRideMatchingRepository(db *pgxpool.Pool, redis *redis.Client, logger *zerolog.Logger) RideMatchingRepository {
	return &rideMatchingRepository{db: db, redis: redis, logger: logger}
}

func (r *rideMatchingRepository) CreateMatchingRequest(ctx context.Context, req *model.MatchingRequest) error {
	query := `
		INSERT INTO matching_requests (ride_id, pickup_lat, pickup_lng, dropoff_lat, dropoff_lng, vehicle_type, search_radius_km, max_drivers, response_timeout, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`
	_, err := r.db.Exec(ctx, query,
		req.RideID, req.PickupLat, req.PickupLng, req.DropoffLat, req.DropoffLng,
		req.VehicleType, req.SearchRadiusKm, req.MaxDrivers, req.ResponseTimeout,
		"searching", time.Now(),
	)
	return err
}

func (r *rideMatchingRepository) GetMatchingRequest(ctx context.Context, rideID uuid.UUID) (*model.MatchingRequest, error) {
	query := `SELECT ride_id, pickup_lat, pickup_lng, dropoff_lat, dropoff_lng, vehicle_type, search_radius_km, max_drivers, response_timeout, status FROM matching_requests WHERE ride_id = $1`
	req := &model.MatchingRequest{}
	err := r.db.QueryRow(ctx, query, rideID).Scan(
		&req.RideID, &req.PickupLat, &req.PickupLng, &req.DropoffLat, &req.DropoffLng,
		&req.VehicleType, &req.SearchRadiusKm, &req.MaxDrivers, &req.ResponseTimeout,
	)
	return req, err
}

func (r *rideMatchingRepository) UpdateMatchingResult(ctx context.Context, rideID uuid.UUID, result *model.MatchingResult) error {
	query := `UPDATE matching_requests SET status = 'matched', matched_driver_id = $2, matched_at = $3 WHERE ride_id = $1`
	_, err := r.db.Exec(ctx, query, rideID, result.DriverID, time.Now())
	return err
}