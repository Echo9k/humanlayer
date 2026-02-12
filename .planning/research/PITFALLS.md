# Pitfalls Research: Gemini CLI Backend Integration Hardening

**Domain:** Multi-backend CLI session management
**Researched:** 2026-02-12
**Confidence:** HIGH

## Critical Pitfalls

### Pitfall 1: JSON Settings File Corruption via Concurrent Writes

**What goes wrong:**
Multiple processes attempting to register MCP servers in `~/.gemini/settings.json` simultaneously can corrupt the file, resulting in JSON parsing errors like "Unexpected token" or truncated data. The current implementation reads, modifies, and writes the file without file locking, creating a race condition window.

**Why it happens:**
Developers assume file I/O operations are atomic when they are not. Between reading existing settings and writing updated settings, another process can modify the file. In CodeLayer's case, launching multiple Gemini sessions concurrently (which users can do via UI) means multiple `EnsureCodelayerMCPRegistered()` calls race to update the same file.

**How to avoid:**
Implement file locking before read-modify-write operations:
```go
// Use flock or similar for exclusive access
lockFile := settingsPath + ".lock"
lock := acquireFileLock(lockFile)
defer lock.Release()

// Now safe to read-modify-write
settings := readGeminiSettings(settingsPath)
settings.MCPServers["codelayer"] = desired
writeGeminiSettings(settingsPath, settings)
```

Alternative: Check-and-set pattern with atomic rename:
```go
// Write to temp file
tempPath := settingsPath + ".tmp." + uuid.New().String()
writeGeminiSettings(tempPath, settings)
// Atomic rename (on same filesystem)
os.Rename(tempPath, settingsPath)
```

**Warning signs:**
- Users report "MCP server disappeared from Gemini settings"
- Gemini CLI fails to start with JSON parse errors
- Empty or truncated `~/.gemini/settings.json` after concurrent session launches
- Error logs showing "failed to parse settings.json"

**Phase to address:**
Phase 1: MCP Registration Hardening - Add file locking before any production release

---

### Pitfall 2: Stream Parsing Silently Drops Malformed Events

**What goes wrong:**
The current implementation logs malformed JSON events at DEBUG level and continues processing. Users see incomplete session output - missing tool calls, truncated messages, or missing result data - without any indication that events were dropped. This creates confusing "ghost failures" where sessions appear to succeed but are missing critical information.

**Why it happens:**
Gemini CLI's JSON output format is undocumented and may include event types the adapter doesn't recognize. The code follows a "fail soft" pattern (`slog.Debug("failed to parse gemini event")` and `continue`) which is correct for production resilience but wrong for debugging and error visibility.

**How to avoid:**
1. **Count dropped events and surface in UI:**
```go
type StreamStats struct {
    TotalEvents    int
    DroppedEvents  int
    UnknownTypes   map[string]int
}

// Store in session.Result
if err := json.Unmarshal(line, &geminiEvent); err != nil {
    stats.DroppedEvents++
    slog.Warn("dropped malformed gemini event",
        "error", err,
        "line", truncate(string(line), 200),
        "session_id", session.ID)
    continue
}
```

2. **Unknown event types trigger warnings:**
```go
default:
    stats.UnknownTypes[g.Type]++
    slog.Warn("unknown gemini event type",
        "type", g.Type,
        "session_id", session.ID)
    // Still forward unknown events to session
    return claudecode.StreamEvent{Type: g.Type}
```

3. **UI displays warning badge when events dropped:**
```typescript
if (session.droppedEvents > 0) {
  return <WarningIcon tooltip={`${session.droppedEvents} events could not be parsed`} />
}
```

**Warning signs:**
- Session completes but tool calls missing from conversation history
- Cost/duration metrics missing when session shows "success"
- Users report "Gemini did something but UI doesn't show it"
- Test logs show `failed to parse gemini event` but UI shows no errors

**Phase to address:**
Phase 2: Stream Parsing Robustness - Add metrics and user-facing warnings

---

### Pitfall 3: Environment Variable Leakage Between Concurrent Sessions

