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
	"github.com/ride-sharing/platform/services/user-service/internal/config"
	"github.com/ride-sharing/platform/services/user-service/internal/handler"
	"github.com/ride-sharing/platform/services/user-service/internal/repository"
	"github.com/ride-sharing/platform/services/user-service/internal/service"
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
			repository.NewCustomerRepository,
			repository.NewDriverRepository,
			repository.NewPreferencesRepository,
			service.NewCustomerService,
			service.NewDriverService,
			service.NewPreferencesService,
			handler.NewCustomerHandler,
			handler.NewDriverHandler,
			handler.NewPreferencesHandler,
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
	customerHandler *handler.CustomerHandler,
	driverHandler *handler.DriverHandler,
	prefsHandler *handler.PreferencesHandler,
) *http.Server {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()

	router.Use(gin.Recovery())
	router.Use(requestID())
	router.Use(loggerMiddleware(logger))

	// Health check
	router.GET("/health", customerHandler.HealthCheck)
	router.GET("/ready", customerHandler.HealthCheck)

	// Protected routes (require auth)
	protected := router.Group("/")
	protected.Use(authMiddleware(cfg.Auth.JWTSecret))
	{
		// Customer routes
		customers := protected.Group("/customers")
		{
			customers.POST("", customerHandler.CreateCustomerProfile)
			customers.GET("/me", customerHandler.GetCustomerProfile)
			customers.PUT("/me", customerHandler.UpdateCustomerProfile)
			customers.DELETE("/me", customerHandler.DeleteCustomerProfile)
			customers.GET("/:id", customerHandler.GetCustomerProfileByID)
			customers.GET("", customerHandler.ListCustomers) // admin
		}

		// Driver routes
		drivers := protected.Group("/drivers")
		{
			drivers.POST("", driverHandler.CreateDriverProfile)
			drivers.GET("/me", driverHandler.GetDriverProfile)
			drivers.PUT("/me", driverHandler.UpdateDriverProfile)
			drivers.GET("/:id", driverHandler.GetDriverProfileByID)
			drivers.PUT("/:id/verification", driverHandler.UpdateDriverVerificationStatus) // admin
			drivers.GET("", driverHandler.ListDrivers) // admin
		}

		// Preferences routes
		prefs := protected.Group("/preferences")
		{
			prefs.GET("", prefsHandler.GetPreferences)
			prefs.PUT("", prefsHandler.UpdatePreferences)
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
		CREATE TABLE IF NOT EXISTS customers (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id UUID UNIQUE NOT NULL,
			first_name VARCHAR(100) NOT NULL,
			last_name VARCHAR(100) NOT NULL,
			phone VARCHAR(50),
			avatar_url VARCHAR(500),
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_customers_user_id ON customers(user_id)`,
		`
		CREATE TABLE IF NOT EXISTS driver_profiles (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id UUID UNIQUE NOT NULL,
			license_number VARCHAR(100) NOT NULL,
			license_expiry DATE NOT NULL,
			vehicle_id VARCHAR(100),
			vehicle_type VARCHAR(50),
			vehicle_plate VARCHAR(50),
			vehicle_color VARCHAR(50),
			vehicle_year INTEGER,
			verification_status VARCHAR(50) NOT NULL DEFAULT 'pending',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
		`,
		`CREATE INDEX IF NOT EXISTS idx_driver_profiles_user_id ON driver_profiles(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_driver_profiles_status ON driver_profiles(verification_status)`,
		`
		CREATE TABLE IF NOT EXISTS customer_preferences (
			user_id UUID PRIMARY KEY,
			preferred_vehicle VARCHAR(50),
			notification_enabled BOOLEAN NOT NULL DEFAULT TRUE,
			language VARCHAR(10) NOT NULL DEFAULT 'en',
			currency VARCHAR(10) NOT NULL DEFAULT 'USD',
			metadata JSONB NOT NULL DEFAULT '{}',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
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

// Middleware

func authMiddleware(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Extract token from Authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authorization required"})
			return
		}

		// In production, validate JWT here
		// For now, extract user_id from a header (set by API Gateway)
		userIDStr := c.GetHeader("X-User-ID")
		if userIDStr == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "user ID required"})
			return
		}

		// Parse UUID
		// In real implementation, parse from JWT claims
		c.Set("user_id", userIDStr)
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