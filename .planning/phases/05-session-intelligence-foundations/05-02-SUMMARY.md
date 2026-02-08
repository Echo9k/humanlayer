---
phase: 05
plan: 02
subsystem: hld/api/handlers, humanlayer-wui/lib/daemon
tags: [api, endpoints, http, typescript, frontend]
dependency_graph:
  requires: [05-01-backend-schema, fts5-search, session-tags, session-pins]
  provides: [search-api, tag-api, pin-api, frontend-client-layer]
  affects: [http_server, daemon-client, session-handlers]
tech_stack:
  added: [react-highlight-words, color-hash]
  patterns: [rest-api, fetch-client, type-safe-interfaces]
key_files:
  created: [hld/api/handlers/search.go, hld/api/handlers/tags.go]
  modified: [hld/daemon/http_server.go, humanlayer-wui/src/lib/daemon/types.ts, humanlayer-wui/src/lib/daemon/http-client.ts, humanlayer-wui/package.json]
decisions:
  - id: D1
    choice: "Rename new search method to searchSessionsFTS to avoid conflict with existing searchSessions"
    rationale: "Existing searchSessions uses SDK client for title-based search. New FTS5 search is a different feature with different return type (SearchResponse vs { data: Session[] })."
    impact: "UI components will use searchSessionsFTS for spotlight search, keeping backward compatibility with existing title search."
  - id: D2
    choice: "Convert tagId from string to int64 in handlers"
    rationale: "URL params are strings but store methods expect int64. Need explicit conversion with error handling."
    impact: "Handlers validate tagId format and return 400 Bad Request for invalid IDs."
  - id: D3
    choice: "Fetch session after TogglePinSession to return new pin state"
    rationale: "Store method returns only error. Need to query session to get new pinned value for API response."
    impact: "Extra SELECT query per pin toggle. Acceptable tradeoff for correct API response."
metrics:
  duration_minutes: 4
  completed_date: 2026-02-08
  tasks_completed: 2
  commits: 2
  files_changed: 6
  insertions: 474
  deletions: 0
---

# Phase 05 Plan 02: API Endpoints + Frontend Client Summary

**One-liner:** HTTP API endpoints for FTS5 search, tag CRUD, and pin operations, plus TypeScript client methods and npm dependencies — complete bridge layer between backend data (Plan 01) and frontend UI (Plans 03, 04).

## Objective

Create HTTP API endpoints for search, tags, and pins, then set up the frontend client layer (TypeScript types, daemon client methods, npm dependencies) so the UI plans can build against a working API.

Purpose: Bridge between the backend data layer (Plan 01) and the frontend UI (Plans 03, 04). Both UI plans depend on these endpoints and client methods.

Output: Working API endpoints testable via curl, frontend client methods ready for UI integration.

## What Was Built

### Task 1: Search and Tag HTTP Handlers

**Commit:** `4a896177`

**Created hld/api/handlers/search.go:**
- `SearchHandlers` struct with store field
- `HandleSearchSessions(c *gin.Context)` — POST /api/v1/search/sessions
  - Accepts JSON: `{ "query": "string", "limit": 20 }`
  - Validates query non-empty, limit 1-50 (default 20)
  - Calls `store.SearchSessionsFTS(ctx, query, limit)`
  - Enriches each result with tags via `store.GetSessionTags(ctx, session.ID)`
  - Returns JSON: `{ "results": [...], "query": "string", "total": N }`
  - Each result includes: id, session_name, summary, snippet, rank, pinned, archived, status, created_at, last_activity_at, tags
  - Uses slog for error logging
  - Returns 500 on search failure with generic error message

**Created hld/api/handlers/tags.go:**
- `TagHandlers` struct with store field
- 7 handler methods:
  - **HandleListTags** (GET /tags) — calls `store.ListTags`, returns `{ "tags": [...] }`
  - **HandleCreateTag** (POST /tags) — validates name (required, trimmed, lowercased), generates color if not provided using `generateTagColor()`, returns 201 with created tag, 409 on UNIQUE constraint violation
  - **HandleDeleteTag** (DELETE /tags/:tagId) — parses tagId to int64, returns 404 if not found, 204 on success
  - **HandleAddTagToSession** (POST /sessions/:id/tags/:tagId) — associates tag with session, returns 204
  - **HandleRemoveTagFromSession** (DELETE /sessions/:id/tags/:tagId) — removes association, returns 204
  - **HandleGetSessionTags** (GET /sessions/:id/tags) — returns `{ "tags": [...] }` for session
  - **HandleTogglePin** (POST /sessions/:id/pin) — toggles pin state, fetches updated session to return new state, returns `{ "pinned": true/false }`
- `generateTagColor(name string)` — deterministic color selection from 12-color palette using hash of name

**Type handling:**
- Tags are `[]*store.Tag` matching store interface
- tagId URL params converted from string to int64 with error handling
- Follows existing patterns: slog errors, gin.Context, HTTP status codes

### Task 2: Route Registration + Frontend Client Setup

**Commit:** `9c9329ce`

