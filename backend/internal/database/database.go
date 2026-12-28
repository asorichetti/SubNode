package database

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"time"

	"github.com/asorichetti/subnode/backend/internal/config"
	"github.com/asorichetti/subnode/backend/internal/models"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var defaultModels = []interface{}{
	&models.User{},
	&models.Node{},
	&models.Post{},
	&models.Comment{},
	&models.Vote{},
	&models.InviteCode{},
	&models.Tag{},
	&models.PostTag{},
	&models.UserNode{},
	&models.Moderator{},
}

// New creates a new database connection and runs migrations
func New(cfg *config.Config) (*gorm.DB, error) {
	db, err := Connect(cfg)
	if err != nil {
		return nil, err
	}
	if err := AutoMigrate(db); err != nil {
		return nil, fmt.Errorf("failed to migrate database: %w", err)
	}
	return db, nil
}

// Connect opens the database without changing it.
func Connect(cfg *config.Config) (*gorm.DB, error) {
	var dialector gorm.Dialector
	var err error

	switch cfg.Database.Driver {
	case "postgres":
		dialector = postgres.Open(cfg.Database.GetDSN())
	case "sqlite":
		dialector = sqliteDialector{sqlite.Dialector{DriverName: "sqlite", DSN: sqliteDSN(cfg.Database.SQLitePath)}}
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", cfg.Database.Driver)
	}

	db, err := gorm.Open(dialector, &gorm.Config{
		// Log slow queries and errors, without their values: those include
		// password hashes, emails and invite codes.
		Logger: logger.New(log.New(os.Stdout, "", log.LstdFlags), logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  logger.Warn,
			IgnoreRecordNotFoundError: true,
			ParameterizedQueries:      true,
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	if cfg.Database.Driver == "sqlite" {
		// SQLite allows one writer at a time. Sharing one connection makes
		// requests queue for it instead of failing with "database is locked".
		sqlDB, err := db.DB()
		if err != nil {
			return nil, fmt.Errorf("failed to configure database: %w", err)
		}
		sqlDB.SetMaxOpenConns(1)
		// Times are stored as text, so they only sort correctly in one zone.
		db.NowFunc = func() time.Time { return time.Now().UTC() }
	}

	return db, nil
}

// sqliteDSN enforces foreign keys, as Postgres does, and waits for locks held
// by other processes such as backups.
func sqliteDSN(path string) string {
	q := url.Values{
		"_pragma":      {"journal_mode(WAL)", "synchronous(NORMAL)", "foreign_keys(1)", "busy_timeout(5000)"},
		"_time_format": {"sqlite"},
	}
	return "file:" + (&url.URL{Path: path}).EscapedPath() + "?" + q.Encode()
}

// AutoMigrate runs all database migrations
func AutoMigrate(db *gorm.DB) error {
	if db.Dialector.Name() == "sqlite" {
		// GORM rebuilds SQLite tables with foreign keys switched off, which
		// isn't possible in a transaction. Only one backend uses the file.
		return migrate(db)
	}
	return exclusively(db, migrate)
}

func migrate(db *gorm.DB) error {
	if err := removeDuplicateVotes(db); err != nil {
		return fmt.Errorf("remove duplicate votes: %w", err)
	}
	if err := db.AutoMigrate(defaultModels...); err != nil {
		return err
	}
	for _, column := range []string{"username", "email"} {
		if err := ignoreCase(db, column); err != nil {
			return fmt.Errorf("case-insensitive %s: %w", column, err)
		}
	}
	return nil
}

// ignoreCase makes a users column unique regardless of case, so that nobody can
// pose as "admin" by registering "Admin". Accounts that already differ only by
// case keep working, but then there is no index to enforce this.
func ignoreCase(tx *gorm.DB, column string) error {
	var clashes int64
	if err := tx.Raw("SELECT COUNT(*) FROM (SELECT 1 FROM users GROUP BY LOWER(" + column + ") HAVING COUNT(*) > 1) AS clashes").Scan(&clashes).Error; err != nil {
		return err
	}
	if clashes > 0 {
		log.Printf("WARNING: %d %s values in the users table differ only by case", clashes, column)
		return nil
	}
	return tx.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_users_" + column + "_lower ON users (LOWER(" + column + "))").Error
}

// exclusively runs fn in a transaction, one server at a time. Several backends
// can start at once on Postgres, and would otherwise create the same tables.
func exclusively(db *gorm.DB, fn func(tx *gorm.DB) error) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == "postgres" {
			const lockID = 7825366 // any number that nothing else in this database uses
			if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", lockID).Error; err != nil {
				return err
			}
		}
		return fn(tx)
	})
}

