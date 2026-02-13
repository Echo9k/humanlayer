package session

import (
	"fmt"
	"runtime"
)

// LaunchErrorCategory represents the category of a launch error
type LaunchErrorCategory string

const (
	LaunchErrorBinaryNotFound   LaunchErrorCategory = "binary_not_found"
	LaunchErrorPermissionDenied LaunchErrorCategory = "permission_denied"
	LaunchErrorStartFailed      LaunchErrorCategory = "start_failed"
	LaunchErrorConfigInvalid    LaunchErrorCategory = "config_invalid"
)

// LaunchError represents a structured error from session launch.
// It carries rich metadata for debugging while providing user-facing messages
// through Message and Recovery fields. Phase 6 (Error Visibility) can selectively
// expose fields to the UI.
type LaunchError struct {
	Category LaunchErrorCategory   // Error category for programmatic handling
	Message  string                // Human-readable error message
	Path     string                // Binary path that was checked (if applicable)
	Recovery string                // Recovery hint for the user
	Metadata map[string]interface{} // Additional context: OS, env vars, checked paths, etc.
}

func (e *LaunchError) Error() string {
	if e.Recovery != "" {
		return fmt.Sprintf("%s: %s. %s", e.Category, e.Message, e.Recovery)
	}
	return fmt.Sprintf("%s: %s", e.Category, e.Message)
}

// NewLaunchError creates a LaunchError with standard OS metadata pre-populated
func NewLaunchError(category LaunchErrorCategory, message, path, recovery string) *LaunchError {
	return &LaunchError{
		Category: category,
		Message:  message,
		Path:     path,
		Recovery: recovery,
		Metadata: map[string]interface{}{
			"os":   runtime.GOOS,
			"arch": runtime.GOARCH,
		},
	}
}
