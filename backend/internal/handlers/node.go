package handlers

import (
	"net/http"
	"strings"
	"time"

	"github.com/asorichetti/subnode/backend/internal/database"
	"github.com/asorichetti/subnode/backend/internal/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type NodeHandler struct {
	DB *gorm.DB
}

type CreateNodeRequest struct {
	Name        string `json:"name" binding:"required,min=2,max=100"`
	Description string `json:"description" binding:"omitempty,max=500"`
	Rules       string `json:"rules" binding:"omitempty,max=2000"`
}

type NodeResponse struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Description string    `json:"description"`
	Rules       string    `json:"rules"`
	HostID      uuid.UUID `json:"host_id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CreateNode creates a new node (admin only)
func (h *NodeHandler) CreateNode(c *gin.Context) {
	hostID, _ := c.Get("user_id")
	var req CreateNodeRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Generate slug from name
	slug := generateSlug(req.Name)
	if slug == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Name must contain a letter a-z or a digit"})
		return
	}

	node := models.Node{
		Name:        req.Name,
		Slug:        slug,
		Description: req.Description,
		Rules:       req.Rules,
		HostID:      hostID.(uuid.UUID),
	}

	err := h.DB.Create(&node).Error
	if database.IsDuplicate(err) { // the slug is unique
		c.JSON(http.StatusConflict, gin.H{"error": "Node name already taken"})
		return
	}
	if err != nil {
		serverError(c, err, "Failed to create node")
		return
	}

	c.JSON(http.StatusCreated, NodeResponse{
		ID:          node.ID,
		Name:        node.Name,
		Slug:        node.Slug,
		Description: node.Description,
		Rules:       node.Rules,
		HostID:      node.HostID,
		CreatedAt:   node.CreatedAt,
		UpdatedAt:   node.UpdatedAt,
	})
}

// ListNodes returns all public nodes
func (h *NodeHandler) ListNodes(c *gin.Context) {
	var nodes []models.Node

	if err := h.DB.Order("created_at DESC").Find(&nodes).Error; err != nil {
		serverError(c, err, "Failed to fetch nodes")
		return
	}

	response := make([]NodeResponse, len(nodes))
	for i, node := range nodes {
		response[i] = NodeResponse{
			ID:          node.ID,
			Name:        node.Name,
			Slug:        node.Slug,
			Description: node.Description,
			Rules:       node.Rules,
			HostID:      node.HostID,
			CreatedAt:   node.CreatedAt,
			UpdatedAt:   node.UpdatedAt,
		}
	}

	c.JSON(http.StatusOK, response)
}

// GetNode returns a single node by slug
func (h *NodeHandler) GetNode(c *gin.Context) {
	slug := c.Param("slug")

	var node models.Node
	if err := h.DB.Where("slug = ?", slug).First(&node).Error; err != nil {
		lookupError(c, err, http.StatusNotFound, "Node not found")
		return
	}

	c.JSON(http.StatusOK, NodeResponse{
		ID:          node.ID,
		Name:        node.Name,
		Slug:        node.Slug,
		Description: node.Description,
		Rules:       node.Rules,
		HostID:      node.HostID,
		CreatedAt:   node.CreatedAt,
		UpdatedAt:   node.UpdatedAt,
	})
}

// DeleteNode deletes a node with everything in it (admin/host only)
func (h *NodeHandler) DeleteNode(c *gin.Context) {
	slug := c.Param("slug")
	userID, _ := c.Get("user_id")

	var node models.Node
	if err := h.DB.Where("slug = ?", slug).First(&node).Error; err != nil {
		lookupError(c, err, http.StatusNotFound, "Node not found")
		return
	}

	// Check if user is host or admin
	userRole, _ := c.Get("user_role")
	isAdmin := userRole == models.RoleAdmin
	if node.HostID != userID && !isAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "Not authorized"})
		return
	}

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		// Locked rows keep new posts, votes and comments out until the end
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&node, node.ID).Error; err != nil {
			return err
		}
		var postIDs []uuid.UUID
		if err := tx.Model(&models.Post{}).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("node_id = ?", node.ID).Order("id").Pluck("id", &postIDs).Error; err != nil {
			return err
		}
		if err := deletePosts(tx, tx.Model(&models.Post{}).Select("id").Where("node_id = ?", node.ID)); err != nil {
			return err
		}
		for _, member := range []any{&models.UserNode{}, &models.Moderator{}} {
			if err := tx.Where("node_id = ?", node.ID).Delete(member).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&node).Error
	})
	if err != nil {
		lookupError(c, err, http.StatusNotFound, "Node not found")
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Node deleted"})
}

// generateSlug creates a URL-friendly slug from a name
func generateSlug(name string) string {
	slug := strings.ToLower(name)
	slug = strings.ReplaceAll(slug, " ", "-")
	// Remove special characters
	for _, ch := range slug {
		if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-') {
			slug = strings.ReplaceAll(slug, string(ch), "")
		}
	}
	return strings.Trim(slug, "-")
}