// removeDuplicateVotes keeps each user's latest vote on a post. Votes had no
// unique index at first, and it can't be created while there are duplicates.
func removeDuplicateVotes(db *gorm.DB) error {
	m := db.Migrator()
	if !m.HasTable(&models.Vote{}) || m.HasIndex(&models.Vote{}, "idx_votes_post_user") {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`DELETE FROM votes WHERE id IN (
			SELECT id FROM (
				SELECT id, ROW_NUMBER() OVER (PARTITION BY user_id, post_id, comment_id ORDER BY created_at DESC, id) AS n FROM votes
			) AS ranked WHERE n > 1)`).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE posts SET vote_count =
			(SELECT COUNT(*) FROM votes WHERE post_id = posts.id AND vote_type = 'up') -
			(SELECT COUNT(*) FROM votes WHERE post_id = posts.id AND vote_type = 'down')`).Error
	})
}

// Seed creates the default admin user if none exist.
// The admin credentials must be provided explicitly; the server refuses to
// start in release mode with the development defaults (see main.go).
func Seed(db *gorm.DB, adminUsername, adminPassword string) error {
	return exclusively(db, func(tx *gorm.DB) error { return seed(tx, adminUsername, adminPassword) })
}

func seed(db *gorm.DB, adminUsername, adminPassword string) error {
	var count int64
	if err := db.Model(&models.User{}).Count(&count).Error; err != nil {
		return fmt.Errorf("failed to count users: %w", err)
	}
	if count > 0 {
		return nil
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	// Create default admin user
	admin := models.User{
		Username: adminUsername,
		Email:    fmt.Sprintf("%s@localhost", adminUsername),
		Role:     models.RoleAdmin,
		Password: string(hashedPassword),
	}

	if err := db.Create(&admin).Error; err != nil {
		return fmt.Errorf("failed to create admin user: %w", err)
	}

	// Create default node
	defaultNode := models.Node{
		Name:        "Welcome",
		Slug:        "welcome",
		Description: "Welcome to your SubNode! This is your first node.",
		Rules:       "1. Be kind\n2. Have fun\n3. Read the rules",
		HostID:      admin.ID,
	}

	if err := db.Create(&defaultNode).Error; err != nil {
		return fmt.Errorf("failed to create default node: %w", err)
	}

	// Create welcome post
	welcomePost := models.Post{
		NodeID:   defaultNode.ID,
		AuthorID: admin.ID,
		Title:    "Welcome to SubNode!",
		Body:     "This is your first post. Edit or delete it as you wish.",
	}

	return db.Create(&welcomePost).Error
}

// ReplaceDefaultPassword gives admins that still have the development password
// "admin" a new one, and returns how many it changed. A database first used in
// debug mode has such an admin, and Seed leaves existing users alone.
func ReplaceDefaultPassword(db *gorm.DB, newPassword string) (int, error) {
	var admins []models.User
	if err := db.Where("role = ?", models.RoleAdmin).Find(&admins).Error; err != nil {
		return 0, err
	}
	changed := 0
	for _, admin := range admins {
		if bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte("admin")) != nil {
			continue
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
		if err != nil {
			return changed, err
		}
		if err := db.Model(&admin).Update("password", string(hash)).Error; err != nil {
			return changed, err
		}
		changed++
	}
	return changed, nil
}

// UUID generates a new UUID (for use in seed data)
func UUID() uuid.UUID {
	return uuid.New()
}
