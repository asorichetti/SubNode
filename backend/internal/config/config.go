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
}

// AdminConfig controls the seeded admin account. The password must be set
// explicitly in release mode; the development defaults are refused there.
type AdminConfig struct {
	Username string
	Password string
}

type ServerConfig struct {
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
	// Parse rate limit config
	rlEnabled := getEnv("RATE_LIMIT_ENABLED", "true")
	rlRequests := GetEnvInt("RATE_LIMIT_REQUESTS", 100)
	rlWindowMinutes := GetEnvInt("RATE_LIMIT_WINDOW", 15)

	return &Config{
		Server: ServerConfig{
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
			TokenExpiry: GetEnvInt("JWT_EXPIRY", 60), // 60 minutes
		},
		Admin: AdminConfig{
			Username: getEnv("ADMIN_USERNAME", "admin"),
			Password: getEnv("ADMIN_PASSWORD", ""),
		},
		CORS: CORSConfig{
			AllowedOrigins: splitList(getEnv("CORS_ALLOWED_ORIGINS", "")),
		},
		RateLimit: RateLimitConfig{
			Enabled:  rlEnabled == "true",
			Requests: rlRequests,
			Window:   time.Duration(rlWindowMinutes) * time.Minute,
		},
	}
}

// Validate reports settings the server must not start with. The JWT secret
// signs every session, so a guessable one lets anybody become admin.
func (c *Config) Validate() error {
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
		c.Host, c.Port, c.User, c.Password, c.Name, c.SSLMode,
	)
}

func getEnv(key, defaultVal string) string {
	if val, exists := os.LookupEnv(key); exists {
		return val
	}
	return defaultVal
}

func GetEnvInt(key string, defaultVal int) int {
	val := getEnv(key, strconv.Itoa(defaultVal))
	if num, err := strconv.Atoi(val); err == nil {
		return num
	}
	return defaultVal
}
