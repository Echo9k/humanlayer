# Phase 5: Concurrent Safety - Research

**Researched:** 2026-02-12
**Domain:** Concurrent session launches, file locking, process isolation, database migrations
**Confidence:** HIGH

## Summary

Phase 5 ensures multiple CLI sessions can launch concurrently without corrupting shared state. The primary risks are: (1) concurrent writes to `~/.gemini/settings.json` causing JSON corruption, (2) environment variable leakage between sessions when using `os.Environ()` as a baseline, (3) existing sessions missing `cli_backend` values after migration, and (4) unstructured errors preventing programmatic handling. All four have well-established solutions in Go: file locking with gofrs/flock, minimal environment construction, SQL UPDATE backfill statements, and typed error structs.

The codebase already has migration infrastructure (schema_version table, idempotent migrations), error type patterns (store.NotFoundError with Unwrap), and environment handling in claudecode-go and geminicli-go clients. This phase extends those patterns rather than introducing new architectural approaches.

**Primary recommendation:** Add file locking to `geminicli-go/setup.go:writeGeminiSettings()`, replace `os.Environ()` with minimal env construction in both clients, add migration 20 to backfill cli_backend, and create `session.LaunchError` struct with Category/Message/Path/Recovery/Metadata fields.

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

**Lock contention behavior:**
- Retry with exponential backoff (up to ~2s) when file lock is held, then fail
- On timeout, show specific lock error: "Settings file locked by another session. Try again or check for stale processes."
- Auto-clean stale locks: if lock holder PID is dead, break the lock and proceed
- Lock scope: release immediately after write completes — don't hold through CLI launch

**Error detail level:**
- Typed Go struct: LaunchError with Category, Message, Path, Recovery, Metadata fields
- Rich metadata on errors: include binary path checked, env context, OS info for debugging
- Phase 6 (Error Visibility) can selectively expose fields to the UI
- Error categories as defined in requirements: binary_not_found, permission_denied, start_failed, config_invalid

**Migration strategy:**
- Auto-migrate on daemon startup — zero friction, users never run a separate command
- Log what changed: "Backfilled N sessions to cli_backend='claude'" in daemon log
- On migration failure: start in degraded mode with error logged, don't refuse to start
- Default backend for new sessions: configurable via env var (e.g., HUMANLAYER_DEFAULT_BACKEND), defaulting to 'claude'
- cli_backend column should store arbitrary string values (not enum) — future backends coming

### Claude's Discretion

- Recovery hint content and whether to include them in LaunchError
- Error type package location (shared package vs launcher package)
- Exact backoff timing and jitter for lock retries
- Lock file format and location

### Deferred Ideas (OUT OF SCOPE)

- Baseten backend support — future milestone
- OpenRouter backend support — future milestone
</user_constraints>

## Standard Stack

### Core

| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| github.com/gofrs/flock | latest | File locking (flock) | Most popular Go flock library, thread-safe, 3.6K stars, supports context-based locking with retries |
| Go stdlib os/exec | 1.24+ | Process environment construction | Built-in, no dependencies, `cmd.Env` provides per-process isolation |
| Go stdlib database/sql | 1.24+ | Database migrations | Already in use, SQLite with WAL mode enabled for concurrent access |
| github.com/cenkalti/backoff/v4 | v4.x | Exponential backoff | Industry standard (2.8K stars), supports context cancellation, built-in jitter |

### Supporting

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| log/slog | 1.24+ | Structured logging | Already in use for migration logging and lock debugging |
| errors | 1.24+ | Error wrapping | Go 1.13+ `errors.Is`, `errors.As` for typed error checking |

### Alternatives Considered

| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| gofrs/flock | Manual syscall.Flock | gofrs/flock is cross-platform, handles edge cases (EAGAIN on BSD), provides TryLock/TryRLock |
| cenkalti/backoff | Hand-rolled retry | Backoff library provides jitter, context support, proven exponential algorithm |
| Typed error structs | Sentinel errors only | Structs carry metadata (path, PID, category), enable richer error messages |
| Minimal env construction | os.Environ() baseline | os.Environ() risks leakage if anything calls os.Setenv(), minimal env guarantees isolation |

**Installation:**
```bash
go get github.com/gofrs/flock@latest
go get github.com/cenkalti/backoff/v4@latest
```

## Architecture Patterns

