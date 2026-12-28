package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/asorichetti/subnode/backend/internal/dbtest"
	"github.com/asorichetti/subnode/backend/internal/jwt"
	"github.com/asorichetti/subnode/backend/internal/middleware"
	"github.com/asorichetti/subnode/backend/internal/models"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	return dbtest.Open(t)
}

func createTestUser(t *testing.T, db *gorm.DB) *models.User {
	t.Helper()
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte("testpassword"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}

	user := &models.User{
		Username: "testuser",
		Email:    "test@example.com",
		Password: string(hashedPassword),
		Role:     models.RoleMember,
	}

	if err := db.Create(user).Error; err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	return user
}

func createInviteCode(t *testing.T, db *gorm.DB) *models.InviteCode {
	t.Helper()
	host := models.User{Username: "host", Email: "host@example.com", Password: "x", Role: models.RoleAdmin}
	if err := db.Create(&host).Error; err != nil {
		t.Fatalf("Failed to create invite host: %v", err)
	}
	invite := models.InviteCode{Code: "test-invite-code", HostID: host.ID, MaxUses: 5, Role: models.RoleMember}
	if err := db.Create(&invite).Error; err != nil {
		t.Fatalf("Failed to create invite code: %v", err)
	}
	return &invite
}

func createRouter(db *gorm.DB, handler *AuthHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api")
	auth := api.Group("/auth")
	auth.POST("/login", handler.Login)
	auth.POST("/register", handler.Register)
	auth.GET("/me", handler.Me)
	return r
}

func TestAuthHandler_Login(t *testing.T) {
	db := setupTestDB(t)
	tokenGen := jwt.NewTokenGenerator("test-secret", 1*time.Hour)
	handler := &AuthHandler{DB: db, tokenGen: tokenGen}
	createTestUser(t, db)

	r := createRouter(db, handler)

	reqBody, _ := json.Marshal(map[string]string{
		"username": "testuser",
		"password": "testpassword",
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBuffer(reqBody))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
		t.Logf("Response body: %s", w.Body.String())
	}

	var response AuthResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.Token == "" {
		t.Error("Expected token in response")
	}

	if response.User.Username != "testuser" {
		t.Errorf("Expected username testuser, got %s", response.User.Username)
	}
}

func TestAuthHandler_Login_InvalidCredentials(t *testing.T) {
	db := setupTestDB(t)
	tokenGen := jwt.NewTokenGenerator("test-secret", 1*time.Hour)
	handler := &AuthHandler{DB: db, tokenGen: tokenGen}
	createTestUser(t, db)

	r := createRouter(db, handler)

	reqBody, _ := json.Marshal(map[string]string{
		"username": "testuser",
		"password": "wrongpassword",
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBuffer(reqBody))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401, got %d", w.Code)
	}
}

func TestAuthHandler_Register(t *testing.T) {
	db := setupTestDB(t)
	tokenGen := jwt.NewTokenGenerator("test-secret", 1*time.Hour)
	handler := &AuthHandler{DB: db, tokenGen: tokenGen}

	createInviteCode(t, db)

	r := createRouter(db, handler)

	reqBody, _ := json.Marshal(map[string]string{
		"username": "newuser",
		"email":    "new@example.com",
		"password": "newpassword",
		"code":     "test-invite-code",
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewBuffer(reqBody))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d", w.Code)
		t.Logf("Response body: %s", w.Body.String())
	}

	var response AuthResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.Token == "" {
		t.Error("Expected token in response")
	}

	if response.User.Username != "newuser" {
		t.Errorf("Expected username newuser, got %s", response.User.Username)
	}
}

func TestAuthHandler_Register_InvalidInvite(t *testing.T) {
	db := setupTestDB(t)
	tokenGen := jwt.NewTokenGenerator("test-secret", 1*time.Hour)
	handler := &AuthHandler{DB: db, tokenGen: tokenGen}

	r := createRouter(db, handler)

	reqBody, _ := json.Marshal(map[string]string{
		"username": "newuser",
		"email":    "new@example.com",
		"password": "newpassword",
		"code":     "invalid-code",
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewBuffer(reqBody))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Expected status 403, got %d", w.Code)
	}
}

func TestAuthHandler_Me(t *testing.T) {
	db := setupTestDB(t)
	tokenGen := jwt.NewTokenGenerator("test-secret", 1*time.Hour)
	handler := &AuthHandler{DB: db, tokenGen: tokenGen}
	testUser := createTestUser(t, db)

	token, _ := tokenGen.GenerateToken(testUser.ID, testUser.Username, testUser.Role)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	// Manually set the user in context (simulating auth middleware)
	c.Set("user", testUser)
	c.Set("user_id", testUser.ID)
	c.Set("user_role", testUser.Role)

	c.Request, _ = http.NewRequest(http.MethodGet, "/api/auth/me", nil)
	c.Request.Header.Set("Authorization", "Bearer "+token)

	handler.Me(c)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response UserResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.Username != "testuser" {
		t.Errorf("Expected username testuser, got %s", response.Username)
	}
}

func TestRegisterValidation(t *testing.T) {
	db := setupTestDB(t)
	createInviteCode(t, db) // by host, host@example.com
	r := createRouter(db, NewAuthHandler(db, "test-secret", time.Hour))
	for _, tt := range []struct {
		username, email, password string
		want                      int
	}{
		{"Host", "a@example.com", "password123", http.StatusConflict},
		{"host ", "a@example.com", "password123", http.StatusBadRequest},
		{"h\u043est", "a@example.com", "password123", http.StatusBadRequest}, // a Cyrillic o
		{"someone", "HOST@example.com", "password123", http.StatusConflict},
		{"someone", "a@example.com", strings.Repeat("a", 73), http.StatusBadRequest},
		{"someone", "A@Example.com", strings.Repeat("a", 72), http.StatusCreated},
	} {
		body, _ := json.Marshal(map[string]string{"username": tt.username, "email": tt.email, "password": tt.password, "code": "test-invite-code"})
		if w := send(r, http.MethodPost, "/api/auth/register", string(body)); w.Code != tt.want {
			t.Errorf("%s %s: got %d %s, want %d", tt.username, tt.email, w.Code, w.Body, tt.want)
		}
	}
	if w := send(r, http.MethodPost, "/api/auth/login", `{"username":"SOMEONE","password":"`+strings.Repeat("a", 72)+`"}`); w.Code != http.StatusOK {
		t.Errorf("login in another case: got %d, want 200", w.Code)
	}
}

// The frontend signs out on a 401, so a database problem must not cause one.
func TestDatabaseProblemIsNot401(t *testing.T) {
	db := setupTestDB(t)
	user := createTestUser(t, db)
	r := createRouter(db, NewAuthHandler(db, "test-secret", time.Hour))
	auth := middleware.NewAuthMiddleware(db, "test-secret", time.Hour)
	r.GET("/protected", auth.JWTAuth(), func(c *gin.Context) { c.Status(http.StatusOK) })
	token, err := jwt.NewTokenGenerator("test-secret", time.Hour).GenerateToken(user.ID, user.Username, user.Role)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Errorf("protected route: got %d, want %d", w.Code, want)
		}
	}
	check(http.StatusOK)
	sqlDB, _ := db.DB()
	sqlDB.Close()
	check(http.StatusInternalServerError)
	if w := send(r, http.MethodPost, "/api/auth/login", `{"username":"testuser","password":"testpassword"}`); w.Code != http.StatusInternalServerError {
		t.Errorf("login: got %d, want 500", w.Code)
	}
}