**What goes wrong:**
When launching multiple Gemini sessions concurrently, environment variables intended for one session (especially `HUMANLAYER_SESSION_ID`) leak into other sessions' MCP server processes. This causes approvals to be associated with the wrong session, creating data corruption where Session A's tool calls appear in Session B's history.

**Why it happens:**
Go's `cmd.Env = os.Environ()` pattern copies the **current process environment** as a baseline, then appends session-specific variables. If sessions overlap in time, and if any code modifies `os.Setenv()`, all subsequently-launched processes inherit those changes. The code correctly uses `cmd.Env` (per-process environment), but the pattern `cmd.Env = os.Environ()` creates a race condition if anything else in the process modifies environment variables.

**Current implementation in session/manager.go:**
```go
if config.Env != nil {
    cmd.Env = os.Environ()  // DANGER: Copies current state
    for k, v := range config.Env {
        cmd.Env = append(cmd.Env, k+"="+v)
    }
}
```

**How to avoid:**
1. **Build minimal environment from scratch:**
```go
// Build env list from scratch, don't use os.Environ()
baseEnv := []string{
    "PATH=" + os.Getenv("PATH"),
    "HOME=" + os.Getenv("HOME"),
    "USER=" + os.Getenv("USER"),
    // Only include what's actually needed
}

if config.Env != nil {
    cmd.Env = baseEnv
    for k, v := range config.Env {
        cmd.Env = append(cmd.Env, k+"="+v)
    }
}
```

2. **Never use `os.Setenv()` in daemon code** - always pass environment via `cmd.Env`

3. **Validate session ID matches in MCP server:**
```go
// In hlyr MCP server
receivedSessionID := os.Getenv("HUMANLAYER_SESSION_ID")
if receivedSessionID != expectedFromDatabase {
    return errors.New("session ID mismatch - possible environment leak")
}
```

**Warning signs:**
- Approvals appear in wrong session's history
- `HUMANLAYER_SESSION_ID` mismatch errors in logs
- Integration tests fail intermittently under load
- Sessions see each other's environment variables in debugging output

**Phase to address:**
Phase 1: MCP Registration Hardening - Fix before concurrent session testing

---

### Pitfall 4: Health Check False Positive (Claude Available, Gemini Ignored)

**What goes wrong:**
The `/api/v1/health` endpoint only checks Claude availability. When users select Gemini as their backend, sessions fail with "gemini not found" errors, but the health endpoint reports "ok". Users waste time debugging why a "healthy" system can't launch sessions.

**Why it happens:**
Health check was implemented before multi-backend support. The code in `sessions.go:GetHealth()` only queries `sessionManager.IsClaudeAvailable()` and returns `degraded` only if Claude is missing. Gemini availability is never checked.

**Current implementation:**
```go
func (h *SessionHandlers) GetHealth(ctx context.Context, req api.GetHealthRequestObject) {
    claudeAvailable := h.sessionManager.IsClaudeAvailable()
    // ... but Gemini is never checked!

    overallStatus := api.Ok
    if !claudeAvailable {
        overallStatus = api.Degraded
    }
}
```

**How to avoid:**
1. **Check all configured backends:**
```go
func (h *SessionHandlers) GetHealth(ctx context.Context, req api.GetHealthRequestObject) {
    claudeAvailable := h.sessionManager.IsClaudeAvailable()
    geminiAvailable := h.sessionManager.IsGeminiAvailable()

    // Build dependencies response
    dependencies := struct {
        Claude struct {
            Available bool    `json:"available"`
            Error     *string `json:"error,omitempty"`
            Path      *string `json:"path,omitempty"`
        } `json:"claude"`
        Gemini struct {
            Available bool    `json:"available"`
            Error     *string `json:"error,omitempty"`
            Path      *string `json:"path,omitempty"`
        } `json:"gemini"`
    }{}

    dependencies.Claude.Available = claudeAvailable
    dependencies.Gemini.Available = geminiAvailable

    // Report degraded if ANY backend unavailable
    // (at least one must work for system to be useful)
    overallStatus := api.Ok
    if !claudeAvailable && !geminiAvailable {
        overallStatus = api.Degraded
    }
}
```

