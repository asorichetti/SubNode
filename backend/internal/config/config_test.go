package config

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestLoad_Defaults(t *testing.T) {
	// Clear environment variables
	os.Clearenv()

	cfg := Load()

	if cfg.Server.Port != "8080" {
		t.Errorf("Expected port 8080, got %s", cfg.Server.Port)
	}

	if cfg.Server.Mode != "release" {
		t.Errorf("Expected mode release, got %s", cfg.Server.Mode)
	}

	if cfg.Database.Driver != "sqlite" {
		t.Errorf("Expected driver sqlite, got %s", cfg.Database.Driver)
	}

	if cfg.Auth.JWTSecret != "change-this-in-production" {
		t.Errorf("Expected default JWT secret, got %s", cfg.Auth.JWTSecret)
	}

	if cfg.Auth.TokenExpiry != 60 {
		t.Errorf("Expected token expiry 60, got %d", cfg.Auth.TokenExpiry)
	}

	if len(cfg.CORS.AllowedOrigins) != 0 {
		t.Errorf("Expected no CORS allowed origins, got %v", cfg.CORS.AllowedOrigins)
	}

	if cfg.Admin.Username != "admin" {
		t.Errorf("Expected admin username admin, got %s", cfg.Admin.Username)
	}

	if cfg.Admin.Password != "" {
		t.Errorf("Expected empty admin password by default, got %s", cfg.Admin.Password)
	}
}

func TestLoad_EnvOverrides(t *testing.T) {
	os.Setenv("SERVER_PORT", "9090")
	os.Setenv("SERVER_MODE", "debug")
	os.Setenv("DB_DRIVER", "postgres")
	os.Setenv("JWT_SECRET", "custom-secret")
	os.Setenv("JWT_EXPIRY", "120")
	os.Setenv("CORS_ALLOWED_ORIGINS", "https://example.com, https://b.example")
	os.Setenv("TRUSTED_PROXIES", "10.0.0.0/8")
	os.Setenv("ADMIN_USERNAME", "host")
	os.Setenv("ADMIN_PASSWORD", "s3cret")
	os.Setenv("RATE_LIMIT_ENABLED", "false")
	os.Setenv("RATE_LIMIT_REQUESTS", "50")
	os.Setenv("RATE_LIMIT_WINDOW", "30")

	cfg := Load()

	if cfg.Server.Port != "9090" {
		t.Errorf("Expected port 9090, got %s", cfg.Server.Port)
	}

	if cfg.Server.Mode != "debug" {
		t.Errorf("Expected mode debug, got %s", cfg.Server.Mode)
	}

	if cfg.Database.Driver != "postgres" {
		t.Errorf("Expected driver postgres, got %s", cfg.Database.Driver)
	}

	if cfg.Auth.JWTSecret != "custom-secret" {
		t.Errorf("Expected custom JWT secret, got %s", cfg.Auth.JWTSecret)
	}

	if cfg.Auth.TokenExpiry != 120 {
		t.Errorf("Expected token expiry 120, got %d", cfg.Auth.TokenExpiry)
	}

	if want := []string{"https://example.com", "https://b.example"}; !reflect.DeepEqual(cfg.CORS.AllowedOrigins, want) {
		t.Errorf("Expected CORS allowed origins %v, got %v", want, cfg.CORS.AllowedOrigins)
	}

	if want := []string{"10.0.0.0/8"}; !reflect.DeepEqual(cfg.Server.TrustedProxies, want) {
		t.Errorf("Expected trusted proxies %v, got %v", want, cfg.Server.TrustedProxies)
	}

	if cfg.Admin.Username != "host" {
		t.Errorf("Expected admin username host, got %s", cfg.Admin.Username)
	}

	if cfg.Admin.Password != "s3cret" {
		t.Errorf("Expected admin password s3cret, got %s", cfg.Admin.Password)
	}

	if cfg.RateLimit.Enabled {
		t.Error("Expected rate limit disabled")
	}

	if cfg.RateLimit.Requests != 50 {
		t.Errorf("Expected rate limit requests 50, got %d", cfg.RateLimit.Requests)
	}

	if cfg.RateLimit.Window != 30*time.Minute {
		t.Errorf("Expected rate limit window 30m, got %v", cfg.RateLimit.Window)
	}

	// Clean up
	os.Unsetenv("SERVER_PORT")
	os.Unsetenv("SERVER_MODE")
	os.Unsetenv("DB_DRIVER")
	os.Unsetenv("JWT_SECRET")
	os.Unsetenv("JWT_EXPIRY")
	os.Unsetenv("CORS_ALLOWED_ORIGINS")
	os.Unsetenv("TRUSTED_PROXIES")
	os.Unsetenv("ADMIN_USERNAME")
	os.Unsetenv("ADMIN_PASSWORD")
	os.Unsetenv("RATE_LIMIT_ENABLED")
	os.Unsetenv("RATE_LIMIT_REQUESTS")
	os.Unsetenv("RATE_LIMIT_WINDOW")
}

