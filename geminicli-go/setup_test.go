package geminicli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConcurrentSettingsWrite(t *testing.T) {
	// Create temp directory for test
	tmpDir := t.TempDir()
	settingsPath := filepath.Join(tmpDir, "settings.json")

	// Override settings path for testing
	oldFunc := getSettingsPathFunc
	getSettingsPathFunc = func() string { return settingsPath }
	defer func() { getSettingsPathFunc = oldFunc }()

	// Launch 10 goroutines that concurrently write settings
	const numGoroutines = 10
	var wg sync.WaitGroup
	errors := make(chan error, numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			cliCommand := fmt.Sprintf("/usr/bin/hlyr-%d", id)
			socketPath := fmt.Sprintf("/tmp/daemon-%d.sock", id)
			err := EnsureCodelayerMCPRegistered(cliCommand, socketPath)
			if err != nil {
				errors <- err
			}
		}(i)
	}

	wg.Wait()
	close(errors)

	// Check for any errors
	for err := range errors {
		t.Errorf("Concurrent write failed: %v", err)
	}

	// Verify the settings file is valid JSON
	data, err := os.ReadFile(settingsPath)
	require.NoError(t, err, "Should be able to read settings file")

	var result map[string]interface{}
	err = json.Unmarshal(data, &result)
	require.NoError(t, err, "Settings file should be valid JSON")

	// Verify MCP servers entry exists
	mcpServers, ok := result["mcpServers"].(map[string]interface{})
	require.True(t, ok, "mcpServers should exist")

	codelayer, ok := mcpServers["codelayer"].(map[string]interface{})
	require.True(t, ok, "codelayer entry should exist")

	// Verify structure (one of the concurrent writes succeeded)
	assert.NotEmpty(t, codelayer["command"], "Command should be set")
	assert.NotNil(t, codelayer["args"], "Args should be set")
	assert.NotNil(t, codelayer["env"], "Env should be set")
}

func TestStaleLockCleanup(t *testing.T) {
	// Create temp directory for test
	tmpDir := t.TempDir()
	settingsPath := filepath.Join(tmpDir, "settings.json")
	lockPath := settingsPath + ".lock"

	// Create a stale lock file with a non-existent PID
	// Use PID 99999 which is very unlikely to exist
	err := os.WriteFile(lockPath, []byte("99999\n"), 0644)
	require.NoError(t, err)

	// Verify the lock is detected as stale
	assert.True(t, isLockStale(lockPath), "Lock with non-existent PID should be stale")

	// Now write settings - should succeed by cleaning up stale lock
	settings := &GeminiSettings{
		MCPServers: map[string]GeminiMCPEntry{
			"test": {
				Command: "/bin/test",
				Args:    []string{"arg1"},
			},
		},
	}

	err = writeGeminiSettings(settingsPath, settings)
	require.NoError(t, err, "writeGeminiSettings should succeed after cleaning stale lock")

	// Verify settings were written
	data, err := os.ReadFile(settingsPath)
	require.NoError(t, err)

	var result GeminiSettings
	err = json.Unmarshal(data, &result)
	require.NoError(t, err)

	assert.Equal(t, "/bin/test", result.MCPServers["test"].Command)
}

func TestLockReleasedAfterWrite(t *testing.T) {
	// Create temp directory for test
	tmpDir := t.TempDir()
	settingsPath := filepath.Join(tmpDir, "settings.json")

	// First write
	settings1 := &GeminiSettings{
		MCPServers: map[string]GeminiMCPEntry{
			"test1": {
				Command: "/bin/test1",
				Args:    []string{"arg1"},
			},
		},
	}

	err := writeGeminiSettings(settingsPath, settings1)
	require.NoError(t, err, "First write should succeed")

	// Immediate second write - should succeed because lock was released
	settings2 := &GeminiSettings{
		MCPServers: map[string]GeminiMCPEntry{
			"test2": {
				Command: "/bin/test2",
				Args:    []string{"arg2"},
			},
		},
	}

	// Add a small delay to ensure any deferred unlock has executed
	time.Sleep(10 * time.Millisecond)

	err = writeGeminiSettings(settingsPath, settings2)
	require.NoError(t, err, "Second write should succeed immediately (lock was released)")

	// Verify the second write took effect
	data, err := os.ReadFile(settingsPath)
	require.NoError(t, err)

	var result GeminiSettings
	err = json.Unmarshal(data, &result)
	require.NoError(t, err)

	assert.Equal(t, "/bin/test2", result.MCPServers["test2"].Command)
}
