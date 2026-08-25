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
	Rating   RatingConfig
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
	Host            string
	Port            int
	User            string
	Password        string
	DBName          string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

type RedisConfig struct {
	Host     string
	Port     int
	Password string
	DB       int
	PoolSize int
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

type RatingConfig struct {
	DefaultRating      float64
	MinRating          int
	MaxRating          int
	DriverTierThresholds map[string]float64
	AggregationInterval time.Duration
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
	v.AddConfigPath("/etc/rating-service")
	v.AutomaticEnv()
	v.SetEnvPrefix("RATING")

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
	v.SetDefault("server.port", 8087)
	v.SetDefault("server.grpc_port", 9097)
	v.SetDefault("server.read_timeout", "10s")
	v.SetDefault("server.write_timeout", "10s")
	v.SetDefault("server.idle_timeout", "60s")

	v.SetDefault("database.host", "localhost")
	v.SetDefault("database.port", 5432)
	v.SetDefault("database.user", "postgres")
	v.SetDefault("database.password", "postgres")
	v.SetDefault("database.dbname", "rating_service")
	v.SetDefault("database.ssl_mode", "disable")
	v.SetDefault("database.max_open_conns", 25)
	v.SetDefault("database.max_idle_conns", 5)
	v.SetDefault("database.conn_max_lifetime", "5m")

	v.SetDefault("redis.host", "localhost")
	v.SetDefault("redis.port", 6379)
	v.SetDefault("redis.password", "")
	v.SetDefault("redis.db", 0)
	v.SetDefault("redis.pool_size", 10)

	v.SetDefault("nats.url", "nats://localhost:4222")
	v.SetDefault("nats.max_reconnect", 10)
	v.SetDefault("nats.reconnect_wait", "5s")
	v.SetDefault("nats.jetstream_domain", "rideshare")

	v.SetDefault("auth.jwt_secret", "dev-secret-change-in-production")
	v.SetDefault("auth.auth_service", "localhost:9090")

	v.SetDefault("rating.default_rating", 5.0)
	v.SetDefault("rating.min_rating", 1)
	v.SetDefault("rating.max_rating", 5)
	v.SetDefault("rating.driver_tier_thresholds.bronze", 3.5)
	v.SetDefault("rating.driver_tier_thresholds.silver", 4.0)
	v.SetDefault("rating.driver_tier_thresholds.gold", 4.5)
	v.SetDefault("rating.driver_tier_thresholds.platinum", 4.8)
	v.SetDefault("rating.aggregation_interval", "5m")

	v.SetDefault("log.level", "info")
	v.SetDefault("log.format", "console")
}