func TestValidate(t *testing.T) {
	strong := strings.Repeat("x", minJWTSecretLength)
	tests := []struct {
		name    string
		mode    string
		secret  string
		proxies []string
		wantErr bool
	}{
		{"release with strong secret", "release", strong, []string{"10.0.0.0/8", "fd00::/8"}, false},
		{"release with default secret", "release", "change-this-in-production", nil, true},
		{"release with short secret", "release", strong[1:], nil, true},
		{"debug with default secret", "debug", "change-this-in-production", nil, false},
		{"debug with empty secret", "debug", "", nil, true},
		{"proxy is not a CIDR", "release", strong, []string{"10.0.0.1"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{
				Server: ServerConfig{Mode: tt.mode, TrustedProxies: tt.proxies},
				Auth:   AuthConfig{JWTSecret: tt.secret},
			}
			if err := cfg.Validate(); (err != nil) != tt.wantErr {
				t.Errorf("Validate() = %v, want error: %v", err, tt.wantErr)
			}
		})
	}
}

func TestGetDSN_SQLite(t *testing.T) {
	cfg := &DatabaseConfig{
		Driver:     "sqlite",
		SQLitePath: "test.db",
	}

	dsn := cfg.GetDSN()
	if dsn != "test.db" {
		t.Errorf("Expected DSN test.db, got %s", dsn)
	}
}

func TestGetDSN_Postgres(t *testing.T) {
	cfg := &DatabaseConfig{
		Driver:   "postgres",
		Host:     "localhost",
		Port:     "5432",
		User:     "user",
		Password: "pass",
		Name:     "db",
		SSLMode:  "disable",
	}

	dsn := cfg.GetDSN()
	expected := "host='localhost' port='5432' user='user' password='pass' dbname='db' sslmode='disable'"
	if dsn != expected {
		t.Errorf("Expected DSN %s, got %s", expected, dsn)
	}
}

func TestGetDSN_SpecialPasswords(t *testing.T) {
	for _, password := range []string{"", "a b", `it's`, `back\slash\`, "x sslmode=disable"} {
		db := DatabaseConfig{Driver: "postgres", Host: "localhost", Port: "5432", User: "user", Password: password, Name: "db", SSLMode: "disable"}
		parsed, err := pgconn.ParseConfig(db.GetDSN())
		if err != nil {
			t.Errorf("%q: %v", password, err)
			continue
		}
		if parsed.Password != password || parsed.Database != "db" {
			t.Errorf("%q: got password %q and database %q", password, parsed.Password, parsed.Database)
		}
	}
}

func TestLoad_InvalidValues(t *testing.T) {
	os.Clearenv()
	t.Setenv("SERVER_MODE", "debug")
	if err := Load().Validate(); err != nil {
		t.Fatalf("defaults in debug mode: %v", err)
	}
	for key, value := range map[string]string{
		"SERVER_MODE":         "",
		"DB_SQLITE_PATH":      "",
		"RATE_LIMIT_ENABLED":  "yes",
		"RATE_LIMIT_REQUESTS": "0",
		"RATE_LIMIT_WINDOW":   "15m",
		"JWT_EXPIRY":          "-1",
	} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, value)
			if err := Load().Validate(); err == nil || !strings.Contains(err.Error(), key) {
				t.Errorf("%s=%q: got %v, want an error that names it", key, value, err)
			}
		})
	}
	t.Setenv("RATE_LIMIT_ENABLED", "True")
	if !Load().RateLimit.Enabled {
		t.Error("RATE_LIMIT_ENABLED=True disabled the rate limit")
	}
}
