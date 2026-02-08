# Requirements: CodeLayer v2.0

**Defined:** 2026-02-07
**Core Value:** Mental alignment — humans stay in control by reviewing research, plans, and implementation steps before AI ships code.

## v2.0 Requirements

Requirements for v2.0 "RPI & Beyond". Each maps to roadmap phases.

### Session Intelligence

- [ ] **SRCH-01**: User can search sessions by text content (messages, tool names)
- [ ] **SRCH-02**: User sees search results with context snippets highlighting matches
- [ ] **SRCH-03**: User can open a session directly from search results
- [ ] **SRCH-04**: User can trigger search via Cmd+K keyboard shortcut

- [ ] **TAG-01**: User can add tags to a session
- [ ] **TAG-02**: User can remove tags from a session
- [ ] **TAG-03**: User can filter session list by tag
- [ ] **TAG-04**: User sees autocomplete suggestions from existing tags when adding

- [ ] **PIN-01**: User can pin a session to top of session list
- [ ] **PIN-02**: User can unpin a session
- [ ] **PIN-03**: Pinned sessions appear above unpinned sessions in all views

- [ ] **NOTE-01**: User can add markdown notes to a session
- [ ] **NOTE-02**: User can edit existing session notes
- [ ] **NOTE-03**: Session notes are included in search results

### RPI & Alignment

- [ ] **RPI-01**: User can see current RPI stage (Research/Plan/Implement/Review/Complete) per session
- [ ] **RPI-02**: System auto-detects RPI stage from conversation content
- [ ] **RPI-03**: User can manually override RPI stage
- [ ] **RPI-04**: User sees RPI progress stepper visualization in session view
- [ ] **RPI-05**: Session list shows RPI stage indicator

- [ ] **ALIGN-01**: User can view plan/research summary for a session
- [ ] **ALIGN-02**: User can see prompts and reasoning behind AI actions
- [ ] **ALIGN-03**: User can see build log (files changed, tests run)

- [ ] **COMP-01**: User can trigger context compaction from a session
- [ ] **COMP-02**: Compaction creates a new session with AI-generated structured summary
- [ ] **COMP-03**: New session links back to parent session
- [ ] **COMP-04**: User can preview what will be carried to new session before compacting

### Platform Expansion

- [ ] **PROV-01**: User can select AI provider (Claude Code or Gemini CLI) when creating a session
- [ ] **PROV-02**: Gemini CLI sessions launch and manage with same UX as Claude Code
- [ ] **PROV-03**: Session list shows which provider is being used
- [ ] **PROV-04**: Provider availability is checked at startup

### UX Polish

- [ ] **UXP-01**: Draft session additional directories are collapsed by default
- [ ] **UXP-02**: User can browse filesystem to select working directory via native dialog
- [ ] **UXP-03**: User can browse filesystem to add additional directories via native dialog
- [ ] **UXP-04**: Session hover shows objective, progress, and pending approvals
- [ ] **UXP-05**: Keyboard shortcuts panel allows clicking a shortcut to execute it

## Future Requirements

Deferred to v2.1+. Tracked but not in current roadmap.

### Session Intelligence Extensions

- **SRCH-05**: User can use semantic/RAG-based search beyond keyword matching
- **TAG-05**: User can create saved tag-based filters (smart folders)
- **NOTE-04**: User can add inline annotations to specific messages

### Platform Extensions

- **PROV-05**: User can configure provider-specific settings (model, temperature)
- **PROV-06**: Additional providers beyond Gemini CLI (Copilot, Aider, etc.)

### Workflow Extensions

- **COMP-05**: Automatic compaction suggestion when context exceeds threshold
- **RPI-06**: RPI stage templates with suggested prompts per stage

## Out of Scope

Explicitly excluded. Documented to prevent scope creep.

| Feature | Reason |
|---------|--------|
| Cloud-hosted sessions | CodeLayer is local-first, no cloud infrastructure |
| Team collaboration/sharing | Single-user focus, share via Git |
| AI model fine-tuning | Provider responsibility, not ours |
| Code review features | Overlaps with GitHub/GitLab |
| Built-in Git GUI | Git tools exist, don't reinvent |
| Session recording/playback | Conversation history is sufficient |
| Mobile app | No use case for AI coding on phone |
| Custom prompt library | Users manage via .claudecode/ config |
| Provider switching mid-session | Sessions are tied to one provider |

## Traceability

Which phases cover which requirements. Updated during roadmap creation.

| Requirement | Phase | Status |
|-------------|-------|--------|
| SRCH-01 | Phase 5 | Pending |
| SRCH-02 | Phase 5 | Pending |
| SRCH-03 | Phase 5 | Pending |
| SRCH-04 | Phase 5 | Pending |
| TAG-01 | Phase 5 | Pending |
| TAG-02 | Phase 5 | Pending |
| TAG-03 | Phase 5 | Pending |
| TAG-04 | Phase 5 | Pending |
| PIN-01 | Phase 5 | Pending |
| PIN-02 | Phase 5 | Pending |
| PIN-03 | Phase 5 | Pending |
| NOTE-01 | Phase 7 | Pending |
| NOTE-02 | Phase 7 | Pending |
| NOTE-03 | Phase 7 | Pending |
| RPI-01 | Phase 6 | Pending |
| RPI-02 | Phase 6 | Pending |
| RPI-03 | Phase 6 | Pending |
| RPI-04 | Phase 6 | Pending |
| RPI-05 | Phase 6 | Pending |
| ALIGN-01 | Phase 7 | Pending |
| ALIGN-02 | Phase 7 | Pending |
| ALIGN-03 | Phase 7 | Pending |
| COMP-01 | Phase 9 | Pending |
| COMP-02 | Phase 9 | Pending |
| COMP-03 | Phase 9 | Pending |
| COMP-04 | Phase 9 | Pending |
| PROV-01 | Phase 10 | Pending |
| PROV-02 | Phase 10 | Pending |
| PROV-03 | Phase 10 | Pending |
| PROV-04 | Phase 10 | Pending |
| UXP-01 | Phase 8 | Pending |
| UXP-02 | Phase 8 | Pending |
| UXP-03 | Phase 8 | Pending |
| UXP-04 | Phase 7 | Pending |
| UXP-05 | Phase 8 | Pending |

**Coverage:**
- v2.0 requirements: 35 total
- Mapped to phases: 35
- Unmapped: 0
- Coverage: 100%

**Phase Distribution:**
- Phase 5 (Session Intelligence Foundations): 11 requirements
- Phase 6 (RPI Flow Visibility): 5 requirements
- Phase 7 (Session Metadata & Alignment): 7 requirements
- Phase 8 (UX Polish): 4 requirements
- Phase 9 (Context Management): 4 requirements
- Phase 10 (Provider Expansion): 4 requirements

---
*Requirements defined: 2026-02-07*
*Last updated: 2026-02-07 after roadmap creation*
