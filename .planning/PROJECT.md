# CodeLayer

## What This Is

CodeLayer is an agentic coding tool that manages AI coding sessions through a desktop UI. It supports Claude Code (and soon Gemini CLI) with a focus on keeping humans mentally aligned with what AI is building. The core flow is Research → Plan → Implement (RPI) — users review research and plans before code ships, maintaining understanding of how and why the codebase changes.

## Core Value

Mental alignment — humans stay in control by reviewing research, plans, and implementation steps before AI ships code. The brainstorming loop and RPI flow both serve this: keeping the human's mental model in sync with the AI's work.

## Current Milestone: v2.0 RPI & Beyond

**Goal:** Transform CodeLayer from a session manager into an alignment tool — add Gemini CLI support, intelligent session management (search, tags, pins, notes), RPI flow with context compaction, and UX polish that makes reviewing AI work effortless.

**Target features:**
- Gemini CLI as alternative session backend
- Session search, tags/labels, pinning, and notes
- Richer session hover (objective + progress)
- Context compaction button (creates new session with summary)
- RPI flow support (Research → Plan → Implement cycle)
- Mental alignment review UX (see prompts, plans, build logs)
- Draft directories collapsed by default
- Directory picker (filesystem browse button)
- Keyboard shortcuts click-to-action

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

- [ ] Gemini CLI as alternative session backend
- [ ] Session search across all sessions
- [ ] Session tags/labels for categorization
- [ ] Session pinning (favorites to top)
- [ ] Session notes/annotations
- [ ] Richer session hover (objective + progress)
- [ ] Context compaction button (new session with summary)
- [ ] RPI flow support (Research → Plan → Implement)
- [ ] Mental alignment review UX (plans, prompts, build logs)
- [ ] Draft directories collapsed by default
- [ ] Directory picker button (filesystem browse)
- [ ] Keyboard shortcuts click-to-action

### Out of Scope

- Mobile app — desktop-first tool, no mobile use case
- Additional AI providers beyond Gemini CLI — one expansion at a time
- Rewriting the daemon in a different language — Go is working fine
- Cloud-hosted sessions — CodeLayer is a local tool

## Context

Shipped v1.0 with 2,645 lines of code across Go and TypeScript/React.
Tech stack: Tauri + React frontend, Go daemon (hld), TypeScript CLI (hlyr).
Initial development showed strong velocity — 7 plans across 4 phases in ~3 hours.
Codebase map at `.planning/codebase/` with full architecture documentation.
v2.0 vision: CodeLayer evolves from session manager to alignment tool. Inspired by Dex Horthy's RPI flow — "frequent intentional compaction" keeps context windows small (~40% capacity) and humans mentally aligned with AI work. The most important function is ensuring reviewers understand *how* and *why* the codebase is changing, not just *what* changed.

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
*Last updated: 2026-02-07 after v2.0 milestone started*