2. **Session creation should fail fast with clear error:**
```go
if session.CLIBackend == "gemini" && !m.geminiClient.Available() {
    return nil, fmt.Errorf("gemini backend selected but gemini CLI not available: %w", m.geminiClientErr)
}
```

**Warning signs:**
- Health check returns 200 OK but session launches fail
- Users report "it says it's healthy but doesn't work"
- Monitoring shows "healthy" but users can't create sessions
- No visibility into Gemini availability in system status

**Phase to address:**
Phase 3: Multi-Backend Health Checks - Before announcing Gemini support

---

### Pitfall 5: Database Migration Doesn't Prevent NULL Backend on Existing Sessions

**What goes wrong:**
Migration 29 adds `cli_backend TEXT DEFAULT 'claude'`, but SQLite only applies DEFAULT to new INSERTs. Existing rows have `cli_backend = NULL`. When resuming old sessions, the code doesn't know which backend to use, causing "unknown backend type" errors or defaulting to wrong backend.

**Why it happens:**
Common SQLite misconception: `ALTER TABLE ADD COLUMN x DEFAULT 'value'` only sets the default for future inserts, not existing rows. Migration 29 correctly checks if column exists before adding it, but doesn't backfill existing rows.

**Current migration:**
```sql
ALTER TABLE sessions ADD COLUMN cli_backend TEXT DEFAULT 'claude'
```

**This creates:**
| session_id | query | cli_backend |
|------------|-------|-------------|
| old-sess-1 | "fix bug" | NULL |
| new-sess-1 | "new task" | 'claude' |

**How to avoid:**
1. **Backfill existing sessions in migration:**
```sql
-- Migration 29 (corrected)
ALTER TABLE sessions ADD COLUMN cli_backend TEXT DEFAULT 'claude';

-- Backfill all existing sessions to 'claude'
UPDATE sessions
SET cli_backend = 'claude'
WHERE cli_backend IS NULL;

-- Prevent future NULLs
-- (SQLite doesn't support ALTER COLUMN, so this must be in initial ADD)
-- Already done via DEFAULT, but verify with NOT NULL constraint in schema
```

2. **Runtime fallback for safety:**
```go
func (m *Manager) getBackendForSession(session *store.Session) string {
    if session.CLIBackend == "" {
        slog.Warn("session missing cli_backend, defaulting to claude",
            "session_id", session.ID)
        return "claude"
    }
    return session.CLIBackend
}
```

**Warning signs:**
- "Unknown backend type: ''" errors when resuming sessions
- Old sessions fail to resume after upgrade
- Database shows `cli_backend = NULL` for sessions created before migration
- Users report "sessions created before update don't work"

**Phase to address:**
Phase 1: MCP Registration Hardening - Fix migration before any deployments with existing data

---

### Pitfall 6: Buffer Overflow with Large Streaming Events

**What goes wrong:**
Gemini CLI may emit JSON events larger than the default scanner buffer (64KB). If a single event (e.g., a message with 100KB of code) exceeds buffer size, `scanner.Scan()` returns false and sets an error, but the code treats this as end-of-stream, silently truncating output.

**Why it happens:**
`bufio.Scanner` has a maximum token size (default 64KB). Large events from Gemini - especially tool calls with file contents or long assistant messages - can exceed this. The current implementation sets a 10MB buffer, which is good, but doesn't handle the failure mode explicitly.

**Current implementation:**
```go
scanner := bufio.NewScanner(stdout)
scanner.Buffer(make([]byte, 0, 10*1024*1024), 10*1024*1024) // 10MB buffer

for scanner.Scan() {
    line := scanner.Bytes()
    // ... parse event
}

if err := scanner.Err(); err != nil {
    if !isClosedPipeError(err) {
        session.SetError(fmt.Errorf("scanner error: %w", err))
    }
}
```

**Failure mode:**
If a single event exceeds 10MB (rare but possible with large file contents), `scanner.Scan()` returns false and `scanner.Err()` returns `bufio.ErrTooLong`. The current code catches this and sets session error, which is correct, but doesn't log which event caused the issue.

