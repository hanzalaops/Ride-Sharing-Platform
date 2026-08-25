package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/ride-sharing/platform/services/auth-service/internal/model"
	"github.com/ride-sharing/platform/services/auth-service/internal/repository"
	"github.com/rs/zerolog"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUserInactive       = errors.New("user account is inactive")
	ErrEmailNotVerified   = errors.New("email not verified")
	ErrPhoneNotVerified   = errors.New("phone not verified")
)

type AuthService interface {
	Register(ctx context.Context, email, phone, password, role string) (*model.User, error)
	Login(ctx context.Context, email, password, userAgent, ipAddress string) (*TokenPair, error)
	RefreshToken(ctx context.Context, refreshToken, userAgent, ipAddress string) (*TokenPair, error)
	Logout(ctx context.Context, refreshToken string) error
	LogoutAll(ctx context.Context, userID uuid.UUID) error
	ValidateToken(ctx context.Context, accessToken string) (*Claims, error)
	GetUser(ctx context.Context, userID uuid.UUID) (*model.User, error)
	UpdateUser(ctx context.Context, user *model.User) error
	CreateAPIKey(ctx context.Context, name, serviceName string, scopes []string, ttl time.Duration) (*model.APIKey, string, error)
	ValidateAPIKey(ctx context.Context, apiKey string, requiredScopes []string) (*model.APIKey, error)
	RevokeAPIKey(ctx context.Context, keyID uuid.UUID) error
	ListAPIKeys(ctx context.Context, serviceName string) ([]*model.APIKey, error)
}

type TokenPair struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int64
}

type Claims struct {
	UserID       uuid.UUID
	Email        string
	Role         string
	TokenType    string
	SessionID    uuid.UUID
}

type authService struct {
	userRepo      repository.UserRepository
	tokenRepo     repository.RefreshTokenRepository
	apiKeyRepo    repository.APIKeyRepository
	jwtSecret     []byte
	accessTTL     time.Duration
	refreshTTL    time.Duration
	issuer        string
	audience      string
	logger        *zerolog.Logger
}

func NewAuthService(
	userRepo repository.UserRepository,
	tokenRepo repository.RefreshTokenRepository,
	apiKeyRepo repository.APIKeyRepository,
	jwtSecret string,
	accessTTL, refreshTTL time.Duration,
	issuer, audience string,
	logger *zerolog.Logger,
) AuthService {
	return &authService{
		userRepo:   userRepo,
		tokenRepo:  tokenRepo,
		apiKeyRepo: apiKeyRepo,
		jwtSecret:  []byte(jwtSecret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		issuer:     issuer,
		audience:   audience,
		logger:     logger,
	}
}

func (s *authService) Register(ctx context.Context, email, phone, password, role string) (*model.User, error) {
	// Check if user exists
	if _, err := s.userRepo.GetByEmail(ctx, email); err == nil {
		return nil, repository.ErrUserAlreadyExists
	}
	if phone != "" {
		if _, err := s.userRepo.GetByPhone(ctx, phone); err == nil {
			return nil, repository.ErrUserAlreadyExists
		}
	}

	// Hash password
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to hash password")
		return nil, err
	}

	user := &model.User{
		ID:            uuid.New(),
		Email:         email,
		Phone:         &phone,
		PasswordHash:  string(hash),
		Role:          role,
		EmailVerified: false,
		PhoneVerified: false,
		IsActive:      true,
		CreatedAt:     time.Now(),
		UpdatedAt:     time.Now(),
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, err
	}

	s.logger.Info().Str("user_id", user.ID.String()).Str("email", email).Msg("user registered")
	return user, nil
}

func (s *authService) Login(ctx context.Context, email, password, userAgent, ipAddress string) (*TokenPair, error) {
	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	if !user.IsActive {
		return nil, ErrUserInactive
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		s.logger.Warn().Str("email", email).Msg("invalid password attempt")
		return nil, ErrInvalidCredentials
	}

	return s.generateTokenPair(ctx, user, userAgent, ipAddress)
}

func (s *authService) RefreshToken(ctx context.Context, refreshToken, userAgent, ipAddress string) (*TokenPair, error) {
	tokenHash := hashToken(refreshToken)

	storedToken, err := s.tokenRepo.GetByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, repository.ErrTokenNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	if storedToken.RevokedAt != nil {
		return nil, ErrInvalidCredentials
	}

	if time.Now().After(storedToken.ExpiresAt) {
		return nil, ErrInvalidCredentials
	}

	user, err := s.userRepo.GetByID(ctx, storedToken.UserID)
	if err != nil {
		return nil, err
	}

	if !user.IsActive {
		return nil, ErrUserInactive
	}

	// Revoke old token
	if err := s.tokenRepo.Revoke(ctx, tokenHash); err != nil {
		s.logger.Error().Err(err).Msg("failed to revoke old refresh token")
	}

	return s.generateTokenPair(ctx, user, userAgent, ipAddress)
}