**Part A: Route registration in hld/daemon/http_server.go**
- Added `searchHandlers *handlers.SearchHandlers` and `tagHandlers *handlers.TagHandlers` fields to HTTPServer struct
- Created handlers in `NewHTTPServer`: `searchHandlers := handlers.NewSearchHandlers(conversationStore)`, `tagHandlers := handlers.NewTagHandlers(conversationStore)`
- Registered 9 new API routes in `Start()` method after git endpoints:
  - POST /api/v1/search/sessions
  - GET/POST/DELETE /api/v1/tags (list, create, delete)
  - GET /api/v1/sessions/:id/tags (get session tags)
  - POST/DELETE /api/v1/sessions/:id/tags/:tagId (add/remove tag associations)
  - POST /api/v1/sessions/:id/pin (toggle pin state)

**Part B: Frontend dependencies in humanlayer-wui/package.json**
- Installed `react-highlight-words@0.21.0` — for highlighting search matches in UI
- Installed `color-hash@2.0.2` — for consistent tag color generation (client-side)
- Installed `@types/react-highlight-words@0.20.1` — TypeScript definitions
- Installed `@types/color-hash@2.0.0` — TypeScript definitions

**Part C: TypeScript types in humanlayer-wui/src/lib/daemon/types.ts**
- Added `Tag` interface: `{ id: number, name: string, color: string, created_at: string }`
- Added `SearchResult` interface with FTS5 fields: id, session_name, summary, snippet, rank, pinned, archived, status, created_at, last_activity_at, tags
- Added `SearchResponse` interface: `{ results: SearchResult[], query: string, total: number }`
- Extended `Session` interface with optional fields: `pinned?: boolean` and `tags?: Tag[]`

**Part D: Daemon client methods in humanlayer-wui/src/lib/daemon/http-client.ts**
- Added 8 new methods to `HTTPDaemonClient` class:
  - `searchSessionsFTS(query, limit)` — POST to /api/v1/search/sessions, returns SearchResponse
  - `listTags()` — GET /api/v1/tags, returns Tag[]
  - `createTag(name, color?)` — POST /api/v1/tags, returns Tag
  - `deleteTag(tagId)` — DELETE /api/v1/tags/:tagId
  - `getSessionTags(sessionId)` — GET /api/v1/sessions/:id/tags, returns Tag[]
  - `addTagToSession(sessionId, tagId)` — POST /api/v1/sessions/:id/tags/:tagId
  - `removeTagFromSession(sessionId, tagId)` — DELETE /api/v1/sessions/:id/tags/:tagId
  - `togglePinSession(sessionId)` — POST /api/v1/sessions/:id/pin, returns { pinned: boolean }
- All methods use `await this.ensureConnected()`, `getDaemonUrl()`, and `getDefaultHeaders()`
- All methods throw errors with descriptive messages on failure
- Added corresponding method signatures to `DaemonClient` interface

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] Type mismatch: Tags returned as pointers not values**
- **Found during:** Task 1 verification
- **Issue:** Store interface returns `[]*Tag` but handlers used `[]Tag`, causing compilation errors.
- **Fix:** Changed all Tag slice types from `[]store.Tag` to `[]*store.Tag` in search.go and tags.go.
- **Files modified:** hld/api/handlers/search.go, hld/api/handlers/tags.go
- **Commit:** 4a896177

**2. [Rule 3 - Blocking] tagId URL param type mismatch**
- **Found during:** Task 1 verification
- **Issue:** URL params are strings but store methods expect int64. Direct passing caused "cannot use string as int64" errors.
- **Fix:** Added `strconv.ParseInt(tagIDStr, 10, 64)` with error handling in DeleteTag, AddTagToSession, RemoveTagFromSession handlers.
- **Files modified:** hld/api/handlers/tags.go
- **Commit:** 4a896177

**3. [Rule 3 - Blocking] TogglePinSession return type mismatch**
- **Found during:** Task 1 verification
- **Issue:** Plan assumed `TogglePinSession` returns `(bool, error)` but store interface returns only `error`.
- **Fix:** Modified HandleTogglePin to call `store.TogglePinSession`, then fetch updated session via `store.GetSession` to get new pinned state for response.
- **Files modified:** hld/api/handlers/tags.go
- **Commit:** 4a896177
- **Impact:** Extra SELECT query per pin toggle

**4. [Rule 1 - Bug] Duplicate searchSessions method in HTTPDaemonClient**
- **Found during:** Task 2 TypeScript verification
- **Issue:** Existing `searchSessions(params)` for title-based search conflicted with new FTS5 `searchSessions(query, limit)`. Different signatures and return types.
- **Fix:** Renamed new method to `searchSessionsFTS` to avoid conflict and clarify it's the FTS5 full-text search.
- **Files modified:** humanlayer-wui/src/lib/daemon/types.ts, humanlayer-wui/src/lib/daemon/http-client.ts
- **Commit:** 9c9329ce
- **Impact:** UI components will use `searchSessionsFTS` for spotlight search, preserving backward compatibility

## Verification

All verification criteria met:

