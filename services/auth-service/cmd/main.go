package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/ride-sharing/platform/services/auth-service/internal/config"
	"github.com/ride-sharing/platform/services/auth-service/internal/handler"
	"github.com/ride-sharing/platform/services/auth-service/internal/middleware"
	"github.com/ride-sharing/platform/services/auth-service/internal/repository"
	"github.com/ride-sharing/platform/services/auth-service/internal/service"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"go.uber.org/fx"
)

func main() {
	app := fx.New(
		fx.Provide(
			config.Load,
			newLogger,
			newDatabase,
			newRedis,
			repository.NewUserRepository,
			repository.NewRefreshTokenRepository,
			repository.NewAPIKeyRepository,
			service.NewAuthService,
			handler.NewAuthHandler,
			middleware.NewAuthMiddleware,
			newHTTPServer,
		),
		fx.Invoke(registerRoutes, runMigrations),
		fx.NopLogger,
	)

	if err := app.Start(context.Background()); err != nil {
		log.Fatal().Err(err).Msg("failed to start application")
	}

	// Wait for shutdown signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info().Msg("shutting down server...")

	if err := app.Stop(context.Background()); err != nil {
		log.Fatal().Err(err).Msg("failed to stop application")
	}

	log.Info().Msg("server stopped")
}

func newLogger(cfg *config.Config) *zerolog.Logger {
	level, err := zerolog.ParseLevel(cfg.Log.Level)
	if err != nil {
		level = zerolog.InfoLevel
	}

	var logger zerolog.Logger
	if cfg.Log.Format == "json" {
		logger = zerolog.New(os.Stdout).Level(level).With().Timestamp().Logger()
	} else {
		logger = zerolog.New(zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339}).
			Level(level).
			With().
			Timestamp().
			Logger()
	}

	log.Logger = logger
	return &logger
}

func newDatabase(cfg *config.Config) (*pgxpool.Pool, error) {
	dsn := cfg.Database.ConnectionString()
	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}

	poolConfig.MaxConns = int32(cfg.Database.MaxOpenConns)
	poolConfig.MinConns = int32(cfg.Database.MaxIdleConns)
	poolConfig.MaxConnLifetime = cfg.Database.ConnMaxLifetime

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, err
	}

	// Test connection
	if err := pool.Ping(ctx); err != nil {
		return nil, err
	}

	log.Info().Msg("database connected")
	return pool, nil
}

func (c *config.DatabaseConfig) ConnectionString() string {
	return "postgres://" + c.User + ":" + c.Password + "@" + c.Host + ":" + string(rune(c.Port)) + "/" + c.DBName + "?sslmode=" + c.SSLMode
}

func newRedis(cfg *config.Config) *redis.Client {
	client := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Host + ":" + string(rune(cfg.Redis.Port)),
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
		PoolSize: cfg.Redis.PoolSize,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		log.Warn().Err(err).Msg("redis connection failed, continuing without cache")
	}

	log.Info().Msg("redis connected")
	return client
}

func newHTTPServer(
	cfg *config.Config,
	logger *zerolog.Logger,
	handler *handler.AuthHandler,
	authMiddleware *middleware.AuthMiddleware,
) *http.Server {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()

	// Middleware
	router.Use(middleware.Recovery(logger))
	router.Use(middleware.RequestID())
	router.Use(middleware.Logger(logger))

	// Health check (no auth)
	router.GET("/health", handler.HealthCheck)
	router.GET("/ready", handler.HealthCheck)

	// Public routes
	public := router.Group("/auth")
	{
		public.POST("/register", handler.Register)
		public.POST("/login", handler.Login)
		public.POST("/refresh", handler.RefreshToken)
		public.POST("/logout", handler.Logout)
	}

	// Protected routes
	protected := router.Group("/auth")
	protected.Use(authMiddleware.RequireAuth())
	{
		protected.POST("/logout-all", handler.LogoutAll)
		protected.GET("/me", handler.GetProfile)

		// API Key management (admin only)
		admin := protected.Group("")
		admin.Use(authMiddleware.RequireRole(config.RoleAdmin))
		{
			admin.POST("/api-keys", handler.CreateAPIKey)
			admin.GET("/api-keys", handler.ListAPIKeys)
			admin.DELETE("/api-keys/:key_id", handler.RevokeAPIKey)
		}
	}

	server := &http.Server{
		Addr:         cfg.Server.Host + ":" + string(rune(cfg.Server.Port)),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	return server
}

func registerRoutes(lc fx.Lifecycle, server *http.Server, logger *zerolog.Logger) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			go func() {
				logger.Info().Str("addr", server.Addr).Msg("starting HTTP server")
				if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					logger.Fatal().Err(err).Msg("HTTP server failed")
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			logger.Info().Msg("stopping HTTP server")
			return server.Shutdown(ctx)
		},
	})
}

func runMigrations(db *pgxpool.Pool, logger *zerolog.Logger) error {
	logger.Info().Msg("running database migrations")
	
	queries := []string{
		`CREATE EXTENSION IF NOT EXISTS "uuid-ossp"`,
		`CREATE EXTENSION IF NOT EXISTS "pgcrypto"`,
		`
		CREATE TABLE IF NOT EXISTS users (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			email VARCHAR(255) UNIQUE NOT NULL,
			phone VARCHAR(50) UNIQUE,
			password_hash VARCHAR(255) NOT NULL,
			role VARCHAR(50) NOT NULL DEFAULT 'customer',
			email_verified BOOLEAN NOT NULL DEFAULT FALSE,
			phone_verified BOOLEAN NOT NULL DEFAULT FALSE,
			is_active BOOLEAN NOT NULL DEFAULT TRUE,
			last_login_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			deleted_at TIMESTAMPTZ
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_users_email ON users(email) WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_users_phone ON users(phone) WHERE deleted_at IS NULL`,
		`
		CREATE TABLE IF NOT EXISTS refresh_tokens (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			token_hash VARCHAR(64) UNIQUE NOT NULL,
			user_agent TEXT,
			ip_address INET,
			expires_at TIMESTAMPTZ NOT NULL,
			revoked_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user_id ON refresh_tokens(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_refresh_tokens_expires_at ON refresh_tokens(expires_at) WHERE revoked_at IS NULL`,
		`
		CREATE TABLE IF NOT EXISTS api_keys (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			name VARCHAR(255) NOT NULL,
			key_hash VARCHAR(64) UNIQUE NOT NULL,
			key_prefix VARCHAR(20) NOT NULL,
			service_name VARCHAR(100) NOT NULL,
			scopes TEXT[] NOT NULL DEFAULT '{}',
			expires_at TIMESTAMPTZ,
			last_used_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			revoked_at TIMESTAMPTZ
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_api_keys_service_name ON api_keys(service_name) WHERE revoked_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_api_keys_prefix ON api_keys(key_prefix)`,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for i, query := range queries {
		if _, err := db.Exec(ctx, query); err != nil {
			logger.Error().Err(err).Int("query", i).Msg("migration failed")
			return err
		}
	}

	logger.Info().Msg("database migrations completed")
	return nil
}