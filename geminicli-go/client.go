package geminicli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	claudecode "github.com/humanlayer/humanlayer/claudecode-go"
)

// Client manages Gemini CLI sessions
type Client struct {
	geminiPath string
}

// NewClient creates a new Client by auto-detecting the Gemini CLI binary.
func NewClient() (*Client, error) {
	path, err := exec.LookPath("gemini")
	if err == nil {
		return &Client{geminiPath: path}, nil
	}

	// Check common installation paths
	home, _ := os.UserHomeDir()
	candidates := []string{
		home + "/.nvm/versions/node/v22.21.1/bin/gemini",
		home + "/.npm/bin/gemini",
		home + "/.bun/bin/gemini",
		home + "/.local/bin/gemini",
		"/usr/local/bin/gemini",
	}

	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return &Client{geminiPath: candidate}, nil
		}
	}

	return nil, fmt.Errorf("gemini CLI not found in PATH or common locations")
}

// NewClientWithPath creates a Client with a specific binary path.
func NewClientWithPath(geminiPath string) *Client {
	return &Client{geminiPath: geminiPath}
}

// GetPath returns the path to the gemini binary.
func (c *Client) GetPath() string {
	return c.geminiPath
}

// GetVersion executes gemini --version and returns the version string with 5-second timeout.
func (c *Client) GetVersion() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, c.geminiPath, "--version")
	out, err := cmd.Output()
	if err != nil {
		// Check if timeout occurred
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("gemini --version timed out after 5 seconds")
		}
		// Handle exit errors with stderr
		if exitErr, ok := err.(*exec.ExitError); ok {
			stderr := string(exitErr.Stderr)
			return "", fmt.Errorf("failed to get gemini version (exit code %d): %s", exitErr.ExitCode(), stderr)
		}
		return "", fmt.Errorf("failed to get gemini version: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// buildMinimalEnv constructs a minimal environment with only PATH, HOME, USER, TERM
// plus session-specific variables to prevent leakage between concurrent sessions.
func buildMinimalEnv(sessionVars map[string]string) []string {
	env := []string{}

	// Add essential environment variables
	if path := os.Getenv("PATH"); path != "" {
		env = append(env, "PATH="+path)
	}
	if home := os.Getenv("HOME"); home != "" {
		env = append(env, "HOME="+home)
	}
	if user := os.Getenv("USER"); user != "" {
		env = append(env, "USER="+user)
	}
	if term := os.Getenv("TERM"); term != "" {
		env = append(env, "TERM="+term)
	}

	// Add session-specific variables
	for key, value := range sessionVars {
		env = append(env, key+"="+value)
	}

	return env
}

// Launch starts a new Gemini CLI session asynchronously and returns a claudecode.Session
// for event streaming.
func (c *Client) Launch(config claudecode.SessionConfig) (*claudecode.Session, error) {
	args := buildArgs(config)

	cmd := exec.Command(c.geminiPath, args...)

	// Always use minimal env construction to prevent variable leakage between concurrent sessions
	cmd.Env = buildMinimalEnv(config.Env)

	// Set working directory
	if config.WorkingDir != "" {
		workingDir := config.WorkingDir
		if strings.HasPrefix(workingDir, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				workingDir = home + workingDir[1:]
			}
		} else if workingDir == "~" {
			if home, err := os.UserHomeDir(); err == nil {
				workingDir = home
			}
		}
		cmd.Dir = workingDir
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start gemini process: %w", err)
	}

	session := claudecode.NewSession(config, cmd)

	parseDone := make(chan struct{})

	// Parse streaming JSON output and adapt to claudecode.StreamEvent
	go func() {
		defer close(parseDone)
		c.parseStreamingJSON(session, stdout, stderr)
	}()

	// Wait for process completion
	go func() {
		waitErr := cmd.Wait()
		<-parseDone // Ensure all output is processed

		if waitErr != nil {
			session.SetError(waitErr)
			if exitErr, ok := waitErr.(*exec.ExitError); ok {
				if session.GetResult() != nil {
					session.GetResult().ExitCode = exitErr.ExitCode()
				}
			}
		}

		session.Close()
	}()

	return session, nil
}

// LaunchAndWait starts a Gemini session and blocks until completion.
func (c *Client) LaunchAndWait(config claudecode.SessionConfig) (*claudecode.Result, error) {
	config.OutputFormat = claudecode.OutputStreamJSON

	session, err := c.Launch(config)
	if err != nil {
		return nil, err
	}

	return session.Wait()
}

