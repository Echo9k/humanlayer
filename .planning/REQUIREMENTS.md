# Requirements: CodeLayer Improvement Milestone

**Defined:** 2026-02-07
**Core Value:** The brainstorming loop — users can iterate on ideas with AI across multiple rounds until the concept is polished and ready to implement.

## v1 Requirements

### Bug Fixes

- [ ] **BUG-01**: Delete chat reliably removes the session from both UI and database (no silent failures)
- [ ] **BUG-02**: Grouped chats retain their collapsed/expanded state across interactions and page navigations
- [ ] **BUG-03**: Safety delay for accidental keystroke protection reduced from 3 seconds to 1 second

### UX Improvements

- [ ] **UX-01**: Draft session form supports multiple directory selection, matching the behavior already available for existing chats
- [ ] **UX-02**: Slash commands are shared across all directories with a brief description for each command

## v2 Requirements

### Platform Expansion

- **PLAT-01**: Gemini CLI as an alternative session backend using the same launch/manage pattern as Claude Code

## Out of Scope

| Feature | Reason |
|---------|--------|
| Mobile app | Desktop-first tool, no mobile use case |
| Additional AI providers beyond Gemini CLI | One expansion at a time |
| Daemon rewrite | Go is working fine |
| Cloud-hosted sessions | CodeLayer is a local tool |

## Traceability

| Requirement | Phase | Status |
|-------------|-------|--------|
| BUG-01 | Phase 1 | Pending |
| BUG-02 | Phase 2 | Pending |
| BUG-03 | Phase 2 | Pending |
| UX-01 | Phase 3 | Pending |
| UX-02 | Phase 4 | Pending |

**Coverage:**
- v1 requirements: 5 total
- Mapped to phases: 5
- Unmapped: 0

---
*Requirements defined: 2026-02-07*
*Last updated: 2026-02-07 after roadmap creation*