func (s *authService) Logout(ctx context.Context, refreshToken string) error {
	tokenHash := hashToken(refreshToken)
	return s.tokenRepo.Revoke(ctx, tokenHash)
}

func (s *authService) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	return s.tokenRepo.RevokeAllForUser(ctx, userID)
}

func (s *authService) ValidateToken(ctx context.Context, accessToken string) (*Claims, error) {
	// Implementation in middleware/jwt.go
	// This is a placeholder - actual validation uses JWT parsing
	return nil, errors.New("not implemented - use JWT middleware")
}

func (s *authService) GetUser(ctx context.Context, userID uuid.UUID) (*model.User, error) {
	return s.userRepo.GetByID(ctx, userID)
}

func (s *authService) UpdateUser(ctx context.Context, user *model.User) error {
	return s.userRepo.Update(ctx, user)
}

func (s *authService) CreateAPIKey(ctx context.Context, name, serviceName string, scopes []string, ttl time.Duration) (*model.APIKey, string, error) {
	// Generate random key
	keyBytes := make([]byte, 32)
	if _, err := rand.Read(keyBytes); err != nil {
		return nil, "", err
	}
	apiKey := "rk_live_" + hex.EncodeToString(keyBytes)
	keyHash := hashToken(apiKey)
	keyPrefix := apiKey[:12] // First 12 chars for identification

	var expiresAt *time.Time
	if ttl > 0 {
		exp := time.Now().Add(ttl)
		expiresAt = &exp
	}

	key := &model.APIKey{
		ID:          uuid.New(),
		Name:        name,
		KeyHash:     keyHash,
		KeyPrefix:   keyPrefix,
		ServiceName: serviceName,
		Scopes:      scopes,
		ExpiresAt:   expiresAt,
		CreatedAt:   time.Now(),
	}

	if err := s.apiKeyRepo.Create(ctx, key); err != nil {
		return nil, "", err
	}

	s.logger.Info().Str("key_id", key.ID.String()).Str("service", serviceName).Msg("API key created")
	return key, apiKey, nil
}

func (s *authService) ValidateAPIKey(ctx context.Context, apiKey string, requiredScopes []string) (*model.APIKey, error) {
	keyHash := hashToken(apiKey)
	key, err := s.apiKeyRepo.GetByKeyHash(ctx, keyHash)
	if err != nil {
		return nil, err
	}

	if key.ExpiresAt != nil && time.Now().After(*key.ExpiresAt) {
		return nil, errors.New("API key expired")
	}

	// Check scopes
	if len(requiredScopes) > 0 {
		hasScope := make(map[string]bool)
		for _, s := range key.Scopes {
			hasScope[s] = true
		}
		for _, required := range requiredScopes {
			if !hasScope[required] {
				return nil, errors.New("insufficient scopes")
			}
		}
	}

	// Update last used
	_ = s.apiKeyRepo.UpdateLastUsed(ctx, key.ID)

	return key, nil
}

func (s *authService) RevokeAPIKey(ctx context.Context, keyID uuid.UUID) error {
	return s.apiKeyRepo.Revoke(ctx, keyID)
}

func (s *authService) ListAPIKeys(ctx context.Context, serviceName string) ([]*model.APIKey, error) {
	return s.apiKeyRepo.ListByService(ctx, serviceName)
}

func (s *authService) generateTokenPair(ctx context.Context, user *model.User, userAgent, ipAddress string) (*TokenPair, error) {
	sessionID := uuid.New()
	accessToken, err := s.generateAccessToken(user, sessionID)
	if err != nil {
		return nil, err
	}

	refreshToken := generateRandomToken()
	refreshTokenHash := hashToken(refreshToken)

	storedToken := &model.RefreshToken{
		ID:        uuid.New(),
		UserID:    user.ID,
		TokenHash: refreshTokenHash,
		UserAgent: &userAgent,
		IPAddress: &ipAddress,
		ExpiresAt: time.Now().Add(s.refreshTTL),
		CreatedAt: time.Now(),
	}

	if err := s.tokenRepo.Create(ctx, storedToken); err != nil {
		return nil, err
	}

	// Update last login
	_ = s.userRepo.UpdateLastLogin(ctx, user.ID)

	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int64(s.accessTTL.Seconds()),
	}, nil
}

func (s *authService) generateAccessToken(user *model.User, sessionID uuid.UUID) (string, error) {
	now := time.Now()
	claims := map[string]interface{}{
		"sub":       user.ID.String(),
		"email":     user.Email,
		"role":      user.Role,
		"type":      "access",
		"session_id": sessionID.String(),
		"iat":       now.Unix(),
		"exp":       now.Add(s.accessTTL).Unix(),
		"iss":       s.issuer,
		"aud":       s.audience,
	}

	// Simple JWT creation (use a proper JWT library in production)
	// This is a placeholder - use github.com/golang-jwt/jwt/v5
	return "jwt-token-placeholder", nil
}

func generateRandomToken() string {
	bytes := make([]byte, 32)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}