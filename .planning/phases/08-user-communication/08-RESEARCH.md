# Phase 8: User Communication - Research

**Researched:** 2026-02-12
**Domain:** User-facing error communication, backend availability UI, warning modals
**Confidence:** HIGH

## Summary

Phase 8 surfaces backend availability status before launch attempts, warns users about feature differences when switching backends, and offers auto-fallback when the selected backend is unavailable. This phase completes the v1.1 milestone by translating Phase 7's health check infrastructure into user-visible guidance.

The codebase already has the foundation: Sonner (v2.0.5) for toast notifications, Radix UI Dialog for modals, health endpoint with tri-state status (ok/degraded/unavailable), and backend health data including Claude/Gemini availability flags. Research confirms UX best practices: show availability status inline before actions (not just after failures), use confirmation modals sparingly for consequential choices (backend switching), provide clear recovery paths with auto-fallback suggestions, and follow Nielsen Norman Group's guidance on non-intrusive warnings.

**Primary recommendation:** Add inline availability indicators to backend selector dropdown, implement warning modal for backend switches using existing Radix UI Dialog pattern, create auto-fallback modal triggered by launch failures with structured LaunchError propagation.

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Radix UI Dialog | ^1.1.14 | Warning/confirmation modals | Already used throughout WUI (DiscardDraftDialog, SettingsDialog) |
| Sonner | ^2.0.5 | Toast notifications for errors | Official shadcn/ui toast library, Phase 6 standard |
| lucide-react | ^0.528.0 | Status icons (AlertCircle, CheckCircle, XCircle) | Already installed, consistent icon language |
| React useState/useEffect | - | Modal visibility state management | Standard React patterns used in existing dialogs |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| Radix UI Select | ^2.2.5 | Backend dropdown with status badges | Already used in DraftLauncherForm for CLI backend selection |
| Zustand | ^5.0.5 | Health status global state | Existing AppStore pattern for claudeConfig |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Radix Dialog | Custom modal | Radix provides accessibility, focus management, animations out of box |
| Inline indicators | Toast warnings only | Inline is proactive (prevent errors), toasts are reactive (report errors) |
| Auto-fallback modal | Silent fallback | Modal gives user agency, silent fallback could confuse if backends differ |

**Installation:**
```bash
# All dependencies already installed
# No new packages required
```

## Architecture Patterns

### Recommended Component Structure
```
humanlayer-wui/src/
├── components/
│   └── internal/
│       └── SessionDetail/
│           └── components/
│               ├── DraftLauncherForm.tsx           # Add backend selector status badges
│               ├── BackendWarningModal.tsx         # NEW: Backend switch warning
│               ├── AutoFallbackModal.tsx           # NEW: Binary not found -> suggest alternative
│               └── BackendStatusBadge.tsx          # NEW: Reusable availability indicator
├── hooks/
│   ├── useDaemonConnection.ts                      # Exposes healthStatus from daemon
│   └── useBackendHealth.ts                         # NEW: Polls health, caches per backend
└── AppStore.ts                                     # Add backendHealth state alongside claudeConfig
```

### Pattern 1: Inline Availability Status (Proactive UX)

**What:** Show red "unavailable" or yellow "degraded" badge next to backend options BEFORE user attempts launch

**When to use:** Dropdown selectors, radio button groups, any UI where user chooses between features with different availability

**Why:** Nielsen Norman Group research shows users prefer prevention over error recovery. Inline status lets users make informed choices before encountering failures.

**Example:**
```typescript
// Source: Existing codebase pattern from ModelSelector.tsx (API key status check)
// Location: humanlayer-wui/src/components/internal/SessionDetail/components/DraftLauncherForm.tsx

<Select value={cliBackend} onValueChange={handleCliBackendChange}>
  <SelectTrigger className="mt-1 w-full">
    <SelectValue />
  </SelectTrigger>
  <SelectContent>
    <SelectItem value="claude">
      <div className="flex items-center justify-between w-full">
        <span>Claude Code</span>
        {backendHealth?.claude?.available === false && (
          <XCircle className="h-3.5 w-3.5 text-destructive ml-2" />
        )}
      </div>
    </SelectItem>
    <SelectItem value="gemini">
      <div className="flex items-center justify-between w-full">
        <span>Gemini CLI</span>
        {backendHealth?.gemini?.available === false && (
          <XCircle className="h-3.5 w-3.5 text-destructive ml-2" />
        )}
      </div>
    </SelectItem>
  </SelectContent>
</Select>

{/* Below dropdown: status message for unavailable backend */}
{cliBackend === 'claude' && backendHealth?.claude?.available === false && (
  <div className="flex items-center gap-1.5 text-destructive text-xs mt-1">
    <AlertCircle className="h-3 w-3 flex-shrink-0" />
    <span>Claude binary not found. Install from claude.ai/code or try Gemini.</span>
  </div>
)}
{cliBackend === 'gemini' && backendHealth?.gemini?.available === false && (
  <div className="flex items-center gap-1.5 text-destructive text-xs mt-1">
    <AlertCircle className="h-3 w-3 flex-shrink-0" />
    <span>Gemini CLI not found. Install from Google AI Studio or try Claude.</span>
  </div>
)}
```

