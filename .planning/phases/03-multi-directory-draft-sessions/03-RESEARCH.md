# Phase 3: Multi-Directory Draft Sessions - Research

**Researched:** 2026-02-07
**Domain:** React state management, TypeScript UI components, existing codebase patterns
**Confidence:** HIGH

## Summary

Multi-directory selection is **already fully implemented** for existing chats and the quick launcher. The backend fully supports `additionalDirectories` as an array of strings. Two UI components already exist for managing directories. Phase 3 requires adapting this existing functionality to draft sessions by adding the UI to `DraftLauncherForm.tsx`.

**Primary recommendation:** Integrate `MultiDirectoryInput.tsx` component into `DraftLauncherForm.tsx` following the same localStorage persistence pattern used for other draft fields.

## Standard Stack

### Core Components (Already in Codebase)
| Component | Location | Purpose | Current Usage |
|-----------|----------|---------|---------------|
| MultiDirectoryInput | `/humanlayer-wui/src/components/MultiDirectoryInput.tsx` | Simple badge-based multi-dir input | None (ready to use) |
| AdditionalDirectoriesDropdown | `/humanlayer-wui/src/components/internal/SessionDetail/components/AdditionalDirectoriesDropdown.tsx` | Full-featured popover for active sessions | ActiveSession.tsx (line 928) |
| SearchInput (FuzzySearchInput) | `/humanlayer-wui/src/components/FuzzySearchInput.tsx` | Directory path autocomplete with recent paths | Used by both directory components |

### Supporting Patterns
| Pattern | Where Used | What It Does |
|---------|------------|--------------|
| useLocalStorage hook | DraftLauncherForm.tsx (lines 58-87) | Persist draft form state between sessions |
| daemonClient.launchSession | DraftLauncherForm.tsx (line 249) | Accepts `mcp_config` and implicitly `additional_directories` via SessionConfig |
| daemonClient.updateSession | ActiveSession.tsx (line 320) | Updates session with `additionalDirectories` array |

### Backend Support (Already Complete)
| API Endpoint | Parameter | Type | Verified |
|--------------|-----------|------|----------|
| /api/sessions (POST) | `additional_directories` | `string[]` | OpenAPI spec line ~300 |
| /api/sessions/:id (PATCH) | `additional_directories` | `string[]` | OpenAPI spec line ~350 |
| Database column | `additional_directories` | TEXT (JSON) | sqlite.go line 128 |

## Architecture Patterns

### Recommended Project Structure
```
humanlayer-wui/src/
├── components/
│   ├── MultiDirectoryInput.tsx              # Simple component - USE THIS for drafts
│   └── internal/SessionDetail/components/
│       ├── DraftLauncherForm.tsx            # ADD MultiDirectoryInput here
│       └── AdditionalDirectoriesDropdown.tsx # Complex component for active sessions
```

### Pattern 1: Multi-Directory State Management (Existing)

**What:** Array of directory paths persisted to localStorage and synced to daemon
**When to use:** Draft forms that need to persist multi-directory state
**Example from useSessionLauncher.ts:**
```typescript
// Source: humanlayer-wui/src/hooks/useSessionLauncher.ts lines 114-130
const getSavedAdditionalDirectories = (): string[] => {
  const stored = localStorage.getItem(ADDITIONAL_DIRECTORIES_KEY)
  if (!stored) return []

  try {
    const parsed = JSON.parse(stored)
    // Ensure we have an array of strings
    if (Array.isArray(parsed)) {
      return parsed.filter(item => typeof item === 'string')
    }
    return []
  } catch {
    // If parsing fails, return empty array
    return []
  }
}
```

**Save pattern:**
```typescript
// Source: humanlayer-wui/src/hooks/useSessionLauncher.ts lines 230-240
if (config.additionalDirectories && config.additionalDirectories.length > 0) {
  localStorage.setItem(ADDITIONAL_DIRECTORIES_KEY, JSON.stringify(config.additionalDirectories))
} else if (
  config.additionalDirectories === undefined ||
  config.additionalDirectories === null ||
  (Array.isArray(config.additionalDirectories) && config.additionalDirectories.length === 0)
) {
  // Remove from localStorage when cleared to avoid stale state
  localStorage.removeItem(ADDITIONAL_DIRECTORIES_KEY)
}
```

