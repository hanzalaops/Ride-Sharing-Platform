package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/ride-sharing/platform/services/location-service/internal/model"
	"github.com/ride-sharing/platform/services/location-service/internal/service"
	"github.com/rs/zerolog"
)

type LocationHandler struct {
	locService  service.LocationService
	wsService   service.WebSocketService
	logger      *zerolog.Logger
	upgrader    websocket.Upgrader
}

func NewLocationHandler(
	locService service.LocationService,
	wsService service.WebSocketService,
	logger *zerolog.Logger,
) *LocationHandler {
	return &LocationHandler{
		locService: locService,
		wsService:  wsService,
		logger:     logger,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin: func(r *http.Request) bool {
				return true // Allow all origins in development
			},
		},
	}
}

// UpdateDriverLocation handles POST /drivers/location
func (h *LocationHandler) UpdateDriverLocation(c *gin.Context) {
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

	update := &model.LocationUpdate{
		DriverID:  driverID.(uuid.UUID),
		Latitude:  req.Latitude,
		Longitude: req.Longitude,
		Heading:   req.Heading,
		Speed:     req.Speed,
		Accuracy:  req.Accuracy,
		Timestamp: time.Now(),
	}

	if err := h.locService.UpdateDriverLocation(c.Request.Context(), update); err != nil {
		h.logger.Error().Err(err).Msg("failed to update driver location")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to update location"})
		return
	}

	c.Status(http.StatusNoContent)
}

// GetDriverLocation handles GET /drivers/location
func (h *LocationHandler) GetDriverLocation(c *gin.Context) {
	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	loc, err := h.locService.GetDriverLocation(c.Request.Context(), driverID.(uuid.UUID))
	if err != nil {
		if err.Error() == "driver not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "location not found"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to get driver location")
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

// SubscribeToRide handles POST /rides/:id/subscribe
func (h *LocationHandler) SubscribeToRide(c *gin.Context) {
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

	sub, err := h.locService.SubscribeToRide(c.Request.Context(), userID.(uuid.UUID), userType.(string), rideID)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to create subscription")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to subscribe"})
		return
	}

	c.JSON(http.StatusCreated, SubscriptionResponse{
		SubscriptionID: sub.ID,
		ExpiresAt:      sub.ExpiresAt,
	})
}

// Unsubscribe handles DELETE /subscriptions/:id
func (h *LocationHandler) Unsubscribe(c *gin.Context) {
	idStr := c.Param("id")
	subscriptionID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid subscription id"})
		return
	}

	if err := h.locService.Unsubscribe(c.Request.Context(), subscriptionID); err != nil {
		h.logger.Error().Err(err).Msg("failed to unsubscribe")
		if err.Error() == "subscription not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "subscription not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to unsubscribe"})
		return
	}

	c.Status(http.StatusNoContent)
}

// GetRideTracking handles GET /rides/:id/tracking
func (h *LocationHandler) GetRideTracking(c *gin.Context) {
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

	_ = userID // Authorization check would go here

	tracking, err := h.locService.GetRideTracking(c.Request.Context(), rideID)
	if err != nil {
		if err.Error() == "driver not found" {
			c.JSON(http.StatusNotFound, ErrorResponse{Error: "tracking not found"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to get ride tracking")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get tracking"})
		return
	}

	c.JSON(http.StatusOK, TrackingResponse{
		RideID:        tracking.RideID,
		DriverID:      tracking.DriverID,
		DriverLat:     tracking.DriverLat,
		DriverLng:     tracking.DriverLng,
		DriverHeading: tracking.DriverHeading,
		DriverSpeed:   tracking.DriverSpeed,
		ETASeconds:    tracking.ETASeconds,
		Status:        tracking.Status,
		UpdatedAt:     tracking.UpdatedAt,
	})
}

// GetConnectionStats handles GET /stats/connections
func (h *LocationHandler) GetConnectionStats(c *gin.Context) {
	stats, err := h.locService.GetConnectionStats(c.Request.Context())
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to get connection stats")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get stats"})
		return
	}

	c.JSON(http.StatusOK, StatsResponse{
		TotalConnections:    stats.TotalConnections,
		DriverConnections:   stats.DriverConnections,
		CustomerConnections: stats.CustomerConnections,
		MessagesPerSecond:   stats.MessagesPerSecond,
		BroadcastLatencyMs:  stats.BroadcastLatencyMs,
	})
}

// DriverWebSocket handles GET /ws/driver
func (h *LocationHandler) DriverWebSocket(c *gin.Context) {
	driverID, exists := c.Get("driver_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to upgrade WebSocket")
		return
	}
	defer conn.Close()

	if err := h.wsService.HandleDriverConnection(c.Request.Context(), conn, driverID.(uuid.UUID)); err != nil {
		h.logger.Error().Err(err).Str("driver_id", driverID.(uuid.UUID).String()).Msg("driver WebSocket error")
	}
}

// CustomerWebSocket handles GET /ws/customer/ride/:id
func (h *LocationHandler) CustomerWebSocket(c *gin.Context) {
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

	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to upgrade WebSocket")
		return
	}
	defer conn.Close()

	if err := h.wsService.HandleCustomerConnection(c.Request.Context(), conn, userID.(uuid.UUID), rideID); err != nil {
		h.logger.Error().Err(err).Str("customer_id", userID.(uuid.UUID).String()).Msg("customer WebSocket error")
	}
}

// HealthCheck handles GET /health
func (h *LocationHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, HealthResponse{Status: "healthy", Service: "location-service"})
}

// Request/Response types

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

type SubscriptionResponse struct {
	SubscriptionID uuid.UUID `json:"subscription_id"`
	ExpiresAt      time.Time `json:"expires_at"`
}

type TrackingResponse struct {
	RideID        uuid.UUID `json:"ride_id"`
	DriverID      uuid.UUID `json:"driver_id"`
	DriverLat     float64   `json:"driver_lat"`
	DriverLng     float64   `json:"driver_lng"`
	DriverHeading float64   `json:"driver_heading"`
	DriverSpeed   float64   `json:"driver_speed"`
	ETASeconds    int       `json:"eta_seconds"`
	Status        string    `json:"status"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type StatsResponse struct {
	TotalConnections    int   `json:"total_connections"`
	DriverConnections   int   `json:"driver_connections"`
	CustomerConnections int   `json:"customer_connections"`
	MessagesPerSecond   int64 `json:"messages_per_second"`
	BroadcastLatencyMs  int64 `json:"broadcast_latency_ms"`
}

type HealthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}