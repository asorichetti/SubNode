package database

import (
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/asorichetti/subnode/backend/internal/config"
	"github.com/asorichetti/subnode/backend/internal/models"
)

func open(t *testing.T, path string) *gorm.DB {
	t.Helper()
	db, err := New(&config.Config{Database: config.DatabaseConfig{Driver: "sqlite", SQLitePath: path}})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	return db
}

// Every start migrates and seeds again, which must leave existing data alone.
func TestSQLiteSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a dir?#%.db") // characters that are special in a DSN

	var first models.Post
	for i := 0; i < 3; i++ {
		db := open(t, path)
		if err := Seed(db, "admin", "password"); err != nil {
			t.Fatal(err)
		}
		var posts []models.Post
		if err := db.Preload("Author").Preload("Node").Find(&posts).Error; err != nil {
			t.Fatal(err)
		}
		if len(posts) != 1 || posts[0].ID == uuid.Nil || posts[0].Author.Username != "admin" || posts[0].Node.Slug != "welcome" {
			t.Fatalf("start %d: got %+v, want the welcome post", i, posts)
		}
		if i == 0 {
			first = posts[0]
		}
		if posts[0].ID != first.ID || !posts[0].CreatedAt.Equal(first.CreatedAt) {
			t.Fatalf("start %d: post changed from %+v to %+v", i, first, posts[0])
		}
		sqlDB, _ := db.DB()
		if err := sqlDB.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSQLiteSettings(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), "test.db"))
	for pragma, want := range map[string]string{"journal_mode": "wal", "foreign_keys": "1", "busy_timeout": "5000", "synchronous": "1"} {
		var got string
		if err := db.Raw("PRAGMA " + pragma).Scan(&got).Error; err != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", pragma, got, err, want)
		}
	}
	orphan := models.Post{NodeID: uuid.New(), AuthorID: uuid.New(), Title: "x"}
	if err := db.Create(&orphan).Error; err == nil {
		t.Error("created a post without a node or author")
	}
}
