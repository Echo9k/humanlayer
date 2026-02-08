package handlers

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/humanlayer/humanlayer/hld/store"
)

type RPIHandlers struct {
	store store.ConversationStore
}

func NewRPIHandlers(store store.ConversationStore) *RPIHandlers {
	return &RPIHandlers{store: store}
}

// HandleUpdateRPIStage manually sets the RPI stage for a session (PUT /sessions/:id/rpi-stage)
func (h *RPIHandlers) HandleUpdateRPIStage(c *gin.Context) {
	sessionID := c.Param("id")

	var req struct {
		Stage string `json:"stage"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	// Validate stage
	validStages := map[string]bool{
		"research": true, "plan": true, "implement": true,
		"review": true, "complete": true,
	}
	if !validStages[req.Stage] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid stage, must be one of: research, plan, implement, review, complete"})
		return
	}

	// Manual override — source = "manual"
	if err := h.store.UpdateRPIStage(c.Request.Context(), sessionID, req.Stage, "manual"); err != nil {
		slog.Error("failed to update RPI stage", "session_id", sessionID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update RPI stage"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "stage": req.Stage, "source": "manual"})
}

// HandleDetectRPIStage triggers auto-detection of RPI stage (POST /sessions/:id/rpi-stage/detect)
func (h *RPIHandlers) HandleDetectRPIStage(c *gin.Context) {
	sessionID := c.Param("id")

	detectedStage, err := h.store.DetectAndUpdateRPIStage(c.Request.Context(), sessionID)
	if err != nil {
		slog.Error("failed to detect RPI stage", "session_id", sessionID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to detect RPI stage"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "stage": detectedStage})
}

// HandleResetRPIStageToAuto resets a manual override back to auto-detection (POST /sessions/:id/rpi-stage/reset)
func (h *RPIHandlers) HandleResetRPIStageToAuto(c *gin.Context) {
	sessionID := c.Param("id")

	// First, reset source to auto
	if err := h.store.UpdateRPIStage(c.Request.Context(), sessionID, "research", "auto"); err != nil {
		slog.Error("failed to reset RPI stage", "session_id", sessionID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to reset RPI stage"})
		return
	}

	// Then trigger auto-detection to set correct stage
	detectedStage, err := h.store.DetectAndUpdateRPIStage(c.Request.Context(), sessionID)
	if err != nil {
		slog.Error("failed to auto-detect after reset", "session_id", sessionID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to auto-detect after reset"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "stage": detectedStage, "source": "auto"})
}
