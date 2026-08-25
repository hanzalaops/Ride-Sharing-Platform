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
	"github.com/ride-sharing/platform/services/driver-service/internal/model"
	"github.com/rs/zerolog"
)

var (
	ErrDriverNotFound       = errors.New("driver not found")
	ErrAssignmentNotFound   = errors.New("assignment not found")
	ErrInvalidStatus        = errors.New("invalid driver status")
	ErrDriverAlreadyOnline  = errors.New("driver already online")
	ErrDriverNotOnline      = errors.New("driver not online")
	ErrDriverOnTrip         = errors.New("driver currently on a trip")
)

type DriverAvailabilityRepository interface {
	GetAvailability(ctx context.Context, driverID uuid.UUID) (*model.DriverAvailability, error)
	SetAvailability(ctx context.Context, avail *model.DriverAvailability) error
	UpdateStatus(ctx context.Context, driverID uuid.UUID, status model.DriverStatus, rideID *uuid.UUID) error
	GetOnlineDrivers(ctx context.Context, vehicleType string) ([]*model.DriverAvailability, error)
}

type DriverLocationRepository interface {
	UpdateLocation(ctx context.Context, loc *model.DriverLocation) error
	GetLocation(ctx context.Context, driverID uuid.UUID) (*model.DriverLocation, error)
	GetNearbyDrivers(ctx context.Context, lat, lng float64, radiusKm float64, vehicleType string, limit int) ([]*model.DriverLocation, error)
	RemoveLocation(ctx context.Context, driverID uuid.UUID) error
}

type RideAssignmentRepository interface {
	Create(ctx context.Context, a *model.RideAssignment) error
	GetByID(ctx context.Context, id uuid.UUID) (*model.RideAssignment, error)
	GetPendingByDriver(ctx context.Context, driverID uuid.UUID) ([]*model.RideAssignment, error)
	GetPendingByRide(ctx context.Context, rideID uuid.UUID) ([]*model.RideAssignment, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status string) error
	ExpireOldAssignments(ctx context.Context) (int64, error)
}

type DriverShiftRepository interface {
	Create(ctx context.Context, shift *model.DriverShift) error
	GetActiveShift(ctx context.Context, driverID uuid.UUID) (*model.DriverShift, error)
	EndShift(ctx context.Context, shiftID uuid.UUID) error
	GetShiftsByDriver(ctx context.Context, driverID uuid.UUID, limit int) ([]*model.DriverShift, error)
}

type DriverEarningsRepository interface {
	UpsertDaily(ctx context.Context, earnings *model.DriverEarnings) error
	GetByDriverAndDate(ctx context.Context, driverID uuid.UUID, date string) (*model.DriverEarnings, error)
	GetByDriverAndDateRange(ctx context.Context, driverID uuid.UUID, from, to string) ([]*model.DriverEarnings, error)
}

type driverAvailabilityRepository struct {
	db     *pgxpool.Pool
	redis  *redis.Client
	logger *zerolog.Logger
}

func NewDriverAvailabilityRepository(db *pgxpool.Pool, redis *redis.Client, logger *zerolog.Logger) DriverAvailabilityRepository {
	return &driverAvailabilityRepository{db: db, redis: redis, logger: logger}
}

func (r *driverAvailabilityRepository) GetAvailability(ctx context.Context, driverID uuid.UUID) (*model.DriverAvailability, error) {
	// Try Redis first
	key := "driver:availability:" + driverID.String()
	data, err := r.redis.HGetAll(ctx, key).Result()
	if err == nil && len(data) > 0 {
		return r.parseAvailability(driverID, data)
	}

	// Fallback to PostgreSQL
	query := `SELECT driver_id, status, vehicle_id, vehicle_type, current_ride_id, updated_at FROM driver_availability WHERE driver_id = $1`
	avail := &model.DriverAvailability{}
	var rideID sql.NullString
	err = r.db.QueryRow(ctx, query, driverID).Scan(
		&avail.DriverID, &avail.Status, &avail.VehicleID, &avail.VehicleType,
		&rideID, &avail.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrDriverNotFound
		}
		return nil, err
	}
	if rideID.Valid {
		if id, err := uuid.Parse(rideID.String); err == nil {
			avail.CurrentRideID = &id
		}
	}

	// Cache in Redis
	r.cacheAvailability(ctx, avail)

	return avail, nil
}

