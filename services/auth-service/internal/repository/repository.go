package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ride-sharing/platform/services/auth-service/internal/model"
	"github.com/rs/zerolog"
)

var (
	ErrUserNotFound       = errors.New("user not found")
	ErrUserAlreadyExists  = errors.New("user already exists")
	ErrTokenNotFound      = errors.New("refresh token not found")
	ErrTokenRevoked       = errors.New("refresh token revoked")
	ErrTokenExpired       = errors.New("refresh token expired")
	ErrAPIKeyNotFound     = errors.New("api key not found")
)

type UserRepository interface {
	Create(ctx context.Context, user *model.User) error
	GetByID(ctx context.Context, id uuid.UUID) (*model.User, error)
	GetByEmail(ctx context.Context, email string) (*model.User, error)
	GetByPhone(ctx context.Context, phone string) (*model.User, error)
	Update(ctx context.Context, user *model.User) error
	Delete(ctx context.Context, id uuid.UUID) error
	UpdateLastLogin(ctx context.Context, id uuid.UUID) error
}

type RefreshTokenRepository interface {
	Create(ctx context.Context, token *model.RefreshToken) error
	GetByTokenHash(ctx context.Context, tokenHash string) (*model.RefreshToken, error)
	Revoke(ctx context.Context, tokenHash string) error
	RevokeAllForUser(ctx context.Context, userID uuid.UUID) error
	CleanExpired(ctx context.Context) (int64, error)
}

type APIKeyRepository interface {
	Create(ctx context.Context, key *model.APIKey) error
	GetByKeyHash(ctx context.Context, keyHash string) (*model.APIKey, error)
	GetByPrefix(ctx context.Context, prefix string) ([]*model.APIKey, error)
	UpdateLastUsed(ctx context.Context, id uuid.UUID) error
	Revoke(ctx context.Context, id uuid.UUID) error
	ListByService(ctx context.Context, serviceName string) ([]*model.APIKey, error)
}

type userRepository struct {
	db     *pgxpool.Pool
	logger *zerolog.Logger
}

func NewUserRepository(db *pgxpool.Pool, logger *zerolog.Logger) UserRepository {
	return &userRepository{db: db, logger: logger}
}