**How to avoid:**
1. **Log buffer overflow details:**
```go
if err := scanner.Err(); err != nil {
    if err == bufio.ErrTooLong {
        slog.Error("gemini event exceeded 10MB buffer",
            "session_id", session.ID,
            "last_successful_event", lastEventType,
            "error", err)
        session.SetError(fmt.Errorf("gemini event too large (>10MB): %w", err))
    } else if !isClosedPipeError(err) {
        session.SetError(fmt.Errorf("scanner error: %w", err))
    }
}
```

2. **Consider line-by-line buffering with overflow handling:**
```go
reader := bufio.NewReader(stdout)
for {
    line, isPrefix, err := reader.ReadLine()
    if isPrefix {
        // Line too long, accumulate in chunks
        buffer := bytes.NewBuffer(line)
        for isPrefix && err == nil {
            line, isPrefix, err = reader.ReadLine()
            buffer.Write(line)
            if buffer.Len() > 10*1024*1024 {
                slog.Error("gemini event exceeded 10MB")
                break
            }
        }
        line = buffer.Bytes()
    }
    // ... parse line
}
```

**Warning signs:**
- Sessions fail with "scanner error: bufio: buffer full"
- Sessions terminate early when processing large files
- Last event before failure is always a large tool call or file read
- `scanner.Err() == bufio.ErrTooLong` in logs

**Phase to address:**
Phase 2: Stream Parsing Robustness - Handle edge cases before production

---

### Pitfall 7: User Confusion from Backend-Specific Behavior Differences

**What goes wrong:**
Users create sessions with Claude, expect certain features (like specific tool names or MCP servers), then switch to Gemini and encounter different tool names, different permission prompts, or missing features. They report bugs when it's actually expected backend differences.

**Why it happens:**
Claude Code and Gemini CLI have different capabilities:
- Different tool sets (Claude: `Edit`, Gemini: might use different names)
- Different MCP server support levels
- Different output formats (even with `stream-json`)
- Different error messages and exit codes

CodeLayer abstracts these differences but doesn't communicate them to users. The UI shows "CLI Backend: claude" in a dropdown but doesn't explain what changes when switching.

**How to avoid:**
1. **Backend capability detection:**
```go
type BackendCapabilities struct {
    SupportsMCP         bool
    SupportsProxy       bool
    SupportedToolNames  []string
    MaxBufferSize       int
}

func (m *Manager) GetBackendCapabilities(backend string) BackendCapabilities {
    switch backend {
    case "claude":
        return BackendCapabilities{
            SupportsMCP: true,
            SupportsProxy: true,
            SupportedToolNames: []string{"Edit", "Bash", "Read", "Write"},
        }
    case "gemini":
        return BackendCapabilities{
            SupportsMCP: true,
            SupportsProxy: false, // Not implemented yet
            SupportedToolNames: []string{"code_edit", "bash_exec"},
        }
    }
}
```

2. **UI warning when switching backends:**
```typescript
if (selectedBackend !== session.cliBackend) {
  return (
    <Warning>
      Switching from {session.cliBackend} to {selectedBackend} will restart
      the session. Some features may differ between backends.
    </Warning>
  );
}
```

3. **Feature flags based on backend:**
```go
// Disable proxy for Gemini sessions
if session.CLIBackend == "gemini" && session.ProxyEnabled {
    return errors.New("proxy mode not supported with Gemini backend")
}
```

**Warning signs:**
- User bug reports: "Feature X worked yesterday, broken today" (they switched backends)
- Support requests: "Why does this tool have a different name now?"
- Users expect MCP servers to work identically across backends
- Confusion about which backend was used for a session

**Phase to address:**
Phase 4: Documentation & User Communication - Before general availability

---

## Technical Debt Patterns

| Shortcut | Immediate Benefit | Long-term Cost | When Acceptable |
|----------|-------------------|----------------|-----------------|
| Using `os.Environ()` instead of minimal env | Faster to implement, inherits system PATH | Race conditions, variable leakage between sessions | Never in concurrent session management |
| Logging parse errors at DEBUG level | Production resilience, doesn't spam logs | Silent data loss, hard to debug user issues | Only after adding dropped-event metrics |
| Health check only covers Claude | Faster initial implementation | False positives when Gemini is selected | Only during single-backend development |
| No file locking on settings writes | Simpler code, avoids lock contention | JSON corruption with concurrent access | Never in production; OK for single-session prototypes |
| Default scanner buffer (64KB) | Standard practice for most use cases | Truncates large events without warning | Never for streaming CLI output |

