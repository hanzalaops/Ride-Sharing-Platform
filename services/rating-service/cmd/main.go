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
	"github.com/ride-sharing/platform/services/rating-service/internal/config"
	"github.com/ride-sharing/platform/services/rating-service/internal/handler"
	"github.com/ride-sharing/platform/services/rating-service/internal/repository"
	"github.com/ride-sharing/platform/services/rating-service/internal/service"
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
			repository.NewRatingRepository,
			repository.NewDriverProfileRepository,
			repository.NewRatingDisputeRepository,
			repository.NewRatingEventRepository,
			service.NewRatingService,
			handler.NewRatingHandler,
			newHTTPServer,
		),
		fx.Invoke(registerRoutes, runMigrations),
		fx.NopLogger,
	)

	if err := app.Start(context.Background()); err != nil {
		log.Fatal().Err(err).Msg("failed to start application")
	}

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
	poolConfig.MinConns = int32(cfg.Database.MinIdleConns)
	poolConfig.MaxConnLifetime = cfg.Database.MaxConnLifetime
	poolConfig.MaxConnIdleTime = cfg.Database.MaxConnIdleTime
	poolConfig.HealthCheckPeriod = cfg.Database.HealthCheckPeriod

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, err
	}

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
		Addr:         cfg.Redis.Host + ":" + string(rune(cfg.Redis.Port)),
		Password:     cfg.Redis.Password,
		DB:           cfg.Redis.DB,
		PoolSize:     cfg.Redis.PoolSize,
		MinIdleConns: cfg.Redis.MinIdleConns,
		MaxRetries:   cfg.Redis.MaxRetries,
		DialTimeout:  cfg.Redis.DialTimeout,
		ReadTimeout:  cfg.Redis.ReadTimeout,
		WriteTimeout: cfg.Redis.WriteTimeout,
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
	handler *handler.RatingHandler,
) *http.Server {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()

	router.Use(gin.Recovery())
	router.Use(requestID())
	router.Use(loggerMiddleware(logger))

	router.GET("/health", handler.HealthCheck)
	router.GET("/ready", handler.HealthCheck)

	protected := router.Group("/")
	protected.Use(authMiddleware())
	{
		// Rating endpoints
		ratings := protected.Group("/ratings")
		{
			ratings.POST("", handler.SubmitDriverRating)
			ratings.POST("/customer", handler.SubmitCustomerRating)
			ratings.GET("", handler.ListRatings)
			ratings.GET("/:id", handler.GetRating)
			ratings.GET("/ride/:rideId", handler.GetRideRating)
			ratings.POST("/:id/dispute", handler.SubmitDispute)
			ratings.GET("/:id/dispute", handler.GetDispute)
			ratings.PUT("/disputes/:id/resolve", handler.ResolveDispute)
			ratings.GET("/:id/events", handler.GetRatingEvents)
		}

		// Driver endpoints
		driver := protected.Group("/drivers")
		{
			driver.GET("/leaderboard", handler.GetDriverLeaderboard)
			driver.GET("/tier/:tier", handler.GetDriversByTier)
			driver.GET("/:id/profile", handler.GetDriverProfile)
			driver.GET("/:id/rating/aggregate", handler.GetDriverAggregateRating)
		}

		// Dispute endpoints
		disputes := protected.Group("/disputes")
		{
			disputes.GET("", handler.ListDisputes)
			disputes.GET("/:id", handler.GetDispute)
			disputes.PUT("/:id/resolve", handler.ResolveDispute)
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
		CREATE TABLE IF NOT EXISTS ratings (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			ride_id UUID NOT NULL,
			rater_id UUID NOT NULL,
			ratee_id UUID NOT NULL,
			type VARCHAR(50) NOT NULL DEFAULT 'driver_to_customer',
			overall_rating INT NOT NULL CHECK (overall_rating >= 1 AND overall_rating <= 5),
			driving_rating INT CHECK (driving_rating >= 1 AND driving_rating <= 5),
			cleanliness_rating INT CHECK (cleanliness_rating >= 1 AND cleanliness_rating <= 5),
			communication_rating INT CHECK (communication_rating >= 1 AND communication_rating <= 5),
			punctuality_rating INT CHECK (punctuality_rating >= 1 AND punctuality_rating <= 5),
			safety_rating INT CHECK (safety_rating >= 1 AND safety_rating <= 5),
			comment TEXT,
			status VARCHAR(50) NOT NULL DEFAULT 'pending',
			submitted_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_ratings_rater_id ON ratings(rater_id)`,
		`CREATE INDEX IF NOT EXISTS idx_ratings_ratee_id ON ratings(ratee_id)`,
		`CREATE INDEX IF NOT EXISTS idx_ratings_ride_id ON ratings(ride_id)`,
		`CREATE INDEX IF NOT EXISTS idx_ratings_status ON ratings(status)`,
		`CREATE INDEX IF NOT EXISTS idx_ratings_created_at ON ratings(created_at)`,
		`
		CREATE TABLE IF NOT EXISTS driver_profiles (
			driver_id UUID PRIMARY KEY,
			current_tier VARCHAR(50) NOT NULL DEFAULT 'bronze',
			overall_rating DECIMAL(3,2) NOT NULL DEFAULT 5.0,
			total_ratings BIGINT NOT NULL DEFAULT 0,
			driving_avg DECIMAL(3,2),
			cleanliness_avg DECIMAL(3,2),
			communication_avg DECIMAL(3,2),
			punctuality_avg DECIMAL(3,2),
			safety_avg DECIMAL(3,2),
			completed_rides BIGINT NOT NULL DEFAULT 0,
			cancelled_rides BIGINT NOT NULL DEFAULT 0,
			last_calculated TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_driver_profiles_tier ON driver_profiles(current_tier)`,
		`CREATE INDEX IF NOT EXISTS idx_driver_profiles_rating ON driver_profiles(overall_rating DESC)`,
		`
		CREATE TABLE IF NOT EXISTS rating_disputes (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			rating_id UUID NOT NULL REFERENCES ratings(id) ON DELETE CASCADE,
			disputer_id UUID NOT NULL,
			reason TEXT NOT NULL,
			evidence TEXT,
			status VARCHAR(50) NOT NULL DEFAULT 'open',
			resolution TEXT,
			resolved_by UUID,
			resolved_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_rating_disputes_rating_id ON rating_disputes(rating_id)`,
		`CREATE INDEX IF NOT EXISTS idx_rating_disputes_disputer_id ON rating_disputes(disputer_id)`,
		`CREATE INDEX IF NOT EXISTS idx_rating_disputes_status ON rating_disputes(status)`,
		`
		CREATE TABLE IF NOT EXISTS rating_events (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			event_type VARCHAR(100) NOT NULL,
			payload JSONB NOT NULL DEFAULT '{}',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_rating_events_payload ON rating_events USING GIN (payload)`,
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

func requestID() gin.HandlerFunc {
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

func authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		userIDStr := c.GetHeader("X-User-ID")
		if userIDStr == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "user ID required"})
			return
		}
		c.Set("user_id", userIDStr)

		userType := c.GetHeader("X-User-Type")
		if userType == "" {
			userType = "customer"
		}
		c.Set("user_type", userType)

		driverIDStr := c.GetHeader("X-Driver-ID")
		if driverIDStr != "" {
			c.Set("driver_id", driverIDStr)
		}

		c.Next()
	}
}

func requestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = "req-" + time.Now().Format("20060102150405")
		}
		c.Header("X-Request-ID", requestID)
		ctx := context.WithValue(c.Request.Context(), "request_id", requestID)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func loggerMiddleware(logger *zerolog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()
		method := c.Request.Method
		requestID := c.GetHeader("X-Request-ID")

		logger.Info().
			Str("request_id", requestID).
			Str("method", method).
			Str("path", path).
			Int("status", status).
			Dur("latency", latency).
			Msg("HTTP request")
	}
}