### Pattern 2: Draft Form Integration (Apply to DraftLauncherForm)

**What:** Lazy draft creation + debounced sync to daemon for all form fields
**When to use:** Any new field added to draft session form
**Example from DraftLauncherForm.tsx:**
```typescript
// Source: DraftLauncherForm.tsx lines 58-61
const [workingDirectory, setWorkingDirectory] = useLocalStorage(
  'draft-working-directory',
  session?.workingDir ?? inheritWorkingDir ?? '',
)
```

**Sync pattern:**
```typescript
// Source: DraftLauncherForm.tsx lines 358-371
useEffect(() => {
  if (sessionId) syncToDaemon()
}, [
  sessionId,
  title,
  workingDirectory,
  // ADD: additionalDirectories here
  // ... other dependencies
])
```

### Pattern 3: Component Choice (MultiDirectoryInput vs AdditionalDirectoriesDropdown)

**For Draft Sessions → Use MultiDirectoryInput**
- Simpler: No vim-style navigation, no keyboard scope management
- Inline: Shows all directories as badges without popover
- Matches draft form simplicity
- Already imports SearchInput for path completion

**For Active Sessions → AdditionalDirectoriesDropdown (already used)**
- Advanced: j/k navigation, shift+click swap, create-if-not-exists
- Compact: Popover UI, shows "+N more" summary
- Session-aware: Different behavior for running vs waiting_input status
- 670 lines of sophisticated hotkey management

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Directory path input with autocomplete | Custom input + manual recent paths | SearchInput (FuzzySearchInput) | 400+ lines, fuzzy matching, keyboard nav, Tauri filesystem integration |
| Multi-value management | Custom badge + remove buttons | MultiDirectoryInput | Already exists, handles add/remove/display logic |
| Additional directories for active sessions | Custom popover component | AdditionalDirectoriesDropdown | 670 lines, complex state management, hotkey system |

**Key insight:** The codebase has TWO directory components because they serve different use cases. Draft sessions should use the simpler one (MultiDirectoryInput).

## Common Pitfalls

### Pitfall 1: Using the Wrong Component

**What goes wrong:** Adding AdditionalDirectoriesDropdown to DraftLauncherForm creates unnecessary complexity (vim hotkeys, session status checks, popover state management in a form that already has many inputs).

**Why it happens:** It's the more visible component (used in ActiveSession.tsx) so it's discovered first.

**How to avoid:** Use MultiDirectoryInput for draft sessions. It's designed for forms, not session detail views.

**Warning signs:**
- Import mentions HotkeyScopeBoundary
- Component takes sessionStatus prop
- Code references shift+d hotkey
- Component >500 lines

### Pitfall 2: Forgetting localStorage Persistence

**What goes wrong:** Draft session loses additional directories when user navigates away and returns, breaking UX expectation that drafts persist all state.

**Why it happens:** DraftLauncherForm persists workingDirectory, title, model preferences, etc. to localStorage. New field requires same treatment.

**How to avoid:**
1. Use useLocalStorage hook with key pattern `draft-additional-directories`
2. Clear localStorage on successful launch (line 622: `localStorage.removeItem(\`response-input.${sessionId}\`)`)
3. Add to syncToDaemon dependencies (line 358-371)

**Warning signs:**
- Directories disappear on page refresh
- Directories don't carry over to new draft sessions
- Other draft fields persist but directories don't

### Pitfall 3: Incorrect API Integration

**What goes wrong:** Backend receives `additional_directories` but session doesn't actually apply them because they're not passed to Claude Code session config.

**Why it happens:** The field must be in the LaunchSessionRequest AND the UpdateSessionRequest, with correct snake_case naming.

**How to avoid:**
- For initial draft creation (line 249): Pass empty array or omit (daemon handles)
- For draft updates (line 314): Include in updateSession payload
- For draft launch (line 604): Already handled by updateSession before launchDraftSession
- Verify snake_case: `additional_directories` not `additionalDirectories` in API calls

**Warning signs:**
- Frontend shows directories but Claude can't access them
- API returns 200 but directories field is ignored
- Session launches successfully but directories not applied

### Pitfall 4: Session State Synchronization

**What goes wrong:** User adds directories to draft, launches session, directories don't appear in active session's AdditionalDirectoriesDropdown.

