---
phase: 08-user-communication
plan: 01
subsystem: humanlayer-wui
tags: [react-hooks, ui-components, health-polling, modals, hotkeys]
dependency_graph:
  requires:
    - Phase 7 health endpoint with per-backend availability
  provides:
    - useBackendHealth hook for health polling
    - BackendWarningModal for backend switch confirmation
    - AutoFallbackModal for auto-fallback suggestions
  affects:
    - DraftLauncherForm (will consume in Plan 02)
tech_stack:
  added:
    - lucide-react icons (AlertCircle, CheckCircle)
  patterns:
    - React hooks with polling intervals
    - localStorage for user preferences
    - HotkeyScopeBoundary for modal keyboard navigation
key_files:
  created:
    - humanlayer-wui/src/hooks/useBackendHealth.ts
    - humanlayer-wui/src/components/internal/SessionDetail/components/BackendWarningModal.tsx
    - humanlayer-wui/src/components/internal/SessionDetail/components/AutoFallbackModal.tsx
  modified:
    - humanlayer-wui/src/hooks/hotkeys/scopes.ts
decisions:
  - "60-second polling interval for health checks (server caches at 10s TTL)"
  - "localStorage key 'suppress-backend-warning' for Don't show again preference"
  - "Hotkey scopes BACKEND_WARNING and AUTO_FALLBACK added after DISCARD_DRAFT_DIALOG"
  - "Both modals follow DiscardDraftDialog pattern exactly"
metrics:
  duration: "2.8 min"
  tasks_completed: 2
  files_created: 3
  files_modified: 1
  commits: 2
  completed_at: "2026-02-13T03:25:26Z"
---

# Phase 08 Plan 01: Backend Health Hook and Modals Summary

**One-liner:** Created useBackendHealth polling hook, BackendWarningModal for manual switches, and AutoFallbackModal for unavailable backend recovery with hotkey support.

## What Was Built

This plan implemented the standalone building blocks for Phase 8's user communication features:

1. **useBackendHealth hook** - Polls daemon health endpoint every 60 seconds, exposes per-backend availability (claude/gemini) with version and error information
2. **BackendWarningModal** - Confirmation dialog shown when user manually switches backends, with feature difference warnings and "Don't show again" checkbox
3. **AutoFallbackModal** - Recovery dialog shown when launch fails with binary_not_found, offering to switch to available alternative backend

All components follow the established DiscardDraftDialog pattern with HotkeyScopeBoundary integration and keyboard shortcuts (mod+enter/escape).

## Implementation Details

### Task 1: useBackendHealth Hook and Hotkey Scopes

**Created:** `humanlayer-wui/src/hooks/useBackendHealth.ts`
- Polls `daemonClient.health()` every 60 seconds (server caches at 10s TTL, no benefit polling faster)
- Extracts `response.dependencies?.claude` and `response.dependencies?.gemini` into state
- Returns `{ health, refreshHealth }` where health contains claude/gemini availability, version, error, and overall status
- Initial state: `{ claude: null, gemini: null, status: null, loading: true }`
- On error (daemon unreachable), sets all to null - logs error but does NOT toast (background polling)
- Exposes `refreshHealth()` for manual triggers (e.g., after Settings dialog closes)

**Modified:** `humanlayer-wui/src/hooks/hotkeys/scopes.ts`
- Added `BACKEND_WARNING: 'sessions.details.backendWarning'`
- Added `AUTO_FALLBACK: 'sessions.details.autoFallback'`
- Inserted after DISCARD_DRAFT_DIALOG entry for logical grouping

**Commit:** `538b735a` - feat(08-01): add useBackendHealth hook and hotkey scopes

### Task 2: BackendWarningModal and AutoFallbackModal

**Created:** `humanlayer-wui/src/components/internal/SessionDetail/components/BackendWarningModal.tsx`

Props:
```typescript
{
  open: boolean
  fromBackend: 'claude' | 'gemini'
  toBackend: 'claude' | 'gemini'
  onConfirm: () => void
  onCancel: () => void
}
```

