# Phase 7: Multi-Backend Health - Research

**Researched:** 2026-02-12
**Domain:** Health endpoint, multi-backend availability, version reporting, caching patterns, graceful degradation
**Confidence:** HIGH

## Summary

Phase 7 extends the existing `/api/v1/health` endpoint to report availability status for both Claude and Gemini backends. The endpoint currently returns status (ok/degraded) and includes Claude dependency information. This phase adds Gemini to the dependencies object, implements caching with a 10-second TTL to prevent version check timeouts, and updates status logic to reflect multi-backend availability.

The codebase already has the foundation: `GetClaudeVersion()` exists and uses a 5-second timeout, the health endpoint structure includes a `dependencies` object ready for extension, and the SessionManager interface provides `IsCLIAvailable(backend)` and `GetCLIBinaryPath(backend)` methods that work generically across backends. Gemini's `GetVersion()` method exists but lacks timeout protection.

Research confirms best practices: use simple time-based caching with `sync.Map` or struct fields (no external dependencies), check each backend with independent timeouts, return cached results on timeout, and use "degraded" status when one backend is unavailable (not "ok" or "unavailable").

**Primary recommendation:** Add cached health check state with timestamp, check both backends in parallel with 5s timeouts, return "ok" when both available / "degraded" when one missing / "unavailable" when both missing, cache results for 10 seconds to prevent frequent version checks.

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Go stdlib sync | 1.24+ | Mutex for cache protection | Built-in, thread-safe, no dependencies |
| Go stdlib time | 1.24+ | TTL tracking with time.Now() | Built-in, simple time-based expiration |
| Go stdlib context | 1.24+ | Timeout control for version checks | Built-in, standard for cancellation |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| log/slog | 1.24+ | Structured logging | Already in use, log cache hits/misses and version check failures |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Manual caching with time.Now() | github.com/patrickmn/go-cache | External dependency for simple use case, 10s TTL doesn't need LRU/eviction |
| Manual caching | alexliesenfeld/health library | Full-featured health check library, but adds dependency for what's already mostly built |
| Separate goroutines for each backend | Sequential checks with early return | Parallel checks are faster, but add complexity for marginal benefit with caching |

**Installation:**
```bash
# No new dependencies - stdlib only
```

## Architecture Patterns

### Recommended Health Check Structure
```
hld/
├── session/
│   ├── manager.go           # Add GetGeminiVersion() method, cache fields
│   └── types.go             # SessionManager interface (already has IsCLIAvailable)
├── api/
│   ├── handlers/
│   │   └── sessions.go      # GetHealth() - extend for Gemini, add caching logic
│   └── openapi.yaml         # Add gemini to dependencies schema, add unavailable status
```

### Pattern 1: Time-Based Cache with Struct Fields

**What:** Store health check results with timestamp, return cached result if TTL not expired

**When to use:** Infrequently-changing data (backend availability) checked frequently (every health endpoint call)

**Example:**
```go
// Source: Go standard patterns + research from alexliesenfeld/health
type Manager struct {
    // ... existing fields

    // Health check cache
    healthCacheMu      sync.RWMutex
    healthCacheTime    time.Time
    healthCacheStatus  string                // "ok", "degraded", "unavailable"
    healthCacheClaude  *BackendHealthInfo
    healthCacheGemini  *BackendHealthInfo
}

type BackendHealthInfo struct {
    Available    bool
    Path         string
    Version      string
    VersionError string
    Error        string
}

const healthCacheTTL = 10 * time.Second

func (m *Manager) GetHealthStatus() (status string, claude *BackendHealthInfo, gemini *BackendHealthInfo) {
    // Check cache first (read lock)
    m.healthCacheMu.RLock()
    if time.Since(m.healthCacheTime) < healthCacheTTL {
        defer m.healthCacheMu.RUnlock()
        return m.healthCacheStatus, m.healthCacheClaude, m.healthCacheGemini
    }
    m.healthCacheMu.RUnlock()

    // Cache expired, refresh (write lock)
    m.healthCacheMu.Lock()
    defer m.healthCacheMu.Unlock()

    // Double-check after acquiring write lock
    if time.Since(m.healthCacheTime) < healthCacheTTL {
        return m.healthCacheStatus, m.healthCacheClaude, m.healthCacheGemini
    }

    // Check backends
    claudeInfo := m.checkBackendHealth(CLIBackendClaude)
    geminiInfo := m.checkBackendHealth(CLIBackendGemini)

    // Determine overall status
    status := determineStatus(claudeInfo.Available, geminiInfo.Available)

    // Update cache
    m.healthCacheTime = time.Now()
    m.healthCacheStatus = status
    m.healthCacheClaude = claudeInfo
    m.healthCacheGemini = geminiInfo

    return status, claudeInfo, geminiInfo
}

func determineStatus(claudeAvailable, geminiAvailable bool) string {
    if claudeAvailable && geminiAvailable {
        return "ok"
    } else if claudeAvailable || geminiAvailable {
        return "degraded"
    } else {
        return "unavailable"
    }
}
```

