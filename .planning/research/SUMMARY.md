# Project Research Summary

**Project:** CodeLayer v2.0 "RPI & Beyond"
**Domain:** Local-first desktop AI coding session management
**Researched:** 2026-02-07
**Confidence:** HIGH

## Executive Summary

CodeLayer v2.0 evolves the existing Tauri+React+Go desktop app from basic session management to an intelligent, multi-provider workspace that maintains mental alignment between humans and AI. Research confirms all planned features can be built with the existing technology stack—no new dependencies required. The architecture was designed for extensibility, allowing clean integration through SQLite schema extensions, JSON-RPC API additions, and React component layers.

The recommended approach prioritizes session intelligence features (search, tags, pins) as table stakes that users expect from modern session managers, followed by RPI flow tracking as the core differentiator that sets CodeLayer apart from competitors like Cursor and Aider. Gemini CLI support and context compaction are valuable but can be deferred to later phases without compromising the v2.0 value proposition.

Key risks center on SQLite FTS5 compilation (must build with `-tags "fts5"`), provider event format normalization (Gemini CLI outputs differ from Claude Code), and unbounded metadata growth. All risks have proven mitigation strategies documented. Confidence is HIGH for core features (search, tags, RPI flow) and MEDIUM for provider abstraction (Gemini CLI event format not yet validated).

## Key Findings

### Recommended Stack

The existing stack supports all v2.0 features without new dependencies. SQLite FTS5 (full-text search) is the critical enabler for session intelligence and requires a compile-time flag rather than a new package. React 19 patterns and Tauri plugins are already in place.

**Core technologies:**
- **Tauri 2.9.1**: Desktop framework — proven in v1.0, provides native dialogs (directory picker), cross-platform
- **React 19.1.0**: UI framework — modern hooks, concurrent features, note: forwardRef deprecated
- **Go 1.24**: Backend daemon (hld) — fast, excellent concurrency for session management
- **SQLite with FTS5**: Session persistence and search — embedded ACID database, FTS5 enables sub-50ms full-text search on 1000+ sessions
- **Zustand 5.0.5**: State management — should upgrade to 5.0.10+ for persist middleware bug fix

**Critical finding:** All dependencies already installed. SQLite FTS5 requires build flag: `go build -tags "fts5" -o hld ./cmd/hld`

### Expected Features

CodeLayer is positioned as a local-first mental alignment tool, not just a session runner. Users expect session organization (search/tags) as table stakes and value RPI flow visibility as a unique differentiator.

**Must have (table stakes):**
- Session search — find past work in <30s, users expect this from any modern session manager
- Session tags — organize hundreds of sessions by project/feature/priority
- Session pins — keep important work accessible
- RPI flow tracking — unique to CodeLayer, prevents "black box" AI problem

**Should have (competitive):**
- Enhanced hover cards — show progress/objective at a glance without opening session
- Directory picker — UX polish, eliminate manual path typing
- Session notes — document decisions, searchable via FTS5

**Defer (v2+):**
- Gemini CLI support — nice expansion feature, not blocking for v2.0 value prop
- Context compaction — high value but complex, needs validation before shipping
- Session templates, slash command discovery — logical extensions for v2.1+

### Architecture Approach

All v2.0 features integrate cleanly through additive changes—new SQLite columns, new JSON-RPC methods, new React components. No rewrites or breaking changes to existing session management.

**Major components:**
1. **SQLite schema extensions** — 6 new columns across sessions/conversation_events tables, FTS5 virtual table with auto-sync triggers, all backward compatible
2. **Provider abstraction layer** — Go interface normalizes Claude Code and Gemini CLI event streams into unified format, eliminates provider-specific logic in core daemon
3. **Session metadata system** — Tags (JSON array), pins (boolean), notes (markdown), RPI stage (enum) with full-text indexing
4. **Computed metadata service** — Progress (completed/total tasks), current objective, pending approvals calculated on-demand from conversation events
5. **Frontend component layer** — SessionSearch (Cmd+K), TagEditor, DirectoryPicker, SessionHoverCard, RPIStageIndicator all composable with existing UI

**Data flow:** User action → JSON-RPC → hld API handler → SQLite (with FTS5 triggers) → SSE broadcast → Frontend render. Same pattern as v1.0, extended with metadata operations.

### Critical Pitfalls

1. **FTS5 not enabled in SQLite build** — Search completely broken if compiled without `-tags "fts5"`. Verify at startup with test table creation, add to CI/Makefile, show clear error if missing.

2. **Provider event format mismatches** — Gemini CLI outputs different JSON structure than Claude Code. Normalize in provider implementation, not in core daemon. Map to unified Event type with extensive tests.

