package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/asorichetti/subnode/backend/internal/config"
	"github.com/asorichetti/subnode/backend/internal/database"
	"github.com/asorichetti/subnode/backend/internal/jwt"
	"github.com/asorichetti/subnode/backend/internal/models"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// setupTestDB opens an in-memory database the way the server does.
func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := database.New(&config.Config{Database: config.DatabaseConfig{Driver: "sqlite", SQLitePath: ":memory:"}})
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	return db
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
