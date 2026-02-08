# Feature Landscape: CodeLayer v2.0

**Domain:** AI coding session management and mental alignment tool
**Researched:** 2026-02-07

## Table Stakes

Features users expect from AI coding session managers. Missing these = product feels incomplete.

| Feature | Why Expected | Complexity | Notes | v2.0 Status |
|---------|--------------|------------|-------|-------------|
| **Session creation & management** | Core value prop | Low | Create, monitor, complete sessions | Existing (v1.0) |
| **Conversation history** | Must see what AI said/did | Low | Messages, tool calls, results | Existing (v1.0) |
| **Multiple concurrent sessions** | Users work on multiple tasks | Medium | Separate working directories | Existing (v1.0) |
| **Session search** | Find past work quickly | Medium | Full-text search across sessions | NEW (v2.0) |
| **Session organization** | Manage many sessions | Medium | Folders, tags, filters | Partial - adding tags, pins (v2.0) |
| **Approval workflow** | Human-in-the-loop control | Medium | Approve/deny tool execution | Existing (v1.0) |
| **Error recovery** | Sessions fail sometimes | Medium | Restart, continue, restore | Existing (v1.0) |
| **Context awareness** | Know what files AI sees | Low | Show working directory, files | Existing (v1.0) |

## Differentiators

Features that set CodeLayer apart from competitors. Not expected, but highly valued.

| Feature | Value Proposition | Complexity | Notes | v2.0 Status |
|---------|-------------------|------------|-------|-------------|
| **RPI flow tracking** | Mental alignment: see research → plan → implement stages | Medium | Unique to CodeLayer, prevents "black box" AI | NEW (v2.0) |
| **Context compaction** | Continue work without context limit pain | High | Create new session with summary, rare feature | NEW (v2.0) |
| **Multi-provider support** | Not locked to one AI vendor | Medium | Claude Code + Gemini CLI (+ more later) | NEW (v2.0 - Gemini) |
| **Session notes & annotations** | Document decisions, why code changed | Low | Markdown notes per session | NEW (v2.0) |
| **Progress visualization** | See how much is done at a glance | Medium | Hover card shows completed/total tasks | NEW (v2.0) |
| **Local-first architecture** | No cloud lock-in, works offline | N/A | SQLite, all data on user's machine | Existing |
| **Keyboard-first UI** | Power users stay in flow | Medium | Vim-style navigation, minimal mouse | Existing (v1.0) |
| **Native desktop app** | Fast, integrated, no browser | N/A | Tauri, not Electron | Existing |

## Anti-Features

Features to explicitly NOT build. Avoid scope creep.

| Anti-Feature | Why Avoid | What to Do Instead |
|--------------|-----------|-------------------|
| **Cloud-hosted sessions** | CodeLayer is local-first tool, adds complexity | Document how to sync DB with Dropbox/iCloud |
| **AI model fine-tuning** | Not our expertise, providers handle this | Use provider's models as-is |
| **Code review features** | Overlaps with GitHub/GitLab, different domain | Let users use existing code review tools |
| **Team collaboration** | Adds complexity, different product | Single-user focus, users share via Git |
| **Built-in Git GUI** | Reinventing wheel, Git tools exist | Show git status, link to external tools |
| **Custom AI prompts library** | Maintenance burden, users have own | Support `.claudecode/` config, let users manage |
| **Session recording/playback** | Storage cost, complexity | Show conversation history, that's enough |
| **Mobile app** | No use case for AI coding on phone | Desktop-only, no mobile plans |

## Feature Dependencies

```
Gemini CLI support
  └── Provider abstraction (backend)
  └── Provider selector (frontend)

Session search
  └── FTS5 database table
  └── Search RPC method
  └── Command palette UI

Session tags
  └── Tags column in DB
  └── Tag editor component
  └── FTS5 re-indexing

Session pins
  └── Pinned column in DB
  └── Pin icon in session list
  └── Sort by pinned

Session notes
  └── Notes column in DB
  └── Notes dialog component
  └── FTS5 re-indexing

Context compaction
  └── Summarization RPC method
  └── AI provider call
  └── Parent session linking (existing)
  └── Compact button UI

RPI flow tracking
  └── rpi_stage column in DB
  └── Stage detection logic
  └── Stage indicator components
  └── Manual stage control

Enhanced hover
  └── Computed fields in GetSession RPC
  └── Progress calculation
  └── Hover card component

Directory picker
  └── Tauri dialog plugin (existing)
  └── Directory picker component
```

## MVP Recommendation

For v2.0, prioritize in this order:

### Must Have (Phase 1-2)
1. **Session search** - High user value, low risk, uses proven FTS5
2. **Session tags** - Enables organization, prerequisite for search UX
3. **Session pins** - Quick wins, simple feature, high satisfaction

### Should Have (Phase 3-4)
4. **RPI flow tracking** - Core differentiator, aligns with product vision
5. **Enhanced hover cards** - Improves discoverability, low cost
6. **Directory picker** - UX polish, already have plugin

### Could Have (Phase 5+)
7. **Session notes** - Nice to have, but users can use external notes
8. **Context compaction** - High value but complex, needs testing
9. **Gemini CLI support** - Expansion feature, can come later if needed

**Rationale:**
- Search + tags + pins = session intelligence baseline (table stakes)
- RPI flow = core differentiator (unique value)
- Hover + directory picker = UX polish (low effort, high impact)
- Notes = deferred (users can work around)
- Compaction = deferred (complex, needs validation)
- Gemini = deferred (nice-to-have, not blocking)

**Alternative prioritization** (if time-constrained):

