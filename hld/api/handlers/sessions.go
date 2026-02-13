package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	claudecode "github.com/humanlayer/humanlayer/claudecode-go"
	"github.com/humanlayer/humanlayer/hld/api"
	"github.com/humanlayer/humanlayer/hld/api/mapper"
	"github.com/humanlayer/humanlayer/hld/approval"
	"github.com/humanlayer/humanlayer/hld/config"
	"github.com/humanlayer/humanlayer/hld/internal/version"
	"github.com/humanlayer/humanlayer/hld/session"
	"github.com/humanlayer/humanlayer/hld/store"
	"github.com/sahilm/fuzzy"
	"gopkg.in/yaml.v3"
)

type SessionHandlers struct {
	manager         session.SessionManager
	store           store.ConversationStore
	approvalManager approval.Manager
	mapper          *mapper.Mapper
	version         string
	config          *config.Config
	sessionManager  session.SessionManager // Add reference to session manager for Claude status checks
}

// CommandFrontmatter represents the YAML frontmatter in command files
type CommandFrontmatter struct {
	Description string `yaml:"description,omitempty"`
	Model       string `yaml:"model,omitempty"`
}

// commandCacheEntry stores cached commands with an expiry time
type commandCacheEntry struct {
	commands map[string]api.SlashCommand
	expiry   time.Time
}

// Per-directory command cache with 60-second TTL
var (
	commandCache   = make(map[string]commandCacheEntry)
	commandCacheMu sync.RWMutex
)

func NewSessionHandlers(manager session.SessionManager, store store.ConversationStore, approvalManager approval.Manager) *SessionHandlers {
	return &SessionHandlers{
		manager:         manager,
		sessionManager:  manager,
		store:           store,
		approvalManager: approvalManager,
		mapper:          &mapper.Mapper{},
		version:         version.GetVersion(), // TODO(4): Add support for full point releases
	}
}

func NewSessionHandlersWithConfig(manager session.SessionManager, store store.ConversationStore, approvalManager approval.Manager, cfg *config.Config) *SessionHandlers {
	return &SessionHandlers{
		manager:         manager,
		sessionManager:  manager,
		store:           store,
		approvalManager: approvalManager,
		mapper:          &mapper.Mapper{},
		version:         version.GetVersion(),
		config:          cfg,
	}
}

// expandTilde expands ~ to the user's home directory
func expandTilde(path string) string {
	if len(path) > 0 && path[0] == '~' {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		if len(path) == 1 {
			return home
		}
		if path[1] == filepath.Separator {
			return filepath.Join(home, path[2:])
		}
		return filepath.Join(home, path[1:])
	}
	return path
}

// ValidateDirectory checks if a directory exists and returns its status
func (h *SessionHandlers) ValidateDirectory(ctx context.Context, req api.ValidateDirectoryRequestObject) (api.ValidateDirectoryResponseObject, error) {
	dirPath := req.Body.Path

	// Expand ~ to home directory if needed
	dirPath = expandTilde(dirPath)

	// Check if directory exists
	info, err := os.Stat(dirPath)
	if err != nil {
		if os.IsNotExist(err) {
			// Directory doesn't exist but can be created
			return api.ValidateDirectory200JSONResponse{
				Exists:       false,
				CanCreate:    ptr(true),
				ExpandedPath: dirPath,
			}, nil
		}
		// Other error (permissions, etc.)
		errorMsg := err.Error()
		return api.ValidateDirectory200JSONResponse{
			Exists:       false,
			CanCreate:    ptr(false),
			Error:        &errorMsg,
			ExpandedPath: dirPath,
		}, nil
	}

	// Path exists - check if it's a directory
	if !info.IsDir() {
		errorMsg := "Path exists but is not a directory"
		return api.ValidateDirectory200JSONResponse{
			Exists:       true,
			IsDirectory:  ptr(false),
			Error:        &errorMsg,
			ExpandedPath: dirPath,
		}, nil
	}

	return api.ValidateDirectory200JSONResponse{
		Exists:       true,
		IsDirectory:  ptr(true),
		ExpandedPath: dirPath,
	}, nil
}

// CreateDirectory creates a directory and any necessary parent directories
func (h *SessionHandlers) CreateDirectory(ctx context.Context, req api.CreateDirectoryRequestObject) (api.CreateDirectoryResponseObject, error) {
	dirPath := req.Body.Path

	// Expand ~ to home directory if needed
	dirPath = expandTilde(dirPath)

	// Create the directory with parent directories
	if err := os.MkdirAll(dirPath, 0755); err != nil {
		slog.Error("Failed to create directory",
			"path", dirPath,
			"error", err)
		return api.CreateDirectory500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code: "CREATE_DIRECTORY_FAILED",
				},
			},
		}, nil
	}

	slog.Info("Created directory",
		"path", dirPath)

	created := true
	return api.CreateDirectory200JSONResponse{
		Path:    &dirPath,
		Created: &created,
	}, nil
}

// ptr is a helper function to get a pointer to a value
func ptr[T any](v T) *T {
	return &v
}

// CreateSession implements POST /sessions
func (h *SessionHandlers) CreateSession(ctx context.Context, req api.CreateSessionRequestObject) (api.CreateSessionResponseObject, error) {
	// Build launch config with embedded Claude config
	config := session.LaunchSessionConfig{
		SessionConfig: claudecode.SessionConfig{
			Query:        req.Body.Query,
			MCPConfig:    h.mapper.MCPConfigFromAPI(req.Body.McpConfig),
			OutputFormat: claudecode.OutputStreamJSON, // Always use streaming JSON for monitoring
		},
	}

	// Handle CLI backend
	if req.Body.CliBackend != nil {
		config.CLIBackend = session.CLIBackend(*req.Body.CliBackend)
	}

	// Handle proxy configuration
	// Note: OpenAPI generates ProxyBaseUrl/ProxyApiKey (following JSON conventions)
	// but we map to ProxyBaseURL/ProxyAPIKey (following Go conventions for acronyms)
	if req.Body.ProxyEnabled != nil && *req.Body.ProxyEnabled {
		config.ProxyEnabled = true
		if req.Body.ProxyBaseUrl != nil {
			config.ProxyBaseURL = *req.Body.ProxyBaseUrl // Intentional: ProxyBaseUrl -> ProxyBaseURL
		}
		if req.Body.ProxyModelOverride != nil {
			config.ProxyModelOverride = *req.Body.ProxyModelOverride
		}
		if req.Body.ProxyApiKey != nil {
			config.ProxyAPIKey = *req.Body.ProxyApiKey // Intentional: ProxyApiKey -> ProxyAPIKey
		}
	}

	// Handle optional fields
	if req.Body.Title != nil {
		config.Title = *req.Body.Title
	}
	if req.Body.PermissionPromptTool != nil {
		config.PermissionPromptTool = *req.Body.PermissionPromptTool
	}
	if req.Body.WorkingDir != nil {
		config.WorkingDir = *req.Body.WorkingDir
	}
	if req.Body.MaxTurns != nil {
		config.MaxTurns = *req.Body.MaxTurns
	}
	if req.Body.SystemPrompt != nil {
		config.SystemPrompt = *req.Body.SystemPrompt
	}
	if req.Body.AppendSystemPrompt != nil {
		config.AppendSystemPrompt = *req.Body.AppendSystemPrompt
	}
	if req.Body.AllowedTools != nil {
		config.AllowedTools = *req.Body.AllowedTools
	}
	if req.Body.DisallowedTools != nil {
		config.DisallowedTools = *req.Body.DisallowedTools
	}
	if req.Body.AdditionalDirectories != nil {
		config.AdditionalDirectories = *req.Body.AdditionalDirectories
	}
	if req.Body.CustomInstructions != nil {
		config.CustomInstructions = *req.Body.CustomInstructions
	}
	if req.Body.Verbose != nil {
		config.Verbose = *req.Body.Verbose
	}
	if req.Body.AutoAcceptEdits != nil {
		config.AutoAcceptEdits = *req.Body.AutoAcceptEdits
	}
	if req.Body.DangerouslySkipPermissions != nil {
		config.DangerouslySkipPermissions = *req.Body.DangerouslySkipPermissions
		if req.Body.DangerouslySkipPermissionsTimeout != nil {
			config.DangerouslySkipPermissionsTimeout = req.Body.DangerouslySkipPermissionsTimeout
		}
	}

	// Parse model if provided
	if req.Body.Model != nil && *req.Body.Model != "" {
		if config.CLIBackend == session.CLIBackendGemini {
			// Gemini: pass model string through directly
			config.Model = claudecode.Model(*req.Body.Model)
		} else {
			// Claude: map to known model constants
			switch *req.Body.Model {
			case "opus":
				config.Model = claudecode.ModelOpus
			case "sonnet":
				config.Model = claudecode.ModelSonnet
			case "haiku":
				config.Model = claudecode.ModelHaiku
			default:
				// Let Claude decide the default
			}
		}
	}

	// Handle createDirectoryIfNotExists flag
	if req.Body.CreateDirectoryIfNotExists != nil && *req.Body.CreateDirectoryIfNotExists {
		config.CreateDirectoryIfNotExists = true
	}

	// Check for draft flag in request
	isDraft := req.Body.Draft != nil && *req.Body.Draft

	sess, err := h.manager.LaunchSession(ctx, config, isDraft)
	if err != nil {
		// Check if it's a directory not found error
		var dirNotFound *session.DirectoryNotFoundError
		if errors.As(err, &dirNotFound) {
			// Return special status code to indicate directory needs creation
			return api.CreateSession422JSONResponse{
				Error:            "directory_not_found",
				Message:          dirNotFound.Message,
				Path:             dirNotFound.Path,
				RequiresCreation: true,
			}, nil
		}

		// Check if it's a structured launch error
		var launchErr *session.LaunchError
		if errors.As(err, &launchErr) {
			slog.Warn("Session launch failed with structured error",
				"category", launchErr.Category,
				"message", launchErr.Message,
				"path", launchErr.Path,
				"recovery", launchErr.Recovery,
				"operation", "CreateSession",
			)
			slog.Debug("LaunchError metadata", "metadata", launchErr.Metadata)
			details := map[string]interface{}{
				"category": string(launchErr.Category),
				"recovery": launchErr.Recovery,
			}
			return api.CreateSession400JSONResponse{
				BadRequestJSONResponse: api.BadRequestJSONResponse{
					Error: api.ErrorDetail{
						Code:    string(launchErr.Category),
						Message: launchErr.Message,
						Details: &details,
					},
				},
			}, nil
		}

		slog.Error("Failed to launch session",
			"error", fmt.Sprintf("%v", err),
			"query", config.Query,
			"working_dir", config.WorkingDir,
			"operation", "CreateSession",
		)
		return api.CreateSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-1001",
					Message: err.Error(),
				},
			},
		}, nil
	}

	resp := api.CreateSessionResponse{}
	resp.Data.SessionId = sess.ID
	resp.Data.RunId = sess.RunID
	return api.CreateSession201JSONResponse(resp), nil
}