### Recommended Project Structure
```
geminicli-go/
├── setup.go              # Add lockSettingsFile() helper
├── setup_test.go         # Test concurrent writes
claudecode-go/
├── client.go             # Replace os.Environ() with buildMinimalEnv()
hld/
├── session/
│   ├── errors.go         # NEW: LaunchError struct
│   ├── manager.go        # Use LaunchError in client initialization
├── store/
│   ├── sqlite.go         # Add migration 20 for cli_backend backfill
```

### Pattern 1: File Locking with Retry and Stale Lock Detection

**What:** Acquire exclusive lock before writing JSON file, retry with exponential backoff on contention, auto-clean stale locks

**When to use:** Any concurrent writes to shared files (`~/.gemini/settings.json`, config files)

**Example:**
```go
// Source: Based on gofrs/flock patterns + user requirements
package geminicli

import (
    "context"
    "fmt"
    "os"
    "time"

    "github.com/cenkalti/backoff/v4"
    "github.com/gofrs/flock"
)

func lockSettingsFile(ctx context.Context, path string) (*flock.Flock, error) {
    lockPath := path + ".lock"
    fileLock := flock.New(lockPath)

    // Configure backoff: initial 50ms, max 2s total
    b := backoff.NewExponentialBackOff()
    b.InitialInterval = 50 * time.Millisecond
    b.MaxInterval = 500 * time.Millisecond
    b.MaxElapsedTime = 2 * time.Second

    err := backoff.Retry(func() error {
        locked, err := fileLock.TryLock()
        if err != nil {
            return backoff.Permanent(err)
        }
        if !locked {
            // Check for stale lock by reading PID from lock metadata
            if isLockStale(lockPath) {
                // Break stale lock and retry immediately
                _ = os.Remove(lockPath)
                return fmt.Errorf("stale lock detected, cleaned up")
            }
            return fmt.Errorf("lock held by another process")
        }
        return nil
    }, backoff.WithContext(b, ctx))

    if err != nil {
        return nil, fmt.Errorf("settings file locked by another session. Try again or check for stale processes: %w", err)
    }

    return fileLock, nil
}

func writeGeminiSettings(path string, settings *GeminiSettings) error {
    ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
    defer cancel()

    // Acquire lock with retry
    fileLock, err := lockSettingsFile(ctx, path)
    if err != nil {
        return err
    }
    defer fileLock.Unlock() // Release immediately after write

    // Write JSON (existing code)
    // ...

    return nil
}

// Helper to detect stale locks
func isLockStale(lockPath string) bool {
    // Simple version: check if lock file is older than 30 seconds
    // Production: store PID in lock file, check if process is running
    info, err := os.Stat(lockPath)
    if err != nil {
        return false
    }
    return time.Since(info.ModTime()) > 30*time.Second
}
```

