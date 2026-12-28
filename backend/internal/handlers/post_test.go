package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/asorichetti/subnode/backend/internal/models"
)

func contentRouter(db *gorm.DB, userID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(asUser(userID, models.RoleMember))
	posts, nodes := &PostHandler{DB: db}, &NodeHandler{DB: db}
	r.GET("/nodes/:slug/posts", posts.ListPosts)
	r.POST("/nodes/:slug/posts", posts.CreatePost)
	r.GET("/posts/:id", posts.GetPost)
	r.DELETE("/posts/:id", posts.DeletePost)
	r.POST("/posts/:id/vote", posts.VotePost)
	r.POST("/nodes", nodes.CreateNode)
	r.DELETE("/nodes/:slug", nodes.DeleteNode)
	return r
}

func count(t *testing.T, db *gorm.DB, table string) int64 {
	t.Helper()
	var n int64
	if err := db.Table(table).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func voteCount(t *testing.T, db *gorm.DB, postID uuid.UUID) int {
	t.Helper()
	var post models.Post
	if err := db.First(&post, postID).Error; err != nil {
		t.Fatal(err)
	}
	return post.VoteCount
}

func TestVoteToggle(t *testing.T) {
	db := setupTestDB(t)
	userID, postID := seedPost(t, db)
	r := contentRouter(db, userID)
	var before models.Post
	db.First(&before, postID)

	for i, step := range []struct {
		vote string
		want int
	}{{"up", 1}, {"down", -1}, {"down", 0}, {"up", 1}, {"up", 0}} {
		w := send(r, http.MethodPost, "/posts/"+postID.String()+"/vote", `{"vote":"`+step.vote+`"}`)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), fmt.Sprintf(`"vote_count":%d`, step.want)) {
			t.Errorf("step %d: got %d %s, want a count of %d", i, w.Code, w.Body, step.want)
		}
		if got := voteCount(t, db, postID); got != step.want {
			t.Errorf("step %d: stored count %d, want %d", i, got, step.want)
		}
	}

	var after models.Post
	db.First(&after, postID)
	if !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Error("voting marked the post as edited")
	}
}

func TestVoteConcurrently(t *testing.T) {
	db := setupTestDB(t)
	_, postID := seedPost(t, db)
	const users, votesEach = 5, 3 // an odd number of toggles leaves one vote

	var wg sync.WaitGroup
	for i := 0; i < users; i++ {
		user := models.User{Username: fmt.Sprint("voter", i), Email: fmt.Sprint(i, "@example.com"), Password: "x"}
		if err := db.Create(&user).Error; err != nil {
			t.Fatal(err)
		}
		r := contentRouter(db, user.ID)
		for j := 0; j < votesEach; j++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if w := send(r, http.MethodPost, "/posts/"+postID.String()+"/vote", `{"vote":"up"}`); w.Code != http.StatusOK {
					t.Errorf("got %d %s", w.Code, w.Body)
				}
			}()
		}
	}
	wg.Wait()
	if rows, stored := count(t, db, "votes"), voteCount(t, db, postID); rows != users || stored != users {
		t.Errorf("got %d votes and a count of %d, want %d", rows, stored, users)
	}
}

func TestVoteFailure(t *testing.T) {
	db := setupTestDB(t)
	userID, postID := seedPost(t, db)
	r := contentRouter(db, userID)
	for path, want := range map[string]int{
		"/posts/" + uuid.NewString() + "/vote": http.StatusNotFound,
		"/posts/nonsense/vote":                 http.StatusNotFound,
	} {
		if w := send(r, http.MethodPost, path, `{"vote":"up"}`); w.Code != want {
			t.Errorf("%s: got %d, want %d", path, w.Code, want)
		}
	}
	failWrites(t, db, "votes")
	if w := send(r, http.MethodPost, "/posts/"+postID.String()+"/vote", `{"vote":"up"}`); w.Code != http.StatusInternalServerError {
		t.Errorf("failed write: got %d, want 500", w.Code)
	}
}

