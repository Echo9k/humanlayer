---
phase: 01-session-deletion-reliability
plan: 01
subsystem: backend-daemon
tags: [soft-delete, restore, database, migration, api]

requires:
  - phase: 00-project-setup
    provides: Database schema foundation
provides:
  - Soft delete infrastructure with deleted_at timestamp column
  - Restore capabilities for soft-deleted sessions
  - Backend API endpoints for delete/restore operations
affects: [02-frontend-undo-toast]

tech-stack:
  added: []
  patterns: [soft-delete-pattern, reversible-operations]

key-files:
  created: []
  modified:
    - hld/store/store.go
    - hld/store/sqlite.go
    - hld/store/migration_test.go
    - hld/api/handlers/sessions.go
    - hld/api/handlers/sessions_slash_commands_test.go
    - hld/api/openapi.yaml
    - hld/api/*.gen.go (regenerated)

key-decisions:
  - "Soft delete uses deleted_at timestamp rather than boolean flag for future TTL support"
  - "ListSessions filters out soft-deleted sessions by default (WHERE deleted_at IS NULL)"
  - "GetSession still returns soft-deleted sessions (needed for restore operations)"
  - "Bulk restore endpoint uses /sessions/deleted/restore to avoid conflict with existing /sessions/restore (for draft sessions)"

duration: 14min
completed: 2026-02-07
---

# Phase 01 Plan 01: Backend Soft Delete Summary

**Soft delete with restore via deleted_at column and migration 25, supporting reversible session deletion through HTTP API**

## Performance
- **Duration:** 14min
- **Started:** 2026-02-07T19:26:46Z
- **Completed:** 2026-02-07T19:41:22Z
- **Tasks:** 2/2
- **Files modified:** 7

## Accomplishments
- Added soft delete infrastructure to store layer with deleted_at timestamp column
- Implemented SoftDeleteSession and RestoreSession store methods
- Created migration 25 with deleted_at column and index for efficient filtering
- Updated all SELECT queries to include deleted_at in scan operations
- Modified HTTP handlers to use soft delete instead of hard delete
- Added restore endpoints (single and bulk) to API
- Updated OpenAPI specification and regenerated SDK code
- All existing tests continue to pass with new soft delete behavior

## Task Commits
1. **Task 1: Add soft delete infrastructure to store layer** - `560e42e6` (feat)
   - Added DeletedAt *time.Time field to Session struct
   - Added SoftDeleteSession and RestoreSession to ConversationStore interface
   - Implemented migration 25 for deleted_at column with index
   - Updated ListSessions to filter WHERE deleted_at IS NULL
   - Updated all SELECT/Scan operations to include deleted_at field
   - Fixed migration tests to expect version 25

2. **Task 2: Add soft delete and restore HTTP endpoints** - `f09b3827` (feat)
   - Changed DeleteSession to use SoftDeleteSession
   - Changed BulkDeleteSessions to use SoftDeleteSession
   - Removed cleanupSessionImages from soft delete operations
   - Added RestoreSession handler (POST /sessions/{id}/restore)
   - Added BulkRestoreSessions handler (POST /sessions/deleted/restore)
   - Updated OpenAPI descriptions from "permanently delete" to "soft delete"
   - Regenerated Go server code and TypeScript SDK

## Files Created/Modified
- `hld/store/store.go` - Added DeletedAt field and soft delete methods to interface
- `hld/store/sqlite.go` - Migration 25, SoftDeleteSession/RestoreSession implementation, updated queries
- `hld/store/migration_test.go` - Updated version expectations from 22 to 25
- `hld/api/handlers/sessions.go` - Soft delete handlers and restore endpoints
- `hld/api/handlers/sessions_slash_commands_test.go` - Added methods to MockStore
- `hld/api/openapi.yaml` - Updated delete descriptions, added restore endpoints
- `hld/api/*.gen.go` - Regenerated from OpenAPI spec

## Decisions Made
- Soft delete uses nullable timestamp (deleted_at) rather than boolean flag to enable future TTL-based cleanup
- ListSessions filters out soft-deleted sessions to hide them from default views
- GetSession does NOT filter deleted_at, allowing restore operations to find sessions
- Bulk restore uses different path (/sessions/deleted/restore) to avoid collision with existing draft restore endpoint
- Image cleanup removed from soft delete - deferred to hard delete or TTL cleanup

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] Updated migration test version expectations**
- **Found during:** Task 1 build/test phase
- **Issue:** Migration tests hardcoded expected version 22, but adding migration 25 meant database is now at version 25
- **Fix:** Updated all test assertions to expect version 25 instead of 22
- **Files modified:** `hld/store/migration_test.go` (5 assertions updated)
- **Commit:** Included in Task 1 commit (560e42e6)

**2. [Rule 3 - Blocking] Added SoftDeleteSession and RestoreSession to MockStore**
- **Found during:** Task 2 test phase
- **Issue:** Test compilation failing because MockStore in sessions_slash_commands_test.go didn't implement new interface methods
- **Fix:** Added SoftDeleteSession and RestoreSession mock methods following existing pattern
- **Files modified:** `hld/api/handlers/sessions_slash_commands_test.go`
- **Commit:** Included in Task 2 commit (f09b3827)

**3. [Rule 3 - Blocking] Changed bulk restore endpoint path**
- **Found during:** Task 2 OpenAPI generation
- **Issue:** `/sessions/restore` already exists for restoring discarded draft sessions
- **Fix:** Changed bulk restore endpoint to `/sessions/deleted/restore` to avoid conflict
- **Files modified:** `hld/api/openapi.yaml`
- **Commit:** Included in Task 2 commit (f09b3827)

## Issues Encountered
None beyond the auto-fixed blocking issues above.

## Next Phase Readiness
Backend foundation for reversible deletion is complete. Frontend can now implement the undo toast pattern using:
- `DELETE /sessions/{id}/delete` for soft delete
- `POST /sessions/{id}/restore` for restoring within undo window
- Sessions hidden from list by default (deleted_at filter)

Ready to proceed with Phase 01 Plan 02 (Frontend undo toast implementation).