// ListSessions implements GET /sessions
func (h *SessionHandlers) ListSessions(ctx context.Context, req api.ListSessionsRequestObject) (api.ListSessionsResponseObject, error) {
	// NEW: leavesOnly parameter (renamed from leafOnly, default true)
	leavesOnly := true
	if req.Params.LeavesOnly != nil {
		leavesOnly = *req.Params.LeavesOnly
	}

	// NEW: filter parameter logic
	var filterType string
	if req.Params.Filter != nil {
		filterType = string(*req.Params.Filter)
	}
	// When filter is nil, return ALL sessions (no filtering)

	// Get all sessions from manager
	sessionInfos := h.manager.ListSessions()

	// Determine which sessions to use for counting
	var sessionsForCounting []session.Info

	if leavesOnly {
		// Build parent-to-children map
		childrenMap := make(map[string][]string)
		for _, s := range sessionInfos {
			if s.ParentSessionID != "" {
				childrenMap[s.ParentSessionID] = append(childrenMap[s.ParentSessionID], s.ID)
			}
		}

		// When leavesOnly, only count leaf sessions
		for _, s := range sessionInfos {
			if len(childrenMap[s.ID]) == 0 {
				// This is a leaf session
				sessionsForCounting = append(sessionsForCounting, s)
			}
		}
	} else {
		// When not leavesOnly, count all sessions
		sessionsForCounting = sessionInfos
	}

	// Calculate counts based on the appropriate set of sessions
	var normalCount, archivedCount, draftCount int
	for _, s := range sessionsForCounting {
		if s.Archived {
			archivedCount++
		} else if s.Status == session.StatusDraft {
			draftCount++
		} else if s.Status != session.StatusDiscarded {
			normalCount++
		}
	}

	// Apply filters for the returned list
	var filtered []session.Info

	for _, s := range sessionsForCounting {
		// Apply filter logic
		if !shouldIncludeSession(s, filterType) {
			continue
		}

		filtered = append(filtered, s)
	}

	// Sort by last activity (newest first)
	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].LastActivityAt.After(filtered[j].LastActivityAt)
	})

	// Convert to API sessions
	sessions := make([]api.Session, len(filtered))
	for i, info := range filtered {
		// Convert Info to store.Session for mapper
		storeSession := store.Session{
			ID:                                  info.ID,
			RunID:                               info.RunID,
			ClaudeSessionID:                     info.ClaudeSessionID,
			ParentSessionID:                     info.ParentSessionID,
			Status:                              string(info.Status),
			Query:                               info.Query,
			Summary:                             info.Summary,
			Title:                               info.Title,
			Model:                               info.Model,
			WorkingDir:                          info.WorkingDir,
			CLIBackend:                          info.CLIBackend,
			CreatedAt:                           info.StartTime,
			LastActivityAt:                      info.LastActivityAt,
			CompletedAt:                         info.EndTime,
			ErrorMessage:                        info.Error,
			AutoAcceptEdits:                     info.AutoAcceptEdits,
			DangerouslySkipPermissions:          info.DangerouslySkipPermissions,
			DangerouslySkipPermissionsExpiresAt: info.DangerouslySkipPermissionsExpiresAt,
			Archived:                            info.Archived,
			Reviewed:                            info.Reviewed,
			EditorState:                         info.EditorState,
			ProxyEnabled:                        info.ProxyEnabled,
			ProxyBaseURL:                        info.ProxyBaseURL,
			ProxyModelOverride:                  info.ProxyModelOverride,
			ProxyAPIKey:                         info.ProxyAPIKey,
		}

		// Copy result data if available
		if info.Result != nil {
			storeSession.CostUSD = &info.Result.CostUSD
			storeSession.DurationMS = &info.Result.DurationMS
		}

		sessions[i] = h.mapper.SessionToAPI(storeSession)
	}

	resp := api.SessionsResponse{
		Data: sessions,
		Counts: &struct {
			Archived *int `json:"archived,omitempty"`
			Draft    *int `json:"draft,omitempty"`
			Normal   *int `json:"normal,omitempty"`
		}{
			Normal:   &normalCount,
			Archived: &archivedCount,
			Draft:    &draftCount,
		},
	}
	return api.ListSessions200JSONResponse(resp), nil
}

// shouldIncludeSession helper function for filter logic
func shouldIncludeSession(s session.Info, filterType string) bool {
	switch filterType {
	case "normal":
		return !s.Archived && s.Status != session.StatusDraft && s.Status != session.StatusDiscarded
	case "archived":
		return s.Archived
	case "draft":
		return s.Status == session.StatusDraft && !s.Archived
	case "":
		// No filter specified - include ALL sessions
		return true
	default:
		// Unknown filter - include all (graceful degradation)
		return true
	}
}

// GetSession retrieves details for a specific session
func (h *SessionHandlers) GetSession(ctx context.Context, req api.GetSessionRequestObject) (api.GetSessionResponseObject, error) {
	session, err := h.store.GetSession(ctx, string(req.Id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.GetSession404JSONResponse{
				NotFoundJSONResponse: api.NotFoundJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-1002",
						Message: "Session not found",
					},
				},
			}, nil
		}
		slog.Error("Failed to get session",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "GetSession",
		)
		return api.GetSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4001",
					Message: err.Error(),
				},
			},
		}, nil
	}

	resp := api.SessionResponse{
		Data: h.mapper.SessionToAPI(*session),
	}
	return api.GetSession200JSONResponse(resp), nil
}