func TestPostTags(t *testing.T) {
	db := setupTestDB(t)
	userID, _ := seedPost(t, db)
	r := contentRouter(db, userID)
	for i, tags := range []string{`["Go"," go ","web",""]`, `["web","sql"]`} {
		w := send(r, http.MethodPost, "/nodes/node/posts", `{"title":"x","tags":`+tags+`}`)
		var post PostResponse
		if err := json.Unmarshal(w.Body.Bytes(), &post); err != nil || w.Code != http.StatusCreated {
			t.Fatalf("got %d %s", w.Code, w.Body)
		}
		if want := [][]string{{"go", "web"}, {"sql", "web"}}[i]; !slices.Equal(post.Tags, want) || post.NodeSlug != "node" {
			t.Errorf("got tags %v in node %q, want %v in node", post.Tags, post.NodeSlug, want)
		}
	}
	if n := count(t, db, "tags"); n != 3 {
		t.Errorf("got %d tags, want 3", n)
	}
	for _, tags := range []string{`["` + strings.Repeat("a", 51) + `"]`, `["1","2","3","4","5","6","7","8","9","10","11"]`} {
		if w := send(r, http.MethodPost, "/nodes/node/posts", `{"title":"x","tags":`+tags+`}`); w.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", tags, w.Code)
		}
	}
}

func TestPostTitle(t *testing.T) {
	db := setupTestDB(t)
	userID, _ := seedPost(t, db)
	r := contentRouter(db, userID)
	if w := send(r, http.MethodPost, "/nodes/node/posts", `{"title":" \t "}`); w.Code != http.StatusBadRequest {
		t.Errorf("blank: got %d, want 400", w.Code)
	}
	if w := send(r, http.MethodPost, "/nodes/node/posts", `{"title":" a b "}`); !strings.Contains(w.Body.String(), `"title":"a b"`) {
		t.Errorf("got %s, want the title without spaces around it", w.Body)
	}
}

func TestListPostsPages(t *testing.T) {
	db := setupTestDB(t)
	userID, first := seedPost(t, db)
	var post models.Post
	db.First(&post, first)
	at := time.Now().UTC()
	for i := 0; i < 24; i++ { // all at the same time, so only the ID orders them
		if err := db.Create(&models.Post{NodeID: post.NodeID, AuthorID: userID, Title: "x", CreatedAt: at}).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := contentRouter(db, userID)
	seen := map[uuid.UUID]bool{}
	for page, want := range []int{10, 10, 5, 0} {
		w := send(r, http.MethodGet, fmt.Sprintf("/nodes/node/posts?limit=10&page=%d", page+1), "")
		var posts []PostResponse
		if err := json.Unmarshal(w.Body.Bytes(), &posts); err != nil || len(posts) != want {
			t.Errorf("page %d: got %d posts (%v), want %d", page+1, len(posts), err, want)
		}
		for _, p := range posts {
			seen[p.ID] = true
		}
	}
	if len(seen) != 25 {
		t.Errorf("saw %d different posts, want 25", len(seen))
	}
	for _, query := range []string{"page=0", "page=x", "limit=0", "limit=101", "page=99999999999999999999"} {
		if w := send(r, http.MethodGet, "/nodes/node/posts?"+query, ""); w.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", query, w.Code)
		}
	}
}