func (r *driverAvailabilityRepository) SetAvailability(ctx context.Context, avail *model.DriverAvailability) error {
	avail.UpdatedAt = time.Now()

	query := `
		INSERT INTO driver_availability (driver_id, status, vehicle_id, vehicle_type, current_ride_id, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (driver_id) DO UPDATE SET
			status = EXCLUDED.status,
			vehicle_id = EXCLUDED.vehicle_id,
			vehicle_type = EXCLUDED.vehicle_type,
			current_ride_id = EXCLUDED.current_ride_id,
			updated_at = EXCLUDED.updated_at
	`
	var rideID *string
	if avail.CurrentRideID != nil {
		s := avail.CurrentRideID.String()
		rideID = &s
	}

	_, err := r.db.Exec(ctx, query,
		avail.DriverID, avail.Status, avail.VehicleID, avail.VehicleType, rideID, avail.UpdatedAt,
	)
	if err != nil {
		r.logger.Error().Err(err).Msg("failed to set availability")
		return err
	}

	// Update Redis cache
	r.cacheAvailability(ctx, avail)

	// Update Redis GEO for online drivers
	if avail.Status == "online" {
		// Location will be updated separately via location updates
	} else {
		// Remove from GEO when offline
		r.redis.ZRem(ctx, "drivers:online:"+avail.VehicleType, avail.DriverID.String())
	}

	return nil
}

func (r *driverAvailabilityRepository) UpdateStatus(ctx context.Context, driverID uuid.UUID, status model.DriverStatus, rideID *uuid.UUID) error {
	avail, err := r.GetAvailability(ctx, driverID)
	if err != nil {
		return err
	}

	// Validate state transitions
	if !isValidTransition(avail.Status, string(status)) {
		return ErrInvalidStatus
	}

	avail.Status = string(status)
	avail.CurrentRideID = rideID
	avail.UpdatedAt = time.Now()

	return r.SetAvailability(ctx, avail)
}

func (r *driverAvailabilityRepository) GetOnlineDrivers(ctx context.Context, vehicleType string) ([]*model.DriverAvailability, error) {
	// Use Redis GEO for efficient nearby search
	// This is a simplified version - in production use GEORADIUS
	key := "drivers:online:" + vehicleType
	driverIDs, err := r.redis.ZRange(ctx, key, 0, -1).Result()
	if err != nil {
		return nil, err
	}

	var drivers []*model.DriverAvailability
	for _, idStr := range driverIDs {
		id, _ := uuid.Parse(idStr)
		avail, err := r.GetAvailability(ctx, id)
		if err == nil {
			drivers = append(drivers, avail)
		}
	}
	return drivers, nil
}

func (r *driverAvailabilityRepository) cacheAvailability(ctx context.Context, avail *model.DriverAvailability) {
	key := "driver:availability:" + avail.DriverID.String()
	data := map[string]interface{}{
		"driver_id":      avail.DriverID.String(),
		"status":         avail.Status,
		"vehicle_id":     avail.VehicleID,
		"vehicle_type":   avail.VehicleType,
		"updated_at":     avail.UpdatedAt.Unix(),
	}
	if avail.CurrentRideID != nil {
		data["current_ride_id"] = avail.CurrentRideID.String()
	}
	r.redis.HSet(ctx, key, data)
	r.redis.Expire(ctx, key, 24*time.Hour)
}

func (r *driverAvailabilityRepository) parseAvailability(driverID uuid.UUID, data map[string]string) (*model.DriverAvailability, error) {
	avail := &model.DriverAvailability{DriverID: driverID}
	avail.Status = data["status"]
	avail.VehicleID = data["vehicle_id"]
	avail.VehicleType = data["vehicle_type"]
	if rideIDStr, ok := data["current_ride_id"]; ok && rideIDStr != "" {
		if id, err := uuid.Parse(rideIDStr); err == nil {
			avail.CurrentRideID = &id
		}
	}
	if updatedStr, ok := data["updated_at"]; ok {
		if ts, err := time.Parse(time.RFC3339, updatedStr); err == nil {
			avail.UpdatedAt = ts
		}
	}
	return avail, nil
}

func isValidTransition(from, to string) bool {
	validTransitions := map[string]map[string]bool{
		"offline":  {"online": true},
		"online":   {"offline": true, "on_trip": true},
		"on_trip":  {"online": true, "offline": true},
	}
	return validTransitions[from][to]
}

type driverLocationRepository struct {
	redis  *redis.Client
	logger *zerolog.Logger
}

func NewDriverLocationRepository(redis *redis.Client, logger *zerolog.Logger) DriverLocationRepository {
	return &driverLocationRepository{redis: redis, logger: logger}
}

