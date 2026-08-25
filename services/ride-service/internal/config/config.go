package config

import (
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Redis    RedisConfig
	NATS     NATSConfig
	Auth     AuthConfig
	Matching MatchingConfig
	Saga     SagaConfig
	Log      LogConfig
}

type ServerConfig struct {
	Host         string
	Port         int
	GRPCPort     int
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
}

type DatabaseConfig struct {
	Host             string
	Port             int
	User             string
	Password         string
	DBName           string
	SSLMode          string
	MaxOpenConns     int
	MinIdleConns     int
	MaxConnLifetime  time.Duration
	MaxConnIdleTime  time.Duration
	HealthCheckPeriod time.Duration
	PingTimeout      time.Duration
}

type RedisConfig struct {
	Host         string
	Port         int
	Password     string
	DB           int
	PoolSize     int
	MinIdleConns int
	MaxRetries   int
	DialTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

type NATSConfig struct {
	URL             string
	MaxReconnect    int
	ReconnectWait   time.Duration
	JetStreamDomain string
}

type AuthConfig struct {
	JWTSecret   string
	AuthService string
}

type MatchingConfig struct {
	SearchRadiusKm      float64
	MaxDriversToNotify  int
	DriverResponseTimeoutSec int
	SearchIntervalSec   int
	MaxSearchAttempts   int
}

type SagaConfig struct {
	StepTimeoutSec       int
	MaxRetries           int
	CompensationTimeoutSec int
}

type LogConfig struct {
	Level  string
	Format string
}

func Load() (*Config, error) {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(".")
	v.AddConfigPath("./configs")
	v.AddConfigPath("/etc/ride-service")
	v.AutomaticEnv()
	v.SetEnvPrefix("RIDE")

	setDefaults(v)

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, err
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("server.host", "0.0.0.0")
	v.SetDefault("server.port", 8083)
	v.SetDefault("server.grpc_port", 9093)
	v.SetDefault("server.read_timeout", "10s")
	v.SetDefault("server.write_timeout", "10s")
	v.SetDefault("server.idle_timeout", "60s")

	v.SetDefault("database.host", "localhost")
	v.SetDefault("database.port", 5432)
	v.SetDefault("database.user", "postgres")
	v.SetDefault("database.password", "postgres")
	v.SetDefault("database.dbname", "ride_service")
	v.SetDefault("database.ssl_mode", "disable")
	v.SetDefault("database.max_open_conns", 25)
	v.SetDefault("database.min_idle_conns", 5)
	v.SetDefault("database.max_conn_lifetime", "5m")
	v.SetDefault("database.max_conn_idle_time", "30m")
	v.SetDefault("database.health_check_period", "1m")
	v.SetDefault("database.ping_timeout", "5s")

	v.SetDefault("redis.host", "localhost")
	v.SetDefault("redis.port", 6379)
	v.SetDefault("redis.password", "")
	v.SetDefault("redis.db", 0)
	v.SetDefault("redis.pool_size", 10)
	v.SetDefault("redis.min_idle_conns", 5)
	v.SetDefault("redis.max_retries", 3)
	v.SetDefault("redis.dial_timeout", "5s")
	v.SetDefault("redis.read_timeout", "3s")
	v.SetDefault("redis.write_timeout", "3s")

	v.SetDefault("nats.url", "nats://localhost:4222")
	v.SetDefault("nats.max_reconnect", 10)
	v.SetDefault("nats.reconnect_wait", "5s")
	v.SetDefault("nats.jetstream_domain", "rideshare")

	v.SetDefault("auth.jwt_secret", "dev-secret-change-in-production")
	v.SetDefault("auth.auth_service", "localhost:9090")

	v.SetDefault("matching.search_radius_km", 5.0)
	v.SetDefault("matching.max_drivers_to_notify", 5)
	v.SetDefault("matching.driver_response_timeout_sec", 30)
	v.SetDefault("matching.search_interval_sec", 10)
	v.SetDefault("matching.max_search_attempts", 3)

	v.SetDefault("saga.step_timeout_sec", 30)
	v.SetDefault("saga.max_retries", 3)
	v.SetDefault("saga.compensation_timeout_sec", 60)

	v.SetDefault("log.level", "info")
	v.SetDefault("log.format", "console")
}