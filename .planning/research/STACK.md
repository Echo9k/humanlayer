# Technology Stack: CodeLayer v2.0

**Project:** CodeLayer
**Researched:** 2026-02-07

## Recommended Stack

### Core Framework

| Technology | Version | Purpose | Why |
|------------|---------|---------|-----|
| **Tauri** | 2.9.1 | Desktop app framework | Existing, proven in v1.0, native dialogs, cross-platform |
| **React** | 19.1.0 | UI framework | Existing, modern hooks, concurrent features |
| **Go** | 1.24 | Backend daemon (hld) | Existing, fast, excellent concurrency for session management |
| **TypeScript** | 5.3.3 | Frontend language | Existing, type safety, IDE support |

### Database

| Technology | Version | Purpose | Why |
|------------|---------|---------|-----|
| **SQLite** | 3.x (with FTS5) | Session persistence | Existing, embedded, ACID, FTS5 for full-text search |

### Infrastructure

| Technology | Version | Purpose | Why |
|------------|---------|---------|-----|
| **JSON-RPC** | HTTP-based | Frontend-backend communication | Existing pattern, simple, debuggable |
| **SSE** (Server-Sent Events) | Standard | Real-time session updates | Existing, unidirectional, efficient for event streams |
| **Unix sockets** | Standard | Local IPC (dev mode) | Existing alternative to HTTP |

### Supporting Libraries

#### Frontend (React)

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| **Zustand** | 5.0.5 | State management | Global app state, session list, user preferences |
| **@radix-ui** | Various | UI primitives | All interactive components (dialogs, dropdowns, tooltips) |
| **Sonner** | 2.0.5 | Toast notifications | User feedback, undo actions |
| **react-hotkeys-hook** | 5.1.0 | Keyboard shortcuts | All hotkey bindings |
| **react-markdown** | 9.0.0 | Markdown rendering | Session notes, conversation messages |
| **@tauri-apps/plugin-dialog** | 2.4.2 | Native file/directory picker | Directory selection (already installed) |
| **@tauri-apps/plugin-fs** | ~2 | File system access | Reading/writing files (already installed) |
| **@tauri-apps/plugin-clipboard-manager** | ~2 | Clipboard operations | Copy/paste actions (already installed) |
| **Tailwind CSS** | 4.1.10 | Styling | All component styling |

#### Backend (Go)

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| **mattn/go-sqlite3** | Latest | SQLite driver | All database operations |
| **humanlayer/claudecode-go** | Internal | Claude Code SDK | Claude Code session launching |
| **Standard library** | Go 1.24 | HTTP, JSON, context | Most backend logic (no heavy frameworks) |

## No New Dependencies Required

**Key finding:** All v2.0 features can be built with existing dependencies. No new npm or go packages needed.

- **Gemini CLI**: Shell execution (Go `os/exec` standard library)
- **Full-text search**: SQLite FTS5 (compile flag, not a separate package)
- **Directory picker**: `@tauri-apps/plugin-dialog` (already installed)
- **Hover cards**: Radix UI Tooltip (already installed)
- **Progress bars**: Radix UI Progress (already installed)
- **Search UI**: Existing Command component pattern

## Alternatives Considered

### For Session Intelligence

| Category | Recommended | Alternative | Why Not |
|----------|-------------|-------------|---------|
| **Full-text search** | SQLite FTS5 | ElasticSearch | Overkill for local desktop app, adds complexity |
| **Full-text search** | SQLite FTS5 | Bleve (Go) | FTS5 more performant, better integrated with SQLite |
| **Full-text search** | SQLite FTS5 | MiniSearch (JS) | Client-side search limits dataset size, FTS5 server-side |

### For Provider Abstraction

| Category | Recommended | Alternative | Why Not |
|----------|-------------|-------------|---------|
| **Gemini CLI invocation** | os/exec with JSON parsing | Official Gemini Go SDK | CLI simpler, fewer dependencies, matches Claude Code pattern |
| **Provider interface** | Custom Go interface | Plugin architecture | Unnecessary complexity, only 2 providers planned |

### For Directory Picker

| Category | Recommended | Alternative | Why Not |
|----------|-------------|-------------|---------|
| **File dialog** | @tauri-apps/plugin-dialog | rfd (Rust) | Tauri plugin already integrated, matches existing image picker |
| **File dialog** | @tauri-apps/plugin-dialog | Native OS dialogs via shell | Tauri plugin handles cross-platform differences |

## Installation

### Backend (Go)

All dependencies already in `go.mod`. SQLite FTS5 requires compile flag:

```bash
# In hld/
go build -tags "fts5" -o hld ./cmd/hld
```

**Makefile entry:**
```makefile
build-hld:
	cd hld && go build -tags "fts5" -o hld ./cmd/hld
```

### Frontend (React/Tauri)

All dependencies already in `package.json`. No new installations required:

```bash
cd humanlayer-wui
bun install  # Already installs everything needed
```

