# Phase 4: Shared Command Discovery - Research

**Researched:** 2026-02-07
**Domain:** Command discovery UX, API design, caching strategies
**Confidence:** HIGH

## Summary

Slash command discovery currently works per-directory: users can only see commands available in their current working directory. Phase 4 aims to show commands from ALL directories the user has worked with, deduplicated and accessible from any context.

The implementation requires both backend and frontend changes. The backend currently requires a `working_dir` parameter for the `/slash-commands` endpoint. To support "shared" discovery, we need to either make this parameter optional (defaulting to aggregate from recent paths) or create a new aggregation endpoint. The frontend already has `CommandsHelperModal` which can be enhanced to show aggregated commands.

Commands are discovered from `.claude/commands/*.md` files with YAML frontmatter containing `description` and `model` fields. The current implementation already deduplicates global vs local commands (global wins), but doesn't aggregate across multiple working directories.

**Primary recommendation:** Extend `/slash-commands` endpoint to accept optional `working_dir` parameter. When omitted, aggregate commands from all recent paths (fetched via `/recent-paths`). Frontend uses `CommandsHelperModal` (already exists) with enhanced grouping to show directory source.

## Standard Stack

### Core (Already in Codebase)
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| cmdk | ^1.1.1 | Command palette UI (Ctrl+K pattern) | Industry standard for command palettes, used by Linear, Vercel, etc. |
| TipTap | ^3.0.9 | Rich text editor with Mention extension | Slash command autocomplete in editor |
| Zustand | ^5.0.5 | State management | Lightweight, existing pattern for app state |
| fuzzy (npm) | ^0.1.3 | Fuzzy search for commands | Frontend command filtering |
| sahilm/fuzzy (Go) | Latest | Fuzzy search backend | Backend command filtering |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| react-hotkeys-hook | ^5.1.0 | Keyboard shortcuts | Opening CommandsHelperModal with Shift+? |
| Radix UI Dialog | ^1.1.14 | Modal primitives | CommandsHelperModal uses DialogPrimitive |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Backend aggregation | Frontend multi-fetch and merge | Backend: single API call, better perf. Frontend: no backend changes, more network calls |
| Optional working_dir param | New `/slash-commands/aggregate` endpoint | Optional param: simpler, backward compatible. New endpoint: cleaner separation |
| cmdk library | Custom command palette | cmdk is 10KB, battle-tested, has fuzzy search built-in |

**Installation:**
```bash
# All dependencies already installed
# Backend uses existing sahilm/fuzzy for Go
# Frontend uses existing cmdk + fuzzy packages
```

## Architecture Patterns

### Recommended Implementation Flow
```
User Opens Commands Helper (Shift+?)
    ↓
Frontend calls /slash-commands (no working_dir)
    ↓
Backend fetches /recent-paths (limit: 10)
    ↓
Backend discovers commands from each path:
  - {path}/.claude/commands/*.md (local)
  - ~/.config/claude-code/commands/*.md (global)
    ↓
Backend deduplicates by command name:
  - Global commands win over local
  - First occurrence wins across directories
  - Track source directory for display
    ↓
Backend returns: {name, source, description, model, directory?}
    ↓
Frontend displays in CommandsHelperModal
  - Group by source (Local/Global)
  - Show directory if local and from multiple dirs
  - Fuzzy search filters all results
```

### Pattern 1: Backend Command Aggregation

**What:** Extend GetSlashCommands handler to aggregate from recent paths when working_dir omitted
**When to use:** For "show all commands" use case
**Example:**
```go
// Source: Proposed enhancement to hld/api/handlers/sessions.go:1652
func (h *SessionHandlers) GetSlashCommands(ctx context.Context, req api.GetSlashCommandsRequestObject) (api.GetSlashCommandsResponseObject, error) {
    workingDir := req.Params.WorkingDir

    var dirsToSearch []string
    if workingDir == "" {
        // No working_dir provided - aggregate from recent paths
        recentPaths, err := h.store.GetRecentPaths(ctx, 10) // Limit to avoid perf issues
        if err != nil {
            slog.Warn("Failed to fetch recent paths for command aggregation", "error", err)
            dirsToSearch = []string{} // Fall back to global only
        } else {
            for _, rp := range recentPaths {
                dirsToSearch = append(dirsToSearch, rp.Path)
            }
        }
    } else {
        // Single directory provided - existing behavior
        dirsToSearch = []string{workingDir}
    }

    // Rest of discovery logic remains same, just iterate dirsToSearch
    commandMap := make(map[string]api.SlashCommand)
    for _, dir := range dirsToSearch {
        localCommandsDir := filepath.Join(expandTilde(dir), ".claude", "commands")
        discoverCommands(localCommandsDir, api.SlashCommandSourceLocal)
    }

    // Global commands discovered once (same as before)
    globalCommandsDir := filepath.Join(expandTilde(configDir), "commands")
    discoverCommands(globalCommandsDir, api.SlashCommandSourceGlobal)

    // ... existing fuzzy search and return logic
}
```