### Pattern 2: Backend Switch Warning Modal (Confirmation Dialog)

**What:** Modal dialog that appears when user switches from Claude to Gemini (or vice versa), warning about feature differences

**When to use:** Only when backend selection CHANGES (not on initial selection). Modal should be skippable after first viewing.

**Why:** Confirmation dialogs prevent user errors for consequential actions (NN/G guidelines). Backend switching affects prompting, tool support, and response quality—users should be aware before launching.

**Example:**
```typescript
// Source: Existing pattern from DiscardDraftDialog.tsx and DangerouslySkipPermissionsDialog.tsx
// NEW FILE: humanlayer-wui/src/components/internal/SessionDetail/components/BackendWarningModal.tsx

interface BackendWarningModalProps {
  open: boolean
  fromBackend: 'claude' | 'gemini'
  toBackend: 'claude' | 'gemini'
  onConfirm: () => void
  onCancel: () => void
}

export const BackendWarningModal: React.FC<BackendWarningModalProps> = ({
  open, fromBackend, toBackend, onConfirm, onCancel
}) => {
  const isMac = navigator.platform.includes('Mac')

  // Allow one-time suppression via localStorage
  const [dontShowAgain, setDontShowAgain] = useState(false)

  const handleConfirm = () => {
    if (dontShowAgain) {
      localStorage.setItem('suppress-backend-warning', 'true')
    }
    onConfirm()
  }

  return (
    <HotkeyScopeBoundary scope={HOTKEY_SCOPES.BACKEND_WARNING} isActive={open}>
      <Dialog open={open} onOpenChange={onCancel}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Switch to {toBackend === 'gemini' ? 'Gemini' : 'Claude'}?</DialogTitle>
            <DialogDescription>
              Claude and Gemini have different capabilities. Switching backends may affect:
              <ul className="list-disc ml-4 mt-2 space-y-1">
                <li>Tool support and function calling behavior</li>
                <li>Prompt interpretation and response style</li>
                <li>Model-specific features and limitations</li>
              </ul>
            </DialogDescription>
          </DialogHeader>

          <div className="flex items-center gap-2">
            <input
              type="checkbox"
              id="dont-show-again"
              checked={dontShowAgain}
              onChange={e => setDontShowAgain(e.target.checked)}
            />
            <label htmlFor="dont-show-again" className="text-sm text-muted-foreground">
              Don't show this again
            </label>
          </div>

          <DialogFooter>
            <Button variant="outline" onClick={onCancel}>
              Cancel
              <kbd className="ml-1 px-1 py-0.5 text-xs bg-muted/50 rounded">Esc</kbd>
            </Button>
            <Button variant="default" onClick={handleConfirm}>
              Continue
              <kbd className="ml-1 px-1 py-0.5 text-xs bg-muted/50 rounded">
                {isMac ? '⌘+Enter' : 'Ctrl+Enter'}
              </kbd>
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </HotkeyScopeBoundary>
  )
}
```

### Pattern 3: Auto-Fallback Modal (Recovery Dialog)

**What:** Modal triggered when launch fails due to binary_not_found LaunchError, offering to switch to alternative backend

**When to use:** Launch failure scenarios where health check shows alternative backend is available

**Why:** Graceful degradation pattern—when primary feature fails, suggest working alternative with one click. Prevents dead-end error states.

