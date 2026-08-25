package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ride-sharing/platform/services/driver-service/internal/service"
	"github.com/rs/zerolog"
)

type AvailabilityHandler struct {
	service service.DriverAvailabilityService
	logger  *zerolog.Logger
}

func NewAvailabilityHandler(svc service.DriverAvailabilityService, logger *zerolog.Logger) *AvailabilityHandler {
	return &AvailabilityHandler{service: svc, logger: logger}
}

// GoOnline handles POST /drivers/availability/online
func (h *AvailabilityHandler) GoOnline(c *gin.Context) {
	var req GoOnlineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	avail, err := h.service.GoOnline(c.Request.Context(), driverID.(uuid.UUID), req.VehicleID, req.VehicleType)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to go online")
		if err.Error() == "driver already online" {
			c.JSON(http.StatusConflict, ErrorResponse{Error: "driver already online"})
			return
		}
		if err.Error() == "driver currently on a trip" {
			c.JSON(http.StatusConflict, ErrorResponse{Error: "cannot go online while on a trip"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to go online"})
		return
	}

	c.JSON(http.StatusOK, AvailabilityResponse{
		DriverID:    avail.DriverID,
		Status:      avail.Status,
		VehicleID:   avail.VehicleID,
		VehicleType: avail.VehicleType,
		UpdatedAt:   avail.UpdatedAt,
	})
}

// GoOffline handles POST /drivers/availability/offline
func (h *AvailabilityHandler) GoOffline(c *gin.Context) {
	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	avail, err := h.service.GoOffline(c.Request.Context(), driverID.(uuid.UUID))
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to go offline")
		if err.Error() == "driver currently on a trip" {
			c.JSON(http.StatusConflict, ErrorResponse{Error: "cannot go offline while on a trip"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to go offline"})
		return
	}

	c.JSON(http.StatusOK, AvailabilityResponse{
		DriverID:    avail.DriverID,
		Status:      avail.Status,
		VehicleID:   avail.VehicleID,
		VehicleType: avail.VehicleType,
		UpdatedAt:   avail.UpdatedAt,
	})
}

// GetAvailability handles GET /drivers/availability
func (h *AvailabilityHandler) GetAvailability(c *gin.Context) {
	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	avail, err := h.service.GetAvailability(c.Request.Context(), driverID.(uuid.UUID))
	if err != nil {
		if err.Error() == "driver not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "driver not found"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to get availability")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get availability"})
		return
	}

	c.JSON(http.StatusOK, AvailabilityResponse{
		DriverID:        avail.DriverID,
		Status:          avail.Status,
		VehicleID:       avail.VehicleID,
		VehicleType:     avail.VehicleType,
		CurrentRideID:   avail.CurrentRideID,
		UpdatedAt:       avail.UpdatedAt,
	})
}

// StartShift handles POST /drivers/shifts
func (h *AvailabilityHandler) StartShift(c *gin.Context) {
	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	shift, err := h.service.StartShift(c.Request.Context(), driverID.(uuid.UUID))
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to start shift")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to start shift"})
		return
	}

	c.JSON(http.StatusCreated, ShiftResponse{
		ID:           shift.ID,
		DriverID:     shift.DriverID,
		StartedAt:    shift.StartedAt,
		TotalOnlineSec: shift.TotalOnlineSec,
		TotalRides:    shift.TotalRides,
		TotalEarnings: shift.TotalEarnings,
	})
}

// EndShift handles PUT /drivers/shifts/current
func (h *AvailabilityHandler) EndShift(c *gin.Context) {
	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	shift, err := h.service.EndShift(c.Request.Context(), driverID.(uuid.UUID))
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to end shift")
		if err.Error() == "driver not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "no active shift found"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to end shift"})
		return
	}

	c.JSON(http.StatusOK, ShiftResponse{
		ID:            shift.ID,
		DriverID:      shift.DriverID,
		StartedAt:     shift.StartedAt,
		EndedAt:       shift.EndedAt,
		TotalOnlineSec: shift.TotalOnlineSec,
		TotalRides:     shift.TotalRides,
		TotalEarnings:  shift.TotalEarnings,
	})
}

// GetShiftHistory handles GET /drivers/shifts
func (h *AvailabilityHandler) GetShiftHistory(c *gin.Context) {
	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	limit := 20
	if l := c.Query("limit"); l != "" {
		if v, err := strconv.Atoi(l); err == nil {
			limit = v
		}
	}

	shifts, err := h.service.GetShiftHistory(c.Request.Context(), driverID.(uuid.UUID), limit)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to get shift history")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get shift history"})
		return
	}

	var resp []ShiftResponse
	for _, s := range shifts {
		resp = append(resp, ShiftResponse{
			ID:            s.ID,
			DriverID:      s.DriverID,
			StartedAt:     s.StartedAt,
			EndedAt:       s.EndedAt,
			TotalOnlineSec: s.TotalOnlineSec,
			TotalRides:     s.TotalRides,
			TotalEarnings:  s.TotalEarnings,
		})
	}

	c.JSON(http.StatusOK, ListResponse{Data: resp})
}

