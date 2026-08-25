package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/ride-sharing/platform/services/rating-service/internal/model"
	"github.com/rs/zerolog"
)

var (
	ErrRatingNotFound       = errors.New("rating not found")
	ErrRatingAlreadyExists  = errors.New("rating already exists for this ride")
	ErrDriverProfileNotFound = errors.New("driver profile not found")
)

type RatingRepository interface {
	Create(ctx context.Context, rating *model.Rating) error
	GetByID(ctx context.Context, id uuid.UUID) (*model.Rating, error)
	GetByRideID(ctx context.Context, rideID uuid.UUID) (*model.Rating, error)
	GetByRaterID(ctx context.Context, raterID uuid.UUID, limit, offset int) ([]*model.Rating, int, error)
	GetByRateeID(ctx context.Context, rateeID uuid.UUID, limit, offset int) ([]*model.Rating, int, error)
	Update(ctx context.Context, rating *model.Rating) error
	List(ctx context.Context, status []model.RatingStatus, limit, offset int) ([]*model.Rating, int, error)
}

type DriverProfileRepository interface {
	GetByDriverID(ctx context.Context, driverID uuid.UUID) (*model.DriverProfile, error)
	Upsert(ctx context.Context, profile *model.DriverProfile) error
	GetTopDrivers(ctx context.Context, tier string, limit int) ([]*model.DriverProfile, error)
	GetLeaderboard(ctx context.Context, limit int) ([]*model.DriverProfile, error)
}

type RatingDisputeRepository interface {
	Create(ctx context.Context, dispute *model.RatingDispute) error
	GetByID(ctx context.Context, id uuid.UUID) (*model.RatingDispute, error)
	GetByRatingID(ctx context.Context, ratingID uuid.UUID) (*model.RatingDispute, error)
	GetByDisputerID(ctx context.Context, disputerID uuid.UUID, limit, offset int) ([]*model.RatingDispute, int, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status model.DisputeStatus, resolution string, resolvedBy uuid.UUID) error
	List(ctx context.Context, status []model.DisputeStatus, limit, offset int) ([]*model.RatingDispute, int, error)
}

type RatingEventRepository interface {
	Append(ctx context.Context, event *model.RatingEvent) error
	GetByEntityID(ctx context.Context, entityID uuid.UUID, entityType string, limit int) ([]*model.RatingEvent, error)
}

type ratingRepository struct {
	db     *pgxpool.Pool
	redis  *redis.Client
	logger *zerolog.Logger
}

func NewRatingRepository(db *pgxpool.Pool, redis *redis.Client, logger *zerolog.Logger) RatingRepository {
	return &ratingRepository{db: db, redis: redis, logger: logger}
}

func (r *ratingRepository) Create(ctx context.Context, rating *model.Rating) error {
	query := `
		INSERT INTO ratings (id, ride_id, rater_id, ratee_id, type, overall_rating, driving_rating, cleanliness_rating, 
			communication_rating, punctuality_rating, safety_rating, comment, status, submitted_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`
	_, err := r.db.Exec(ctx, query,
		rating.ID, rating.RideID, rating.RaterID, rating.RateeID, rating.Type,
		rating.OverallRating, rating.DrivingRating, rating.CleanlinessRating,
		rating.CommunicationRating, rating.PunctualityRating, rating.SafetyRating,
		rating.Comment, rating.Status, rating.SubmittedAt, rating.CreatedAt, rating.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrRatingAlreadyExists
		}
		r.logger.Error().Err(err).Msg("failed to create rating")
		return err
	}
	return nil
}

func (r *ratingRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.Rating, error) {
	query := `SELECT id, ride_id, rater_id, ratee_id, type, overall_rating, driving_rating, cleanliness_rating, 
		communication_rating, punctuality_rating, safety_rating, comment, status, submitted_at, created_at, updated_at 
		FROM ratings WHERE id = $1`
	rating := &model.Rating{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&rating.ID, &rating.RideID, &rating.RaterID, &rating.RateeID, &rating.Type,
		&rating.OverallRating, &rating.DrivingRating, &rating.CleanlinessRating,
		&rating.CommunicationRating, &rating.PunctualityRating, &rating.SafetyRating,
		&rating.Comment, &rating.Status, &rating.SubmittedAt, &rating.CreatedAt, &rating.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRatingNotFound
		}
		return nil, err
	}
	return rating, nil
}

