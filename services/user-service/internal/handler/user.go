package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ride-sharing/platform/services/user-service/internal/service"
	"github.com/rs/zerolog"
)

type CustomerHandler struct {
	service service.CustomerService
	logger  *zerolog.Logger
}

func NewCustomerHandler(svc service.CustomerService, logger *zerolog.Logger) *CustomerHandler {
	return &CustomerHandler{service: svc, logger: logger}
}

// CreateCustomerProfile handles POST /customers
func (h *CustomerHandler) CreateCustomerProfile(c *gin.Context) {
	var req CreateCustomerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	customer, err := h.service.CreateProfile(c.Request.Context(), userID.(uuid.UUID), req.FirstName, req.LastName, req.Phone, req.AvatarURL)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to create customer profile")
		if err.Error() == "customer profile already exists" {
			c.JSON(http.StatusConflict, ErrorResponse{Error: "customer profile already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to create profile"})
		return
	}

	c.JSON(http.StatusCreated, CustomerResponse{
		ID:        customer.ID,
		UserID:    customer.UserID,
		FirstName: customer.FirstName,
		LastName:  customer.LastName,
		Phone:     customer.Phone,
		AvatarURL: customer.AvatarURL,
		CreatedAt: customer.CreatedAt,
	})
}

// GetCustomerProfile handles GET /customers/me
func (h *CustomerHandler) GetCustomerProfile(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	customer, err := h.service.GetProfile(c.Request.Context(), userID.(uuid.UUID))
	if err != nil {
		if err.Error() == "customer not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "customer profile not found"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to get customer profile")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get profile"})
		return
	}

	c.JSON(http.StatusOK, CustomerResponse{
		ID:        customer.ID,
		UserID:    customer.UserID,
		FirstName: customer.FirstName,
		LastName:  customer.LastName,
		Phone:     customer.Phone,
		AvatarURL: customer.AvatarURL,
		CreatedAt: customer.CreatedAt,
		UpdatedAt: customer.UpdatedAt,
	})
}

// GetCustomerProfileByID handles GET /customers/:id
func (h *CustomerHandler) GetCustomerProfileByID(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid customer id"})
		return
	}

	customer, err := h.service.GetProfileByID(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "customer not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "customer not found"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to get customer by id")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get customer"})
		return
	}

	c.JSON(http.StatusOK, CustomerResponse{
		ID:        customer.ID,
		UserID:    customer.UserID,
		FirstName: customer.FirstName,
		LastName:  customer.LastName,
		Phone:     customer.Phone,
		AvatarURL: customer.AvatarURL,
		CreatedAt: customer.CreatedAt,
		UpdatedAt: customer.UpdatedAt,
	})
}

// UpdateCustomerProfile handles PUT /customers/me
func (h *CustomerHandler) UpdateCustomerProfile(c *gin.Context) {
	var req UpdateCustomerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	customer, err := h.service.UpdateProfile(c.Request.Context(), userID.(uuid.UUID), req.FirstName, req.LastName, req.Phone, req.AvatarURL)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to update customer profile")
		if err.Error() == "customer not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "customer profile not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to update profile"})
		return
	}

	c.JSON(http.StatusOK, CustomerResponse{
		ID:        customer.ID,
		UserID:    customer.UserID,
		FirstName: customer.FirstName,
		LastName:  customer.LastName,
		Phone:     customer.Phone,
		AvatarURL: customer.AvatarURL,
		CreatedAt: customer.CreatedAt,
		UpdatedAt: customer.UpdatedAt,
	})
}

// DeleteCustomerProfile handles DELETE /customers/me
func (h *CustomerHandler) DeleteCustomerProfile(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	if err := h.service.DeleteProfile(c.Request.Context(), userID.(uuid.UUID)); err != nil {
		h.logger.Error().Err(err).Msg("failed to delete customer profile")
		if err.Error() == "customer not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "customer profile not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to delete profile"})
		return
	}

	c.Status(http.StatusNoContent)
}