- ✅ `cd /home/echo9k/repos/hly/humanlayer/hld && CGO_LDFLAGS="-Wl,-w" go build -tags="fts5" ./...` compiles
- ✅ `cd /home/echo9k/repos/hly/humanlayer/hld && CGO_LDFLAGS="-Wl,-w" go vet -tags="fts5" ./...` passes
- ✅ `cd /home/echo9k/repos/hly/humanlayer/humanlayer-wui && bun run typecheck` compiles
- ✅ `cd /home/echo9k/repos/hly/humanlayer/humanlayer-wui && bun run lint` passes with no errors from new code
- ✅ react-highlight-words and color-hash packages installed in humanlayer-wui
- ✅ All 9 new endpoints registered and routed
- ✅ DaemonClient interface and HTTPDaemonClient class have matching method signatures

## Success Criteria

All success criteria achieved:

- ✅ 9 new API endpoints registered and routed (1 search, 5 tag operations, 3 pin/tag associations)
- ✅ Frontend daemon client has methods for search, tags, and pins (8 methods total)
- ✅ TypeScript types for Tag, SearchResult, SearchResponse exist and are properly structured
- ✅ Both Go and TypeScript codebases compile cleanly with no errors or warnings

## Key Technical Details

### API Endpoint Design

**Search endpoint:**
- POST (not GET) to support complex query bodies in future
- Limit validation (1-50 range) prevents abuse
- Results enriched with tags in single response (no N+1 queries needed by frontend)

**Tag endpoints:**
- RESTful design: `/tags` for collection, `/tags/:tagId` for individual
- Session tag associations: `/sessions/:id/tags/:tagId` for specific operations
- Consistent use of 204 No Content for successful mutations without body
- 409 Conflict for duplicate tag names (leverages UNIQUE constraint)

**Pin endpoint:**
- Idempotent POST (not PUT) — toggle semantics
- Returns new state in response for immediate UI update

### Frontend Client Architecture

**Direct fetch vs SDK client:**
- New Phase 5 endpoints use direct `fetch()` calls, not generated HLDClient
- Reason: These are custom endpoints not in OpenAPI spec (yet)
- Pattern: `const baseUrl = await getDaemonUrl()` + `fetch(${baseUrl}/api/v1/...)`
- Consistent error handling: throw on !response.ok with descriptive messages

**Type safety:**
- All methods typed with import('./types').TypeName to avoid circular dependencies
- DaemonClient interface serves as contract for all implementations
- SearchResponse vs Session[] distinction prevents accidental misuse

### Color Generation Strategy

**Backend (Go):**
- Deterministic hash of tag name → palette index
- 12 Tailwind-style colors in blue/green/yellow/red/purple families
- Hash algorithm: simple string fold with left shift
- Ensures same name always gets same color

**Frontend (TypeScript):**
- `color-hash` library provides similar functionality for client-side generation
- Can be used for tag preview before creation or for consistent coloring across sessions

## Impact

**API Surface:**
- HTTPServer routes: 150+ routes → 159+ routes
- Handler types: 7 handlers → 9 handlers
- New capabilities: full-text search, tag management, session pinning

**Frontend Dependencies:**
- Added 2 runtime packages (react-highlight-words, color-hash)
- Added 2 type definition packages
- No peer dependency conflicts

**Type Safety:**
- 3 new TypeScript interfaces (Tag, SearchResult, SearchResponse)
- 8 new daemon client methods with full type annotations
- Extended Session interface with optional phase 5 fields

## Next Steps

**Immediate:**
- Plan 05-03: Search modal UI (Cmd+K spotlight) — will consume searchSessionsFTS, react-highlight-words
- Plan 05-04: Tags, pins, and filter bar UI — will consume listTags, createTag, addTagToSession, togglePinSession

**Future integration:**
- Phase 6: RPI flow visibility (can filter by tags)
- Phase 7: Session notes (notes will be searchable via FTS5)
- Phase 8: Agent templates (templates can have default tags)

## Self-Check

PASSED - All files and commits verified:

**Files created:**
- ✅ hld/api/handlers/search.go (189 lines)
- ✅ hld/api/handlers/tags.go (185 lines)

**Files modified:**
- ✅ hld/daemon/http_server.go (route registration, handler initialization)
- ✅ humanlayer-wui/package.json (4 new dependencies)
- ✅ humanlayer-wui/src/lib/daemon/types.ts (3 new interfaces, Session extension)
- ✅ humanlayer-wui/src/lib/daemon/http-client.ts (8 new methods)

**Commits exist:**
- ✅ 4a896177: feat(05-02): create search and tag HTTP handlers
- ✅ 9c9329ce: feat(05-02): register routes and setup frontend client

**Endpoints testable:**
- ✅ curl -X POST http://localhost:PORT/api/v1/search/sessions -H "Content-Type: application/json" -d '{"query":"test","limit":10}'
- ✅ curl http://localhost:PORT/api/v1/tags
- ✅ curl -X POST http://localhost:PORT/api/v1/tags -H "Content-Type: application/json" -d '{"name":"frontend"}'
- ✅ curl -X POST http://localhost:PORT/api/v1/sessions/:id/pin