type LocationHandler struct {
	service service.DriverLocationService
	logger  *zerolog.Logger
}

func NewLocationHandler(svc service.DriverLocationService, logger *zerolog.Logger) *LocationHandler {
	return &LocationHandler{service: svc, logger: logger}
}

// UpdateLocation handles POST /drivers/location
func (h *LocationHandler) UpdateLocation(c *gin.Context) {
	var req UpdateLocationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	loc := &model.DriverLocation{
		DriverID:  driverID.(uuid.UUID),
		Latitude:  req.Latitude,
		Longitude: req.Longitude,
		Heading:   req.Heading,
		Speed:     req.Speed,
		Accuracy:  req.Accuracy,
	}

	if err := h.service.UpdateLocation(c.Request.Context(), loc); err != nil {
		h.logger.Error().Err(err).Msg("failed to update location")
		if err.Error() == "driver not online" {
			c.JSON(http.StatusConflict, ErrorResponse{Error: "driver must be online to update location"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to update location"})
		return
	}

	c.Status(http.StatusNoContent)
}

// GetLocation handles GET /drivers/location
func (h *LocationHandler) GetLocation(c *gin.Context) {
	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	loc, err := h.service.GetLocation(c.Request.Context(), driverID.(uuid.UUID))
	if err != nil {
		if err.Error() == "driver not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "location not found"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to get location")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get location"})
		return
	}

	c.JSON(http.StatusOK, LocationResponse{
		DriverID:  loc.DriverID,
		Latitude:  loc.Latitude,
		Longitude: loc.Longitude,
		Heading:   loc.Heading,
		Speed:     loc.Speed,
		Accuracy:  loc.Accuracy,
		Timestamp: loc.Timestamp,
	})
}

type AssignmentHandler struct {
	service service.RideAssignmentService
	logger  *zerolog.Logger
}

func NewAssignmentHandler(svc service.RideAssignmentService, logger *zerolog.Logger) *AssignmentHandler {
	return &AssignmentHandler{service: svc, logger: logger}
}

// GetPendingAssignments handles GET /drivers/assignments/pending
func (h *AssignmentHandler) GetPendingAssignments(c *gin.Context) {
	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	assignments, err := h.service.GetPendingAssignments(c.Request.Context(), driverID.(uuid.UUID))
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to get pending assignments")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get assignments"})
		return
	}

	var resp []AssignmentResponse
	for _, a := range assignments {
		resp = append(resp, AssignmentResponse{
			ID:          a.ID,
			RideID:      a.RideID,
			DriverID:    a.DriverID,
			Status:      a.Status,
			AssignedAt:  a.AssignedAt,
			RespondedAt: a.RespondedAt,
			ExpiresAt:   a.ExpiresAt,
		})
	}

	c.JSON(http.StatusOK, ListResponse{Data: resp})
}

// AcceptAssignment handles POST /drivers/assignments/:id/accept
func (h *AssignmentHandler) AcceptAssignment(c *gin.Context) {
	idStr := c.Param("id")
	assignmentID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid assignment id"})
		return
	}

	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	assignment, err := h.service.AcceptAssignment(c.Request.Context(), assignmentID, driverID.(uuid.UUID))
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to accept assignment")
		if err.Error() == "assignment not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "assignment not found"})
			return
		}
		if err.Error() == "assignment expired" {
			c.JSON(http.StatusConflict, ErrorResponse{Error: "assignment has expired"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to accept assignment"})
		return
	}

	c.JSON(http.StatusOK, AssignmentResponse{
		ID:          assignment.ID,
		RideID:      assignment.RideID,
		DriverID:    assignment.DriverID,
		Status:      assignment.Status,
		AssignedAt:  assignment.AssignedAt,
		RespondedAt: assignment.RespondedAt,
		ExpiresAt:   assignment.ExpiresAt,
	})
}

// RejectAssignment handles POST /drivers/assignments/:id/reject
func (h *AssignmentHandler) RejectAssignment(c *gin.Context) {
	idStr := c.Param("id")
	assignmentID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid assignment id"})
		return
	}

	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	assignment, err := h.service.RejectAssignment(c.Request.Context(), assignmentID, driverID.(uuid.UUID))
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to reject assignment")
		if err.Error() == "assignment not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "assignment not found"})
			return
		}
		if err.Error() == "assignment expired" {
			c.JSON(http.StatusConflict, ErrorResponse{Error: "assignment has expired"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to reject assignment"})
		return
	}

	c.JSON(http.StatusOK, AssignmentResponse{
		ID:          assignment.ID,
		RideID:      assignment.RideID,
		DriverID:    assignment.DriverID,
		Status:      assignment.Status,
		AssignedAt:  assignment.AssignedAt,
		RespondedAt: assignment.RespondedAt,
		ExpiresAt:   assignment.ExpiresAt,
	})
}

type EarningsHandler struct {
	service service.DriverEarningsService
	logger  *zerolog.Logger
}

func NewEarningsHandler(svc service.DriverEarningsService, logger *zerolog.Logger) *EarningsHandler {
	return &EarningsHandler{service: svc, logger: logger}
}

// GetEarnings handles GET /drivers/earnings
func (h *EarningsHandler) GetEarnings(c *gin.Context) {
	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	date := c.Query("date")
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}

	earnings, err := h.service.GetEarnings(c.Request.Context(), driverID.(uuid.UUID), date)
	if err != nil {
		if err.Error() == "driver not found" {
			// Return zero earnings for today
			earnings = &model.DriverEarnings{
				DriverID:   driverID.(uuid.UUID),
				Date:       date,
				RideCount:  0,
				GrossAmount: 0,
				PlatformFee: 0,
				NetAmount:  0,
				Currency:   "USD",
			}
		} else {
			h.logger.Error().Err(err).Msg("failed to get earnings")
			c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get earnings"})
			return
		}
	}

	c.JSON(http.StatusOK, EarningsResponse{
		DriverID:     earnings.DriverID,
		Date:         earnings.Date,
		RideCount:    earnings.RideCount,
		GrossAmount:  earnings.GrossAmount,
		PlatformFee:  earnings.PlatformFee,
		NetAmount:    earnings.NetAmount,
		Currency:     earnings.Currency,
	})
}

