package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ride-sharing/platform/services/rating-service/internal/service"
	"github.com/rs/zerolog"
)

type RatingHandler struct {
	service service.RatingService
	logger  *zerolog.Logger
}

func NewRatingHandler(svc service.RatingService, logger *zerolog.Logger) *RatingHandler {
	return &RatingHandler{service: svc, logger: logger}
}

// SubmitDriverRating handles POST /ratings/driver
func (h *RatingHandler) SubmitDriverRating(c *gin.Context) {
	var req struct {
		RideID             string `json:"ride_id" binding:"required,uuid"`
		CustomerID         string `json:"customer_id" binding:"required,uuid"`
		DriverID           string `json:"driver_id" binding:"required,uuid"`
		OverallRating      int    `json:"overall_rating" binding:"required,min=1,max=5"`
		DrivingRating      *int   `json:"driving_rating,omitempty"`
		CleanlinessRating  *int   `json:"cleanliness_rating,omitempty"`
		CommunicationRating *int  `json:"communication_rating,omitempty"`
		PunctualityRating  *int   `json:"punctuality_rating,omitempty"`
		SafetyRating       *int   `json:"safety_rating,omitempty"`
		Comment            string `json:"comment"`
		IdempotencyKey     string `json:"idempotency_key"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.Debug().Err(err).Msg("invalid submit driver rating request")
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	rideID, _ := uuid.Parse(req.RideID)
	customerID, _ := uuid.Parse(req.CustomerID)
	driverID, _ := uuid.Parse(req.DriverID)

	rating, err := h.service.SubmitDriverRating(c.Request.Context(), service.SubmitDriverRatingRequest{
		RideID:             rideID,
		CustomerID:        customerID,
		DriverID:          driverID,
		OverallRating:     req.OverallRating,
		DrivingRating:     req.DrivingRating,
		CleanlinessRating: req.CleanlinessRating,
		CommunicationRating: req.CommunicationRating,
		PunctualityRating: req.PunctualityRating,
		SafetyRating:      req.SafetyRating,
		Comment:           req.Comment,
		IdempotencyKey:    req.IdempotencyKey,
	})

	if err != nil {
		h.logger.Error().Err(err).Msg("failed to submit driver rating")
		if err.Error() == "rating already exists for this ride" {
			c.JSON(http.StatusConflict, gin.H{"error": "already rated this ride"})
			return
		}
		if err.Error() == "invalid rating value" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid rating value"})
			return
		}
		if err.Error() == "cannot rate yourself" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "cannot rate yourself"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to submit rating"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"rating_id":      rating.ID,
		"ride_id":        rating.RideID,
		"customer_id":    rating.RaterID,
		"driver_id":      rating.RateeID,
		"overall_rating": rating.OverallRating,
		"status":         rating.Status,
		"submitted_at":   rating.SubmittedAt,
	})
}

// SubmitCustomerRating handles POST /ratings/customer
func (h *RatingHandler) SubmitCustomerRating(c *gin.Context) {
	var req struct {
		RideID          string `json:"ride_id" binding:"required,uuid"`
		DriverID        string `json:"driver_id" binding:"required,uuid"`
		CustomerID      string `json:"customer_id" binding:"required,uuid"`
		OverallRating   int    `json:"overall_rating" binding:"required,min=1,max=5"`
		Comment         string `json:"comment"`
		IdempotencyKey  string `json:"idempotency_key"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.Debug().Err(err).Msg("invalid submit customer rating request")
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	rideID, _ := uuid.Parse(req.RideID)
	driverID, _ := uuid.Parse(req.DriverID)
	customerID, _ := uuid.Parse(req.CustomerID)

	rating, err := h.service.SubmitCustomerRating(c.Request.Context(), service.SubmitCustomerRatingRequest{
		RideID:        uuid.MustParse(req.RideID),
		DriverID:      uuid.MustParse(req.DriverID),
		CustomerID:    uuid.MustParse(req.CustomerID),
		OverallRating: req.OverallRating,
		Comment:       req.Comment,
		IdempotencyKey: req.IdempotencyKey,
	})

	if err != nil {
		h.logger.Error().Err(err).Msg("failed to submit customer rating")
		if err.Error() == "rating already exists for this ride" {
			c.JSON(http.StatusConflict, gin.H{"error": "already rated this ride"})
			return
		}
		if err.Error() == "invalid rating value" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid rating value"})
			return
		}
		if err.Error() == "cannot rate yourself" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "cannot rate yourself"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to submit rating"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"rating_id":      rating.ID,
		"ride_id":        rating.RideID,
		"driver_id":      rating.RaterID,
		"customer_id":    rating.RateeID,
		"overall_rating": rating.OverallRating,
		"status":         rating.Status,
		"submitted_at":   rating.SubmittedAt,
	})
}