**Key insights:**
- Use RLock for reads (common case: cache hit), WLock only for refresh
- Double-check pattern prevents thundering herd when cache expires
- time.Since() is simpler than storing expiration time
- No cleanup needed - cache is fixed size (2 backends)

### Pattern 2: Backend Health Check with Timeout

**What:** Check availability and version for a backend, using cached result if version check times out

**When to use:** Version checks that may hang or be slow

**Example:**
```go
// Source: claudecode-go/client.go GetVersion() pattern + timeout handling
func (m *Manager) checkBackendHealth(backend CLIBackend) *BackendHealthInfo {
    info := &BackendHealthInfo{
        Available: m.IsCLIAvailable(backend),
    }

    if !info.Available {
        info.Error = fmt.Sprintf("%s binary not found in PATH or common locations", backend)
        return info
    }

    // Get path
    info.Path = m.GetCLIBinaryPath(backend)

    // Get version with timeout
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()

    version, err := m.getBackendVersionWithTimeout(ctx, backend)
    if err != nil {
        if ctx.Err() == context.DeadlineExceeded {
            info.VersionError = "Version check timed out after 5 seconds"
            slog.Warn("Backend version check timed out",
                "backend", backend,
                "path", info.Path)
        } else {
            info.VersionError = err.Error()
            slog.Warn("Failed to get backend version",
                "backend", backend,
                "path", info.Path,
                "error", err)
        }
    } else {
        info.Version = version
    }

    return info
}

func (m *Manager) getBackendVersionWithTimeout(ctx context.Context, backend CLIBackend) (string, error) {
    switch backend {
    case CLIBackendClaude:
        // Claude already has timeout in GetVersion()
        return m.GetClaudeVersion()
    case CLIBackendGemini:
        // Gemini needs timeout added
        return m.GetGeminiVersionWithTimeout(ctx)
    default:
        return "", fmt.Errorf("unknown backend: %s", backend)
    }
}
```

**Critical details:**
- Independent timeout per backend (5s each) prevents one slow backend from blocking health check
- Version errors don't mark backend as unavailable - availability is binary presence, version is nice-to-have
- Log warnings for debugging, but don't fail health check
- Context timeout at version check level, not process execution level

### Pattern 3: OpenAPI Schema Extension for Multi-Backend

**What:** Extend HealthResponse schema to include gemini dependency and unavailable status

**When to use:** API contract changes that need to maintain backward compatibility

**Example:**
```yaml
# Source: Existing openapi.yaml HealthResponse + extension for Gemini
HealthResponse:
  type: object
  required:
    - status
    - version
  properties:
    status:
      type: string
      enum: [ok, degraded, unavailable]  # Add unavailable
      example: ok
      description: |
        - ok: Both Claude and Gemini backends available
        - degraded: One backend unavailable
        - unavailable: Both backends unavailable
    version:
      type: string
      example: "0.1.0"
      description: HLD daemon version
    dependencies:
      type: object
      properties:
        claude:
          $ref: '#/components/schemas/BackendHealth'
        gemini:
          $ref: '#/components/schemas/BackendHealth'

BackendHealth:
  type: object
  properties:
    available:
      type: boolean
      description: Whether backend binary is available
    path:
      type: string
      nullable: true
      description: Path to backend binary if available
    version:
      type: string
      nullable: true
      description: Backend version (e.g., "1.0.110")
    version_error:
      type: string
      nullable: true
      description: Error message if version check failed
    error:
      type: string
      nullable: true
      description: Error message if backend is not available
  required:
    - available
```

