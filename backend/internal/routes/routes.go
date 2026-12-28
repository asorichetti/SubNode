package routes

import (
	"fmt"
	"time"

	"github.com/asorichetti/subnode/backend/internal/handlers"
	"github.com/asorichetti/subnode/backend/internal/middleware"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Setup configures all routes for the application.
// The gin mode is set by the caller (see cmd/server/main.go).
func Setup(db *gorm.DB, authMiddleware *middleware.AuthMiddleware, authHandler *handlers.AuthHandler, trustedProxies, corsOrigins []string, rateLimitEnabled bool, rateLimitRequests int, rateLimitWindow time.Duration) (*gin.Engine, error) {
	r := gin.New()

	// Gin trusts every peer by default, which lets clients choose the IP they
	// are rate limited by.
	r.RemoteIPHeaders = []string{"X-Forwarded-For"}
	if err := r.SetTrustedProxies(trustedProxies); err != nil {
		return nil, fmt.Errorf("trusted proxies: %w", err)
	}

	// Add middleware
	r.Use(gin.Recovery())
	r.Use(middleware.RequestID())
	r.Use(middleware.BodyLimit(1 << 20)) // 1 MiB
	if len(corsOrigins) > 0 {
		r.Use(middleware.CORS(corsOrigins))
	}

	// Health checks. These come before the rate limiter, which would otherwise
	// make Kubernetes take a healthy pod out of service.
	healthHandler := handlers.NewHealthHandler(db, "1.0.0")
	r.GET("/health", healthHandler.Health)
	r.GET("/ready", healthHandler.Ready)

	// Initialize rate limiter
	var rateLimiter *middleware.RateLimiter
	if rateLimitEnabled {
		rateLimiter = middleware.NewRateLimiter(rateLimitRequests, rateLimitWindow)
		r.Use(middleware.RateLimit(rateLimiter))
	}

	// Initialize handlers
	inviteHandler := &handlers.InviteHandler{DB: db}
	nodeHandler := &handlers.NodeHandler{DB: db}
	postHandler := &handlers.PostHandler{DB: db}

	// Public routes
	api := r.Group("/api")
	{
		// Auth routes
		auth := api.Group("/auth")
		{
			auth.POST("/register", authHandler.Register)
			auth.POST("/login", authHandler.Login)
		}

		// Public node routes
		nodes := api.Group("/nodes")
		{
			nodes.GET("", nodeHandler.ListNodes)
			nodes.GET("/:slug", nodeHandler.GetNode)
		}

		// Public post listing
		api.GET("/nodes/:slug/posts", postHandler.ListPosts)
		api.GET("/posts/:id", postHandler.GetPost)
	}

	// Protected routes (require authentication)
	protected := api.Group("")
	protected.Use(authMiddleware.JWTAuth())
	{
		// User routes
		protected.GET("/auth/me", authHandler.Me)
		protected.POST("/auth/logout", authHandler.Logout)

		// Invite routes (admin only: they can create moderators)
		invites := protected.Group("/invites")
		invites.Use(authMiddleware.RequireAdmin())
		{
			invites.POST("", inviteHandler.CreateInvite)
			invites.GET("", inviteHandler.ListInvites)
			invites.DELETE("/:id", inviteHandler.RevokeInvite)
		}

		// Node routes
		nodes := protected.Group("/nodes")
		{
			nodes.POST("", authMiddleware.RequireAdmin(), nodeHandler.CreateNode)
			nodes.DELETE("/:slug", nodeHandler.DeleteNode)
		}

		// Post routes
		posts := protected.Group("/nodes/:slug/posts")
		{
			posts.POST("", postHandler.CreatePost)
		}

		protected.POST("/posts/:id/vote", postHandler.VotePost)
		protected.DELETE("/posts/:id", postHandler.DeletePost)
	}

	return r, nil
}
