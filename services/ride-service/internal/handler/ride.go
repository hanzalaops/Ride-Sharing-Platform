package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ride-sharing/platform/services/ride-service/internal/model"
	"github.com/ride-sharing/platform/services/ride-service/internal/service"
	"github.com/rs/zerolog"
)

type RideHandler struct {
	service service.RideService
	logger  *zerolog.Logger
}

func NewRideHandler(svc service.RideService, logger *zerolog.Logger) *RideHandler {
	return &RideHandler{service: svc, logger: logger}
}

// RequestRide handles POST /rides
func (h *RideHandler) RequestRide(c *gin.Context) {
	var req RequestRideRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	ride, err := h.service.RequestRide(c.Request.Context(), service.RequestRideRequest{
		CustomerID:      userID.(uuid.UUID),
		PickupLat:       req.PickupLat,
		PickupLng:       req.PickupLng,
		PickupAddress:   req.PickupAddress,
		DropoffLat:      req.DropoffLat,
		DropoffLng:      req.DropoffLng,
		DropoffAddress:  req.DropoffAddress,
		PaymentMethodID: req.PaymentMethodID,
		VehicleType:     req.VehicleType,
		IdempotencyKey:  req.IdempotencyKey,
	})
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to request ride")
		if err.Error() == "customer already has an active ride" {
			c.JSON(http.StatusConflict, ErrorResponse{Error: "you already have an active ride"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to request ride"})
		return
	}

	c.JSON(http.StatusCreated, RideResponse{
		RideID:      ride.ID,
		Status:      string(ride.Status),
		Pickup:      LocationResponse{Latitude: ride.PickupLat, Longitude: ride.PickupLng, Address: ride.PickupAddress},
		Dropoff:     LocationResponse{Latitude: ride.DropoffLat, Longitude: ride.DropoffLng, Address: ride.DropoffAddress},
		Fare:        FareResponse{Amount: ride.FareAmount, Currency: ride.FareCurrency},
		RequestedAt: ride.RequestedAt,
	})
}

// GetRide handles GET /rides/:id
func (h *RideHandler) GetRide(c *gin.Context) {
	idStr := c.Param("id")
	rideID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid ride id"})
		return
	}

	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	userType, _ := c.Get("user_type")
	if userType == nil {
		userType = "customer"
	}

	ride, err := h.service.GetRide(c.Request.Context(), rideID, userID.(uuid.UUID), userType.(string))
	if err != nil {
		if err.Error() == "ride not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "ride not found"})
			return
		}
		if err.Error() == "not authorized for this ride" {
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "not authorized"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to get ride")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get ride"})
		return
	}

	c.JSON(http.StatusOK, rideToResponse(ride))
}

// ListRides handles GET /rides
func (h *RideHandler) ListRides(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	userType, _ := c.Get("user_type")
	if userType == nil {
		userType = "customer"
	}

	limit := 20
	offset := 0
	if l := c.Query("limit"); l != "" {
		// parse
	}
	if o := c.Query("offset"); o != "" {
		// parse
	}

	var statuses []model.RideStatus
	if s := c.Query("status"); s != "" {
		// parse statuses
	}

	rides, total, err := h.service.ListRides(c.Request.Context(), userID.(uuid.UUID), userType.(string), statuses, limit, offset)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to list rides")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to list rides"})
		return
	}

	var resp []RideResponse
	for _, ride := range rides {
		resp = append(resp, rideToResponse(ride))
	}

	c.JSON(http.StatusOK, ListResponse{Data: resp, Total: total, Limit: limit, Offset: offset})
}

// CancelRide handles POST /rides/:id/cancel
func (h *RideHandler) CancelRide(c *gin.Context) {
	idStr := c.Param("id")
	rideID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid ride id"})
		return
	}

	var req CancelRideRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	userType, _ := c.Get("user_type")
	if userType == nil {
		userType = "customer"
	}

	err := h.service.CancelRide(c.Request.Context(), rideID, userID.(uuid.UUID), userType.(string), req.Reason)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to cancel ride")
		if err.Error() == "ride not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "ride not found"})
			return
		}
		if err.Error() == "not authorized for this ride" {
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "not authorized"})
			return
		}
		if err.Error() == "invalid ride status" {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "ride cannot be cancelled"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to cancel ride"})
		return
	}

	c.Status(http.StatusNoContent)
}

