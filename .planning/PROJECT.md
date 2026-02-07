# CodeLayer Improvement Milestone

## What This Is

CodeLayer is an agentic coding tool that manages AI coding sessions (currently Claude Code) through a desktop UI. Its core strength is iterative brainstorming — looping between user and AI to refine ideas before implementation. v1.0 shipped reliability fixes and UX consistency improvements that make the brainstorming loop smooth and predictable.

## Core Value

The brainstorming loop — users can iterate on ideas with AI across multiple rounds until the concept is polished and ready to implement. Everything else supports that loop.

## Requirements

### Validated

- Session lifecycle management (create, monitor, complete Claude Code sessions) — existing
- Conversation tracking with messages, tool calls, and tool results — existing
- Human-in-the-loop approvals (approve/deny tool execution) — existing
- Desktop UI via Tauri + React with keyboard shortcuts — existing
- CLI/MCP integration via hlyr for Claude Code — existing
- SQLite persistence with event-driven state sync — existing
- Session grouping by directory — existing
- OpenRouter model support (nightly) — existing
- Theme support (dark/light mode) — existing
- Rich markdown rendering in conversations — existing
- Session archiving — existing
- Delete chat works reliably with soft delete, undo toast, and restore — v1.0
- Grouped chats retain collapsed/expanded state per-session — v1.0
- Safety delay reduced to 1 second for responsive UX — v1.0
- Draft sessions support multiple directory selection — v1.0
- Shared slash commands with descriptions and aggregation toggle — v1.0

### Active

- [ ] Gemini CLI as an alternative session backend (same launch/manage pattern as Claude Code)

### Out of Scope

- Mobile app — desktop-first tool, no mobile use case
- Additional AI providers beyond Gemini CLI — one expansion at a time
- Rewriting the daemon in a different language — Go is working fine
- Cloud-hosted sessions — CodeLayer is a local tool
- Offline mode — local-first architecture already handles this

## Context

Shipped v1.0 with 2,645 lines of code across Go and TypeScript/React.
Tech stack: Tauri + React frontend, Go daemon (hld), TypeScript CLI (hlyr).
Initial development showed strong velocity — 7 plans across 4 phases in ~3 hours.
Codebase map at `.planning/codebase/` with full architecture documentation.

## Constraints

- **Tech stack**: Must work within existing Tauri + React + Go architecture — no framework changes
- **Backend compatibility**: Daemon API changes must not break existing hlyr CLI integration
- **Local-first**: All features must work without cloud connectivity (except optional HumanLayer Cloud API)

## Key Decisions

| Decision | Rationale | Outcome |
|----------|-----------|---------|
| Bug fixes before features | Stabilize existing UX before adding new capabilities | Good — smooth foundation for feature work |
| Gemini CLI same pattern as Claude Code | Consistent session management, simpler codebase | — Pending (next milestone) |
| Shared commands over per-directory | Users want commands available everywhere, not just per-project | Good — aggregation mode with toggle |
| Soft delete with deleted_at timestamp | Enables undo/restore and future TTL cleanup | Good — clean reversible deletion |
| Pessimistic delete with 1 silent retry | Prevents premature UI removal on transient failures | Good — reliable UX |
| 5-second undo window for delete | Balances urgency with recovery opportunity | Good — users can undo or let expire |
| Per-session localStorage scoping | Independent state per session, no cross-contamination | Good — established reusable pattern |
| 1-second safety delay | Balances speed with accidental keystroke protection | Good — responsive UX |
| 60-second command cache TTL | Balances freshness with filesystem I/O performance | Good — no noticeable staleness |
| Global commands override local | Preserves user's global preferences | Good — predictable behavior |
| Toast position bottom-left | User preference during verification | Good |
| SDK client over raw fetch | API consistency and type safety | Good — cleaner code |

---
*Last updated: 2026-02-07 after v1.0 milestone*
