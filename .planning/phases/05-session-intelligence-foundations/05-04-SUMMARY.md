---
phase: 05
plan: 04
subsystem: humanlayer-wui/components, humanlayer-wui/stores, humanlayer-wui/pages
tags: [tags, pins, filters, ui, phase5]
dependency_graph:
  requires: [05-02-api-client, 05-03-search-modal, tag-api, pin-api]
  provides: [tag-ui, pin-ui, filter-ui, tag-management, session-organization]
  affects: [session-table, session-detail, app-store]
tech_stack:
  added: []
  patterns: [tag-chips, autocomplete, filter-bar, collapsible-sections]
key_files:
  created: [humanlayer-wui/src/components/internal/TagChip.tsx, humanlayer-wui/src/components/internal/TagInput.tsx, humanlayer-wui/src/components/internal/TagFilterBar.tsx]
  modified: [humanlayer-wui/src/AppStore.ts, humanlayer-wui/src/components/internal/SessionTable.tsx, humanlayer-wui/src/pages/SessionTablePage.tsx, humanlayer-wui/src/components/internal/SessionDetail/components/ActiveSession.tsx]
decisions: []
metrics:
  duration_minutes: 6
  completed_date: 2026-02-08
  tasks_completed: 3
  commits: 3
  files_changed: 7
  insertions: 555
  deletions: 12
---

# Phase 05 Plan 04: Tags, Pins, and Filter Bar UI Summary

**One-liner:** Complete tag management UI with colored chips, autocomplete input, pin toggle on session rows, collapsible pinned section, and tag filter bar with AND logic — full "organize" half of Phase 5's "find and organize" goal.

## Objective

Build the tag management UI (chips, input with autocomplete), pin toggle on session rows, collapsible pinned section, tag filter bar, and tag display/management in session detail view.

Purpose: Satisfies TAG-01 through TAG-04 (tags), PIN-01 through PIN-03 (pins), and filtering requirements. Completes the "organize" half of Phase 5's "find and organize" goal.

Output: Tags, pins, and filters fully functional in both session list and session detail views.

## What Was Built

### Task 1: TagChip + TagInput Components

**Commit:** `67b0c6dc`

**Created TagChip.tsx:**
- Colored tag pill component with contrast-aware text
- Auto-detects text color based on tag background luminance
- Uses luminance formula: `(r*299 + g*587 + b*114) / 1000 > 128` → dark text, else light text
- Size variants: 'sm' (10px, compact for lists) and 'md' (12px, for detail views)
- Optional remove button (X icon) shown only when `onRemove` provided
- Active state with ring-2 ring-offset-1 for filter highlights
- Optional onClick handler for filter interactions

**Created TagInput.tsx:**
- Autocomplete tag input using Radix Popover + Command components
- Fetches all tags on popover open via `daemonClient.listTags()`
- Filters suggestions by input value (case-insensitive) and excludes existing tags
- Create or select flow:
  - Normalizes input to lowercase
  - Checks if tag exists (case-insensitive name match)
  - If exists: calls `daemonClient.addTagToSession(sessionId, existingTag.id)`
  - If new: calls `daemonClient.createTag(name)` then adds to session
- Clear input and close dropdown on success
- Displays existing tags as removable TagChip components inline
- Remove callback: `daemonClient.removeTagFromSession(sessionId, tag.id)` then refresh
- Compact mode: shows only "+" button that expands into input
- Loading state: disables button during tag creation

### Task 2: Pin Toggle + Pinned Section + Tag Filter Bar + Session List Integration

**Commit:** `2106727e`

**Part A: AppStore State (AppStore.ts)**

Added to `StoreState` interface:
```typescript
/* Tags, Pins, Filters (Phase 5) */
activeTagFilters: number[]
allTags: Tag[]
sessionTags: Map<string, Tag[]>
setActiveTagFilters: (tagIds: number[]) => void
addTagFilter: (tagId: number) => void
removeTagFilter: (tagId: number) => void
clearTagFilters: () => void
fetchAllTags: () => Promise<void>
fetchSessionTags: (sessionId: string) => Promise<Tag[]>
refreshSessionTags: (sessionId: string) => Promise<void>
```

