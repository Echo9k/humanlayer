---
phase: 06-error-visibility
plan: 02
subsystem: ui
tags: [react, error-handling, toast-notifications, sse, event-streaming, status-badges]

# Dependency graph
requires:
  - phase: 06-01
    provides: Structured HTTP 400 responses with LaunchError category/recovery, dropped_event_count in SSE events
provides:
  - Actionable error toasts for launch failures with category-specific messaging and durations
  - Warning badge in StatusBar displaying dropped event count from live SSE data
  - Complete error visibility data flow from backend to frontend UI
affects: [user-communication, session-monitoring, frontend-error-ui]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Category-based toast customization (title, description, duration) for structured error responses"
    - "SSE event data enrichment pattern for session store updates"
    - "Conditional badge rendering based on runtime session metadata"

key-files:
  created: []
  modified:
    - humanlayer-wui/src/components/internal/SessionDetail/components/DraftLauncherForm.tsx
    - humanlayer-wui/src/lib/daemon/types.ts
    - humanlayer-wui/src/components/Layout.tsx
    - humanlayer-wui/src/components/internal/SessionDetail/components/StatusBar.tsx

key-decisions:
  - "Toast durations scaled by error severity: 10s for binary_not_found, 8s for permission_denied, 5s for others"
  - "Warning badge uses yellow color scheme (not red) to indicate informational warning, not critical error"
  - "_droppedEventCount prefixed with underscore to indicate runtime-only field (not persisted in API response)"
  - "closeButton: true on all error toasts to allow user dismissal before timeout"

patterns-established:
  - "Switch-based error category handling in catch blocks for extensible error messaging"
  - "SSE handler pattern: extract event data -> enrich session object -> update store"
  - "Conditional rendering with null checks for optional session metadata badges"

# Metrics
duration: 1.2min
completed: 2026-02-13
---

# Phase 6 Plan 02: Frontend Error Visibility Summary

**Actionable launch error toasts with category-specific recovery instructions and live dropped event warning badges powered by SSE**

## Performance

- **Duration:** 1.2 minutes
- **Started:** 2026-02-12T19:39:03-06:00
- **Completed:** 2026-02-12T19:40:13-06:00
- **Tasks:** 3 (2 implementation + 1 verification checkpoint)
- **Files modified:** 4

## Accomplishments
- Launch errors show category-specific toasts with actionable recovery steps (binary_not_found shows install command, permission_denied shows chmod hint)
- Dropped event count flows from SSE session_status_changed events through Layout.tsx handler to session store
- StatusBar displays yellow warning badge with AlertTriangle icon when _droppedEventCount > 0
- Complete error visibility data path: backend structured errors → frontend actionable UI

## Task Commits

Each task was committed atomically:

1. **Task 1: Parse structured launch errors and show actionable toasts** - `5d4aa8c8` (feat)
2. **Task 2: Wire dropped event count from SSE to StatusBar warning badge** - `998643bf` (feat)
3. **Task 3: Verify error toasts and warning badge display correctly** - N/A (checkpoint approved by user)

## Files Created/Modified
- `humanlayer-wui/src/components/internal/SessionDetail/components/DraftLauncherForm.tsx` - Added 400 error handling with switch statement for category-based toast customization (binary_not_found, permission_denied, start_failed, config_invalid)
- `humanlayer-wui/src/lib/daemon/types.ts` - Added dropped_event_count to SessionStatusChangedEventData and _droppedEventCount to Session interface
- `humanlayer-wui/src/components/Layout.tsx` - Enhanced onSessionStatusChanged handler to extract dropped_event_count from SSE events and set on session object before store update
- `humanlayer-wui/src/components/internal/SessionDetail/components/StatusBar.tsx` - Added yellow warning badge with AlertTriangle icon that renders when _droppedEventCount > 0, showing "N events could not be parsed" message

## Decisions Made
- **Toast duration scaling**: Binary installation errors show 10s (user needs time to copy command), permission errors 8s, others 5s
- **Badge color choice**: Yellow (informational warning) not red (critical error) for dropped events - data loss is concerning but not blocking
- **Runtime-only field naming**: _droppedEventCount prefix indicates field is populated at runtime from SSE events, not present in API response type
- **Close button on all toasts**: Users can dismiss immediately if they've already noted the error, not forced to wait for timeout

## Deviations from Plan

None - plan executed exactly as written. All specified files modified, TypeScript compilation clean, user-verified visual output.

## Issues Encountered

None - implementation followed plan precisely. User approved verification checkpoint without issues.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

Frontend error visibility complete. Users now see:
- Actionable error messages for launch failures with specific recovery steps
- Visual indication when stream events are dropped during session execution
- Clear error categorization (binary issues vs permission issues vs config issues)

This completes Phase 6 (Error Visibility). Backend structured errors (Plan 01) + Frontend actionable UI (Plan 02) = full error visibility stack.

Ready for Phase 7 (Multi-Backend Health) which will build on this error infrastructure to surface backend availability and capability issues.

## Self-Check: PASSED

All claimed files verified to exist:
- ✓ All 4 modified files present
- ✓ Both task commits exist (5d4aa8c8, 998643bf)
- ✓ User approved verification checkpoint

---
*Phase: 06-error-visibility*
*Completed: 2026-02-13*