Ship **only** Phase 1-2 (search + tags + pins) as "v2.0 Session Intelligence", defer RPI flow and Gemini CLI to v2.1.

## Feature Interactions

### Positive Synergies

- **Search + Tags**: Search results filterable by tag
- **Tags + RPI Stage**: Auto-tag sessions based on stage (e.g., "research-complete")
- **Compaction + Parent Link**: View session genealogy (this session → parent → grandparent)
- **Hover + Progress**: Hover shows not just title but how far along
- **Notes + Search**: Notes indexed in FTS5, discoverable via search

### Potential Conflicts

- **Pin + Archive**: What happens if user pins then archives? (Recommendation: Pinned persists, shows in pinned view even if archived)
- **Gemini + RPI Stage Detection**: Gemini might not use same stage markers as Claude. (Mitigation: Generic detection + manual override)
- **Compaction + Active Session**: Can't compact active session. (Mitigation: Disable compact button if status='running')
- **Multi-provider + Model Selection**: Each provider has different models. (Mitigation: Provider-specific model dropdowns)

## Competitive Landscape

### Similar Tools

| Tool | Strengths | Weaknesses | CodeLayer Advantage |
|------|-----------|------------|---------------------|
| **Cursor** | Popular, VS Code integration | Cloud-only, no RPI flow | Local-first, RPI stages |
| **Aider** | CLI-first, Git integration | No GUI, harder to review | Desktop UI, session organization |
| **Devin** | Autonomous, handles entire tasks | Expensive, cloud-only | Local, human-in-loop |
| **GitHub Copilot Workspace** | GitHub integration | Cloud-only, GitHub lock-in | Multi-provider, local |

### Unique Positioning

**CodeLayer's niche:** Local-first desktop tool for humans who want mental alignment with AI work, not just code output.

**Differentiators competitors lack:**
- RPI flow tracking (Research → Plan → Implement visibility)
- Context compaction (intelligent session continuation)
- Multi-provider support (not locked to one vendor)
- Full keyboard navigation (Vim-style session management)

## User Personas

### Primary: "The Reviewer"

**Needs:**
- See what AI is doing before code ships
- Search past sessions for reference
- Organize sessions by project/feature
- Continue work without losing context

**v2.0 features they'll love:**
- RPI flow tracking (review plans before implementation)
- Session search (find "how did I solve X?")
- Tags & pins (organize by feature, priority)
- Context compaction (resume yesterday's work)

### Secondary: "The Experimenter"

**Needs:**
- Try multiple AI backends (Claude vs Gemini)
- Quick session switching
- Keep failed experiments for reference
- Minimal friction, fast iteration

**v2.0 features they'll love:**
- Gemini CLI support (try Google's models)
- Session pins (mark good experiments)
- Enhanced hover (see progress without opening)
- Directory picker (fast project switching)

### Tertiary: "The Documenter"

**Needs:**
- Record why code changed
- Annotate decisions
- Share context with team
- Create audit trail

**v2.0 features they'll love:**
- Session notes (document rationale)
- RPI stages (show decision process)
- Search across notes (find decision context)
- Export sessions (via SQLite query, not explicit feature)

## Success Metrics

### Adoption Metrics

| Metric | Target | Measurement |
|--------|--------|-------------|
| Search usage | 70% of users search within first week | Track search RPC calls |
| Tag usage | 50% of sessions tagged within 2 weeks | Count sessions with tags |
| Pin usage | 30% of users pin ≥1 session | Count users with pinned sessions |
| Gemini adoption | 20% of users try Gemini CLI | Count sessions with provider='gemini-cli' |

### Engagement Metrics

| Metric | Target | Measurement |
|--------|--------|-------------|
| Session organization time | Reduce from 5min/day to 2min/day | User surveys |
| Session discovery speed | Find past work in <30s | Time from search open to session open |
| RPI stage awareness | 80% of users understand current stage | User surveys |

### Satisfaction Metrics

| Metric | Target | Measurement |
|--------|--------|-------------|
| Feature satisfaction | 4.5+/5 for search, tags, RPI | Post-release survey |
| Mental alignment | 85% feel "in control" of AI work | User interviews |

## Future Considerations (Out of Scope for v2.0)

**Potential v2.1+ features:**

- **Session templates**: Start new sessions from saved configs
- **Slash command discovery**: Search MCP tools across sessions
- **AI model comparison**: Run same prompt on Claude vs Gemini, compare results
- **Session analytics**: Show token usage trends, cost over time
- **Export session as markdown**: Share read-only version
- **Session diff**: Compare two sessions to see what changed
- **Parent session tree view**: Genealogy visualization

**Not prioritizing because:**
- v2.0 already feature-rich
- Need validation on current features first
- Can add later without architectural changes

## Sources

### Primary (HIGH confidence)

- **Product requirements:** `.planning/PROJECT.md` - v2.0 feature list
- **Current features:** Codebase analysis - existing session management capabilities
- **User research:** Dex Horthy's RPI flow concept (mental alignment rationale)

### Secondary (MEDIUM confidence)

- Competitor analysis: Cursor, Aider, Devin feature sets (public information)
- User persona inference: Based on tool design (reviewers, experimenters, documenters)

### Tertiary (LOW confidence)

- Success metrics: Industry benchmarks for similar tools (not CodeLayer-specific)
- Future features: Logical extensions of v2.0 architecture (not validated)

## Metadata

**Confidence:** HIGH for existing features, MEDIUM for new v2.0 features (architecture validated, UX not yet tested)
**Research date:** 2026-02-07
**Valid until:** 60 days (feature landscape stable, competitor changes possible)