// ListCustomers handles GET /customers (admin)
func (h *CustomerHandler) ListCustomers(c *gin.Context) {
	limit := 20
	offset := 0
	if l := c.Query("limit"); l != "" {
		// parse limit
	}
	if o := c.Query("offset"); o != "" {
		// parse offset
	}

	customers, total, err := h.service.ListCustomers(c.Request.Context(), limit, offset)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to list customers")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to list customers"})
		return
	}

	var resp []CustomerResponse
	for _, c := range customers {
		resp = append(resp, CustomerResponse{
			ID:        c.ID,
			UserID:    c.UserID,
			FirstName: c.FirstName,
			LastName:  c.LastName,
			Phone:     c.Phone,
			AvatarURL: c.AvatarURL,
			CreatedAt: c.CreatedAt,
			UpdatedAt: c.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, ListResponse{Data: resp, Total: total, Limit: limit, Offset: offset})
}

type DriverHandler struct {
	service service.DriverService
	logger  *zerolog.Logger
}

func NewDriverHandler(svc service.DriverService, logger *zerolog.Logger) *DriverHandler {
	return &DriverHandler{service: svc, logger: logger}
}

// CreateDriverProfile handles POST /drivers
func (h *DriverHandler) CreateDriverProfile(c *gin.Context) {
	var req CreateDriverRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	driver, err := h.service.CreateProfile(c.Request.Context(), userID.(uuid.UUID), service.CreateDriverProfileRequest{
		LicenseNumber: req.LicenseNumber,
		LicenseExpiry: req.LicenseExpiry,
		VehicleID:     req.VehicleID,
		VehicleType:   req.VehicleType,
		VehiclePlate:  req.VehiclePlate,
		VehicleColor:  req.VehicleColor,
		VehicleYear:   req.VehicleYear,
	})
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to create driver profile")
		if err.Error() == "driver profile already exists" {
			c.JSON(http.StatusConflict, ErrorResponse{Error: "driver profile already exists"})
			return
		}
		if err.Error() == "invalid vehicle type" {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid vehicle type"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to create driver profile"})
		return
	}

	c.JSON(http.StatusCreated, DriverResponse{
		ID:                driver.ID,
		UserID:            driver.UserID,
		LicenseNumber:     driver.LicenseNumber,
		LicenseExpiry:     driver.LicenseExpiry,
		VehicleID:         driver.VehicleID,
		VehicleType:       driver.VehicleType,
		VehiclePlate:      driver.VehiclePlate,
		VehicleColor:      driver.VehicleColor,
		VehicleYear:       driver.VehicleYear,
		VerificationStatus: driver.VerificationStatus,
		CreatedAt:         driver.CreatedAt,
	})
}

// GetDriverProfile handles GET /drivers/me
func (h *DriverHandler) GetDriverProfile(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	driver, err := h.service.GetProfile(c.Request.Context(), userID.(uuid.UUID))
	if err != nil {
		if err.Error() == "driver profile not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "driver profile not found"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to get driver profile")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get driver profile"})
		return
	}

	c.JSON(http.StatusOK, DriverResponse{
		ID:                driver.ID,
		UserID:            driver.UserID,
		LicenseNumber:     driver.LicenseNumber,
		LicenseExpiry:     driver.LicenseExpiry,
		VehicleID:         driver.VehicleID,
		VehicleType:       driver.VehicleType,
		VehiclePlate:      driver.VehiclePlate,
		VehicleColor:      driver.VehicleColor,
		VehicleYear:       driver.VehicleYear,
		VerificationStatus: driver.VerificationStatus,
		CreatedAt:         driver.CreatedAt,
		UpdatedAt:         driver.UpdatedAt,
	})
}

// GetDriverProfileByID handles GET /drivers/:id
func (h *DriverHandler) GetDriverProfileByID(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid driver id"})
		return
	}

	driver, err := h.service.GetProfileByID(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "driver profile not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "driver not found"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to get driver by id")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get driver"})
		return
	}

	c.JSON(http.StatusOK, DriverResponse{
		ID:                driver.ID,
		UserID:            driver.UserID,
		LicenseNumber:     driver.LicenseNumber,
		LicenseExpiry:     driver.LicenseExpiry,
		VehicleID:         driver.VehicleID,
		VehicleType:       driver.VehicleType,
		VehiclePlate:      driver.VehiclePlate,
		VehicleColor:      driver.VehicleColor,
		VehicleYear:       driver.VehicleYear,
		VerificationStatus: driver.VerificationStatus,
		CreatedAt:         driver.CreatedAt,
		UpdatedAt:         driver.UpdatedAt,
	})
}