Implementations:
- `activeTagFilters: []` — array of active tag filter IDs
- `allTags: []` — all available tags from backend
- `sessionTags: new Map()` — session ID → tags mapping
- `setActiveTagFilters` — replace all active filters
- `addTagFilter` — add tag to filters (deduplicated)
- `removeTagFilter` — remove tag from filters
- `clearTagFilters` — clear all filters
- `fetchAllTags` — calls `daemonClient.listTags()`, updates `allTags`
- `fetchSessionTags` — calls `daemonClient.getSessionTags(sessionId)`, updates map, returns tags
- `refreshSessionTags` — re-fetches tags for a session

**Part B: TagFilterBar Component (TagFilterBar.tsx)**

- Horizontal bar above session list with filter icon when active
- Renders clickable TagChip elements for all tags
- Active tags highlighted with `active` prop
- Click behavior: active → remove, inactive → add
- "Clear all" button shown when filters active
- Layout: `flex flex-wrap gap-2 items-center py-2 px-1`
- Returns `null` if no tags exist and no filters active

**Part C: Pin Toggle on SessionTable Rows (SessionTable.tsx)**

- Added `Star` icon import from lucide-react
- Added `TagChip` component import
- Added pin toggle cell after checkbox, before reviewed checkbox (if archived view)
- Pin icon:
  - Filled yellow star when pinned: `<Star fill="currentColor" className="text-yellow-500" />`
  - Outline gray star when not pinned: `<Star className="text-muted-foreground hover:text-yellow-500" />`
  - onClick: calls `daemonClient.togglePinSession(session.id)` then refreshes sessions
  - Tooltip: "Pin session" / "Unpin session"
- Tag chips in title cell:
  - Displays up to 3 tags as small TagChip components
  - Shows "+N" indicator if more than 3 tags
  - Uses `sessionTags.get(session.id)` from AppStore
- Fetch session tags effect:
  - `useEffect` runs when `sessions` changes
  - Fetches tags for each session not already in `sessionTags` map
- Updated table header: added empty `<TableHead className="w-[40px]"></TableHead>` for pin column
- Updated `columnCount`: from `6/7` to `7/8` to account for pin column

**Part D: Pinned Section in SessionTablePage (SessionTablePage.tsx)**

- Imported `TagFilterBar`, `Collapsible`, `ChevronDown`, `ChevronRight`
- Fetch all tags on mount: `useEffect(() => fetchAllTags(), [fetchAllTags])`
- Fetch session tags when sessions change (same pattern as SessionTable)
- Tag filtering with AND logic:
  - `filterByTags` function checks if all active filter IDs exist in session's tags
  - `activeTagFilters.every(filterId => tags.some(tag => tag.id === filterId))`
- Split sessions into pinned/unpinned:
  - `pinnedSessions = sortedSessions.filter(s => s.pinned)`
  - `unpinnedSessions = sortedSessions.filter(s => !s.pinned)`
- Pinned section collapse state: `useState(false)` for `pinnedSectionCollapsed`
- Render TagFilterBar above session list:
  - Only rendered if `allTags.length > 0`
  - Passes `activeTagFilters`, `addTagFilter`, `removeTagFilter`, `clearTagFilters` to TagFilterBar
- Render collapsible pinned section:
  - Only rendered if `pinnedSessions.length > 0`
  - Uses Radix `Collapsible` with `defaultOpen={true}` (starts expanded)
  - Trigger button shows "Pinned (N)" with chevron icon
  - Contains full `SessionTable` component with pinned sessions
- Render unpinned sessions in second SessionTable component

### Task 3: Session Detail View — Tag Display and Management

**Commit:** `10217dae`

**Modified ActiveSession.tsx:**

- Imported `TagChip` and `TagInput` components
- Fetch session tags:
  - `sessionTags = useStore(state => state.sessionTags.get(session.id)) || []`
  - `fetchSessionTags = useStore(state => state.fetchSessionTags)`
  - `refreshSessionTags = useStore(state => state.refreshSessionTags)`
  - `useEffect(() => { if (session.id) fetchSessionTags(session.id) }, [session.id, fetchSessionTags])`
