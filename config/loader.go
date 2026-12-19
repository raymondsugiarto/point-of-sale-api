// Package config loads application settings once at startup. Nothing else in the app reads os.Getenv.
//
// Sources, highest precedence first:
//
//	shell env          SERVER_REST_PORT=9090 (key path with "." → "_", upper-cased)
//	.env               repo-root file, same keys as shell env; never overrides the shell
//	config/<dir>/*.yml one file per concern (server.yml, logger.yml, ...)
//
// <dir> is "resources" (per-machine values) unless CONFIG_DIR is set, e.g. CONFIG_DIR=example.
// CONFIG_PATH replaces the whole directory (used in the container image, where sources are not shipped).
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/viper"
)

// Config is the root of all settings. Add one struct (and one YAML file) per concern.
type Config struct {
	Server   ServerList
	Database DatabaseConfig
	Logger   LoggerConfig
}

// files are read in order. Every file is required; add new concerns here.
var files = []string{"server.yml", "database.yml", "logger.yml"}

// basepath is the directory of this source file (<repo>/config). It is only valid when the
// binary was built from source without -trimpath (go run, go test); otherwise set CONFIG_PATH.
var (
	_, b, _, _ = runtime.Caller(0)
	basepath   = filepath.Dir(b)
	repoRoot   = filepath.Dir(basepath)
)

// Load reads YAML, .env and env overrides into a validated Config.
func Load() (Config, error) {
	if err := loadDotEnv(filepath.Join(repoRoot, ".env")); err != nil {
		return Config{}, err
	}

	v := viper.New()
	v.AddConfigPath(configDir())
	v.SetConfigType("yml")
	for _, name := range files {
		v.SetConfigName(strings.TrimSuffix(name, ".yml"))
		if err := v.MergeInConfig(); err != nil {
			return Config{}, fmt.Errorf("read %s from %s: %w", name, configDir(), err)
		}
	}

	// Any YAML key can be overridden by env: server.rest.port → SERVER_REST_PORT.
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	for _, k := range v.AllKeys() {
		_ = v.BindEnv(k)
	}
	// 12-factor aliases for the listen address.
	_ = v.BindEnv("server.rest.port", "SERVER_REST_PORT", "PORT")
	_ = v.BindEnv("server.rest.host", "SERVER_REST_HOST", "HOST")
	_ = v.BindEnv("server.sentry.dsn", "SERVER_SENTRY_DSN", "SENTRY_DSN")
	_ = v.BindEnv("server.sentry.release", "SERVER_SENTRY_RELEASE", "SENTRY_RELEASE")
	_ = v.BindEnv("server.sentry.tracesSampleRate", "SERVER_SENTRY_TRACESSAMPLERATE", "SENTRY_TRACES_SAMPLE_RATE")

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func configDir() string {
	if p := os.Getenv("CONFIG_PATH"); p != "" {
		return p
	}
	dir := os.Getenv("CONFIG_DIR")
	if dir == "" {
		dir = "resources"
	}
	return filepath.Join(basepath, dir)
}

// loadDotEnv copies KEY=VALUE lines from .env into the process env, without overriding
// variables already set by the shell. A missing file is fine.
func loadDotEnv(path string) error {
	data, err := os.ReadFile(path) //nolint:gosec // fixed path under the repo root
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read .env: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(strings.TrimPrefix(key, "export "))
		val = strings.Trim(strings.TrimSpace(val), `"'`)
		if _, set := os.LookupEnv(key); !set {
			_ = os.Setenv(key, val)
		}
	}
	return nil
}

func (c Config) validate() error {
	switch c.Server.Rest.Env {
	case "development", "staging", "production":
	default:
		return fmt.Errorf("server.rest.env must be development, staging or production, got %q", c.Server.Rest.Env)
	}
	if c.Server.Rest.Port <= 0 || c.Server.Rest.Port > 65535 {
		return fmt.Errorf("server.rest.port out of range: %d", c.Server.Rest.Port)
	}
	if c.Server.Rest.IsProduction() && (len(c.Server.JWT.SecretKey) < 32 || c.Server.JWT.SecretKey == "change-me") {
		return errors.New("server.jwt.secretKey must be a random value of at least 32 characters in production")
	}
	if c.Server.JWT.TTL <= 0 {
		return errors.New("server.jwt.ttl must be positive")
	}
	if c.Database.Main.Host == "" || c.Database.Main.Dbname == "" {
		return errors.New("database.main.host and database.main.dbname are required")
	}
	return nil
}