// UpdateSession updates session settings (auto-accept, archived status)
func (h *SessionHandlers) UpdateSession(ctx context.Context, req api.UpdateSessionRequestObject) (api.UpdateSessionResponseObject, error) {
	// Debug log incoming request
	// slog.Debug("UpdateSession called", "sessionId", req.Id, "body", req.Body)

	update := store.SessionUpdate{}

	// Update auto-accept if specified
	if req.Body.AutoAcceptEdits != nil {
		update.AutoAcceptEdits = req.Body.AutoAcceptEdits
	}

	// Update archived status if specified
	if req.Body.Archived != nil {
		update.Archived = req.Body.Archived
	}

	// Update reviewed status if specified
	if req.Body.Reviewed != nil {
		update.Reviewed = req.Body.Reviewed
	}

	// Update title if specified
	if req.Body.Title != nil {
		update.Title = req.Body.Title
	}

	// Handle status updates with validation
	if req.Body.Status != nil {
		// Fetch current session to validate transition
		sess, err := h.store.GetSession(ctx, string(req.Id))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return api.UpdateSession404JSONResponse{
					NotFoundJSONResponse: api.NotFoundJSONResponse{
						Error: api.ErrorDetail{
							Code:    "HLD-1002",
							Message: "Session not found",
						},
					},
				}, nil
			}
			slog.Error("Failed to get session for status update",
				"error", fmt.Sprintf("%v", err),
				"session_id", req.Id,
				"operation", "UpdateSession",
			)
			return api.UpdateSession500JSONResponse{
				InternalErrorJSONResponse: api.InternalErrorJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-4001",
						Message: err.Error(),
					},
				},
			}, nil
		}

		// Validate allowed transitions
		newStatus := string(*req.Body.Status)
		if !isValidStatusTransition(sess.Status, newStatus) {
			return api.UpdateSession400JSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-3001",
					Message: fmt.Sprintf("Invalid status transition from %s to %s", sess.Status, newStatus),
				},
			}, nil
		}

		update.Status = &newStatus
	}

	// Update dangerously skip permissions if specified
	if req.Body.DangerouslySkipPermissions != nil {
		update.DangerouslySkipPermissions = req.Body.DangerouslySkipPermissions
	}

	// Update dangerously skip permissions timeout if specified
	if req.Body.DangerouslySkipPermissionsTimeoutMs != nil {
		timeoutMs := *req.Body.DangerouslySkipPermissionsTimeoutMs
		if timeoutMs > 0 {
			// Store the timeout duration so we can recalculate the timer later (e.g., when launching a draft)
			update.DangerouslySkipPermissionsTimeoutMs = &timeoutMs

			// Convert milliseconds to time.Time
			expiresAt := time.Now().Add(time.Duration(timeoutMs) * time.Millisecond)
			expiresAtPtr := &expiresAt
			update.DangerouslySkipPermissionsExpiresAt = &expiresAtPtr
		} else {
			// Clear the expiration and timeout if timeout is 0
			var nilTime *time.Time
			var nilTimeout int64 = 0
			update.DangerouslySkipPermissionsExpiresAt = &nilTime
			update.DangerouslySkipPermissionsTimeoutMs = &nilTimeout
		}
	}

	// Update model if specified
	if req.Body.Model != nil {
		update.Model = req.Body.Model
	}
	if req.Body.ModelId != nil {
		update.ModelID = req.Body.ModelId
	}

	// Update proxy configuration if specified
	// Note: OpenAPI generates ProxyBaseUrl/ProxyApiKey (following JSON conventions)
	// but we map to ProxyBaseURL/ProxyAPIKey (following Go conventions for acronyms)
	if req.Body.ProxyEnabled != nil {
		update.ProxyEnabled = req.Body.ProxyEnabled
	}
	if req.Body.ProxyBaseUrl != nil {
		update.ProxyBaseURL = req.Body.ProxyBaseUrl // Intentional: ProxyBaseUrl -> ProxyBaseURL
	}
	if req.Body.ProxyModelOverride != nil {
		update.ProxyModelOverride = req.Body.ProxyModelOverride
	}
	if req.Body.ProxyApiKey != nil {
		update.ProxyAPIKey = req.Body.ProxyApiKey // Intentional: ProxyApiKey -> ProxyAPIKey
	}

	// Update additional directories if specified
	if req.Body.AdditionalDirectories != nil {
		// Convert to JSON string for storage
		dirJSON, err := json.Marshal(req.Body.AdditionalDirectories)
		if err == nil {
			dirStr := string(dirJSON)
			update.AdditionalDirectories = &dirStr
			slog.Info("Updating additional directories",
				"sessionId", req.Id,
				"directories", req.Body.AdditionalDirectories,
				"dirStr", dirStr)
		} else {
			slog.Error("Failed to marshal additional directories",
				"error", err,
				"directories", req.Body.AdditionalDirectories)
		}
	}

	// Update working directory if specified
	if req.Body.WorkingDir != nil {
		update.WorkingDir = req.Body.WorkingDir
		slog.Info("Updating working directory",
			"sessionId", req.Id,
			"workingDir", *req.Body.WorkingDir)
	}

	// Update CLI backend if specified
	if req.Body.CliBackend != nil {
		backend := string(*req.Body.CliBackend)
		update.CLIBackend = &backend
	}

	// Update editor state if specified
	if req.Body.EditorState != nil {
		update.EditorState = req.Body.EditorState
		// slog.Debug("Updating editor state",
		// 	"sessionId", req.Id,
		// 	"editorStateLength", len(*req.Body.EditorState))
	}

	err := h.manager.UpdateSessionSettings(ctx, string(req.Id), update)
	if err != nil {
		// Log the actual error for debugging
		slog.Error("UpdateSession error", "error", err, "sessionId", req.Id, "update", update)
		if errors.Is(err, sql.ErrNoRows) {
			return api.UpdateSession404JSONResponse{
				NotFoundJSONResponse: api.NotFoundJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-1002",
						Message: "Session not found",
					},
				},
			}, nil
		}
		slog.Error("Failed to update session settings",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "UpdateSession",
		)
		return api.UpdateSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4001",
					Message: err.Error(),
				},
			},
		}, nil
	}

	// Auto-approve pending approvals if bypass permissions was just enabled
	if req.Body.DangerouslySkipPermissions != nil && *req.Body.DangerouslySkipPermissions {
		// Get all pending approvals for this session
		pendingApprovals, err := h.approvalManager.GetPendingApprovals(ctx, string(req.Id))
		if err != nil {
			// Log error but don't fail the request
			slog.Error("Failed to get pending approvals for auto-approval",
				"error", err,
				"session_id", req.Id,
				"operation", "UpdateSession")
		} else {
			// Auto-approve each pending approval
			for _, approval := range pendingApprovals {
				err := h.approvalManager.ApproveToolCall(ctx, approval.ID, "Auto-approved due to bypass permissions", nil)
				if err != nil {
					// Log error but continue with other approvals
					slog.Error("Failed to auto-approve pending approval",
						"error", err,
						"approval_id", approval.ID,
						"session_id", req.Id,
						"operation", "UpdateSession")
				} else {
					slog.Info("Auto-approved pending approval due to bypass permissions",
						"approval_id", approval.ID,
						"session_id", req.Id,
						"operation", "UpdateSession")
				}
			}
		}
	}

	// Fetch updated session
	session, err := h.store.GetSession(ctx, string(req.Id))
	if err != nil {
		slog.Error("Failed to fetch updated session",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "UpdateSession",
		)
		return api.UpdateSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4001",
					Message: err.Error(),
				},
			},
		}, nil
	}

	resp := api.SessionResponse{
		Data: h.mapper.SessionToAPI(*session),
	}
	return api.UpdateSession200JSONResponse(resp), nil
}

// isValidStatusTransition validates if a status transition is allowed via PATCH
func isValidStatusTransition(currentStatus, newStatus string) bool {
	// Allow draft ↔ discarded transitions
	if currentStatus == store.SessionStatusDraft && newStatus == store.SessionStatusDiscarded {
		return true
	}
	if currentStatus == store.SessionStatusDiscarded && newStatus == store.SessionStatusDraft {
		return true
	}
	// Allow no-op (setting to same status)
	if currentStatus == newStatus {
		return true
	}
	// Disallow all other status changes via PATCH
	return false
}

