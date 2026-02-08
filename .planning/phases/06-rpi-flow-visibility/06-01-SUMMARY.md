---
phase: 06-rpi-flow-visibility
plan: 01
subsystem: hld-backend
tags: [backend, database, api, migration, pattern-matching]
dependency-graph:
  requires: [phase-5-session-intelligence]
  provides: [rpi-stage-tracking, rpi-detection-api]
  affects: [session-schema, http-api]
tech-stack:
  added: []
  patterns: [weighted-regex-matching, state-transition-thresholds, manual-override-protection]
key-files:
  created:
    - hld/store/rpi_detector.go
    - hld/api/handlers/rpi.go
  modified:
    - hld/store/sqlite.go
    - hld/store/store.go
    - hld/daemon/http_server.go
    - hld/store/migration_test.go
    - hld/api/handlers/sessions_slash_commands_test.go
decisions:
  - id: D06-01-01
    title: Pattern-based RPI stage detection
    rationale: Weighted regex patterns with transition thresholds provide accurate stage detection without requiring ML models or complex NLP
    alternatives: [rule-based-state-machine, keyword-frequency-analysis]
  - id: D06-01-02
    title: Manual override protection
    rationale: Users can manually set stage (source=manual), and auto-detection respects this by not overwriting manual choices
    alternatives: [auto-only, manual-only]
  - id: D06-01-03
    title: Minimum 5-event threshold for detection
    rationale: Prevents noisy stage changes in very short conversations
    alternatives: [no-minimum, adaptive-threshold]
metrics:
  duration: 240s
  tasks-completed: 2
  commits: 2
  completed-date: 2026-02-08
---

# Phase 6 Plan 1: Backend RPI Stage Tracking Summary

**One-liner:** Migration 27 adds rpi_stage/rpi_stage_source columns with pattern-based auto-detection (1.5x/2x transition thresholds) and three HTTP endpoints (manual set, auto-detect, reset).

## What Was Built

### Migration 27: RPI Stage Schema
- **rpi_stage column**: TEXT DEFAULT 'research', CHECK constraint for valid values (research, plan, implement, review, complete)
- **rpi_stage_source column**: TEXT DEFAULT 'auto', CHECK constraint (auto, manual)
- **Index**: idx_sessions_rpi_stage on sessions(rpi_stage)
- **Updated 7 SELECT/Scan statements**: All Session queries now include RPI fields

### Pattern-Based Detection (hld/store/rpi_detector.go)
**DetectRPIStage function:**
- **Weighted regex patterns**: 5 stages, each with multiple patterns (weight 1-2)
- **Recency analysis**: Last 10 events analyzed for stage signals
- **Minimum threshold**: Requires >= 5 events to avoid noise
- **Transition thresholds**:
  - Forward progression (research → plan → implement): 1.5x score required
  - Backward regression: 2.0x score required
- **Stage order preservation**: research(0), plan(1), implement(2), review(3), complete(4)

**Pattern examples:**
- Research: "what is", "read file", "analyze", "explain"
- Plan: "PLAN.md", "should we", "design", "step 1"
- Implement: "create file", "git commit", "completed task"
- Review: "verify", "does it work", "run test"
- Complete: "all done", "shipped", "successfully complete"

### Store Methods (hld/store/sqlite.go)
**UpdateRPIStage(sessionID, stage, source):**
- Validates stage and source values
- Direct SQL UPDATE with both columns

**DetectAndUpdateRPIStage(sessionID):**
- Checks current source — if "manual", returns current stage without detection
- Fetches session conversation events
- Calls DetectRPIStage with current stage
- Updates only if stage changed
- Returns detected stage

### HTTP API (hld/api/handlers/rpi.go)
Three endpoints following Phase 5 gin handler patterns:

**PUT /sessions/:id/rpi-stage** - Manual override
- Request: `{"stage": "plan"}`
- Sets source = "manual"
- Validates stage value
- Response: `{"success": true, "stage": "plan", "source": "manual"}`

**POST /sessions/:id/rpi-stage/detect** - Auto-detect trigger
- No request body
- Calls DetectAndUpdateRPIStage
- Respects manual overrides
- Response: `{"success": true, "stage": "implement"}`

**POST /sessions/:id/rpi-stage/reset** - Reset to auto
- Resets source to "auto"
- Triggers immediate detection
- Response: `{"success": true, "stage": "research", "source": "auto"}`

## Task Breakdown

| Task | Name | Status | Commit | Duration |
|------|------|--------|--------|----------|
| 1 | Migration 27 + Store Methods | ✅ Complete | ddef36cf | ~120s |
| 2 | HTTP Handlers + Routes | ✅ Complete | 985d5b25 | ~120s |

## Deviations from Plan

None - plan executed exactly as written.

## Verification Results

All verification steps passed:

✅ `go build -tags="fts5" ./...` - Compiles without errors
✅ `go vet -tags="fts5" ./...` - No issues
✅ `go test -tags="fts5" ./... -count=1` - All tests pass
✅ hld/store/rpi_detector.go exists with DetectRPIStage exported
✅ hld/api/handlers/rpi.go exists with 3 handler methods
✅ Session struct has RPIStage and RPIStageSource fields
✅ ConversationStore interface has UpdateRPIStage and DetectAndUpdateRPIStage methods
✅ Migration 27 adds rpi_stage/rpi_stage_source columns with CHECK constraints
✅ All 7 Session SELECT/Scan sites updated

## Technical Implementation

### Manual Override Flow
```
User → PUT /sessions/:id/rpi-stage {"stage": "plan"}
  → UpdateRPIStage(sessionID, "plan", "manual")
  → UPDATE sessions SET rpi_stage='plan', rpi_stage_source='manual'
  → Response: {"success": true, "stage": "plan", "source": "manual"}
```

### Auto-Detection Flow
```
Background/Trigger → POST /sessions/:id/rpi-stage/detect
  → DetectAndUpdateRPIStage(sessionID)
    → SELECT rpi_stage, rpi_stage_source WHERE id=?
    → IF source = 'manual': return current stage (no detection)
    → ELSE: GetSessionConversation(sessionID)
      → DetectRPIStage(events, currentStage)
        → Score each stage via regex pattern matching
        → Apply 1.5x/2x transition thresholds
        → Return highest scoring stage
      → IF stage changed: UpdateRPIStage(sessionID, newStage, "auto")
  → Response: {"success": true, "stage": "implement"}
```

### Reset Flow
```
User → POST /sessions/:id/rpi-stage/reset
  → UpdateRPIStage(sessionID, "research", "auto")  # Clear manual override
  → DetectAndUpdateRPIStage(sessionID)             # Immediate re-detection
  → Response: {"success": true, "stage": "plan", "source": "auto"}
```

## Next Phase Readiness

**Phase 6 Plan 2 dependencies met:**
✅ Backend RPI stage tracking functional
✅ HTTP API endpoints available for UI integration
✅ DetectRPIStage can be called from frontend via POST /detect
✅ Manual override protection prevents unwanted stage changes

**Outstanding for Plan 2 (Frontend UI):**
- SessionDetail UI component needs RPI badge
- Stage selector dropdown for manual override
- Auto-detect trigger button
- Visual stage progression indicator
- WebSocket/SSE integration for real-time updates (optional)

## Self-Check: PASSED

✅ FOUND: hld/store/rpi_detector.go
✅ FOUND: hld/api/handlers/rpi.go
✅ FOUND commit: ddef36cf
✅ FOUND commit: 985d5b25

All key files exist, all commits recorded in git history.
