# Phase 5: Session Intelligence Foundations - Context

**Gathered:** 2026-02-07
**Status:** Ready for planning

<domain>
## Phase Boundary

Users can find and organize any session instantly via full-text search, tags, and pins. This phase adds search (Cmd+K), tagging with autocomplete, and pinning to the session list. Session notes, RPI stages, and metadata views are separate phases.

</domain>

<decisions>
## Implementation Decisions

### Search experience
- Cmd+K triggers a spotlight-style modal overlay (centered, dims background) — same pattern as VS Code, Linear, Raycast
- FTS5 indexes all fields: session name, conversation content, tags, notes
- Results show matched context with keyword highlighting
- Recent searches shown when modal opens with empty query
- Clicking a result navigates to that session
- Escape or click-outside dismisses modal
- Target: results in <1 second per success criteria

### Tagging interaction
- Free-form tag creation with autocomplete from existing tags (no duplicate variations)
- Tags displayed as colored chips/pills — colors auto-assigned from a fixed palette (no color picker)
- Tags appear on session cards in the list view and in session detail view
- Inline tag input on session cards for quick tagging

### Pinning behavior
- Pin/star icon on each session row, click to toggle
- Pinned sessions displayed in a separate collapsible "Pinned" section at top of session list
- No pin limit
- Pin state persists across app restarts

### Filtering & list integration
- Tag filters shown as a horizontal bar above the session list (not sidebar)
- Hard filter: only matching sessions shown when filter is active
- Active filters displayed as removable chips with a clear-all button
- Search + tag filter combine with AND logic
- Filter state clears on explicit user action only (not on navigation)

### Claude's Discretion
- Exact color palette for tags (number of colors, hues)
- Search ranking algorithm (recency vs relevance weighting)
- Loading/skeleton states during search
- Keyboard navigation within search results (arrow keys, enter to select)
- Empty state copy and illustration for "no results"
- Animation/transition details for modal and filter interactions
- Tag chip sizing and spacing

</decisions>

<specifics>
## Specific Ideas

- Search modal should feel like Linear's Cmd+K — fast, keyboard-driven, no unnecessary chrome
- Pinned section should feel intentional (like bookmarks), not just "sorted higher"
- Colored tags for visual scanning power — think GitHub labels

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope

</deferred>

---

*Phase: 05-session-intelligence-foundations*
*Context gathered: 2026-02-07*
