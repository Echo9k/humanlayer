---
phase: 06-error-visibility
plan: 01
subsystem: error-handling
tags: [structured-errors, observability, event-tracking, http-api, stream-parsing]

# Dependency graph
requires:
  - phase: 05-concurrent-safety
    provides: LaunchError type with category/recovery fields from Phase 5-02
provides:
  - Structured HTTP 400 responses for LaunchError in API handlers
  - Dropped event tracking infrastructure in stream parsers
  - Completion event bus fields for frontend error visibility
affects: [06-02, frontend-error-ui, session-monitoring]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "errors.As pattern for extracting structured errors in HTTP handlers"
    - "Thread-safe event tracking via Session accessor methods"
    - "Event bus enrichment with parsing metadata"

key-files:
  created: []
  modified:
    - hld/api/handlers/sessions.go
    - hld/api/handlers/sessions_test.go
    - claudecode-go/types.go
    - claudecode-go/client.go
    - geminicli-go/client.go
    - hld/session/manager.go
    - hld/session/claudecode_wrapper.go
    - hld/session/mock_claudecode.go

key-decisions:
  - "LaunchError category placed in Code field, recovery in Details map for structured frontend consumption"
  - "Dropped event tracking uses thread-safe Session methods to support concurrent access"
  - "Buffer overflow logs enriched with session context (ID, last event type) for debugging"
  - "Failed sessions don't publish dropped count (updateSessionStatus doesn't publish events)"

patterns-established:
  - "ErrorDetail.Details map pattern for structured error metadata beyond Code/Message"
  - "slog.Warn for dropped events (not silent Debug) to ensure visibility in production logs"
  - "Final stats logging after stream parsing completes if any events were dropped"

# Metrics
duration: 6.4min
completed: 2026-02-13
---

# Phase 6 Plan 01: Error Visibility Backend Summary

**Structured 400 responses for LaunchError with category/recovery fields, plus dropped event tracking in stream parsers wired to completion events**

## Performance

- **Duration:** 6.4 minutes
- **Started:** 2026-02-13T01:28:51Z
- **Completed:** 2026-02-13T01:35:19Z
- **Tasks:** 2
- **Files modified:** 8

## Accomplishments
- API handlers (CreateSession, LaunchDraftSession) return structured 400 responses with LaunchError category in Code field and recovery steps in Details map
- Both stream parsers (claudecode-go, geminicli-go) track dropped events per session with thread-safe accessor methods
- Buffer overflow logs include session_id, last_event_type, and dropped_count for debugging
- Session completion events on event bus carry dropped_event_count for frontend consumption

## Task Commits

Each task was committed atomically:

1. **Task 1: Extract LaunchError in CreateSession and LaunchDraftSession handlers** - `9a3f5ad5` (feat)
2. **Task 2: Add dropped event tracking to stream parsers** - `320f659e` (feat)

## Files Created/Modified
- `hld/api/handlers/sessions.go` - LaunchError extraction via errors.As in CreateSession and LaunchDraftSession (ContinueSession excluded pending OpenAPI spec update)
- `hld/api/handlers/sessions_test.go` - TestCreateSessionLaunchError verifies 400 not 500 with correct Code/Details structure
- `claudecode-go/types.go` - Added droppedEventCount, lastParseError, lastSuccessfulEventType fields with thread-safe accessors
- `claudecode-go/client.go` - IncrementDroppedEvent on parse errors, SetLastSuccessfulEventType on success, enriched buffer overflow logs, final stats logging
- `geminicli-go/client.go` - Same tracking pattern applied to Gemini stream parser
- `hld/session/manager.go` - Added dropped_event_count to completion events (completed/interrupted status changes)
- `hld/session/claudecode_wrapper.go` - Added GetDroppedEventCount to ClaudeSession interface
- `hld/session/mock_claudecode.go` - Updated mock with GetDroppedEventCount method

## Decisions Made
- **ErrorDetail.Details map usage**: LaunchError category and recovery placed in Details map (not stringified in Message) for clean frontend parsing without regex hacks
- **ContinueSession exclusion**: Documented as needing OpenAPI spec update to add 400 response type (currently only has 201/404/500)
- **Thread-safe Session methods**: Dropped event tracking uses RWMutex-protected methods to support concurrent access from stream parser and monitoring goroutines
- **slog.Warn not Debug**: Dropped events logged at Warn level to ensure production visibility (Debug often disabled in prod)
- **Failed session path skipped**: updateSessionStatus doesn't publish events (noted at manager.go:1004), so no dropped count added there

## Deviations from Plan

None - plan executed exactly as written. All specified files modified, tests added, verification passed.

## Issues Encountered

**ClaudeSession interface wrapper discovery**: Initial build failed because manager.go uses ClaudeSession interface (for testability) not raw *claudecode.Session. Added GetDroppedEventCount to interface, wrapper implementation, and regenerated mock manually (mockgen not in PATH).

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

Backend infrastructure complete for Phase 6-02 (Frontend Error Visibility):
- API returns structured LaunchError 400 responses with category/recovery
- Event bus carries dropped_event_count in completion events
- Stream parsers log detailed context for debugging production issues

Downstream consumers can now:
- Parse LaunchError.Details.category for programmatic handling
- Display recovery steps from Details.recovery
- Show warning badges when dropped_event_count > 0
- Inspect logs with session_id/last_event_type for stream parsing issues

## Self-Check: PASSED

All claimed files verified to exist:
- ✓ All 8 modified files present
- ✓ Both task commits exist (9a3f5ad5, 320f659e)

---
*Phase: 06-error-visibility*
*Completed: 2026-02-13*
