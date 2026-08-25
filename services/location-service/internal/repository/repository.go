package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/ride-sharing/platform/services/location-service/internal/model"
	"github.com/rs/zerolog"
)

var (
	ErrSubscriptionNotFound = errors.New("subscription not found")
	ErrDriverNotFound       = errors.New("driver not found")
)

type LocationRepository interface {
	UpdateDriverLocation(ctx context.Context, loc *model.DriverLocation) error
	GetDriverLocation(ctx context.Context, driverID uuid.UUID) (*model.DriverLocation, error)
	GetNearbyDrivers(ctx context.Context, lat, lng float64, radiusKm float64, vehicleType string, limit int) ([]*model.DriverLocation, error)
	RemoveDriverLocation(ctx context.Context, driverID uuid.UUID) error
}

type TrackingRepository interface {
	CreateSubscription(ctx context.Context, sub *model.LocationSubscription) error
	GetSubscription(ctx context.Context, subscriptionID uuid.UUID) (*model.LocationSubscription, error)
	GetActiveSubscriptions(ctx context.Context, rideID uuid.UUID) ([]*model.LocationSubscription, error)
	DeactivateSubscription(ctx context.Context, subscriptionID uuid.UUID) error
	CleanExpiredSubscriptions(ctx context.Context) (int64, error)
}

type RideTrackingRepository interface {
	UpdateTracking(ctx context.Context, tracking *model.RideTracking) error
	GetTracking(ctx context.Context, rideID uuid.UUID) (*model.RideTracking, error)
}

type locationRepository struct {
	redis  *redis.Client
	logger *zerolog.Logger
}

func NewLocationRepository(redis *redis.Client, logger *zerolog.Logger) LocationRepository {
	return &locationRepository{redis: redis, logger: logger}
}

func (r *locationRepository) UpdateDriverLocation(ctx context.Context, loc *model.DriverLocation) error {
	loc.Timestamp = time.Now()

	// Store in Redis hash for quick access
	key := "driver:location:" + loc.DriverID.String()
	data := map[string]interface{}{
		"latitude":  loc.Latitude,
		"longitude": loc.Longitude,
		"heading":   loc.Heading,
		"speed":     loc.Speed,
		"accuracy":  loc.Accuracy,
		"timestamp": loc.Timestamp.UnixMilli(),
	}
	if err := r.redis.HSet(ctx, key, data).Err(); err != nil {
		return err
	}
	r.redis.Expire(ctx, key, 5*time.Minute)

	// Update GEO index for nearby search (only if driver is online)
	// The driver's online status is checked in driver-service
	// Here we just update the location in all vehicle type GEO sets
	// The driver-service will handle adding/removing from GEO sets when status changes
	
	// Store in Redis Stream for real-time broadcasting
	streamKey := "location:updates"
	r.redis.XAdd(ctx, &redis.XAddArgs{
		Stream: streamKey,
		Values: map[string]interface{}{
			"driver_id":  loc.DriverID.String(),
			"latitude":   loc.Latitude,
			"longitude":  loc.Longitude,
			"heading":    loc.Heading,
			"speed":      loc.Speed,
			"accuracy":   loc.Accuracy,
			"timestamp":  loc.Timestamp.UnixMilli(),
		},
		MaxLen: 10000,
	})

	return nil
}

