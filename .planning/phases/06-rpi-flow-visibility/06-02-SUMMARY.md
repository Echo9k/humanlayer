---
phase: 06-rpi-flow-visibility
plan: 02
subsystem: ui
tags: [react, typescript, zustand, tailwind, radix-ui, frontend]

# Dependency graph
requires:
  - phase: 06-01
    provides: Backend RPI stage tracking with auto-detection and manual override endpoints
provides:
  - RPIBadge component for compact stage display in session list
  - RPIStepper component for progress visualization and manual control
  - AppStore methods for RPI stage management with optimistic updates
  - Session list integration showing RPI stage on every row
  - Session detail integration with auto-detection and manual override
affects: [phase-7, phase-8]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - Optimistic state updates for RPI stage changes
    - Auto-detection on session detail load with manual override protection
    - Compact badge pattern for list views with full stepper for detail views

key-files:
  created:
    - humanlayer-wui/src/components/internal/RPIBadge.tsx
    - humanlayer-wui/src/components/internal/RPIStepper.tsx
  modified:
    - humanlayer-wui/src/lib/daemon/types.ts
    - humanlayer-wui/src/lib/daemon/http-client.ts
    - humanlayer-wui/src/AppStore.ts
    - humanlayer-wui/src/components/internal/SessionTable.tsx
    - humanlayer-wui/src/components/internal/SessionDetail/components/ActiveSession.tsx

key-decisions:
  - "Use Unicode checkmark (\u2713) instead of emoji for complete stage to avoid rendering issues"
  - "Use h-4 w-4 icons (smaller than research mockup) to fit in session detail header"
  - "Use Tooltip for stage descriptions instead of inline text to save horizontal space"
  - "Auto-detect only when rpiStageSource !== 'manual' to respect manual overrides"
  - "Display RPIBadge before session title for left-to-right visual scanning"

patterns-established:
  - "Dual UI pattern: compact badge for list scanning, full stepper for detail interaction"
  - "Reset button visibility tied to stage source (manual/auto) for clear override indication"
  - "Optimistic updates in AppStore for immediate UI feedback on RPI stage changes"

# Metrics
duration: 5min
completed: 2026-02-08
---

# Phase 6 Plan 2: Frontend RPI Flow Visibility

**React UI with RPIBadge (R/P/I/V/checkmark) in session list, RPIStepper with manual override in detail view, and auto-detection on session load**

## Performance

- **Duration:** 5 min
- **Started:** 2026-02-08T02:45:28Z
- **Completed:** 2026-02-08T02:50:20Z
- **Tasks:** 3
- **Files modified:** 7

## Accomplishments
- Users see RPI stage badge on every session in the list view for at-a-glance scanning
- Users see progress stepper in session detail view showing current stage with visual hierarchy
- Users can click stepper steps to manually override RPI stage
- Users can reset to auto-detection after manual override
- Auto-detection runs on session detail load for non-manual sessions

## Task Commits

Each task was committed atomically:

1. **Task 1: TypeScript Types + Daemon Client Methods** - `4afdf0ef` (feat)
2. **Task 2: RPIBadge + RPIStepper Components** - `400e0fcd` (feat)
3. **Task 3: Integration — Session List Badge + Session Detail Stepper + AppStore** - `fa6de0d9` (feat)

**Plan metadata:** (to be added in final commit)

## Files Created/Modified

**Created:**
- `humanlayer-wui/src/components/internal/RPIBadge.tsx` - Compact single-letter badge (R/P/I/V/✓) with color coding for session list
- `humanlayer-wui/src/components/internal/RPIStepper.tsx` - Horizontal progress stepper with clickable steps and reset button

**Modified:**
- `humanlayer-wui/src/lib/daemon/types.ts` - Added RPIStage/RPIStageSource types, extended Session interface with rpiStage/rpiStageSource fields
- `humanlayer-wui/src/lib/daemon/http-client.ts` - Added updateRPIStage, detectRPIStage, resetRPIStageToAuto client methods
- `humanlayer-wui/src/AppStore.ts` - Added 3 RPI methods with optimistic state updates
- `humanlayer-wui/src/components/internal/SessionTable.tsx` - Integrated RPIBadge before session title in each row
- `humanlayer-wui/src/components/internal/SessionDetail/components/ActiveSession.tsx` - Integrated RPIStepper with auto-detection useEffect

## Decisions Made

**1. Unicode checkmark over emoji for complete stage**
- Rationale: Avoids emoji rendering inconsistencies across platforms

**2. h-4 w-4 icons instead of h-6 w-6 from research**
- Rationale: Fit compactly in session detail header without dominating visual space

**3. Tooltip descriptions instead of inline text**
- Rationale: Save horizontal space while providing full context on hover

**4. Auto-detect only when rpiStageSource !== 'manual'**
- Rationale: Respect manual overrides - don't clobber user's explicit stage selection

**5. RPIBadge placement before session title**
- Rationale: Left-to-right visual scanning means stage info comes first, then title

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None - all TypeScript compilation, linting, and tests passed on first attempt for all three tasks.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

**Phase 6 complete.** RPI flow visibility is fully functional:
- Backend auto-detection working (06-01)
- Frontend UI displaying and controlling RPI stages (06-02)

Ready for Phase 7 development. Phase 6 provides:
- Visual feedback on which RPI stage each session is in
- Manual override capability for user control
- Auto-detection foundation for intelligent stage transitions

---
*Phase: 06-rpi-flow-visibility*
*Completed: 2026-02-08*

## Self-Check: PASSED

**Files verified:**
- FOUND: humanlayer-wui/src/components/internal/RPIBadge.tsx
- FOUND: humanlayer-wui/src/components/internal/RPIStepper.tsx

**Commits verified:**
- 4afdf0ef: feat(06-02): add RPI stage types and daemon client methods
- 400e0fcd: feat(06-02): create RPIBadge and RPIStepper components
- fa6de0d9: feat(06-02): integrate RPI UI into session views