### Pattern 2: Frontend Command Discovery Flow

**What:** Enhance CommandsHelperModal to call endpoint without working_dir when showing "all commands"
**When to use:** User opens command helper from any context
**Example:**
```typescript
// Source: Proposed enhancement to humanlayer-wui/src/components/CommandsHelperModal.tsx:60
useEffect(() => {
  if (!open) return

  const fetchCommands = async () => {
    setIsLoading(true)
    setError(null)
    try {
      // Call without working_dir to get aggregated commands from all recent directories
      const response = await daemonClient.getSlashCommands({
        workingDir: '', // Empty string signals "aggregate mode"
        query: '/',
      })
      setCommands(response.data || [])
    } catch (err) {
      logger.error('Failed to fetch commands for helper:', err)
      setError('Failed to load commands')
      setCommands([])
    } finally {
      setIsLoading(false)
    }
  }

  fetchCommands()
}, [open])
```

### Pattern 3: Command Deduplication Strategy

**What:** Deduplicate commands by name, with precedence rules
**When to use:** When aggregating commands from multiple sources
**Precedence (highest to lowest):**
1. Global commands (`~/.config/claude-code/commands/*.md`)
2. Local commands from most recently used directory
3. Local commands from other directories (first-seen wins)

**Example:**
```go
// Source: Existing pattern in hld/api/handlers/sessions.go:1724-1744
// Enhanced for multi-directory support

commandMap := make(map[string]api.SlashCommand)

// 1. Discover local commands from all directories (newest first)
for _, dir := range dirsToSearchOrderedByRecency {
    discoverCommands(localDir, api.SlashCommandSourceLocal, func(cmd api.SlashCommand) {
        if _, exists := commandMap[cmd.Name]; !exists {
            commandMap[cmd.Name] = cmd
        }
        // If exists, skip (earlier directory wins)
    })
}

// 2. Discover global commands (override any local)
discoverCommands(globalDir, api.SlashCommandSourceGlobal, func(cmd api.SlashCommand) {
    commandMap[cmd.Name] = cmd // Always override
})
```

### Anti-Patterns to Avoid

- **Frontend Multi-Fetch:** Calling `/slash-commands` N times (once per recent path) creates thundering herd, slow UX, race conditions
- **No Deduplication:** Showing duplicate commands confuses users, violates phase requirement "not duplicated per directory"
- **Unbounded Aggregation:** Aggregating from ALL directories ever used (could be 100+) causes performance issues. Limit to recent 10-20.
- **No Caching:** Re-scanning filesystem on every modal open is wasteful. Backend should cache per directory for 30-60 seconds.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Command palette UI | Custom modal with search input | cmdk library (already installed) | 10KB, keyboard nav, fuzzy search, grouping, widely used |
| Fuzzy command search | Custom string matching | sahilm/fuzzy (backend), fuzzy npm (frontend) | Already in use, handles Unicode, ranks results |
| Command file parsing | Regex-based frontmatter extraction | gopkg.in/yaml.v3 (already used) | Handles edge cases, validates YAML structure |
| Recent paths tracking | Custom usage counter | Existing `/recent-paths` endpoint | Already tracks usage_count and last_used, used by file browser |

**Key insight:** Command discovery is a solved problem. The missing piece is aggregation across directories, not the discovery mechanism itself. Reuse existing patterns, just extend them to multiple paths.

## Common Pitfalls

### Pitfall 1: Performance Degradation with Many Directories

**What goes wrong:** User has 50+ recent paths. Aggregating commands scans 50+ directories, takes 5+ seconds, modal freezes.

**Why it happens:** No limit on recent paths used for aggregation. Each directory requires filesystem walk of `.claude/commands/`.

**How to avoid:**
1. Limit recent paths to 10-20 (most relevant subset)
2. Implement directory-level caching (cache commands per directory for 60s)
3. Add timeout to discovery (return partial results if >2s)
4. Consider background indexing (scan directories asynchronously, cache results)

**Warning signs:**
- Modal takes >1s to open
- Backend logs show 20+ directory walks
- CPU spike when opening command helper
- Users with 100+ projects in recent paths

### Pitfall 2: Stale Command Cache