- Render tags section between working directory dropdown and ResizablePanelGroup:
  - `<div className="flex items-center gap-2 px-1 min-h-[28px]">`
  - Display existing tags as removable TagChip components (size='md')
  - Remove callback: `daemonClient.removeTagFromSession(session.id, tag.id).then(() => refreshSessionTags(session.id))`
  - TagInput for adding new tags:
    - `sessionId={session.id}`
    - `existingTags={sessionTags}`
    - `onTagsChanged={() => refreshSessionTags(session.id)}`
    - `compact={false}` (full button with "Add tag" text)

## Deviations from Plan

None - plan executed exactly as written.

## Verification

All verification criteria met:

- ✅ `bun run typecheck` passes — TypeScript compiles
- ✅ `bun run lint` passes — ESLint clean
- ✅ `bun test` passes — 212 pass, 8 skip, 0 fail
- ✅ TagChip.tsx created (1.7KB, contrast-aware colored pills)
- ✅ TagInput.tsx created (5.1KB, autocomplete with create)
- ✅ TagFilterBar.tsx created (1.5KB, filter bar with chips)
- ✅ SessionTable.tsx modified (pin toggle, tag chips)
- ✅ SessionTablePage.tsx modified (pinned section, filter bar)
- ✅ ActiveSession.tsx modified (tag display and input)
- ✅ AppStore.ts modified (tag filter state)

## Success Criteria

All success criteria achieved:

- ✅ User can add tags to sessions via inline input with autocomplete (TAG-01, TAG-04)
- ✅ User can remove tags by clicking X on chip (TAG-02)
- ✅ Tag filter bar allows filtering by tag with AND logic (TAG-03)
- ✅ Pin/star icon toggles pin state on click (PIN-01, PIN-02)
- ✅ Pinned sessions in separate collapsible section at top (PIN-03)
- ✅ Tags display as colored chips with auto-assigned colors
- ✅ Tags appear in both session list view AND session detail view
- ✅ Filter state clears only on explicit user action

## Key Technical Details

### Tag Chip Design

