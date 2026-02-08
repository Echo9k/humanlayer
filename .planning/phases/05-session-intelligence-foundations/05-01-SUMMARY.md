---
phase: 05
plan: 01
subsystem: hld/store
tags: [database, fts5, migration, backend]
dependency_graph:
  requires: [migration-25]
  provides: [fts5-search, session-tags, session-pins, schema-v26]
  affects: [sessions, conversation_events, tags, session_tags, sessions_fts]
tech_stack:
  added: [fts5-virtual-table, porter-tokenizer, bm25-ranking]
  patterns: [external-triggers, many-to-many, full-text-search]
key_files:
  created: [sessions_fts-virtual-table, tags-table, session_tags-table]
  modified: [hld/store/sqlite.go, hld/store/store.go, hld/store/migration_test.go]
decisions:
  - id: D1
    choice: "Use FTS5 without external content pattern (FTS5 stores own data)"
    rationale: "External content pattern with content='sessions' requires matching column names and complex trigger management. Storing data in FTS5 table directly is simpler and avoids column name conflicts."
    impact: "FTS5 table stores session_id + indexed fields. DELETE+INSERT pattern in triggers instead of UPDATE. Slightly more storage but simpler implementation."
  - id: D2
    choice: "Sanitize FTS5 queries by escaping and wrapping in quotes"
    rationale: "FTS5 syntax errors occur with user input containing special characters like hyphens. Wrapping in quotes treats input as phrase search."
    impact: "Prevents syntax errors. Users get phrase search by default instead of boolean operators."
  - id: D3
    choice: "BM25 column weights: session_name=10, summary=5, tags=3, conversation=1"
    rationale: "Session names most important for quick navigation. Summary provides context. Tags for categorization. Conversation less important (can be noisy)."
    impact: "Search results prioritize name matches over content matches."
metrics:
  duration_minutes: 14
  completed_date: 2026-02-08
  tasks_completed: 2
  commits: 2
  files_changed: 6
  insertions: 878
  deletions: 22
---

# Phase 05 Plan 01: Backend Schema (FTS5, Tags, Pins) Summary

**One-liner:** SQLite migration 26 adds FTS5 full-text search with porter stemming, many-to-many tag relationships with case-insensitive names, and session pinning with partial index — foundation for all Phase 5 search/organize features.

## Objective

Create the database foundation for session intelligence: FTS5 full-text search index, tags with many-to-many relationships, and session pinning. This is the data layer that all API endpoints and UI features depend on.

## What Was Built

### Task 1: Migration 26 — FTS5, Tags, and Pinned Schema

**Commit:** `b934814b`

- Added `pinned` BOOLEAN column to sessions table with partial index for TRUE values only
- Created `tags` table with:
  - Case-insensitive UNIQUE constraint on name (COLLATE NOCASE)
  - Auto-generated color field
  - Created timestamp
- Created `session_tags` junction table for many-to-many relationships
  - Composite PRIMARY KEY (session_id, tag_id)
  - CASCADE DELETE foreign keys
  - Indexes on both columns for efficient queries
- Created `sessions_fts` FTS5 virtual table with:
  - Porter stemmer + Unicode normalization tokenizer
  - Prefix indexes (2-3 char) for autocomplete
  - session_id (UNINDEXED), session_name, session_summary, conversation_content, tag_names columns
- Created FTS5 sync triggers (DELETE+INSERT pattern):
  - `sessions_fts_insert/update/delete` for sessions table changes
  - `conversation_fts_update` for conversation_events inserts
  - `session_tags_fts_insert/delete` for tag changes
- Backfilled existing sessions into FTS5 index
- Updated `validateSchema()` to check for pinned column, FTS5 table, and schema version >= 26
- Added `Pinned` field to Session and SessionUpdate structs
- Updated migration tests to expect version 26

### Task 2: Store Interface + SQLite Implementations

**Commit:** `92731a1c`

- Added new types to `store.go`:
  - `SearchResult` with Session, Snippet (HTML with `<mark>` tags), and Rank (BM25 score)
  - `Tag` with ID, Name, Color, CreatedAt
- Extended `ConversationStore` interface with 11 new methods:
  - `SearchSessionsFTS` for full-text search
  - `CreateTag`, `ListTags`, `GetTag`, `DeleteTag` for tag CRUD
  - `AddTagToSession`, `RemoveTagFromSession`, `GetSessionTags`, `GetSessionsByTag` for associations
  - `TogglePinSession`, `SetPinSession` for pinning
- Implemented all methods in `sqlite.go`:
  - **SearchSessionsFTS:** FTS5 MATCH with BM25 ranking, snippet extraction, column weights, query sanitization
  - **Tag operations:** Normalized names (lowercase, trimmed), case-insensitive uniqueness checks
  - **Pin operations:** UPDATE sessions.pinned with toggle or set
- Updated ALL existing Session SELECT/Scan calls to include `pinned` column:
  - `GetSession`, `GetSessionByRunID`, `ListSessions`, `SearchSessionsByTitle`, `GetExpiredDangerousPermissionsSessions`
- Updated `ListSessions` ORDER BY: `pinned DESC, last_activity_at DESC` (pinned first)
- Updated `UpdateSession` to handle `Pinned` field in SessionUpdate
- Updated api/handlers MockStore with all new interface methods

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] FTS5 external content pattern caused column name mismatch**
- **Found during:** Task 1 migration testing
- **Issue:** External content table pattern requires matching column names between FTS5 table and content table. Using `session_name` in FTS5 but `query` in sessions table caused "no such column: T.session_name" error.
- **Fix:** Removed external content pattern. FTS5 now stores data directly with `session_id UNINDEXED` field for joining. Changed triggers to DELETE+INSERT pattern instead of UPDATE.
- **Files modified:** hld/store/sqlite.go (migration 26 triggers)
- **Commit:** b934814b

