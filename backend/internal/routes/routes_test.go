package routes

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/asorichetti/subnode/backend/internal/handlers"
	"github.com/asorichetti/subnode/backend/internal/middleware"
)

// Each request claims a different client in X-Forwarded-For. Only a trusted
// proxy may do that and get a separate rate limit for each.
func TestRateLimitForwardedFor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name    string
		trusted []string
		xff     string
		want    int
	}{
		{"untrusted peer is limited by its own IP", nil, "203.0.113.%d", http.StatusTooManyRequests},
		{"trusted proxy separates clients", []string{"192.0.2.0/24"}, "203.0.113.%d", http.StatusOK},
		{"client-supplied entry before the real one is ignored", []string{"192.0.2.0/24"}, "203.0.113.%d, 198.51.100.7", http.StatusTooManyRequests},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auth := middleware.NewAuthMiddleware(nil, "test-secret", time.Hour)
			r, err := Setup(nil, auth, &handlers.AuthHandler{}, tt.trusted, nil, true, 2, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			got := 0
			for i := 1; i <= 3; i++ {
				req := httptest.NewRequest(http.MethodGet, "/ready", nil)
				req.RemoteAddr = "192.0.2.1:1234"
				req.Header.Set("X-Forwarded-For", fmt.Sprintf(tt.xff, i))
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)
				got = w.Code
			}
			if got != tt.want {
				t.Errorf("third request: got %d, want %d", got, tt.want)
			}
		})
	}
}
