// Package dbtest opens empty databases for tests.
package dbtest

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/asorichetti/subnode/backend/internal/config"
	"github.com/asorichetti/subnode/backend/internal/database"
)

// Open returns a new, migrated database, opened the way the server does it. It
// is an SQLite database in memory, or if TEST_POSTGRES_HOST is set, one on that
// Postgres server.
func Open(t *testing.T) *gorm.DB {
	t.Helper()
	return New(t, Config(t))
}

// New opens the database in cfg and closes it when the test ends.
func New(t *testing.T, cfg *config.Config) *gorm.DB {
	t.Helper()
	db, err := database.New(cfg)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { closeDB(db) })
	return db
}

// Config describes a new, empty database.
func Config(t *testing.T) *config.Config {
	t.Helper()
	host := os.Getenv("TEST_POSTGRES_HOST")
	if host == "" {
		return &config.Config{Database: config.DatabaseConfig{Driver: "sqlite", SQLitePath: ":memory:"}}
	}

	server := config.DatabaseConfig{
		Driver: "postgres", Host: host, Port: env("TEST_POSTGRES_PORT", "5432"),
		User: "subnode", Password: "subnode", Name: "subnode", SSLMode: "disable",
	}
	admin, err := database.Connect(&config.Config{Database: server})
	if err != nil {
		t.Fatalf("connect to Postgres: %v", err)
	}
	name := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := admin.Exec("DROP DATABASE " + name + " WITH (FORCE)").Error; err != nil {
			t.Error(err)
		}
		closeDB(admin)
	})
	server.Name = name
	return &config.Config{Database: server}
}

func closeDB(db *gorm.DB) {
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.Close()
	}
}

func env(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