// DeleteDraftSession deletes a draft session
func (h *SessionHandlers) DeleteDraftSession(ctx context.Context, req api.DeleteDraftSessionRequestObject) (api.DeleteDraftSessionResponseObject, error) {
	// Get the session and verify it's a draft
	sess, err := h.store.GetSession(ctx, string(req.Id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.DeleteDraftSession404JSONResponse{
				NotFoundJSONResponse: api.NotFoundJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-4007",
						Message: "Session not found",
					},
				},
			}, nil
		}
		slog.Error("Failed to get session for deletion",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "DeleteDraftSession",
		)
		return api.DeleteDraftSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4008",
					Message: err.Error(),
				},
			},
		}, nil
	}

	// Check if session is in draft state
	if sess.Status != store.SessionStatusDraft {
		return api.DeleteDraftSession400JSONResponse{
			Error: api.ErrorDetail{
				Code:    "HLD-4002",
				Message: "Can only delete draft sessions",
			},
		}, nil
	}

	// Mark session as discarded (effectively removing it from the active list)
	// We don't actually delete from the database, just mark as discarded
	discardedStatus := string(store.SessionStatusDiscarded)
	deletedMessage := "Draft session discarded"
	update := store.SessionUpdate{
		Status:       &discardedStatus,
		ErrorMessage: &deletedMessage,
	}

	err = h.store.UpdateSession(ctx, string(req.Id), update)
	if err != nil {
		slog.Error("Failed to mark draft session as discarded",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "DeleteDraftSession",
		)
		return api.DeleteDraftSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4009",
					Message: fmt.Sprintf("Failed to delete draft session: %v", err),
				},
			},
		}, nil
	}

	// Return 204 No Content on successful deletion
	return api.DeleteDraftSession204Response{}, nil
}

// HardDeleteEmptyDraftSession permanently deletes an empty draft or discarded session
func (h *SessionHandlers) HardDeleteEmptyDraftSession(ctx context.Context, req api.HardDeleteEmptyDraftSessionRequestObject) (api.HardDeleteEmptyDraftSessionResponseObject, error) {
	// Fetch session
	sess, err := h.store.GetSession(ctx, string(req.Id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.HardDeleteEmptyDraftSession404JSONResponse{
				NotFoundJSONResponse: api.NotFoundJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-1002",
						Message: "Session not found",
					},
				},
			}, nil
		}
		slog.Error("Failed to get session for hard delete",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "HardDeleteEmptyDraftSession",
		)
		return api.HardDeleteEmptyDraftSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4009",
					Message: err.Error(),
				},
			},
		}, nil
	}

	// Validate is draft or discarded
	if sess.Status != store.SessionStatusDraft && sess.Status != store.SessionStatusDiscarded {
		return api.HardDeleteEmptyDraftSession400JSONResponse{
			Error: api.ErrorDetail{
				Code:    "HLD-4010",
				Message: fmt.Sprintf("Can only hard delete draft or discarded sessions, current status: %s", sess.Status),
			},
		}, nil
	}

	// Validate session is empty
	if !isDraftEmpty(sess) {
		return api.HardDeleteEmptyDraftSession400JSONResponse{
			Error: api.ErrorDetail{
				Code:    "HLD-4011",
				Message: "Can only hard delete empty drafts - this session has content",
			},
		}, nil
	}

	// Perform hard delete
	err = h.store.HardDeleteSession(ctx, string(req.Id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Session was already deleted (race condition)
			return api.HardDeleteEmptyDraftSession404JSONResponse{
				NotFoundJSONResponse: api.NotFoundJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-1002",
						Message: "Session not found",
					},
				},
			}, nil
		}
		slog.Error("Failed to hard delete session",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "HardDeleteEmptyDraftSession",
		)
		return api.HardDeleteEmptyDraftSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4009",
					Message: err.Error(),
				},
			},
		}, nil
	}

	// Cleanup session images (best effort, don't fail on error)
	cleanupSessionImages(string(req.Id))

	return api.HardDeleteEmptyDraftSession204Response{}, nil
}

// cleanupSessionImages removes the image directory for a session
// This is best-effort - errors are logged but don't cause failure
func cleanupSessionImages(sessionID string) {
	home, err := os.UserHomeDir()
	if err != nil {
		slog.Warn("failed to get home directory for image cleanup",
			"error", err,
			"session_id", sessionID)
		return
	}

	imagesDir := filepath.Join(home, ".humanlayer", "images", sessionID)

	// Check if directory exists
	if _, err := os.Stat(imagesDir); os.IsNotExist(err) {
		// No images directory for this session, nothing to clean up
		return
	}

	// Remove the entire session images directory
	if err := os.RemoveAll(imagesDir); err != nil {
		slog.Warn("failed to cleanup session images",
			"error", err,
			"session_id", sessionID,
			"path", imagesDir)
		return
	}

	slog.Debug("cleaned up session images",
		"session_id", sessionID,
		"path", imagesDir)
}

// isDraftEmpty checks if a draft session has no meaningful content
func isDraftEmpty(sess *store.Session) bool {
	// Draft is empty if it has:
	// - No title (or default title)
	// - No query (or empty/whitespace query)
	// - Default model (or no model)
	// - No editor state (or empty editor state)

	hasTitle := sess.Title != "" && sess.Title != "Untitled"
	hasQuery := sess.Query != "" && strings.TrimSpace(sess.Query) != ""
	hasEditorState := sess.EditorState != nil && *sess.EditorState != "" && *sess.EditorState != "{}"
	hasNonDefaultModel := sess.Model != "" && sess.Model != "sonnet"

	// Empty if ALL of these are false
	return !hasTitle && !hasQuery && !hasEditorState && !hasNonDefaultModel
}

// LaunchDraftSession launches a draft session
func (h *SessionHandlers) LaunchDraftSession(ctx context.Context, req api.LaunchDraftSessionRequestObject) (api.LaunchDraftSessionResponseObject, error) {
	// Get the session and verify it's a draft
	sess, err := h.store.GetSession(ctx, string(req.Id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.LaunchDraftSession404JSONResponse{
				NotFoundJSONResponse: api.NotFoundJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-4003",
						Message: "Session not found",
					},
				},
			}, nil
		}
		slog.Error("Failed to get draft session for launch",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "LaunchDraftSession",
		)
		return api.LaunchDraftSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4004",
					Message: err.Error(),
				},
			},
		}, nil
	}

	// Check if session is in draft state
	if sess.Status != store.SessionStatusDraft {
		return api.LaunchDraftSession400JSONResponse{
			Error: api.ErrorDetail{
				Code:    "HLD-4001",
				Message: "Session is not in draft state",
			},
		}, nil
	}

	// If bypass permissions is enabled with a stored timeout duration, recalculate the expiration
	// time from now, so the timer starts when the draft is launched rather than when it was set
	if sess.DangerouslySkipPermissions && sess.DangerouslySkipPermissionsTimeoutMs != nil && *sess.DangerouslySkipPermissionsTimeoutMs > 0 {
		timeoutMs := *sess.DangerouslySkipPermissionsTimeoutMs

		// Recalculate expiration from now
		expiresAt := time.Now().Add(time.Duration(timeoutMs) * time.Millisecond)
		expiresAtPtr := &expiresAt

		// Update the session with the new expiration time
		update := store.SessionUpdate{
			DangerouslySkipPermissionsExpiresAt: &expiresAtPtr,
		}

		err = h.store.UpdateSession(ctx, string(req.Id), update)
		if err != nil {
			slog.Error("failed to update bypass permissions timer on draft launch",
				"session_id", req.Id,
				"error", err)
			// Don't fail the launch if timer update fails, but log it
		} else {
			slog.Info("recalculated bypass permissions timer on draft launch",
				"session_id", req.Id,
				"timeout_ms", timeoutMs)
		}
	}

	// Extract createDirectoryIfNotExists flag (default false)
	createDirectoryIfNotExists := false
	if req.Body.CreateDirectoryIfNotExists != nil {
		createDirectoryIfNotExists = *req.Body.CreateDirectoryIfNotExists
	}

	// Launch the draft session
	err = h.manager.LaunchDraftSession(ctx, string(req.Id), req.Body.Prompt, createDirectoryIfNotExists)
	if err != nil {
		// Check if it's a directory not found error
		var dirNotFound *session.DirectoryNotFoundError
		if errors.As(err, &dirNotFound) {
			// Return special status code to indicate directory needs creation
			return api.LaunchDraftSession422JSONResponse{
				Error:            "directory_not_found",
				Message:          dirNotFound.Message,
				Path:             dirNotFound.Path,
				RequiresCreation: true,
			}, nil
		}

		// Check if it's a structured launch error
		var launchErr *session.LaunchError
		if errors.As(err, &launchErr) {
			slog.Warn("Draft session launch failed with structured error",
				"category", launchErr.Category,
				"message", launchErr.Message,
				"session_id", req.Id,
				"operation", "LaunchDraftSession",
			)
			slog.Debug("LaunchError metadata", "metadata", launchErr.Metadata)
			details := map[string]interface{}{
				"category": string(launchErr.Category),
				"recovery": launchErr.Recovery,
			}
			return api.LaunchDraftSession400JSONResponse{
				Error: api.ErrorDetail{
					Code:    string(launchErr.Category),
					Message: launchErr.Message,
					Details: &details,
				},
			}, nil
		}

		slog.Error("Failed to launch draft session",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "LaunchDraftSession")
		return api.LaunchDraftSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4005",
					Message: fmt.Sprintf("Failed to launch draft session: %v", err),
				},
			},
		}, nil
	}

	// Fetch updated session to return
	updatedSession, err := h.store.GetSession(ctx, string(req.Id))
	if err != nil {
		slog.Error("Failed to get updated session after launch",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "LaunchDraftSession",
		)
		return api.LaunchDraftSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4006",
					Message: "Failed to get updated session after launch",
				},
			},
		}, nil
	}

	resp := api.SessionResponse{
		Data: h.mapper.SessionToAPI(*updatedSession),
	}
	return api.LaunchDraftSession200JSONResponse(resp), nil
}

