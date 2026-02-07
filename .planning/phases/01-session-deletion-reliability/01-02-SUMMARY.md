---
phase: 01-session-deletion-reliability
plan: 02
subsystem: frontend-ui

tags:
  - frontend
  - delete-flow
  - undo-toast
  - pessimistic-updates
  - error-handling

requires:
  - phase: 01-session-deletion-reliability
    plan: 01
    provides: "Backend soft delete + restore API"

provides:
  - "Frontend pessimistic delete with visual dim state and 1 silent retry"
  - "Undo toast with 5-second window for single session deletion"
  - "Bulk delete with undo for multiple sessions"
  - "Error toast with Retry button after failed deletion"
  - "Automatic navigation away from deleted session"

affects:
  - phase: 01-session-deletion-reliability
    plan: 03
    reason: "Provides foundation for bulk restore patterns"

tech-stack:
  added: []
  patterns:
    - "Pessimistic updates with _isDeleting state flag"
    - "1 silent retry before failure (500ms delay)"
    - "Undo toast with configurable duration"
    - "Visual loading state (opacity-50, pointer-events-none)"

key-files:
  created: []
  modified:
    - humanlayer-wui/src/AppStore.ts
    - humanlayer-wui/src/lib/daemon/http-client.ts
    - humanlayer-wui/src/lib/daemon/types.ts
    - humanlayer-wui/src/components/internal/SessionTable.tsx
    - humanlayer-wui/src/utils/undoToast.tsx
    - humanlayer-wui/src/constants/toastIds.ts

key-decisions:
  - "Use raw fetch for restore endpoints (SDK types not yet regenerated)"
  - "5-second undo window for delete operations (vs 10 seconds for archive)"
  - "Dim + pointer-events-none for deleting state (prevents interaction during delete)"

duration: 5min
completed: 2026-02-07
---

# Phase 01 Plan 02: Frontend Delete Refactor Summary

**Refactored single-session deletion from optimistic+confirm-dialog to pessimistic+undo-toast with 1 silent retry, 5-second undo window, and error recovery via Retry button.**

## Performance

- **Duration:** 5 minutes
- **Started:** 2026-02-07T19:44:56Z
- **Completed:** 2026-02-07T19:50:17Z
- **Tasks:** 2/2 completed
- **Files modified:** 6
- **Commits:** 2 (task commits) + 1 (metadata commit)

## Accomplishments

**Task 1: Backend Integration**
- Added `restoreSession` and `bulkRestoreSessions` methods to http-client using raw fetch
- Extended Session type with `_isDeleting` runtime flag for UI state
- Refactored `deleteSession` to pessimistic pattern: mark deleting → 1 silent retry (500ms delay) → remove on success / clear on failure
- Refactored `bulkDeleteSessions` with same pessimistic pattern
- Added `restoreSession` and `bulkRestoreSessions` store methods

**Task 2: UI Refactor**
- Removed DeleteSessionDialog confirm dialog and state
- Added `duration` parameter to undoToast (defaults to 10s, delete uses 5s)
- Added `deleteUndo` and `bulkDeleteUndo` toast IDs
- Updated `getUndoableToasts()` to detect delete undo toasts
- Refactored `d-d` hotkey handler to use new pessimistic delete flow:
  - Finds next session to focus before deletion
  - Calls deleteSession (handles dim + backend call + retry)
  - Navigates to next session on success
  - Shows undo toast with 5-second window
  - Undo restores session via backend API and re-focuses it
  - On failure: shows error toast with Retry button
- Added visual dim state: rows with `_isDeleting` get `opacity-50` and `pointer-events-none`

## Task Commits

1. **Task 1: Backend integration** - `bad71bbe` (feat)
   - AppStore pessimistic delete with restore
   - http-client restore methods using raw fetch
   - Session type _isDeleting flag

2. **Task 2: UI refactor** - `52b3a39c` (feat)
   - Removed confirm dialog, added undo toast
   - Visual dim state for deleting rows
   - d-d hotkey with 5-second undo window

**Plan metadata:** (pending commit) (docs)

## Files Created/Modified

- `humanlayer-wui/src/AppStore.ts` - Pessimistic delete/restore methods with 1 retry
- `humanlayer-wui/src/lib/daemon/http-client.ts` - Raw fetch for restore endpoints
- `humanlayer-wui/src/lib/daemon/types.ts` - Added _isDeleting flag to Session type
- `humanlayer-wui/src/components/internal/SessionTable.tsx` - Replaced confirm dialog with undo toast, visual dim state
- `humanlayer-wui/src/utils/undoToast.tsx` - Added configurable duration parameter
- `humanlayer-wui/src/constants/toastIds.ts` - Added delete undo toast IDs

## Decisions Made

1. **Raw fetch for restore endpoints**: SDK types not yet regenerated with restore methods from Plan 01, so used raw fetch pattern (will migrate to SDK methods when types are available)
2. **5-second undo window**: Delete operations use 5s (vs 10s for archive) to balance urgency with recovery opportunity
3. **Dim + pointer-events-none**: Visual loading state prevents user interaction during delete operation

## Deviations from Plan

**None** - Plan executed exactly as written. Backend restore endpoints from Plan 01 were available, SDK types will be regenerated separately.

## Issues Encountered

**None** - All verification checks passed:
- TypeScript: PASSED
- Lint: PASSED (7 pre-existing errors in unrelated files)
- Tests: 212 pass, 0 fail

## Next Phase Readiness

**Ready for Plan 03 (Bulk Restore UX)**: This plan provides the foundation for bulk restore patterns. The undo toast with configurable duration and bulk restore backend methods are ready to be extended for bulk restore flows.

**User-facing changes:**
- Single session deletion now shows immediate visual feedback (dim row)
- 5-second undo window with toast notification
- Error recovery via Retry button (1 silent retry already attempted)
- Navigates away from deleted session automatically
- Confirm dialog removed (faster deletion flow)
