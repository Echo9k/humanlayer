package handlers

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/humanlayer/humanlayer/hld/store"
)

type TagHandlers struct {
	store store.ConversationStore
}

func NewTagHandlers(store store.ConversationStore) *TagHandlers {
	return &TagHandlers{
		store: store,
	}
}

// CreateTagRequest represents the request body for creating a tag
type CreateTagRequest struct {
	Name  string `json:"name" binding:"required"`
	Color string `json:"color"`
}

// TagsResponse represents a list of tags
type TagsResponse struct {
	Tags []*store.Tag `json:"tags"`
}

// PinResponse represents the response after toggling pin
type PinResponse struct {
	Pinned bool `json:"pinned"`
}

// HandleListTags handles GET /api/v1/tags
func (h *TagHandlers) HandleListTags(c *gin.Context) {
	tags, err := h.store.ListTags(c.Request.Context())
	if err != nil {
		slog.Error("Failed to list tags", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list tags"})
		return
	}

	c.JSON(http.StatusOK, TagsResponse{Tags: tags})
}

// HandleCreateTag handles POST /api/v1/tags
func (h *TagHandlers) HandleCreateTag(c *gin.Context) {
	var req CreateTagRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	// Normalize name
	name := strings.TrimSpace(strings.ToLower(req.Name))
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name cannot be empty"})
		return
	}

	// Generate color if not provided
	color := req.Color
	if color == "" {
		color = generateTagColor(name)
	}

	// Create tag
	tag, err := h.store.CreateTag(c.Request.Context(), name, color)
	if err != nil {
		// Check for unique constraint violation
		if strings.Contains(err.Error(), "UNIQUE constraint") {
			c.JSON(http.StatusConflict, gin.H{"error": "tag already exists"})
			return
		}
		slog.Error("Failed to create tag", "error", err, "name", name)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create tag"})
		return
	}

	c.JSON(http.StatusCreated, tag)
}

// HandleDeleteTag handles DELETE /api/v1/tags/:tagId
func (h *TagHandlers) HandleDeleteTag(c *gin.Context) {
	tagIDStr := c.Param("tagId")
	tagID, err := strconv.ParseInt(tagIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid tag ID"})
		return
	}

	err = h.store.DeleteTag(c.Request.Context(), tagID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "tag not found"})
			return
		}
		slog.Error("Failed to delete tag", "error", err, "tag_id", tagID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete tag"})
		return
	}

	c.Status(http.StatusNoContent)
}

// HandleAddTagToSession handles POST /api/v1/sessions/:id/tags/:tagId
func (h *TagHandlers) HandleAddTagToSession(c *gin.Context) {
	sessionID := c.Param("id")
	tagIDStr := c.Param("tagId")
	tagID, err := strconv.ParseInt(tagIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid tag ID"})
		return
	}

	err = h.store.AddTagToSession(c.Request.Context(), sessionID, tagID)
	if err != nil {
		slog.Error("Failed to add tag to session", "error", err, "session_id", sessionID, "tag_id", tagID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to add tag"})
		return
	}

	c.Status(http.StatusNoContent)
}

// HandleRemoveTagFromSession handles DELETE /api/v1/sessions/:id/tags/:tagId
func (h *TagHandlers) HandleRemoveTagFromSession(c *gin.Context) {
	sessionID := c.Param("id")
	tagIDStr := c.Param("tagId")
	tagID, err := strconv.ParseInt(tagIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid tag ID"})
		return
	}

	err = h.store.RemoveTagFromSession(c.Request.Context(), sessionID, tagID)
	if err != nil {
		slog.Error("Failed to remove tag from session", "error", err, "session_id", sessionID, "tag_id", tagID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to remove tag"})
		return
	}

	c.Status(http.StatusNoContent)
}

// HandleGetSessionTags handles GET /api/v1/sessions/:id/tags
func (h *TagHandlers) HandleGetSessionTags(c *gin.Context) {
	sessionID := c.Param("id")

	tags, err := h.store.GetSessionTags(c.Request.Context(), sessionID)
	if err != nil {
		slog.Error("Failed to get session tags", "error", err, "session_id", sessionID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get tags"})
		return
	}

	c.JSON(http.StatusOK, TagsResponse{Tags: tags})
}

// HandleTogglePin handles POST /api/v1/sessions/:id/pin
func (h *TagHandlers) HandleTogglePin(c *gin.Context) {
	sessionID := c.Param("id")

	err := h.store.TogglePinSession(c.Request.Context(), sessionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
			return
		}
		slog.Error("Failed to toggle pin", "error", err, "session_id", sessionID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to toggle pin"})
		return
	}

	// Fetch updated session to return new pin state
	session, err := h.store.GetSession(c.Request.Context(), sessionID)
	if err != nil {
		slog.Error("Failed to fetch session after pin toggle", "error", err, "session_id", sessionID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch updated session"})
		return
	}

	c.JSON(http.StatusOK, PinResponse{Pinned: session.Pinned})
}

// generateTagColor generates a deterministic color for a tag name
func generateTagColor(name string) string {
	palette := []string{
		"#93C5FD", "#86EFAC", "#FDE68A", "#FCA5A5",
		"#C4B5FD", "#F9A8D4", "#67E8F9", "#FDBA74",
		"#A5B4FC", "#6EE7B7", "#FCD34D", "#FDA4AF",
	}
	h := 0
	for _, c := range name {
		h = int(c) + ((h << 5) - h)
	}
	if h < 0 {
		h = -h
	}
	return palette[h%len(palette)]
}