// ContinueSession creates a new session that continues from an existing one
func (h *SessionHandlers) ContinueSession(ctx context.Context, req api.ContinueSessionRequestObject) (api.ContinueSessionResponseObject, error) {
	parentSession, err := h.store.GetSession(ctx, string(req.Id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.ContinueSession404JSONResponse{
				NotFoundJSONResponse: api.NotFoundJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-1002",
						Message: "Session not found",
					},
				},
			}, nil
		}
		slog.Error("Failed to get parent session for continuation",
			"error", fmt.Sprintf("%v", err),
			"parent_session_id", req.Id,
			"operation", "ContinueSession",
		)
		return api.ContinueSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4001",
					Message: err.Error(),
				},
			},
		}, nil
	}

	// Check if parent session is in draft state
	if parentSession.Status == store.SessionStatusDraft {
		return api.ContinueSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4003",
					Message: "Cannot continue from draft session",
				},
			},
		}, nil
	}

	// Build continue config
	continueConfig := session.ContinueSessionConfig{
		ParentSessionID: string(req.Id),
		Query:           req.Body.Query,
	}

	// Handle optional fields
	if req.Body.SystemPrompt != nil {
		continueConfig.SystemPrompt = *req.Body.SystemPrompt
	}
	if req.Body.AppendSystemPrompt != nil {
		continueConfig.AppendSystemPrompt = *req.Body.AppendSystemPrompt
	}
	if req.Body.PermissionPromptTool != nil {
		continueConfig.PermissionPromptTool = *req.Body.PermissionPromptTool
	}
	if req.Body.AllowedTools != nil {
		continueConfig.AllowedTools = *req.Body.AllowedTools
	}
	if req.Body.DisallowedTools != nil {
		continueConfig.DisallowedTools = *req.Body.DisallowedTools
	}
	if req.Body.CustomInstructions != nil {
		continueConfig.CustomInstructions = *req.Body.CustomInstructions
	}
	if req.Body.MaxTurns != nil {
		continueConfig.MaxTurns = *req.Body.MaxTurns
	}

	// Handle MCP config if provided
	if req.Body.McpConfig != nil {
		continueConfig.MCPConfig = h.mapper.MCPConfigFromAPI(req.Body.McpConfig)
	}

	result, err := h.manager.ContinueSession(ctx, continueConfig)
	if err != nil {
		slog.Error("Failed to continue session",
			"error", fmt.Sprintf("%v", err),
			"parent_session_id", req.Id,
			"query", req.Body.Query,
			"operation", "ContinueSession",
		)
		return api.ContinueSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4001",
					Message: err.Error(),
				},
			},
		}, nil
	}

	// Get the created session to get the claude session ID
	newSession, err := h.store.GetSession(ctx, result.ID)
	if err != nil {
		slog.Error("Failed to get created session details",
			"error", fmt.Sprintf("%v", err),
			"parent_session_id", req.Id,
			"new_session_id", result.ID,
			"operation", "ContinueSession",
		)
		return api.ContinueSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4001",
					Message: "Failed to get created session details",
				},
			},
		}, nil
	}

	resp := api.ContinueSessionResponse{}
	resp.Data.SessionId = result.ID
	resp.Data.RunId = result.RunID
	resp.Data.ClaudeSessionId = newSession.ClaudeSessionID
	resp.Data.ParentSessionId = string(req.Id)
	return api.ContinueSession201JSONResponse(resp), nil
}

// InterruptSession sends an interrupt signal to a running session
func (h *SessionHandlers) InterruptSession(ctx context.Context, req api.InterruptSessionRequestObject) (api.InterruptSessionResponseObject, error) {
	session, err := h.store.GetSession(ctx, string(req.Id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.InterruptSession404JSONResponse{
				NotFoundJSONResponse: api.NotFoundJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-1002",
						Message: "Session not found",
					},
				},
			}, nil
		}
		slog.Error("Failed to get session for interrupt",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "InterruptSession",
		)
		return api.InterruptSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4001",
					Message: err.Error(),
				},
			},
		}, nil
	}

	if session.Status != "running" {
		return api.InterruptSession400JSONResponse{
			Error: api.ErrorDetail{
				Code:    "HLD-3001",
				Message: fmt.Sprintf("Cannot interrupt session in status: %s", session.Status),
			},
		}, nil
	}

	err = h.manager.InterruptSession(ctx, string(req.Id))
	if err != nil {
		slog.Error("Failed to interrupt session",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "InterruptSession",
		)
		return api.InterruptSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4001",
					Message: err.Error(),
				},
			},
		}, nil
	}

	resp := api.InterruptSessionResponse{}
	resp.Data.Success = true
	resp.Data.SessionId = string(req.Id)
	resp.Data.Status = api.InterruptSessionResponseDataStatusInterrupting
	return api.InterruptSession200JSONResponse(resp), nil
}

// GetSessionMessages retrieves conversation history for a session
func (h *SessionHandlers) GetSessionMessages(ctx context.Context, req api.GetSessionMessagesRequestObject) (api.GetSessionMessagesResponseObject, error) {
	events, err := h.store.GetSessionConversation(ctx, string(req.Id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.GetSessionMessages404JSONResponse{
				NotFoundJSONResponse: api.NotFoundJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-1002",
						Message: "Session not found",
					},
				},
			}, nil
		}
		slog.Error("Failed to get session conversation",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "GetSessionMessages",
		)
		return api.GetSessionMessages500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4001",
					Message: err.Error(),
				},
			},
		}, nil
	}

	// Convert to API events
	apiEvents := make([]api.ConversationEvent, len(events))
	for i, event := range events {
		apiEvents[i] = h.mapper.ConversationEventToAPI(*event)
	}

	return api.GetSessionMessages200JSONResponse{
		Data: apiEvents,
	}, nil
}

// GetSessionSnapshots retrieves file snapshots for a session
func (h *SessionHandlers) GetSessionSnapshots(ctx context.Context, req api.GetSessionSnapshotsRequestObject) (api.GetSessionSnapshotsResponseObject, error) {
	// Verify session exists
	_, err := h.store.GetSession(ctx, string(req.Id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.GetSessionSnapshots404JSONResponse{
				NotFoundJSONResponse: api.NotFoundJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-1002",
						Message: "Session not found",
					},
				},
			}, nil
		}
		slog.Error("Failed to verify session exists for snapshots",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "GetSessionSnapshots",
		)
		return api.GetSessionSnapshots500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4001",
					Message: err.Error(),
				},
			},
		}, nil
	}

	snapshots, err := h.store.GetFileSnapshots(ctx, string(req.Id))
	if err != nil {
		slog.Error("Failed to get file snapshots",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "GetSessionSnapshots",
		)
		return api.GetSessionSnapshots500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4001",
					Message: err.Error(),
				},
			},
		}, nil
	}

	return api.GetSessionSnapshots200JSONResponse{
		Data: h.mapper.SnapshotsToAPI(snapshots),
	}, nil
}

