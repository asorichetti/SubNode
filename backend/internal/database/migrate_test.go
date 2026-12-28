package database_test

import (
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/asorichetti/subnode/backend/internal/database"
	"github.com/asorichetti/subnode/backend/internal/dbtest"
	"github.com/asorichetti/subnode/backend/internal/models"
)

// Databases from before the unique index can hold several votes by one user.
func TestMigrateDuplicateVotes(t *testing.T) {
	db := dbtest.Open(t)
	if err := database.Seed(db, "admin", "password"); err != nil {
		t.Fatal(err)
	}
	var post models.Post
	db.First(&post)
	if err := db.Migrator().DropIndex(&models.Vote{}, "idx_votes_post_user"); err != nil {
		t.Fatal(err)
	}
	for i, kind := range []models.VoteType{models.VoteUp, models.VoteUp, models.VoteDown} {
		vote := models.Vote{UserID: post.AuthorID, PostID: &post.ID, VoteType: kind, CreatedAt: time.Now().UTC().Add(time.Duration(i) * time.Second)}
		if err := db.Create(&vote).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	var votes []models.Vote
	db.Find(&votes)
	db.First(&post, post.ID)
	if len(votes) != 1 || votes[0].VoteType != models.VoteDown || post.VoteCount != -1 {
		t.Errorf("got %d votes and a count of %d, want only the last vote", len(votes), post.VoteCount)
	}
	duplicate := models.Vote{UserID: post.AuthorID, PostID: &post.ID, VoteType: models.VoteUp}
	if err := db.Create(&duplicate).Error; !database.IsDuplicate(err) {
		t.Errorf("second vote: got %v, want a duplicate error", err)
	}
}

// Accounts that differ only by case must not stop the server from starting.
func TestMigrateUsernameCase(t *testing.T) {
	db := dbtest.Open(t)
	db.Exec("DROP INDEX idx_users_username_lower")
	for _, name := range []string{"host", "Host"} {
		if err := db.Create(&models.User{Username: name, Email: name + "1@example.com", Password: "x"}).Error; err != nil && name == "host" {
			t.Fatal(err)
		}
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
}

func TestReplaceDefaultPassword(t *testing.T) {
	db := dbtest.Open(t)
	if err := database.Seed(db, "admin", "admin"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{1, 0} {
		if n, err := database.ReplaceDefaultPassword(db, "a new password"); err != nil || n != want {
			t.Errorf("changed %d (%v), want %d", n, err, want)
		}
	}
	var admin models.User
	db.First(&admin)
	if err := bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte("a new password")); err != nil {
		t.Error("the new password doesn't work")
	}
}

// Several backends may start at once on an empty Postgres database.
func TestStartConcurrently(t *testing.T) {
	cfg := dbtest.Config(t)
	if cfg.Database.Driver != "postgres" {
		t.Skip("only one backend uses an SQLite file")
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			db, err := database.New(cfg)
			if err != nil {
				t.Error(err)
				return
			}
			if err := database.Seed(db, "admin", "password"); err != nil {
				t.Error(err)
			}
			sqlDB, _ := db.DB()
			sqlDB.Close()
		}()
	}
	wg.Wait()
	var posts int64
	dbtest.New(t, cfg).Model(&models.Post{}).Count(&posts)
	if posts != 1 {
		t.Errorf("got %d welcome posts, want 1", posts)
	}
}
