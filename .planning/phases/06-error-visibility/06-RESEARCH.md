# Phase 6: Error Visibility - Research

**Researched:** 2026-02-12
**Domain:** Error visibility, toast notifications, stream parser resilience
**Confidence:** HIGH

## Summary

Phase 6 builds on LaunchError types from Phase 5 to surface actionable error messages in the UI when launches fail, track dropped stream events, and provide debugging context for buffer overflow errors.

The codebase already has Sonner (v2.0.5) installed for toast notifications and LaunchError infrastructure with structured categories. Research confirms best practices: use Sonner for transient errors, track dropped events with counters, enrich errors with session context (working directory, session ID, last successful event), and follow actionable error messaging patterns (what went wrong + how to fix it).

**Primary recommendation:** Extend LaunchError to UI via Sonner toasts, add dropped event counter to stream parser, enrich buffer overflow logs with session context.

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Sonner | ^2.0.5 | Toast notifications | Official shadcn/ui toast library, already installed in humanlayer-wui |
| errors package (Go) | stdlib | Error wrapping/unwrapping | Standard Go 1.13+ error handling with Is/As |
| slog (Go) | stdlib | Structured logging | Go's official structured logging package |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| shadcn/ui Badge | - | Warning badges | For persistent non-blocking warnings (dropped events) |
| lucide-react | ^0.528.0 | Icons for errors | Already installed, use for error icons in toasts |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Sonner | react-hot-toast | Sonner is shadcn's recommended library, better integration |
| Badge | Custom component | Badge is already in shadcn pattern, no need to reinvent |

**Installation:**
```bash
# Sonner already installed
# Badge needs to be added if not present
cd humanlayer-wui
bunx --bun shadcn@latest add badge
```

## Architecture Patterns

### Recommended Error Flow Structure
```
Launch Error Flow:
hld/session/manager.go (detect LaunchError)
  ↓
hld/api/handlers/sessions.go (propagate to HTTP response)
  ↓
humanlayer-wui/src/lib/daemon/http-client.ts (parse error response)
  ↓
humanlayer-wui/src/components/Layout.tsx (show toast)

Stream Error Flow:
claudecode-go/client.go (detect parse failure, increment counter)
  ↓
hld/session/manager.go (receive stream events + metadata)
  ↓
hld/store (persist dropped event count)
  ↓
humanlayer-wui (display warning badge when count > 0)
```

### Pattern 1: Actionable Error Messages

**What:** Error messages that explain what went wrong AND how to fix it

**When to use:** Launch failures, configuration errors, permission issues

**Example:**
```typescript
// Source: UX best practices from NN/G and Microsoft Learn
interface ActionableError {
  category: 'binary_not_found' | 'permission_denied' | 'start_failed' | 'config_invalid'
  message: string // What went wrong
  recovery: string // How to fix it
  metadata?: Record<string, any> // Debugging context
}

// Display in toast
toast.error(
  <>
    <div className="font-semibold">{error.message}</div>
    <div className="text-sm mt-1 opacity-90">{error.recovery}</div>
  </>
)
```

### Pattern 2: Stream Parser Error Tracking

**What:** Track dropped events with counter, surface when threshold exceeded

**When to use:** JSON parsing errors in stream events

**Example:**
```go
// Source: Azure Stream Analytics monitoring patterns
type Session struct {
  // ... existing fields
  DroppedEventCount int `json:"dropped_event_count,omitempty"`
  LastParseError    string `json:"last_parse_error,omitempty"`
}

// In stream parser
if err := json.Unmarshal([]byte(line), &event); err != nil {
  s.droppedEventCount++
  s.lastParseError = fmt.Sprintf("line %d: %v", lineNum, err)
  log.Printf("WARNING: Failed to unmarshal event %d: %v\nRaw: %s",
    s.droppedEventCount, err, line)
  continue
}
```

### Pattern 3: Enriched Error Context

**What:** Include session metadata in error logs for debugging

**When to use:** Buffer overflow, stream failures, unexpected errors

**Example:**
```go
// Source: Go structured logging best practices
slog.Error("buffer overflow in stream parser",
  "session_id", sessionID,
  "working_dir", session.WorkingDir,
  "last_event_type", lastSuccessfulEventType,
  "dropped_count", droppedEventCount,
  "error", err)
```