func (r *ratingRepository) GetByRideID(ctx context.Context, rideID uuid.UUID) (*model.Rating, error) {
	query := `SELECT id, ride_id, rater_id, ratee_id, type, overall_rating, driving_rating, cleanliness_rating, 
		communication_rating, punctuality_rating, safety_rating, comment, status, submitted_at, created_at, updated_at 
		FROM ratings WHERE ride_id = $1`
	rating := &model.Rating{}
	err := r.db.QueryRow(ctx, query, rideID).Scan(
		&rating.ID, &rating.RideID, &rating.RaterID, &rating.RateeID, &rating.Type,
		&rating.OverallRating, &rating.DrivingRating, &rating.CleanlinessRating,
		&rating.CommunicationRating, &rating.PunctualityRating, &rating.SafetyRating,
		&rating.Comment, &rating.Status, &rating.SubmittedAt, &rating.CreatedAt, &rating.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRatingNotFound
		}
		return nil, err
	}
	return rating, nil
}

func (r *ratingRepository) GetByRaterID(ctx context.Context, raterID uuid.UUID, limit, offset int) ([]*model.Rating, int, error) {
	return r.listRatings(ctx, "rater_id = $1", []interface{}{raterID}, limit, offset)
}

func (r *ratingRepository) GetByRateeID(ctx context.Context, rateeID uuid.UUID, limit, offset int) ([]*model.Rating, int, error) {
	return r.listRatings(ctx, "ratee_id = $1", []interface{}{rateeID}, limit, offset)
}

func (r *ratingRepository) listRatings(ctx context.Context, whereClause string, args []interface{}, limit, offset int) ([]*model.Rating, int, error) {
	countQuery := "SELECT COUNT(*) FROM ratings WHERE " + whereClause
	var total int
	err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := `SELECT id, ride_id, rater_id, ratee_id, type, overall_rating, driving_rating, cleanliness_rating, 
		communication_rating, punctuality_rating, safety_rating, comment, status, submitted_at, created_at, updated_at 
		FROM ratings WHERE ` + whereClause + ` ORDER BY created_at DESC LIMIT $` + string(rune(len(args)+1)) + ` OFFSET $` + string(rune(len(args)+2))
	args = append(args, limit, offset)
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var ratings []*model.Rating
	for rows.Next() {
		rating := &model.Rating{}
		if err := rows.Scan(
			&rating.ID, &rating.RideID, &rating.RaterID, &rating.RateeID, &rating.Type,
			&rating.OverallRating, &rating.DrivingRating, &rating.CleanlinessRating,
			&rating.CommunicationRating, &rating.PunctualityRating, &rating.SafetyRating,
			&rating.Comment, &rating.Status, &rating.SubmittedAt, &rating.CreatedAt, &rating.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		ratings = append(ratings, rating)
	}
	return ratings, total, nil
}

func (r *ratingRepository) Update(ctx context.Context, rating *model.Rating) error {
	query := `
		UPDATE ratings SET overall_rating = $2, driving_rating = $3, cleanliness_rating = $4,
			communication_rating = $4, punctuality_rating = $5, safety_rating = $6,
			comment = $7, status = $8, submitted_at = $9, updated_at = $10
		WHERE id = $1`
	result, err := r.db.Exec(ctx, query,
		rating.ID, rating.OverallRating, rating.DrivingRating, rating.CleanlinessRating,
		rating.CommunicationRating, rating.PunctualityRating, rating.SafetyRating,
		rating.Comment, rating.Status, rating.SubmittedAt, time.Now(),
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrRatingNotFound
	}
	return nil
}

func (r *ratingRepository) List(ctx context.Context, statuses []model.RatingStatus, limit, offset int) ([]*model.Rating, int, error) {
	var args []interface{}
	query := `SELECT id, ride_id, rater_id, ratee_id, type, overall_rating, driving_rating, cleanliness_rating, 
		communication_rating, punctuality_rating, safety_rating, comment, status, submitted_at, created_at, updated_at 
		FROM ratings`
	if len(statuses) > 0 {
		query += ` WHERE status = ANY($1)`
		args = append(args, statuses)
	}
	query += ` ORDER BY created_at DESC LIMIT $` + string(rune(len([]interface{}{}) + 1)) + ` OFFSET $` + string(rune(len([]interface{}{}) + 2))
	args = append(args, limit, offset)
	return r.listRatings(ctx, "", args, limit, offset)
}

type driverProfileRepository struct {
	db     *pgxpool.Pool
	redis  *redis.Client
	logger *zerolog.Logger
}

func NewDriverProfileRepository(db *pgxpool.Pool, redis *redis.Client, logger *zerolog.Logger) DriverProfileRepository {
	return &driverProfileRepository{db: db, redis: redis, logger: logger}
}

func (r *driverProfileRepository) GetByDriverID(ctx context.Context, driverID uuid.UUID) (*model.DriverProfile, error) {
	query := `SELECT driver_id, current_tier, overall_rating, total_ratings, driving_avg, cleanliness_avg, 
		communication_avg, punctuality_avg, safety_avg, completed_rides, cancelled_rides, last_calculated, created_at, updated_at 
		FROM driver_profiles WHERE driver_id = $1`
	profile := &model.DriverProfile{}
	err := r.db.QueryRow(ctx, query, driverID).Scan(
		&profile.DriverID, &profile.CurrentTier, &profile.OverallRating, &profile.TotalRatings,
		&profile.DrivingAvg, &profile.CleanlinessAvg, &profile.CommunicationAvg,
		&profile.PunctualityAvg, &profile.SafetyAvg, &profile.CompletedRides,
		&profile.CancelledRides, &profile.LastCalculated, &profile.CreatedAt, &profile.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrDriverProfileNotFound
		}
		return nil, err
	}
	return profile, nil
}