**Why it happens:** Draft creates session with empty additionalDirectories, then updates before launch. If update timing is wrong or launch doesn't wait for update completion, directories lost.

**How to avoid:**
- Ensure handleLaunchDraft awaits updateSession (line 601) BEFORE calling launchDraftSession (line 604)
- Existing pattern is correct: `await daemonClient.updateSession(sessionId, updatePayload)`
- Session launches with directories already persisted

**Warning signs:**
- Directories set in draft but not visible after launch
- Race condition: sometimes works, sometimes doesn't
- Database has directories but UI doesn't show them

## Code Examples

Verified patterns from official codebase:

### Adding MultiDirectoryInput to DraftLauncherForm

**Location to add:** After working directory input, before MCP server selector (line 936)

```typescript
// Source: Pattern derived from DraftLauncherForm.tsx structure + MultiDirectoryInput.tsx

// 1. Add state management (after line 60)
const [additionalDirectories, setAdditionalDirectories] = useLocalStorage(
  'draft-additional-directories',
  session?.additionalDirectories ?? [],
)

// 2. Add to sync dependencies (line 358-371)
useEffect(() => {
  if (sessionId) syncToDaemon()
}, [
  sessionId,
  title,
  workingDirectory,
  additionalDirectories, // ADD THIS
  defaultAutoAcceptEditsSetting,
  // ... rest
])

// 3. Include in updateSession payload (line 314-325)
await daemonClient.updateSession(currentSessionId, {
  title: titleRef.current,
  workingDir: workingDirectoryRef.current,
  additionalDirectories: additionalDirectories, // ADD THIS
  autoAcceptEdits: defaultAutoAcceptEditsSetting,
  // ... rest
})

// 4. Add UI component (after line 936, before MCPServerSelector)
<div className="mb-2">
  <MultiDirectoryInput
    directories={additionalDirectories}
    onDirectoriesChange={dirs => {
      setAdditionalDirectories(dirs)
      if (sessionIdRef.current) {
        syncToDaemon()
      }
    }}
    recentDirectories={recentPaths}
    placeholder="Add additional directories..."
  />
</div>

// 5. Clear on successful launch (line 622)
localStorage.removeItem(`response-input.${sessionId}`)
localStorage.removeItem('draft-additional-directories') // ADD THIS
```

### Directory Validation Pattern (Optional Enhancement)

```typescript
// Source: useSessionLauncher.ts lines 277-298
if (config.additionalDirectories && config.additionalDirectories.length > 0) {
  for (const dir of config.additionalDirectories) {
    try {
      // Expand ~ to home directory
      let pathToCheck = dir
      if (pathToCheck.startsWith('~')) {
        const home = await homeDir()
        pathToCheck = pathToCheck.replace(/^~(?=$|\/|\\)/, home)
      }

      // Check if the path exists
      const pathExists = await exists(pathToCheck)
      if (!pathExists) {
        set({ error: `Additional directory does not exist: ${dir}` })
        return
      }
    } catch (err) {
      set({ error: `Error checking additional directory ${dir}: ${err}` })
      return
    }
  }
}
```