// BulkArchiveSessions archives or unarchives multiple sessions
func (h *SessionHandlers) BulkArchiveSessions(ctx context.Context, req api.BulkArchiveSessionsRequestObject) (api.BulkArchiveSessionsResponseObject, error) {
	if len(req.Body.SessionIds) == 0 {
		return api.BulkArchiveSessions400JSONResponse{
			BadRequestJSONResponse: api.BadRequestJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-3001",
					Message: "session_ids must not be empty",
				},
			},
		}, nil
	}

	var failedSessions []string
	for _, sessionID := range req.Body.SessionIds {
		update := store.SessionUpdate{
			Archived: &req.Body.Archived,
		}
		err := h.store.UpdateSession(ctx, sessionID, update)
		if err != nil {
			failedSessions = append(failedSessions, sessionID)
		}
	}

	// Return 207 for partial success
	if len(failedSessions) > 0 {
		return api.BulkArchiveSessions207JSONResponse{
			Data: struct {
				FailedSessions *[]string `json:"failed_sessions,omitempty"`
				Success        bool      `json:"success"`
			}{
				Success:        false,
				FailedSessions: &failedSessions,
			},
		}, nil
	}

	return api.BulkArchiveSessions200JSONResponse{
		Data: struct {
			FailedSessions *[]string `json:"failed_sessions,omitempty"`
			Success        bool      `json:"success"`
		}{
			Success: true,
		},
	}, nil
}

// BulkRestoreDrafts restores multiple discarded draft sessions back to draft status
func (h *SessionHandlers) BulkRestoreDrafts(ctx context.Context, req api.BulkRestoreDraftsRequestObject) (api.BulkRestoreDraftsResponseObject, error) {
	if req.Body == nil || len(req.Body.SessionIds) == 0 {
		return api.BulkRestoreDrafts400JSONResponse{
			BadRequestJSONResponse: api.BadRequestJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-3002",
					Message: "session_ids is required and must not be empty",
				},
			},
		}, nil
	}

	var failedSessions []string
	for _, sessionID := range req.Body.SessionIds {
		// First check if session exists and is in discarded state
		sess, err := h.store.GetSession(ctx, sessionID)
		if err != nil {
			failedSessions = append(failedSessions, sessionID)
			continue
		}

		if sess.Status != store.SessionStatusDiscarded {
			failedSessions = append(failedSessions, sessionID)
			continue
		}

		draftStatus := string(store.SessionStatusDraft)
		update := store.SessionUpdate{
			Status: &draftStatus,
		}
		if err := h.store.UpdateSession(ctx, sessionID, update); err != nil {
			failedSessions = append(failedSessions, sessionID)
		}
	}

	if len(failedSessions) > 0 {
		return api.BulkRestoreDrafts207JSONResponse{
			Data: struct {
				FailedSessions *[]string `json:"failed_sessions,omitempty"`
				Success        bool      `json:"success"`
			}{
				Success:        false,
				FailedSessions: &failedSessions,
			},
		}, nil
	}

	return api.BulkRestoreDrafts200JSONResponse{
		Data: struct {
			FailedSessions *[]string `json:"failed_sessions,omitempty"`
			Success        bool      `json:"success"`
		}{
			Success: true,
		},
	}, nil
}

// GetRecentPaths retrieves recently used working directories
func (h *SessionHandlers) GetRecentPaths(ctx context.Context, req api.GetRecentPathsRequestObject) (api.GetRecentPathsResponseObject, error) {
	limit := 20
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}

	paths, err := h.store.GetRecentWorkingDirs(ctx, limit)
	if err != nil {
		slog.Error("Failed to get recent working directories",
			"error", fmt.Sprintf("%v", err),
			"limit", limit,
			"operation", "GetRecentPaths",
		)
		return api.GetRecentPaths500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4001",
					Message: err.Error(),
				},
			},
		}, nil
	}

	return api.GetRecentPaths200JSONResponse{
		Data: h.mapper.RecentPathsToAPI(paths),
	}, nil
}

// GetHealth returns the health status of the daemon
func (h *SessionHandlers) GetHealth(ctx context.Context, req api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	// Check Claude availability
	claudeAvailable := h.sessionManager.IsClaudeAvailable()
	claudePath := h.sessionManager.GetClaudeBinaryPath()

	// Check Claude version if available
	var claudeVersion *string
	var versionError *string
	if claudeAvailable {
		if version, err := h.sessionManager.GetClaudeVersion(); err != nil {
			versionErrorMsg := err.Error()
			versionError = &versionErrorMsg
			slog.Warn("Failed to get Claude version", "error", err, "path", claudePath)
		} else {
			claudeVersion = &version
			slog.Debug("Claude version retrieved", "version", version, "path", claudePath)
		}
	}

	// Determine overall status
	overallStatus := api.Ok
	if !claudeAvailable {
		overallStatus = api.Degraded
	}

	// Build response
	response := api.GetHealth200JSONResponse{
		Status:  overallStatus,
		Version: h.version,
	}

	// Always add dependencies to show Claude status
	claudeInfo := struct {
		Available    bool    `json:"available"`
		Error        *string `json:"error"`
		Path         *string `json:"path"`
		Version      *string `json:"version"`
		VersionError *string `json:"version_error"`
	}{
		Available:    claudeAvailable,
		Version:      claudeVersion,
		VersionError: versionError,
	}

	if claudePath != "" {
		claudeInfo.Path = &claudePath
	}

	if !claudeAvailable {
		errorMsg := "Claude binary not found in PATH or common locations"
		claudeInfo.Error = &errorMsg
	}

	response.Dependencies = &struct {
		Claude *struct {
			Available    bool    `json:"available"`
			Error        *string `json:"error"`
			Path         *string `json:"path"`
			Version      *string `json:"version"`
			VersionError *string `json:"version_error"`
		} `json:"claude,omitempty"`
	}{
		Claude: &claudeInfo,
	}

	return response, nil
}

// GetConfig retrieves the current daemon configuration
func (h *SessionHandlers) GetConfig(ctx context.Context, req api.GetConfigRequestObject) (api.GetConfigResponseObject, error) {
	detectedPath := h.sessionManager.GetClaudeBinaryPath()
	return api.GetConfig200JSONResponse{
		ClaudePath:         h.sessionManager.GetClaudePath(),
		ClaudeDetectedPath: &detectedPath,
		ClaudeAvailable:    h.sessionManager.IsClaudeAvailable(),
	}, nil
}

// UpdateConfig updates daemon runtime configuration
func (h *SessionHandlers) UpdateConfig(ctx context.Context, req api.UpdateConfigRequestObject) (api.UpdateConfigResponseObject, error) {
	if req.Body.ClaudePath != nil {
		// Update session manager's Claude path
		h.sessionManager.UpdateClaudePath(*req.Body.ClaudePath)

		// Persist to config file for next startup
		if err := h.persistClaudePath(*req.Body.ClaudePath); err != nil {
			slog.Error("failed to persist Claude path", "error", err)
			// Continue anyway - at least update in-memory
		}

		// Check if Claude is available at new path
		available := h.sessionManager.IsClaudeAvailable()
		detectedPath := h.sessionManager.GetClaudeBinaryPath()

		return api.UpdateConfig200JSONResponse{
			ClaudePath:         *req.Body.ClaudePath,
			ClaudeDetectedPath: &detectedPath,
			ClaudeAvailable:    available,
		}, nil
	}

	detectedPath := h.sessionManager.GetClaudeBinaryPath()
	return api.UpdateConfig200JSONResponse{
		ClaudePath:         h.sessionManager.GetClaudePath(),
		ClaudeDetectedPath: &detectedPath,
		ClaudeAvailable:    h.sessionManager.IsClaudeAvailable(),
	}, nil
}

// persistClaudePath persists Claude path to config file
func (h *SessionHandlers) persistClaudePath(path string) error {
	if h.config == nil {
		return fmt.Errorf("config not available")
	}

	// Update the config struct
	h.config.ClaudePath = path

	// Save to file
	if err := config.Save(h.config); err != nil {
		slog.Error("failed to persist Claude path to config", "path", path, "error", err)
		return fmt.Errorf("failed to save config: %w", err)
	}

	slog.Info("persisted Claude path to config", "path", path)
	return nil
}

