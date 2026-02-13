---
phase: 05-concurrent-safety
plan: 02
subsystem: database
tags: [sqlite, migration, error-handling, go, structured-errors]

# Dependency graph
requires:
  - phase: 05-concurrent-safety
    provides: Migration 29 added cli_backend column
provides:
  - Migration 30 backfills NULL/empty cli_backend to 'claude'
  - HUMANLAYER_DEFAULT_BACKEND env var for configurable default
  - LaunchError struct with Category/Message/Path/Recovery/Metadata for programmatic error handling
  - All 4 error categories: binary_not_found, permission_denied, start_failed, config_invalid
affects: [06-error-visibility, daemon-startup, session-manager]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Degraded mode pattern: migration failure logs error but allows daemon startup"
    - "Typed error structs with rich metadata for Phase 6 UI integration"
    - "LaunchError compatible with errors.As for programmatic handling"

key-files:
  created:
    - hld/session/errors.go
  modified:
    - hld/store/sqlite.go
    - hld/store/migration_test.go
    - hld/config/config.go
    - hld/session/manager.go

key-decisions:
  - "Migration backfill failure logs error but continues startup (degraded mode)"
  - "LaunchError metadata includes OS, arch, PATH, configured path, original error for debugging"
  - "errors.As pattern enables downstream programmatic error categorization"

patterns-established:
  - "Migration pattern: data backfill separated from schema changes (migration 29 schema, migration 30 data)"
  - "Error wrapping: existing errors converted to LaunchError in getters if not already typed"
  - "Rich metadata in error structs for Phase 6 selective UI exposure"

# Metrics
duration: 7min
completed: 2026-02-12
---

# Phase 05 Plan 02: Migration 30 and LaunchError Summary

**Database migration backfills NULL cli_backend to 'claude' with degraded mode on failure, plus LaunchError struct with 4 categories for programmatic error handling**

## Performance

- **Duration:** 7 min 4s
- **Started:** 2026-02-13T00:19:14Z
- **Completed:** 2026-02-13T00:26:18Z
- **Tasks:** 2
- **Files modified:** 7

## Accomplishments
- Migration 30 backfills all NULL/empty cli_backend rows to 'claude' on daemon startup
- Backfill failure logs error but daemon starts in degraded mode (does not crash)
- HUMANLAYER_DEFAULT_BACKEND env var configurable, defaults to 'claude'
- LaunchError struct with Category/Message/Path/Recovery/Metadata for rich error context
- All 4 error categories defined for programmatic handling (binary_not_found, permission_denied, start_failed, config_invalid)

## Task Commits

Each task was committed atomically:

1. **Task 1: Add migration 30 for cli_backend backfill and configurable default backend** - `04a21fba` (feat)
   - DefaultBackend field added to Config with HUMANLAYER_DEFAULT_BACKEND env var binding
   - Migration 30 backfills NULL/empty cli_backend to 'claude'
   - Migration failure logs error but allows daemon startup (degraded mode)
   - TestMigration30BackfillCliBackend verifies NULL, empty, and existing values handled correctly

2. **Task 2: Create LaunchError struct and wire into session manager** - `8742e47f` (feat)
   - LaunchError struct in hld/session/errors.go with all required fields
   - 4 error categories: binary_not_found, permission_denied, start_failed, config_invalid
   - getClaudeClient() and getGeminiClient() return LaunchError with rich metadata
   - initializeClaudeClient() uses LaunchError for permission denied and path not found
   - initializeGeminiClient() uses LaunchError for path not found
   - errors.As compatible for downstream programmatic handling

## Files Created/Modified

### Created
- `hld/session/errors.go` - LaunchError struct with Category, Message, Path, Recovery, Metadata fields and NewLaunchError constructor

### Modified
- `hld/store/sqlite.go` - Added migration 30 to backfill cli_backend (degraded mode on failure)
- `hld/store/migration_test.go` - Added TestMigration30BackfillCliBackend verifying NULL/empty/existing value handling
- `hld/config/config.go` - Added DefaultBackend field with HUMANLAYER_DEFAULT_BACKEND env var binding, defaults to 'claude'
- `hld/session/manager.go` - Updated client initialization to return typed LaunchError with rich metadata (OS, arch, PATH, configured path)
- `hld/go.mod`, `hld/go.sum` - Go module updates from go mod tidy

## Decisions Made

1. **Degraded mode over crash** - Migration 30 backfill failure logs error but allows daemon to start in degraded mode. Recording the migration version still fails hard to prevent re-running partial migrations. This ensures existing sessions don't prevent daemon startup while maintaining migration integrity.

2. **LaunchError metadata richness** - Included OS, arch, PATH, configured path, original error in metadata. Phase 6 (Error Visibility) can selectively expose fields to UI for debugging while keeping user-facing messages concise.

3. **errors.As pattern** - LaunchError implements error interface with pointer receiver (*LaunchError).Error(), enabling errors.As(err, &LaunchError{}) for programmatic category checking by downstream code.

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

1. **In-memory database test issue** - Initial TestMigration30 used `:memory:` database which created fresh DB on reopen rather than persisting state across close/reopen cycle. Fixed by switching to file-based database in t.TempDir() matching existing migration test patterns (TestMigrationFromBuggyState17).

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

- Migration 30 ready for production deployment (backfills existing sessions, handles failure gracefully)
- LaunchError struct ready for Phase 6 (Error Visibility) UI integration
- All error categories defined for programmatic handling
- errors.As pattern verified for downstream error categorization
- DefaultBackend configurable via env var for future multi-backend flexibility

## Self-Check: PASSED

All created files exist:
- FOUND: hld/session/errors.go
- FOUND: hld/store/sqlite.go
- FOUND: hld/store/migration_test.go
- FOUND: hld/config/config.go
- FOUND: hld/session/manager.go

All commits exist:
- FOUND: 04a21fba (Task 1)
- FOUND: 8742e47f (Task 2)

---
*Phase: 05-concurrent-safety*
*Completed: 2026-02-12*
