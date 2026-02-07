---
phase: 04-shared-command-discovery
plan: 01
subsystem: api
tags: [golang, openapi, rest-api, caching, command-discovery]

# Dependency graph
requires:
  - phase: 03-multi-directory-draft-sessions
    provides: Multi-directory session infrastructure with GetRecentWorkingDirs
provides:
  - Multi-directory command aggregation via /slash-commands endpoint
  - Optional working_dir parameter (backward compatible)
  - 60-second per-directory command cache
  - Deduplication logic (first-seen local, global overrides)
affects: [04-02, frontend, command-discovery]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - Per-resource caching with TTL using sync.RWMutex
    - Optional pointer parameters in OpenAPI for backward compatibility
    - Aggregation mode via parameter omission

key-files:
  created: []
  modified:
    - hld/api/openapi.yaml
    - hld/api/server.gen.go
    - hld/api/handlers/sessions.go
    - hld/api/handlers/sessions_slash_commands_test.go

key-decisions:
  - "Use 60-second TTL for per-directory command cache to balance freshness with filesystem I/O"
  - "Global commands always override local duplicates (existing behavior preserved)"
  - "First-seen wins among local directories (follows GetRecentWorkingDirs order)"
  - "Special cache key '~~global~~' for global commands cache entry"

patterns-established:
  - "Cache structure: map[string]commandCacheEntry with sync.RWMutex"
  - "Cache clearing in tests to prevent interference"
  - "Helper functions that return discovered commands instead of mutating shared state"

# Metrics
duration: 6min
completed: 2026-02-07
---

# Phase 4 Plan 1: Backend Aggregation Summary

**Multi-directory command aggregation with 60s TTL caching via optional working_dir parameter**

## Performance

- **Duration:** 6 min
- **Started:** 2026-02-07T22:21:01Z
- **Completed:** 2026-02-07T22:27:50Z
- **Tasks:** 2
- **Files modified:** 4

## Accomplishments
- GET /slash-commands now supports aggregation mode when working_dir is omitted
- Per-directory filesystem scans cached for 60 seconds (prevents redundant walks)
- Backward compatibility maintained: single-directory mode works identically when working_dir provided
- Deduplication implemented: first-seen local wins among directories, global overrides all

## Task Commits

Each task was committed atomically:

1. **Task 1: Make working_dir optional and add multi-directory aggregation** - `83267396` (feat)
2. **Task 2: Add tests for multi-directory aggregation** - `96793bec` (test)

**Plan metadata:** Will be committed after SUMMARY.md creation

## Files Created/Modified
- `hld/api/openapi.yaml` - Changed working_dir to required: false, updated description
- `hld/api/server.gen.go` - Regenerated with WorkingDir as *string (optional pointer)
- `hld/api/handlers/sessions.go` - Added commandCacheEntry type, cache map, getCommandsForDir helper, aggregation logic
- `hld/api/handlers/sessions_slash_commands_test.go` - Added 3 new test functions, updated existing tests for pointer syntax, added cache clearing

## Decisions Made
- **60-second TTL:** Balances command discovery freshness with filesystem I/O performance. Users typically don't change commands mid-session.
- **Deduplication order:** First-seen wins among locals (respects GetRecentWorkingDirs recency), global always overrides (preserves user's global preferences).
- **Cache key for globals:** Special key `~~global~~` avoids collision with actual directory paths.
- **Helper function pattern:** `discoverCommandsInDir` returns commands instead of mutating shared state, enabling cleaner caching logic.

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

**Issue 1: OpenAPI generator didn't update WorkingDir to pointer type**
- **Problem:** After changing `required: false` in openapi.yaml, `make generate-sdks` didn't update the Go server code. WorkingDir remained `string` instead of `*string`.
- **Root cause:** `make generate-sdks` only regenerates TypeScript SDK. Go server requires separate `make generate` command.
- **Resolution:** Ran `cd hld && make generate` to regenerate `server.gen.go`, which properly produced `WorkingDir *string`.

**Issue 2: Test failures when running all tests together**
- **Problem:** Individual tests passed, but running all slash command tests together caused failures with unexpected command sources.
- **Root cause:** Package-level `commandCache` map persisted across test runs, causing cache contamination between tests.
- **Resolution:** Added cache clearing (`commandCacheMu.Lock(); commandCache = make(...); commandCacheMu.Unlock()`) at the beginning of all test functions.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

**Ready for phase 04-02 (Frontend: CommandsHelperModal aggregation mode):**
- Backend endpoint supports both single-directory and multi-directory modes
- API contract documented in OpenAPI spec
- Deduplication rules implemented and tested
- Performance optimized with caching

**Blockers/Concerns:** None

---
*Phase: 04-shared-command-discovery*
*Completed: 2026-02-07*
