package handlers

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// lookupError answers a failed query: with the given response if the row
// doesn't exist, or with a 500 if the database had a problem.
func lookupError(c *gin.Context, err error, status int, message string) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(status, gin.H{"error": message})
		return
	}
	serverError(c, err, "Internal server error")
}

// serverError logs the cause, which clients must not see.
func serverError(c *gin.Context, err error, message string) {
	log.Printf("%s %s: %s: %v", c.Request.Method, c.FullPath(), message, err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": message})
}
