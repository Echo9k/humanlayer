package geminicli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/cenkalti/backoff/v4"
	"github.com/gofrs/flock"
)

// GeminiSettings represents the structure of ~/.gemini/settings.json
type GeminiSettings struct {
	Security   json.RawMessage           `json:"security,omitempty"`
	MCPServers map[string]GeminiMCPEntry `json:"mcpServers"`
	// Preserve unknown fields
	Extra map[string]json.RawMessage `json:"-"`
}

// GeminiMCPEntry represents a single MCP server entry in Gemini settings.
type GeminiMCPEntry struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env,omitempty"`
}

// getSettingsPathFunc is overridable for testing.
var getSettingsPathFunc = getGeminiSettingsPath

// EnsureCodelayerMCPRegistered ensures the codelayer MCP server is registered
// in ~/.gemini/settings.json. It uses $HUMANLAYER_SESSION_ID and
// $HUMANLAYER_DAEMON_SOCKET environment variable references so each gemini
// process gets the right values from its own env.
func EnsureCodelayerMCPRegistered(cliCommand string, socketPath string) error {
	settingsPath := getSettingsPathFunc()

	// Read existing settings
	settings, err := readGeminiSettings(settingsPath)
	if err != nil {
		return fmt.Errorf("failed to read gemini settings: %w", err)
	}

	// Check if codelayer entry already exists and matches
	existing, exists := settings.MCPServers["codelayer"]
	desired := GeminiMCPEntry{
		Command: cliCommand,
		Args:    []string{"mcp", "claude_approvals"},
		Env: map[string]string{
			"HUMANLAYER_SESSION_ID":    "$HUMANLAYER_SESSION_ID",
			"HUMANLAYER_DAEMON_SOCKET": "$HUMANLAYER_DAEMON_SOCKET",
			"HUMANLAYER_RUN_ID":        "$HUMANLAYER_RUN_ID",
		},
	}

	if exists && mcpEntriesMatch(existing, desired) {
		return nil // Already configured correctly
	}

	// Update settings
	settings.MCPServers["codelayer"] = desired

	// Write back
	return writeGeminiSettings(settingsPath, settings)
}

func getGeminiSettingsPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".gemini", "settings.json")
	}
	return filepath.Join(home, ".gemini", "settings.json")
}

func readGeminiSettings(path string) (*GeminiSettings, error) {
	// Acquire read lock to prevent reading during write
	// Use short timeout since reads should be fast
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	fileLock, err := lockSettingsFile(ctx, path)
	if err != nil {
		// If we can't get the lock, the file might be being written
		// Return a retryable error
		return nil, err
	}
	defer fileLock.Unlock()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Return empty settings
			return &GeminiSettings{
				MCPServers: make(map[string]GeminiMCPEntry),
			}, nil
		}
		return nil, err
	}

	// Parse into a raw map first to preserve unknown fields
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("failed to parse settings.json: %w", err)
	}

	settings := &GeminiSettings{
		MCPServers: make(map[string]GeminiMCPEntry),
		Extra:      make(map[string]json.RawMessage),
	}

	// Extract known fields
	if securityRaw, ok := raw["security"]; ok {
		settings.Security = securityRaw
	}

	if mcpRaw, ok := raw["mcpServers"]; ok {
		if err := json.Unmarshal(mcpRaw, &settings.MCPServers); err != nil {
			return nil, fmt.Errorf("failed to parse mcpServers: %w", err)
		}
	}

	// Preserve all other fields
	for k, v := range raw {
		if k != "security" && k != "mcpServers" {
			settings.Extra[k] = v
		}
	}

	return settings, nil
}

