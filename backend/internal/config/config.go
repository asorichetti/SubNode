package config

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

// minJWTSecretLength also rules out every placeholder secret in this repo.
const minJWTSecretLength = 32

type Config struct {
	Server    ServerConfig
	Database  DatabaseConfig
	Auth      AuthConfig
	Admin     AdminConfig
	CORS      CORSConfig
	RateLimit RateLimitConfig

	loadErrs []error // unparseable values, reported by Validate
}

// AdminConfig controls the seeded admin account. The password must be set
// explicitly in release mode; the development defaults are refused there.
type AdminConfig struct {
	Username string
	Password string
}

type ServerConfig struct {
	Host string // address to listen on; empty means all
	Port string
	Mode string // "debug", "release", "test"

	// TrustedProxies lists the CIDRs whose X-Forwarded-For is believed.
	// Empty means none: the client IP is the connecting peer.
	TrustedProxies []string
}

type DatabaseConfig struct {
	Driver     string // "postgres" or "sqlite"
	Host       string
	Port       string
	Name       string
	User       string
	Password   string
	SSLMode    string
	SQLitePath string // For SQLite mode
}

type AuthConfig struct {
	JWTSecret   string
	TokenExpiry int // minutes
}

type CORSConfig struct {
	AllowedOrigins []string // empty means same-origin only
}

type RateLimitConfig struct {
	Enabled  bool
	Requests int           // max requests per window
	Window   time.Duration // time window for rate limiting
}

func Load() *Config {
	var env envReader

	cfg := &Config{
		Server: ServerConfig{
			Host: getEnv("SERVER_HOST", ""),
			Port: getEnv("SERVER_PORT", "8080"),
			Mode: getEnv("SERVER_MODE", "release"),

			TrustedProxies: splitList(getEnv("TRUSTED_PROXIES", "")),
		},
		Database: DatabaseConfig{
			Driver:     getEnv("DB_DRIVER", "sqlite"),
			Host:       getEnv("DB_HOST", ""),
			Port:       getEnv("DB_PORT", "5432"),
			Name:       getEnv("DB_NAME", "subnode"),
			User:       getEnv("DB_USER", ""),
			Password:   getEnv("DB_PASSWORD", ""),
			SSLMode:    getEnv("DB_SSLMODE", "disable"),
			SQLitePath: getEnv("DB_SQLITE_PATH", "subnode.db"),
		},
		Auth: AuthConfig{
			JWTSecret:   getEnv("JWT_SECRET", "change-this-in-production"),
			TokenExpiry: env.positiveInt("JWT_EXPIRY", 60), // 60 minutes
		},
		Admin: AdminConfig{
			Username: getEnv("ADMIN_USERNAME", "admin"),
			Password: getEnv("ADMIN_PASSWORD", ""),
		},
		CORS: CORSConfig{
			AllowedOrigins: splitList(getEnv("CORS_ALLOWED_ORIGINS", "")),
		},
		RateLimit: RateLimitConfig{
			Enabled:  env.bool("RATE_LIMIT_ENABLED", true),
			Requests: env.positiveInt("RATE_LIMIT_REQUESTS", 100),
			Window:   time.Duration(env.positiveInt("RATE_LIMIT_WINDOW", 15)) * time.Minute,
		},
	}
	cfg.loadErrs = env.errs
	return cfg
}

// Validate reports settings the server must not start with. The JWT secret
// signs every session, so a guessable one lets anybody become admin.
func (c *Config) Validate() error {
	if err := errors.Join(c.loadErrs...); err != nil {
		return err
	}
	switch c.Server.Mode {
	case "debug", "release", "test":
	default:
		return fmt.Errorf("SERVER_MODE must be debug, release or test, not %q", c.Server.Mode)
	}
	if c.Database.Driver == "sqlite" && c.Database.SQLitePath == "" {
		// SQLite would use a temporary file and lose everything on exit
		return errors.New("DB_SQLITE_PATH must not be empty")
	}
	if c.Server.Mode == "release" && len(c.Auth.JWTSecret) < minJWTSecretLength {
		return fmt.Errorf("JWT_SECRET must be at least %d characters in release mode; generate one with: openssl rand -base64 48", minJWTSecretLength)
	}
	if c.Auth.JWTSecret == "" {
		return errors.New("JWT_SECRET must not be empty")
	}
	for _, cidr := range c.Server.TrustedProxies {
		if _, err := netip.ParsePrefix(cidr); err != nil {
			return fmt.Errorf("TRUSTED_PROXIES: invalid CIDR %q", cidr)
		}
	}
	return nil
}

// splitList parses a comma-separated value, ignoring spaces and empty items.
func splitList(raw string) []string {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func (c *DatabaseConfig) GetDSN() string {
	if c.Driver == "sqlite" {
		return c.SQLitePath
	}
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		quoteDSN(c.Host), quoteDSN(c.Port), quoteDSN(c.User), quoteDSN(c.Password), quoteDSN(c.Name), quoteDSN(c.SSLMode),
	)
}

// quoteDSN lets a value be empty or contain spaces, as passwords may.
func quoteDSN(value string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(value) + "'"
}

func getEnv(key, defaultVal string) string {
	if val, exists := os.LookupEnv(key); exists {
		return val
	}
	return defaultVal
}

// envReader parses variables and collects the ones that are invalid. Unset and
// empty variables get the default.
type envReader struct{ errs []error }

func (e *envReader) positiveInt(key string, defaultVal int) int {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	num, err := strconv.Atoi(val)
	if err != nil || num < 1 {
		e.errs = append(e.errs, fmt.Errorf("%s must be a whole number above 0, not %q", key, val))
		return defaultVal
	}
	return num
}

func (e *envReader) bool(key string, defaultVal bool) bool {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	b, err := strconv.ParseBool(val)
	if err != nil {
		e.errs = append(e.errs, fmt.Errorf("%s must be true or false, not %q", key, val))
		return defaultVal
	}
	return b
}