**What goes wrong:** User adds new command file to `.claude/commands/`, but it doesn't appear in modal for minutes. Or deletes command, but it still shows.

**Why it happens:** Backend caches commands per directory, but cache never invalidates when files change.

**How to avoid:**
1. Use short TTL (30-60s) for cache
2. OR implement file watching for `.claude/commands/` directories (complex)
3. OR add "Refresh" button in CommandsHelperModal
4. Document that new commands appear within 60s

**Warning signs:**
- User creates `/gsd:my-command` but can't find it
- Deleted commands still appear
- Cache lasts indefinitely (no TTL)

### Pitfall 3: Ambiguous Command Sources

**What goes wrong:** User sees `/create-plan` command but doesn't know which directory it's from. They edit `/projectA/.claude/commands/create-plan.md` but command doesn't change (it's actually from `/projectB/`).

**Why it happens:** Deduplication hides which directory won. UI doesn't show source directory for local commands.

**How to avoid:**
1. Add optional `directory` field to SlashCommand response (only for local commands from non-current directory)
2. Show directory hint in UI: "/create-plan (from ~/projectB)"
3. Consider grouping: "Local (current)", "Local (other projects)", "Global"

**Warning signs:**
- User confusion about which command file is being used
- Support requests: "I edited the command but it didn't change"
- Multiple projects have same command name

### Pitfall 4: Modal Doesn't Respect Current Context

**What goes wrong:** User is in ProjectA, opens command helper, sees commands from ProjectB that won't work in current context.

**Why it happens:** "Shared across all directories" interpreted as "show everything regardless of context". But some commands are project-specific.

**How to avoid:**
1. Prioritize current directory's commands (show them first)
2. Add visual distinction: "Available here" vs "From other projects"
3. Consider filtering: option to show only current directory vs all directories
4. Document that commands are discovered based on working directory when launched

**Warning signs:**
- User selects command that fails immediately
- Commands designed for specific project show up everywhere
- No way to see "just this project's commands"

## Code Examples

Verified patterns from existing codebase and proposed enhancements:

### Current Command Discovery (Per-Directory)

```go
// Source: hld/api/handlers/sessions.go:1652-1830
func (h *SessionHandlers) GetSlashCommands(ctx context.Context, req api.GetSlashCommandsRequestObject) (api.GetSlashCommandsResponseObject, error) {
    workingDir := req.Params.WorkingDir
    if workingDir == "" {
        return api.GetSlashCommands400JSONResponse{
            BadRequestJSONResponse: api.BadRequestJSONResponse{
                Error: api.ErrorDetail{
                    Code:    "HLD-4001",
                    Message: "Working directory is required",
                },
            },
        }, nil
    }

    // Discover local commands: {workingDir}/.claude/commands/*.md
    localCommandsDir := filepath.Join(expandTilde(workingDir), ".claude", "commands")

    // Discover global commands: ~/.config/claude-code/commands/*.md
    configDir := os.Getenv("CLAUDE_CONFIG_DIR")
    if configDir == "" {
        homeDir, _ := os.UserHomeDir()
        configDir = filepath.Join(homeDir, ".config", "claude-code")
    }
    globalCommandsDir := filepath.Join(expandTilde(configDir), "commands")

    // Use map for deduplication (global wins over local)
    commandMap := make(map[string]api.SlashCommand)

    discoverCommands(localCommandsDir, api.SlashCommandSourceLocal)
    discoverCommands(globalCommandsDir, api.SlashCommandSourceGlobal) // Overrides local

    // Apply fuzzy search if query provided
    // ... existing logic
}
```

### Proposed: Aggregated Command Discovery

```go
// Source: Proposed enhancement to hld/api/handlers/sessions.go
func (h *SessionHandlers) GetSlashCommands(ctx context.Context, req api.GetSlashCommandsRequestObject) (api.GetSlashCommandsResponseObject, error) {
    workingDir := req.Params.WorkingDir

    // NEW: Make working_dir optional for aggregation
    var dirsToSearch []string
    if workingDir != "" {
        // Existing behavior: single directory
        dirsToSearch = []string{workingDir}
    } else {
        // NEW: Aggregate from recent paths
        recentPaths, err := h.store.GetRecentPaths(ctx, 10)
        if err != nil {
            slog.Warn("Failed to fetch recent paths", "error", err)
            // Fall back to global commands only
            dirsToSearch = []string{}
        } else {
            for _, rp := range recentPaths {
                dirsToSearch = append(dirsToSearch, rp.Path)
            }
        }
    }

    commandMap := make(map[string]api.SlashCommand)

    // Discover local commands from all directories
    for _, dir := range dirsToSearch {
        localCommandsDir := filepath.Join(expandTilde(dir), ".claude", "commands")
        if err := discoverCommands(localCommandsDir, api.SlashCommandSourceLocal); err != nil {
            slog.Debug("Skipping directory", "dir", dir, "error", err)
            continue
        }
    }

    // Global commands override any local
    configDir := os.Getenv("CLAUDE_CONFIG_DIR")
    if configDir == "" {
        homeDir, _ := os.UserHomeDir()
        configDir = filepath.Join(homeDir, ".config", "claude-code")
    }
    globalCommandsDir := filepath.Join(expandTilde(configDir), "commands")
    discoverCommands(globalCommandsDir, api.SlashCommandSourceGlobal)

    // ... rest of existing logic (fuzzy search, sorting, return)
}
```

