package config

import (
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Redis    RedisConfig
	JWT      JWTConfig
	Ory      OryConfig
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

type JWTConfig struct {
	SecretKey       string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	Issuer          string
	Audience        string
}

type OryConfig struct {
	KratosPublicURL  string
	KratosAdminURL   string
	HydraPublicURL   string
	HydraAdminURL    string
	ClientID         string
	ClientSecret     string
	Scopes           []string
}

type LogConfig struct {
	Level  string
	Format string // json, console
}

func Load() (*Config, error) {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(".")
	v.AddConfigPath("./configs")
	v.AddConfigPath("/etc/auth-service")

	// Environment variable overrides
	v.AutomaticEnv()
	v.SetEnvPrefix("AUTH")

	// Defaults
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
	// Server
	v.SetDefault("server.host", "0.0.0.0")
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.grpc_port", 9090)
	v.SetDefault("server.read_timeout", "10s")
	v.SetDefault("server.write_timeout", "10s")
	v.SetDefault("server.idle_timeout", "60s")

	// Database
	v.SetDefault("database.host", "localhost")
	v.SetDefault("database.port", 5432)
	v.SetDefault("database.user", "postgres")
	v.SetDefault("database.password", "postgres")
	v.SetDefault("database.dbname", "auth_service")
	v.SetDefault("database.ssl_mode", "disable")
	v.SetDefault("database.max_open_conns", 25)
	v.SetDefault("database.max_idle_conns", 5)
	v.SetDefault("database.conn_max_lifetime", "5m")

	// Redis
	v.SetDefault("redis.host", "localhost")
	v.SetDefault("redis.port", 6379)
	v.SetDefault("redis.password", "")
	v.SetDefault("redis.db", 0)
	v.SetDefault("redis.pool_size", 10)

	// JWT
	v.SetDefault("jwt.secret_key", "dev-secret-change-in-production")
	v.SetDefault("jwt.access_token_ttl", "15m")
	v.SetDefault("jwt.refresh_token_ttl", "168h") // 7 days
	v.SetDefault("jwt.issuer", "ride-sharing-platform")
	v.SetDefault("jwt.audience", "ride-sharing-api")

	// Ory
	v.SetDefault("ory.kratos_public_url", "http://localhost:4433")
	v.SetDefault("ory.kratos_admin_url", "http://localhost:4434")
	v.SetDefault("ory.hydra_public_url", "http://localhost:4444")
	v.SetDefault("ory.hydra_admin_url", "http://localhost:4445")
	v.SetDefault("ory.client_id", "")
	v.SetDefault("ory.client_secret", "")
	v.SetDefault("ory.scopes", []string{"openid", "offline", "profile", "email"})

	// Log
	v.SetDefault("log.level", "info")
	v.SetDefault("log.format", "console")
}