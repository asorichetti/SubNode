package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// CORS lets the listed origins read API responses; "*" allows any origin.
// Credentials are never allowed: the API authenticates with a bearer token,
// so browsers have no cookies to send.
func CORS(allowedOrigins []string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[o] = true
	}

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		allowOrigin := ""
		if allowed["*"] {
			allowOrigin = "*"
		} else {
			// The response depends on Origin, so caches must not share it.
			c.Writer.Header().Add("Vary", "Origin")
			if origin != "" && allowed[origin] {
				allowOrigin = origin
			}
		}

		if allowOrigin != "" {
			c.Header("Access-Control-Allow-Origin", allowOrigin)
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization, X-Requested-With")
			c.Header("Access-Control-Max-Age", "86400")
		}

		// Handle preflight requests
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