## Integration Gotchas

| Integration | Common Mistake | Correct Approach |
|-------------|----------------|------------------|
| Gemini CLI `~/.gemini/settings.json` | Assume writes are atomic, no locking | Use file locks or atomic rename pattern |
| Stream JSON parsing | Trust every event is valid JSON | Count dropped events, surface warnings to user |
| MCP environment variables | Use `$HUMANLAYER_SESSION_ID` in settings.json | Gemini CLI **does** expand environment variable references correctly (confirmed in code) |
| Process environment inheritance | Use `os.Environ()` as baseline | Build minimal env from scratch with only required variables |
| Health checks for multi-backend | Check only one backend | Report all backend statuses, degraded if any unavailable |

## Performance Traps

| Trap | Symptoms | Prevention | When It Breaks |
|------|----------|------------|----------------|
| Unbounded event buffering | Memory grows during long sessions | Stream events to disk after N events in memory | Sessions with >10K events |
| JSON marshal/unmarshal in hot path | CPU spikes during event processing | Use `json.RawMessage` for pass-through data | Processing >100 events/sec |
| File locks held too long | Concurrent session launches timeout | Release lock immediately after write, not after validation | >5 concurrent launches |
| Database without WAL mode | Slow writes block reads | Enable WAL mode (already done in `sqlite.go`) | >10 concurrent sessions |

## Security Mistakes

| Mistake | Risk | Prevention |
|---------|------|------------|
| Exposing `HUMANLAYER_SESSION_ID` in logs | Session hijacking if logs leaked | Redact session IDs in structured logging |
| Using shell=True for CLI execution | Command injection via session parameters | Always use `exec.Command(binary, args...)`, never shell |
| Writing settings to world-readable file | MCP server credentials exposed | Use 0600 permissions on `~/.gemini/settings.json` |
| Trusting user-provided `cli_backend` value | Code injection via unknown backend type | Validate against allowed list: `["claude", "gemini"]` |

## UX Pitfalls

| Pitfall | User Impact | Better Approach |
|---------|-------------|-----------------|
| No indication when events dropped | User sees incomplete output, assumes bug | Show warning badge: "3 events could not be parsed" |
| Health check says "ok" but launches fail | User wastes time debugging, loses trust | Check ALL backends, show per-backend status |
| Switching backends silently changes features | User confused why tools behave differently | Show warning dialog explaining differences |
| Cryptic error: "backend 'gemini' not available" | User doesn't know how to fix | Suggest: "Gemini CLI not found. Install with: npm install -g @google/gemini-cli" |

## "Looks Done But Isn't" Checklist

- [ ] **MCP Registration:** Added code to write settings, but missing file locking — verify concurrent launch doesn't corrupt `~/.gemini/settings.json`
- [ ] **Stream Parsing:** Events flow through, but missing dropped-event counter — verify UI shows warnings when parsing fails
- [ ] **Environment Variables:** Set session-specific vars, but using `os.Environ()` baseline — verify no leakage between concurrent sessions
- [ ] **Health Check:** Returns 200 OK, but only checks Claude — verify Gemini status also reported
- [ ] **Database Migration:** Added column with DEFAULT, but missing backfill — verify existing sessions have non-NULL `cli_backend`
- [ ] **Buffer Size:** Set 10MB buffer, but missing overflow error logging — verify large events fail gracefully with clear error
- [ ] **Error Messages:** Backend errors logged, but generic to user — verify error suggests installation command for missing CLI

## Recovery Strategies

| Pitfall | Recovery Cost | Recovery Steps |
|---------|---------------|----------------|
| Corrupted `~/.gemini/settings.json` | LOW | Delete file, re-register MCP server, restart Gemini session |
| Environment variable leakage | MEDIUM | Restart daemon to clear process environment, fix code before next deploy |
| Missing `cli_backend` on old sessions | LOW | Run SQL: `UPDATE sessions SET cli_backend = 'claude' WHERE cli_backend IS NULL` |
| Health false positive in production | HIGH | Deploy fixed health check, add monitoring alert for backend availability |
| Buffer overflow truncates session | MEDIUM | Re-run session with fix, apologize to user, add event size monitoring |
| File lock deadlock | LOW | Kill stuck process, add lock timeout to prevent future deadlocks |

