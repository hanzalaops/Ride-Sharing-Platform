package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/ride-sharing/platform/services/user-service/internal/model"
	"github.com/ride-sharing/platform/services/user-service/internal/repository"
	"github.com/rs/zerolog"
)

var (
	ErrCustomerNotFound    = errors.New("customer not found")
	ErrDriverNotFound      = errors.New("driver profile not found")
	ErrCustomerExists      = errors.New("customer profile already exists")
	ErrDriverExists        = errors.New("driver profile already exists")
	ErrInvalidVehicleType  = errors.New("invalid vehicle type")
)

type CustomerService interface {
	CreateProfile(ctx context.Context, userID uuid.UUID, firstName, lastName, phone, avatarURL string) (*model.Customer, error)
	GetProfile(ctx context.Context, userID uuid.UUID) (*model.Customer, error)
	GetProfileByID(ctx context.Context, id uuid.UUID) (*model.Customer, error)
	UpdateProfile(ctx context.Context, userID uuid.UUID, firstName, lastName, phone, avatarURL string) (*model.Customer, error)
	DeleteProfile(ctx context.Context, userID uuid.UUID) error
	ListCustomers(ctx context.Context, limit, offset int) ([]*model.Customer, int, error)
}

type DriverService interface {
	CreateProfile(ctx context.Context, userID uuid.UUID, req CreateDriverProfileRequest) (*model.DriverProfile, error)
	GetProfile(ctx context.Context, userID uuid.UUID) (*model.DriverProfile, error)
	GetProfileByID(ctx context.Context, id uuid.UUID) (*model.DriverProfile, error)
	UpdateProfile(ctx context.Context, userID uuid.UUID, req UpdateDriverProfileRequest) (*model.DriverProfile, error)
	UpdateVerificationStatus(ctx context.Context, userID uuid.UUID, status string) error
	ListDrivers(ctx context.Context, limit, offset int, status string) ([]*model.DriverProfile, int, error)
}

type PreferencesService interface {
	GetPreferences(ctx context.Context, userID uuid.UUID) (*model.CustomerPreferences, error)
	UpdatePreferences(ctx context.Context, userID uuid.UUID, req UpdatePreferencesRequest) (*model.CustomerPreferences, error)
}

type CreateDriverProfileRequest struct {
	LicenseNumber string
	LicenseExpiry string
	VehicleID     *string
	VehicleType   *string
	VehiclePlate  *string
	VehicleColor  *string
	VehicleYear   *int32
}

type UpdateDriverProfileRequest struct {
	LicenseNumber *string
	LicenseExpiry *string
	VehicleID     *string
	VehicleType   *string
	VehiclePlate  *string
	VehicleColor  *string
	VehicleYear   *int32
}

type UpdatePreferencesRequest struct {
	PreferredVehicle    *string
	NotificationEnabled *bool
	Language            *string
	Currency            *string
	Metadata            map[string]interface{}
}

type customerService struct {
	repo   repository.CustomerRepository
	logger *zerolog.Logger
}

func NewCustomerService(repo repository.CustomerRepository, logger *zerolog.Logger) CustomerService {
	return &customerService{repo: repo, logger: logger}
}