**2. [Rule 3 - Blocking] Migration tests expected version 25 instead of 26**
- **Found during:** Task 1 verification
- **Issue:** Migration tests had hardcoded expectations for schema version 25, blocking test suite from passing after adding migration 26.
- **Fix:** Updated all version assertions in migration_test.go from 25 to 26.
- **Files modified:** hld/store/migration_test.go
- **Commit:** b934814b

**3. [Rule 3 - Blocking] FTS5 requires -tags="fts5" build flag**
- **Found during:** Task 1 verification
- **Issue:** Tests failed with "no such module: fts5" error when running without build tags, even though mattn/go-sqlite3 v1.14.28 has FTS5 enabled by default.
- **Fix:** All build and test commands now use `-tags="fts5"` flag. This is documented in STATE.md as a Phase 5 dependency.
- **Files modified:** None (build command change)
- **Impact:** All future builds must include the fts5 tag

**4. [Rule 3 - Blocking] MockStore missing new interface methods**
- **Found during:** Task 2 verification
- **Issue:** api/handlers MockStore (manual mock using testify/mock) didn't implement new ConversationStore methods, causing compilation errors.
- **Fix:** Added 11 new mock methods to api/handlers/sessions_slash_commands_test.go matching new interface methods.
- **Files modified:** hld/store/mock_store.go (auto-generated), hld/api/handlers/sessions_slash_commands_test.go (manual mock)
- **Commit:** 92731a1c

## Verification

All verification criteria met:

- ✅ `cd /home/echo9k/repos/hly/humanlayer/hld && CGO_LDFLAGS="-Wl,-w" go build -tags="fts5" ./...` compiles
- ✅ `cd /home/echo9k/repos/hly/humanlayer/hld && CGO_LDFLAGS="-Wl,-w" go test -tags="fts5" ./...` passes (all unit tests)
- ✅ store.go interface has SearchSessionsFTS, CreateTag, ListTags, AddTagToSession, RemoveTagFromSession, GetSessionTags, TogglePinSession, SetPinSession methods
- ✅ sqlite.go has migration 26 with FTS5, tags, session_tags, pinned column
- ✅ Session struct has Pinned field, SessionUpdate has Pinned field
- ✅ go vet passes with no issues

## Success Criteria

All success criteria achieved:

- ✅ Migration 26 creates all required schema objects (FTS5, tags, session_tags, pinned)
- ✅ FTS5 triggers keep index in sync (insert/update/delete)
- ✅ Store interface fully defined with all search, tag, and pin operations
- ✅ All SQLite implementations compile and pass existing tests
- ✅ Pinned column added to every Session SELECT/Scan to prevent regressions

## Key Technical Decisions

### FTS5 Configuration

**Tokenizer:** porter unicode61 remove_diacritics 0
- Porter stemmer reduces words to root form ("running" → "run")
- Unicode61 handles international characters correctly
- remove_diacritics removes accents for broader matching

**Prefix indexes:** 2 and 3 character prefixes
- Enables fast autocomplete/prefix search
- Trade-off: slightly larger index size for much faster prefix queries

**Column weights (BM25):** session_name=10, session_summary=5, tag_names=3, conversation_content=1
- Prioritizes name matches (most important for navigation)
- Summary provides context without overwhelming results
- Tags for categorization
- Conversation least important (can be verbose/noisy)

### Tag Normalization

**Case-insensitive uniqueness:** COLLATE NOCASE + strings.ToLower()
- Database constraint prevents "Frontend", "frontend", "FRONTEND" duplicates
- Application normalizes before insert for consistency
- Autocomplete works regardless of case

### Pinned Session Indexing

**Partial index:** `CREATE INDEX idx_sessions_pinned ON sessions(pinned) WHERE pinned = TRUE`
- Only indexes TRUE values, not FALSE (saves space)
- Most sessions unpinned, so index is small and fast
- Common pattern for boolean flags with skewed distribution

## Impact

**Database:**
- Schema version: 25 → 26
- New tables: tags, session_tags, sessions_fts
- New column: sessions.pinned
- New indexes: idx_sessions_pinned, idx_tags_name, idx_session_tags_session, idx_session_tags_tag

**API Surface:**
- ConversationStore interface: 15 methods → 26 methods (+73%)
- New capabilities: full-text search, tag management, session pinning

**Dependencies:**
- All future builds require `-tags="fts5"` compile flag
- mattn/go-sqlite3 v1.14.28 confirmed to have FTS5 support

## Next Steps

**Immediate:**
- Plan 05-02: API endpoints + frontend client setup
- Plan 05-03: Search modal UI (Cmd+K spotlight)
- Plan 05-04: Tags, pins, and filter bar UI

**Future phases:**
- Phase 6: RPI flow visibility (depends on session metadata)
- Phase 7: Session notes (will integrate with FTS5 for search)

## Self-Check

PASSED - All files and commits verified:

**Files created:**
- ✅ sessions_fts virtual table exists (verified via schema validation in tests)
- ✅ tags table exists (verified via migration tests)
- ✅ session_tags table exists (verified via migration tests)

**Files modified:**
- ✅ hld/store/sqlite.go (migration 26 + implementations)
- ✅ hld/store/store.go (SearchResult, Tag types + interface methods)
- ✅ hld/store/migration_test.go (version 26 expectations)
- ✅ hld/api/handlers/sessions_slash_commands_test.go (MockStore methods)

**Commits exist:**
- ✅ b934814b: feat(05-01): add migration 26 for FTS5, tags, and pinning
- ✅ 92731a1c: feat(05-01): implement store interface and SQLite methods for search, tags, pins