func (r *driverLocationRepository) UpdateLocation(ctx context.Context, loc *model.DriverLocation) error {
	loc.Timestamp = time.Now()

	// Store in Redis hash for quick access
	key := "driver:location:" + loc.DriverID.String()
	data := map[string]interface{}{
		"latitude":  loc.Latitude,
		"longitude": loc.Longitude,
		"heading":   loc.Heading,
		"speed":     loc.Speed,
		"accuracy":  loc.Accuracy,
		"timestamp": loc.Timestamp.Unix(),
	}
	if err := r.redis.HSet(ctx, key, data).Err(); err != nil {
		return err
	}
	r.redis.Expire(ctx, key, 5*time.Minute)

	// Update GEO index for nearby search
	// Only index online drivers
	availKey := "driver:availability:" + loc.DriverID.String()
	status, _ := r.redis.HGet(ctx, availKey, "status").Result()
	if status == "online" {
		vehicleType, _ := r.redis.HGet(ctx, availKey, "vehicle_type").Result()
		geoKey := "drivers:online:" + vehicleType
		r.redis.GeoAdd(ctx, geoKey, &redis.GeoLocation{
			Name:      loc.DriverID.String(),
			Longitude: loc.Longitude,
			Latitude:  loc.Latitude,
		})
	} else {
		// Remove from all vehicle type GEO sets
		for _, vt := range []string{"sedan", "suv", "van", "bike"} {
			r.redis.ZRem(ctx, "drivers:online:"+vt, loc.DriverID.String())
		}
	}

	return nil
}

func (r *driverLocationRepository) GetLocation(ctx context.Context, driverID uuid.UUID) (*model.DriverLocation, error) {
	key := "driver:location:" + driverID.String()
	data, err := r.redis.HGetAll(ctx, key).Result()
	if err != nil || len(data) == 0 {
		return nil, ErrDriverNotFound
	}

	loc := &model.DriverLocation{DriverID: driverID}
	if latStr, ok := data["latitude"]; ok {
		loc.Latitude, _ = strToFloat64(latStr)
	}
	if lngStr, ok := data["longitude"]; ok {
		loc.Longitude, _ = strToFloat64(lngStr)
	}
	if headingStr, ok := data["heading"]; ok {
		loc.Heading, _ = strToFloat64(headingStr)
	}
	if speedStr, ok := data["speed"]; ok {
		loc.Speed, _ = strToFloat64(speedStr)
	}
	if accuracyStr, ok := data["accuracy"]; ok {
		loc.Accuracy, _ = strToFloat64(accuracyStr)
	}
	if tsStr, ok := data["timestamp"]; ok {
		if ts, err := strToInt64(tsStr); err == nil {
			loc.Timestamp = time.Unix(ts, 0)
		}
	}

	return loc, nil
}

func (r *driverLocationRepository) GetNearbyDrivers(ctx context.Context, lat, lng float64, radiusKm float64, vehicleType string, limit int) ([]*model.DriverLocation, error) {
	geoKey := "drivers:online:" + vehicleType

	// Use GEORADIUS to find nearby drivers
	locations, err := r.redis.GeoSearch(ctx, geoKey, &redis.GeoSearchQuery{
		Member:      "", // Search by coordinate
		Longitude:   lng,
		Latitude:    lat,
		Radius:      radiusKm,
		RadiusUnit:  "km",
		Count:       limit,
		Sort:        "ASC",
		WithCoord:   true,
		WithDist:    true,
	}).Result()

	if err != nil {
		r.logger.Error().Err(err).Msg("failed to search nearby drivers")
		return nil, err
	}

	var drivers []*model.DriverLocation
	for _, loc := range locations {
		driverID, _ := uuid.Parse(loc.Name)
		d := &model.DriverLocation{
			DriverID:  driverID,
			Latitude:  loc.Latitude,
			Longitude: loc.Longitude,
		}
		drivers = append(drivers, d)
	}

	return drivers, nil
}

func (r *driverLocationRepository) RemoveLocation(ctx context.Context, driverID uuid.UUID) error {
	key := "driver:location:" + driverID.String()
	r.redis.Del(ctx, key)

	// Remove from all GEO sets
	for _, vt := range []string{"sedan", "suv", "van", "bike"} {
		r.redis.ZRem(ctx, "drivers:online:"+vt, driverID.String())
	}

	return nil
}

func strToFloat64(s string) (float64, error) {
	var f float64
	_, err := scan(s, &f)
	return f, err
}

func strToInt64(s string) (int64, error) {
	var i int64
	_, err := scan(s, &i)
	return i, err
}

func scan(s string, dest interface{}) (int, error) {
	return 0, nil // Placeholder - use fmt.Sscan in real implementation
}

type rideAssignmentRepository struct {
	db     *pgxpool.Pool
	logger *zerolog.Logger
}