// UpdateDriverProfile handles PUT /drivers/me
func (h *DriverHandler) UpdateDriverProfile(c *gin.Context) {
	var req UpdateDriverRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	driver, err := h.service.UpdateProfile(c.Request.Context(), userID.(uuid.UUID), service.UpdateDriverProfileRequest{
		LicenseNumber: req.LicenseNumber,
		LicenseExpiry: req.LicenseExpiry,
		VehicleID:     req.VehicleID,
		VehicleType:   req.VehicleType,
		VehiclePlate:  req.VehiclePlate,
		VehicleColor:  req.VehicleColor,
		VehicleYear:   req.VehicleYear,
	})
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to update driver profile")
		if err.Error() == "driver profile not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "driver profile not found"})
			return
		}
		if err.Error() == "invalid vehicle type" {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid vehicle type"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to update driver profile"})
		return
	}

	c.JSON(http.StatusOK, DriverResponse{
		ID:                driver.ID,
		UserID:            driver.UserID,
		LicenseNumber:     driver.LicenseNumber,
		LicenseExpiry:     driver.LicenseExpiry,
		VehicleID:         driver.VehicleID,
		VehicleType:       driver.VehicleType,
		VehiclePlate:      driver.VehiclePlate,
		VehicleColor:      driver.VehicleColor,
		VehicleYear:       driver.VehicleYear,
		VerificationStatus: driver.VerificationStatus,
		CreatedAt:         driver.CreatedAt,
		UpdatedAt:         driver.UpdatedAt,
	})
}

// UpdateDriverVerificationStatus handles PUT /drivers/:id/verification (admin)
func (h *DriverHandler) UpdateDriverVerificationStatus(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid driver id"})
		return
	}

	var req VerificationStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	if err := h.service.UpdateVerificationStatus(c.Request.Context(), id, req.Status); err != nil {
		h.logger.Error().Err(err).Msg("failed to update verification status")
		if err.Error() == "driver profile not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "driver not found"})
			return
		}
		if err.Error() == "invalid verification status" {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid verification status"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to update verification status"})
		return
	}

	c.Status(http.StatusOK)
}

// ListDrivers handles GET /drivers (admin)
func (h *DriverHandler) ListDrivers(c *gin.Context) {
	limit := 20
	offset := 0
	status := c.Query("status")

	drivers, total, err := h.service.ListDrivers(c.Request.Context(), limit, offset, status)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to list drivers")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to list drivers"})
		return
	}

	var resp []DriverResponse
	for _, d := range drivers {
		resp = append(resp, DriverResponse{
			ID:                d.ID,
			UserID:            d.UserID,
			LicenseNumber:     d.LicenseNumber,
			LicenseExpiry:     d.LicenseExpiry,
			VehicleID:         d.VehicleID,
			VehicleType:       d.VehicleType,
			VehiclePlate:      d.VehiclePlate,
			VehicleColor:      d.VehicleColor,
			VehicleYear:       d.VehicleYear,
			VerificationStatus: d.VerificationStatus,
			CreatedAt:         d.CreatedAt,
			UpdatedAt:         d.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, ListResponse{Data: resp, Total: total, Limit: limit, Offset: offset})
}

type PreferencesHandler struct {
	service service.PreferencesService
	logger  *zerolog.Logger
}

func NewPreferencesHandler(svc service.PreferencesService, logger *zerolog.Logger) *PreferencesHandler {
	return &PreferencesHandler{service: svc, logger: logger}
}

// GetPreferences handles GET /preferences
func (h *PreferencesHandler) GetPreferences(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	prefs, err := h.service.GetPreferences(c.Request.Context(), userID.(uuid.UUID))
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to get preferences")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get preferences"})
		return
	}

	c.JSON(http.StatusOK, PreferencesResponse{
		UserID:              prefs.UserID,
		PreferredVehicle:    prefs.PreferredVehicle,
		NotificationEnabled: prefs.NotificationEnabled,
		Language:            prefs.Language,
		Currency:            prefs.Currency,
	})
}

