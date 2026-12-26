package handlers

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// HealthCheckResponse represents the health check response
type HealthCheckResponse struct {
	Status    string    `json:"status"`
	Timestamp time.Time `json:"timestamp"`
	Version   string    `json:"version"`
}

// HealthHandler handles health check requests
type HealthHandler struct {
	DB      *gorm.DB
	Version string
}

// NewHealthHandler creates a new health handler
func NewHealthHandler(db *gorm.DB, version string) *HealthHandler {
	return &HealthHandler{
		DB:      db,
		Version: version,
	}
}

// Health returns the health check response
func (h *HealthHandler) Health(c *gin.Context) {
	response := HealthCheckResponse{
		Status:    "ok",
		Timestamp: time.Now(),
		Version:   h.Version,
	}

	c.JSON(http.StatusOK, response)
}

// Ready returns the readiness check response, or 503 if the database can't
// answer a query.
func (h *HealthHandler) Ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	if err := h.DB.WithContext(ctx).Exec("SELECT 1").Error; err != nil {
		log.Printf("Not ready: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
		return
	}

	response := HealthCheckResponse{
		Status:    "ok",
		Timestamp: time.Now(),
		Version:   h.Version,
	}

	c.JSON(http.StatusOK, response)
}
