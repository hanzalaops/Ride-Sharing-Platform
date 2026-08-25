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
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/redis/go-redis/v9"
	"github.com/ride-sharing/platform/services/ride-service/internal/config"
	"github.com/ride-sharing/platform/services/ride-service/internal/handler"
	"github.com/ride-sharing/platform/services/ride-service/internal/repository"
	"github.com/ride-sharing/platform/services/ride-service/internal/saga"
	"github.com/ride-sharing/platform/services/ride-service/internal/service"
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
			newNATS,
			newJetStream,
			repository.NewRideRepository,
			repository.NewRideEventRepository,
			repository.NewRideSagaRepository,
			repository.NewRideMatchingRepository,
			saga.NewSagaOrchestrator,
			service.NewRideService,
			handler.NewRideHandler,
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

func newNATS(cfg *config.Config) (*nats.Conn, error) {
	nc, err := nats.Connect(cfg.NATS.URL,
		nats.MaxReconnects(cfg.NATS.MaxReconnect),
		nats.ReconnectWait(cfg.NATS.ReconnectWait),
		nats.DisconnectErrHandler(func(nc *nats.Conn, err error) {
			log.Warn().Err(err).Msg("NATS disconnected")
		}),
		nats.ReconnectHandler(func(nc *nats.Conn) {
			log.Info().Msg("NATS reconnected")
		}),
		nats.ClosedHandler(func(nc *nats.Conn) {
			log.Info().Msg("NATS connection closed")
		}),
	)
	if err != nil {
		return nil, err
	}

	log.Info().Msg("NATS connected")
	return nc, nil
}

func newJetStream(nc *nats.Conn) (jetstream.JetStream, error) {
	js, err := jetstream.New(nc)
	if err != nil {
		return nil, err
	}

	// Create streams
	streams := []jetstream.StreamConfig{
		{
			Name:      "RIDES",
			Subjects:  []string{"rides.>"},
			Retention: jetstream.WorkQueuePolicy,
			Storage:   jetstream.FileStorage,
			MaxAge:    24 * time.Hour,
			MaxMsgs:   1000000,
		},
		{
			Name:      "MATCHING",
			Subjects:  []string{"rides.matching.>"},
			Retention: jetstream.WorkQueuePolicy,
			Storage:   jetstream.FileStorage,
			MaxAge:    1 * time.Hour,
			MaxMsgs:   100000,
		},
		{
			Name:      "PAYMENTS",
			Subjects:  []string{"payments.>"},
			Retention: jetstream.WorkQueuePolicy,
			Storage:   jetstream.FileStorage,
			MaxAge:    24 * time.Hour,
			MaxMsgs:   100000,
		},
		{
			Name:      "NOTIFICATIONS",
			Subjects:  []string{"notifications.>"},
			Retention: jetstream.WorkQueuePolicy,
			Storage:   jetstream.FileStorage,
			MaxAge:    24 * time.Hour,
			MaxMsgs:   100000,
		},
	}

	for _, streamConfig := range streams {
		_, err := js.CreateOrUpdateStream(context.Background(), streamConfig)
		if err != nil {
			log.Warn().Err(err).Str("stream", streamConfig.Name).Msg("failed to create stream")
		}
	}

	log.Info().Msg("JetStream configured")
	return js, nil
}

