package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/asorichetti/subnode/backend/internal/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
	maxPage         = 1_000_000
	maxTags         = 10
	maxTagLength    = 50
)

type PostHandler struct {
	DB *gorm.DB
}

type CreatePostRequest struct {
	Title string   `json:"title" binding:"required,min=1,max=300"`
	Body  string   `json:"body" binding:"omitempty"`
	URL   *string  `json:"url" binding:"omitempty,max=500"`
	Tags  []string `json:"tags"`
}

type PostResponse struct {
	ID        uuid.UUID      `json:"id"`
	NodeID    uuid.UUID      `json:"node_id"`
	NodeSlug  string         `json:"node_slug"`
	AuthorID  uuid.UUID      `json:"author_id"`
	Title     string         `json:"title"`
	Body      string         `json:"body"`
	URL       *string        `json:"url,omitempty"`
	VoteCount int            `json:"vote_count"`
	Author    AuthorResponse `json:"author"`
	Tags      []string       `json:"tags"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// newPostResponse needs the post's Node, Author and Tags to be loaded.
func newPostResponse(p models.Post) PostResponse {
	tags := make([]string, len(p.Tags))
	for i, tag := range p.Tags {
		tags[i] = tag.Name
	}
	slices.Sort(tags)
	return PostResponse{
		ID:        p.ID,
		NodeID:    p.NodeID,
		NodeSlug:  p.Node.Slug,
		AuthorID:  p.AuthorID,
		Title:     p.Title,
		Body:      p.Body,
		URL:       p.URL,
		VoteCount: p.VoteCount,
		Author:    newAuthorResponse(p.Author),
		Tags:      tags,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

type VoteRequest struct {
	Vote models.VoteType `json:"vote" binding:"required,oneof=up down"`
}

// CreatePost creates a new post in a node
func (h *PostHandler) CreatePost(c *gin.Context) {
	slug := c.Param("slug")
	authorID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Not authenticated"})
		return
	}

	// Check if node exists
	var node models.Node
	if err := h.DB.Where("slug = ?", slug).First(&node).Error; err != nil {
		lookupError(c, err, http.StatusNotFound, "Node not found")
		return
	}

	var req CreatePostRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Title must not be blank"})
		return
	}

	// An empty link is the same as none
	if req.URL != nil && *req.URL == "" {
		req.URL = nil
	}
	if req.URL != nil && !isWebURL(*req.URL) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "URL must be an http or https link"})
		return
	}

	tags, err := normalizeTags(req.Tags)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	post := models.Post{
		NodeID:   node.ID,
		AuthorID: authorID.(uuid.UUID),
		Title:    req.Title,
		Body:     req.Body,
		URL:      req.URL,
	}
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		// The node may be gone by now; if not, the lock keeps it until the end
		if err := tx.Clauses(clause.Locking{Strength: "KEY SHARE"}).Select("id").First(&models.Node{}, node.ID).Error; err != nil {
			return err
		}
		if err := tx.Create(&post).Error; err != nil {
			return err
		}
		if err := addTags(tx, post.ID, tags); err != nil {
			return err
		}
		return tx.Preload("Node").Preload("Author").Preload("Tags").First(&post, post.ID).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Node not found"})
		return
	}
	if err != nil {
		serverError(c, err, "Failed to create post")
		return
	}

	c.JSON(http.StatusCreated, newPostResponse(post))
}

// ListPosts returns posts for a node with pagination
func (h *PostHandler) ListPosts(c *gin.Context) {
	slug := c.Param("slug")

	// Get node
	var node models.Node
	if err := h.DB.Where("slug = ?", slug).First(&node).Error; err != nil {
		lookupError(c, err, http.StatusNotFound, "Node not found")
		return
	}

	page, pageErr := queryInt(c, "page", 1, maxPage)
	limit, limitErr := queryInt(c, "limit", defaultPageSize, maxPageSize)
	if err := errors.Join(pageErr, limitErr); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var posts []models.Post
	if err := h.DB.Where("node_id = ?", node.ID).
		Preload("Node").
		Preload("Author").
		Preload("Tags").
		Order("created_at DESC, id").
		Limit(limit).
		Offset((page - 1) * limit).
		Find(&posts).Error; err != nil {
		serverError(c, err, "Failed to fetch posts")
		return
	}

	response := make([]PostResponse, len(posts))
	for i, post := range posts {
		response[i] = newPostResponse(post)
	}

	c.JSON(http.StatusOK, response)
}

// queryInt reads a query parameter from 1 to max.
func queryInt(c *gin.Context, name string, defaultVal, max int) (int, error) {
	raw := c.Query(name)
	if raw == "" {
		return defaultVal, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > max {
		return 0, fmt.Errorf("%s must be a number from 1 to %d", name, max)
	}
	return n, nil
}

// findPost loads the post in the URL, or answers the request and returns false.
// An ID that isn't a UUID is an error to Postgres, not a missing row.
func findPost(c *gin.Context, db *gorm.DB) (models.Post, bool) {
	var post models.Post
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Post not found"})
		return post, false
	}
	if err := db.First(&post, id).Error; err != nil {
		lookupError(c, err, http.StatusNotFound, "Post not found")
		return post, false
	}
	return post, true
}

// GetPost returns a single post
func (h *PostHandler) GetPost(c *gin.Context) {
	post, ok := findPost(c, h.DB.Preload("Node").Preload("Author").Preload("Tags"))
	if !ok {
		return
	}
	c.JSON(http.StatusOK, newPostResponse(post))
}

// DeletePost deletes a post (author or admin only)
func (h *PostHandler) DeletePost(c *gin.Context) {
	userID, _ := c.Get("user_id")
	post, ok := findPost(c, h.DB)
	if !ok {
		return
	}

	// Check if user is author or admin
	userRole, _ := c.Get("user_role")
	isAdmin := userRole == models.RoleAdmin
	if post.AuthorID != userID && !isAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "Not authorized"})
		return
	}

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockPost(tx, post.ID); err != nil {
			return err
		}
		return deletePosts(tx, []uuid.UUID{post.ID})
	})
	if err != nil {
		lookupError(c, err, http.StatusNotFound, "Post not found")
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Post deleted"})
}

// deletePosts deletes posts and what belongs to them. ids is a list of post IDs
// or a query for them.
func deletePosts(tx *gorm.DB, ids any) error {
	comments := tx.Model(&models.Comment{}).Select("id").Where("post_id IN (?)", ids)
	for _, step := range []struct {
		row       any
		condition string
		arg       any
	}{
		{&models.Vote{}, "comment_id IN (?)", comments},
		{&models.Vote{}, "post_id IN (?)", ids},
		{&models.Comment{}, "post_id IN (?)", ids},
		{&models.PostTag{}, "post_id IN (?)", ids},
		{&models.Post{}, "id IN (?)", ids},
	} {
		if err := tx.Where(step.condition, step.arg).Delete(step.row).Error; err != nil {
			return err
		}
	}
	return nil
}

// lockPost makes other transactions that lock the post wait for this one.
// SQLite ignores the lock: it runs one transaction at a time anyway.
func lockPost(tx *gorm.DB, id uuid.UUID) error {
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&models.Post{}, id).Error
}

// VotePost records a vote. Repeating a vote removes it.
func (h *PostHandler) VotePost(c *gin.Context) {
	postID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Post not found"})
		return
	}
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Not authenticated"})
		return
	}
	var req VoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	message := ""
	var voteCount int
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		// The lock also makes the votes counted below complete
		if err := lockPost(tx, postID); err != nil {
			return err
		}

		var vote models.Vote
		err := tx.Where("user_id = ? AND post_id = ?", userID, postID).First(&vote).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			message = "Vote recorded"
			err = tx.Create(&models.Vote{UserID: userID.(uuid.UUID), PostID: &postID, VoteType: req.Vote}).Error
		case err != nil:
		case vote.VoteType == req.Vote:
			message = "Vote removed"
			err = tx.Delete(&vote).Error
		default:
			message = "Vote updated"
			err = tx.Model(&vote).Update("vote_type", req.Vote).Error
		}
		if err != nil {
			return err
		}
		voteCount, err = recountVotes(tx, postID)
		return err
	})
	if err != nil {
		lookupError(c, err, http.StatusNotFound, "Post not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": message, "vote_count": voteCount})
}

func recountVotes(tx *gorm.DB, postID uuid.UUID) (int, error) {
	var up, down int64
	if err := tx.Model(&models.Vote{}).Where("post_id = ? AND vote_type = ?", postID, models.VoteUp).Count(&up).Error; err != nil {
		return 0, err
	}
	if err := tx.Model(&models.Vote{}).Where("post_id = ? AND vote_type = ?", postID, models.VoteDown).Count(&down).Error; err != nil {
		return 0, err
	}
	count := int(up - down)
	// Not Update, which would mark the post as edited
	return count, tx.Model(&models.Post{}).Where("id = ?", postID).UpdateColumn("vote_count", count).Error
}

// isWebURL rejects links such as javascript: that would run in the reader's page.
func isWebURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// normalizeTags lower-cases the tags and drops empty and repeated ones.
func normalizeTags(raw []string) ([]string, error) {
	var tags []string
	for _, tag := range raw {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if len([]rune(tag)) > maxTagLength {
			return nil, fmt.Errorf("Tags can have at most %d characters", maxTagLength)
		}
		if tag != "" && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	if len(tags) > maxTags {
		return nil, fmt.Errorf("A post can have at most %d tags", maxTags)
	}
	// Posts that create the same tags at once must do it in the same order, or
	// they can wait for each other
	slices.Sort(tags)
	return tags, nil
}

// addTags creates the tags that don't exist yet and links them all to the post.
func addTags(tx *gorm.DB, postID uuid.UUID, names []string) error {
	if len(names) == 0 {
		return nil
	}
	newTags := make([]models.Tag, len(names))
	for i, name := range names {
		newTags[i].Name = name
	}
	if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "name"}}, DoNothing: true}).Create(&newTags).Error; err != nil {
		return err
	}
	var tags []models.Tag // with the IDs of those that did exist
	if err := tx.Where("name IN ?", names).Find(&tags).Error; err != nil {
		return err
	}
	links := make([]models.PostTag, len(tags))
	for i, tag := range tags {
		links[i] = models.PostTag{PostID: postID, TagID: tag.ID}
	}
	return tx.Create(&links).Error
}