**Benefits:**
- Backward compatible: existing clients ignore gemini field
- Clients can check specific backend availability
- Version errors are informational, don't affect availability status

### Pattern 4: Gemini GetVersion with Timeout

**What:** Add context-aware version checking to Gemini client, matching Claude's pattern

**When to use:** Version checks that may hang (network issues, slow binaries)

**Example:**
```go
// Location: geminicli-go/client.go
// Pattern: Add GetVersionWithContext method, keep GetVersion for compatibility

// GetVersionWithContext executes gemini --version with context timeout
func (c *Client) GetVersionWithContext(ctx context.Context) (string, error) {
    if c.geminiPath == "" {
        return "", fmt.Errorf("gemini path not set")
    }

    cmd := exec.CommandContext(ctx, c.geminiPath, "--version")
    output, err := cmd.Output()
    if err != nil {
        // Check if it was a timeout
        if ctx.Err() == context.DeadlineExceeded {
            return "", fmt.Errorf("gemini --version timed out after %v", ctx.Err())
        }
        // Check for exit error
        if exitErr, ok := err.(*exec.ExitError); ok {
            return "", fmt.Errorf("gemini --version failed with exit code %d: %s",
                exitErr.ExitCode(), string(exitErr.Stderr))
        }
        return "", fmt.Errorf("failed to execute gemini --version: %w", err)
    }

    return strings.TrimSpace(string(output)), nil
}

// GetVersion executes gemini --version with 5s timeout (for backward compatibility)
func (c *Client) GetVersion() (string, error) {
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    return c.GetVersionWithContext(ctx)
}
```

**Why this pattern:**
- Matches Claude's GetVersion() implementation (already has timeout)
- Context allows caller to control timeout
- Backward compatible: GetVersion() still works with default timeout

### Anti-Patterns to Avoid

- **Cache without TTL:** Stale version info after backend update, users see wrong version until daemon restart
- **Sequential backend checks without timeout:** One slow backend blocks entire health check for 5+ seconds
- **Failing health check on version timeout:** Availability != version info, backend may be usable even if version check hangs
- **No cache double-check:** Multiple requests at cache expiry all trigger refresh simultaneously
- **Exposing internal paths:** Don't show configured path if binary not found (security), show error message only

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Time-based cache expiration | Manual timestamp comparison with cleanup goroutines | time.Since() with struct fields | Simple 10s TTL doesn't need eviction, goroutine is overhead |
| Timeout handling | Manual time.After with channels | context.WithTimeout | Standard library, composable, cancellation support |
| Thread-safe cache | Manual lock-free data structures | sync.RWMutex with struct fields | Proven pattern, read-heavy workload benefits from RLock |
| Health check aggregation | Custom status logic with complex conditionals | Simple truth table (both/one/none available) | Three states (ok/degraded/unavailable) map cleanly to boolean combinations |

**Key insight:** Health check caching for 2 backends with 10s TTL is simple enough that stdlib patterns are optimal. External cache libraries add dependencies for features we don't need (LRU, eviction policies, persistence).

## Common Pitfalls

### Pitfall 1: Thundering Herd on Cache Expiry

**What goes wrong:** Cache expires, multiple concurrent health check requests all refresh simultaneously, triggering N version checks in parallel

**Why it happens:** No double-check pattern after acquiring write lock

**How to avoid:**
1. Use RLock for cache reads
2. On cache miss, release RLock and acquire Lock
3. Double-check cache timestamp after acquiring Lock
4. Only first request refreshes, others get updated cache

**Warning signs:**
- Multiple "checking backend version" log entries at exact same timestamp
- Version check load spikes when cache expires
- Health endpoint latency spikes every 10 seconds

**Detection:**
```go
// WRONG: No double-check, all waiting requests refresh
m.healthCacheMu.Lock()
defer m.healthCacheMu.Unlock()
// Refresh happens even if another goroutine just refreshed

// RIGHT: Double-check prevents redundant refreshes
m.healthCacheMu.Lock()
defer m.healthCacheMu.Unlock()
if time.Since(m.healthCacheTime) < healthCacheTTL {
    return cached  // Another goroutine already refreshed
}
// Only refresh if still expired
```

### Pitfall 2: Version Timeout Marks Backend as Unavailable

