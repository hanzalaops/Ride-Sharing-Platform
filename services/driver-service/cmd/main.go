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
	"github.com/ride-sharing/platform/services/driver-service/internal/config"
	"github.com/ride-sharing/platform/services/driver-service/internal/handler"
	"github.com/ride-sharing/platform/services/driver-service/internal/repository"
	"github.com/ride-sharing/platform/services/driver-service/internal/service"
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
			repository.NewDriverAvailabilityRepository,
			repository.NewDriverLocationRepository,
			repository.NewRideAssignmentRepository,
			repository.NewDriverShiftRepository,
			repository.NewDriverEarningsRepository,
			service.NewDriverAvailabilityService,
			service.NewDriverLocationService,
			service.NewRideAssignmentService,
			service.NewDriverEarningsService,
			handler.NewAvailabilityHandler,
			handler.NewLocationHandler,
			handler.NewAssignmentHandler,
			handler.NewEarningsHandler,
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
	poolConfig.MinConns = int32(cfg.Database.MaxIdleConns)
	poolConfig.MaxConnLifetime = cfg.Database.ConnMaxLifetime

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
	availHandler *handler.AvailabilityHandler,
	locHandler *handler.LocationHandler,
	assignHandler *handler.AssignmentHandler,
	earningsHandler *handler.EarningsHandler,
) *http.Server {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()

	router.Use(gin.Recovery())
	router.Use(requestID())
	router.Use(loggerMiddleware(logger))

	router.GET("/health", availHandler.HealthCheck)
	router.GET("/ready", availHandler.HealthCheck)

	protected := router.Group("/")
	protected.Use(authMiddleware())
	{
		// Availability
		avail := protected.Group("/drivers/availability")
		{
			avail.POST("/online", availHandler.GoOnline)
			avail.POST("/offline", availHandler.GoOffline)
			avail.GET("", availHandler.GetAvailability)
		}

		// Shifts
		shifts := protected.Group("/drivers/shifts")
		{
			shifts.POST("", availHandler.StartShift)
			shifts.PUT("/current", availHandler.EndShift)
			shifts.GET("", availHandler.GetShiftHistory)
		}

		// Location
		loc := protected.Group("/drivers/location")
		{
			loc.POST("", locHandler.UpdateLocation)
			loc.GET("", locHandler.GetLocation)
		}

		// Assignments
		assign := protected.Group("/drivers/assignments")
		{
			assign.GET("/pending", assignHandler.GetPendingAssignments)
			assign.POST("/:id/accept", assignHandler.AcceptAssignment)
			assign.POST("/:id/reject", assignHandler.RejectAssignment)
		}

		// Earnings
		earnings := protected.Group("/drivers/earnings")
		{
			earnings.GET("", earningsHandler.GetEarnings)
			earnings.GET("/history", earningsHandler.GetEarningsHistory)
			earnings.GET("/total", earningsHandler.GetTotalEarnings)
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
		CREATE TABLE IF NOT EXISTS driver_availability (
			driver_id UUID PRIMARY KEY,
			status VARCHAR(50) NOT NULL DEFAULT 'offline',
			vehicle_id VARCHAR(100) NOT NULL,
			vehicle_type VARCHAR(50) NOT NULL,
			current_ride_id UUID,
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_driver_availability_status ON driver_availability(status)`,
		`
		CREATE TABLE IF NOT EXISTS ride_assignments (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			ride_id UUID NOT NULL,
			driver_id UUID NOT NULL,
			status VARCHAR(50) NOT NULL DEFAULT 'pending',
			assigned_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			responded_at TIMESTAMPTZ,
			expires_at TIMESTAMPTZ NOT NULL
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_ride_assignments_ride_id ON ride_assignments(ride_id)`,
		`CREATE INDEX IF NOT EXISTS idx_ride_assignments_driver_id ON ride_assignments(driver_id)`,
		`CREATE INDEX IF NOT EXISTS idx_ride_assignments_status ON ride_assignments(status)`,
		`CREATE INDEX IF NOT EXISTS idx_ride_assignments_expires_at ON ride_assignments(expires_at)`,
		`
		CREATE TABLE IF NOT EXISTS driver_shifts (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			driver_id UUID NOT NULL,
			started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			ended_at TIMESTAMPTZ,
			total_online_sec BIGINT NOT NULL DEFAULT 0,
			total_rides INT NOT NULL DEFAULT 0,
			total_earnings BIGINT NOT NULL DEFAULT 0
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_driver_shifts_driver_id ON driver_shifts(driver_id)`,
		`CREATE INDEX IF NOT EXISTS idx_driver_shifts_started_at ON driver_shifts(started_at)`,
		`
		CREATE TABLE IF NOT EXISTS driver_earnings (
			driver_id UUID NOT NULL,
			date DATE NOT NULL,
			ride_count INT NOT NULL DEFAULT 0,
			gross_amount BIGINT NOT NULL DEFAULT 0,
			platform_fee BIGINT NOT NULL DEFAULT 0,
			net_amount BIGINT NOT NULL DEFAULT 0,
			currency VARCHAR(10) NOT NULL DEFAULT 'USD',
			PRIMARY KEY (driver_id, date)
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_driver_earnings_driver_id ON driver_earnings(driver_id)`,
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

func authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// In production, validate JWT and extract driver_id
		// For now, get from header (set by API Gateway)
		driverIDStr := c.GetHeader("X-Driver-ID")
		if driverIDStr == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "driver ID required"})
			return
		}

		// In real implementation, parse UUID from JWT claims
		// For now, just pass the string
		c.Set("driver_id", driverIDStr)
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