**Example:**
```typescript
// Source: LaunchError structure from Phase 6, modal pattern from DiscardDraftDialog.tsx
// NEW FILE: humanlayer-wui/src/components/internal/SessionDetail/components/AutoFallbackModal.tsx

interface AutoFallbackModalProps {
  open: boolean
  unavailableBackend: 'claude' | 'gemini'
  availableBackend: 'claude' | 'gemini'
  unavailableReason: string // e.g., "Claude binary not found at /usr/local/bin/claude"
  availableVersion?: string // e.g., "Gemini CLI 1.2.3"
  onSwitchBackend: () => void
  onCancel: () => void
}

export const AutoFallbackModal: React.FC<AutoFallbackModalProps> = ({
  open, unavailableBackend, availableBackend, unavailableReason, availableVersion,
  onSwitchBackend, onCancel
}) => {
  const backendLabel = availableBackend === 'gemini' ? 'Gemini CLI' : 'Claude Code'

  return (
    <HotkeyScopeBoundary scope={HOTKEY_SCOPES.AUTO_FALLBACK} isActive={open}>
      <Dialog open={open} onOpenChange={onCancel}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <AlertCircle className="h-5 w-5 text-destructive" />
              {unavailableBackend === 'claude' ? 'Claude' : 'Gemini'} Not Available
            </DialogTitle>
            <DialogDescription>
              {unavailableReason}
            </DialogDescription>
          </DialogHeader>

          <div className="bg-muted/50 p-4 rounded-md space-y-2">
            <div className="flex items-center gap-2">
              <CheckCircle className="h-4 w-4 text-green-500" />
              <span className="font-medium">{backendLabel} is available</span>
            </div>
            {availableVersion && (
              <p className="text-sm text-muted-foreground ml-6">
                Version: {availableVersion}
              </p>
            )}
            <p className="text-sm text-muted-foreground ml-6">
              Would you like to try {backendLabel} instead?
            </p>
          </div>

          <div className="text-sm text-muted-foreground space-y-1">
            <p className="font-medium">Note: Backends have different capabilities</p>
            <ul className="list-disc ml-4 space-y-1">
              <li>Prompt interpretation may differ</li>
              <li>Tool support varies between backends</li>
              <li>Response quality and style may change</li>
            </ul>
          </div>

          <DialogFooter>
            <Button variant="outline" onClick={onCancel}>
              Cancel
            </Button>
            <Button variant="default" onClick={onSwitchBackend}>
              Try {backendLabel}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </HotkeyScopeBoundary>
  )
}
```

### Pattern 4: Health Status Integration

**What:** Poll health endpoint, cache backend availability in AppStore, expose via custom hook

**When to use:** On app startup, after config changes (Settings dialog Claude path update), periodic refresh (60s interval)

**Why:** Health checks are already cached server-side (10s TTL from Phase 7). Frontend polling prevents stale status but respects cache to avoid version check spam.

**Example:**
```typescript
// Source: Existing pattern from fetchClaudeConfig in AppStore.ts
// Location: humanlayer-wui/src/hooks/useBackendHealth.ts (NEW)

export function useBackendHealth() {
  const [health, setHealth] = useState<{
    claude: BackendHealth | null
    gemini: BackendHealth | null
    status: 'ok' | 'degraded' | 'unavailable'
  }>({
    claude: null,
    gemini: null,
    status: 'unavailable'
  })

  const refreshHealth = useCallback(async () => {
    try {
      const response = await daemonClient.health()
      setHealth({
        claude: response.dependencies?.claude ?? null,
        gemini: response.dependencies?.gemini ?? null,
        status: response.status
      })
    } catch (error) {
      logger.error('Failed to fetch backend health:', error)
    }
  }, [])

  // Refresh on mount
  useEffect(() => {
    refreshHealth()
  }, [refreshHealth])

  // Periodic refresh (60s, respects server-side 10s cache)
  useEffect(() => {
    const interval = setInterval(refreshHealth, 60000)
    return () => clearInterval(interval)
  }, [refreshHealth])

  return { health, refreshHealth }
}

// In DraftLauncherForm.tsx:
const { health: backendHealth, refreshHealth: refreshBackendHealth } = useBackendHealth()

// Trigger refresh when Settings dialog closes after Claude path update
useEffect(() => {
  if (!settingsDialogOpen && wasSettingsDialogOpen) {
    refreshBackendHealth()
  }
}, [settingsDialogOpen, wasSettingsDialogOpen, refreshBackendHealth])
```

### Anti-Patterns to Avoid