**Verify Tauri plugins:**
```bash
# Check package.json includes (already present):
# "@tauri-apps/plugin-dialog": "^2.4.2"
# "@tauri-apps/plugin-fs": "~2"
# "@tauri-apps/plugin-clipboard-manager": "~2"
```

## Version Compatibility

### React 19 Patterns

**Important:** React 19 deprecated `forwardRef`. Use `ref` prop directly:

```typescript
// OLD (don't use)
const Component = forwardRef((props, ref) => { ... })

// NEW (React 19)
function Component({ ref, ...props }: { ref?: Ref<HTMLElement> }) { ... }
```

### Zustand 5.0.5

**Important:** v5.0.10+ fixed persist middleware bug. Current version (5.0.5) may have issues. Consider upgrade:

```bash
cd humanlayer-wui
bun add zustand@^5.0.10
```

### Go 1.24

Current Go version in different modules:
- `hld/`: Go 1.24
- `claudecode-go/`: Go 1.21
- `hlyr/`: N/A (TypeScript)

**No conflicts** - Go modules are independent.

## Build Flags & Configuration

### SQLite FTS5

**Critical:** FTS5 not enabled by default in all SQLite builds. Must compile with tag:

```bash
# Build with FTS5
CGO_ENABLED=1 go build -tags "fts5" -o hld ./cmd/hld

# Verify FTS5 available
sqlite3 test.db "CREATE VIRTUAL TABLE test_fts USING fts5(content);"
# Should succeed without error
```

### Tauri Configuration

**Existing config** (`humanlayer-wui/src-tauri/tauri.conf.json`):

```json
{
  "plugins": {
    "dialog": {
      "all": true,
      "open": true,
      "save": false
    },
    "fs": {
      "all": false,
      "readFile": true,
      "writeFile": true,
      "readDir": true
    }
  }
}
```

**No changes needed** for v2.0 features.

## Performance Considerations

### SQLite FTS5 Performance

| Operation | Expected Time | Notes |
|-----------|---------------|-------|
| Full-text search (1000 sessions) | < 50ms | FTS5 is highly optimized |
| Insert session with FTS index | < 5ms | Triggers fire automatically |
| Update session (re-index) | < 10ms | Incremental index update |

### React Rendering Performance

| Operation | Expected Time | Notes |
|-----------|---------------|-------|
| Session list render (100 items) | < 100ms | Virtualized scrolling recommended if > 500 items |
| Hover card open | < 50ms | Cached session data |
| Search as-you-type | Debounced 300ms | Standard UX pattern |

### Go Concurrency

**Existing pattern:** Each session runs in separate goroutine. v2.0 maintains this:

```go
// No changes needed - existing pattern handles multiple providers
go func() {
    provider.Launch(ctx, config)
}()
```

## Migration Strategy

### Database

**FTS5 migration** (one-time, on app update):

```sql
-- Migration 10 (part of v2.0)
CREATE VIRTUAL TABLE IF NOT EXISTS sessions_fts USING fts5(
  session_id UNINDEXED,
  query, summary, notes, tags,
  content='sessions',
  content_rowid='rowid'
);

-- Populate from existing sessions
INSERT INTO sessions_fts(session_id, query, summary, notes, tags)
SELECT id, query, summary, '', '' FROM sessions;
```

**Rollback safety:** FTS5 table independent of main tables. Can drop without data loss:

```sql
-- Safe rollback
DROP TABLE IF EXISTS sessions_fts;
```

### Frontend

**No breaking changes.** New UI components are additive:

- Existing session list still works
- New search dialog is optional (Cmd+K shortcut)
- Tags, pins, notes appear only if set (backward compatible)

## Sources

### Primary (HIGH confidence)

- **Codebase analysis:**
  - `/humanlayer-wui/package.json` - All frontend dependencies
  - `/hld/go.mod` - All backend dependencies
  - `/humanlayer-wui/src-tauri/tauri.conf.json` - Tauri plugin config
  - `/hld/store/sqlite.go` - Current SQLite usage patterns

- **Official documentation:**
  - [SQLite FTS5 Documentation](https://www.sqlite.org/fts5.html) - Full-text search extension
  - [Tauri v2 Plugin Documentation](https://beta.tauri.app/plugin/) - Dialog, FS, Clipboard plugins
  - [React 19 Release Notes](https://react.dev/blog/2024/12/05/react-19) - forwardRef deprecation

### Secondary (MEDIUM confidence)

- [Go SQLite Tags](https://github.com/mattn/go-sqlite3#compilation) - Build flags documentation
- [Zustand v5 Changelog](https://github.com/pmndrs/zustand/releases) - Persist middleware fixes

### Tertiary (LOW confidence)

- Community discussions on FTS5 performance (general knowledge, not project-specific)

## Metadata

**Confidence:** HIGH - All dependencies verified in current codebase, no new packages required
**Research date:** 2026-02-07
**Valid until:** 90 days (dependency versions stable)
