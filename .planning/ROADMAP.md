# Roadmap: CodeLayer

## Milestones

- SHIPPED **v1.0 CodeLayer Improvement** — Phases 1-4 (shipped 2026-02-07)
- ACTIVE **v1.1 Gemini CLI Backend** — Phases 5-8 (started 2026-02-12)

## Phases

<details>
<summary>SHIPPED v1.0 CodeLayer Improvement (Phases 1-4) — SHIPPED 2026-02-07</summary>

- [x] Phase 1: Session Deletion Reliability (3/3 plans) — completed 2026-02-07
- [x] Phase 2: UI State & Timing Polish (1/1 plan) — completed 2026-02-07
- [x] Phase 3: Multi-Directory Draft Sessions (1/1 plan) — completed 2026-02-07
- [x] Phase 4: Shared Command Discovery (2/2 plans) — completed 2026-02-07

</details>

---

## v1.1 Gemini CLI Backend (Phases 5-8)

**Goal:** Harden Gemini CLI backend integration for production readiness

**Coverage:** 14 requirements (SAFE-01 through UX-03)

**Dependency chain:** Concurrent Safety → Error Visibility → Health Checks → User Communication

### Phase 5: Concurrent Safety

**Goal:** Multiple sessions can launch simultaneously without corrupting shared state

**Dependencies:** None (foundation phase)

**Requirements:** SAFE-01, SAFE-02, SAFE-03

**Plans:** 2 plans

Plans:
- [x] 05-01-PLAN.md — File locking for settings writes + minimal env construction for subprocess isolation
- [x] 05-02-PLAN.md — Database migration backfill for cli_backend + LaunchError struct for typed errors

**Success Criteria:**
1. Two Gemini sessions launched within 100ms of each other both succeed with correct MCP registration
2. Session environment variables remain isolated—launching session B while session A runs does not leak HUMANLAYER_SESSION_ID between them
3. Existing sessions in database show cli_backend='claude' after migration, new sessions default to 'claude' when backend unspecified
4. Launch failures return structured errors with categories (binary_not_found, permission_denied, start_failed, config_invalid) that downstream code can handle programmatically

**Status:** Complete (2026-02-12)

---

### Phase 6: Error Visibility

**Goal:** Users see actionable error messages when launches fail, dropped events surface as warnings

**Dependencies:** Phase 5 (requires LaunchError types)

**Requirements:** ERR-01, ERR-02, ERR-03, ERR-04

**Plans:** 2 plans

Plans:
- [x] 06-01-PLAN.md — LaunchError extraction in API handlers + dropped event tracking in stream parsers
- [x] 06-02-PLAN.md — Actionable error toasts in frontend + dropped event warning badge in StatusBar

**Success Criteria:**
1. Launching Gemini when binary not installed shows error toast with installation command: "Install with: npm install -g @google/generative-ai-cli"
2. Stream parser dropping 3 malformed events shows warning badge in session UI: "3 events could not be parsed"
3. Buffer overflow error logs include context: last successful event type, session ID, and current working directory
4. Permission denied error on binary shows recovery steps: "File exists but not executable. Run: chmod +x /path/to/gemini"

**Status:** Complete (2026-02-12)

---

### Phase 7: Multi-Backend Health

**Goal:** Health endpoint accurately reflects availability of both Claude and Gemini backends

**Dependencies:** Phase 6 (requires error categorization for health status)

**Requirements:** HLTH-01, HLTH-02, HLTH-03, HLTH-04

**Plans:** 2 plans

Plans:
- [x] 07-01-PLAN.md — OpenAPI schema + codegen + Gemini timeout + SessionManager GetHealthStatus with cached multi-backend checks
- [x] 07-02-PLAN.md — GetHealth handler rewrite + multi-backend tests + frontend unavailable status support

**Success Criteria:**
1. GET /api/v1/health returns status "ok" when both backends available, "degraded" when one missing, "unavailable" when both missing
2. Health response includes version for each available backend: "claude": "1.2.3", "gemini": "0.5.1"
3. Removing Gemini binary and calling health endpoint shows degraded status within 10 seconds (cache TTL)
4. Health check with one backend taking >5s to respond doesn't block entire endpoint—cached result used, status reported as "degraded" during timeout

**Status:** Complete (2026-02-12)

---

### Phase 8: User Communication

**Goal:** Users understand backend differences and get helpful guidance when selected backend unavailable

**Dependencies:** Phase 7 (requires health checks for auto-fallback)

**Requirements:** UX-01, UX-02, UX-03

**Plans:** 2 plans

Plans:
- [ ] 08-01-PLAN.md — useBackendHealth hook + BackendWarningModal + AutoFallbackModal components
- [ ] 08-02-PLAN.md — DraftLauncherForm integration with inline status, warning modal, and auto-fallback

**Success Criteria:**
1. Draft form shows red "unavailable" status next to Gemini dropdown option before user attempts launch
2. Switching from Claude to Gemini shows warning modal: "Some features may differ between backends. Continue?"
3. Launching Claude when binary not found shows auto-fallback modal: "Claude not found. Try Gemini?" with explanation of differences

**Status:** In Progress

---

## Progress

| Phase | Milestone | Plans Complete | Status | Completed |
|-------|-----------|----------------|--------|-----------|
| 1. Session Deletion Reliability | v1.0 | 3/3 | Complete | 2026-02-07 |
| 2. UI State & Timing Polish | v1.0 | 1/1 | Complete | 2026-02-07 |
| 3. Multi-Directory Draft Sessions | v1.0 | 1/1 | Complete | 2026-02-07 |
| 4. Shared Command Discovery | v1.0 | 2/2 | Complete | 2026-02-07 |
| 5. Concurrent Safety | v1.1 | 2/2 | Complete | 2026-02-12 |
| 6. Error Visibility | v1.1 | 2/2 | Complete | 2026-02-12 |
| 7. Multi-Backend Health | v1.1 | 2/2 | Complete | 2026-02-12 |
| 8. User Communication | v1.1 | 0/2 | In Progress | — |

**v1.1 Progress:** 79% (11/14 requirements complete)

---

## Coverage Validation

All 14 v1.1 requirements mapped to phases:

| Requirement | Phase | Category |
|-------------|-------|----------|
| SAFE-01 | Phase 5 | Concurrent Safety |
| SAFE-02 | Phase 5 | Concurrent Safety |
| SAFE-03 | Phase 5 | Concurrent Safety |
| ERR-01 | Phase 6 | Error Handling |
| ERR-02 | Phase 6 | Error Handling |
| ERR-03 | Phase 6 | Error Handling |
| ERR-04 | Phase 6 | Error Handling |
| HLTH-01 | Phase 7 | Health Reporting |
| HLTH-02 | Phase 7 | Health Reporting |
| HLTH-03 | Phase 7 | Health Reporting |
| HLTH-04 | Phase 7 | Health Reporting |
| UX-01 | Phase 8 | Frontend UX |
| UX-02 | Phase 8 | Frontend UX |
| UX-03 | Phase 8 | Frontend UX |

**Coverage:** 14/14 requirements mapped (100%)

---

*Last updated: 2026-02-13 (Phase 8 planned)*
*Next: /gsd:execute-phase 8*