### Pattern 4: LaunchError Propagation

**What:** Use errors.As to extract LaunchError from error chains, convert to structured HTTP responses

**When to use:** API error handlers that need to expose structured errors to frontend

**Example:**
```go
// Source: Go error wrapping best practices (go.dev/blog/go1.13-errors)
var launchErr *session.LaunchError
if errors.As(err, &launchErr) {
  return c.JSON(http.StatusBadRequest, map[string]interface{}{
    "error": launchErr.Message,
    "category": launchErr.Category,
    "recovery": launchErr.Recovery,
    "metadata": launchErr.Metadata,
  })
}
```

### Anti-Patterns to Avoid

- **Generic error strings:** Don't return "session failed" without recovery steps
- **Silent failures:** Never drop events without logging or tracking
- **Exposed implementation details:** Don't show raw stack traces or internal paths to users
- **Security leaks:** Don't include API keys or sensitive env vars in error metadata

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Toast notifications | Custom positioned div system | Sonner | Handles stacking, animations, accessibility, hotkeys |
| Error categorization | String parsing/regex on error messages | errors.As with typed errors | Type-safe, survives wrapping, enables programmatic handling |
| Stream parsing resilience | Try-catch with manual retry | Log + continue pattern | Malformed events shouldn't crash parser |
| Structured logging | fmt.Printf with manual JSON | slog with structured fields | Indexable, filterable, consistent format |

**Key insight:** Error visibility is about SURFACING existing information, not building new infrastructure. LaunchError exists, Sonner exists, slog exists. Phase 6 connects them.

## Common Pitfalls

### Pitfall 1: Toast Spam

**What goes wrong:** Showing toast for every error floods the UI with notifications

**Why it happens:** No throttling or deduplication on rapid errors

**How to avoid:**
- Only toast on user-initiated actions (launch session, continue session)
- Use warning badges for background/streaming errors (dropped events)
- Deduplicate identical errors within 5 seconds

**Warning signs:** Multiple toasts overlap, user can't dismiss them fast enough

### Pitfall 2: Losing Error Context in Async Operations

**What goes wrong:** Error happens in goroutine, context (session ID, working dir) is lost by the time it's logged

**Why it happens:** Error is created far from session context

**How to avoid:**
- Pass session info to goroutines via closure or context
- Log errors immediately where they occur with full context
- Store session metadata in error struct if propagating

**Warning signs:** Logs show "session failed" but can't correlate to specific session

### Pitfall 3: Forgetting errors.As Pattern

**What goes wrong:** HTTP handlers check `err != nil` but don't extract LaunchError, return generic 500

**Why it happens:** errors.As requires explicit type check, easy to forget

**How to avoid:**
- Document LaunchError in API handler comments
- Add test cases that verify structured errors are returned
- Grep for `return.*err` patterns and check if errors.As is used

**Warning signs:** Frontend receives generic errors despite backend having LaunchError

### Pitfall 4: Buffer Overflow Without Context

**What goes wrong:** Buffer overflow logged but can't reproduce because session context is missing

**Why it happens:** Buffer size errors happen deep in parser without session context available

**How to avoid:**
- Pass session ID and working dir to stream parser via constructor
- Store last successful event type in parser state
- Include context in every error log

**Warning signs:** Error logs that say "buffer overflow" with no way to correlate to session

### Pitfall 5: Exposing Sensitive Metadata

**What goes wrong:** LaunchError.Metadata includes API keys, full PATH, or sensitive env vars, gets sent to frontend

**Why it happens:** Metadata is populated automatically, not sanitized for user display

**How to avoid:**
- Never put sensitive values in Metadata
- Sanitize PATH before adding (remove home directory paths)
- Frontend only displays Message and Recovery, not raw Metadata
- Log full Metadata server-side for debugging

**Warning signs:** API responses contain full filesystem paths or environment variables

## Code Examples

Verified patterns from existing codebase and official sources:

### Launch Error Creation (Backend)
```go
// Source: hld/session/errors.go (Phase 5 implementation)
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

// Usage in getGeminiClient()
le := NewLaunchError(
  LaunchErrorBinaryNotFound,
  "Gemini CLI not found in PATH or configured location",
  m.geminiPath,
  "Install Gemini CLI with: npm install -g @google/gemini-cli",
)
le.Metadata["configured_path"] = m.geminiPath
le.Metadata["PATH"] = os.Getenv("PATH") // WARNING: Sanitize before sending to frontend
le.Metadata["original_error"] = m.geminiClientErr.Error()
return nil, le
```

