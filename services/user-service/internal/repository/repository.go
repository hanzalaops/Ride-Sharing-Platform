package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ride-sharing/platform/services/user-service/internal/model"
	"github.com/rs/zerolog"
)

var (
	ErrCustomerNotFound     = errors.New("customer not found")
	ErrDriverNotFound       = errors.New("driver profile not found")
	ErrCustomerExists       = errors.New("customer profile already exists")
	ErrDriverExists         = errors.New("driver profile already exists")
	ErrPreferencesNotFound  = errors.New("preferences not found")
)

type CustomerRepository interface {
	Create(ctx context.Context, c *model.Customer) error
	GetByUserID(ctx context.Context, userID uuid.UUID) (*model.Customer, error)
	GetByID(ctx context.Context, id uuid.UUID) (*model.Customer, error)
	Update(ctx context.Context, c *model.Customer) error
	Delete(ctx context.Context, userID uuid.UUID) error
	List(ctx context.Context, limit, offset int) ([]*model.Customer, int, error)
}

type DriverRepository interface {
	Create(ctx context.Context, d *model.DriverProfile) error
	GetByUserID(ctx context.Context, userID uuid.UUID) (*model.DriverProfile, error)
	GetByID(ctx context.Context, id uuid.UUID) (*model.DriverProfile, error)
	Update(ctx context.Context, d *model.DriverProfile) error
	UpdateVerificationStatus(ctx context.Context, userID uuid.UUID, status string) error
	List(ctx context.Context, limit, offset int, status string) ([]*model.DriverProfile, int, error)
}

type PreferencesRepository interface {
	GetByUserID(ctx context.Context, userID uuid.UUID) (*model.CustomerPreferences, error)
	Upsert(ctx context.Context, p *model.CustomerPreferences) error
}

type customerRepository struct {
	db     *pgxpool.Pool
	logger *zerolog.Logger
}

func NewCustomerRepository(db *pgxpool.Pool, logger *zerolog.Logger) CustomerRepository {
	return &customerRepository{db: db, logger: logger}
}