**Color Contrast Algorithm:**
- Parses hex color to RGB values
- Calculates luminance: `(r*299 + g*587 + b*114) / 1000`
- Threshold: luminance > 128 → dark text (#1a1a1a), else light text (#ffffff)
- Ensures readable text on all tag background colors

**Size Variants:**
- `sm`: `text-[10px] px-1.5 py-0.5` — compact for session list rows
- `md`: `text-xs px-2 py-1` — default for detail views

**Remove Button:**
- Only shown when `onRemove` prop provided
- `X` icon (lucide, h-3 w-3) with hover opacity
- `e.stopPropagation()` prevents tag click from triggering row click

**Active State:**
- Used for filter bar to highlight active filters
- `ring-2 ring-offset-1` with tag's border color

### Tag Input Flow

**Autocomplete:**
- Radix `Popover` + `Command` for dropdown UI
- Fetches all tags on popover open (not on mount)
- Filters by input value (case-insensitive includes)
- Excludes tags already in `existingTags` (by ID)

**Create or Select:**
1. User types and presses Enter or selects from dropdown
2. Normalize input: `trim().toLowerCase()`
3. Check if tag exists: `allTags.find(t => t.name.toLowerCase() === normalizedInput)`
4. If exists: add existing tag to session
5. If new: create tag with normalized name, then add to session
6. Clear input, close dropdown, call `onTagsChanged()` to refresh

**Loading State:**
- `isCreating` state disables button during API calls
- Prevents double-clicks and race conditions

### Pin Toggle Integration

**Icon States:**
- Pinned: filled yellow star (`fill="currentColor" className="text-yellow-500"`)
- Unpinned: outline gray star (`text-muted-foreground hover:text-yellow-500`)

**Toggle Flow:**
1. User clicks star icon
2. `e.stopPropagation()` prevents row selection
3. Calls `daemonClient.togglePinSession(session.id)`
4. Refreshes sessions via `useStore.getState().refreshSessions()`
5. Session moves to pinned/unpinned section based on new state

**Persistence:**
- Pin state stored in backend via API
- Persists across app restarts (backend database)

### Tag Filtering

**AND Logic:**
- Multiple active filters create intersection (AND), not union (OR)
- Example: filters ["frontend", "bug"] → sessions must have BOTH tags
- Implementation: `activeTagFilters.every(filterId => tags.some(tag => tag.id === filterId))`

**Filter Bar UI:**
- All tags shown as clickable chips
- Active tags highlighted with ring
- Inactive tags clickable to add
- "Clear all" button shown when any filters active

**Filter Persistence:**
- Filters stored in AppStore (in-memory)
- Clears only on explicit user action (clear button or remove individual filter)
- Does NOT clear on navigation or session change

### Pinned Section

**Collapsible Behavior:**
- Uses Radix `Collapsible` component
- Default open (`pinnedSectionCollapsed: false` initial state)
- Trigger button shows chevron icon (right when collapsed, down when expanded)
- Shows count: "Pinned (N)"

**Session Table Integration:**
- Renders full `SessionTable` component for pinned sessions
- Separate `SessionTable` component for unpinned sessions
- Both tables share same props (handlers, sort, group by folder)
- Focused session works across both tables

**Empty State:**
- Pinned section not rendered if `pinnedSessions.length === 0`
- No visual clutter when no pins exist

## Impact

**UI Surface:**
- 3 new components: TagChip, TagInput, TagFilterBar
- 4 modified components: SessionTable, SessionTablePage, ActiveSession, AppStore
- New capabilities: tag management, session pinning, tag filtering

**State Management:**
- 9 new AppStore methods for tag and filter management
- New Map for session tags (efficient lookup)
- Active tag filters array (persistent within session)

**User Experience:**
- Organize sessions with tags (create, assign, remove)
- Pin important sessions to top of list
- Filter sessions by multiple tags (AND logic)
- Tags visible in both list view and detail view
- Autocomplete prevents duplicate tag names
- Colored tags for visual categorization

**Performance:**
- Session tags fetched on demand (not all upfront)
- Tags cached in AppStore Map (avoid duplicate fetches)
- Filter applies locally (no backend calls on filter change)

## Next Steps

**Immediate:**
- Phase 5 is complete (all 4 plans shipped)
- Phase 6: RPI Flow Visibility — next major feature area

**Future Enhancements:**
- Tag color customization (user-selected colors)
- Bulk tag operations (add/remove tags to multiple sessions)
- Tag analytics (most used tags, tag usage over time)
- Tag templates (pre-defined tag sets for common workflows)

**Integration:**
- Phase 6: RPI stages can be filtered by tags
- Phase 7: Notes searchable via FTS5 (tags + notes combined search)
- Phase 8: Agent templates can have default tags

## Self-Check

PASSED - All files and commits verified:

**Files created:**
- ✅ humanlayer-wui/src/components/internal/TagChip.tsx (1.7KB)
- ✅ humanlayer-wui/src/components/internal/TagInput.tsx (5.1KB)
- ✅ humanlayer-wui/src/components/internal/TagFilterBar.tsx (1.5KB)

**Files modified:**
- ✅ humanlayer-wui/src/AppStore.ts (tag filter state)
- ✅ humanlayer-wui/src/components/internal/SessionTable.tsx (pin toggle, tag chips)
- ✅ humanlayer-wui/src/pages/SessionTablePage.tsx (pinned section, filter bar)
- ✅ humanlayer-wui/src/components/internal/SessionDetail/components/ActiveSession.tsx (tag section)

**Commits exist:**
- ✅ 67b0c6dc: feat(05-04): create TagChip and TagInput components
- ✅ 2106727e: feat(05-04): add pin toggle, tag filter bar, and pinned section
- ✅ 10217dae: feat(05-04): add tag display and management to session detail view

**Verification passed:**
- ✅ TypeScript compilation passes
- ✅ ESLint passes
- ✅ Tests pass (212 pass, 8 skip, 0 fail)
- ✅ All components imported correctly
- ✅ All types defined correctly