**Note:** DraftLauncherForm does NOT validate directories before launch (that's deferred to backend). This is intentional - drafts are forgiving.

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Single working directory | Multi-directory with primary + additional | Pre-Phase 3 | Active sessions and quick launcher support it, drafts don't yet |
| Manual path typing | Fuzzy search with recent paths | Existing | SearchInput component provides autocomplete |
| Directory validation on input | Backend validation on launch | Existing | Draft forms are permissive, backend enforces at launch time |

**Current State:**
- Quick Launcher: Multi-directory support via localStorage (useSessionLauncher.ts lines 114-352)
- Active Sessions: Multi-directory management via AdditionalDirectoriesDropdown (ActiveSession.tsx line 928)
- Draft Sessions: **NO multi-directory support** (missing from DraftLauncherForm.tsx)

**Phase 3 Goal:** Bring draft sessions to parity with quick launcher and active sessions.

## Open Questions

### Q1: Should draft form validate directories before allowing them to be added?

**What we know:**
- useSessionLauncher DOES validate before launch (lines 277-298)
- AdditionalDirectoriesDropdown DOES validate with debouncing (lines 249-288, shows "Create" button if doesn't exist)
- DraftLauncherForm does NOT validate workingDirectory until launch fails (line 632 handles 422 error)

**What's unclear:**
- Is validation before launch sufficient for drafts?
- Should we match AdditionalDirectoriesDropdown's real-time validation?

**Recommendation:**
- Start without validation (matches existing draft form pattern for workingDirectory)
- Backend returns 422 if directory doesn't exist at launch time
- User can fix and retry (existing CreateDirectoryDialog pattern)
- **Rationale:** Drafts are meant to be fast and forgiving. Validation adds complexity without clear UX benefit.

### Q2: Should additional directories persist across all drafts or be session-specific?

**What we know:**
- workingDirectory: Persists globally (`draft-working-directory` key), reused for all drafts
- model/provider: Persists globally (`draft-last-model`, `draft-last-provider`), reused for all drafts
- title/prompt: Session-specific (cleared on launch, or stored with session ID)
- useSessionLauncher: Clears additional_directories after launch (line 352)

**What's unclear:**
- Are additional directories project-specific (should vary per working directory)?
- Or are they user-workflow-specific (should persist globally)?

**Recommendation:**
- **Global persistence** (key: `draft-additional-directories`)
- **Clear after successful launch** (matches useSessionLauncher behavior line 352)
- **Rationale:** User likely works in same set of directories across sessions. Can be refined in future based on usage patterns.

### Q3: What should happen when user changes workingDirectory in draft form?

**What we know:**
- Active sessions can SWAP working directory with additional directory (AdditionalDirectoriesDropdown lines 388-416)
- Draft form does not have swap functionality
- User might set workingDirectory to /home/user/projectA then add /home/user/projectB to additionalDirectories

**What's unclear:**
- Should changing workingDirectory affect additionalDirectories at all?
- Should we prevent adding current workingDirectory to additionalDirectories?

**Recommendation:**
- **No automatic behavior** - let user manage both independently
- **No validation** - allow duplicate directories (backend will dedupe/handle)
- **Rationale:** Keep draft form simple. Active sessions have sophisticated swap UI; drafts should remain straightforward.

## Sources

### Primary (HIGH confidence)
- Codebase files read directly:
  - `/humanlayer-wui/src/components/MultiDirectoryInput.tsx` - Simple directory input component
  - `/humanlayer-wui/src/components/internal/SessionDetail/components/AdditionalDirectoriesDropdown.tsx` - Complex directory manager for active sessions
  - `/humanlayer-wui/src/components/internal/SessionDetail/components/DraftLauncherForm.tsx` - Draft session form (needs enhancement)
  - `/humanlayer-wui/src/components/internal/SessionDetail/components/ActiveSession.tsx` - Active session view using AdditionalDirectoriesDropdown
  - `/humanlayer-wui/src/hooks/useSessionLauncher.ts` - Quick launcher with multi-directory support
  - `/humanlayer-wui/src/lib/daemon/types.ts` - TypeScript type definitions including Session.additionalDirectories
- Backend verification:
  - `/hld/api/openapi.yaml` - OpenAPI spec confirms `additional_directories: string[]` in CreateSessionRequest and UpdateSessionRequest
  - `/hld/store/sqlite.go` - Database schema confirms `additional_directories TEXT` column (line 128)
  - `/hld/session/types.go` - Go types confirm AdditionalDirectories in ContinueSessionConfig (line 99)

### Secondary (MEDIUM confidence)
- None required - all information from direct codebase inspection

### Tertiary (LOW confidence)
- None

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - All components already exist in codebase
- Architecture: HIGH - Patterns verified across multiple files
- Pitfalls: HIGH - Derived from existing code patterns and localStorage usage
- Integration approach: HIGH - Clear path using existing MultiDirectoryInput component

**Research date:** 2026-02-07
**Valid until:** 60 days (stable feature, unlikely to change rapidly)

**Key Files to Reference During Planning:**
1. `/humanlayer-wui/src/components/MultiDirectoryInput.tsx` - Component to integrate
2. `/humanlayer-wui/src/components/internal/SessionDetail/components/DraftLauncherForm.tsx` - File to modify
3. `/humanlayer-wui/src/hooks/useSessionLauncher.ts` - Reference implementation for localStorage patterns
4. `/humanlayer-wui/src/components/internal/SessionDetail/components/ActiveSession.tsx` - Reference for API integration