**What goes wrong:** Gemini binary exists and works, but `gemini --version` times out, health check reports "unavailable" instead of "degraded with version error"

**Why it happens:** Conflating binary presence (availability) with version metadata (nice-to-have info)

**How to avoid:**
1. Check availability with `IsCLIAvailable()` (binary presence only)
2. Attempt version check separately
3. If version check fails/times out, set `version_error` but keep `available: true`
4. Only mark unavailable if binary not found

**Warning signs:**
- Backend switches from available to unavailable when network/disk is slow
- Version errors show in logs but backend is actually usable
- Frontend shows "backend unavailable" but sessions can launch

**Correct logic:**
```go
// Available is about binary presence
info.Available = m.IsCLIAvailable(backend)

if !info.Available {
    info.Error = "Binary not found"
    return info  // Don't check version if not available
}

// Version is nice-to-have metadata
version, err := m.getVersion(backend)
if err != nil {
    info.VersionError = err.Error()  // Record error but keep Available=true
} else {
    info.Version = version
}
```

### Pitfall 3: Status "ok" When One Backend Missing

**What goes wrong:** Claude available, Gemini not installed, health endpoint returns `status: "ok"`

**Why it happens:** Status logic only checks if **any** backend is available, not **both**

**How to avoid:**
1. "ok" requires BOTH backends available
2. "degraded" means ONE backend available
3. "unavailable" means ZERO backends available
4. Document this in OpenAPI description field

**Warning signs:**
- Status shows "ok" but dependencies shows one backend with `available: false`
- Frontend doesn't warn about missing Gemini even though status is "ok"
- Monitoring alerts don't fire when Gemini disappears

**Correct status logic:**
```go
// WRONG: Returns "ok" if either backend available
if claudeAvailable || geminiAvailable {
    return "ok"
}

// RIGHT: Explicit tri-state logic
if claudeAvailable && geminiAvailable {
    return "ok"
} else if claudeAvailable || geminiAvailable {
    return "degraded"
} else {
    return "unavailable"
}
```

### Pitfall 4: Cache Invalidation on Backend Update

**What goes wrong:** User installs Gemini binary, health endpoint still shows unavailable for 10 seconds due to cache

**Why it happens:** No cache invalidation mechanism when binary paths or availability changes

**How to avoid:**
1. Accept 10s staleness as trade-off for preventing version check spam
2. Consider cache invalidation only on explicit events (config update, backend path change)
3. Document cache TTL in OpenAPI and logs

**Warning signs:**
- Health status doesn't update immediately after binary installation
- Users report "Gemini still shows unavailable" after installing
- Cache TTL is user-visible behavior, not just internal optimization

**Mitigation options:**
```go
// Option 1: Accept 10s staleness (recommended for v1.1)
// Document in API: "Health status cached for 10 seconds"

// Option 2: Invalidate cache on explicit events (future enhancement)
func (m *Manager) UpdateGeminiPath(path string) {
    m.mu.Lock()
    m.geminiPath = path
    m.mu.Unlock()

    // Invalidate health cache to force refresh
    m.healthCacheMu.Lock()
    m.healthCacheTime = time.Time{}  // Zero time forces refresh
    m.healthCacheMu.Unlock()

    m.initializeGeminiClient()
}
```

### Pitfall 5: Not Updating OpenAPI Status Enum

**What goes wrong:** Health endpoint returns "unavailable" status, but OpenAPI schema only allows [ok, degraded], code generation tools fail

**Why it happens:** Schema not updated when adding new status value

**How to avoid:**
1. Update OpenAPI `enum: [ok, degraded, unavailable]` when adding status
2. Regenerate TypeScript types with `make generate`
3. Update frontend to handle new status value

**Warning signs:**
- TypeScript errors: "Type 'unavailable' is not assignable to type 'ok' | 'degraded'"
- API validation errors in logs when both backends missing
- Frontend receives "unavailable" but type system doesn't recognize it

**Required changes:**
```yaml
# hld/api/openapi.yaml
status:
  type: string
  enum: [ok, degraded, unavailable]  # Add unavailable
```

```bash
# Regenerate code
cd hld && make generate
cd humanlayer-wui && bun run generate:api-types
```

## Code Examples

Verified patterns from codebase and research:

### Health Check with Caching

