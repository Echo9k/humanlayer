# Architecture Patterns: Gemini CLI Integration Hardening

**Domain:** Multi-backend CLI session management for CodeLayer
**Researched:** 2026-02-12
**Confidence:** HIGH

## Executive Summary

The Gemini CLI integration currently follows the same architectural pattern as Claude Code (dual client initialization, stream adapter, session routing) but lacks production hardening. This research identifies integration points for: (1) health endpoint expansion to report both backends, (2) error propagation patterns from CLI launch failures with structured error types, (3) lazy vs startup availability detection trade-offs, and (4) test architecture using re-exec pattern for subprocess simulation without requiring actual binaries.

**Key insight:** The session manager already has the foundation (dual clients, IsCLIAvailable, GetCLIBinaryPath) but the health endpoint (`GetHealth`) only reports Claude availability. Health endpoints should aggregate all backend dependencies per Go health check patterns.

## Integration Points for Hardening

### 1. Health Endpoint Expansion (MODIFY)

**Current state:**
- Location: `hld/api/handlers/sessions.go:1500`
- Only checks Claude availability via `sessionManager.IsClaudeAvailable()`
- Returns `degraded` status if Claude unavailable

**Required changes:**
```go
// GetHealth should check all configured backends
type BackendHealth struct {
    Available    bool    `json:"available"`
    Path         *string `json:"path,omitempty"`
    Version      *string `json:"version,omitempty"`
    VersionError *string `json:"version_error,omitempty"`
    Error        *string `json:"error,omitempty"`
}

type HealthResponse struct {
    Status       string `json:"status"` // "ok", "degraded", "unavailable"
    Version      string `json:"version"`
    Dependencies *struct {
        Claude *BackendHealth `json:"claude,omitempty"`
        Gemini *BackendHealth `json:"gemini,omitempty"`
    } `json:"dependencies,omitempty"`
}
```

**Status calculation:**
- `ok`: At least one backend available
- `degraded`: Only one backend available (partial functionality)
- `unavailable`: No backends available