// RateRide handles POST /rides/:id/rate
func (h *RideHandler) RateRide(c *gin.Context) {
	idStr := c.Param("id")
	rideID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid ride id"})
		return
	}

	var req RateRideRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	userType, _ := c.Get("user_type")
	if userType == nil {
		userType = "customer"
	}

	err = h.service.RateRide(c.Request.Context(), rideID, userID.(uuid.UUID), userType.(string), req.Rating, req.Feedback)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to rate ride")
		if err.Error() == "ride not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "ride not found"})
			return
		}
		if err.Error() == "invalid ride status" {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "ride not completed"})
			return
		}
		if err.Error() == "not authorized for this ride" {
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "not authorized"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to rate ride"})
		return
	}

	c.Status(http.StatusNoContent)
}

// AcceptRide handles POST /rides/:id/accept (driver)
func (h *RideHandler) AcceptRide(c *gin.Context) {
	idStr := c.Param("id")
	rideID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid ride id"})
		return
	}

	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	err := h.service.AcceptRide(c.Request.Context(), rideID, driverID.(uuid.UUID))
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to accept ride")
		if err.Error() == "ride not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "ride not found"})
			return
		}
		if err.Error() == "driver not assigned to this ride" {
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "not assigned to this ride"})
			return
		}
		if err.Error() == "invalid ride status" {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "ride cannot be accepted"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to accept ride"})
		return
	}

	c.Status(http.StatusNoContent)
}

// StartRide handles POST /rides/:id/start (driver)
func (h *RideHandler) StartRide(c *gin.Context) {
	idStr := c.Param("id")
	rideID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid ride id"})
		return
	}

	var req StartRideRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	err = h.service.StartRide(c.Request.Context(), rideID, driverID.(uuid.UUID), req.Latitude, req.Longitude)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to start ride")
		if err.Error() == "ride not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "ride not found"})
			return
		}
		if err.Error() == "driver not assigned to this ride" {
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "not assigned to this ride"})
			return
		}
		if err.Error() == "invalid ride status" {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "ride cannot be started"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to start ride"})
		return
	}

	c.Status(http.StatusNoContent)
}

// CompleteRide handles POST /rides/:id/complete (driver)
func (h *RideHandler) CompleteRide(c *gin.Context) {
	idStr := c.Param("id")
	rideID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid ride id"})
		return
	}

	var req CompleteRideRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	err = h.service.CompleteRide(c.Request.Context(), rideID, driverID.(uuid.UUID), req.Latitude, req.Longitude, req.DistanceMeters, req.DurationSeconds)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to complete ride")
		if err.Error() == "ride not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "ride not found"})
			return
		}
		if err.Error() == "driver not assigned to this ride" {
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "not assigned to this ride"})
			return
		}
		if err.Error() == "invalid ride status" {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "ride cannot be completed"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to complete ride"})
		return
	}

	c.Status(http.StatusNoContent)
}

// RejectRide handles POST /rides/:id/reject (driver)
func (h *RideHandler) RejectRide(c *gin.Context) {
	idStr := c.Param("id")
	rideID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid ride id"})
		return
	}

	var req RejectRideRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	err = h.service.RejectRide(c.Request.Context(), rideID, driverID.(uuid.UUID), req.Reason)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to reject ride")
		if err.Error() == "ride not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "ride not found"})
			return
		}
		if err.Error() == "driver not assigned to this ride" {
			c.JSON(http.StatusForbidden, ErrorResponse{Error: "not assigned to this ride"})
			return
		}
		if err.Error() == "invalid ride status" {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "ride cannot be rejected"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to reject ride"})
		return
	}

	c.Status(http.StatusNoContent)
}

// GetAssignedRides handles GET /driver/rides
func (h *RideHandler) GetAssignedRides(c *gin.Context) {
	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	var statuses []model.RideStatus
	if s := c.Query("status"); s != "" {
		// parse
	}

	rides, err := h.service.GetAssignedRides(c.Request.Context(), driverID.(uuid.UUID), statuses)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to get assigned rides")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get rides"})
		return
	}

	var resp []RideResponse
	for _, ride := range rides {
		resp = append(resp, rideToResponse(ride))
	}

	c.JSON(http.StatusOK, ListResponse{Data: resp})
}

// StreamRideUpdates handles GET /rides/:id/stream
func (h *RideHandler) StreamRideUpdates(c *gin.Context) {
	idStr := c.Param("id")
	rideID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid ride id"})
		return
	}

	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	userType, _ := c.Get("user_type")
	if userType == nil {
		userType = "customer"
	}

	updates, err := h.service.StreamRideUpdates(c.Request.Context(), rideID, userID.(uuid.UUID), userType.(string))
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to stream ride updates")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to stream updates"})
		return
	}

	// SSE response
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")

	for update := range updates {
		c.SSEvent("location_update", update)
		c.Writer.Flush()
	}
}

