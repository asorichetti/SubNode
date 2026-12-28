package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/asorichetti/subnode/backend/internal/models"
)

func send(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// seedPost creates an author, a node and a post, and returns their IDs.
func seedPost(t *testing.T, db *gorm.DB) (authorID, postID uuid.UUID) {
	t.Helper()
	author := models.User{ID: uuid.New(), Username: "author", Email: "author@example.com", Password: "x", Role: models.RoleMember}
	node := models.Node{ID: uuid.New(), HostID: author.ID, Name: "Node", Slug: "node"}
	post := models.Post{ID: uuid.New(), NodeID: node.ID, AuthorID: author.ID, Title: "Post"}
	for _, row := range []any{&author, &node, &post} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	return author.ID, post.ID
}

func asUser(id uuid.UUID, role models.UserRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("user_id", id)
		c.Set("user_role", role)
	}
}

func TestRegisterConcurrentInviteUse(t *testing.T) {
	db := setupTestDB(t)
	createInviteCode(t, db) // allows 5 uses
	r := createRouter(db, NewAuthHandler(db, "test-secret", time.Hour))

	codes := make([]int, 12)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = send(r, http.MethodPost, "/api/auth/register", fmt.Sprintf(
				`{"username":"user%d","email":"u%d@example.com","password":"password123","code":"test-invite-code"}`, i, i)).Code
		}(i)
	}
	wg.Wait()

	count := map[int]int{}
	for _, code := range codes {
		count[code]++
	}
	if count[http.StatusCreated] != 5 || count[http.StatusForbidden] != 7 {
		t.Errorf("got %v, want 5 created and 7 forbidden", count)
	}
}

// A signup that fails must give its invite use back.
func TestRegisterFailureKeepsInvite(t *testing.T) {
	db := setupTestDB(t)
	createInviteCode(t, db)
	failWrites(t, db, "users")
	r := createRouter(db, NewAuthHandler(db, "test-secret", time.Hour))

	w := send(r, http.MethodPost, "/api/auth/register", `{"username":"newuser","email":"n@example.com","password":"password123","code":"test-invite-code"}`)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("got %d, want 500", w.Code)
	}
	var uses int
	db.Raw("SELECT uses FROM invite_codes").Scan(&uses)
	if uses != 0 {
		t.Errorf("uses = %d, want 0", uses)
	}
}

// failWrites makes inserts into a table fail from now on.
func failWrites(t *testing.T, db *gorm.DB, table string) {
	t.Helper()
	if err := db.Callback().Create().Before("gorm:create").Register("fail_"+table, func(tx *gorm.DB) {
		if tx.Statement.Table == table {
			tx.AddError(errors.New("test failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPostsHideAuthorEmail(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupTestDB(t)
	authorID, postID := seedPost(t, db)
	h := &PostHandler{DB: db}
	r := gin.New()
	r.GET("/nodes/:slug/posts", h.ListPosts)
	r.POST("/nodes/:slug/posts", asUser(authorID, models.RoleMember), h.CreatePost)
	r.GET("/posts/:id", h.GetPost)

	for name, w := range map[string]*httptest.ResponseRecorder{
		"list":   send(r, http.MethodGet, "/nodes/node/posts", ""),
		"get":    send(r, http.MethodGet, "/posts/"+postID.String(), ""),
		"create": send(r, http.MethodPost, "/nodes/node/posts", `{"title":"x"}`),
	} {
		if w.Code >= 300 || !strings.Contains(w.Body.String(), `"username":"author"`) {
			t.Errorf("%s: got %d %s, want a post with its author", name, w.Code, w.Body)
		}
		if strings.Contains(w.Body.String(), "email") {
			t.Errorf("%s: response includes the author's email", name)
		}
	}
}

func TestCreatePostURL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupTestDB(t)
	authorID, _ := seedPost(t, db)
	r := gin.New()
	r.POST("/nodes/:slug/posts", asUser(authorID, models.RoleMember), (&PostHandler{DB: db}).CreatePost)

	for url, want := range map[string]int{
		"https://example.com/a?b=c":     http.StatusCreated,
		"HTTP://example.com":            http.StatusCreated,
		"":                              http.StatusCreated,
		"javascript:alert(1)":           http.StatusBadRequest,
		"JavaScript://example.com/%0ax": http.StatusBadRequest,
		"data:text/html,x":              http.StatusBadRequest,
		"//example.com":                 http.StatusBadRequest,
		"https:///nohost":               http.StatusBadRequest,
		"https://e.com/" + strings.Repeat("a", 500): http.StatusBadRequest,
	} {
		if w := send(r, http.MethodPost, "/nodes/node/posts", fmt.Sprintf(`{"title":"x","url":%q}`, url)); w.Code != want {
			t.Errorf("%q: got %d, want %d", url, w.Code, want)
		}
	}
}

func TestDeleteAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name  string
		owner bool
		role  models.UserRole
		want  int
	}{
		{"owner", true, models.RoleMember, http.StatusOK},
		{"admin", false, models.RoleAdmin, http.StatusOK},
		{"other member", false, models.RoleMember, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupTestDB(t)
			userID, postID := seedPost(t, db)
			if !tt.owner {
				userID = uuid.New()
			}
			r := gin.New()
			r.Use(asUser(userID, tt.role))
			r.DELETE("/posts/:id", (&PostHandler{DB: db}).DeletePost)
			r.DELETE("/nodes/:slug", (&NodeHandler{DB: db}).DeleteNode)

			if w := send(r, http.MethodDelete, "/posts/"+postID.String(), ""); w.Code != tt.want {
				t.Errorf("post: got %d, want %d", w.Code, tt.want)
			}
			if w := send(r, http.MethodDelete, "/nodes/node", ""); w.Code != tt.want {
				t.Errorf("node: got %d, want %d", w.Code, tt.want)
			}
		})
	}
}
