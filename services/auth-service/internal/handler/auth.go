package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ride-sharing/platform/services/auth-service/internal/service"
	"github.com/rs/zerolog"
)

type AuthHandler struct {
	authService *service.AuthService
	logger      *zerolog.Logger
}

func NewAuthHandler(authService *service.AuthService, logger *zerolog.Logger) *AuthHandler {
	return &AuthHandler{
		authService: authService,
		logger:      logger,
	}
}

// Register handles user registration
// @Summary Register a new user
// @Description Register a new customer or driver account
// @Tags auth
// @Accept json
// @Produce json
// @Param request body RegisterRequest true "Registration request"
// @Success 201 {object} RegisterResponse
// @Failure 400 {object} ErrorResponse
// @Failure 409 {object} ErrorResponse
// @Router /auth/register [post]
func (h *AuthHandler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.Debug().Err(err).Msg("invalid register request")
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	user, err := h.authService.Register(c.Request.Context(), req.Email, req.Phone, req.Password, req.Role)
	if err != nil {
		h.logger.Error().Err(err).Msg("registration failed")
		if err.Error() == "user already exists" {
			c.JSON(http.StatusConflict, ErrorResponse{Error: "user already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "registration failed"})
		return
	}

	c.JSON(http.StatusCreated, RegisterResponse{
		UserID:    user.ID,
		Email:     user.Email,
		Role:      user.Role,
		CreatedAt: user.CreatedAt,
	})
}

// Login handles user login
// @Summary User login
// @Description Authenticate user and return access/refresh tokens
// @Tags auth
// @Accept json
// @Produce json
// @Param request body LoginRequest true "Login request"
// @Success 200 {object} TokenResponse
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Router /auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.Debug().Err(err).Msg("invalid login request")
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	userAgent := c.GetHeader("User-Agent")
	ipAddress := c.ClientIP()

	tokens, err := h.authService.Login(c.Request.Context(), req.Email, req.Password, userAgent, ipAddress)
	if err != nil {
		h.logger.Warn().Err(err).Str("email", req.Email).Msg("login failed")
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "invalid credentials"})
		return
	}

	c.JSON(http.StatusOK, TokenResponse{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		ExpiresIn:    tokens.ExpiresIn,
		TokenType:    "Bearer",
	})
}

// RefreshToken handles token refresh
// @Summary Refresh access token
// @Description Get a new access token using refresh token
// @Tags auth
// @Accept json
// @Produce json
// @Param request body RefreshTokenRequest true "Refresh token request"
// @Success 200 {object} TokenResponse
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Router /auth/refresh [post]
func (h *AuthHandler) RefreshToken(c *gin.Context) {
	var req RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.Debug().Err(err).Msg("invalid refresh request")
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	userAgent := c.GetHeader("User-Agent")
	ipAddress := c.ClientIP()

	tokens, err := h.authService.RefreshToken(c.Request.Context(), req.RefreshToken, userAgent, ipAddress)
	if err != nil {
		h.logger.Warn().Err(err).Msg("token refresh failed")
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "invalid refresh token"})
		return
	}

	c.JSON(http.StatusOK, TokenResponse{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		ExpiresIn:    tokens.ExpiresIn,
		TokenType:    "Bearer",
	})
}

// Logout handles user logout
// @Summary User logout
// @Description Revoke the current refresh token
// @Tags auth
// @Accept json
// @Produce json
// @Param request body LogoutRequest true "Logout request"
// @Success 204 "No Content"
// @Failure 400 {object} ErrorResponse
// @Router /auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	var req LogoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.Debug().Err(err).Msg("invalid logout request")
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	if err := h.authService.Logout(c.Request.Context(), req.RefreshToken); err != nil {
		h.logger.Error().Err(err).Msg("logout failed")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "logout failed"})
		return
	}

	c.Status(http.StatusNoContent)
}

// LogoutAll handles logout from all devices
// @Summary Logout from all devices
// @Description Revoke all refresh tokens for the current user
// @Tags auth
// @Security BearerAuth
// @Produce json
// @Success 204 "No Content"
// @Failure 401 {object} ErrorResponse
// @Router /auth/logout-all [post]
func (h *AuthHandler) LogoutAll(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	if err := h.authService.LogoutAll(c.Request.Context(), userID.(uuid.UUID)); err != nil {
		h.logger.Error().Err(err).Msg("logout all failed")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "logout failed"})
		return
	}

	c.Status(http.StatusNoContent)
}

// GetProfile returns current user profile
// @Summary Get current user profile
// @Tags auth
// @Security BearerAuth
// @Produce json
// @Success 200 {object} ProfileResponse
// @Failure 401 {object} ErrorResponse
// @Router /auth/me [get]
func (h *AuthHandler) GetProfile(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthorized"})
		return
	}

	user, err := h.authService.GetUser(c.Request.Context(), userID.(uuid.UUID))
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to get user")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to get profile"})
		return
	}

	c.JSON(http.StatusOK, ProfileResponse{
		UserID:         user.ID,
		Email:          user.Email,
		Phone:          user.Phone,
		Role:           user.Role,
		EmailVerified:  user.EmailVerified,
		PhoneVerified:  user.PhoneVerified,
		CreatedAt:      user.CreatedAt,
		LastLoginAt:    user.LastLoginAt,
	})
}