## Pitfall-to-Phase Mapping

| Pitfall | Prevention Phase | Verification |
|---------|------------------|--------------|
| JSON settings corruption | Phase 1: MCP Registration Hardening | Launch 10 Gemini sessions concurrently, verify no corruption |
| Dropped events silent | Phase 2: Stream Parsing Robustness | Parse malformed event, verify UI shows warning |
| Environment variable leakage | Phase 1: MCP Registration Hardening | Launch 2 sessions simultaneously, verify isolation |
| Health check false positive | Phase 3: Multi-Backend Health Checks | Remove Gemini binary, verify health reports degraded |
| Missing cli_backend on old sessions | Phase 1: MCP Registration Hardening | Run migration on test DB with old sessions, verify backfill |
| Buffer overflow | Phase 2: Stream Parsing Robustness | Send >10MB event, verify graceful error not silent truncation |
| User confusion about backends | Phase 4: Documentation & User Communication | User testing: ask to switch backends, verify understanding |

## Sources

**Concurrent File Writes:**
- [Msal Cache concurrent writes causing cache file corruption](https://github.com/microsoft/azuredatastudio/issues/21467)
- [Avoiding File Conflicts in Multithreaded Python Programs](https://medium.com/@aman.deep291098/avoiding-file-conflicts-in-multithreaded-python-programs-34f2888f4521)
- [Race Conditions in REST APIs: A Developer's Guide](https://medium.com/@mgaurang123/race-conditions-in-rest-apis-a-developers-guide-to-building-reliable-systems-42d4f8eabc1e)

**JSON Stream Parsing:**
- [How to Catch JSON Parse Error in JavaScript](https://www.geeksforgeeks.org/javascript/how-to-catch-json-parse-error-in-javascript/)
- [Stop Using JSON.parse on Huge Payloads: Streaming JSON in Node.js](https://blog.faizahmed.in/streaming-huge-json-in-nodejs)
- [Fix bug parsing large streaming JSON objects](https://github.com/linkerd/linkerd/pull/1755)

**Environment Variable Security:**
- [Analyzing the Hidden Danger of Environment Variables for Keeping Secrets](https://www.trendmicro.com/en_us/research/22/h/analyzing-hidden-danger-of-environment-variables-for-keeping-secrets.html)
- [Secure Python Code: safe usage of the subprocess module](https://www.codiga.io/blog/python-subprocess-security/)
- [Best Practices for Python Env Variables](https://dagster.io/blog/python-environment-variables)

**Health Checks:**
- [Implementing health checks](https://aws.amazon.com/builders-library/implementing-health-checks/)
- [Going beyond TCP healthchecks with OCI Load Balancer](https://www.ateam-oracle.com/going-beyond-tcp-healthchecks-with-oci-load-balancer)

**Database Migrations:**
- [How we make database schema migrations safe and robust at Defacto](https://www.getdefacto.com/article/database-schema-migrations)
- [Database Migrations: Safe, Downtime-Free Strategies](https://vadimkravcenko.com/shorts/database-migrations/)
- [strong_migrations: Catch unsafe migrations in development](https://github.com/ankane/strong_migrations)

**CLI Security:**
- [Cyera Research Labs Discloses Command & Prompt Injection Vulnerabilities in Gemini CLI](https://www.cyera.com/research-labs/cyera-research-labs-discloses-command-prompt-injection-vulnerabilities-in-gemini-cli)
- [Python Subprocess with Tainted Environment Arguments](https://www.sourcery.ai/vulnerabilities/python-lang-security-audit-dangerous-subprocess-use-tainted-env-args)

**Code Analysis:**
- Internal code review: `geminicli-go/client.go`, `geminicli-go/setup.go`, `hld/session/manager.go`, `hld/store/sqlite.go`, `hld/api/handlers/sessions.go`

---

*Pitfalls research for: Gemini CLI backend integration hardening*
*Researched: 2026-02-12*