Features:
- Dialog title: "Switch to {Gemini CLI | Claude Code}?"
- Warning about capability differences with 3 bullet points (tool support, prompt interpretation, model features)
- Checkbox: "Don't show this again" - saves to `localStorage.setItem('suppress-backend-warning', 'true')`
- Hotkeys: `mod+enter` to confirm, `escape` to cancel
- HotkeyScopeBoundary with `HOTKEY_SCOPES.BACKEND_WARNING` scope, isActive={open}, rootScopeDisabled={true}

**Created:** `humanlayer-wui/src/components/internal/SessionDetail/components/AutoFallbackModal.tsx`

Props:
```typescript
{
  open: boolean
  unavailableBackend: 'claude' | 'gemini'
  availableBackend: 'claude' | 'gemini'
  unavailableReason: string
  availableVersion?: string
  onSwitchBackend: () => void
  onCancel: () => void
}
```

Features:
- Dialog title with AlertCircle icon: "{Claude | Gemini} Not Available"
- Description: unavailableReason (from error)
- Info box with CheckCircle: "{backendLabel} is available" + version + "Would you like to try {backendLabel} instead?"
- Differences disclaimer with same 3 bullet points as BackendWarningModal
- Hotkeys: `mod+enter` to switch, `escape` to cancel
- HotkeyScopeBoundary with `HOTKEY_SCOPES.AUTO_FALLBACK` scope, isActive={open}, rootScopeDisabled={true}

Both modals:
- Import Dialog components from `@/components/ui/dialog`
- Import Button from `@/components/ui/button`
- Use `react-hotkeys-hook` for keyboard shortcuts
- Use `navigator.platform.includes('Mac')` for kbd display (⌘ vs Ctrl)
- Follow exact pattern from DiscardDraftDialog (HotkeyScopeBoundary, hotkeys, kbd hints in buttons)

**Commit:** `ca5d9789` - feat(08-01): add BackendWarningModal and AutoFallbackModal components

## Verification Results

All verification passed:
- ✅ `bun run typecheck` - No type errors
- ✅ `bun run lint` - No lint errors
- ✅ All 3 new files created and export components/hooks
- ✅ scopes.ts has BACKEND_WARNING and AUTO_FALLBACK entries
- ✅ Both modals follow DiscardDraftDialog patterns exactly

## Deviations from Plan

None - plan executed exactly as written.

## Key Decisions

1. **60-second polling interval** - Server caches health at 10s TTL, so polling faster provides no benefit. 60s keeps UI reasonably fresh without spam.

2. **localStorage key naming** - Used `suppress-backend-warning` (not `suppressBackendWarning`) to match existing CLI-style naming conventions in the codebase.

3. **Background polling error handling** - Health polling errors are logged but NOT toasted because this is background activity. Toasts are reserved for user-initiated actions.

4. **Modal icon choices** - AlertCircle for unavailable (destructive), CheckCircle for available (success/green) - matches existing error/success patterns in codebase.

## Integration Points

**For Plan 02 (DraftLauncherForm integration):**
- Import and call `useBackendHealth()` hook
- Check `localStorage.getItem('suppress-backend-warning')` before showing BackendWarningModal
- Show BackendWarningModal when user changes backend selector AND warning not suppressed
- Show AutoFallbackModal when launch fails with `binary_not_found` AND alternative backend available
- Pass health state to determine available alternatives

**Health state structure:**
```typescript
{
  claude: { available: boolean; version?: string; error?: string } | null
  gemini: { available: boolean; version?: string; error?: string } | null
  status: 'ok' | 'degraded' | 'unavailable' | null
  loading: boolean
}
```

## Self-Check: PASSED

**Created files verified:**
- FOUND: useBackendHealth.ts
- FOUND: BackendWarningModal.tsx
- FOUND: AutoFallbackModal.tsx

**Modified files verified:**
- FOUND: BACKEND_WARNING in scopes.ts
- FOUND: AUTO_FALLBACK in scopes.ts

**Commits verified:**
- FOUND: 538b735a (Task 1: hook + scopes)
- FOUND: ca5d9789 (Task 2: modals)

**Type safety verified:**
- typecheck passed with no errors
- lint passed with no errors

## Next Steps

Plan 02 will wire these components into DraftLauncherForm:
1. Add useBackendHealth hook call
2. Wire BackendWarningModal to backend selector changes
3. Wire AutoFallbackModal to launch error handling
4. Implement logic for checking localStorage suppress flag
5. Implement logic for determining available alternatives from health state