// lockSettingsFile acquires a file lock with exponential backoff and stale lock detection.
// Lock file is created at path + ".lock" adjacent to the settings file.
// Returns the acquired lock or an error if timeout exceeded.
func lockSettingsFile(ctx context.Context, path string) (*flock.Flock, error) {
	lockPath := path + ".lock"
	fileLock := flock.New(lockPath)

	// Exponential backoff configuration
	b := backoff.NewExponentialBackOff()
	b.InitialInterval = 50 * time.Millisecond
	b.MaxInterval = 500 * time.Millisecond
	b.MaxElapsedTime = 2 * time.Second

	err := backoff.Retry(func() error {
		locked, err := fileLock.TryLock()
		if err != nil {
			return backoff.Permanent(err)
		}
		if locked {
			return nil // Successfully acquired lock
		}

		// Check if lock is stale
		if isLockStale(lockPath) {
			// Remove stale lock and retry immediately
			os.Remove(lockPath)
			return fmt.Errorf("stale lock detected and removed, retrying")
		}

		// Lock is held by active process, continue backoff
		return fmt.Errorf("lock held by another process")
	}, backoff.WithContext(b, ctx))

	if err != nil {
		return nil, fmt.Errorf("Settings file locked by another session. Try again or check for stale processes.")
	}

	return fileLock, nil
}

// isLockStale checks if a lock file is stale by examining the PID inside.
// Returns true if the PID is not running or the lock file is older than 30 seconds.
func isLockStale(lockPath string) bool {
	data, err := os.ReadFile(lockPath)
	if err != nil {
		// If we can't read the lock file, check if it's old
		stat, statErr := os.Stat(lockPath)
		if statErr != nil {
			return false // Can't determine, assume not stale
		}
		return time.Since(stat.ModTime()) > 30*time.Second
	}

	// Try to parse PID from lock file
	pidStr := strings.TrimSpace(string(data))
	if pidStr == "" {
		// Empty lock file - check age
		stat, err := os.Stat(lockPath)
		if err != nil {
			return false
		}
		return time.Since(stat.ModTime()) > 30*time.Second
	}

	pid, err := strconv.Atoi(pidStr)
	if err != nil {
		// Unparseable PID - check age
		stat, err := os.Stat(lockPath)
		if err != nil {
			return false
		}
		return time.Since(stat.ModTime()) > 30*time.Second
	}

	// Check if process is running
	process, err := os.FindProcess(pid)
	if err != nil {
		return true // Process not found - stale
	}

	// Try to signal the process (signal 0 doesn't actually send a signal, just checks existence)
	err = process.Signal(syscall.Signal(0))
	if err != nil {
		return true // Process not running - stale
	}

	return false // Process is running - not stale
}

// writePIDToLockFile writes the current process PID to the lock file
// for stale lock detection.
func writePIDToLockFile(lockPath string) error {
	pid := os.Getpid()
	return os.WriteFile(lockPath, []byte(fmt.Sprintf("%d\n", pid)), 0644)
}

func writeGeminiSettings(path string, settings *GeminiSettings) error {
	// Create context with timeout for lock acquisition
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// Acquire file lock with retry and stale detection
	fileLock, err := lockSettingsFile(ctx, path)
	if err != nil {
		return err
	}
	defer fileLock.Unlock()

	// Write PID to lock file for stale detection
	lockPath := path + ".lock"
	if err := writePIDToLockFile(lockPath); err != nil {
		// Non-fatal - continue with write
	}

	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", dir, err)
	}

	// Build the output map preserving field order
	out := make(map[string]interface{})

	// Add known fields
	if settings.Security != nil {
		var sec interface{}
		if err := json.Unmarshal(settings.Security, &sec); err == nil {
			out["security"] = sec
		}
	}

	out["mcpServers"] = settings.MCPServers

	// Add preserved unknown fields
	for k, v := range settings.Extra {
		var val interface{}
		if err := json.Unmarshal(v, &val); err == nil {
			out[k] = val
		}
	}

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal settings: %w", err)
	}
	data = append(data, '\n')

	return os.WriteFile(path, data, 0644)
}

func mcpEntriesMatch(a, b GeminiMCPEntry) bool {
	if a.Command != b.Command {
		return false
	}
	if len(a.Args) != len(b.Args) {
		return false
	}
	for i := range a.Args {
		if a.Args[i] != b.Args[i] {
			return false
		}
	}
	if len(a.Env) != len(b.Env) {
		return false
	}
	for k, v := range a.Env {
		if b.Env[k] != v {
			return false
		}
	}
	return true
}