func (r *userRepository) Create(ctx context.Context, user *model.User) error {
	query := `
		INSERT INTO users (id, email, phone, password_hash, role, email_verified, phone_verified, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	_, err := r.db.Exec(ctx, query,
		user.ID, user.Email, user.Phone, user.PasswordHash, user.Role,
		user.EmailVerified, user.PhoneVerified, user.IsActive,
		user.CreatedAt, user.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrUserAlreadyExists
		}
		r.logger.Error().Err(err).Msg("failed to create user")
		return err
	}
	return nil
}

func (r *userRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.User, error) {
	query := `SELECT id, email, phone, password_hash, role, email_verified, phone_verified, is_active, last_login_at, created_at, updated_at, deleted_at FROM users WHERE id = $1 AND deleted_at IS NULL`
	user := &model.User{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&user.ID, &user.Email, &user.Phone, &user.PasswordHash, &user.Role,
		&user.EmailVerified, &user.PhoneVerified, &user.IsActive,
		&user.LastLoginAt, &user.CreatedAt, &user.UpdatedAt, &user.DeletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		r.logger.Error().Err(err).Str("user_id", id.String()).Msg("failed to get user by id")
		return nil, err
	}
	return user, nil
}

func (r *userRepository) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	query := `SELECT id, email, phone, password_hash, role, email_verified, phone_verified, is_active, last_login_at, created_at, updated_at, deleted_at FROM users WHERE email = $1 AND deleted_at IS NULL`
	user := &model.User{}
	err := r.db.QueryRow(ctx, query, email).Scan(
		&user.ID, &user.Email, &user.Phone, &user.PasswordHash, &user.Role,
		&user.EmailVerified, &user.PhoneVerified, &user.IsActive,
		&user.LastLoginAt, &user.CreatedAt, &user.UpdatedAt, &user.DeletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		r.logger.Error().Err(err).Str("email", email).Msg("failed to get user by email")
		return nil, err
	}
	return user, nil
}

func (r *userRepository) GetByPhone(ctx context.Context, phone string) (*model.User, error) {
	query := `SELECT id, email, phone, password_hash, role, email_verified, phone_verified, is_active, last_login_at, created_at, updated_at, deleted_at FROM users WHERE phone = $1 AND deleted_at IS NULL`
	user := &model.User{}
	err := r.db.QueryRow(ctx, query, phone).Scan(
		&user.ID, &user.Email, &user.Phone, &user.PasswordHash, &user.Role,
		&user.EmailVerified, &user.PhoneVerified, &user.IsActive,
		&user.LastLoginAt, &user.CreatedAt, &user.UpdatedAt, &user.DeletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		r.logger.Error().Err(err).Str("phone", phone).Msg("failed to get user by phone")
		return nil, err
	}
	return user, nil
}

func (r *userRepository) Update(ctx context.Context, user *model.User) error {
	query := `
		UPDATE users SET email = $2, phone = $3, password_hash = $4, role = $5,
			email_verified = $6, phone_verified = $7, is_active = $8, updated_at = $9
		WHERE id = $1 AND deleted_at IS NULL
	`
	result, err := r.db.Exec(ctx, query,
		user.ID, user.Email, user.Phone, user.PasswordHash, user.Role,
		user.EmailVerified, user.PhoneVerified, user.IsActive, time.Now(),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrUserAlreadyExists
		}
		r.logger.Error().Err(err).Str("user_id", user.ID.String()).Msg("failed to update user")
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r *userRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE users SET deleted_at = $1, updated_at = $1 WHERE id = $2 AND deleted_at IS NULL`
	result, err := r.db.Exec(ctx, query, time.Now(), id)
	if err != nil {
		r.logger.Error().Err(err).Str("user_id", id.String()).Msg("failed to delete user")
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r *userRepository) UpdateLastLogin(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE users SET last_login_at = $1, updated_at = $1 WHERE id = $2 AND deleted_at IS NULL`
	_, err := r.db.Exec(ctx, query, time.Now(), id)
	if err != nil {
		r.logger.Error().Err(err).Str("user_id", id.String()).Msg("failed to update last login")
	}
	return err
}

type refreshTokenRepository struct {
	db     *pgxpool.Pool
	logger *zerolog.Logger
}

func NewRefreshTokenRepository(db *pgxpool.Pool, logger *zerolog.Logger) RefreshTokenRepository {
	return &refreshTokenRepository{db: db, logger: logger}
}

func (r *refreshTokenRepository) Create(ctx context.Context, token *model.RefreshToken) error {
	query := `
		INSERT INTO refresh_tokens (id, user_id, token_hash, user_agent, ip_address, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err := r.db.Exec(ctx, query,
		token.ID, token.UserID, token.TokenHash, token.UserAgent, token.IPAddress,
		token.ExpiresAt, token.CreatedAt,
	)
	if err != nil {
		r.logger.Error().Err(err).Msg("failed to create refresh token")
		return err
	}
	return nil
}

func (r *refreshTokenRepository) GetByTokenHash(ctx context.Context, tokenHash string) (*model.RefreshToken, error) {
	query := `SELECT id, user_id, token_hash, user_agent, ip_address, expires_at, revoked_at, created_at FROM refresh_tokens WHERE token_hash = $1`
	token := &model.RefreshToken{}
	err := r.db.QueryRow(ctx, query, tokenHash).Scan(
		&token.ID, &token.UserID, &token.TokenHash, &token.UserAgent, &token.IPAddress,
		&token.ExpiresAt, &token.RevokedAt, &token.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTokenNotFound
		}
		r.logger.Error().Err(err).Msg("failed to get refresh token")
		return nil, err
	}
	return token, nil
}

func (r *refreshTokenRepository) Revoke(ctx context.Context, tokenHash string) error {
	query := `UPDATE refresh_tokens SET revoked_at = $1 WHERE token_hash = $2 AND revoked_at IS NULL`
	result, err := r.db.Exec(ctx, query, time.Now(), tokenHash)
	if err != nil {
		r.logger.Error().Err(err).Msg("failed to revoke refresh token")
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrTokenNotFound
	}
	return nil
}

func (r *refreshTokenRepository) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	query := `UPDATE refresh_tokens SET revoked_at = $1 WHERE user_id = $2 AND revoked_at IS NULL`
	_, err := r.db.Exec(ctx, query, time.Now(), userID)
	if err != nil {
		r.logger.Error().Err(err).Str("user_id", userID.String()).Msg("failed to revoke all refresh tokens")
		return err
	}
	return nil
}

func (r *refreshTokenRepository) CleanExpired(ctx context.Context) (int64, error) {
	query := `DELETE FROM refresh_tokens WHERE expires_at < $1 OR revoked_at IS NOT NULL`
	result, err := r.db.Exec(ctx, query, time.Now())
	if err != nil {
		r.logger.Error().Err(err).Msg("failed to clean expired tokens")
		return 0, err
	}
	return result.RowsAffected(), nil
}