func (r *customerRepository) Create(ctx context.Context, c *model.Customer) error {
	query := `
		INSERT INTO customers (id, user_id, first_name, last_name, phone, avatar_url, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	_, err := r.db.Exec(ctx, query,
		c.ID, c.UserID, c.FirstName, c.LastName, c.Phone, c.AvatarURL,
		c.CreatedAt, c.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrCustomerExists
		}
		r.logger.Error().Err(err).Msg("failed to create customer")
		return err
	}
	return nil
}

func (r *customerRepository) GetByUserID(ctx context.Context, userID uuid.UUID) (*model.Customer, error) {
	query := `SELECT id, user_id, first_name, last_name, phone, avatar_url, created_at, updated_at FROM customers WHERE user_id = $1`
	c := &model.Customer{}
	err := r.db.QueryRow(ctx, query, userID).Scan(
		&c.ID, &c.UserID, &c.FirstName, &c.LastName, &c.Phone, &c.AvatarURL,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrCustomerNotFound
		}
		r.logger.Error().Err(err).Str("user_id", userID.String()).Msg("failed to get customer by user_id")
		return nil, err
	}
	return c, nil
}

func (r *customerRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.Customer, error) {
	query := `SELECT id, user_id, first_name, last_name, phone, avatar_url, created_at, updated_at FROM customers WHERE id = $1`
	c := &model.Customer{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&c.ID, &c.UserID, &c.FirstName, &c.LastName, &c.Phone, &c.AvatarURL,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrCustomerNotFound
		}
		r.logger.Error().Err(err).Str("id", id.String()).Msg("failed to get customer by id")
		return nil, err
	}
	return c, nil
}

func (r *customerRepository) Update(ctx context.Context, c *model.Customer) error {
	query := `
		UPDATE customers SET first_name = $2, last_name = $3, phone = $4, avatar_url = $5, updated_at = $6
		WHERE user_id = $1
	`
	result, err := r.db.Exec(ctx, query,
		c.UserID, c.FirstName, c.LastName, c.Phone, c.AvatarURL, time.Now(),
	)
	if err != nil {
		r.logger.Error().Err(err).Str("user_id", c.UserID.String()).Msg("failed to update customer")
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrCustomerNotFound
	}
	return nil
}

func (r *customerRepository) Delete(ctx context.Context, userID uuid.UUID) error {
	query := `DELETE FROM customers WHERE user_id = $1`
	result, err := r.db.Exec(ctx, query, userID)
	if err != nil {
		r.logger.Error().Err(err).Str("user_id", userID.String()).Msg("failed to delete customer")
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrCustomerNotFound
	}
	return nil
}

func (r *customerRepository) List(ctx context.Context, limit, offset int) ([]*model.Customer, int, error) {
	countQuery := `SELECT COUNT(*) FROM customers`
	var total int
	err := r.db.QueryRow(ctx, countQuery).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := `SELECT id, user_id, first_name, last_name, phone, avatar_url, created_at, updated_at FROM customers ORDER BY created_at DESC LIMIT $1 OFFSET $2`
	rows, err := r.db.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var customers []*model.Customer
	for rows.Next() {
		c := &model.Customer{}
		if err := rows.Scan(&c.ID, &c.UserID, &c.FirstName, &c.LastName, &c.Phone, &c.AvatarURL, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, 0, err
		}
		customers = append(customers, c)
	}
	return customers, total, nil
}

type driverRepository struct {
	db     *pgxpool.Pool
	logger *zerolog.Logger
}

func NewDriverRepository(db *pgxpool.Pool, logger *zerolog.Logger) DriverRepository {
	return &driverRepository{db: db, logger: logger}
}

func (r *driverRepository) Create(ctx context.Context, d *model.DriverProfile) error {
	query := `
		INSERT INTO driver_profiles (id, user_id, license_number, license_expiry, vehicle_id, vehicle_type, vehicle_plate, vehicle_color, vehicle_year, verification_status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	`
	_, err := r.db.Exec(ctx, query,
		d.ID, d.UserID, d.LicenseNumber, d.LicenseExpiry, d.VehicleID, d.VehicleType,
		d.VehiclePlate, d.VehicleColor, d.VehicleYear, d.VerificationStatus,
		d.CreatedAt, d.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrDriverExists
		}
		r.logger.Error().Err(err).Msg("failed to create driver profile")
		return err
	}
	return nil
}

func (r *driverRepository) GetByUserID(ctx context.Context, userID uuid.UUID) (*model.DriverProfile, error) {
	query := `SELECT id, user_id, license_number, license_expiry, vehicle_id, vehicle_type, vehicle_plate, vehicle_color, vehicle_year, verification_status, created_at, updated_at FROM driver_profiles WHERE user_id = $1`
	d := &model.DriverProfile{}
	err := r.db.QueryRow(ctx, query, userID).Scan(
		&d.ID, &d.UserID, &d.LicenseNumber, &d.LicenseExpiry, &d.VehicleID, &d.VehicleType,
		&d.VehiclePlate, &d.VehicleColor, &d.VehicleYear, &d.VerificationStatus,
		&d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrDriverNotFound
		}
		r.logger.Error().Err(err).Str("user_id", userID.String()).Msg("failed to get driver by user_id")
		return nil, err
	}
	return d, nil
}

func (r *driverRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.DriverProfile, error) {
	query := `SELECT id, user_id, license_number, license_expiry, vehicle_id, vehicle_type, vehicle_plate, vehicle_color, vehicle_year, verification_status, created_at, updated_at FROM driver_profiles WHERE id = $1`
	d := &model.DriverProfile{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&d.ID, &d.UserID, &d.LicenseNumber, &d.LicenseExpiry, &d.VehicleID, &d.VehicleType,
		&d.VehiclePlate, &d.VehicleColor, &d.VehicleYear, &d.VerificationStatus,
		&d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrDriverNotFound
		}
		r.logger.Error().Err(err).Str("id", id.String()).Msg("failed to get driver by id")
		return nil, err
	}
	return d, nil
}

func (r *driverRepository) Update(ctx context.Context, d *model.DriverProfile) error {
	query := `
		UPDATE driver_profiles SET 
			license_number = $2, license_expiry = $3, vehicle_id = $4, vehicle_type = $5,
			vehicle_plate = $6, vehicle_color = $7, vehicle_year = $8, verification_status = $9,
			updated_at = $10
		WHERE user_id = $1
	`
	result, err := r.db.Exec(ctx, query,
		d.UserID, d.LicenseNumber, d.LicenseExpiry, d.VehicleID, d.VehicleType,
		d.VehiclePlate, d.VehicleColor, d.VehicleYear, d.VerificationStatus, time.Now(),
	)
	if err != nil {
		r.logger.Error().Err(err).Str("user_id", d.UserID.String()).Msg("failed to update driver profile")
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrDriverNotFound
	}
	return nil
}

func (r *driverRepository) UpdateVerificationStatus(ctx context.Context, userID uuid.UUID, status string) error {
	query := `UPDATE driver_profiles SET verification_status = $2, updated_at = $3 WHERE user_id = $1`
	result, err := r.db.Exec(ctx, query, userID, status, time.Now())
	if err != nil {
		r.logger.Error().Err(err).Str("user_id", userID.String()).Msg("failed to update verification status")
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrDriverNotFound
	}
	return nil
}

func (r *driverRepository) List(ctx context.Context, limit, offset int, status string) ([]*model.DriverProfile, int, error) {
	var total int
	var rows pgx.Rows
	var err error

	if status != "" {
		countQuery := `SELECT COUNT(*) FROM driver_profiles WHERE verification_status = $1`
		err = r.db.QueryRow(ctx, countQuery, status).Scan(&total)
		query := `SELECT id, user_id, license_number, license_expiry, vehicle_id, vehicle_type, vehicle_plate, vehicle_color, vehicle_year, verification_status, created_at, updated_at FROM driver_profiles WHERE verification_status = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`
		rows, err = r.db.Query(ctx, query, status, limit, offset)
	} else {
		countQuery := `SELECT COUNT(*) FROM driver_profiles`
		err = r.db.QueryRow(ctx, countQuery).Scan(&total)
		query := `SELECT id, user_id, license_number, license_expiry, vehicle_id, vehicle_type, vehicle_plate, vehicle_color, vehicle_year, verification_status, created_at, updated_at FROM driver_profiles ORDER BY created_at DESC LIMIT $1 OFFSET $2`
		rows, err = r.db.Query(ctx, query, limit, offset)
	}

	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var drivers []*model.DriverProfile
	for rows.Next() {
		d := &model.DriverProfile{}
		if err := rows.Scan(&d.ID, &d.UserID, &d.LicenseNumber, &d.LicenseExpiry, &d.VehicleID, &d.VehicleType, &d.VehiclePlate, &d.VehicleColor, &d.VehicleYear, &d.VerificationStatus, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, 0, err
		}
		drivers = append(drivers, d)
	}
	return drivers, total, nil
}

type preferencesRepository struct {
	db     *pgxpool.Pool
	logger *zerolog.Logger
}

func NewPreferencesRepository(db *pgxpool.Pool, logger *zerolog.Logger) PreferencesRepository {
	return &preferencesRepository{db: db, logger: logger}
}

func (r *preferencesRepository) GetByUserID(ctx context.Context, userID uuid.UUID) (*model.CustomerPreferences, error) {
	query := `SELECT user_id, preferred_vehicle, notification_enabled, language, currency, metadata, created_at, updated_at FROM customer_preferences WHERE user_id = $1`
	p := &model.CustomerPreferences{}
	err := r.db.QueryRow(ctx, query, userID).Scan(
		&p.UserID, &p.PreferredVehicle, &p.NotificationEnabled, &p.Language, &p.Currency,
		&p.Metadata, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrPreferencesNotFound
		}
		r.logger.Error().Err(err).Str("user_id", userID.String()).Msg("failed to get preferences")
		return nil, err
	}
	return p, nil
}

func (r *preferencesRepository) Upsert(ctx context.Context, p *model.CustomerPreferences) error {
	query := `
		INSERT INTO customer_preferences (user_id, preferred_vehicle, notification_enabled, language, currency, metadata, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (user_id) DO UPDATE SET
			preferred_vehicle = EXCLUDED.preferred_vehicle,
			notification_enabled = EXCLUDED.notification_enabled,
			language = EXCLUDED.language,
			currency = EXCLUDED.currency,
			metadata = EXCLUDED.metadata,
			updated_at = EXCLUDED.updated_at
	`
	now := time.Now()
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now
	}
	p.UpdatedAt = now

	_, err := r.db.Exec(ctx, query,
		p.UserID, p.PreferredVehicle, p.NotificationEnabled, p.Language, p.Currency,
		p.Metadata, p.CreatedAt, p.UpdatedAt,
	)
	if err != nil {
		r.logger.Error().Err(err).Str("user_id", p.UserID.String()).Msg("failed to upsert preferences")
		return err
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgx.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}