### Frontend: CommandsHelperModal Enhancement

```typescript
// Source: humanlayer-wui/src/components/CommandsHelperModal.tsx:45-79
// Current implementation requires active session or recent path

useEffect(() => {
  if (!open) return

  // Current: Try active session first, then fall back to most recent path
  const workingDir = activeSessionDetail?.session?.workingDir || recentPaths[0]?.path

  if (!workingDir) {
    setCommands([])
    setCurrentWorkingDir(null)
    setError('No working directory available. Open a session or use a recent project.')
    return
  }

  setCurrentWorkingDir(workingDir)
  const fetchCommands = async () => {
    setIsLoading(true)
    setError(null)
    try {
      const response = await daemonClient.getSlashCommands({
        workingDir,  // Current: always requires working_dir
        query: '/',
      })
      setCommands(response.data || [])
    } catch (err) {
      logger.error('Failed to fetch commands for helper:', err)
      setError('Failed to load commands')
      setCommands([])
    } finally {
      setIsLoading(false)
    }
  }

  fetchCommands()
}, [open, activeSessionDetail?.session?.workingDir, recentPaths])
```

### Proposed: Show All Commands Mode

```typescript
// Source: Proposed enhancement to CommandsHelperModal.tsx
const [showAllCommands, setShowAllCommands] = useState(true) // NEW: Toggle for "all commands" mode

useEffect(() => {
  if (!open) return

  const fetchCommands = async () => {
    setIsLoading(true)
    setError(null)
    try {
      let response
      if (showAllCommands) {
        // NEW: Fetch aggregated commands from all recent directories
        response = await daemonClient.getSlashCommands({
          workingDir: '', // Empty signals aggregation mode
          query: '/',
        })
        setCurrentWorkingDir('All recent projects')
      } else {
        // Existing: Fetch commands for specific directory
        const workingDir = activeSessionDetail?.session?.workingDir || recentPaths[0]?.path
        if (!workingDir) {
          setError('No working directory available')
          return
        }
        response = await daemonClient.getSlashCommands({
          workingDir,
          query: '/',
        })
        setCurrentWorkingDir(workingDir)
      }

      setCommands(response.data || [])
    } catch (err) {
      logger.error('Failed to fetch commands:', err)
      setError('Failed to load commands')
    } finally {
      setIsLoading(false)
    }
  }

  fetchCommands()
}, [open, showAllCommands, activeSessionDetail?.session?.workingDir, recentPaths])
```

### Enhanced Command Grouping in UI