// GetDebugInfo returns debug information about the daemon
func (h *SessionHandlers) GetDebugInfo(ctx context.Context, req api.GetDebugInfoRequestObject) (api.GetDebugInfoResponseObject, error) {
	stats := make(map[string]int64)
	var size int64
	var lastModified *time.Time

	// Get database path from config if available
	dbPath := ""
	if h.config != nil {
		dbPath = h.config.DatabasePath
	}

	// Get file stats if path is available and not in-memory
	if dbPath != "" && dbPath != ":memory:" {
		if fileInfo, err := os.Stat(dbPath); err == nil {
			size = fileInfo.Size()
			modTime := fileInfo.ModTime()
			lastModified = &modTime
		}
	}

	// Get table counts from the store
	if sqliteStore, ok := h.store.(*store.SQLiteStore); ok {
		// Get session count
		if count, err := sqliteStore.GetSessionCount(ctx); err == nil {
			stats["sessions"] = int64(count)
		}

		// Get approval count
		if count, err := sqliteStore.GetApprovalCount(ctx); err == nil {
			stats["approvals"] = int64(count)
		}

		// Get event count
		if count, err := sqliteStore.GetEventCount(ctx); err == nil {
			stats["events"] = int64(count)
		}
	}

	response := api.GetDebugInfo200JSONResponse{
		Path:       dbPath,
		Size:       size,
		TableCount: 5, // We have 5 tables: sessions, conversation_events, approvals, mcp_servers, schema_version
		Stats:      stats,
		CliCommand: config.DefaultCLICommand,
	}

	if lastModified != nil {
		response.LastModified = lastModified
	}

	return response, nil
}

// GetSlashCommands retrieves available slash commands for a working directory
func (h *SessionHandlers) GetSlashCommands(ctx context.Context, req api.GetSlashCommandsRequestObject) (api.GetSlashCommandsResponseObject, error) {
	// Dereference working_dir pointer (now optional)
	var workingDir string
	if req.Params.WorkingDir != nil {
		workingDir = *req.Params.WorkingDir
	}

	// Determine which directories to search
	var dirsToSearch []string
	if workingDir == "" {
		// Aggregation mode: get recent working directories
		recentPaths, err := h.store.GetRecentWorkingDirs(ctx, 10)
		if err != nil {
			slog.Warn("Failed to get recent working directories",
				"error", fmt.Sprintf("%v", err),
				"operation", "GetSlashCommands",
			)
			// Continue with empty list - will only show global commands
		}
		for _, rp := range recentPaths {
			dirsToSearch = append(dirsToSearch, rp.Path)
		}
	} else {
		// Single directory mode (backward compatible)
		dirsToSearch = []string{workingDir}
	}

	// Build command directory paths

	// Respect CLAUDE_CONFIG_DIR for global commands
	configDir := os.Getenv("CLAUDE_CONFIG_DIR")
	if configDir == "" {
		// Fall back to default Claude Code location
		homeDir, err := os.UserHomeDir()
		if err == nil {
			configDir = filepath.Join(homeDir, ".config", "claude-code")
		}
	}
	globalCommandsDir := filepath.Join(expandTilde(configDir), "commands")

	// Use a map to track commands and handle deduplication
	// Key is command name, value is the command with source
	commandMap := make(map[string]api.SlashCommand)

	// Helper function to discover commands from a directory and return them
	discoverCommandsInDir := func(dir string, source api.SlashCommandSource) map[string]api.SlashCommand {
		result := make(map[string]api.SlashCommand)
		if dir == "" {
			return result
		}

		_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				// Directory might not exist, that's ok
				return nil
			}

			if !d.IsDir() && strings.HasSuffix(path, ".md") {
				// Convert path to command name with colon convention
				relPath, _ := filepath.Rel(dir, path)
				commandName := strings.TrimSuffix(relPath, ".md")

				// Convert path separators to colons
				commandName = strings.ReplaceAll(commandName, string(filepath.Separator), ":")
				fullCommandName := "/" + commandName

				// Read file content to extract frontmatter
				var description, model string
				content, err := os.ReadFile(path)
				if err == nil {
					// Extract YAML frontmatter (between --- markers)
					frontmatterRegex := regexp.MustCompile(`(?s)^---\n(.+?)\n---`)
					matches := frontmatterRegex.FindSubmatch(content)
					if len(matches) >= 2 {
						var frontmatter CommandFrontmatter
						if err := yaml.Unmarshal(matches[1], &frontmatter); err == nil {
							description = frontmatter.Description
							model = frontmatter.Model
						}
					}
				}

				result[fullCommandName] = api.SlashCommand{
					Name:        fullCommandName,
					Source:      source,
					Description: &description,
					Model:       &model,
				}
			}

			return nil
		})

		return result
	}

	// Helper function to get commands from cache or discover them
	getCommandsForDir := func(dir string, source api.SlashCommandSource) map[string]api.SlashCommand {
		cacheKey := dir
		commandCacheMu.RLock()
		entry, exists := commandCache[cacheKey]
		commandCacheMu.RUnlock()

		// Check if cache is valid
		if exists && time.Now().Before(entry.expiry) {
			return entry.commands
		}

		// Cache miss or expired - discover commands
		localCommandsDir := filepath.Join(expandTilde(dir), ".claude", "commands")
		localCommands := discoverCommandsInDir(localCommandsDir, source)

		// Store in cache with 60-second TTL
		commandCacheMu.Lock()
		commandCache[cacheKey] = commandCacheEntry{
			commands: localCommands,
			expiry:   time.Now().Add(60 * time.Second),
		}
		commandCacheMu.Unlock()

		return localCommands
	}

	// Discover local commands from all directories (first-seen wins for locals)
	for _, dir := range dirsToSearch {
		localCommands := getCommandsForDir(dir, api.SlashCommandSourceLocal)
		for cmdName, cmd := range localCommands {
			if _, exists := commandMap[cmdName]; !exists {
				commandMap[cmdName] = cmd
			}
		}
	}

	// Then discover global commands (these will override local if duplicates exist)
	// Use special cache key for global commands
	globalCacheKey := "~~global~~"
	commandCacheMu.RLock()
	globalEntry, globalExists := commandCache[globalCacheKey]
	commandCacheMu.RUnlock()

	var globalCommands map[string]api.SlashCommand
	if globalExists && time.Now().Before(globalEntry.expiry) {
		globalCommands = globalEntry.commands
	} else {
		// Discover global commands
		globalCommands = discoverCommandsInDir(globalCommandsDir, api.SlashCommandSourceGlobal)

		// Cache global commands
		commandCacheMu.Lock()
		commandCache[globalCacheKey] = commandCacheEntry{
			commands: globalCommands,
			expiry:   time.Now().Add(60 * time.Second),
		}
		commandCacheMu.Unlock()
	}

	// Apply global commands (override locals)
	for cmdName, cmd := range globalCommands {
		commandMap[cmdName] = cmd
	}

	// Extract all commands from map
	var allCommands []api.SlashCommand
	for _, cmd := range commandMap {
		allCommands = append(allCommands, cmd)
	}

	// Initialize results as empty array instead of nil
	results := []api.SlashCommand{}

	// Apply fuzzy search if query provided
	if req.Params.Query != nil && *req.Params.Query != "" && *req.Params.Query != "/" {
		query := strings.TrimPrefix(*req.Params.Query, "/")

		// Create searchable items (without slash prefix)
		type searchItem struct {
			Command api.SlashCommand
			Name    string
		}
		var searchItems []searchItem
		for _, cmd := range allCommands {
			searchItems = append(searchItems, searchItem{
				Command: cmd,
				Name:    strings.TrimPrefix(cmd.Name, "/"),
			})
		}

		// Extract just names for fuzzy search
		var names []string
		for _, item := range searchItems {
			names = append(names, item.Name)
		}

		// Fuzzy search
		matches := fuzzy.Find(query, names)

		// Build results maintaining the original command objects with source
		for _, match := range matches {
			for _, item := range searchItems {
				if item.Name == match.Str {
					results = append(results, item.Command)
					break
				}
			}
		}
	} else {
		// Return all commands if no query
		results = allCommands

		// Sort alphabetically when no query, with local as tiebreaker
		sort.Slice(results, func(i, j int) bool {
			// Sort by name, but local comes before global as tiebreaker
			if results[i].Name == results[j].Name {
				return results[i].Source == api.SlashCommandSourceLocal && results[j].Source == api.SlashCommandSourceGlobal
			}
			return results[i].Name < results[j].Name
		})
	}

	return api.GetSlashCommands200JSONResponse{
		Data: results,
	}, nil
}