```go
// Location: hld/session/manager.go
// Pattern: Time-based cache with double-check, struct fields

type Manager struct {
    // ... existing fields

    // Health check cache (TTL-based)
    healthCacheMu      sync.RWMutex
    healthCacheTime    time.Time
    healthCacheStatus  string
    healthCacheClaude  *BackendHealthInfo
    healthCacheGemini  *BackendHealthInfo
}

type BackendHealthInfo struct {
    Available    bool
    Path         string
    Version      string
    VersionError string
    Error        string
}

const healthCacheTTL = 10 * time.Second

// GetHealthStatus returns cached health status or refreshes if TTL expired
func (m *Manager) GetHealthStatus() (status string, claude *BackendHealthInfo, gemini *BackendHealthInfo) {
    // Fast path: check cache with read lock
    m.healthCacheMu.RLock()
    cacheAge := time.Since(m.healthCacheTime)
    if cacheAge < healthCacheTTL {
        defer m.healthCacheMu.RUnlock()
        slog.Debug("Health check cache hit", "age_ms", cacheAge.Milliseconds())
        return m.healthCacheStatus, m.healthCacheClaude, m.healthCacheGemini
    }
    m.healthCacheMu.RUnlock()

    // Slow path: refresh cache with write lock
    m.healthCacheMu.Lock()
    defer m.healthCacheMu.Unlock()

    // Double-check: another goroutine may have refreshed while we waited
    if time.Since(m.healthCacheTime) < healthCacheTTL {
        return m.healthCacheStatus, m.healthCacheClaude, m.healthCacheGemini
    }

    // Refresh health check
    slog.Debug("Refreshing health check cache")
    claudeInfo := m.checkBackendHealth(CLIBackendClaude)
    geminiInfo := m.checkBackendHealth(CLIBackendGemini)

    // Determine overall status
    var overallStatus string
    if claudeInfo.Available && geminiInfo.Available {
        overallStatus = "ok"
    } else if claudeInfo.Available || geminiInfo.Available {
        overallStatus = "degraded"
    } else {
        overallStatus = "unavailable"
    }

    // Update cache atomically
    m.healthCacheTime = time.Now()
    m.healthCacheStatus = overallStatus
    m.healthCacheClaude = claudeInfo
    m.healthCacheGemini = geminiInfo

    return overallStatus, claudeInfo, geminiInfo
}
```

### Backend Health Check with Timeout

```go
// Location: hld/session/manager.go
// Pattern: Check availability + version with independent timeout

func (m *Manager) checkBackendHealth(backend CLIBackend) *BackendHealthInfo {
    info := &BackendHealthInfo{
        Available: m.IsCLIAvailable(backend),
    }

    if !info.Available {
        info.Error = fmt.Sprintf("%s CLI not found in PATH or configured location", backend)
        slog.Debug("Backend not available", "backend", backend)
        return info
    }

    // Get binary path
    info.Path = m.GetCLIBinaryPath(backend)

    // Get version with timeout (don't fail health check if version check hangs)
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()

    version, err := m.getBackendVersion(ctx, backend)
    if err != nil {
        if ctx.Err() == context.DeadlineExceeded {
            info.VersionError = "Version check timed out after 5 seconds"
            slog.Warn("Backend version check timed out",
                "backend", backend,
                "path", info.Path)
        } else {
            info.VersionError = err.Error()
            slog.Warn("Failed to get backend version",
                "backend", backend,
                "path", info.Path,
                "error", err)
        }
        // Note: available=true even if version check failed
    } else {
        info.Version = version
        slog.Debug("Backend version retrieved",
            "backend", backend,
            "version", version,
            "path", info.Path)
    }

    return info
}

func (m *Manager) getBackendVersion(ctx context.Context, backend CLIBackend) (string, error) {
    switch backend {
    case CLIBackendClaude:
        // Claude GetVersion already has internal timeout
        return m.GetClaudeVersion()
    case CLIBackendGemini:
        return m.GetGeminiVersion()
    default:
        return "", fmt.Errorf("unknown backend: %s", backend)
    }
}
```

### Gemini GetVersion with Timeout