```typescript
// Source: Proposed enhancement to CommandsHelperModal.tsx:151-160
// Current: Groups by source only (Local/Global)

const groupedCommands = commands.reduce(
  (acc, cmd) => {
    const source = cmd.source || 'unknown'
    if (!acc[source]) acc[source] = []
    acc[source].push(cmd)
    return acc
  },
  {} as Record<string, SlashCommand[]>,
)

// PROPOSED: Enhanced grouping with directory info
const groupedCommands = commands.reduce(
  (acc, cmd) => {
    let groupKey = cmd.source === 'global' ? 'Global' : 'Local'

    // If showing all commands, sub-group local by directory
    if (showAllCommands && cmd.source === 'local' && cmd.directory) {
      groupKey = `Local (${cmd.directory})`
    }

    if (!acc[groupKey]) acc[groupKey] = []
    acc[groupKey].push(cmd)
    return acc
  },
  {} as Record<string, SlashCommand[]>,
)
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Per-directory command discovery | Still per-directory | Current state | Users can't discover commands from other projects |
| No command descriptions | YAML frontmatter with description/model | Existing | Users see what commands do |
| Manual command listing | Fuzzy search autocomplete | Existing | Fast command discovery |
| No command helper modal | CommandsHelperModal (Shift+?) | Existing | Centralized command reference |

**Phase 4 Goal:** Move from "per-directory" to "shared across all directories" while maintaining performance and clarity.

## Open Questions

### Q1: Should aggregation be the default mode or opt-in?

**What we know:**
- CommandsHelperModal currently shows commands for ONE directory
- User might want both: "show all" vs "show current project only"
- Different use cases: discovery (all) vs focused work (current)

**What's unclear:**
- Do users primarily want to discover all available commands?
- Or do they want to see only relevant commands for current context?

**Recommendation:**
- **Default to aggregation mode** (shows all recent directories)
- Add toggle: "All projects" vs "Current project only"
- Remember user preference in localStorage
- **Rationale:** Phase 4 goal is "shared across all directories", implies aggregation is primary use case

### Q2: How many recent paths should be included in aggregation?

**What we know:**
- `/recent-paths` endpoint supports limit parameter (default 20, max 100)
- Each directory requires filesystem scan
- Performance degrades with many directories
- Users typically work in 3-5 projects regularly

**What's unclear:**
- Is 10 directories enough for coverage?
- Is 20 too many for performance?
- Should it be user-configurable?

**Recommendation:**
- **Start with limit of 10** recent paths
- Monitor performance (log scan time per directory)
- Make configurable if needed (localStorage setting)
- **Rationale:** 10 covers most users' active projects without performance hit. Can increase based on telemetry.

### Q3: Should command caching be directory-level or global?

**What we know:**
- Filesystem scans are expensive (walk `.claude/commands/` tree)
- Commands change infrequently (user edits files)
- Current implementation has no caching

**What's unclear:**
- Is 60s TTL sufficient for cache freshness?
- Should cache be per-directory or per-query?
- How to invalidate cache when files change?

**Recommendation:**
- **Directory-level cache** with 60s TTL (map[directory]commandList)
- Store in memory (no persistence needed)
- Manual refresh button in UI for immediate invalidation
- **Rationale:** Balances freshness vs performance. File watching is complex; short TTL is simpler.

### Q4: Should we show directory source in the UI?

**What we know:**
- Deduplication hides which directory a command came from
- User might want to know where command is defined (for editing)
- UI space is limited in dropdown

**What's unclear:**
- Is directory source information valuable to users?
- Does it clutter the UI?
- Only needed when there are conflicts?

**Recommendation:**
- **Show directory only when ambiguous** (local command from non-current directory)
- Format: "/command-name (from ~/projectB)"
- Add tooltip on hover with full path
- **Rationale:** Provides context when needed without cluttering common case (global commands or current directory's commands)

## Sources

### Primary (HIGH confidence)
- Codebase files read directly:
  - `/hld/api/handlers/sessions.go:1652-1830` - Current GetSlashCommands implementation
  - `/hld/api/openapi.yaml:744-774` - API spec for /slash-commands endpoint
  - `/humanlayer-wui/src/components/CommandsHelperModal.tsx` - Existing command helper modal
  - `/humanlayer-wui/src/components/internal/SessionDetail/components/SlashCommandList.tsx` - Slash command autocomplete in editor
  - `/humanlayer-wui/src/components/internal/SessionDetail/components/ResponseEditor.tsx` - TipTap integration
  - `/humanlayer-wui/package.json` - Frontend dependencies (cmdk, TipTap, Zustand, fuzzy)
  - `/hld/api/handlers/sessions_slash_commands_test.go` - Test cases for command discovery

### Secondary (MEDIUM confidence)
- Phase 3 research document patterns:
  - `.planning/phases/03-multi-directory-draft-sessions/03-RESEARCH.md` - Example research structure and thoroughness

### Tertiary (LOW confidence)
- None - all findings from direct codebase inspection

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - All libraries already in use, verified in package.json
- Architecture: HIGH - Current implementation well-understood, clear extension path
- Backend changes: HIGH - Minimal changes needed (optional parameter, aggregate logic)
- Frontend changes: HIGH - CommandsHelperModal already exists, just needs aggregation mode
- Pitfalls: MEDIUM - Performance concerns based on filesystem scan characteristics, not empirically measured
- Caching strategy: MEDIUM - TTL-based approach is standard, file watching is alternative but more complex

**Research date:** 2026-02-07
**Valid until:** 30 days (feature-level change, implementation details stable)

**Key Decisions for Planner:**
1. Backend approach: Make `working_dir` parameter optional (backward compatible)
2. Aggregation limit: Start with 10 recent paths
3. Caching strategy: 60s TTL per directory, in-memory only
4. UI mode: Default to "all commands", add toggle for "current only"
5. Directory display: Show source directory only when ambiguous (local from other projects)
