package geminicli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	claudecode "github.com/humanlayer/humanlayer/claudecode-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildArgs(t *testing.T) {
	tests := []struct {
		name     string
		config   claudecode.SessionConfig
		expected []string
	}{
		{
			name: "basic query",
			config: claudecode.SessionConfig{
				Query: "say hello",
			},
			expected: []string{
				"--output-format", "stream-json",
				"-p", "say hello",
			},
		},
		{
			name: "with model",
			config: claudecode.SessionConfig{
				Query: "say hello",
				Model: "gemini-2.5-pro",
			},
			expected: []string{
				"--model", "gemini-2.5-pro",
				"--output-format", "stream-json",
				"-p", "say hello",
			},
		},
		{
			name: "resume session",
			config: claudecode.SessionConfig{
				Query:     "continue",
				SessionID: "abc-123",
			},
			expected: []string{
				"--resume", "abc-123",
				"--output-format", "stream-json",
				"-p", "continue",
			},
		},
		{
			name: "with allowed tools",
			config: claudecode.SessionConfig{
				Query:        "test",
				AllowedTools: []string{"mcp__codelayer__*", "Read"},
			},
			expected: []string{
				"--output-format", "stream-json",
				"--allowed-tools", "mcp__codelayer__*", "Read",
				"-p", "test",
			},
		},
		{
			name: "with additional directories",
			config: claudecode.SessionConfig{
				Query:                 "test",
				AdditionalDirectories: []string{"/tmp/extra", "/opt/data"},
			},
			expected: []string{
				"--output-format", "stream-json",
				"--include-directories", "/tmp/extra",
				"--include-directories", "/opt/data",
				"-p", "test",
			},
		},
		{
			name: "empty query",
			config: claudecode.SessionConfig{
				Query: "",
			},
			expected: []string{
				"--output-format", "stream-json",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildArgs(tt.config)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestAdaptToStreamEvent(t *testing.T) {
	tests := []struct {
		name     string
		input    GeminiStreamEvent
		expected claudecode.StreamEvent
	}{
		{
			name: "init event",
			input: GeminiStreamEvent{
				Type:      "init",
				SessionID: "session-123",
				Model:     "auto-gemini-2.5",
			},
			expected: claudecode.StreamEvent{
				Type:      "system",
				Subtype:   "init",
				SessionID: "session-123",
				Model:     "auto-gemini-2.5",
			},
		},
		{
			name: "assistant message",
			input: GeminiStreamEvent{
				Type:    "message",
				Role:    "assistant",
				Content: "hello world",
				Delta:   true,
			},
			expected: claudecode.StreamEvent{
				Type: "assistant",
				Message: &claudecode.Message{
					Role: "assistant",
					Content: []claudecode.Content{
						{Type: "text", Text: "hello world"},
					},
				},
			},
		},
		{
			name: "user message",
			input: GeminiStreamEvent{
				Type:    "message",
				Role:    "user",
				Content: "my query",
			},
			expected: claudecode.StreamEvent{
				Type: "user",
				Message: &claudecode.Message{
					Role: "user",
					Content: []claudecode.Content{
						{Type: "text", Text: "my query"},
					},
				},
			},
		},
		{
			name: "result event - success",
			input: GeminiStreamEvent{
				Type:   "result",
				Status: "success",
				Stats: &GeminiStats{
					TotalTokens:  10000,
					InputTokens:  9000,
					OutputTokens: 1000,
					Cached:       500,
					DurationMS:   3000,
					ToolCalls:    2,
				},
			},
			expected: claudecode.StreamEvent{
				Type:       "result",
				Subtype:    "success",
				DurationMS: 3000,
				NumTurns:   2,
				Usage: &claudecode.Usage{
					InputTokens:          9000,
					OutputTokens:         1000,
					CacheReadInputTokens: 500,
				},
			},
		},
		{
			name: "result event - error",
			input: GeminiStreamEvent{
				Type:   "result",
				Status: "error",
				Error: &GeminiError{
					Message: "something went wrong",
				},
			},
			expected: claudecode.StreamEvent{
				Type:    "result",
				Subtype: "error",
				IsError: true,
				Error:   "something went wrong",
			},
		},
		{
			name: "unknown event type",
			input: GeminiStreamEvent{
				Type: "unknown_type",
			},
			expected: claudecode.StreamEvent{
				Type: "unknown_type",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := adaptToStreamEvent(tt.input)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestEnsureCodelayerMCPRegistered(t *testing.T) {
	// Create a temp directory for settings
	tmpDir := t.TempDir()
	settingsDir := filepath.Join(tmpDir, ".gemini")
	require.NoError(t, os.MkdirAll(settingsDir, 0755))
	settingsPath := filepath.Join(settingsDir, "settings.json")

	t.Run("creates settings from scratch", func(t *testing.T) {
		// Override the settings path for testing
		origFunc := getSettingsPathFunc
		getSettingsPathFunc = func() string { return settingsPath }
		defer func() { getSettingsPathFunc = origFunc }()

		// Remove file if exists
		os.Remove(settingsPath)

		err := EnsureCodelayerMCPRegistered("hlyr", "/tmp/test.sock")
		require.NoError(t, err)

		// Read and verify
		data, err := os.ReadFile(settingsPath)
		require.NoError(t, err)

		var settings map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(data, &settings))

		var mcpServers map[string]GeminiMCPEntry
		require.NoError(t, json.Unmarshal(settings["mcpServers"], &mcpServers))

		entry, exists := mcpServers["codelayer"]
		assert.True(t, exists)
		assert.Equal(t, "hlyr", entry.Command)
		assert.Equal(t, []string{"mcp", "claude_approvals"}, entry.Args)
		assert.Equal(t, "$HUMANLAYER_SESSION_ID", entry.Env["HUMANLAYER_SESSION_ID"])
		assert.Equal(t, "$HUMANLAYER_DAEMON_SOCKET", entry.Env["HUMANLAYER_DAEMON_SOCKET"])
	})

	t.Run("preserves existing settings", func(t *testing.T) {
		origFunc := getSettingsPathFunc
		getSettingsPathFunc = func() string { return settingsPath }
		defer func() { getSettingsPathFunc = origFunc }()

		// Write existing settings with security config
		existing := `{
  "security": {
    "auth": {
      "selectedType": "oauth-personal"
    }
  },
  "mcpServers": {
    "other-server": {
      "command": "other-cmd",
      "args": ["--flag"]
    }
  }
}`
		require.NoError(t, os.WriteFile(settingsPath, []byte(existing), 0644))

		err := EnsureCodelayerMCPRegistered("hlyr", "/tmp/test.sock")
		require.NoError(t, err)

		// Read and verify both entries exist
		data, err := os.ReadFile(settingsPath)
		require.NoError(t, err)

		var raw map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(data, &raw))

		// Security preserved
		assert.NotNil(t, raw["security"])

		// Both MCP servers present
		var mcpServers map[string]GeminiMCPEntry
		require.NoError(t, json.Unmarshal(raw["mcpServers"], &mcpServers))

		assert.Contains(t, mcpServers, "other-server")
		assert.Contains(t, mcpServers, "codelayer")
		assert.Equal(t, "other-cmd", mcpServers["other-server"].Command)
	})

	t.Run("idempotent when already configured", func(t *testing.T) {
		origFunc := getSettingsPathFunc
		getSettingsPathFunc = func() string { return settingsPath }
		defer func() { getSettingsPathFunc = origFunc }()

		// First call
		err := EnsureCodelayerMCPRegistered("hlyr", "/tmp/test.sock")
		require.NoError(t, err)

		// Read content after first call
		data1, err := os.ReadFile(settingsPath)
		require.NoError(t, err)

		// Second call (should be no-op)
		err = EnsureCodelayerMCPRegistered("hlyr", "/tmp/test.sock")
		require.NoError(t, err)

		// Read content after second call
		data2, err := os.ReadFile(settingsPath)
		require.NoError(t, err)

		assert.Equal(t, data1, data2, "file should not change on idempotent call")
	})
}

func TestBuildMinimalEnv(t *testing.T) {
	// Call buildMinimalEnv with custom session vars
	result := buildMinimalEnv(map[string]string{
		"HUMANLAYER_SESSION_ID": "test-123",
		"CUSTOM_VAR":            "value",
	})

	// Convert to map for easier checking
	envMap := make(map[string]string)
	for _, pair := range result {
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) == 2 {
			envMap[parts[0]] = parts[1]
		}
	}

	// Verify essential env vars are present
	assert.Contains(t, envMap, "PATH", "PATH should be included")
	assert.Contains(t, envMap, "HOME", "HOME should be included")
	assert.Contains(t, envMap, "USER", "USER should be included")

	// Verify session vars are present
	assert.Equal(t, "test-123", envMap["HUMANLAYER_SESSION_ID"], "Session ID should be set")
	assert.Equal(t, "value", envMap["CUSTOM_VAR"], "Custom var should be set")

	// Verify PATH, HOME, USER match current environment
	assert.Equal(t, os.Getenv("PATH"), envMap["PATH"], "PATH should match current env")
	assert.Equal(t, os.Getenv("HOME"), envMap["HOME"], "HOME should match current env")
	assert.Equal(t, os.Getenv("USER"), envMap["USER"], "USER should match current env")
}

func TestBuildMinimalEnvIsolation(t *testing.T) {
	// Set a var that should NOT leak into minimal env
	os.Setenv("SHOULD_NOT_LEAK", "secret")
	defer os.Unsetenv("SHOULD_NOT_LEAK")

	// Build minimal env with no session vars
	result := buildMinimalEnv(nil)

	// Convert to slice of keys
	var keys []string
	for _, pair := range result {
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) > 0 {
			keys = append(keys, parts[0])
		}
	}

	// Verify SHOULD_NOT_LEAK is NOT present
	assert.NotContains(t, keys, "SHOULD_NOT_LEAK", "Arbitrary env vars should not leak")

	// Verify only expected keys are present
	allowedKeys := map[string]bool{
		"PATH": true,
		"HOME": true,
		"USER": true,
		"TERM": true, // TERM is optional depending on whether it's set
	}

	for _, key := range keys {
		assert.True(t, allowedKeys[key], "Only PATH, HOME, USER, TERM should be present, found: %s", key)
	}
}
