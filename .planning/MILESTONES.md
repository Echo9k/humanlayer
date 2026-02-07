# Milestones

## v1.0 CodeLayer Improvement (Shipped: 2026-02-07)

**Delivered:** Stabilized CodeLayer's session deletion, UI state persistence, multi-directory draft sessions, and shared command discovery to make the brainstorming loop smooth and predictable.

**Phases completed:** 1-4 (7 plans total)

**Key accomplishments:**

- Reliable session deletion with soft delete, 5-second undo toast, and restore API
- Right-click context menu and bulk delete toolbar with visual dim state
- Task group collapse/expand state persists per-session across refreshes/restarts
- Safety delay reduced from 3s to 1s for more responsive UX
- Draft sessions support multiple directory selection (matching existing chat behavior)
- Slash commands aggregated across all projects with toggle and 60s cache

**Stats:**

- 30 code files modified (2,645 insertions, 408 deletions)
- Go + TypeScript/React
- 4 phases, 7 plans, 14 tasks
- ~3 hours from start to ship

**Git range:** `feat(01-01)` → `docs(04-02)`

**What's next:** Platform expansion — Gemini CLI as alternative session backend

---