func NewRideAssignmentRepository(db *pgxpool.Pool, logger *zerolog.Logger) RideAssignmentRepository {
	return &rideAssignmentRepository{db: db, logger: logger}
}

func (r *rideAssignmentRepository) Create(ctx context.Context, a *model.RideAssignment) error {
	query := `
		INSERT INTO ride_assignments (id, ride_id, driver_id, status, assigned_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`
	_, err := r.db.Exec(ctx, query,
		a.ID, a.RideID, a.DriverID, a.Status, a.AssignedAt, a.ExpiresAt,
	)
	if err != nil {
		r.logger.Error().Err(err).Msg("failed to create ride assignment")
		return err
	}
	return nil
}

func (r *rideAssignmentRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.RideAssignment, error) {
	query := `SELECT id, ride_id, driver_id, status, assigned_at, responded_at, expires_at FROM ride_assignments WHERE id = $1`
	a := &model.RideAssignment{}
	var respondedAt sql.NullTime
	err := r.db.QueryRow(ctx, query, id).Scan(
		&a.ID, &a.RideID, &a.DriverID, &a.Status, &a.AssignedAt, &respondedAt, &a.ExpiresAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrAssignmentNotFound
		}
		return nil, err
	}
	if respondedAt.Valid {
		a.RespondedAt = &respondedAt.Time
	}
	return a, nil
}

func (r *rideAssignmentRepository) GetPendingByDriver(ctx context.Context, driverID uuid.UUID) ([]*model.RideAssignment, error) {
	query := `SELECT id, ride_id, driver_id, status, assigned_at, responded_at, expires_at FROM ride_assignments WHERE driver_id = $1 AND status = 'pending' AND expires_at > NOW() ORDER BY assigned_at`
	rows, err := r.db.Query(ctx, query, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var assignments []*model.RideAssignment
	for rows.Next() {
		a := &model.RideAssignment{}
		var respondedAt sql.NullTime
		if err := rows.Scan(&a.ID, &a.RideID, &a.DriverID, &a.Status, &a.AssignedAt, &respondedAt, &a.ExpiresAt); err != nil {
			return nil, err
		}
		if respondedAt.Valid {
			a.RespondedAt = &respondedAt.Time
		}
		assignments = append(assignments, a)
	}
	return assignments, nil
}

func (r *rideAssignmentRepository) GetPendingByRide(ctx context.Context, rideID uuid.UUID) ([]*model.RideAssignment, error) {
	query := `SELECT id, ride_id, driver_id, status, assigned_at, responded_at, expires_at FROM ride_assignments WHERE ride_id = $1 AND status = 'pending' AND expires_at > NOW() ORDER BY assigned_at`
	rows, err := r.db.Query(ctx, query, rideID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var assignments []*model.RideAssignment
	for rows.Next() {
		a := &model.RideAssignment{}
		var respondedAt sql.NullTime
		if err := rows.Scan(&a.ID, &a.RideID, &a.DriverID, &a.Status, &a.AssignedAt, &respondedAt, &a.ExpiresAt); err != nil {
			return nil, err
		}
		if respondedAt.Valid {
			a.RespondedAt = &respondedAt.Time
		}
		assignments = append(assignments, a)
	}
	return assignments, nil
}

func (r *rideAssignmentRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status string) error {
	query := `UPDATE ride_assignments SET status = $2, responded_at = $3 WHERE id = $1 AND status = 'pending'`
	result, err := r.db.Exec(ctx, query, id, status, time.Now())
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrAssignmentNotFound
	}
	return nil
}

func (r *rideAssignmentRepository) ExpireOldAssignments(ctx context.Context) (int64, error) {
	query := `UPDATE ride_assignments SET status = 'expired' WHERE status = 'pending' AND expires_at < NOW()`
	result, err := r.db.Exec(ctx, query)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}

type driverShiftRepository struct {
	db     *pgxpool.Pool
	logger *zerolog.Logger
}

func NewDriverShiftRepository(db *pgxpool.Pool, logger *zerolog.Logger) DriverShiftRepository {
	return &driverShiftRepository{db: db, logger: logger}
}

func (r *driverShiftRepository) Create(ctx context.Context, shift *model.DriverShift) error {
	query := `INSERT INTO driver_shifts (id, driver_id, started_at, total_online_sec, total_rides, total_earnings) VALUES ($1, $2, $3, $4, $5, $6)`
	_, err := r.db.Exec(ctx, query, shift.ID, shift.DriverID, shift.StartedAt, shift.TotalOnlineSec, shift.TotalRides, shift.TotalEarnings)
	return err
}

func (r *driverShiftRepository) GetActiveShift(ctx context.Context, driverID uuid.UUID) (*model.DriverShift, error) {
	query := `SELECT id, driver_id, started_at, ended_at, total_online_sec, total_rides, total_earnings FROM driver_shifts WHERE driver_id = $1 AND ended_at IS NULL`
	shift := &model.DriverShift{}
	var endedAt sql.NullTime
	err := r.db.QueryRow(ctx, query, driverID).Scan(
		&shift.ID, &shift.DriverID, &shift.StartedAt, &endedAt, &shift.TotalOnlineSec, &shift.TotalRides, &shift.TotalEarnings,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrDriverNotFound
		}
		return nil, err
	}
	if endedAt.Valid {
		shift.EndedAt = &endedAt.Time
	}
	return shift, nil
}