### Error Extraction (API Handler)
```go
// Source: Go error handling best practices (errors.As pattern)
import "errors"

func handleLaunchSession(c echo.Context, req CreateSessionRequest) error {
  session, err := manager.LaunchSession(ctx, config, isDraft)
  if err != nil {
    // Check for LaunchError
    var launchErr *session.LaunchError
    if errors.As(err, &launchErr) {
      return c.JSON(http.StatusBadRequest, map[string]interface{}{
        "error": launchErr.Message,
        "category": launchErr.Category,
        "recovery": launchErr.Recovery,
        // Don't expose full Metadata to frontend
      })
    }
    // Fallback for other errors
    return c.JSON(http.StatusInternalServerError, map[string]interface{}{
      "error": "Failed to launch session",
    })
  }
  return c.JSON(http.StatusCreated, session)
}
```

### Toast Display (Frontend)
```typescript
// Source: Sonner documentation and shadcn/ui patterns
import { toast } from 'sonner'

// In http-client.ts error handler
if (error.response?.data?.category) {
  const { message, recovery, category } = error.response.data

  toast.error(
    <>
      <div className="font-semibold">{message}</div>
      {recovery && (
        <div className="text-sm mt-1 font-mono opacity-90">{recovery}</div>
      )}
    </>,
    {
      duration: category === 'binary_not_found' ? 10000 : 5000, // Longer for install instructions
      closeButton: true,
    }
  )
}
```

### Dropped Event Counter (Stream Parser)
```go
// Source: claudecode-go/client.go (existing pattern extended)
type Session struct {
  // ... existing fields
  droppedEventCount int
  lastParseError    string
  lastSuccessfulEventType string
}

func (s *Session) StreamEvents(ctx context.Context) (<-chan StreamEvent, error) {
  eventChan := make(chan StreamEvent, 100)

  go func() {
    defer close(eventChan)
    scanner := bufio.NewScanner(stdout)
    scanner.Buffer(make([]byte, 4096), 1024*1024) // 1MB max line

    lineNum := 0
    for scanner.Scan() {
      lineNum++
      line := scanner.Text()
      if line == "" {
        continue
      }

      var event StreamEvent
      if err := json.Unmarshal([]byte(line), &event); err != nil {
        s.droppedEventCount++
        s.lastParseError = fmt.Sprintf("line %d: %v", lineNum, err)

        log.Printf("WARNING: Failed to unmarshal event %d (total dropped: %d): %v\nRaw: %s",
          lineNum, s.droppedEventCount, err, line)

        // Surface metadata event when threshold exceeded
        if s.droppedEventCount == 3 || s.droppedEventCount%10 == 0 {
          eventChan <- StreamEvent{
            Type: "system",
            Subtype: "parse_warning",
            Metadata: map[string]interface{}{
              "dropped_count": s.droppedEventCount,
              "last_error": s.lastParseError,
            },
          }
        }
        continue
      }

      // Track successful parse
      s.lastSuccessfulEventType = event.Type

      select {
      case eventChan <- event:
      case <-ctx.Done():
        return
      }
    }

    // Log final stats
    if s.droppedEventCount > 0 {
      log.Printf("Session %s completed: %d events dropped during parsing",
        s.ID, s.droppedEventCount)
    }
  }()

  return eventChan, nil
}

// GetDroppedEventCount returns the count for UI display
func (s *Session) GetDroppedEventCount() int {
  return s.droppedEventCount
}
```

### Warning Badge (UI Component)
```typescript
// Source: shadcn/ui Badge patterns
import { Badge } from '@/components/ui/badge'

function SessionDetailHeader({ session }: { session: Session }) {
  return (
    <div className="flex items-center gap-2">
      <StatusBar session={session} />

      {session.droppedEventCount > 0 && (
        <Badge variant="warning" className="bg-yellow-100 text-yellow-800">
          {session.droppedEventCount} events could not be parsed
        </Badge>
      )}
    </div>
  )
}
```