```go
// Location: geminicli-go/client.go
// Pattern: Match Claude's timeout pattern, context-aware version check

// GetVersion executes gemini --version with 5s timeout
func (c *Client) GetVersion() (string, error) {
    if c.geminiPath == "" {
        return "", fmt.Errorf("gemini path not set")
    }

    // Create command with timeout to prevent hanging
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()

    cmd := exec.CommandContext(ctx, c.geminiPath, "--version")
    output, err := cmd.Output()
    if err != nil {
        // Check if it was a timeout
        if ctx.Err() == context.DeadlineExceeded {
            return "", fmt.Errorf("gemini --version timed out after 5 seconds")
        }
        // Check for exit error to get more details
        if exitErr, ok := err.(*exec.ExitError); ok {
            return "", fmt.Errorf("gemini --version failed with exit code %d: %s",
                exitErr.ExitCode(), string(exitErr.Stderr))
        }
        return "", fmt.Errorf("failed to execute gemini --version: %w", err)
    }

    return strings.TrimSpace(string(output)), nil
}
```

### Health Handler Implementation

```go
// Location: hld/api/handlers/sessions.go
// Pattern: Use SessionManager cache, map to API response

func (h *SessionHandlers) GetHealth(ctx context.Context, req api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
    // Get health status from session manager (cached)
    status, claudeInfo, geminiInfo := h.sessionManager.GetHealthStatus()

    // Map to OpenAPI response type
    var apiStatus api.HealthResponseStatus
    switch status {
    case "ok":
        apiStatus = api.Ok
    case "degraded":
        apiStatus = api.Degraded
    case "unavailable":
        apiStatus = api.Unavailable
    default:
        apiStatus = api.Degraded  // Fallback
    }

    response := api.GetHealth200JSONResponse{
        Status:  apiStatus,
        Version: h.version,  // HLD daemon version
    }

    // Build dependencies object
    response.Dependencies = &struct {
        Claude *struct {
            Available    bool    `json:"available"`
            Error        *string `json:"error,omitempty"`
            Path         *string `json:"path,omitempty"`
            Version      *string `json:"version,omitempty"`
            VersionError *string `json:"version_error,omitempty"`
        } `json:"claude,omitempty"`
        Gemini *struct {
            Available    bool    `json:"available"`
            Error        *string `json:"error,omitempty"`
            Path         *string `json:"path,omitempty"`
            Version      *string `json:"version,omitempty"`
            VersionError *string `json:"version_error,omitempty"`
        } `json:"gemini,omitempty"`
    }{
        Claude: &struct {
            Available    bool    `json:"available"`
            Error        *string `json:"error,omitempty"`
            Path         *string `json:"path,omitempty"`
            Version      *string `json:"version,omitempty"`
            VersionError *string `json:"version_error,omitempty"`
        }{
            Available:    claudeInfo.Available,
            Error:        stringPtr(claudeInfo.Error),
            Path:         stringPtr(claudeInfo.Path),
            Version:      stringPtr(claudeInfo.Version),
            VersionError: stringPtr(claudeInfo.VersionError),
        },
        Gemini: &struct {
            Available    bool    `json:"available"`
            Error        *string `json:"error,omitempty"`
            Path         *string `json:"path,omitempty"`
            Version      *string `json:"version,omitempty"`
            VersionError *string `json:"version_error,omitempty"`
        }{
            Available:    geminiInfo.Available,
            Error:        stringPtr(geminiInfo.Error),
            Path:         stringPtr(geminiInfo.Path),
            Version:      stringPtr(geminiInfo.Version),
            VersionError: stringPtr(geminiInfo.VersionError),
        },
    }

    return response, nil
}

func stringPtr(s string) *string {
    if s == "" {
        return nil
    }
    return &s
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Single backend health (Claude only) | Multi-backend health (Claude + Gemini) | Phase 7 (v1.1) | Visibility into which backends are available, inform frontend which options to show |
| No caching, version check per request | 10s TTL cache | Health check best practice 2024+ | Prevents "denial of service" via health check spam, reduces version check load |
| Binary status only | Binary + version information | Modern health checks | Debugging: version mismatch issues visible, users know which CLI version is running |
| ok/degraded binary status | ok/degraded/unavailable tri-state | Multi-backend pattern | Distinguishes "one backend down" from "all backends down" for operational clarity |

**Deprecated/outdated:**
- **No health check caching:** Modern services cache health results to prevent expensive checks on every request
- **Single backend reporting:** Multi-backend systems need per-dependency health visibility
- **No timeout on version checks:** Can cause health endpoint to hang if binary misbehaves

## Open Questions

1. **Cache invalidation on binary installation**
   - What we know: 10s cache means newly installed binary won't show as available immediately
   - What's unclear: Is 10s staleness acceptable, or should we invalidate on specific events?
   - Recommendation: Accept 10s staleness for v1.1, document in API. Future: invalidate on config update if users complain.

2. **Health check during daemon startup**
   - What we know: Backends are initialized on daemon startup, may fail
   - What's unclear: Should health endpoint return "ok" if no backends available, or should daemon refuse to start?
   - Recommendation: Daemon starts in degraded mode (existing pattern from Phase 5), health endpoint shows degraded/unavailable until backends become available.

3. **Gemini version check reliability**
   - What we know: Claude has `--version`, Gemini has `--version` (confirmed in client code)
   - What's unclear: Does Gemini version check have same reliability/performance as Claude?
   - Recommendation: Implement timeout (5s) and treat version errors as non-fatal, same as Claude.

4. **Frontend polling frequency**
   - What we know: Frontend may poll health endpoint to show backend status
   - What's unclear: Does 10s cache TTL align with expected frontend polling interval?
   - Recommendation: 10s is reasonable, prevents excessive checks. Frontend should poll no faster than 10s to benefit from cache.

## Sources

### Primary (HIGH confidence)
- Existing codebase patterns:
  - `hld/api/handlers/sessions.go` lines 1551-1617 - Current GetHealth implementation (Claude only)
  - `hld/api/openapi.yaml` lines 1221-1261 - HealthResponse schema with dependencies structure
  - `claudecode-go/client.go` lines 117-149 - GetVersion() with 5s timeout pattern
  - `geminicli-go/client.go` lines 59-67 - GetVersion() without timeout (needs enhancement)
  - `hld/session/manager.go` lines 2592-2653 - IsCLIAvailable, GetCLIBinaryPath methods
  - `hld/session/types.go` lines 129-177 - SessionManager interface

### Secondary (MEDIUM confidence)
- [How to Implement Health Checks in Go for Kubernetes](https://oneuptime.com/blog/post/2026-01-07-go-health-checks-kubernetes/view) - 2026 best practices for health check patterns
- [alexliesenfeld/health Go package](https://pkg.go.dev/github.com/alexliesenfeld/health) - Health check library patterns, cache duration patterns
- [go-cache package documentation](https://pkg.go.dev/github.com/patrickmn/go-cache) - In-memory cache patterns with TTL
- [Design a TTL based in-memory cache in golang](https://nulpointerexception.com/2023/03/19/design-a-ttl-based-in-memory-cache-in-golang/) - TTL cache implementation patterns

### Tertiary (LOW confidence)
- WebSearch: General Go caching patterns - implementation examples, not authoritative

## Metadata

**Confidence breakdown:**
- OpenAPI schema extension: HIGH - straightforward addition, existing pattern clear
- Caching implementation: HIGH - stdlib patterns, 10s TTL is simple, no edge cases
- Timeout handling: HIGH - Claude already has pattern, applying same to Gemini
- Status logic (ok/degraded/unavailable): HIGH - simple boolean combinations, well-defined
- Cache invalidation strategy: MEDIUM - trade-off between staleness and complexity, v1.1 accepts 10s delay

**Research date:** 2026-02-12
**Valid until:** ~60 days (2026-04-12) - Go stdlib stable, health check patterns mature, caching is simple time-based

Sources:
- [How to Implement Health Checks in Go for Kubernetes](https://oneuptime.com/blog/post/2026-01-07-go-health-checks-kubernetes/view)
- [alexliesenfeld/health Go package](https://pkg.go.dev/github.com/alexliesenfeld/health)
- [go-cache package documentation](https://pkg.go.dev/github.com/patrickmn/go-cache)
- [Design a TTL based in-memory cache in golang](https://nulpointerexception.com/2023/03/19/design-a-ttl-based-in-memory-cache-in-golang/)
- [Implementing Caching in Go using sync.Map](https://reintech.io/blog/implementing-caching-in-go-using-sync-map-package)
- [health-go library](https://pkg.go.dev/github.com/jkratz55/health-go)