func (r *driverShiftRepository) EndShift(ctx context.Context, shiftID uuid.UUID) error {
	query := `UPDATE driver_shifts SET ended_at = $1 WHERE id = $2`
	_, err := r.db.Exec(ctx, query, time.Now(), shiftID)
	return err
}

func (r *driverShiftRepository) GetShiftsByDriver(ctx context.Context, driverID uuid.UUID, limit int) ([]*model.DriverShift, error) {
	query := `SELECT id, driver_id, started_at, ended_at, total_online_sec, total_rides, total_earnings FROM driver_shifts WHERE driver_id = $1 ORDER BY started_at DESC LIMIT $2`
	rows, err := r.db.Query(ctx, query, driverID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var shifts []*model.DriverShift
	for rows.Next() {
		shift := &model.DriverShift{}
		var endedAt sql.NullTime
		if err := rows.Scan(&shift.ID, &shift.DriverID, &shift.StartedAt, &endedAt, &shift.TotalOnlineSec, &shift.TotalRides, &shift.TotalEarnings); err != nil {
			return nil, err
		}
		if endedAt.Valid {
			shift.EndedAt = &endedAt.Time
		}
		shifts = append(shifts, shift)
	}
	return shifts, nil
}

type driverEarningsRepository struct {
	db     *pgxpool.Pool
	logger *zerolog.Logger
}

func NewDriverEarningsRepository(db *pgxpool.Pool, logger *zerolog.Logger) DriverEarningsRepository {
	return &driverEarningsRepository{db: db, logger: logger}
}

func (r *driverEarningsRepository) UpsertDaily(ctx context.Context, earnings *model.DriverEarnings) error {
	query := `
		INSERT INTO driver_earnings (driver_id, date, ride_count, gross_amount, platform_fee, net_amount, currency)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (driver_id, date) DO UPDATE SET
			ride_count = EXCLUDED.ride_count,
			gross_amount = EXCLUDED.gross_amount,
			platform_fee = EXCLUDED.platform_fee,
			net_amount = EXCLUDED.net_amount,
			currency = EXCLUDED.currency
	`
	_, err := r.db.Exec(ctx, query,
		earnings.DriverID, earnings.Date, earnings.RideCount,
		earnings.GrossAmount, earnings.PlatformFee, earnings.NetAmount, earnings.Currency,
	)
	return err
}

func (r *driverEarningsRepository) GetByDriverAndDate(ctx context.Context, driverID uuid.UUID, date string) (*model.DriverEarnings, error) {
	query := `SELECT driver_id, date, ride_count, gross_amount, platform_fee, net_amount, currency FROM driver_earnings WHERE driver_id = $1 AND date = $2`
	e := &model.DriverEarnings{}
	err := r.db.QueryRow(ctx, query, driverID, date).Scan(
		&e.DriverID, &e.Date, &e.RideCount, &e.GrossAmount, &e.PlatformFee, &e.NetAmount, &e.Currency,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrDriverNotFound
		}
		return nil, err
	}
	return e, nil
}

func (r *driverEarningsRepository) GetByDriverAndDateRange(ctx context.Context, driverID uuid.UUID, from, to string) ([]*model.DriverEarnings, error) {
	query := `SELECT driver_id, date, ride_count, gross_amount, platform_fee, net_amount, currency FROM driver_earnings WHERE driver_id = $1 AND date >= $2 AND date <= $3 ORDER BY date`
	rows, err := r.db.Query(ctx, query, driverID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var earnings []*model.DriverEarnings
	for rows.Next() {
		e := &model.DriverEarnings{}
		if err := rows.Scan(&e.DriverID, &e.Date, &e.RideCount, &e.GrossAmount, &e.PlatformFee, &e.NetAmount, &e.Currency); err != nil {
			return nil, err
		}
		earnings = append(earnings, e)
	}
	return earnings, nil
}