### Enriched Buffer Overflow Logging
```go
// Source: Go slog structured logging best practices
import "log/slog"

func (s *Session) handleBufferOverflow(err error, lineNum int) {
  slog.Error("buffer overflow in stream parser",
    "session_id", s.ID,
    "working_dir", s.Config.WorkingDir,
    "last_event_type", s.lastSuccessfulEventType,
    "dropped_count", s.droppedEventCount,
    "line_number", lineNum,
    "buffer_size", scanner.MaxScanTokenSize,
    "error", err)
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Generic errors | Structured LaunchError | Phase 5 (2026) | Enables programmatic error handling in UI |
| Silent parse failures | Log and continue | Current (claudecode-go) | Stream parser resilient to malformed events |
| fmt.Printf logging | slog structured logging | Go 1.21+ | Logs are filterable and indexable |
| Toast component (shadcn) | Sonner | shadcn v2+ | Sonner is now official recommendation |

**Deprecated/outdated:**
- **react-hot-toast**: Replaced by Sonner in shadcn ecosystem
- **Custom error wrapping**: Use errors.As/Is instead
- **fmt.Errorf without %w**: Must use %w to enable unwrapping

## Open Questions

1. **Should dropped event count trigger automatic session failure?**
   - What we know: Current parser logs and continues
   - What's unclear: Is there a threshold where session is unrecoverable?
   - Recommendation: Log only for Phase 6, defer auto-failure to Phase 7 (Health Checks)

2. **How to handle concurrent parse errors from multiple sessions?**
   - What we know: Each Session struct has its own droppedEventCount
   - What's unclear: Should daemon track aggregate dropped events across all sessions?
   - Recommendation: Per-session tracking sufficient for Phase 6, aggregate metrics for Phase 7

3. **Should frontend display Metadata for debugging?**
   - What we know: LaunchError.Metadata contains OS, PATH, original_error
   - What's unclear: Should advanced users see this? Privacy concerns?
   - Recommendation: Hide by default, expose in "Debug Info" panel (not in toast)

4. **How long should error toasts persist?**
   - What we know: Sonner default is 4 seconds
   - What's unclear: Install instructions need longer, but how long?
   - Recommendation: 10s for binary_not_found (has install command), 5s for others

## Sources

### Primary (HIGH confidence)
- Existing codebase: `hld/session/errors.go` (LaunchError implementation)
- Existing codebase: `claudecode-go/client.go` (stream parser with log-and-continue pattern)
- Existing codebase: `humanlayer-wui/package.json` (Sonner v2.0.5 installed)
- Go official: [Working with Errors in Go 1.13](https://go.dev/blog/go1.13-errors) - errors.As/Is patterns
- Go stdlib: [errors package](https://pkg.go.dev/errors) - error wrapping

### Secondary (MEDIUM confidence)
- [shadcn/ui Sonner](https://ui.shadcn.com/docs/components/radix/sonner) - Toast component usage
- [shadcn/ui Badge](https://ui.shadcn.com/docs/components/radix/badge) - Badge variants
- [NN/G Error Message Guidelines](https://www.nngroup.com/articles/error-message-guidelines/) - UX best practices
- [Microsoft Actionable Errors](https://learn.microsoft.com/en-us/dynamics365/business-central/dev-itpro/developer/devenv-actionable-errors) - Error message structure
- [How to Wrap Errors with %w in Go](https://oneuptime.com/blog/post/2026-01-23-go-error-wrapping/) - Error wrapping patterns
- [Azure Stream Analytics Monitoring](https://learn.microsoft.com/en-us/azure/stream-analytics/monitor-azure-stream-analytics-reference) - Stream error tracking patterns

### Tertiary (LOW confidence)
- [Grafana streaming parser PR](https://github.com/grafana/grafana/pull/57698) - Example of parse error handling
- [LogScale Parser Errors](https://library.humio.com/data-analysis/parsers-parsing-errors.html) - Parse error flagging

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - Sonner and LaunchError already in codebase, errors.As is stdlib
- Architecture: HIGH - Patterns verified against existing code structure
- Pitfalls: MEDIUM - Based on common Go and React error handling issues, not CodeLayer-specific data

**Research date:** 2026-02-12
**Valid until:** 2026-03-14 (30 days for stable libraries/patterns)