3. **Unbounded metadata growth** — Without limits, FTS5 index balloons, search slows. Enforce: max 20 tags, 30 chars/tag, 50KB notes. Validate at API layer, truncate in FTS5 triggers.

4. **Race conditions in stage detection** — Multiple events arrive simultaneously, stage flips back/forth. Use transaction locks for stage updates, sequence events per session (single goroutine), debounce changes (1 second).

5. **Directory picker permissions denied** — macOS Gatekeeper, Linux sandboxing block file dialogs. Handle gracefully, fallback to text input, document required permissions in setup guide.

## Implications for Roadmap

Based on research, suggested phase structure prioritizes session intelligence foundations first (dependencies between search/tags/FTS5), then unique differentiators (RPI flow), then expansion features (Gemini, compaction).

### Phase 1: Session Intelligence Foundations
**Rationale:** Search, tags, and pins form an interconnected system—all depend on FTS5 virtual table and metadata columns. Must ship together for coherent UX. Users expect this from modern session managers (table stakes).

**Delivers:**
- Full-text search across sessions (Cmd+K, <50ms results)
- Tag system (max 20/session, chip input, FTS5 indexed)
- Pin sessions to top of list
- FTS5 database migration with auto-sync triggers

**Addresses:** Session organization (FEATURES.md must-have), FTS5 compilation (PITFALLS.md critical #1), metadata growth limits (PITFALLS.md critical #3)

**Avoids:** Tag parsing issues by storing as JSON array, not comma-delimited; unbounded growth by enforcing limits at API layer

### Phase 2: RPI Flow Visibility
**Rationale:** Core differentiator that sets CodeLayer apart from competitors. Depends on Phase 1 infrastructure (database setup complete) but is self-contained—no external dependencies on Gemini or compaction.

**Delivers:**
- RPI stage tracking (research/plan/implement/review/complete)
- Automatic stage detection from assistant messages
- Manual stage control dropdown
- Progress stepper visualization
- Stage indicator in session list

**Uses:** SQLite schema (rpi_stage column), sequential event processing (existing pattern in hld)

**Implements:** Stage detection service (ARCHITECTURE.md section 4), avoids race conditions (PITFALLS.md critical #4)

### Phase 3: Session Metadata Completeness
**Rationale:** Notes and enhanced hover cards complete the session intelligence picture started in Phase 1. Depends on Phase 1 (FTS5 table exists) and Phase 2 (RPI stage for hover display).

**Delivers:**
- Session notes (markdown, FTS5 indexed, 50KB limit)
- Enhanced hover cards (progress, objective, pending approvals)
- Notes autosave (1s debounce)
- Metadata caching (5min TTL)

**Addresses:** Documentation use case (FEATURES.md tertiary persona), hover performance (PITFALLS.md moderate #6)

### Phase 4: UX Polish
**Rationale:** Directory picker is low-risk, high-impact UX improvement. Tauri plugin already installed, no backend changes. Can ship independently after core features stable.

**Delivers:**
- Native directory picker (replaces text input)
- Multi-directory selection support
- Permission error handling with fallback
- Platform-specific setup documentation

**Uses:** @tauri-apps/plugin-dialog (already in package.json), DirectoryPicker component (ARCHITECTURE.md section 5)

**Avoids:** Permission denied errors (PITFALLS.md critical #5) via graceful fallback

### Phase 5: Context Management (Optional)
**Rationale:** High-value feature but complex and needs validation. Summarization quality depends on AI model, no standard patterns. Ship only if Phases 1-4 validate session intelligence hypothesis.

**Delivers:**
- Compact session button (creates new session with AI summary)
- Context usage indicator (progress bar)
- Parent session linking UI
- Summarization fallback (manual summary if AI fails)

**Addresses:** Context window pain point (FEATURES.md differentiator), compaction loops (PITFALLS.md moderate #10)

**Needs research:** Summarization prompt engineering, cost estimation, quality validation

### Phase 6: Provider Expansion (Optional)
**Rationale:** Gemini CLI support validates provider abstraction architecture but isn't required for v2.0 value proposition. Defer until core features proven and Gemini event format validated.

**Delivers:**
- Provider abstraction interface (Go)
- Gemini CLI provider implementation
- Provider selector in draft launcher
- Provider availability check at startup

**Addresses:** Multi-provider vision (FEATURES.md differentiator), event format normalization (PITFALLS.md critical #2), CLI not installed (PITFALLS.md moderate #7)

**Needs research:** Gemini CLI event format (unknown until tested), installation process, model selection UI

### Phase Ordering Rationale

- **Phases 1-2 are minimum viable v2.0**: Session intelligence + RPI flow deliver table stakes + differentiator. Can ship as standalone release.
- **Phase 3 completes the intelligence picture**: Notes + hover cards enhance but don't fundamentally change value prop.
- **Phase 4 is pure polish**: Directory picker improves UX but doesn't unlock new capabilities.
- **Phases 5-6 are expansion features**: Valuable but unproven. Ship only if time permits and core features validate.

Alternative: Ship Phases 1-2 as "v2.0 Session Intelligence", defer Phases 3-6 to v2.1. This de-risks timeline and allows user feedback before investing in compaction/Gemini.

### Research Flags

Phases likely needing deeper research during planning:
- **Phase 5 (Context Compaction):** Summarization prompt engineering needs testing with real sessions. Unclear if AI summaries will be high enough quality. Should prototype before committing to phase.
- **Phase 6 (Gemini CLI):** Event format unknown until Gemini CLI tested. Could discover incompatibilities that require rework. Integration test with actual Gemini CLI required.

Phases with standard patterns (skip research-phase):
- **Phase 1 (Session Intelligence):** SQLite FTS5 well-documented, React component patterns established, tag systems common
- **Phase 2 (RPI Flow):** Finite state machine pattern, standard Go concurrency patterns
- **Phase 3 (Metadata Completeness):** Markdown editing, hover cards, caching—all proven patterns
- **Phase 4 (UX Polish):** Tauri plugin usage already demonstrated in codebase (image picker)

## Confidence Assessment

| Area | Confidence | Notes |
|------|------------|-------|
| Stack | HIGH | All dependencies verified in current codebase, versions confirmed, no new packages required |
| Features | HIGH | MVP prioritization clear from user persona analysis, competitive positioning well-defined |
| Architecture | HIGH | Existing patterns support all features, backward compatible migrations, no breaking changes |
| Pitfalls | MEDIUM | FTS5/SQLite/Tauri pitfalls proven (HIGH), Gemini CLI pitfalls hypothetical until tested (LOW) |

**Overall confidence:** HIGH for Phases 1-4, MEDIUM for Phases 5-6

### Gaps to Address

**Gemini CLI event format (Phase 6):**
- Research shows provider abstraction architecture is sound, but actual Gemini CLI event stream format unknown
- Handle during planning: Create minimal Gemini integration test before phase planning. If format incompatible, defer to v2.1

**Summarization quality (Phase 5):**
- Context compaction depends on AI generating useful summaries, quality unknown until tested with real sessions
- Handle during planning: Prototype with 5-10 real sessions, measure summary quality. If <70% useful, provide manual summary option or defer feature

**FTS5 performance at scale:**
- Research shows <50ms for 1000 sessions, but CodeLayer users may accumulate 10,000+ sessions over time
- Handle during planning: Add performance benchmarks to Phase 1 plan, test with 10K synthetic sessions before shipping

**Tag taxonomy:**
- Research recommends free-form tags initially, but users may create inconsistent tags (bug/Bug/BUG)
- Handle during execution: Normalize tags to lowercase on save, add autocomplete from existing tags (low effort)

**Provider switching mid-session:**
- Architecture doesn't support changing provider after session launch (session tied to specific provider)
- Handle during documentation: Clearly state limitation, recommend creating new session if switching providers

## Sources

### Primary (HIGH confidence)
- **Codebase analysis:**
  - `humanlayer-wui/package.json` — All frontend dependencies verified
  - `hld/go.mod` — All backend dependencies verified
  - `hld/store/sqlite.go` — Current SQLite patterns analyzed
  - `humanlayer-wui/src-tauri/tauri.conf.json` — Tauri plugin config confirmed
- **Official documentation:**
  - [SQLite FTS5 Documentation](https://www.sqlite.org/fts5.html) — Full-text search extension, trigger behavior
  - [Tauri v2 Plugin Documentation](https://beta.tauri.app/plugin/) — Dialog, FS, Clipboard APIs
  - [React 19 Release Notes](https://react.dev/blog/2024/12/05/react-19) — forwardRef deprecation

### Secondary (MEDIUM confidence)
- [Go SQLite Tags](https://github.com/mattn/go-sqlite3#compilation) — Build flags for FTS5
- [Zustand v5 Changelog](https://github.com/pmndrs/zustand/releases) — Persist middleware fixes in 5.0.10+
- Desktop app sandboxing patterns — macOS Gatekeeper, Linux Flatpak/Snap permission requirements

### Tertiary (LOW confidence)
- Gemini CLI event format — Assumed similar to Claude Code, not yet validated with actual CLI
- User behavior patterns — Tag explosion, compaction loops hypothetical until observed in production

---
*Research completed: 2026-02-07*
*Ready for roadmap: yes*