// HealthCheck handles GET /health
func (h *RideHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, HealthResponse{Status: "healthy", Service: "ride-service"})
}

// Request/Response types

type RequestRideRequest struct {
	PickupLat       float64  `json:"pickup_lat" binding:"required"`
	PickupLng       float64  `json:"pickup_lng" binding:"required"`
	PickupAddress   string   `json:"pickup_address" binding:"required"`
	DropoffLat      float64  `json:"dropoff_lat" binding:"required"`
	DropoffLng      float64  `json:"dropoff_lng" binding:"required"`
	DropoffAddress  string   `json:"dropoff_address" binding:"required"`
	PaymentMethodID *string  `json:"payment_method_id"`
	VehicleType     string   `json:"vehicle_type" binding:"required,oneof=sedan suv van bike"`
	IdempotencyKey  string   `json:"idempotency_key"`
}

type RideResponse struct {
	RideID      uuid.UUID          `json:"ride_id"`
	Status      string             `json:"status"`
	Pickup      LocationResponse   `json:"pickup"`
	Dropoff     LocationResponse   `json:"dropoff"`
	Fare        FareResponse       `json:"fare"`
	DriverID    *uuid.UUID         `json:"driver_id,omitempty"`
	RequestedAt time.Time          `json:"requested_at"`
	MatchedAt   *time.Time         `json:"matched_at,omitempty"`
	AcceptedAt  *time.Time         `json:"accepted_at,omitempty"`
	StartedAt   *time.Time         `json:"started_at,omitempty"`
	CompletedAt *time.Time         `json:"completed_at,omitempty"`
	Rating      *RatingResponse    `json:"rating,omitempty"`
}

type LocationResponse struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Address   string  `json:"address"`
}

type FareResponse struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

type RatingResponse struct {
	DriverRating   int    `json:"driver_rating"`
	CustomerRating int    `json:"customer_rating"`
	DriverFeedback string `json:"driver_feedback"`
	CustomerFeedback string `json:"customer_feedback"`
	RatedAt        time.Time `json:"rated_at"`
}

type CancelRideRequest struct {
	Reason model.CancellationReason `json:"reason" binding:"required"`
}

type RateRideRequest struct {
	Rating   int    `json:"rating" binding:"required,min=1,max=5"`
	Feedback string `json:"feedback"`
}

type StartRideRequest struct {
	Latitude  float64 `json:"latitude" binding:"required"`
	Longitude float64 `json:"longitude" binding:"required"`
}

type CompleteRideRequest struct {
	Latitude       float64 `json:"latitude" binding:"required"`
	Longitude      float64 `json:"longitude" binding:"required"`
	DistanceMeters int64   `json:"distance_meters" binding:"required"`
	DurationSeconds int64  `json:"duration_seconds" binding:"required"`
}

type RejectRideRequest struct {
	Reason string `json:"reason"`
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

func rideToResponse(ride *model.Ride) RideResponse {
	resp := RideResponse{
		RideID:      ride.ID,
		Status:      string(ride.Status),
		Pickup:      LocationResponse{Latitude: ride.PickupLat, Longitude: ride.PickupLng, Address: ride.PickupAddress},
		Dropoff:     LocationResponse{Latitude: ride.DropoffLat, Longitude: ride.DropoffLng, Address: ride.DropoffAddress},
		Fare:        FareResponse{Amount: ride.FareAmount, Currency: ride.FareCurrency},
		RequestedAt: ride.RequestedAt,
		MatchedAt:   ride.MatchedAt,
		AcceptedAt:  ride.AcceptedAt,
		StartedAt:   ride.StartedAt,
		CompletedAt: ride.CompletedAt,
	}
	if ride.DriverID != nil {
		resp.DriverID = ride.DriverID
	}
	if ride.Rating != nil {
		resp.Rating = &RatingResponse{
			DriverRating:   ride.Rating.DriverRating,
			CustomerRating: ride.Rating.CustomerRating,
			DriverFeedback: ride.Rating.DriverFeedback,
			CustomerFeedback: ride.Rating.CustomerFeedback,
			RatedAt:        ride.Rating.RatedAt,
		}
	}
	return resp
}