// parseStreamingJSON reads Gemini's stream-json output and converts events.
func (c *Client) parseStreamingJSON(session *claudecode.Session, stdout io.Reader, stderr io.Reader) {
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 10*1024*1024), 10*1024*1024) // 10MB buffer

	// Capture stderr in background
	var stderrBuf bytes.Buffer
	var stderrWg sync.WaitGroup
	stderrWg.Add(1)
	go func() {
		defer stderrWg.Done()
		_, _ = io.Copy(&stderrBuf, stderr)
	}()

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}

		var geminiEvent GeminiStreamEvent
		if err := json.Unmarshal(line, &geminiEvent); err != nil {
			// Track dropped event with error
			session.IncrementDroppedEvent(fmt.Sprintf("line parse error: %v", err))
			slog.Warn("Failed to unmarshal stream event, dropping it",
				"dropped_count", session.GetDroppedEventCount(),
				"error", err,
				"raw_length", len(line),
			)
			continue
		}

		event := adaptToStreamEvent(geminiEvent)

		// Track last successful event type (after translation)
		session.SetLastSuccessfulEventType(event.Type)

		// Store session ID from init event
		if event.SessionID != "" && session.ID == "" {
			session.ID = event.SessionID
		}

		// Handle result events
		if event.Type == "result" {
			result := &claudecode.Result{
				Type:       "result",
				Subtype:    event.Subtype,
				CostUSD:    event.CostUSD,
				IsError:    event.IsError,
				DurationMS: event.DurationMS,
				NumTurns:   event.NumTurns,
				Result:     event.Result,
				SessionID:  event.SessionID,
				Usage:      event.Usage,
				Error:      event.Error,
			}
			session.SetResult(result)
		}

		session.SendEvent(event)
	}

	if err := scanner.Err(); err != nil {
		if !isClosedPipeError(err) {
			lastType := session.GetLastSuccessfulEventType()
			droppedCount := session.GetDroppedEventCount()

			if err == bufio.ErrTooLong {
				slog.Error("buffer overflow in stream parser",
					"session_id", session.ID,
					"last_event_type", lastType,
					"dropped_count", droppedCount,
					"buffer_limit", "10MB",
					"error", err,
				)
				session.SetError(fmt.Errorf("JSON line exceeded buffer limit (10MB): %w", err))
			} else {
				slog.Error("stream parsing failed",
					"session_id", session.ID,
					"last_event_type", lastType,
					"dropped_count", droppedCount,
					"error", err,
				)
				session.SetError(fmt.Errorf("scanner error: %w", err))
			}
		}
	}

	// Log final stats if any events were dropped
	if session.GetDroppedEventCount() > 0 {
		slog.Warn("Stream parsing completed with dropped events",
			"session_id", session.ID,
			"total_dropped", session.GetDroppedEventCount(),
			"last_parse_error", session.GetLastParseError(),
		)
	}

	stderrWg.Wait()

	// Store stderr in result for debugging
	if stderrBuf.Len() > 0 {
		if result := session.GetResult(); result != nil {
			result.StderrOutput = stderrBuf.String()
		} else if stderrBuf.Len() > 0 {
			session.SetError(fmt.Errorf("gemini stderr: %s", stderrBuf.String()))
		}
	}

	session.CloseEvents()
}

// buildArgs converts SessionConfig to Gemini CLI arguments.
func buildArgs(config claudecode.SessionConfig) []string {
	var args []string

	// Resume session
	if config.SessionID != "" {
		args = append(args, "--resume", config.SessionID)
	}

	// Model
	if config.Model != "" {
		args = append(args, "--model", string(config.Model))
	}

	// Output format - always use stream-json for event processing
	args = append(args, "--output-format", "stream-json")

	// Allowed tools
	if len(config.AllowedTools) > 0 {
		args = append(args, "--allowed-tools")
		args = append(args, config.AllowedTools...)
	}

	// Additional directories
	if len(config.AdditionalDirectories) > 0 {
		for _, dir := range config.AdditionalDirectories {
			// Expand tilde
			if strings.HasPrefix(dir, "~/") {
				if home, err := os.UserHomeDir(); err == nil {
					dir = home + dir[1:]
				}
			}
			args = append(args, "--include-directories", dir)
		}
	}

	// Sandbox mode - disable for now to match Claude's behavior
	// Gemini defaults to sandbox=true

	// Query - use -p flag for non-interactive mode
	if config.Query != "" {
		args = append(args, "-p", config.Query)
	}

	return args
}

// isClosedPipeError checks if an error is a closed pipe (expected during shutdown).
func isClosedPipeError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "file already closed") ||
		strings.Contains(msg, "broken pipe") ||
		err == io.EOF
}