func (r *driverProfileRepository) Upsert(ctx context.Context, profile *model.DriverProfile) error {
	query := `
		INSERT INTO driver_profiles (driver_id, current_tier, overall_rating, total_ratings, driving_avg, cleanliness_avg, 
			communication_avg, punctuality_avg, safety_avg, completed_rides, cancelled_rides, last_calculated, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (driver_id) DO UPDATE SET
			current_tier = EXCLUDED.current_tier,
			overall_rating = EXCLUDED.overall_rating,
			total_ratings = EXCLUDED.total_ratings,
			driving_avg = EXCLUDED.driving_avg,
			cleanliness_avg = EXCLUDED.cleanliness_avg,
			communication_avg = EXCLUDED.communication_avg,
			punctuality_avg = EXCLUDED.punctuality_avg,
			safety_avg = EXCLUDED.safety_avg,
			completed_rides = EXCLUDED.completed_rides,
			cancelled_rides = EXCLUDED.cancelled_rides,
			last_calculated = EXCLUDED.last_calculated,
			updated_at = EXCLUDED.updated_at`
	_, err := r.db.Exec(ctx, query,
		profile.DriverID, profile.CurrentTier, profile.OverallRating, profile.TotalRatings,
		profile.DrivingAvg, profile.CleanlinessAvg, profile.CommunicationAvg,
		profile.PunctualityAvg, profile.SafetyAvg, profile.CompletedRides,
		profile.CancelledRides, profile.LastCalculated, profile.CreatedAt, profile.UpdatedAt,
	)
	return err
}