// GetRating handles GET /ratings/:id
func (h *RatingHandler) GetRating(c *gin.Context) {
	idStr := c.Param("id")
	ratingID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid rating id"})
		return
	}

	rating, err := h.service.GetRating(c.Request.Context(), ratingID)
	if err != nil {
		if err.Error() == "rating not found" {
			c.JSON(http.StatusNotFound, gin.H{"error": "rating not found"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to get rating")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get rating"})
		return
	}

	c.JSON(http.StatusOK, rating)
}

// GetRideRating handles GET /rides/:id/rating
func (h *RatingHandler) GetRideRating(c *gin.Context) {
	idStr := c.Param("rideId")
	rideID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid ride id"})
		return
	}

	rating, err := h.service.GetRideRating(c.Request.Context(), rideID)
	if err != nil {
		if err.Error() == "rating not found" {
			c.JSON(http.StatusNotFound, gin.H{"error": "rating not found"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to get ride rating")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get ride rating"})
		return
	}

	c.JSON(http.StatusOK, rating)
}

// ListRatings handles GET /ratings
func (h *RatingHandler) ListRatings(c *gin.Context) {
	userIDStr := c.Query("user_id")
	userType := c.DefaultQuery("user_type", "ratee") // "rater" or "ratee"
	limit := 20
	offset := 0

	if l := c.Query("limit"); l != "" {
		// parse limit
	}
	if o := c.Query("offset"); o != "" {
		// parse offset
	}

	if userIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id query parameter required"})
		return
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user_id"})
		return
	}

	var ratings []*model.Rating
	var total int
	var err error

	if userType == "rater" {
		ratings, total, err = h.service.GetRatingsByRater(c.Request.Context(), uuid.MustParse(userIDStr), 20, 0)
	} else {
		ratings, total, err = h.service.GetRatingsByRatee(c.Request.Context(), uuid.MustParse(userIDStr), 20, 0)
	}

	if err != nil {
		h.logger.Error().Err(err).Msg("failed to list ratings")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list ratings"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  ratings,
		"total": total,
		"limit": 20,
		"offset": 0,
	})
}

// SubmitDispute handles POST /ratings/:id/dispute
func (h *RatingHandler) SubmitDispute(c *gin.Context) {
	idStr := c.Param("id")
	ratingID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid rating id"})
		return
	}

	var req struct {
		DisputerID string `json:"disputer_id" binding:"required,uuid"`
		Reason     string `json:"reason" binding:"required"`
		Evidence   string `json:"evidence"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	dispute, err := h.service.SubmitDispute(c.Request.Context(), service.SubmitDisputeRequest{
		RatingID:   ratingID,
		DisputerID: uuid.MustParse(req.DisputerID),
		Reason:     req.Reason,
		Evidence:   req.Evidence,
	})

	if err != nil {
		if err.Error() == "rating not found" {
			c.JSON(http.StatusNotFound, gin.H{"error": "rating not found"})
			return
		}
		if err.Error() == "rating not yet submitted" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "rating not yet submitted"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to submit dispute")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to submit dispute"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"dispute_id":   dispute.ID,
		"rating_id":    dispute.RatingID,
		"disputer_id":  dispute.DisputerID,
		"reason":       dispute.Reason,
		"status":       dispute.Status,
		"created_at":   dispute.CreatedAt,
	})
}

// GetDispute handles GET /disputes/:id
func (h *RatingHandler) GetDispute(c *gin.Context) {
	idStr := c.Param("id")
	disputeID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid dispute id"})
		return
	}

	dispute, err := h.service.GetDispute(c.Request.Context(), disputeID)
	if err != nil {
		if err.Error() == "dispute not found" {
			c.JSON(http.StatusNotFound, gin.H{"error": "dispute not found"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to get dispute")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get dispute"})
		return
	}

	c.JSON(http.StatusOK, dispute)
}

// ResolveDispute handles PUT /disputes/:id/resolve
func (h *RatingHandler) ResolveDispute(c *gin.Context) {
	idStr := c.Param("id")
	disputeID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid dispute id"})
		return
	}

	var req struct {
		Resolution string `json:"resolution" binding:"required"`
		ResolverID string `json:"resolver_id" binding:"required,uuid"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if err := h.service.ResolveDispute(c.Request.Context(), disputeID, req.Resolution, uuid.MustParse(req.ResolverID)); err != nil {
		if err.Error() == "dispute not found" {
			c.JSON(http.StatusNotFound, gin.H{"error": "dispute not found"})
			return
		}
		if err.Error() == "dispute is not open" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "dispute is not open"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to resolve dispute")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve dispute"})
		return
	}

	c.Status(http.StatusNoContent)
}

