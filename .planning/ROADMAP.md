# Roadmap: CodeLayer Improvement Milestone

## Overview

This milestone stabilizes CodeLayer's existing features through targeted bug fixes and UX consistency improvements. The journey moves from critical reliability fixes (session deletion, UI state persistence) to user experience enhancements (multi-directory selection, command discoverability), ensuring the brainstorming loop works smoothly and predictably for solo developers using Claude Code.

## Phases

**Phase Numbering:**
- Integer phases (1, 2, 3): Planned milestone work
- Decimal phases (2.1, 2.2): Urgent insertions (marked with INSERTED)

Decimal phases appear between their surrounding integers in numeric order.

- [x] **Phase 1: Session Deletion Reliability** - Sessions can be deleted without silent failures
- [x] **Phase 2: UI State & Timing Polish** - UI remembers preferences and responds at natural speeds
- [x] **Phase 3: Multi-Directory Draft Sessions** - Draft session creation supports multiple directories
- [x] **Phase 4: Shared Command Discovery** - Slash commands are visible and discoverable

## Phase Details

### Phase 1: Session Deletion Reliability
**Goal**: Users can reliably delete chat sessions without silent failures
**Depends on**: Nothing (first phase)
**Requirements**: BUG-01
**Success Criteria** (what must be TRUE):
  1. User clicks delete on a session and it disappears from the UI immediately
  2. Deleted session no longer appears in database after page refresh
  3. If deletion fails, user sees error message explaining the failure
  4. Bulk delete operations complete successfully or show specific failures per session
**Plans**: 3 plans

Plans:
- [x] 01-01-PLAN.md — Backend soft delete + restore API (Wave 1)
- [x] 01-02-PLAN.md — Frontend single delete refactor + undo toast (Wave 2)
- [x] 01-03-PLAN.md — Context menu + bulk delete + verification (Wave 3)

### Phase 2: UI State & Timing Polish
**Goal**: UI maintains user preferences and responds at natural human speeds
**Depends on**: Phase 1
**Requirements**: BUG-02, BUG-03
**Success Criteria** (what must be TRUE):
  1. User collapses a chat group and it stays collapsed after refreshing the page
  2. User expands a chat group and it stays expanded after navigating away and back
  3. User presses a potentially dangerous key and has 1 second (not 3) to cancel
  4. Group collapse/expand state persists across application restarts
**Plans**: 1 plan

Plans:
- [x] 02-01-PLAN.md — Persist task group state + reduce safety delay (Wave 1)

### Phase 3: Multi-Directory Draft Sessions
**Goal**: Draft session creation supports the same multi-directory selection as existing chats
**Depends on**: Phase 2
**Requirements**: UX-01
**Success Criteria** (what must be TRUE):
  1. User can select multiple directories when creating a draft session
  2. Selected directories appear in the draft session form
  3. Draft sessions with multiple directories work identically to existing multi-dir sessions
  4. Directory selection UI matches existing chat behavior
**Plans**: 1 plan

Plans:
- [x] 03-01-PLAN.md — Integrate MultiDirectoryInput into DraftLauncherForm (Wave 1)

### Phase 4: Shared Command Discovery
**Goal**: Users can discover and understand available slash commands
**Depends on**: Phase 3
**Requirements**: UX-02
**Success Criteria** (what must be TRUE):
  1. User sees a list of slash commands available across all directories
  2. Each command shows a brief description of what it does
  3. Commands are not duplicated per directory
  4. User can access command list from any context
**Plans**: 2 plans

Plans:
- [x] 04-01-PLAN.md — Backend aggregation: optional working_dir + multi-directory discovery + caching (Wave 1)
- [x] 04-02-PLAN.md — Frontend: CommandsHelperModal aggregation mode + toggle (Wave 2)

## Progress

**Execution Order:**
Phases execute in numeric order: 1 → 2 → 3 → 4

| Phase | Plans Complete | Status | Completed |
|-------|----------------|--------|-----------|
| 1. Session Deletion Reliability | 3/3 | Complete | 2026-02-07 |
| 2. UI State & Timing Polish | 1/1 | Complete | 2026-02-07 |
| 3. Multi-Directory Draft Sessions | 1/1 | Complete | 2026-02-07 |
| 4. Shared Command Discovery | 2/2 | Complete | 2026-02-07 |