// SearchSessions handles GET /sessions/search
func (h *SessionHandlers) SearchSessions(ctx context.Context, req api.SearchSessionsRequestObject) (api.SearchSessionsResponseObject, error) {
	// Extract query parameters
	query := ""
	if req.Params.Query != nil {
		query = strings.TrimSpace(*req.Params.Query)
	}

	limit := 10
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}

	// Search sessions in database
	sessions, err := h.store.SearchSessionsByTitle(ctx, query, limit)
	if err != nil {
		slog.Error("Failed to search sessions",
			"error", fmt.Sprintf("%v", err),
			"query", query,
			"limit", limit,
			"operation", "SearchSessions",
		)
		return api.SearchSessions500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-500",
					Message: fmt.Sprintf("Failed to search sessions: %v", err),
				},
			},
		}, nil
	}

	// Convert to API response format
	apiSessions := make([]api.Session, 0, len(sessions))
	for _, s := range sessions {
		apiSession := h.mapper.SessionToAPI(*s)
		apiSessions = append(apiSessions, apiSession)
	}

	// Return response
	return api.SearchSessions200JSONResponse{
		Data: apiSessions,
	}, nil
}

// DeleteSession soft deletes a session
func (h *SessionHandlers) DeleteSession(ctx context.Context, req api.DeleteSessionRequestObject) (api.DeleteSessionResponseObject, error) {
	// Verify session exists
	_, err := h.store.GetSession(ctx, string(req.Id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.DeleteSession404JSONResponse{
				NotFoundJSONResponse: api.NotFoundJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-4012",
						Message: "Session not found",
					},
				},
			}, nil
		}
		slog.Error("Failed to get session for deletion",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "DeleteSession",
		)
		return api.DeleteSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4013",
					Message: err.Error(),
				},
			},
		}, nil
	}

	// Perform soft delete
	err = h.store.SoftDeleteSession(ctx, string(req.Id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Session was already deleted (race condition)
			return api.DeleteSession404JSONResponse{
				NotFoundJSONResponse: api.NotFoundJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-4012",
						Message: "Session not found",
					},
				},
			}, nil
		}
		slog.Error("Failed to delete session",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "DeleteSession",
		)
		return api.DeleteSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4015",
					Message: fmt.Sprintf("Failed to delete session: %v", err),
				},
			},
		}, nil
	}

	return api.DeleteSession204Response{}, nil
}

// BulkDeleteSessions soft deletes multiple archived sessions
func (h *SessionHandlers) BulkDeleteSessions(ctx context.Context, req api.BulkDeleteSessionsRequestObject) (api.BulkDeleteSessionsResponseObject, error) {
	sessionIds := req.Body.SessionIds
	if len(sessionIds) == 0 {
		return api.BulkDeleteSessions400JSONResponse{
			BadRequestJSONResponse: api.BadRequestJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4016",
					Message: "No session IDs provided",
				},
			},
		}, nil
	}

	deleted := make([]string, 0)
	failed := make([]string, 0)

	for _, sessionId := range sessionIds {
		// Verify session exists
		_, err := h.store.GetSession(ctx, sessionId)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				// Session doesn't exist, count as failed
				failed = append(failed, sessionId)
				continue
			}
			slog.Error("Failed to get session for bulk delete",
				"error", fmt.Sprintf("%v", err),
				"session_id", sessionId,
				"operation", "BulkDeleteSessions",
			)
			failed = append(failed, sessionId)
			continue
		}

		// Perform soft delete
		err = h.store.SoftDeleteSession(ctx, sessionId)
		if err != nil {
			slog.Error("Failed to soft delete session",
				"error", fmt.Sprintf("%v", err),
				"session_id", sessionId,
				"operation", "BulkDeleteSessions",
			)
			failed = append(failed, sessionId)
			continue
		}

		deleted = append(deleted, sessionId)
	}

	// Determine response code
	success := len(failed) == 0
	if len(failed) > 0 && len(deleted) > 0 {
		// Partial success
		return api.BulkDeleteSessions207JSONResponse{
			Data: struct {
				Deleted        []string  `json:"deleted"`
				FailedSessions *[]string `json:"failed_sessions,omitempty"`
				Success        bool      `json:"success"`
			}{
				Success:        false,
				Deleted:        deleted,
				FailedSessions: &failed,
			},
		}, nil
	}

	return api.BulkDeleteSessions200JSONResponse{
		Data: struct {
			Deleted        []string  `json:"deleted"`
			FailedSessions *[]string `json:"failed_sessions,omitempty"`
			Success        bool      `json:"success"`
		}{
			Success: success,
			Deleted: deleted,
			FailedSessions: func() *[]string {
				if len(failed) > 0 {
					return &failed
				}
				return nil
			}(),
		},
	}, nil
}

// RestoreSession restores a soft-deleted session
func (h *SessionHandlers) RestoreSession(ctx context.Context, req api.RestoreSessionRequestObject) (api.RestoreSessionResponseObject, error) {
	// Attempt to restore the session
	err := h.store.RestoreSession(ctx, string(req.Id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Session not found or not soft-deleted
			return api.RestoreSession404JSONResponse{
				NotFoundJSONResponse: api.NotFoundJSONResponse{
					Error: api.ErrorDetail{
						Code:    "HLD-4020",
						Message: "Session not found or not deleted",
					},
				},
			}, nil
		}
		slog.Error("Failed to restore session",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "RestoreSession",
		)
		return api.RestoreSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4021",
					Message: fmt.Sprintf("Failed to restore session: %v", err),
				},
			},
		}, nil
	}

	// Fetch the restored session
	session, err := h.store.GetSession(ctx, string(req.Id))
	if err != nil {
		slog.Error("Failed to get restored session",
			"error", fmt.Sprintf("%v", err),
			"session_id", req.Id,
			"operation", "RestoreSession",
		)
		return api.RestoreSession500JSONResponse{
			InternalErrorJSONResponse: api.InternalErrorJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4022",
					Message: fmt.Sprintf("Session restored but failed to fetch: %v", err),
				},
			},
		}, nil
	}

	// Map to API response
	apiSession := h.mapper.SessionToAPI(*session)
	return api.RestoreSession200JSONResponse{
		Data: apiSession,
	}, nil
}

// BulkRestoreSessions restores multiple soft-deleted sessions
func (h *SessionHandlers) BulkRestoreSessions(ctx context.Context, req api.BulkRestoreSessionsRequestObject) (api.BulkRestoreSessionsResponseObject, error) {
	sessionIds := req.Body.SessionIds
	if len(sessionIds) == 0 {
		return api.BulkRestoreSessions400JSONResponse{
			BadRequestJSONResponse: api.BadRequestJSONResponse{
				Error: api.ErrorDetail{
					Code:    "HLD-4023",
					Message: "No session IDs provided",
				},
			},
		}, nil
	}

	restored := make([]string, 0)
	failed := make([]string, 0)

	for _, sessionId := range sessionIds {
		// Attempt to restore the session
		err := h.store.RestoreSession(ctx, sessionId)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				// Session doesn't exist or not soft-deleted
				failed = append(failed, sessionId)
				continue
			}
			slog.Error("Failed to restore session in bulk operation",
				"error", fmt.Sprintf("%v", err),
				"session_id", sessionId,
				"operation", "BulkRestoreSessions",
			)
			failed = append(failed, sessionId)
			continue
		}

		restored = append(restored, sessionId)
	}

	// Determine response code
	success := len(failed) == 0
	if len(failed) > 0 && len(restored) > 0 {
		// Partial success
		return api.BulkRestoreSessions207JSONResponse{
			Data: struct {
				FailedSessions *[]string `json:"failed_sessions,omitempty"`
				Restored       []string  `json:"restored"`
				Success        bool      `json:"success"`
			}{
				Success:        false,
				Restored:       restored,
				FailedSessions: &failed,
			},
		}, nil
	}

	return api.BulkRestoreSessions200JSONResponse{
		Data: struct {
			FailedSessions *[]string `json:"failed_sessions,omitempty"`
			Restored       []string  `json:"restored"`
			Success        bool      `json:"success"`
		}{
			Success:  success,
			Restored: restored,
			FailedSessions: func() *[]string {
				if len(failed) > 0 {
					return &failed
				}
				return nil
			}(),
		},
	}, nil
}
