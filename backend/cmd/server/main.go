package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/joho/godotenv/autoload"

	"github.com/asorichetti/subnode/backend/internal/config"
	"github.com/asorichetti/subnode/backend/internal/database"
	"github.com/asorichetti/subnode/backend/internal/handlers"
	"github.com/asorichetti/subnode/backend/internal/middleware"
	"github.com/asorichetti/subnode/backend/internal/routes"
)

func main() {
	// Load configuration
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatalf("Invalid configuration: %v", err)
	}
	if cfg.Server.Mode != "release" {
		log.Println("WARNING: not in release mode: weak JWT secrets are accepted, so don't expose this server")
	}
	if len(cfg.Server.TrustedProxies) == 0 {
		log.Println("WARNING: TRUSTED_PROXIES is empty: X-Forwarded-For is ignored, so behind a proxy all clients share one IP and rate limit")
	}

	// Gin mode
	gin.SetMode(cfg.Server.Mode)

	// Resolve admin credentials for the initial seed. The default password
	// is only tolerated outside release mode.
	adminUsername, adminPassword := cfg.Admin.Username, cfg.Admin.Password
	if adminUsername == "" {
		log.Fatal("ADMIN_USERNAME must not be empty")
	}
	if adminPassword == "" {
		if cfg.Server.Mode == "release" {
			log.Fatal("ADMIN_PASSWORD must be set in release mode")
		}
		adminPassword = "admin"
		log.Println(`WARNING: using default admin password "admin" (development only)`)
	}
	if adminPassword == "admin" && cfg.Server.Mode == "release" {
		log.Fatal(`refusing to start in release mode with the default admin password "admin"`)
	}

	// Initialize database
	db, err := database.New(cfg)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	log.Println("Database connected")

	// Seed database with default data
	if err := database.Seed(db, adminUsername, adminPassword); err != nil {
		log.Fatalf("Failed to seed database: %v", err)
	}
	log.Println("Database seeded")
	if cfg.Server.Mode == "release" {
		n, err := database.ReplaceDefaultPassword(db, adminPassword)
		if err != nil {
			log.Fatalf("Failed to check for the default admin password: %v", err)
		}
		if n > 0 {
			log.Printf("Replaced the default password of %d admin account(s) with ADMIN_PASSWORD", n)
		}
	}

	// Initialize middleware with JWT
	tokenExpiry := time.Duration(cfg.Auth.TokenExpiry) * time.Minute
	authMiddleware := middleware.NewAuthMiddleware(db, cfg.Auth.JWTSecret, tokenExpiry)

	// Initialize handlers with JWT
	authHandler := handlers.NewAuthHandler(db, cfg.Auth.JWTSecret, tokenExpiry)

	// Setup routes
	router, err := routes.Setup(db, authMiddleware, authHandler,
		cfg.Server.TrustedProxies,
		cfg.CORS.AllowedOrigins,
		cfg.RateLimit.Enabled,
		cfg.RateLimit.Requests,
		cfg.RateLimit.Window,
	)
	if err != nil {
		log.Fatalf("Failed to set up routes: %v", err)
	}

	// Start server
	addr := net.JoinHostPort(cfg.Server.Host, cfg.Server.Port)
	log.Printf("Server starting on %s (mode: %s)", addr, cfg.Server.Mode)

	server := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	// On a stop signal, finish the requests in progress
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		stop() // a second signal stops the server at once
		log.Println("Shutting down")
		timeout, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := server.Shutdown(timeout); err != nil {
			log.Printf("Shutdown: %v", err)
		}
	}()

	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("Failed to start server: %v", err)
	}
	<-stopped
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.Close()
	}
}
