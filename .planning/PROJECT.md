# CodeLayer Improvement Milestone

## What This Is

CodeLayer is an agentic coding tool that manages AI coding sessions (currently Claude Code) through a desktop UI. Its core strength is iterative brainstorming — looping between user and AI to refine ideas before implementation. This milestone stabilizes existing features, fixes UX inconsistencies, and begins platform expansion beyond Claude Code.

## Core Value

The brainstorming loop — users can iterate on ideas with AI across multiple rounds until the concept is polished and ready to implement. Everything else supports that loop.

## Requirements

### Validated

- ✓ Session lifecycle management (create, monitor, complete Claude Code sessions) — existing
- ✓ Conversation tracking with messages, tool calls, and tool results — existing
- ✓ Human-in-the-loop approvals (approve/deny tool execution) — existing
- ✓ Desktop UI via Tauri + React with keyboard shortcuts — existing
- ✓ CLI/MCP integration via hlyr for Claude Code — existing
- ✓ SQLite persistence with event-driven state sync — existing
- ✓ Session grouping by directory — existing
- ✓ OpenRouter model support (nightly) — existing
- ✓ Theme support (dark/light mode) — existing
- ✓ Rich markdown rendering in conversations — existing
- ✓ Session archiving — existing

### Active

- [ ] Delete chat works reliably (currently fails silently in some cases)
- [ ] Grouped chats retain collapsed/expanded state across interactions
- [ ] Safety delay reduced from 3 seconds to 1 second
- [ ] Draft sessions support multiple directory selection (matching existing chat behavior)
- [ ] Shared slash commands list with brief descriptions (not directory-specific)
- [ ] Gemini CLI as an alternative session backend (same launch/manage pattern as Claude Code)

### Out of Scope

- Mobile app — desktop-first tool, no mobile use case
- Additional AI providers beyond Gemini CLI — one expansion at a time
- Rewriting the daemon in a different language — Go is working fine
- Cloud-hosted sessions — CodeLayer is a local tool

## Context

- This is a brownfield project with an established architecture (Tauri + React frontend, Go daemon, TypeScript CLI)
- The UI has accumulated quirks from recent rapid development
- The codebase map is at `.planning/codebase/` with full architecture, stack, and conventions documentation
- GSD (a workflow tool) has an existing pattern for connecting to Gemini CLI that can inform the platform expansion work
- Draft sessions currently only allow a single directory, while existing chats already support multiple — this is an inconsistency, not a new feature

## Constraints

- **Tech stack**: Must work within existing Tauri + React + Go architecture — no framework changes
- **Backend compatibility**: Daemon API changes must not break existing hlyr CLI integration
- **Local-first**: All features must work without cloud connectivity (except optional HumanLayer Cloud API)

## Key Decisions

| Decision | Rationale | Outcome |
|----------|-----------|---------|
| Bug fixes before features | Stabilize existing UX before adding new capabilities | — Pending |
| Gemini CLI same pattern as Claude Code | Consistent session management, simpler codebase | — Pending |
| Shared commands over per-directory | Users want commands available everywhere, not just per-project | — Pending |

---
*Last updated: 2026-02-07 after initialization*