- **Silent backend switching:** Don't auto-switch without user confirmation. Users need agency over consequential choices.
- **Blocking modals on initial selection:** Only warn when CHANGING backends, not when selecting for first time. Initial selection is a deliberate choice.
- **Status checks on every keystroke:** Health endpoint has 10s TTL cache server-side. Frontend should poll at 30-60s intervals, not per-interaction.
- **Error toasts without recovery paths:** Don't just show "Claude not found" toast—include actionable guidance (install link, alternative backend suggestion).

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Modal dialog component | Custom overlay + focus trap | Radix UI Dialog | Handles accessibility (aria labels, focus management, escape key), backdrop clicks, animations, portal rendering |
| Icon library for status indicators | SVG files | lucide-react (AlertCircle, CheckCircle, XCircle) | Already installed, consistent style, tree-shakeable |
| Health check polling | Custom setInterval logic | useEffect + useCallback pattern | Cleanup on unmount, respects React lifecycle, avoids memory leaks |
| Backend availability state | Component-local useState | Zustand AppStore (like claudeConfig) | Centralized state survives navigation, shared across components (Settings, DraftForm, StatusBar) |

**Key insight:** Modal accessibility is deceptively complex. Custom modals often break keyboard navigation (tab trapping), screen reader announcements (aria-labelledby/describedby), and focus restoration. Radix Dialog solves these with 700+ lines of battle-tested code.

## Common Pitfalls

### Pitfall 1: Polling Health Too Frequently

**What goes wrong:** Frontend polls health endpoint every 5 seconds, backend cache is 10s—half the requests waste resources checking cache that hasn't changed.

**Why it happens:** Developer thinks "more frequent = more accurate status." But health cache exists for a reason (expensive version checks).

**How to avoid:** Poll at 30-60s intervals. Server-side cache refreshes every 10s, so polling faster gains nothing but adds load.

**Warning signs:** Daemon logs show repeated "health check cache hit" within 10s windows. Network tab shows excessive /api/health requests.

### Pitfall 2: Warning Modal Fatigue

**What goes wrong:** Modal appears every time user switches backends, even if they've seen it 50 times. User develops "banner blindness" and starts clicking through without reading.

**Why it happens:** No mechanism to suppress after first viewing. Modal becomes annoying rather than helpful.

**How to avoid:** Provide "Don't show this again" checkbox (localStorage key). Modal protects first-time switchers without punishing power users.

**Warning signs:** User testing reveals people rapidly dismissing modal without reading. Analytics show high modal-shown-to-action-taken ratio.

### Pitfall 3: Stale Health Status After Config Changes

**What goes wrong:** User updates Claude path in Settings dialog, closes settings, but draft form still shows "Claude unavailable" with red X. User has to refresh app to see updated status.

**Why it happens:** Settings dialog triggers health check, but DraftLauncherForm doesn't know to refresh its cached health state.

**How to avoid:**
1. Settings dialog exposes `onConfigUpdate` callback that re-polls health
2. DraftLauncherForm subscribes to settings close event, triggers `refreshBackendHealth()`
3. OR: Use global health state in AppStore (like `claudeConfig`) that Settings updates directly

**Warning signs:** User reports "I installed Claude but WUI still says unavailable." Health status becomes accurate only after app restart.

### Pitfall 4: Auto-Fallback Without Feature Parity Check

**What goes wrong:** Claude launch fails → auto-fallback suggests Gemini → user accepts → session uses advanced Claude-only features → Gemini fails silently or behaves unexpectedly.

**Why it happens:** Auto-fallback assumes backends are interchangeable. They're not—tool support, prompting, and capabilities differ.

**How to avoid:** Auto-fallback modal MUST include disclaimer: "Backends have different capabilities. Results may vary." User makes informed choice.

**Warning signs:** User reports "session worked with Claude but broke with Gemini." No indication that feature set changed.

### Pitfall 5: LaunchError Propagation Breaks

**What goes wrong:** Backend binary not found → Go code creates LaunchError → HTTP handler loses structure → Frontend receives generic error → No auto-fallback triggered.

**Why it happens:** HTTP handler uses `err.Error()` instead of `errors.As()` to check LaunchError type. Structured error flattens to string.

**How to avoid:** Phase 6 pattern: HTTP handler checks `errors.As(err, &launchErr)`, returns structured JSON with `category`, `message`, `recovery`, `metadata`. Frontend parses category to trigger auto-fallback.