**Critical details:**
- Lock scope: acquire before write, release immediately after (don't hold during CLI launch)
- Stale detection: check if lock holder PID is still running, break lock if dead
- Backoff timing: 50ms initial, 500ms max interval, 2s total timeout
- Context cancellation: respect context timeout, clean up lock on cancel

### Pattern 2: Minimal Environment Construction

**What:** Build process environment from scratch with only required variables, never use `os.Environ()` as baseline

**When to use:** All subprocess launches (claudecode.Client, geminicli.Client) where environment isolation is critical

**Example:**
```go
// Source: Based on os/exec patterns + research findings
func buildMinimalEnv(additionalVars map[string]string) []string {
    // Start with only essential system variables
    baseEnv := []string{
        "PATH=" + os.Getenv("PATH"),
        "HOME=" + os.Getenv("HOME"),
        "USER=" + os.Getenv("USER"),
        // Add only what's actually needed by CLI tools
    }

    // Append session-specific variables
    for k, v := range additionalVars {
        baseEnv = append(baseEnv, k+"="+v)
    }

    return baseEnv
}

// In claudecode-go/client.go Launch():
if config.Env != nil {
    cmd.Env = buildMinimalEnv(config.Env)  // SAFE: No os.Environ()
}

// In geminicli-go/client.go Launch():
if config.Env != nil {
    cmd.Env = buildMinimalEnv(config.Env)  // SAFE: No os.Environ()
}
```

**Why this matters:**
- `os.Environ()` copies **current process state** at call time
- If sessions overlap and anything calls `os.Setenv()`, all subsequent launches inherit those changes
- Minimal env construction guarantees no leakage between concurrent sessions

### Pattern 3: Database Migration with Backfill

**What:** Add column with DEFAULT, then UPDATE existing rows to backfill values

**When to use:** Adding non-nullable columns to tables with existing data

**Example:**
```go
// Source: Existing migration patterns in hld/store/sqlite.go
// Migration 20: Backfill cli_backend for existing sessions
if currentVersion < 20 {
    slog.Info("Applying migration 20: Backfill cli_backend for existing sessions")

    // Column already added in initSchema with DEFAULT 'claude'
    // Now backfill existing NULL rows
    result, err := s.db.Exec(`
        UPDATE sessions
        SET cli_backend = 'claude'
        WHERE cli_backend IS NULL
    `)
    if err != nil {
        // Don't fail startup on backfill error
        slog.Error("Failed to backfill cli_backend, continuing in degraded mode", "error", err)
    } else {
        rowsAffected, _ := result.RowsAffected()
        if rowsAffected > 0 {
            slog.Info("Backfilled cli_backend for existing sessions", "count", rowsAffected)
        }
    }

    // Record migration even if backfill failed
    _, err = s.db.Exec(`
        INSERT INTO schema_version (version, description)
        VALUES (20, 'Backfill cli_backend=claude for existing sessions')
    `)
    if err != nil {
        return fmt.Errorf("failed to record migration 20: %w", err)
    }

    slog.Info("Migration 20 applied successfully")
}
```

**Key insight:** DEFAULT only applies to new INSERTs. Existing rows remain NULL unless explicitly backfilled with UPDATE.

### Pattern 4: Typed Error Structs with Categories

**What:** Define error type with Category field for programmatic handling, plus rich metadata for debugging

**When to use:** Errors that need structured handling (launch failures, validation errors)

**Example:**
```go
// Source: Existing patterns in hld/store/errors.go + user requirements
package session

import "fmt"

// LaunchErrorCategory represents the category of launch error
type LaunchErrorCategory string

const (
    LaunchErrorBinaryNotFound   LaunchErrorCategory = "binary_not_found"
    LaunchErrorPermissionDenied LaunchErrorCategory = "permission_denied"
    LaunchErrorStartFailed      LaunchErrorCategory = "start_failed"
    LaunchErrorConfigInvalid    LaunchErrorCategory = "config_invalid"
)

// LaunchError represents a structured error from session launch
type LaunchError struct {
    Category LaunchErrorCategory    // Error category for programmatic handling
    Message  string                  // Human-readable error message
    Path     string                  // Binary path that was checked (if applicable)
    Recovery string                  // Optional recovery hint
    Metadata map[string]interface{}  // Additional context (OS, env vars, etc.)
}

func (e *LaunchError) Error() string {
    if e.Recovery != "" {
        return fmt.Sprintf("%s: %s. %s", e.Category, e.Message, e.Recovery)
    }
    return fmt.Sprintf("%s: %s", e.Category, e.Message)
}

// Example usage in session/manager.go:
func (m *Manager) getClaudeClient() (*claudecode.Client, error) {
    m.initializeClaudeClient()
    m.mu.RLock()
    defer m.mu.RUnlock()

    if m.claudeClientErr != nil {
        return nil, &LaunchError{
            Category: LaunchErrorBinaryNotFound,
            Message:  "Claude CLI not found",
            Path:     m.claudePath,
            Recovery: "Install Claude CLI with: npm install -g @anthropic-ai/claude",
            Metadata: map[string]interface{}{
                "PATH":           os.Getenv("PATH"),
                "configured_path": m.claudePath,
                "os":             runtime.GOOS,
            },
        }
    }
    return m.client, nil
}
```

**Benefits:**
- Phase 6 can check `errors.As(err, &LaunchError{})` and display category-specific UI
- Metadata available for debugging without polluting user-facing messages
- Recovery hints guide users to solutions

### Anti-Patterns to Avoid

- **Holding locks during long operations:** Lock scope must be minimal (write only), not held through CLI launch or validation
- **Using `os.Environ()` as baseline:** Creates race condition if any code calls `os.Setenv()`, use minimal env construction
- **DEFAULT without backfill:** Existing rows remain NULL, breaking queries that assume non-NULL values
- **Generic error messages:** "Failed to start session" doesn't tell user what to do, use typed errors with recovery hints

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| File locking with retry | Custom flock wrapper with sleep loops | gofrs/flock + cenkalti/backoff | Edge cases: EAGAIN on BSD, lock file cleanup on crash, thread safety, jitter to prevent thundering herd |
| Exponential backoff | `time.Sleep(delay); delay *= 2` | cenkalti/backoff | Handles jitter (prevents synchronized retries), context cancellation, max elapsed time, proven algorithm |
| Process environment isolation | Filter os.Environ() to remove session vars | Build minimal env from scratch | Filtering is error-prone (what if new var added?), minimal construction is explicit and safe |
| Stale lock detection | Time-based heuristics only | PID-based validation | Time-based fails if system clock changes, PID check is definitive (process alive or not) |
| Error categorization | String parsing of error messages | Typed error structs | String parsing breaks on message changes, typed errors provide API stability |

**Key insight:** File locking seems simple but has many failure modes (stale locks, process crashes, platform differences). gofrs/flock handles these edge cases with years of production testing across platforms.

## Common Pitfalls

### Pitfall 1: Environment Variable Leakage Between Concurrent Sessions

**What goes wrong:** Using `os.Environ()` as baseline for subprocess environment causes session-specific variables (HUMANLAYER_SESSION_ID) to leak between concurrent launches

**Why it happens:** `os.Environ()` returns a **snapshot of the current process environment**. If sessions overlap in time and any code modifies environment (even in other goroutines via unsafe patterns), all subsequently-launched processes inherit those changes.

**Current code (UNSAFE):**
```go
// claudecode-go/client.go:325 and geminicli-go/client.go:78
if config.Env != nil {
    cmd.Env = os.Environ()  // DANGER: Copies current state
    for k, v := range config.Env {
        cmd.Env = append(cmd.Env, k+"="+v)
    }
}
```

**How to avoid:**
1. Build minimal environment from scratch (PATH/HOME/USER only)
2. Never call `os.Setenv()` in daemon code
3. Test with concurrent launches (spawn 2 sessions within 50ms, verify env vars don't cross-contaminate)

**Warning signs:**
- Approvals appearing in wrong session's history
- MCP server receiving session_id from different session
- Intermittent failures only under concurrent load

**Detection in tests:**
```go
func TestConcurrentLaunchIsolation(t *testing.T) {
    // Launch two sessions simultaneously with different session IDs
    sessionA := "session-a"
    sessionB := "session-b"

    var wg sync.WaitGroup
    wg.Add(2)

    go func() {
        defer wg.Done()
        config := SessionConfig{Env: map[string]string{"HUMANLAYER_SESSION_ID": sessionA}}
        // Launch and verify env contains only sessionA
    }()

    go func() {
        defer wg.Done()
        config := SessionConfig{Env: map[string]string{"HUMANLAYER_SESSION_ID": sessionB}}
        // Launch and verify env contains only sessionB
    }()

    wg.Wait()
}
```

### Pitfall 2: Lock File Orphaned by Process Crash

**What goes wrong:** Process acquires lock, crashes before releasing it, subsequent launches timeout waiting for lock

**Why it happens:** File locks are advisory, not mandatory. If process dies ungracefully, lock file remains on disk

**How to avoid:**
1. Store lock holder PID in lock file metadata
2. Before timeout, check if PID is still running (`os.FindProcess(pid).Signal(syscall.Signal(0))`)
3. If process dead, break lock and proceed

**Warning signs:**
- All launches fail with "lock timeout" after a crash
- Manual deletion of `~/.gemini/settings.json.lock` fixes issue
- Stale lock file older than any running process

**Implementation:**
```go
func isProcessRunning(pid int) bool {
    process, err := os.FindProcess(pid)
    if err != nil {
        return false
    }
    // Send signal 0 to check if process exists without killing it
    err = process.Signal(syscall.Signal(0))
    return err == nil
}

func isLockStale(lockPath string) bool {
    // Read PID from lock file
    data, err := os.ReadFile(lockPath)
    if err != nil {
        return false
    }

    var pid int
    if _, err := fmt.Sscanf(string(data), "%d", &pid); err != nil {
        return true // Invalid lock file
    }

    return !isProcessRunning(pid)
}
```

### Pitfall 3: Migration Backfill Assumes NULL Equals Missing

**What goes wrong:** Migration adds column with DEFAULT 'claude', but existing rows have NULL. Code assumes non-NULL, queries fail or return unexpected results.

**Why it happens:** SQL DEFAULT only applies to new rows. ALTER TABLE ADD COLUMN doesn't modify existing data.

**How to avoid:**
1. Always follow column addition with UPDATE to backfill
2. Log rows affected: "Backfilled N sessions"
3. If backfill fails, log error but continue (degraded mode)

**Warning signs:**
- Queries return NULL for cli_backend on old sessions
- Session list shows empty backend column
- Type conversion errors when mapping NULL to Go string

**Correct migration:**
```go
// WRONG: Only adds column, existing rows remain NULL
_, err := db.Exec(`ALTER TABLE sessions ADD COLUMN cli_backend TEXT DEFAULT 'claude'`)

// RIGHT: Add column, then backfill
_, err := db.Exec(`ALTER TABLE sessions ADD COLUMN cli_backend TEXT DEFAULT 'claude'`)
if err != nil {
    return err
}

result, err := db.Exec(`UPDATE sessions SET cli_backend = 'claude' WHERE cli_backend IS NULL`)
if err != nil {
    slog.Error("Backfill failed, continuing in degraded mode", "error", err)
} else {
    rowsAffected, _ := result.RowsAffected()
    slog.Info("Backfilled cli_backend", "count", rowsAffected)
}
```

### Pitfall 4: Lock Held Too Long Causes Cascading Timeouts

**What goes wrong:** Lock acquired before settings write, held through entire CLI launch process (10+ seconds), all other sessions timeout waiting

**Why it happens:** Misunderstanding of lock scope — only the settings.json write needs protection, not the subprocess launch

**How to avoid:**
1. Acquire lock immediately before write
2. Release lock immediately after write completes
3. Never hold lock during subprocess execution or validation

**Warning signs:**
- Lock timeouts increase with session launch time
- Concurrent launches always fail even though settings.json is valid
- Lock acquisition takes as long as CLI launch duration

**Correct scope:**
```go
// WRONG: Lock held during entire launch
func LaunchSession() error {
    lock, _ := lockSettingsFile()
    defer lock.Unlock()  // Released after entire launch completes

    writeSettings()     // 10ms
    launchCLI()         // 5000ms - lock held unnecessarily!
}

// RIGHT: Lock only during write
func LaunchSession() error {
    func() {
        lock, _ := lockSettingsFile()
        defer lock.Unlock()  // Released immediately
        writeSettings()      // 10ms - lock held only here
    }()

    launchCLI()  // 5000ms - no lock held
}
```

### Pitfall 5: Backoff Without Jitter Creates Thundering Herd

**What goes wrong:** 10 sessions launch simultaneously, all retry lock acquisition at exact same intervals (50ms, 100ms, 200ms), contention never resolves

**Why it happens:** Synchronized retries — all goroutines use identical backoff timing

**How to avoid:**
1. Use backoff library with built-in jitter (cenkalti/backoff)
2. Never implement `time.Sleep(delay); delay *= 2` manually
3. Jitter randomizes retry timing to prevent synchronization

**Warning signs:**
- Lock timeouts increase linearly with number of concurrent sessions
- Retries cluster at predictable intervals in logs
- Adding more sessions makes problem worse, not just slower

**Implementation:**
```go
// cenkalti/backoff automatically adds jitter
b := backoff.NewExponentialBackOff()
b.InitialInterval = 50 * time.Millisecond
b.MaxInterval = 500 * time.Millisecond
b.Multiplier = 1.5
// Jitter is built-in, randomizes retry timing
```

## Code Examples

Verified patterns from codebase and research:

### Concurrent Settings Write with Locking

```go
// Location: geminicli-go/setup.go
// Pattern: File locking with retry, stale lock detection, immediate release

import (
    "context"
    "github.com/cenkalti/backoff/v4"
    "github.com/gofrs/flock"
)

func writeGeminiSettings(path string, settings *GeminiSettings) error {
    ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
    defer cancel()

    // Lock acquisition with retry
    lockPath := path + ".lock"
    fileLock := flock.New(lockPath)

    b := backoff.NewExponentialBackOff()
    b.InitialInterval = 50 * time.Millisecond
    b.MaxInterval = 500 * time.Millisecond
    b.MaxElapsedTime = 2 * time.Second

    err := backoff.Retry(func() error {
        locked, err := fileLock.TryLock()
        if err != nil {
            return backoff.Permanent(err)
        }
        if !locked {
            if isLockStale(lockPath) {
                _ = os.Remove(lockPath)
                return fmt.Errorf("stale lock cleaned")
            }
            return fmt.Errorf("lock held")
        }
        return nil
    }, backoff.WithContext(b, ctx))

    if err != nil {
        return fmt.Errorf("settings file locked by another session. Try again or check for stale processes: %w", err)
    }
    defer fileLock.Unlock()  // Release immediately after write

    // Existing write logic (ensure directory, marshal JSON, write file)
    // ...

    return nil
}
```

### Minimal Environment Construction

```go
// Location: claudecode-go/client.go and geminicli-go/client.go
// Pattern: Build env from scratch, no os.Environ()

func buildMinimalEnv(sessionVars map[string]string) []string {
    env := []string{
        "PATH=" + os.Getenv("PATH"),
        "HOME=" + os.Getenv("HOME"),
        "USER=" + os.Getenv("USER"),
    }

    for k, v := range sessionVars {
        env = append(env, k+"="+v)
    }

    return env
}

// In Launch():
if config.Env != nil {
    cmd.Env = buildMinimalEnv(config.Env)
} else {
    cmd.Env = buildMinimalEnv(nil)  // Still use minimal env, not os.Environ()
}
```

### Database Migration with Backfill

```go
// Location: hld/store/sqlite.go
// Pattern: Add column, backfill existing rows, log count, degrade gracefully on error

if currentVersion < 20 {
    slog.Info("Applying migration 20: Backfill cli_backend for existing sessions")

    // Column already exists from initSchema DEFAULT
    result, err := s.db.Exec(`
        UPDATE sessions
        SET cli_backend = 'claude'
        WHERE cli_backend IS NULL
    `)

    if err != nil {
        slog.Error("Failed to backfill cli_backend, continuing in degraded mode", "error", err)
    } else {
        rowsAffected, _ := result.RowsAffected()
        if rowsAffected > 0 {
            slog.Info("Backfilled cli_backend for existing sessions", "count", rowsAffected)
        }
    }

    _, err = s.db.Exec(`
        INSERT INTO schema_version (version, description)
        VALUES (20, 'Backfill cli_backend=claude for existing sessions')
    `)
    if err != nil {
        return fmt.Errorf("failed to record migration 20: %w", err)
    }

    slog.Info("Migration 20 applied successfully")
}
```

### Typed Error with Metadata

```go
// Location: hld/session/errors.go (NEW FILE)
// Pattern: Struct with Category, Message, Recovery, Metadata

type LaunchError struct {
    Category LaunchErrorCategory
    Message  string
    Path     string
    Recovery string
    Metadata map[string]interface{}
}

func (e *LaunchError) Error() string {
    if e.Recovery != "" {
        return fmt.Sprintf("%s: %s. %s", e.Category, e.Message, e.Recovery)
    }
    return fmt.Sprintf("%s: %s", e.Category, e.Message)
}

// Usage:
if m.claudeClientErr != nil {
    return nil, &LaunchError{
        Category: LaunchErrorBinaryNotFound,
        Message:  "Claude CLI not found in PATH or common locations",
        Path:     m.claudePath,
        Recovery: "Install with: npm install -g @anthropic-ai/claude",
        Metadata: map[string]interface{}{
            "PATH": os.Getenv("PATH"),
            "configured_path": m.claudePath,
            "checked_paths": commonPaths,
        },
    }
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| os.Environ() baseline for subprocess env | Minimal env construction (PATH/HOME/USER only) | 2024+ best practice | Prevents env var leakage between concurrent processes |
| Time-based stale lock detection | PID-based validation (os.FindProcess + Signal(0)) | Standard in production systems | Definitive answer if lock holder is alive |
| ADD COLUMN DEFAULT only | ADD COLUMN + UPDATE backfill + log count | Database migration best practice | Ensures existing rows have values, not NULL |
| Generic error messages | Typed error structs with categories + metadata | Go 1.13+ with errors.Is/As | Programmatic error handling, richer debugging context |
| Manual retry loops | Backoff libraries with jitter | Standard in distributed systems | Prevents thundering herd, respects context cancellation |

**Deprecated/outdated:**
- **os.Environ() as subprocess baseline:** Creates race condition in concurrent environments, replaced by minimal env construction
- **Time-based stale lock detection:** Fails on clock changes, replaced by PID-based validation
- **Holding locks during long operations:** Causes cascading timeouts, replaced by minimal lock scope (write only)

## Open Questions

1. **Lock file location**
   - What we know: Lock should be adjacent to target file (`settings.json.lock`)
   - What's unclear: Should lock be in `/tmp` for automatic cleanup on reboot?
   - Recommendation: Use `{file}.lock` pattern (same directory as target), implement stale detection to clean orphaned locks

2. **PID storage format in lock file**
   - What we know: Need to store lock holder PID for stale detection
   - What's unclear: Plain text PID, JSON with timestamp, or use flock's built-in metadata?
   - Recommendation: Start simple with plain text PID (single line), add timestamp later if needed

3. **Backoff jitter amount**
   - What we know: cenkalti/backoff has default jitter implementation
   - What's unclear: Is default jitter (0.5 multiplier) sufficient for our use case?
   - Recommendation: Use library defaults, monitor lock contention in logs, adjust if needed

4. **Error recovery hint verbosity**
   - What we know: Recovery field should guide users to solutions
   - What's unclear: How detailed? Include URLs to docs? Platform-specific commands?
   - Recommendation: Start with command-line hints ("Install with: npm install -g ..."), add doc URLs in Phase 6 when UI can display them

5. **Degraded mode behavior on migration failure**
   - What we know: "Start in degraded mode with error logged, don't refuse to start"
   - What's unclear: What features are disabled in degraded mode? Should UI show warning?
   - Recommendation: Allow daemon to start, log error, return NULL backend as fallback. Phase 6 can surface warning in UI.

## Sources

### Primary (HIGH confidence)

- [gofrs/flock package documentation](https://pkg.go.dev/github.com/gofrs/flock) - File locking patterns, TryLock/TryRLock API
- [cenkalti/backoff package documentation](https://pkg.go.dev/github.com/cenkalti/backoff/v4) - Exponential backoff with jitter and context support
- [os/exec package documentation](https://pkg.go.dev/os/exec) - Cmd.Env field for subprocess environment isolation
- Existing codebase patterns:
  - `hld/store/sqlite.go` lines 243-450 - Migration framework with version tracking
  - `hld/store/errors.go` - Typed error structs with Unwrap()
  - `hld/config/config.go` - Environment variable configuration pattern
  - `claudecode-go/client.go` line 325 - Current os.Environ() usage (to be replaced)
  - `geminicli-go/setup.go` - Settings file write (needs locking)

### Secondary (MEDIUM confidence)

- [How to Implement Retry Logic in Go with Exponential Backoff](https://oneuptime.com/blog/post/2026-01-07-go-retry-exponential-backoff/view) - Current 2026 best practices for retry patterns
- [SQLite migrations go best practices auto-migrate startup](https://github.com/golang-migrate/migrate/discussions/701) - Discussion on running migrations at startup
- [Go by Example: Environment Variables](https://gobyexample.com/environment-variables) - Process environment isolation patterns
- [Error handling and Go](https://go.dev/blog/error-handling-and-go) - Official guidance on typed errors
- [Working with Errors in Go 1.13](https://go.dev/blog/go1.13-errors) - errors.Is and errors.As patterns

### Tertiary (LOW confidence)

- Web search findings on stale lock detection - General patterns, not Go-specific
- Medium articles on exponential backoff - Implementation examples, not authoritative

## Metadata

**Confidence breakdown:**
- File locking patterns: HIGH - gofrs/flock is industry standard, well-documented
- Environment isolation: HIGH - os/exec.Cmd.Env is standard library, well-understood
- Database migrations: HIGH - Existing codebase has established pattern, adding one more migration
- Error typing: HIGH - Go 1.13+ errors.Is/As is standard approach, existing codebase uses it
- Backoff timing: MEDIUM - User specified ~2s, library defaults need verification against requirements

**Research date:** 2026-02-12
**Valid until:** ~60 days (2026-04-12) - Go stdlib stable, libraries mature, patterns well-established