// UpdatePreferences handles PUT /preferences
func (h *PreferencesHandler) UpdatePreferences(c *gin.Context) {
	var req UpdatePreferencesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	prefs, err := h.service.UpdatePreferences(c.Request.Context(), userID.(uuid.UUID), service.UpdatePreferencesRequest{
		PreferredVehicle:    req.PreferredVehicle,
		NotificationEnabled: req.NotificationEnabled,
		Language:            req.Language,
		Currency:            req.Currency,
		Metadata:            req.Metadata,
	})
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to update preferences")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to update preferences"})
		return
	}

	c.JSON(http.StatusOK, PreferencesResponse{
		UserID:              prefs.UserID,
		PreferredVehicle:    prefs.PreferredVehicle,
		NotificationEnabled: prefs.NotificationEnabled,
		Language:            prefs.Language,
		Currency:            prefs.Currency,
	})
}

// HealthCheck handles GET /health
func (h *CustomerHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, HealthResponse{Status: "healthy", Service: "user-service"})
}

type DriverHandlerHealth struct{}

func (h *DriverHandlerHealth) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, HealthResponse{Status: "healthy", Service: "user-service"})
}

type PreferencesHandlerHealth struct{}

func (h *PreferencesHandlerHealth) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, HealthResponse{Status: "healthy", Service: "user-service"})
}

// Request/Response types

type CreateCustomerRequest struct {
	FirstName string `json:"first_name" binding:"required"`
	LastName  string `json:"last_name" binding:"required"`
	Phone     string `json:"phone"`
	AvatarURL string `json:"avatar_url"`
}

type UpdateCustomerRequest struct {
	FirstName string `json:"first_name" binding:"required"`
	LastName  string `json:"last_name" binding:"required"`
	Phone     string `json:"phone"`
	AvatarURL string `json:"avatar_url"`
}

type CustomerResponse struct {
	ID        uuid.UUID  `json:"id"`
	UserID    uuid.UUID  `json:"user_id"`
	FirstName string     `json:"first_name"`
	LastName  string     `json:"last_name"`
	Phone     *string    `json:"phone,omitempty"`
	AvatarURL *string    `json:"avatar_url,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at,omitempty"`
}

type CreateDriverRequest struct {
	LicenseNumber string  `json:"license_number" binding:"required"`
	LicenseExpiry string  `json:"license_expiry" binding:"required"`
	VehicleID     *string `json:"vehicle_id"`
	VehicleType   *string `json:"vehicle_type"`
	VehiclePlate  *string `json:"vehicle_plate"`
	VehicleColor  *string `json:"vehicle_color"`
	VehicleYear   *int32  `json:"vehicle_year"`
}

type UpdateDriverRequest struct {
	LicenseNumber *string `json:"license_number"`
	LicenseExpiry *string `json:"license_expiry"`
	VehicleID     *string `json:"vehicle_id"`
	VehicleType   *string `json:"vehicle_type"`
	VehiclePlate  *string `json:"vehicle_plate"`
	VehicleColor  *string `json:"vehicle_color"`
	VehicleYear   *int32  `json:"vehicle_year"`
}

type DriverResponse struct {
	ID                uuid.UUID  `json:"id"`
	UserID            uuid.UUID  `json:"user_id"`
	LicenseNumber     string     `json:"license_number"`
	LicenseExpiry     string     `json:"license_expiry"`
	VehicleID         *string    `json:"vehicle_id,omitempty"`
	VehicleType       *string    `json:"vehicle_type,omitempty"`
	VehiclePlate      *string    `json:"vehicle_plate,omitempty"`
	VehicleColor      *string    `json:"vehicle_color,omitempty"`
	VehicleYear       *int32     `json:"vehicle_year,omitempty"`
	VerificationStatus string    `json:"verification_status"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at,omitempty"`
}

type VerificationStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=pending approved rejected expired"`
}

type UpdatePreferencesRequest struct {
	PreferredVehicle    *string                 `json:"preferred_vehicle"`
	NotificationEnabled *bool                   `json:"notification_enabled"`
	Language            *string                 `json:"language"`
	Currency            *string                 `json:"currency"`
	Metadata            map[string]interface{}  `json:"metadata"`
}

type PreferencesResponse struct {
	UserID              uuid.UUID  `json:"user_id"`
	PreferredVehicle    *string    `json:"preferred_vehicle,omitempty"`
	NotificationEnabled bool       `json:"notification_enabled"`
	Language            string     `json:"language"`
	Currency            string     `json:"currency"`
}

type ListResponse struct {
	Data   interface{} `json:"data"`
	Total  int         `json:"total"`
	Limit  int         `json:"limit"`
	Offset int         `json:"offset"`
}

type HealthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}