func (r *driverProfileRepository) GetTopDrivers(ctx context.Context, tier string, limit int) ([]*model.DriverProfile, error) {
	query := `SELECT driver_id, current_tier, overall_rating, total_ratings, driving_avg, cleanliness_avg, 
		communication_avg, punctuality_avg, safety_avg, completed_rides, cancelled_rides, last_calculated, created_at, updated_at 
		FROM driver_profiles WHERE current_tier = $1 ORDER BY overall_rating DESC LIMIT $2`
	rows, err := r.db.Query(ctx, query, tier, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var profiles []*model.DriverProfile
	for rows.Next() {
		profile := &model.DriverProfile{}
		if err := rows.Scan(
			&profile.DriverID, &profile.CurrentTier, &profile.OverallRating, &profile.TotalRatings,
			&profile.DrivingAvg, &profile.CleanlinessAvg, &profile.CommunicationAvg,
			&profile.PunctualityAvg, &profile.SafetyAvg, &profile.CompletedRides,
			&profile.CancelledRides, &profile.LastCalculated, &profile.CreatedAt, &profile.UpdatedAt,
		); err != nil {
			return nil, err
		}
		profiles = append(profiles, profile)
	}
	return profiles, nil
}

func (r *driverProfileRepository) GetLeaderboard(ctx context.Context, limit int) ([]*model.DriverProfile, error) {
	query := `SELECT driver_id, current_tier, overall_rating, total_ratings, driving_avg, cleanliness_avg, 
		communication_avg, punctuality_avg, safety_avg, completed_rides, cancelled_rides, last_calculated, created_at, updated_at 
		FROM driver_profiles ORDER BY overall_rating DESC, total_ratings DESC LIMIT $1`
	rows, err := r.db.Query(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var profiles []*model.DriverProfile
	for rows.Next() {
		profile := &model.DriverProfile{}
		if err := rows.Scan(
			&profile.DriverID, &profile.CurrentTier, &profile.OverallRating, &profile.TotalRatings,
			&profile.DrivingAvg, &profile.CleanlinessAvg, &profile.CommunicationAvg,
			&profile.PunctualityAvg, &profile.SafetyAvg, &profile.CompletedRides,
			&profile.CancelledRides, &profile.LastCalculated, &profile.CreatedAt, &profile.UpdatedAt,
		); err != nil {
			return nil, err
		}
		profiles = append(profiles, profile)
	}
	return profiles, nil
}

type ratingDisputeRepository struct {
	db     *pgxpool.Pool
	logger *zerolog.Logger
}

func NewRatingDisputeRepository(db *pgxpool.Pool, logger *zerolog.Logger) RatingDisputeRepository {
	return &ratingDisputeRepository{db: db, logger: logger}
}

func (r *ratingDisputeRepository) Create(ctx context.Context, dispute *model.RatingDispute) error {
	query := `INSERT INTO rating_disputes (id, rating_id, disputer_id, reason, evidence, status, created_at, updated_at) 
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	_, err := r.db.Exec(ctx, query,
		dispute.ID, dispute.RatingID, dispute.DisputerID, dispute.Reason, dispute.Evidence,
		dispute.Status, dispute.CreatedAt, dispute.UpdatedAt,
	)
	return err
}

func (r *ratingDisputeRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.RatingDispute, error) {
	query := `SELECT id, rating_id, disputer_id, reason, evidence, status, resolution, resolved_by, resolved_at, created_at, updated_at FROM rating_disputes WHERE id = $1`
	dispute := &model.RatingDispute{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&dispute.ID, &dispute.RatingID, &dispute.DisputerID, &dispute.Reason, &dispute.Evidence,
		&dispute.Status, &dispute.Resolution, &dispute.ResolvedBy, &dispute.ResolvedAt,
		&dispute.CreatedAt, &dispute.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRatingNotFound
		}
		return nil, err
	}
	return dispute, nil
}

func (r *ratingDisputeRepository) GetByRatingID(ctx context.Context, ratingID uuid.UUID) (*model.RatingDispute, error) {
	query := `SELECT id, rating_id, disputer_id, reason, evidence, status, resolution, resolved_by, resolved_at, created_at, updated_at FROM rating_disputes WHERE rating_id = $1`
	dispute := &model.RatingDispute{}
	err := r.db.QueryRow(ctx, query, ratingID).Scan(
		&dispute.ID, &dispute.RatingID, &dispute.DisputerID, &dispute.Reason, &dispute.Evidence,
		&dispute.Status, &dispute.Resolution, &dispute.ResolvedBy, &dispute.ResolvedAt,
		&dispute.CreatedAt, &dispute.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRatingNotFound
		}
		return nil, err
	}
	return dispute, nil
}

func (r *ratingDisputeRepository) GetByDisputerID(ctx context.Context, disputerID uuid.UUID, limit, offset int) ([]*model.RatingDispute, int, error) {
	countQuery := `SELECT COUNT(*) FROM rating_disputes WHERE disputer_id = $1`
	var total int
	err := r.db.QueryRow(ctx, countQuery, disputerID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := `SELECT id, rating_id, disputer_id, reason, evidence, status, resolution, resolved_by, resolved_at, created_at, updated_at FROM rating_disputes WHERE disputer_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`
	rows, err := r.db.Query(ctx, query, disputerID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var disputes []*model.RatingDispute
	for rows.Next() {
		dispute := &model.RatingDispute{}
		if err := rows.Scan(&dispute.ID, &dispute.RatingID, &dispute.DisputerID, &dispute.Reason, &dispute.Evidence, &dispute.Status, &dispute.Resolution, &dispute.ResolvedBy, &dispute.ResolvedAt, &dispute.CreatedAt, &dispute.UpdatedAt); err != nil {
			return nil, 0, err
		}
		disputes = append(disputes, dispute)
	}
	return disputes, total, nil
}

func (r *ratingDisputeRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status model.DisputeStatus, resolution string, resolvedBy uuid.UUID) error {
	query := `UPDATE rating_disputes SET status = $2, resolution = $3, resolved_by = $4, resolved_at = $5, updated_at = $5 WHERE id = $1`
	now := time.Now()
	result, err := r.db.Exec(ctx, query, id, status, resolution, resolvedBy, now)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrRatingNotFound
	}
	return nil
}

func (r *ratingDisputeRepository) List(ctx context.Context, statuses []model.DisputeStatus, limit, offset int) ([]*model.RatingDispute, int, error) {
	var args []interface{}
	query := `SELECT id, rating_id, disputer_id, reason, evidence, status, resolution, resolved_by, resolved_at, created_at, updated_at FROM rating_disputes`
	if len(statuses) > 0 {
		query += ` WHERE status = ANY($1)`
		args = append(args, statuses)
	}
	query += ` ORDER BY created_at DESC LIMIT $` + string(rune(len([]interface{}{})+1)) + ` OFFSET $` + string(rune(len([]interface{}{})+2))
	args = append(args, limit, offset)
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var disputes []*model.RatingDispute
	for rows.Next() {
		dispute := &model.RatingDispute{}
		if err := rows.Scan(&dispute.ID, &dispute.RatingID, &dispute.DisputerID, &dispute.Reason, &dispute.Evidence, &dispute.Status, &dispute.Resolution, &dispute.ResolvedBy, &dispute.ResolvedAt, &dispute.CreatedAt, &dispute.UpdatedAt); err != nil {
			return nil, 0, err
		}
		disputes = append(disputes, dispute)
	}

	countQuery := `SELECT COUNT(*) FROM rating_disputes`
	if len(statuses) > 0 {
		countQuery += ` WHERE status = ANY($1)`
	}
	var total int
	if err := r.db.QueryRow(ctx, countQuery, statuses).Scan(&total); err != nil {
		return nil, 0, err
	}
	return disputes, total, nil
}

type ratingEventRepository struct {
	db     *pgxpool.Pool
	logger *zerolog.Logger
}

func NewRatingEventRepository(db *pgxpool.Pool, logger *zerolog.Logger) RatingEventRepository {
	return &ratingEventRepository{db: db, logger: logger}
}

func (r *ratingEventRepository) Append(ctx context.Context, event *model.RatingEvent) error {
	query := `INSERT INTO rating_events (id, event_type, payload, created_at) VALUES ($1, $2, $3, $4)`
	_, err := r.db.Exec(ctx, query, event.ID, event.EventType, event.Payload, event.Timestamp)
	return err
}

func (r *ratingEventRepository) GetByEntityID(ctx context.Context, entityID uuid.UUID, entityType string, limit int) ([]*model.RatingEvent, error) {
	query := `SELECT id, event_type, payload, created_at FROM rating_events WHERE (payload->>'entity_id')::uuid = $1 AND payload->>'entity_type' = $2 ORDER BY created_at DESC LIMIT $1`
	rows, err := r.db.Query(ctx, query, entityID, entityType, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []*model.RatingEvent
	for rows.Next() {
		event := &model.RatingEvent{}
		if err := rows.Scan(&event.ID, &event.EventType, &event.Payload, &event.Timestamp); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgx.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}