// GetDriverProfile handles GET /drivers/:id/profile
func (h *RatingHandler) GetDriverProfile(c *gin.Context) {
	idStr := c.Param("id")
	driverID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid driver id"})
		return
	}

	profile, err := h.service.GetDriverProfile(c.Request.Context(), driverID)
	if err != nil {
		if err.Error() == "driver profile not found" {
			c.JSON(http.StatusNotFound, gin.H{"error": "driver profile not found"})
			return
		}
		h.logger.Error().Err(err).Msg("failed to get driver profile")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get driver profile"})
		return
	}

	c.JSON(http.StatusOK, profile)
}

// GetDriverLeaderboard handles GET /drivers/leaderboard
func (h *RatingHandler) GetDriverLeaderboard(c *gin.Context) {
	limit := 10
	if l := c.Query("limit"); l != "" {
		// parse
	}

	profiles, err := h.service.GetDriverLeaderboard(c.Request.Context(), limit)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to get driver leaderboard")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get leaderboard"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": profiles})
}

// GetDriversByTier handles GET /drivers/tier/:tier
func (h *RatingHandler) GetDriversByTier(c *gin.Context) {
	tier := c.Param("tier")
	limit := 20
	if l := c.Query("limit"); l != "" {
		// parse
	}

	profiles, err := h.service.GetDriversByTier(c.Request.Context(), tier, limit)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to get drivers by tier")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get drivers by tier"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": profiles, "tier": tier})
}

// GetDriverAggregateRating handles GET /drivers/:id/rating/aggregate
func (h *RatingHandler) GetDriverAggregateRating(c *gin.Context) {
	idStr := c.Param("id")
	driverID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid driver id"})
		return
	}

	aggregate, err := h.service.GetDriverAggregateRating(c.Request.Context(), driverID)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to get driver aggregate rating")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get aggregate rating"})
		return
	}

	c.JSON(http.StatusOK, aggregate)
}

// GetRatingEvents handles GET /ratings/:id/events
func (h *RatingHandler) GetRatingEvents(c *gin.Context) {
	idStr := c.Param("id")
	ratingID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid rating id"})
		return
	}

	events, err := h.service.GetRatingEvents(c.Request.Context(), ratingID, "rating", 50)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to get rating events")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get events"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": events})
}

// HealthCheck handles GET /health
func (h *RatingHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "rating-service"})
}

// Request/Response types for API documentation
type ErrorResponse struct {
	Error string `json:"error"`
}

type RatingResponse struct {
	RatingID     uuid.UUID `json:"rating_id"`
	RideID       uuid.UUID `json:"ride_id"`
	CustomerID   uuid.UUID `json:"customer_id"`
	DriverID     uuid.UUID `json:"driver_id"`
	OverallRating int       `json:"overall_rating"`
	Status       string     `json:"status"`
	SubmittedAt  *time.Time `json:"submitted_at"`
}