func (r *locationRepository) GetDriverLocation(ctx context.Context, driverID uuid.UUID) (*model.DriverLocation, error) {
	key := "driver:location:" + driverID.String()
	data, err := r.redis.HGetAll(ctx, key).Result()
	if err != nil || len(data) == 0 {
		return nil, ErrDriverNotFound
	}

	loc := &model.DriverLocation{DriverID: driverID}
	if latStr, ok := data["latitude"]; ok {
		loc.Latitude = parseFloat64(latStr)
	}
	if lngStr, ok := data["longitude"]; ok {
		loc.Longitude = parseFloat64(lngStr)
	}
	if headingStr, ok := data["heading"]; ok {
		loc.Heading = parseFloat64(headingStr)
	}
	if speedStr, ok := data["speed"]; ok {
		loc.Speed = parseFloat64(speedStr)
	}
	if accuracyStr, ok := data["accuracy"]; ok {
		loc.Accuracy = parseFloat64(accuracyStr)
	}
	if tsStr, ok := data["timestamp"]; ok {
		if ts, err := parseInt64(tsStr); err == nil {
			loc.Timestamp = time.UnixMilli(ts)
		}
	}

	return loc, nil
}

func (r *locationRepository) GetNearbyDrivers(ctx context.Context, lat, lng float64, radiusKm float64, vehicleType string, limit int) ([]*model.DriverLocation, error) {
	// This is a simplified implementation
	// In production, the driver-service maintains the GEO index
	// This service reads from the GEO index for broadcasting
	
	geoKey := "drivers:online:" + vehicleType
	
	locations, err := r.redis.GeoSearch(ctx, geoKey, &redis.GeoSearchQuery{
		Longitude:  lng,
		Latitude:   lat,
		Radius:     radiusKm,
		RadiusUnit: "km",
		Count:      limit,
		Sort:       "ASC",
		WithCoord:  true,
		WithDist:   true,
	}).Result()

	if err != nil {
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

func (r *locationRepository) RemoveDriverLocation(ctx context.Context, driverID uuid.UUID) error {
	key := "driver:location:" + driverID.String()
	r.redis.Del(ctx, key)
	return nil
}

type trackingRepository struct {
	redis  *redis.Client
	logger *zerolog.Logger
}

func NewTrackingRepository(redis *redis.Client, logger *zerolog.Logger) TrackingRepository {
	return &trackingRepository{redis: redis, logger: logger}
}

func (r *trackingRepository) CreateSubscription(ctx context.Context, sub *model.LocationSubscription) error {
	key := "subscription:" + sub.ID.String()
	data := map[string]interface{}{
		"id":          sub.ID.String(),
		"user_id":     sub.UserID.String(),
		"user_type":   sub.UserType,
		"ride_id":     sub.RideID.String(),
		"created_at":  sub.CreatedAt.UnixMilli(),
		"expires_at":  sub.ExpiresAt.UnixMilli(),
		"active":      "true",
	}
	if err := r.redis.HSet(ctx, key, data).Err(); err != nil {
		return err
	}
	
	// Add to ride's subscription set
	rideKey := "ride:subscriptions:" + sub.RideID.String()
	r.redis.SAdd(ctx, rideKey, sub.ID.String())
	
	// Set TTL
	r.redis.Expire(ctx, key, time.Until(sub.ExpiresAt)+time.Hour)
	r.redis.Expire(ctx, rideKey, time.Until(sub.ExpiresAt)+time.Hour)
	
	return nil
}

func (r *trackingRepository) GetSubscription(ctx context.Context, subscriptionID uuid.UUID) (*model.LocationSubscription, error) {
	key := "subscription:" + subscriptionID.String()
	data, err := r.redis.HGetAll(ctx, key).Result()
	if err != nil || len(data) == 0 {
		return nil, ErrSubscriptionNotFound
	}

	sub := &model.LocationSubscription{ID: subscriptionID}
	sub.UserID, _ = uuid.Parse(data["user_id"])
	sub.UserType = data["user_type"]
	sub.RideID, _ = uuid.Parse(data["ride_id"])
	sub.Active = data["active"] == "true"
	
	if tsStr, ok := data["created_at"]; ok {
		if ts, err := parseInt64(tsStr); err == nil {
			sub.CreatedAt = time.UnixMilli(ts)
		}
	}
	if tsStr, ok := data["expires_at"]; ok {
		if ts, err := parseInt64(tsStr); err == nil {
			sub.ExpiresAt = time.UnixMilli(ts)
		}
	}

	return sub, nil
}

func (r *trackingRepository) GetActiveSubscriptions(ctx context.Context, rideID uuid.UUID) ([]*model.LocationSubscription, error) {
	rideKey := "ride:subscriptions:" + rideID.String()
	subIDs, err := r.redis.SMembers(ctx, rideKey).Result()
	if err != nil {
		return nil, err
	}

	var subscriptions []*model.LocationSubscription
	for _, idStr := range subIDs {
		subID, _ := uuid.Parse(idStr)
		sub, err := r.GetSubscription(ctx, subID)
		if err == nil && sub.Active && time.Now().Before(sub.ExpiresAt) {
			subscriptions = append(subscriptions, sub)
		}
	}

	return subscriptions, nil
}

func (r *trackingRepository) DeactivateSubscription(ctx context.Context, subscriptionID uuid.UUID) error {
	key := "subscription:" + subscriptionID.String()
	return r.redis.HSet(ctx, key, "active", "false").Err()
}

func (r *trackingRepository) CleanExpiredSubscriptions(ctx context.Context) (int64, error) {
	// This would scan all subscription keys and remove expired ones
	// For production, use a scheduled job with SCAN
	return 0, nil
}

type rideTrackingRepository struct {
	redis  *redis.Client
	logger *zerolog.Logger
}

func NewRideTrackingRepository(redis *redis.Client, logger *zerolog.Logger) RideTrackingRepository {
	return &rideTrackingRepository{redis: redis, logger: logger}
}

func (r *rideTrackingRepository) UpdateTracking(ctx context.Context, tracking *model.RideTracking) error {
	key := "ride:tracking:" + tracking.RideID.String()
	data := map[string]interface{}{
		"ride_id":          tracking.RideID.String(),
		"driver_id":        tracking.DriverID.String(),
		"driver_lat":       tracking.DriverLat,
		"driver_lng":       tracking.DriverLng,
		"driver_heading":   tracking.DriverHeading,
		"driver_speed":     tracking.DriverSpeed,
		"eta_seconds":      tracking.ETASeconds,
		"status":           tracking.Status,
		"updated_at":       tracking.UpdatedAt.UnixMilli(),
	}
	if err := r.redis.HSet(ctx, key, data).Err(); err != nil {
		return err
	}
	r.redis.Expire(ctx, key, 24*time.Hour)
	return nil
}

func (r *rideTrackingRepository) GetTracking(ctx context.Context, rideID uuid.UUID) (*model.RideTracking, error) {
	key := "ride:tracking:" + rideID.String()
	data, err := r.redis.HGetAll(ctx, key).Result()
	if err != nil || len(data) == 0 {
		return nil, ErrDriverNotFound
	}

	tracking := &model.RideTracking{RideID: rideID}
	tracking.DriverID, _ = uuid.Parse(data["driver_id"])
	tracking.DriverLat = parseFloat64(data["driver_lat"])
	tracking.DriverLng = parseFloat64(data["driver_lng"])
	tracking.DriverHeading = parseFloat64(data["driver_heading"])
	tracking.DriverSpeed = parseFloat64(data["driver_speed"])
	tracking.ETASeconds = parseInt(data["eta_seconds"])
	tracking.Status = data["status"]
	
	if tsStr, ok := data["updated_at"]; ok {
		if ts, err := parseInt64(tsStr); err == nil {
			tracking.UpdatedAt = time.UnixMilli(ts)
		}
	}

	return tracking, nil
}

func parseFloat64(s string) float64 {
	var f float64
	// Simplified - use strconv.ParseFloat in real implementation
	return f
}

func parseInt64(s string) (int64, error) {
	var i int64
	// Simplified - use strconv.ParseInt in real implementation
	return i, nil
}

func parseInt(s string) int {
	var i int
	// Simplified - use strconv.Atoi in real implementation
	return i
}