func (s *customerService) CreateProfile(ctx context.Context, userID uuid.UUID, firstName, lastName, phone, avatarURL string) (*model.Customer, error) {
	if _, err := s.repo.GetByUserID(ctx, userID); err == nil {
		return nil, ErrCustomerExists
	}

	now := time.Now()
	customer := &model.Customer{
		ID:        uuid.New(),
		UserID:    userID,
		FirstName: firstName,
		LastName:  lastName,
		Phone:     &phone,
		AvatarURL: &avatarURL,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := s.repo.Create(ctx, customer); err != nil {
		return nil, err
	}

	s.logger.Info().Str("user_id", userID.String()).Msg("customer profile created")
	return customer, nil
}

func (s *customerService) GetProfile(ctx context.Context, userID uuid.UUID) (*model.Customer, error) {
	return s.repo.GetByUserID(ctx, userID)
}

func (s *customerService) GetProfileByID(ctx context.Context, id uuid.UUID) (*model.Customer, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *customerService) UpdateProfile(ctx context.Context, userID uuid.UUID, firstName, lastName, phone, avatarURL string) (*model.Customer, error) {
	customer, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	customer.FirstName = firstName
	customer.LastName = lastName
	customer.Phone = &phone
	customer.AvatarURL = &avatarURL
	customer.UpdatedAt = time.Now()

	if err := s.repo.Update(ctx, customer); err != nil {
		return nil, err
	}

	s.logger.Info().Str("user_id", userID.String()).Msg("customer profile updated")
	return customer, nil
}

func (s *customerService) DeleteProfile(ctx context.Context, userID uuid.UUID) error {
	return s.repo.Delete(ctx, userID)
}

func (s *customerService) ListCustomers(ctx context.Context, limit, offset int) ([]*model.Customer, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return s.repo.List(ctx, limit, offset)
}

type driverService struct {
	repo   repository.DriverRepository
	logger *zerolog.Logger
}

var validVehicleTypes = map[string]bool{
	"sedan": true,
	"suv":   true,
	"van":   true,
	"bike":  true,
}

func NewDriverService(repo repository.DriverRepository, logger *zerolog.Logger) DriverService {
	return &driverService{repo: repo, logger: logger}
}

func (s *driverService) CreateProfile(ctx context.Context, userID uuid.UUID, req CreateDriverProfileRequest) (*model.DriverProfile, error) {
	if _, err := s.repo.GetByUserID(ctx, userID); err == nil {
		return nil, ErrDriverExists
	}

	if req.VehicleType != nil && !validVehicleTypes[*req.VehicleType] {
		return nil, ErrInvalidVehicleType
	}

	now := time.Now()
	driver := &model.DriverProfile{
		ID:                uuid.New(),
		UserID:            userID,
		LicenseNumber:     req.LicenseNumber,
		LicenseExpiry:     req.LicenseExpiry,
		VehicleID:         req.VehicleID,
		VehicleType:       req.VehicleType,
		VehiclePlate:      req.VehiclePlate,
		VehicleColor:      req.VehicleColor,
		VehicleYear:       req.VehicleYear,
		VerificationStatus: model.VerificationPending,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	if err := s.repo.Create(ctx, driver); err != nil {
		return nil, err
	}

	s.logger.Info().Str("user_id", userID.String()).Msg("driver profile created")
	return driver, nil
}

func (s *driverService) GetProfile(ctx context.Context, userID uuid.UUID) (*model.DriverProfile, error) {
	return s.repo.GetByUserID(ctx, userID)
}

func (s *driverService) GetProfileByID(ctx context.Context, id uuid.UUID) (*model.DriverProfile, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *driverService) UpdateProfile(ctx context.Context, userID uuid.UUID, req UpdateDriverProfileRequest) (*model.DriverProfile, error) {
	driver, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if req.LicenseNumber != nil {
		driver.LicenseNumber = *req.LicenseNumber
	}
	if req.LicenseExpiry != nil {
		driver.LicenseExpiry = *req.LicenseExpiry
	}
	if req.VehicleID != nil {
		driver.VehicleID = req.VehicleID
	}
	if req.VehicleType != nil {
		if !validVehicleTypes[*req.VehicleType] {
			return nil, ErrInvalidVehicleType
		}
		driver.VehicleType = req.VehicleType
	}
	if req.VehiclePlate != nil {
		driver.VehiclePlate = req.VehiclePlate
	}
	if req.VehicleColor != nil {
		driver.VehicleColor = req.VehicleColor
	}
	if req.VehicleYear != nil {
		driver.VehicleYear = req.VehicleYear
	}

	driver.UpdatedAt = time.Now()

	if err := s.repo.Update(ctx, driver); err != nil {
		return nil, err
	}

	s.logger.Info().Str("user_id", userID.String()).Msg("driver profile updated")
	return driver, nil
}

func (s *driverService) UpdateVerificationStatus(ctx context.Context, userID uuid.UUID, status string) error {
	validStatuses := map[string]bool{
		model.VerificationPending:  true,
		model.VerificationApproved: true,
		model.VerificationRejected: true,
		model.VerificationExpired:  true,
	}
	if !validStatuses[status] {
		return errors.New("invalid verification status")
	}

	return s.repo.UpdateVerificationStatus(ctx, userID, status)
}

func (s *driverService) ListDrivers(ctx context.Context, limit, offset int, status string) ([]*model.DriverProfile, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return s.repo.List(ctx, limit, offset, status)
}

type preferencesService struct {
	repo   repository.PreferencesRepository
	logger *zerolog.Logger
}

func NewPreferencesService(repo repository.PreferencesRepository, logger *zerolog.Logger) PreferencesService {
	return &preferencesService{repo: repo, logger: logger}
}

func (s *preferencesService) GetPreferences(ctx context.Context, userID uuid.UUID) (*model.CustomerPreferences, error) {
	prefs, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrPreferencesNotFound) {
			// Return default preferences
			return &model.CustomerPreferences{
				UserID:              userID,
				NotificationEnabled: true,
				Language:            "en",
				Currency:            "USD",
			}, nil
		}
		return nil, err
	}
	return prefs, nil
}

func (s *preferencesService) UpdatePreferences(ctx context.Context, userID uuid.UUID, req UpdatePreferencesRequest) (*model.CustomerPreferences, error) {
	prefs, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrPreferencesNotFound) {
			prefs = &model.CustomerPreferences{
				UserID:              userID,
				NotificationEnabled: true,
				Language:            "en",
				Currency:            "USD",
			}
		} else {
			return nil, err
		}
	}

	if req.PreferredVehicle != nil {
		prefs.PreferredVehicle = req.PreferredVehicle
	}
	if req.NotificationEnabled != nil {
		prefs.NotificationEnabled = *req.NotificationEnabled
	}
	if req.Language != nil {
		prefs.Language = *req.Language
	}
	if req.Currency != nil {
		prefs.Currency = *req.Currency
	}
	if req.Metadata != nil {
		// Convert map to JSONB - simplified for now
	}

	return prefs, s.repo.Upsert(ctx, prefs)
}