**Integration pattern:** Follow [alexliesenfeld/health](https://github.com/alexliesenfeld/health) pattern of aggregating dependency statuses. Each backend is an independent dependency check.

**Why both backends:** Users may configure Gemini-only or Claude-only setups. Health endpoint should reflect actual deployment configuration.

### 2. Error Propagation from Launch Failures (MODIFY + NEW)

**Current state:**
- Launch errors in `manager.go:571` and `manager.go:585` log and return generic error
- No distinction between "binary not found", "binary failed to start", "binary permission denied"

**Error type hierarchy (NEW):**
```go
// hld/session/errors.go (NEW FILE)
package session

type LaunchError struct {
    Backend   CLIBackend
    SessionID string
    Cause     error
    Category  LaunchErrorCategory
}

type LaunchErrorCategory string

const (
    LaunchErrorBinaryNotFound    LaunchErrorCategory = "binary_not_found"
    LaunchErrorBinaryNotExecutable LaunchErrorCategory = "binary_not_executable"
    LaunchErrorStartFailed       LaunchErrorCategory = "start_failed"
    LaunchErrorConfigInvalid     LaunchErrorCategory = "config_invalid"
)

func (e *LaunchError) Error() string {
    return fmt.Sprintf("%s launch failed (%s): %v", e.Backend, e.Category, e.Cause)
}

func (e *LaunchError) Unwrap() error {
    return e.Cause
}
```

**Launch flow changes (MODIFY):**
```go
// In manager.go LaunchSession after line 575
if err != nil {
    category := categorizeLaunchError(err)
    launchErr := &LaunchError{
        Backend:   cliBackend,
        SessionID: sessionID,
        Cause:     err,
        Category:  category,
    }
    slog.Error("failed to launch session",
        "backend", cliBackend,
        "session_id", sessionID,
        "category", category,
        "error", err)
    m.updateSessionStatus(ctx, sessionID, StatusFailed, launchErr.Error())
    return nil, launchErr
}
```

**Error categorization (NEW):**
```go
func categorizeLaunchError(err error) LaunchErrorCategory {
    errStr := err.Error()
    if strings.Contains(errStr, "not found") || strings.Contains(errStr, "no such file") {
        return LaunchErrorBinaryNotFound
    }
    if strings.Contains(errStr, "permission denied") || strings.Contains(errStr, "not executable") {
        return LaunchErrorBinaryNotExecutable
    }
    if strings.Contains(errStr, "failed to start") {
        return LaunchErrorStartFailed
    }
    return LaunchErrorConfigInvalid
}
```

**Why structured errors:** Allows frontend to show actionable error messages ("Claude not installed" vs "Permission denied on /usr/bin/claude") and enables retry logic based on error category.

**Propagation path:** `Client.Launch()` → `manager.LaunchSession()` → `handlers.CreateSession()` → API response with error code

### 3. Backend Availability Detection Timing

**Current implementation: Lazy initialization (GOOD)**
- Location: `manager.go:123` (initializeClaudeClient), `manager.go:195` (initializeGeminiClient)
- Called on first access via `getClaudeClient()` / `getGeminiClient()`
- Uses double-check locking pattern with mutex

**Why lazy is correct:**
1. **Fast daemon startup:** Don't block on binary detection at init
2. **Runtime path updates:** `UpdateClaudePath()` can trigger re-init
3. **Optional backends:** Gemini might never be used in Claude-only deployments

**Startup detection (CURRENT):** Both clients initialized in `NewManagerWithConfig` but failures logged as warnings, not fatal.

**Keep current pattern but improve diagnostics:**
```go
// No change to lazy init, but improve logging
func (m *Manager) getClaudeClient() (*claudecode.Client, error) {
    m.initializeClaudeClient()
    m.mu.RLock()
    defer m.mu.RUnlock()
    if m.claudeClientErr != nil {
        slog.Debug("Claude client requested but unavailable",
            "error", m.claudeClientErr,
            "configured_path", m.claudePath,
            "last_checked", m.lastCheckedPath)
        return nil, fmt.Errorf("claude not available: %w", m.claudeClientErr)
    }
    return m.client, nil
}
```

**When to detect:**
- **Startup:** Both backends (best effort, log warnings)
- **Launch time:** Selected backend (required, fail if unavailable)
- **Health check:** Both backends (async, cached for 5s)

### 4. Test Architecture for CLI Integration

**Problem:** Integration tests require actual `gemini` binary but want to test failure scenarios.

**Solution: Re-exec testing pattern**

**Pattern (based on [Re-exec testing Go subprocesses](https://rednafi.com/go/test-subprocesses/)):**

```go
// geminicli-go/client_test.go (MODIFY)

// TestHelperProcess is not a real test - it's the subprocess entry point
func TestHelperProcess(t *testing.T) {
    if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
        return
    }
    // Subprocess mode: emulate gemini CLI behavior
    scenario := os.Getenv("TEST_SCENARIO")
    switch scenario {
    case "success":
        // Emit valid stream-json events
        fmt.Println(`{"type":"init","session_id":"test-123","model":"gemini-2.0-flash"}`)
        fmt.Println(`{"type":"result","status":"completed","stats":{"duration_ms":100}}`)
        os.Exit(0)
    case "binary_crash":
        fmt.Fprintln(os.Stderr, "gemini: segmentation fault")
        os.Exit(139)
    case "permission_denied":
        fmt.Fprintln(os.Stderr, "gemini: permission denied")
        os.Exit(126)
    default:
        os.Exit(1)
    }
}

func TestLaunchSuccess(t *testing.T) {
    // Create command that re-runs this test binary
    helperBinary := os.Args[0] // Path to current test binary
    mockClient := &geminicli.Client{
        geminiPath: helperBinary,
    }

    // Override args to run helper test
    config := claudecode.SessionConfig{
        Query: "test query",
        Env: map[string]string{
            "GO_WANT_HELPER_PROCESS": "1",
            "TEST_SCENARIO": "success",
        },
    }

    session, err := mockClient.Launch(config)
    if err != nil {
        t.Fatalf("Launch failed: %v", err)
    }

    result, err := session.Wait()
    if err != nil {
        t.Fatalf("Wait failed: %v", err)
    }
    if result.SessionID != "test-123" {
        t.Errorf("Expected session_id test-123, got %s", result.SessionID)
    }
}

func TestLaunchBinaryCrash(t *testing.T) {
    helperBinary := os.Args[0]
    mockClient := &geminicli.Client{geminiPath: helperBinary}

    config := claudecode.SessionConfig{
        Query: "test",
        Env: map[string]string{
            "GO_WANT_HELPER_PROCESS": "1",
            "TEST_SCENARIO": "binary_crash",
        },
    }

    session, err := mockClient.Launch(config)
    if err != nil {
        t.Fatalf("Launch should not fail immediately: %v", err)
    }

    result, err := session.Wait()
    if err == nil {
        t.Fatal("Expected error from crashed binary")
    }
    if result != nil && result.ExitCode != 139 {
        t.Errorf("Expected exit code 139, got %d", result.ExitCode)
    }
}
```

**Why re-exec pattern:**
- **No binary dependency:** Tests work in CI without installing gemini
- **Failure scenario testing:** Can simulate crashes, permission errors, malformed output
- **Process behavior:** Real subprocess lifecycle (stdin/stdout/stderr, exit codes)
- **Coverage preserved:** Test coverage stats still work (unlike exec'ing external binary)

**Integration with manager tests:**
```go
// hld/session/manager_gemini_test.go (NEW)
//go:build integration

func TestManager_LaunchGeminiSession(t *testing.T) {
    // Create mock Gemini client using re-exec pattern
    helperBinary := os.Args[0]
    mockGeminiClient := geminicli.NewClientWithPath(helperBinary)

    // Inject into manager (requires adding SetGeminiClient method)
    manager, _ := NewManager(nil, mockStore, "")
    manager.SetGeminiClient(mockGeminiClient) // NEW method needed

    config := LaunchSessionConfig{
        SessionConfig: claudecode.SessionConfig{
            Query: "test gemini",
            Env: map[string]string{
                "GO_WANT_HELPER_PROCESS": "1",
                "TEST_SCENARIO": "success",
            },
        },
        CLIBackend: CLIBackendGemini,
    }

    sess, err := manager.LaunchSession(ctx, config, false)
    if err != nil {
        t.Fatalf("Launch failed: %v", err)
    }
    // Assertions...
}
```

**Unit test pattern (no subprocess):**
```go
// For pure logic tests (no CLI process), use mock client interface
type CLIClient interface {
    Launch(config claudecode.SessionConfig) (*claudecode.Session, error)
    GetVersion() (string, error)
    GetPath() string
}

// Mock implementation for unit tests
type mockCLIClient struct {
    launchFunc   func(config) (*claudecode.Session, error)
    versionFunc  func() (string, error)
    pathFunc     func() string
}
```

## Component Boundaries

| Component | Responsibility | Dependencies |
|-----------|---------------|--------------|
| **geminicli.Client** | CLI process lifecycle, stream parsing | claudecode (StreamEvent adapter) |
| **session.Manager** | Backend routing, client initialization | geminicli.Client, claudecode.Client, store |
| **api.SessionHandlers** | Health aggregation, error formatting | session.Manager |
| **session.LaunchError** (NEW) | Structured error propagation | None (pure data) |

## Data Flow Changes

### Before (Current)
```
Frontend → API → Manager → geminicli.Client → gemini process
                                   ↓ (error)
                           generic error string
```

### After (Hardened)
```
Frontend → API → Manager → geminicli.Client → gemini process
                                   ↓ (error with context)
                           LaunchError{category, backend, cause}
                                   ↓
                           API error response with code
```

### Health Check Flow
```
Frontend → API.GetHealth → Manager.IsCLIAvailable(claude)
                         → Manager.GetCLIVersion(claude)
                         → Manager.IsCLIAvailable(gemini)
                         → Manager.GetCLIVersion(gemini)
                         → Aggregate to HealthResponse
```

## Scalability Considerations

| Concern | At 1 backend | At 2 backends | At N backends |
|---------|--------------|---------------|---------------|
| Health check latency | ~5ms (version check) | ~10ms (2 version checks) | Cache + async checks |
| Launch error overhead | Direct error | Categorize + wrap | Same (per-launch cost) |
| Client initialization | Eager (fast) | Lazy + double-check | Lazy pool with LRU |

**Recommendation for N backends:** If more backends added (e.g., OpenAI Codex CLI), introduce `BackendRegistry` pattern with interface-based clients.

## Build Order

### Phase 1: Error Infrastructure (Foundation)
1. **Create** `hld/session/errors.go` with `LaunchError` types
2. **Modify** `manager.go:571` and `585` to categorize and wrap errors
3. **Add tests** for error categorization logic (unit tests, no subprocess)

**Why first:** Error types are dependency-free, enable better debugging immediately.

### Phase 2: Health Endpoint Expansion
1. **Modify** `handlers/sessions.go:1500` GetHealth to check both backends
2. **Update** OpenAPI spec `api/openapi.yaml` for new response structure
3. **Regenerate** `api/server.gen.go` from spec
4. **Add tests** `handlers/sessions_test.go` for multi-backend health scenarios

**Why second:** Health endpoint doesn't affect launch flow, safe to deploy independently.

### Phase 3: Test Infrastructure
1. **Add** `TestHelperProcess` to `geminicli-go/client_test.go`
2. **Create** re-exec test cases for success, crash, permission denied
3. **Add** manager integration tests using helper process pattern
4. **Document** testing pattern in `geminicli-go/README.md`

**Why third:** Tests validate error propagation works, catch regressions.

### Phase 4: Diagnostics Improvements
1. **Add** structured logging to client initialization
2. **Add** `GetLastError()` methods to manager for diagnostics
3. **Expose** backend availability timeline metrics (optional)

**Why last:** Nice-to-have observability, not blocking functionality.

## Dependencies Between Phases

```
Phase 1 (Errors)
    ↓ (error types used by health checks)
Phase 2 (Health)
    ↓ (health checks validated by tests)
Phase 3 (Tests)
    ↓ (tests validate diagnostics)
Phase 4 (Diagnostics)
```

**Can parallelize:** Phase 2 and Phase 3 (minimal overlap).

## Patterns to Follow

### Pattern 1: Lazy Client Initialization with Double-Check Locking
**What:** Initialize clients on first access, cache result, re-init if path changes.

**When:** Backend binary path may not be known at daemon startup or may change at runtime.

**Example:**
```go
func (m *Manager) getGeminiClient() (*geminicli.Client, error) {
    m.initializeGeminiClient() // Re-entrant, uses double-check
    m.mu.RLock()
    defer m.mu.RUnlock()
    if m.geminiClientErr != nil {
        return nil, fmt.Errorf("gemini not available: %w", m.geminiClientErr)
    }
    return m.geminiClient, nil
}

func (m *Manager) initializeGeminiClient() {
    m.mu.Lock()
    defer m.mu.Unlock()
    // Skip if already initialized with same path
    if m.geminiClient != nil && m.geminiPath == m.lastCheckedGemini && m.geminiClientErr == nil {
        return
    }
    // Initialize...
}
```

### Pattern 2: Structured Error Wrapping
**What:** Wrap subprocess errors with context (backend, session, category).

**When:** Need to distinguish error types for user-facing messages or retry logic.

**Example:**
```go
if err != nil {
    return &LaunchError{
        Backend:   CLIBackendGemini,
        SessionID: sessionID,
        Cause:     err,
        Category:  LaunchErrorBinaryNotFound,
    }
}

// Consumer can check category
var launchErr *LaunchError
if errors.As(err, &launchErr) {
    switch launchErr.Category {
    case LaunchErrorBinaryNotFound:
        return "Gemini CLI not installed"
    case LaunchErrorBinaryNotExecutable:
        return "Permission denied on Gemini binary"
    }
}
```

### Pattern 3: Re-exec Testing for Subprocess Behavior
**What:** Test binary spawns itself as subprocess to emulate CLI behavior.

**When:** Need to test process lifecycle without depending on actual binary.

**Example:**
```go
func TestHelperProcess(t *testing.T) {
    if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
        return // Not in subprocess mode
    }
    // Emulate CLI behavior based on TEST_SCENARIO env var
    scenario := os.Getenv("TEST_SCENARIO")
    // ... emit output, exit with code
}

func TestLaunch(t *testing.T) {
    client := &Client{binaryPath: os.Args[0]}
    config.Env["GO_WANT_HELPER_PROCESS"] = "1"
    config.Env["TEST_SCENARIO"] = "success"
    session, _ := client.Launch(config)
    // ... assertions
}
```

## Anti-Patterns to Avoid

### Anti-Pattern 1: Blocking Health Checks
**What:** Health endpoint calls `--version` synchronously for all backends on every request.

**Why bad:** 2+ backends × 100ms version check = 200ms+ health check latency. Load balancer may time out.

**Instead:** Cache version info for 5 seconds, use async goroutines:
```go
type cachedHealth struct {
    health    BackendHealth
    expiresAt time.Time
}

var healthCache sync.Map // map[CLIBackend]cachedHealth

func getCachedBackendHealth(backend CLIBackend) BackendHealth {
    if cached, ok := healthCache.Load(backend); ok {
        if time.Now().Before(cached.expiresAt) {
            return cached.health
        }
    }
    // Refresh cache asynchronously
    go refreshBackendHealth(backend)
    // Return stale or empty health
}
```

### Anti-Pattern 2: Silent Error Swallowing
**What:** Log errors but return generic "launch failed" to API.

**Why bad:** Frontend can't distinguish "binary not found" from "query syntax error", shows useless message.

**Instead:** Propagate structured errors to API layer, map to HTTP status + error codes.

### Anti-Pattern 3: Mocking exec.Cmd Directly
**What:** Use gomock to mock `exec.Command()` calls.

**Why bad:** Can't test actual process behavior (signals, exit codes, stderr). Mocks drift from reality.

**Instead:** Use re-exec pattern or introduce `CLIClient` interface and mock the interface, not `exec.Cmd`.

## Phase-Specific Warnings

| Phase | Likely Pitfall | Mitigation |
|-------|---------------|------------|
| Error Infrastructure | Over-categorization (too many error types) | Start with 4 categories, add more only if distinct handling needed |
| Health Endpoint | Version check timeouts blocking response | Cache with TTL, async refresh, return stale on timeout |
| Test Infrastructure | Helper process hangs in CI | Add timeout to subprocess Wait(), use context.WithTimeout |
| Diagnostics | Metrics explosion (per-session granularity) | Aggregate by backend + error category, not per session |

## New vs Modified Components

### NEW Components
1. **`hld/session/errors.go`** - LaunchError types and categorization
2. **`geminicli-go/client_test.go`** - TestHelperProcess and re-exec tests
3. **`hld/session/manager_gemini_test.go`** - Integration tests for Gemini launch

### MODIFIED Components
1. **`hld/api/handlers/sessions.go:1500`** - GetHealth() to check both backends
2. **`hld/api/openapi.yaml`** - Health response schema with dependencies
3. **`hld/session/manager.go:571,585`** - Wrap launch errors with LaunchError
4. **`hld/session/manager.go`** - Add SetGeminiClient() for test injection (optional)

### NO CHANGES NEEDED
1. **`geminicli-go/client.go`** - Launch logic is correct, errors just need wrapping at manager level
2. **`geminicli-go/stream_adapter.go`** - Event adaptation works, no hardening needed
3. **Store layer** - Error storage already uses string field, categorized errors work

## Confidence Assessment

| Area | Confidence | Reason |
|------|------------|--------|
| Health endpoint pattern | HIGH | Multiple Go health check libraries follow aggregation pattern, verified in alexliesenfeld/health |
| Error propagation | HIGH | Structured error wrapping is standard Go practice, aligns with existing DirectoryNotFoundError pattern |
| Test architecture | HIGH | Re-exec pattern documented in Go stdlib tests, proven technique |
| Performance impact | MEDIUM | Health cache TTL needs tuning based on actual version check latency (untested) |

## Open Questions

1. **Should health endpoint start async goroutines for version checks?**
   - Trade-off: First request is slow (cold cache) vs background goroutines on startup
   - Recommendation: Lazy cache + async refresh on first miss

2. **What's the right cache TTL for health data?**
   - Binary version changes rarely (minutes to hours)
   - Load balancers typically check every 5-30 seconds
   - Recommendation: 10-second TTL, acceptable staleness for faster responses

3. **Should manager expose GetLastError() for debugging?**
   - Useful for "why can't I launch?" diagnostics
   - Could bloat API surface
   - Recommendation: Add only if users report launch issues without clear error messages

## Sources

**Go Health Check Patterns:**
- [alexliesenfeld/health](https://github.com/alexliesenfeld/health) - Health check library for Go showing aggregation pattern
- [heptiolabs/healthcheck](https://pkg.go.dev/github.com/heptiolabs/healthcheck) - Kubernetes liveness/readiness checks
- [etherlabsio/healthcheck](https://github.com/etherlabsio/healthcheck) - Concurrent health checks for dependencies

**CLI Process Testing:**
- [Re-exec testing Go subprocesses](https://rednafi.com/go/test-subprocesses/) - Re-exec pattern explanation
- [Testing CLI Applications in Go](https://calmops.com/programming/golang/go-testing-cli-applications/) - CLI testing approaches
- [testscript: a DSL for testing CLI tools in Go](https://bitfieldconsulting.com/posts/cli-testing) - Alternative testscript approach

**Error Propagation:**
- [Exploring Error Handling Patterns in Go](https://8thlight.com/insights/exploring-error-handling-patterns-in-go) - Error wrapping patterns
- [How to Use errgroup for Parallel Operations in Go](https://oneuptime.com/blog/post/2026-01-07-go-errgroup/view) - Concurrent error handling
