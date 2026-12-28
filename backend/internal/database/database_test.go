package database

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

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

// sqlRecorder is a logger that keeps the statements.
type sqlRecorder struct {
	logger.Interface
	statements []string
}

func (r *sqlRecorder) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	sql, _ := fc()
	r.statements = append(r.statements, sql)
}

// GORM alters SQLite columns by copying the table, so a start must not find
// differences where there are none.
func TestSQLiteRestartChangesNothing(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), "test.db"))
	if err := Seed(db, "admin", "password"); err != nil { // some columns only look different with rows
		t.Fatal(err)
	}
	recorder := &sqlRecorder{Interface: logger.Discard}
	if err := AutoMigrate(db.Session(&gorm.Session{Logger: recorder})); err != nil {
		t.Fatal(err)
	}
	if len(recorder.statements) == 0 {
		t.Error("recorded no statements")
	}
	for _, sql := range recorder.statements {
		verb, _, _ := strings.Cut(strings.ToUpper(strings.TrimSpace(sql)), " ")
		if verb != "SELECT" && verb != "PRAGMA" && !strings.Contains(sql, "INDEX IF NOT EXISTS") {
			t.Errorf("ran %s", sql)
		}
	}
}

// Real changes must still be made.
func TestSQLiteAltersColumns(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), "test.db"))
	for _, sql := range []string{
		"CREATE TABLE `things` (`id` integer PRIMARY KEY,`name` text,`code` text)",
		"INSERT INTO things VALUES (1, 'kept', 'a')",
	} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	type Thing struct {
		ID   int
		Name string `gorm:"not null;size:50"`
		Code string `gorm:"unique"`
	}
	if err := db.AutoMigrate(&Thing{}); err != nil {
		t.Fatal(err)
	}
	var things []Thing
	if err := db.Find(&things).Error; err != nil || len(things) != 1 || things[0].Name != "kept" {
		t.Errorf("got %v (%v), want the row that was there", things, err)
	}
	if err := db.Exec("INSERT INTO things (id) VALUES (2)").Error; err == nil {
		t.Error("the column still accepts null")
	}
	if err := db.Exec("INSERT INTO things (id, name, code) VALUES (3, 'x', 'a')").Error; err == nil {
		t.Error("the column still accepts duplicates")
	}
}