// A node or post is deleted with everything in it, and nothing else.
func TestDeleteWithContents(t *testing.T) {
	db := setupTestDB(t)
	userID, postID := seedPost(t, db)
	r := contentRouter(db, userID)
	if w := send(r, http.MethodPost, "/nodes/node/posts", `{"title":"second","tags":["go"]}`); w.Code != http.StatusCreated {
		t.Fatal(w.Body)
	}
	other := models.Node{HostID: userID, Name: "Other", Slug: "other"}
	db.Create(&other)
	kept := models.Post{NodeID: other.ID, AuthorID: userID, Title: "kept"}
	db.Create(&kept)
	for _, id := range []uuid.UUID{postID, kept.ID} {
		comment := models.Comment{PostID: id, AuthorID: userID, Body: "x"}
		db.Create(&comment)
		db.Create(&models.Comment{PostID: id, AuthorID: userID, ParentID: &comment.ID, Body: "reply"})
		db.Create(&models.Vote{UserID: userID, CommentID: &comment.ID, VoteType: models.VoteUp})
		db.Create(&models.Vote{UserID: userID, PostID: &id, VoteType: models.VoteUp})
	}
	db.Create(&models.Moderator{NodeID: other.ID, UserID: userID})

	check := func(when string, want map[string]int64) {
		t.Helper()
		for table, n := range want {
			if got := count(t, db, table); got != n {
				t.Errorf("%s: %d rows in %s, want %d", when, got, table, n)
			}
		}
	}
	check("before", map[string]int64{"nodes": 2, "posts": 3, "comments": 4, "votes": 4, "post_tags": 1})
	if w := send(r, http.MethodDelete, "/posts/"+postID.String(), ""); w.Code != http.StatusOK {
		t.Fatalf("post: got %d %s", w.Code, w.Body)
	}
	check("after the post", map[string]int64{"nodes": 2, "posts": 2, "comments": 2, "votes": 2, "post_tags": 1})
	if w := send(r, http.MethodDelete, "/nodes/node", ""); w.Code != http.StatusOK {
		t.Fatalf("node: got %d %s", w.Code, w.Body)
	}
	check("after the node", map[string]int64{"nodes": 1, "posts": 1, "comments": 2, "votes": 2, "post_tags": 0, "moderators": 1})
}

func TestCreateNodeNames(t *testing.T) {
	db := setupTestDB(t)
	userID, _ := seedPost(t, db)
	r := contentRouter(db, userID)
	for _, tt := range []struct {
		name string
		want int
	}{
		{"Go & Web", http.StatusCreated},
		{"go  web", http.StatusConflict},
		{"日本語", http.StatusBadRequest},
		{" - ", http.StatusBadRequest},
	} {
		if w := send(r, http.MethodPost, "/nodes", fmt.Sprintf(`{"name":%q}`, tt.name)); w.Code != tt.want {
			t.Errorf("%q: got %d %s, want %d", tt.name, w.Code, w.Body, tt.want)
		}
	}
}

// Postgres rejects this text; SQLite stores it or finds nothing.
func TestUnusualText(t *testing.T) {
	db := setupTestDB(t)
	userID, _ := seedPost(t, db)
	r := contentRouter(db, userID)
	for _, w := range []*httptest.ResponseRecorder{
		send(r, http.MethodGet, "/nodes/%00/posts", ""),
		send(r, http.MethodGet, "/nodes/%ff/posts", ""),
		send(r, http.MethodPost, "/nodes/node/posts", `{"title":"a\u0000b"}`),
		send(r, http.MethodPost, "/nodes", `{"name":"a\u0000b"}`),
	} {
		if w.Code >= 500 {
			t.Errorf("got %d %s", w.Code, w.Body)
		}
	}
}

func TestPostWhileNodeIsDeleted(t *testing.T) {
	db := setupTestDB(t)
	userID, _ := seedPost(t, db)
	r := contentRouter(db, userID)
	for i := 0; i < 10; i++ {
		slug := fmt.Sprint("n", i)
		if err := db.Create(&models.Node{HostID: userID, Name: slug, Slug: slug}).Error; err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		run := func(method, path, body string) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if w := send(r, method, path, body); w.Code >= 500 {
					t.Errorf("%s: got %d %s", method, w.Code, w.Body)
				}
			}()
		}
		for j := 0; j < 4; j++ {
			run(http.MethodPost, "/nodes/"+slug+"/posts", `{"title":"x"}`)
		}
		run(http.MethodDelete, "/nodes/"+slug, "")
		wg.Wait()
	}
}