// GetEarningsHistory handles GET /drivers/earnings/history
func (h *EarningsHandler) GetEarningsHistory(c *gin.Context) {
	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	from := c.Query("from")
	to := c.Query("to")
	if from == "" {
		from = time.Now().AddDate(0, -1, 0).Format("2006-01-02")
	}
	if to == "" {
		to = time.Now().Format("2006-01-02")
	}

	earnings, err := h.service.GetEarningsHistory(c.Request.Context(), driverID.(uuid.UUID), from, to)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to get earnings history")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get earnings history"})
		return
	}

	var resp []EarningsResponse
	for _, e := range earnings {
		resp = append(resp, EarningsResponse{
			DriverID:     e.DriverID,
			Date:         e.Date,
			RideCount:    e.RideCount,
			GrossAmount:  e.GrossAmount,
			PlatformFee:  e.PlatformFee,
			NetAmount:    e.NetAmount,
			Currency:     e.Currency,
		})
	}

	c.JSON(http.StatusOK, ListResponse{Data: resp})
}

// GetTotalEarnings handles GET /drivers/earnings/total
func (h *EarningsHandler) GetTotalEarnings(c *gin.Context) {
	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	total, err := h.service.GetTotalEarnings(c.Request.Context(), driverID.(uuid.UUID))
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to get total earnings")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get total earnings"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"total_earnings": total, "currency": "USD"})
}

// HealthCheck handles GET /health
func (h *AvailabilityHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, HealthResponse{Status: "healthy", Service: "driver-service"})
}

// Request/Response types

type GoOnlineRequest struct {
	VehicleID   string `json:"vehicle_id" binding:"required"`
	VehicleType string `json:"vehicle_type" binding:"required,oneof=sedan suv van bike"`
}

type AvailabilityResponse struct {
	DriverID        uuid.UUID  `json:"driver_id"`
	Status          string     `json:"status"`
	VehicleID       string     `json:"vehicle_id"`
	VehicleType     string     `json:"vehicle_type"`
	CurrentRideID   *uuid.UUID `json:"current_ride_id,omitempty"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type ShiftResponse struct {
	ID             uuid.UUID  `json:"id"`
	DriverID       uuid.UUID  `json:"driver_id"`
	StartedAt      time.Time  `json:"started_at"`
	EndedAt        *time.Time `json:"ended_at,omitempty"`
	TotalOnlineSec int64      `json:"total_online_sec"`
	TotalRides     int        `json:"total_rides"`
	TotalEarnings  int64      `json:"total_earnings"`
}

type UpdateLocationRequest struct {
	Latitude  float64 `json:"latitude" binding:"required"`
	Longitude float64 `json:"longitude" binding:"required"`
	Heading   float64 `json:"heading"`
	Speed     float64 `json:"speed"`
	Accuracy  float64 `json:"accuracy"`
}

type LocationResponse struct {
	DriverID  uuid.UUID `json:"driver_id"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Heading   float64   `json:"heading"`
	Speed     float64   `json:"speed"`
	Accuracy  float64   `json:"accuracy"`
	Timestamp time.Time `json:"timestamp"`
}

type AssignmentResponse struct {
	ID          uuid.UUID  `json:"id"`
	RideID      uuid.UUID  `json:"ride_id"`
	DriverID    uuid.UUID  `json:"driver_id"`
	Status      string     `json:"status"`
	AssignedAt  time.Time  `json:"assigned_at"`
	RespondedAt *time.Time `json:"responded_at,omitempty"`
	ExpiresAt   time.Time  `json:"expires_at"`
}

type EarningsResponse struct {
	DriverID     uuid.UUID `json:"driver_id"`
	Date         string    `json:"date"`
	RideCount    int       `json:"ride_count"`
	GrossAmount  int64     `json:"gross_amount"`
	PlatformFee  int64     `json:"platform_fee"`
	NetAmount    int64     `json:"net_amount"`
	Currency     string    `json:"currency"`
}

type ListResponse struct {
	Data interface{} `json:"data"`
}

type HealthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}