package config

import "time"

// ServerList is server.yml. Add sibling blocks (storage, ...) here as features need them.
type ServerList struct {
	Rest   Server
	JWT    JWTConfig
	Argon2 Argon2Config
	Sentry Sentry
}

// Server is the HTTP listener (server.rest.*). Env override example: SERVER_REST_PORT=9090.
type Server struct {
	Name            string        `mapstructure:"name"`
	Env             string        `mapstructure:"env"` // development | staging | production
	Host            string        `mapstructure:"host"`
	Port            int           `mapstructure:"port"`
	ReadTimeout     time.Duration `mapstructure:"readTimeout"`
	WriteTimeout    time.Duration `mapstructure:"writeTimeout"`
	IdleTimeout     time.Duration `mapstructure:"idleTimeout"`
	ShutdownTimeout time.Duration `mapstructure:"shutdownTimeout"`
	BodyLimitBytes  int           `mapstructure:"bodyLimitBytes"`
	// CorsOrigins is the browser allowlist. Env: SERVER_REST_CORSORIGINS=url1,url2. Never "*".
	CorsOrigins []string `mapstructure:"corsOrigins"`
}

// IsProduction reports whether the app runs in production.
func (s Server) IsProduction() bool { return s.Env == "production" }

// JWTConfig governs login token issuance (server.jwt.*).
// SecretKey MUST be set by env (SERVER_JWT_SECRETKEY) outside development.
type JWTConfig struct {
	SecretKey string        `mapstructure:"secretKey"`
	TTL       time.Duration `mapstructure:"ttl"`
}

// Argon2Config is the argon2id cost used to hash passwords (server.argon2.*).
// Defaults are OWASP's 2024 baseline: 64 MiB, 2 iterations, 1 thread.
type Argon2Config struct {
	MemoryKiB   uint32 `mapstructure:"memoryKiB"`
	Iterations  uint32 `mapstructure:"iterations"`
	Parallelism uint8  `mapstructure:"parallelism"`
}

// Sentry configures error reporting (server.sentry.*). Leave DSN empty to disable.
// The DSN is set by env (SENTRY_DSN or SERVER_SENTRY_DSN), never committed.
type Sentry struct {
	DSN              string  `mapstructure:"dsn"`
	Release          string  `mapstructure:"release"`
	TracesSampleRate float64 `mapstructure:"tracesSampleRate"`
}