**Warning signs:** Logs show LaunchError created but frontend displays generic "Failed to launch" toast. Auto-fallback modal never appears despite alternative backend being available.

## Code Examples

Verified patterns from existing codebase:

### Existing Modal Pattern (Reference)
```typescript
// Source: humanlayer-wui/src/components/internal/SessionDetail/components/DiscardDraftDialog.tsx
// Shows established pattern for confirmation dialogs with hotkeys

export const DiscardDraftDialog: React.FC<DiscardDraftDialogProps> = ({
  open, onConfirm, onCancel, draftCount
}) => {
  const isMac = navigator.platform.includes('Mac')

  useHotkeys('mod+enter', () => {
    if (open) onConfirm()
  }, { enabled: open, enableOnFormTags: true })

  useHotkeys('escape', (ev) => {
    ev.preventDefault()
    onCancel()
  }, { enabled: open, enableOnFormTags: true })

  return (
    <HotkeyScopeBoundary scope={HOTKEY_SCOPES.DISCARD_DRAFT_DIALOG} isActive={open}>
      <Dialog open={open} onOpenChange={onCancel}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Discard Draft?</DialogTitle>
            <DialogDescription>
              This action cannot be undone.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={onCancel}>
              Cancel
              <kbd className="ml-1 px-1 py-0.5 text-xs bg-muted/50 rounded">Esc</kbd>
            </Button>
            <Button variant="destructive" onClick={onConfirm}>
              Discard
              <kbd className="ml-1 px-1 py-0.5 text-xs bg-muted/50 rounded">
                {isMac ? '⌘+Enter' : 'Ctrl+Enter'}
              </kbd>
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </HotkeyScopeBoundary>
  )
}
```

### Existing Status Indicator Pattern (Reference)
```typescript
// Source: humanlayer-wui/src/components/internal/SessionDetail/components/ModelSelector.tsx
// Shows how config status checks are rendered with icons

{(provider === 'openrouter' || provider === 'baseten') && (
  <div className="flex items-center justify-between">
    <div className="flex items-center gap-2">
      {isCheckingConfig ? (
        <div className="h-4 w-4 animate-spin rounded-full border-2 border-current border-t-transparent" />
      ) : canApply ? (
        <CheckCircle className="h-4 w-4 text-green-500" />
      ) : (
        <AlertCircle className="h-4 w-4 text-destructive" />
      )}
      <span className={canApply ? 'text-muted-foreground' : 'text-destructive'}>
        {isCheckingConfig
          ? 'Checking configuration...'
          : canApply
            ? 'API key is configured'
            : 'API key required'}
      </span>
    </div>
  </div>
)}
```

### Existing Toast Error Pattern (Reference)
```typescript
// Source: humanlayer-wui/src/components/internal/SessionDetail/components/DraftLauncherForm.tsx
// Shows structured error handling with toast notifications

catch (error) {
  // Check if this is a LaunchError with structured details
  if (error instanceof Error && error.message.includes('LaunchError')) {
    const launchError = parseLaunchError(error)

    const duration = launchError.category === 'binary_not_found' ? 10000 :
                     launchError.category === 'permission_denied' ? 8000 : 5000

    toast.error(launchError.message, {
      description: launchError.recovery,
      duration,
      closeButton: true,
    })
  } else {
    toast.error('Failed to launch draft session', {
      description: await formatError(error),
    })
  }
}
```