// CreateAPIKey creates a new API key
// @Summary Create API key
// @Description Create a new API key for service-to-service communication
// @Tags auth
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body CreateAPIKeyRequest true "Create API key request"
// @Success 201 {object} CreateAPIKeyResponse
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Router /auth/api-keys [post]
func (h *AuthHandler) CreateAPIKey(c *gin.Context) {
	var req CreateAPIKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.Debug().Err(err).Msg("invalid create api key request")
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return
	}

	key, rawKey, err := h.authService.CreateAPIKey(c.Request.Context(), req.Name, req.ServiceName, req.Scopes, req.TTL)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to create api key")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to create api key"})
		return
	}

	c.JSON(http.StatusCreated, CreateAPIKeyResponse{
		KeyID:       key.ID,
		Name:        key.Name,
		Key:         rawKey, // Only returned once!
		ServiceName: key.ServiceName,
		Scopes:      key.Scopes,
		ExpiresAt:   key.ExpiresAt,
		CreatedAt:   key.CreatedAt,
	})
}

// ListAPIKeys lists API keys
// @Summary List API keys
// @Tags auth
// @Security BearerAuth
// @Produce json
// @Param service_name query string false "Filter by service name"
// @Success 200 {object} ListAPIKeysResponse
// @Failure 401 {object} ErrorResponse
// @Router /auth/api-keys [get]
func (h *AuthHandler) ListAPIKeys(c *gin.Context) {
	serviceName := c.Query("service_name")

	keys, err := h.authService.ListAPIKeys(c.Request.Context(), serviceName)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to list api keys")
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "failed to list api keys"})
		return
	}

	var resp []APIKeyResponse
	for _, k := range keys {
		resp = append(resp, APIKeyResponse{
			KeyID:       k.ID,
			Name:        k.Name,
			KeyPrefix:   k.KeyPrefix,
			ServiceName: k.ServiceName,
			Scopes:      k.Scopes,
			ExpiresAt:   k.ExpiresAt,
			LastUsedAt:  k.LastUsedAt,
			CreatedAt:   k.CreatedAt,
		})
	}

	c.JSON(http.StatusOK, ListAPIKeysResponse{APIKeys: resp})
}

// RevokeAPIKey revokes an API key
// @Summary Revoke API key
// @Tags auth
// @Security BearerAuth
// @Param key_id path string true "API Key ID"
// @Success 204 "No Content"
// @Failure 401 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Router /auth/api-keys/{key_id} [delete]
func (h *AuthHandler) RevokeAPIKey(c *gin.Context) {
	keyIDStr := c.Param("key_id")
	keyID, err := uuid.Parse(keyIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid key id"})
		return
	}

	if err := h.authService.RevokeAPIKey(c.Request.Context(), keyID); err != nil {
		h.logger.Error().Err(err).Msg("failed to revoke api key")
		c.JSON(http.StatusNotFound, ErrorResponse{Error: "api key not found"})
		return
	}

	c.Status(http.StatusNoContent)
}

// HealthCheck returns service health
// @Summary Health check
// @Tags health
// @Produce json
// @Success 200 {object} HealthResponse
// @Router /health [get]
func (h *AuthHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, HealthResponse{
		Status:  "healthy",
		Service: "auth-service",
	})
}

// Request/Response types

type RegisterRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Phone    string `json:"phone"`
	Password string `json:"password" binding:"required,min=8"`
	Role     string `json:"role" binding:"required,oneof=customer driver"`
}

type RegisterResponse struct {
	UserID    uuid.UUID `json:"user_id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	TokenType    string `json:"token_type"`
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type ProfileResponse struct {
	UserID         uuid.UUID  `json:"user_id"`
	Email          string     `json:"email"`
	Phone          *string    `json:"phone,omitempty"`
	Role           string     `json:"role"`
	EmailVerified  bool       `json:"email_verified"`
	PhoneVerified  bool       `json:"phone_verified"`
	CreatedAt      time.Time  `json:"created_at"`
	LastLoginAt    *time.Time `json:"last_login_at,omitempty"`
}

type CreateAPIKeyRequest struct {
	Name        string   `json:"name" binding:"required"`
	ServiceName string   `json:"service_name" binding:"required"`
	Scopes      []string `json:"scopes"`
	TTL         int64    `json:"ttl_seconds"` // 0 = no expiry
}

type CreateAPIKeyResponse struct {
	KeyID       uuid.UUID  `json:"key_id"`
	Name        string     `json:"name"`
	Key         string     `json:"key"` // Only returned once!
	ServiceName string     `json:"service_name"`
	Scopes      []string   `json:"scopes"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type APIKeyResponse struct {
	KeyID       uuid.UUID  `json:"key_id"`
	Name        string     `json:"name"`
	KeyPrefix   string     `json:"key_prefix"`
	ServiceName string     `json:"service_name"`
	Scopes      []string   `json:"scopes"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type ListAPIKeysResponse struct {
	APIKeys []APIKeyResponse `json:"api_keys"`
}

type HealthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}