package middleware

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/ride-sharing/platform/services/auth-service/internal/service"
	"github.com/rs/zerolog"
)

type AuthMiddleware struct {
	authService *service.AuthService
	jwtSecret   []byte
	logger      *zerolog.Logger
}

func NewAuthMiddleware(authService *service.AuthService, jwtSecret string, logger *zerolog.Logger) *AuthMiddleware {
	return &AuthMiddleware{
		authService: authService,
		jwtSecret:   []byte(jwtSecret),
		logger:      logger,
	}
}

func (m *AuthMiddleware) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := extractToken(c)
		if token == "" {
			m.logger.Debug().Msg("missing authorization token")
			c.Error(&gin.Error{
				Err:  fmt.Errorf("authorization required"),
				Type: gin.ErrorTypePublic,
				Meta: gin.H{"code": "UNAUTHORIZED"},
			})
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "authorization required",
				"code":  "UNAUTHORIZED",
			})
			return
		}

		claims, err := m.validateToken(token)
		if err != nil {
			m.logger.Debug().Err(err).Msg("invalid token")
			c.Error(&gin.Error{
				Err:  err,
				Type: gin.ErrorTypePublic,
				Meta: gin.H{"code": "INVALID_TOKEN"},
			})
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "invalid token",
				"code":  "INVALID_TOKEN",
			})
			return
		}

		// Add user info to context
		ctx := context.WithValue(c.Request.Context(), "user_id", claims.UserID)
		ctx = context.WithValue(ctx, "email", claims.Email)
		ctx = context.WithValue(ctx, "role", claims.Role)
		ctx = context.WithValue(ctx, "session_id", claims.SessionID)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}

func (m *AuthMiddleware) RequireRole(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role, exists := c.Get("role")
		if !exists {
			c.Error(&gin.Error{
				Err:  fmt.Errorf("role not found"),
				Type: gin.ErrorTypePublic,
				Meta: gin.H{"code": "FORBIDDEN"},
			})
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": "forbidden",
				"code":  "FORBIDDEN",
			})
			return
		}

		allowed := false
		for _, r := range roles {
			if role == r {
				allowed = true
				break
			}
		}

		if !allowed {
			m.logger.Debug().Str("role", role.(string)).Strs("required", roles).Msg("insufficient role")
			c.Error(&gin.Error{
				Err:  fmt.Errorf("insufficient permissions"),
				Type: gin.ErrorTypePublic,
				Meta: gin.H{"code": "INSUFFICIENT_PERMISSIONS", "required_roles": roles},
			})
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": "insufficient permissions",
				"code":  "INSUFFICIENT_PERMISSIONS",
			})
			return
		}

		c.Next()
	}
}

func (m *AuthMiddleware) OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := extractToken(c)
		if token == "" {
			c.Next()
			return
		}

		claims, err := m.validateToken(token)
		if err != nil {
			c.Next()
			return
		}

		ctx := context.WithValue(c.Request.Context(), "user_id", claims.UserID)
		ctx = context.WithValue(ctx, "email", claims.Email)
		ctx = context.WithValue(ctx, "role", claims.Role)
		ctx = context.WithValue(ctx, "session_id", claims.SessionID)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}

func (m *AuthMiddleware) validateToken(tokenString string) (*service.Claims, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return m.jwtSecret, nil
	}, jwt.WithValidMethods([]string{"HS256"}))

	if err != nil {
		return nil, err
	}

	if !token.Valid {
		return nil, jwt.ErrTokenInvalidClaims
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, jwt.ErrTokenInvalidClaims
	}

	// Verify standard claims
	if err := claims.Valid(); err != nil {
		return nil, err
	}

	userIDStr, _ := claims["sub"].(string)
	userID, _ := uuid.Parse(userIDStr)
	email, _ := claims["email"].(string)
	role, _ := claims["role"].(string)
	sessionIDStr, _ := claims["session_id"].(string)
	sessionID, _ := uuid.Parse(sessionIDStr)

	return &service.Claims{
		UserID:    userID,
		Email:     email,
		Role:      role,
		SessionID: sessionID,
	}, nil
}

func extractToken(c *gin.Context) string {
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		return ""
	}

	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		return ""
	}

	return parts[1]
}

// GetUserID extracts user ID from context
func GetUserID(c *gin.Context) (uuid.UUID, bool) {
	val, exists := c.Get("user_id")
	if !exists {
		return uuid.Nil, false
	}
	id, ok := val.(uuid.UUID)
	return id, ok
}

// GetUserEmail extracts email from context
func GetUserEmail(c *gin.Context) (string, bool) {
	val, exists := c.Get("email")
	if !exists {
		return "", false
	}
	email, ok := val.(string)
	return email, ok
}

// GetUserRole extracts role from context
func GetUserRole(c *gin.Context) (string, bool) {
	val, exists := c.Get("role")
	if !exists {
		return "", false
	}
	role, ok := val.(string)
	return role, ok
}

// GetSessionID extracts session ID from context
func GetSessionID(c *gin.Context) (uuid.UUID, bool) {
	val, exists := c.Get("session_id")
	if !exists {
		return uuid.Nil, false
	}
	id, ok := val.(uuid.UUID)
	return id, ok
}

// RequestID middleware adds request ID to context and response header
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = uuid.New().String()
		}
		c.Header("X-Request-ID", requestID)
		ctx := context.WithValue(c.Request.Context(), "request_id", requestID)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

// Logger middleware logs HTTP requests
func Logger(logger *zerolog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()
		clientIP := c.ClientIP()
		method := c.Request.Method
		requestID := c.GetHeader("X-Request-ID")

		logger.Info().
			Str("request_id", requestID).
			Str("method", method).
			Str("path", path).
			Str("query", query).
			Int("status", status).
			Str("client_ip", clientIP).
			Dur("latency", latency).
			Msg("HTTP request")
	}
}

// Recovery middleware recovers from panics
func Recovery(logger *zerolog.Logger) gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
		requestID := c.GetHeader("X-Request-ID")
		logger.Error().
			Str("request_id", requestID).
			Interface("panic", recovered).
			Msg("panic recovered")
		c.AbortWithStatusJSON(500, gin.H{"error": "internal server error"})
	})
}