func newHTTPServer(
	cfg *config.Config,
	logger *zerolog.Logger,
	rideHandler *handler.RideHandler,
) *http.Server {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()

	router.Use(gin.Recovery())
	router.Use(requestID())
	router.Use(loggerMiddleware(logger))

	router.GET("/health", rideHandler.HealthCheck)
	router.GET("/ready", rideHandler.HealthCheck)

	protected := router.Group("/")
	protected.Use(authMiddleware())
	{
		// Customer routes
		rides := protected.Group("/rides")
		{
			rides.POST("", rideHandler.RequestRide)
			rides.GET("", rideHandler.ListRides)
			rides.GET("/:id", rideHandler.GetRide)
			rides.POST("/:id/cancel", rideHandler.CancelRide)
			rides.POST("/:id/rate", rideHandler.RateRide)
			rides.GET("/:id/stream", rideHandler.StreamRideUpdates)
		}

		// Driver routes
		driver := protected.Group("/driver")
		{
			driver.GET("/rides", rideHandler.GetAssignedRides)
			driver.POST("/rides/:id/accept", rideHandler.AcceptRide)
			driver.POST("/rides/:id/start", rideHandler.StartRide)
			driver.POST("/rides/:id/complete", rideHandler.CompleteRide)
			driver.POST("/rides/:id/reject", rideHandler.RejectRide)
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
		`CREATE EXTENSION IF NOT EXISTS "postgis"`,
		`
		CREATE TABLE IF NOT EXISTS rides (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			customer_id UUID NOT NULL,
			driver_id UUID,
			status VARCHAR(50) NOT NULL DEFAULT 'requested',
			pickup_lat DOUBLE PRECISION NOT NULL,
			pickup_lng DOUBLE PRECISION NOT NULL,
			pickup_address VARCHAR(500),
			dropoff_lat DOUBLE PRECISION NOT NULL,
			dropoff_lng DOUBLE PRECISION NOT NULL,
			dropoff_address VARCHAR(500),
			fare_amount BIGINT NOT NULL DEFAULT 0,
			fare_currency VARCHAR(10) NOT NULL DEFAULT 'USD',
			distance_meters BIGINT,
			duration_seconds BIGINT,
			requested_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			matched_at TIMESTAMPTZ,
			accepted_at TIMESTAMPTZ,
			arrived_at TIMESTAMPTZ,
			started_at TIMESTAMPTZ,
			completed_at TIMESTAMPTZ,
			cancelled_at TIMESTAMPTZ,
			cancellation_reason VARCHAR(100),
			cancelled_by VARCHAR(50),
			payment_method_id VARCHAR(255),
			payment_status VARCHAR(50) NOT NULL DEFAULT 'pending',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_rides_customer_id ON rides(customer_id)`,
		`CREATE INDEX IF NOT EXISTS idx_rides_driver_id ON rides(driver_id)`,
		`CREATE INDEX IF NOT EXISTS idx_rides_status ON rides(status)`,
		`CREATE INDEX IF NOT EXISTS idx_rides_requested_at ON rides(requested_at)`,
		`
		CREATE TABLE IF NOT EXISTS ride_events (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			ride_id UUID NOT NULL REFERENCES rides(id) ON DELETE CASCADE,
			event_type VARCHAR(100) NOT NULL,
			event_data JSONB NOT NULL DEFAULT '{}',
			sequence INT NOT NULL DEFAULT 0,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_ride_events_ride_id ON ride_events(ride_id)`,
		`CREATE INDEX IF NOT EXISTS idx_ride_events_sequence ON ride_events(ride_id, sequence)`,
		`
		CREATE TABLE IF NOT EXISTS ride_ratings (
			ride_id UUID PRIMARY KEY REFERENCES rides(id) ON DELETE CASCADE,
			driver_rating INT CHECK (driver_rating >= 1 AND driver_rating <= 5),
			customer_rating INT CHECK (customer_rating >= 1 AND customer_rating <= 5),
			driver_feedback TEXT,
			customer_feedback TEXT,
			rated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
		`,
		`
		CREATE TABLE IF NOT EXISTS ride_sagas (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			ride_id UUID NOT NULL REFERENCES rides(id) ON DELETE CASCADE,
			current_step VARCHAR(100) NOT NULL,
			state VARCHAR(50) NOT NULL DEFAULT 'pending',
			step_data JSONB NOT NULL DEFAULT '{}',
			compensation_data JSONB NOT NULL DEFAULT '{}',
			retry_count INT NOT NULL DEFAULT 0,
			started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			completed_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_ride_sagas_ride_id ON ride_sagas(ride_id)`,
		`CREATE INDEX IF NOT EXISTS idx_ride_sagas_state ON ride_sagas(state)`,
		`
		CREATE TABLE IF NOT EXISTS matching_requests (
			ride_id UUID PRIMARY KEY REFERENCES rides(id) ON DELETE CASCADE,
			pickup_lat DOUBLE PRECISION NOT NULL,
			pickup_lng DOUBLE PRECISION NOT NULL,
			dropoff_lat DOUBLE PRECISION NOT NULL,
			dropoff_lng DOUBLE PRECISION NOT NULL,
			vehicle_type VARCHAR(50) NOT NULL,
			search_radius_km DOUBLE PRECISION NOT NULL,
			max_drivers INT NOT NULL,
			response_timeout INT NOT NULL,
			status VARCHAR(50) NOT NULL DEFAULT 'searching',
			matched_driver_id UUID,
			matched_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
		`,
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