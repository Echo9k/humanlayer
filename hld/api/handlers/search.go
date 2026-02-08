package handlers

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/humanlayer/humanlayer/hld/store"
)

type SearchHandlers struct {
	store store.ConversationStore
}

func NewSearchHandlers(store store.ConversationStore) *SearchHandlers {
	return &SearchHandlers{
		store: store,
	}
}

// SearchSessionsRequest represents the request body for session search
type SearchSessionsRequest struct {
	Query string `json:"query" binding:"required"`
	Limit int    `json:"limit"`
}

// SearchSessionsResponse represents the response for session search
type SearchSessionsResponse struct {
	Results []SearchResultWithTags `json:"results"`
	Query   string                 `json:"query"`
	Total   int                    `json:"total"`
}

// SearchResultWithTags extends store.SearchResult with tags
type SearchResultWithTags struct {
	ID             string       `json:"id"`
	SessionName    string       `json:"session_name"`
	Summary        string       `json:"summary"`
	Snippet        string       `json:"snippet"`
	Rank           float64      `json:"rank"`
	Pinned         bool         `json:"pinned"`
	Archived       bool         `json:"archived"`
	Status         string       `json:"status"`
	CreatedAt      string       `json:"created_at"`
	LastActivityAt string       `json:"last_activity_at"`
	Tags           []*store.Tag `json:"tags"`
}

// HandleSearchSessions handles POST /api/v1/search/sessions
func (h *SearchHandlers) HandleSearchSessions(c *gin.Context) {
	var req SearchSessionsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "query is required"})
		return
	}

	// Validate and set default limit
	if req.Limit <= 0 {
		req.Limit = 20
	}
	if req.Limit > 50 {
		req.Limit = 50
	}

	// Call store's FTS search
	results, err := h.store.SearchSessionsFTS(c.Request.Context(), req.Query, req.Limit)
	if err != nil {
		slog.Error("Failed to search sessions",
			"error", err,
			"query", req.Query,
			"limit", req.Limit)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "search failed"})
		return
	}

	// Fetch tags for each result
	enrichedResults := make([]SearchResultWithTags, len(results))
	for i, result := range results {
		tags, err := h.store.GetSessionTags(c.Request.Context(), result.Session.ID)
		if err != nil {
			// Log error but continue with empty tags
			slog.Error("Failed to fetch tags for session",
				"session_id", result.Session.ID,
				"error", err)
			tags = []*store.Tag{}
		}

		enrichedResults[i] = SearchResultWithTags{
			ID:             result.Session.ID,
			SessionName:    result.Session.Query,
			Summary:        result.Session.Summary,
			Snippet:        result.Snippet,
			Rank:           result.Rank,
			Pinned:         result.Session.Pinned,
			Archived:       result.Session.Archived,
			Status:         result.Session.Status,
			CreatedAt:      result.Session.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			LastActivityAt: result.Session.LastActivityAt.Format("2006-01-02T15:04:05Z07:00"),
			Tags:           tags,
		}
	}

	c.JSON(http.StatusOK, SearchSessionsResponse{
		Results: enrichedResults,
		Query:   req.Query,
		Total:   len(enrichedResults),
	})
}