type apiKeyRepository struct {
	db     *pgxpool.Pool
	logger *zerolog.Logger
}

func NewAPIKeyRepository(db *pgxpool.Pool, logger *zerolog.Logger) APIKeyRepository {
	return &apiKeyRepository{db: db, logger: logger}
}

func (r *apiKeyRepository) Create(ctx context.Context, key *model.APIKey) error {
	query := `
		INSERT INTO api_keys (id, name, key_hash, key_prefix, service_name, scopes, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	_, err := r.db.Exec(ctx, query,
		key.ID, key.Name, key.KeyHash, key.KeyPrefix, key.ServiceName,
		key.Scopes, key.ExpiresAt, key.CreatedAt,
	)
	if err != nil {
		r.logger.Error().Err(err).Msg("failed to create api key")
		return err
	}
	return nil
}

func (r *apiKeyRepository) GetByKeyHash(ctx context.Context, keyHash string) (*model.APIKey, error) {
	query := `SELECT id, name, key_hash, key_prefix, service_name, scopes, expires_at, last_used_at, created_at, revoked_at FROM api_keys WHERE key_hash = $1 AND revoked_at IS NULL`
	key := &model.APIKey{}
	err := r.db.QueryRow(ctx, query, keyHash).Scan(
		&key.ID, &key.Name, &key.KeyHash, &key.KeyPrefix, &key.ServiceName,
		&key.Scopes, &key.ExpiresAt, &key.LastUsedAt, &key.CreatedAt, &key.RevokedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrAPIKeyNotFound
		}
		r.logger.Error().Err(err).Msg("failed to get api key by hash")
		return nil, err
	}
	return key, nil
}

func (r *apiKeyRepository) GetByPrefix(ctx context.Context, prefix string) ([]*model.APIKey, error) {
	query := `SELECT id, name, key_hash, key_prefix, service_name, scopes, expires_at, last_used_at, created_at, revoked_at FROM api_keys WHERE key_prefix = $1 AND revoked_at IS NULL`
	rows, err := r.db.Query(ctx, query, prefix)
	if err != nil {
		r.logger.Error().Err(err).Msg("failed to get api keys by prefix")
		return nil, err
	}
	defer rows.Close()

	var keys []*model.APIKey
	for rows.Next() {
		key := &model.APIKey{}
		if err := rows.Scan(
			&key.ID, &key.Name, &key.KeyHash, &key.KeyPrefix, &key.ServiceName,
			&key.Scopes, &key.ExpiresAt, &key.LastUsedAt, &key.CreatedAt, &key.RevokedAt,
		); err != nil {
			r.logger.Error().Err(err).Msg("failed to scan api key")
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, nil
}

func (r *apiKeyRepository) UpdateLastUsed(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE api_keys SET last_used_at = $1 WHERE id = $2`
	_, err := r.db.Exec(ctx, query, time.Now(), id)
	return err
}

func (r *apiKeyRepository) Revoke(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE api_keys SET revoked_at = $1 WHERE id = $2 AND revoked_at IS NULL`
	result, err := r.db.Exec(ctx, query, time.Now(), id)
	if err != nil {
		r.logger.Error().Err(err).Msg("failed to revoke api key")
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrAPIKeyNotFound
	}
	return nil
}

func (r *apiKeyRepository) ListByService(ctx context.Context, serviceName string) ([]*model.APIKey, error) {
	query := `SELECT id, name, key_hash, key_prefix, service_name, scopes, expires_at, last_used_at, created_at, revoked_at FROM api_keys WHERE service_name = $1 AND revoked_at IS NULL`
	rows, err := r.db.Query(ctx, query, serviceName)
	if err != nil {
		r.logger.Error().Err(err).Msg("failed to list api keys by service")
		return nil, err
	}
	defer rows.Close()

	var keys []*model.APIKey
	for rows.Next() {
		key := &model.APIKey{}
		if err := rows.Scan(
			&key.ID, &key.Name, &key.KeyHash, &key.KeyPrefix, &key.ServiceName,
			&key.Scopes, &key.ExpiresAt, &key.LastUsedAt, &key.CreatedAt, &key.RevokedAt,
		); err != nil {
			r.logger.Error().Err(err).Msg("failed to scan api key")
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgx.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505" // unique_violation
	}
	return false
}