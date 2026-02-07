# Phase 1: Session Deletion Reliability - Context

**Gathered:** 2026-02-07
**Status:** Ready for planning

<domain>
## Phase Boundary

Fix session deletion so it works reliably. Users can delete sessions (single and bulk) with clear feedback, proper error handling, and no silent failures. Currently deletion is a hidden `d-d` keyboard shortcut with no visible UI affordance — this phase adds a discoverable delete button alongside fixing the underlying reliability issues.

</domain>

<decisions>
## Implementation Decisions

### Delete confirmation flow
- Undo toast pattern (not confirm dialog, not immediate delete)
- Toast stays visible for 5 seconds with undo option
- Add delete option to a right-click / long-press context menu on session rows (currently only a hidden `d-d` keyboard shortcut)
- Keep `d-d` keyboard shortcut for power users alongside the new context menu option
- Both entry points (keyboard + context menu) use the same undo toast flow

### Removal behavior
- Wait for backend confirmation before removing from UI (not optimistic)
- While waiting: dim/fade the session row to indicate deletion in progress
- On success: row disappears, undo toast appears
- On failure: row snaps back to normal appearance, error toast shown
- If user is viewing the session being deleted: navigate away to session list or next session

### Error feedback
- Toast notification for errors (consistent with the undo toast pattern)
- Actionable detail in error messages — hint at cause (e.g., "Failed to delete: server unreachable. Check connection.")
- Error toast includes a "Retry" button for quick re-attempt
- 1 automatic silent retry before showing error to user — if first attempt fails, retry once transparently, then show error toast with manual retry if still failing

### Bulk delete interaction
- Selection mode entered via long-press (or right-click) on any session row
- Checkboxes appear on all rows once in selection mode
- Shift+click range selection supported for keyboard users
- Selection toolbar appears with "Select All" and "Delete Selected" actions
- Bulk delete uses the same undo toast pattern as single delete ("Deleted 5 sessions. Undo" for 5 seconds)
- No separate confirm dialog for bulk — consistent behavior regardless of count

### Claude's Discretion
- Exact fade/dim animation timing and easing
- Context menu styling and positioning
- Selection toolbar layout and placement
- Toast notification positioning and animation
- How "navigate away" chooses which session to show next (adjacent session, session list, etc.)

</decisions>

<specifics>
## Specific Ideas

- Current delete is a hidden `d-d` keyboard shortcut — making it discoverable via context menu is a core goal of this phase
- Touch screen users need the context menu path since they can't use keyboard shortcuts
- Long-press to enter selection mode is the mobile-friendly pattern for bulk operations

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope

</deferred>

---

*Phase: 01-session-deletion-reliability*
*Context gathered: 2026-02-07*