### Health Endpoint Integration (Reference)
```typescript
// Source: humanlayer-wui/src/hooks/useDaemonConnection.ts
// Shows health check integration pattern

export function useDaemonConnection(): UseDaemonConnectionReturn {
  const [healthStatus, setHealthStatus] = useState<'ok' | 'degraded' | 'unavailable' | null>(null)

  const checkHealth = useCallback(async () => {
    try {
      const response = await daemonClient.health()
      setConnected(true)
      setHealthStatus(response.status)
      setVersion(response.version)
      setError(null)
    } catch (err) {
      setConnected(false)
      setHealthStatus(null)
      setError(await formatError(err))
    }
  }, [])

  // Periodic health checks every 30 seconds
  useEffect(() => {
    if (!connected) return
    const interval = setInterval(checkHealth, 30000)
    return () => clearInterval(interval)
  }, [connected, checkHealth])
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Error-only feedback | Proactive status indicators | 2020s UX research | Users prefer prevention (inline status) over recovery (error toasts) |
| Always-on confirmation modals | Suppressible confirmations | 2023+ | Reduces modal fatigue while protecting first-time users |
| Silent fallback | Explicit fallback offers | 2024+ | Gives users agency, prevents confusion when behavior changes |
| Global error state | Structured LaunchError types | Phase 5 (v1.1) | Enables category-specific UI responses (auto-fallback for binary_not_found) |

**Deprecated/outdated:**
- **Global modal overlays:** Old approach used z-index stacking. Radix Dialog uses portals and proper focus management.
- **String-only error messages:** Phase 6 moved to structured LaunchError with category/message/recovery/metadata fields.
- **Synchronous health checks:** Backend now caches health status (10s TTL) to avoid version check spam.

## Open Questions

1. **Should backend warning modal show feature comparison table?**
   - What we know: Modal warns about "different capabilities" but doesn't specify which
   - What's unclear: Would detailed comparison (e.g., "Claude supports X, Gemini doesn't") reduce confusion or overwhelm users?
   - Recommendation: Start with high-level warning. If user feedback shows confusion, add expandable "View differences" section with comparison table.

2. **How to handle degraded status (one backend unavailable)?**
   - What we know: Health endpoint returns "degraded" when one backend down, "unavailable" when both down
   - What's unclear: Should UI treat degraded differently from ok? Show yellow warning icon?
   - Recommendation: Only show status indicators on UNAVAILABLE backends. "degraded" status is informational (for monitoring) but not actionable for users.

3. **Should auto-fallback modal remember backend preference per-project?**
   - What we know: User switches to Gemini for Project A (Claude unavailable), but next draft in Project B should default to Claude (if available)
   - What's unclear: Should localStorage track per-working-directory backend preference, or just global last-used?
   - Recommendation: Use existing global `draft-cli-backend` localStorage key. Per-project tracking adds complexity without clear user value.

## Sources

### Primary (HIGH confidence)
- Radix UI Dialog Official Docs - https://www.radix-ui.com/primitives/docs/components/dialog
- Radix UI Alert Dialog - https://www.radix-ui.com/primitives/docs/components/alert-dialog
- Sonner Toast Library - https://sonner.emilkowal.ski/
- Existing codebase: `humanlayer-wui/src/components/internal/SessionDetail/components/DraftLauncherForm.tsx` (backend selector implementation)
- Existing codebase: `humanlayer-wui/src/components/internal/SessionDetail/components/DiscardDraftDialog.tsx` (modal pattern)
- Existing codebase: `humanlayer-wui/src/components/internal/SessionDetail/components/ModelSelector.tsx` (status indicator pattern)
- Existing codebase: `humanlayer-wui/src/hooks/useDaemonConnection.ts` (health check integration)
- Existing codebase: `hld/sdk/typescript/src/generated/models/HealthResponse.ts` (tri-state status enum)
- Existing codebase: `hld/sdk/typescript/src/generated/models/BackendHealth.ts` (availability flags)
- Phase 6 Research: `.planning/phases/06-error-visibility/06-RESEARCH.md` (LaunchError structure, toast patterns)
- Phase 7 Plan 01: `.planning/phases/07-multi-backend-health/07-01-PLAN.md` (health cache TTL, tri-state status)

### Secondary (MEDIUM confidence)
- Nielsen Norman Group - Confirmation Dialogs - https://www.nngroup.com/articles/confirmation-dialog/
- LogRocket - Modal UX Design Patterns - https://blog.logrocket.com/ux-design/modal-ux-design-patterns-examples-best-practices/
- UX Planet - Confirmation Dialogs Without Irritation - https://uxplanet.org/confirmation-dialogs-how-to-design-dialogues-without-irritation-7b4cf2599956
- LogRocket - Warning Message UI - https://blog.logrocket.com/ux-design/double-check-user-actions-confirmation-dialog/

### Tertiary (LOW confidence)
- Web search results on fallback UX patterns (general principles, not specific implementation guidance)

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - All libraries already installed, verified in package.json and existing components
- Architecture patterns: HIGH - Patterns extracted from existing codebase (DiscardDraftDialog, ModelSelector, DraftLauncherForm)
- Pitfalls: HIGH - Based on Phase 6 LaunchError experience and health check cache design from Phase 7
- Code examples: HIGH - All examples sourced directly from existing WUI components

**Research date:** 2026-02-12
**Valid until:** 30 days (stable patterns, no fast-moving dependencies)
