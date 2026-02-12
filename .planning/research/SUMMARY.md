# Project Research Summary

**Project:** Gemini CLI Integration Hardening
**Domain:** Multi-backend AI coding session manager
**Researched:** 2026-02-12
**Confidence:** HIGH

## Executive Summary

CodeLayer is a multi-backend CLI session management platform that needs production hardening for its newly-added Gemini CLI integration. The system already has working Gemini support (stream parsing, MCP registration, session routing), but lacks the error handling, health reporting, and concurrent access safeguards required for production use. Research reveals that the core integration pattern is sound—following the same dual-client architecture as Claude Code—but seven critical pitfalls threaten reliability in concurrent environments.

The recommended approach is a four-phase hardening roadmap focusing on: (1) concurrent access safety for shared resources (JSON settings files, database migrations, environment isolation), (2) observability and error transparency (dropped events, structured errors, buffer overflows), (3) multi-backend health reporting, and (4) user communication about backend differences. This is an integration hardening project, not a greenfield build, so emphasis is on testing error paths, adding guardrails to existing code, and surfacing failures that currently fail silently.

Key risks are concurrent session launches corrupting shared state (settings files, environment variables), and health checks giving false positives that waste user time. Both are preventable with file locking patterns and health endpoint expansion—standard patterns with established solutions in the Go ecosystem.

## Key Findings

### Recommended Stack

The existing stack is already complete—no new dependencies needed. Go 1.24 stdlib provides all necessary tools (testing improvements like T.Context(), bufio.Scanner for stream parsing, os/exec for process management), and testify/assert + go.uber.org/mock are already in use across the codebase.

**Core technologies:**
- **testify v1.11.1+**: Assertion and mocking framework — already in hld/go.mod, provides readable test failures and testify/mock for dependency mocking
- **Go 1.24+ stdlib testing**: Test execution with T.Context() for automatic cancellation, T.Chdir() for working directory management — already using Go 1.24 in hld
- **bufio.Scanner with 10MB buffer**: Stream JSON parsing — already implemented in geminicli-go/client.go:158, handles large tokens effectively

**Critical finding:** No new libraries should be added. Avoid testcontainers-go (overkill for CLI testing), jstream (stdlib Scanner sufficient), and Ginkgo/Gomega (inconsistent with testify patterns).

### Expected Features

Research identifies six table stakes features users expect, six competitive differentiators, and clear anti-features to avoid.

**Must have (table stakes):**
- Health/availability reporting per backend — users need to know why launch failed before attempting
- Clear error messages when backend unavailable — show what's missing + how to install
- Visual indicator of selected backend status — real-time feedback prevents wasted draft creation effort
- Backend version reporting — troubleshooting requires version info
- Graceful degradation when one backend down — if Claude fails, Gemini sessions should still work
- Error recovery suggestions — installation commands in error messages

**Should have (competitive):**
- Auto-fallback on launch failure — "Claude not found. Try Gemini?" modal pattern from Git SSH/HTTPS fallback
- Backend-specific configuration UI — per-backend custom paths, model defaults (extend existing Claude path config)
- Health check dashboard — unified status view for both backends with versions
- Proactive health monitoring — poll availability, notify when binary installed/removed (VS Code language server pattern)

**Defer (v2+):**
- Session migration between backends — "Rerun this session with Gemini" requires complex state export/import
- Advanced diagnostics — PATH contents, binary permissions, detailed reports

**Anti-features (commonly requested but problematic):**
- Automatic backend selection — unpredictable behavior, user confusion
- Real-time mid-session switching — incompatible session state
- Deep binary validation (feature detection) — expensive, fragile, version-specific
- Unified abstraction over all backends — lowest-common-denominator loses backend strengths

### Architecture Approach

The architecture is already correct: dual clients (Claude + Gemini) with lazy initialization and double-check locking, stream adapter converting Gemini events to claudecode.StreamEvent format, session manager routing launches to correct backend. Hardening focuses on three integration points.

**Major components:**
1. **geminicli.Client** — CLI process lifecycle, stream parsing with 10MB buffer, already handles stderr capture and isClosedPipeError checks
2. **session.Manager** — Backend routing with lazy client initialization, needs structured error wrapping at lines 571 and 585
3. **api.SessionHandlers** — Health aggregation (currently Claude-only at sessions.go:1500, needs expansion to both backends), error formatting
4. **session.LaunchError (NEW)** — Structured error propagation with categories: binary_not_found, binary_not_executable, start_failed, config_invalid

**Key pattern:** Re-exec testing for subprocess behavior—test binary spawns itself as subprocess to emulate CLI, avoiding dependency on actual gemini binary. Proven in Go stdlib tests, enables testing crashes, permission errors, malformed output without external dependencies.

### Critical Pitfalls

Seven critical pitfalls identified from code analysis, each with clear prevention strategies.

1. **JSON Settings File Corruption via Concurrent Writes** — Multiple sessions racing to update ~/.gemini/settings.json corrupt file. Prevention: file locking before read-modify-write or atomic rename pattern. Warning signs: "MCP server disappeared", JSON parse errors, empty settings file.

2. **Stream Parsing Silently Drops Malformed Events** — Parser logs malformed JSON at DEBUG level and continues. Users see incomplete output without knowing events were dropped. Prevention: count dropped events, surface warning in UI ("3 events could not be parsed"). Show warning badge when droppedEvents > 0.

3. **Environment Variable Leakage Between Concurrent Sessions** — Using os.Environ() as baseline copies current process environment. If sessions overlap, HUMANLAYER_SESSION_ID leaks across sessions. Prevention: build minimal env from scratch with only PATH/HOME/USER, never use os.Setenv().

4. **Health Check False Positive (Claude Available, Gemini Ignored)** — /api/v1/health only checks Claude availability. When users select Gemini, sessions fail but health reports "ok". Prevention: check all configured backends, aggregate status (ok if at least one available, degraded if any missing).

5. **Database Migration Doesn't Prevent NULL Backend on Existing Sessions** — ALTER TABLE ADD COLUMN DEFAULT only applies to new inserts. Existing rows have cli_backend = NULL. Prevention: backfill in migration with UPDATE sessions SET cli_backend = 'claude' WHERE cli_backend IS NULL.

6. **Buffer Overflow with Large Streaming Events** — Scanner has 10MB limit. Exceeding it sets bufio.ErrTooLong but error doesn't explain which event caused issue. Prevention: log buffer overflow details with last successful event type and session context.

7. **User Confusion from Backend-Specific Behavior Differences** — Claude and Gemini have different tool sets, MCP support levels, error messages. Users switch and report bugs that are expected differences. Prevention: capability detection API, UI warning when switching ("Some features may differ between backends").

## Implications for Roadmap

Based on research, suggested phase structure:

### Phase 1: Foundation - Concurrent Safety
**Rationale:** Must fix race conditions before testing concurrent scenarios. Corruption of shared state (settings files, database, environment) would cascade into other phases' testing.

**Delivers:** Safe concurrent session launches without state corruption

**Addresses:**
- File locking for ~/.gemini/settings.json writes (Pitfall 1)
- Minimal environment construction to prevent variable leakage (Pitfall 3)
- Database migration backfill for cli_backend column (Pitfall 5)
- Structured error types (LaunchError) for error propagation

**Files:**
- NEW: hld/session/errors.go (LaunchError types)
- MODIFY: geminicli-go/setup.go (add file locking to EnsureCodelayerMCPRegistered)
- MODIFY: hld/session/manager.go:571,585 (wrap errors with LaunchError)
- MODIFY: hld/store/sqlite.go (migration 29 with backfill)

**Avoids:** All race condition pitfalls (1, 3, 5) must be fixed here before concurrent testing

**Research flag:** ✅ Standard patterns (file locking, environment isolation) — well-documented, skip deep research

### Phase 2: Observability - Error Visibility
**Rationale:** Once concurrent safety is ensured, add observability to detect issues before users encounter them. Makes invisible failures visible.

**Delivers:** User-facing error messages with recovery steps, dropped event tracking

**Addresses:**
- Dropped event counting and UI warnings (Pitfall 2)
- Buffer overflow error logging with context (Pitfall 6)
- Error messages include installation commands
- Stream parsing robustness tests with malformed JSON, large events
- Frontend status indicators showing backend availability

**Uses:**
- Testify for unit tests of error categorization logic
- Re-exec pattern for subprocess integration tests
- Existing structured logging framework (slog)

**Files:**
- NEW: geminicli-go/stream_adapter_test.go (stream parsing edge case tests)
- MODIFY: geminicli-go/client.go (add StreamStats to track dropped events)
- MODIFY: humanlayer-wui/src/components/internal/SessionDetail (warning badge for dropped events)
- NEW: geminicli-go/client_test.go TestHelperProcess (re-exec pattern)

**Implements:**
- Frontend status indicators showing backend availability before launch attempt
- Error messages with recovery steps ("Install with: npm install -g @google/generative-ai-cli")

**Research flag:** ✅ Standard patterns — Go error handling, scanner buffer tuning already proven

### Phase 3: Multi-Backend Health
**Rationale:** Health endpoint expansion builds on error infrastructure from Phase 2. Structured errors enable detailed health reporting per backend.

**Delivers:** Accurate health checks reflecting actual backend availability

**Addresses:**
- Health endpoint checks both Claude and Gemini (Pitfall 4)
- Backend version reporting via API
- Graceful degradation when one backend unavailable
- Health response aggregation pattern (ok/degraded/unavailable)

**Files:**
- MODIFY: hld/api/handlers/sessions.go:1500 (GetHealth checks both backends)
- MODIFY: hld/api/openapi.yaml (add dependencies structure to health response)
- REGENERATE: hld/api/server.gen.go
- NEW: hld/api/handlers/sessions_test.go multi-backend health scenarios

**Implements:**
- Backend health caching (10s TTL) to prevent version check timeouts
- BackendHealth struct with Available/Path/Version/Error fields
- Status calculation: ok if at least one available, degraded if any missing

**Research flag:** ✅ Standard patterns — Go health check libraries (alexliesenfeld/health) show aggregation approach

### Phase 4: User Communication
**Rationale:** Last phase because it depends on stable health checks (Phase 3) and clear error messages (Phase 2). User-facing polish once technical foundation is solid.

**Delivers:** Clear communication about backend differences and limitations

**Addresses:**
- Backend capability detection API (Pitfall 7)
- UI warnings when switching backends
- Feature flags based on backend (e.g., proxy not supported for Gemini)
- Auto-fallback modal offering to switch backend on launch failure

**Files:**
- NEW: hld/session/capabilities.go (GetBackendCapabilities function)
- MODIFY: humanlayer-wui/src/components/internal/SessionDetail/DraftLauncherForm.tsx (backend switching warning)
- NEW: humanlayer-wui/src/components/internal/BackendFallbackModal.tsx (auto-fallback UI)

**Implements:**
- BackendCapabilities struct: SupportsMCP, SupportsProxy, SupportedToolNames, MaxBufferSize
- Modal: "Claude not found. Try Gemini?" with explanation of differences
- Validation: return error if gemini + proxy mode enabled

**Research flag:** ✅ Standard patterns — UX patterns from Docker Desktop, VS Code, kubectl contexts well-documented

### Phase Ordering Rationale

- **Concurrent safety first:** Can't test multi-backend scenarios if race conditions corrupt state. File locking and environment isolation are foundational.
- **Observability second:** Once state is safe, make errors visible. Dropped events, buffer overflows, launch failures must surface before health checks can report accurately.
- **Health checks third:** Health endpoint depends on error categorization (Phase 2) to report meaningful status. Can't report "Gemini unavailable due to permission denied" without structured errors.
- **User communication last:** Polish layer built on technical foundation. Auto-fallback modal requires health checks, capability detection requires error messages.

**Dependency chain:** Phase 1 (safe state) → Phase 2 (visible errors) → Phase 3 (accurate health) → Phase 4 (user polish)

**Cannot parallelize:** Each phase depends on previous. Attempting concurrent work risks rewriting Phase 2 error handling when Phase 1 race conditions appear.

### Research Flags

Phases with standard patterns (skip research-phase):
- **Phase 1:** File locking is standard Go pattern (flock, atomic rename), environment isolation documented in os/exec
- **Phase 2:** Re-exec test pattern proven in Go stdlib, bufio.Scanner buffer tuning well-understood
- **Phase 3:** Health check aggregation follows alexliesenfeld/health library pattern
- **Phase 4:** UX patterns for backend switching established (Docker Desktop, kubectl contexts)

**All phases skip deep research.** This is integration hardening with established patterns, not greenfield innovation.

## Confidence Assessment

| Area | Confidence | Notes |
|------|------------|-------|
| Stack | HIGH | No new dependencies needed, existing stack complete. Verified testify v1.11.1 and Go 1.24 in hld/go.mod. |
| Features | HIGH | Based on existing codebase analysis + verified industry patterns (Docker Desktop, VS Code, Git fallback). Table stakes vs differentiators clear. |
| Architecture | HIGH | Integration points identified via code review. Re-exec test pattern documented in Go stdlib. Health aggregation follows multiple Go libraries. |
| Pitfalls | HIGH | Seven pitfalls derived from actual code analysis (manager.go:571, sessions.go:1500, client.go:158) cross-referenced with known concurrent access issues. |

**Overall confidence:** HIGH

This is not a research-heavy project. The architecture is proven (working Claude Code integration serves as blueprint), the tools are already in the stack, and the patterns are standard Go practices. Confidence is high because research validates existing approach rather than exploring unknown territory.

### Gaps to Address

**Performance tuning needs validation during implementation:**
- Health check cache TTL (recommended 10s) should be tuned based on actual version check latency. If version checks are <50ms, shorter TTL (5s) may be better. If >200ms, longer TTL (30s) prevents timeouts. Measure claude --version and gemini --version execution time in development.
- Scanner buffer size (10MB) is generous, but upper bound should be verified with real-world Gemini output. Consider load testing with file operations that include large file contents.
- File lock contention under high load (>10 concurrent launches) needs load testing. May need lock timeout to prevent deadlocks.

**User behavior unknown:**
- How often do users actually switch backends? If rare, auto-fallback modal has low ROI.
- What's the split between Claude-only, Gemini-only, and mixed usage? Affects health check priority.
- Which error categories are most common? Affects error message priority.

**Gemini CLI evolution:**
- Gemini CLI is still maturing. Stream-json format may add new event types not yet in adapter (would trigger unknown type warnings from Phase 2).
- MCP support level in Gemini vs Claude unclear from documentation (needs runtime testing).
- Tool names and capabilities may change (capability detection in Phase 4 handles this).

**Mitigation:** All gaps have clear discovery mechanisms (load testing, telemetry, runtime verification). None block starting Phase 1. Health cache TTL can be tuned in Phase 3, user behavior observed post-launch, Gemini evolution handled by unknown event warnings.

## Sources

### Primary (HIGH confidence)
- **Existing codebase analysis** — geminicli-go/client.go, hld/session/manager.go, hld/api/handlers/sessions.go, hld/store/sqlite.go (actual implementation patterns)
- [Go 1.24 Release Notes](https://go.dev/doc/go1.24) — Testing improvements (T.Context, T.Chdir, synctest)
- [alexliesenfeld/health](https://github.com/alexliesenfeld/health) — Health check aggregation pattern
- [Re-exec testing Go subprocesses](https://rednafi.com/go/test-subprocesses/) — Subprocess test pattern
- [Go bufio package](https://pkg.go.dev/bufio) — Scanner buffer sizing and limits
- [Go os/exec package](https://pkg.go.dev/os/exec) — LookPath and Command error handling

### Secondary (MEDIUM confidence)
- [Docker Desktop Release Notes](https://docs.docker.com/desktop/release-notes/) — Multi-backend status indicators (Kubernetes, containerd)
- [VS Code Language Server Guide](https://code.visualstudio.com/api/language-extensions/language-server-extension-guide) — Server unavailability UX patterns
- [HCP Terraform Health Assessments](https://developer.hashicorp.com/terraform/cloud-docs/workspaces/health) — Dependency health reporting with per-dependency status
- [Error Handling Backends to Frontend](https://thenewstack.io/error-handling-from-backends-to-the-frontend/) — Toast notifications, retry patterns (2026)
- [GitHub SSH Workaround](https://www.scivision.dev/github-status-ssh-workaround) — Protocol fallback patterns
- [Kubectl Context Switching](https://spacelift.io/blog/kubectl-get-context) — Backend selection UX patterns

### Tertiary (LOW confidence, needs validation)
- [Gemini CLI Documentation](https://geminicli.com/docs/) — Official docs for output format (sparse, may be outdated)
- [High-performance JSON parsing in Go](https://www.cockroachlabs.com/blog/high-performance-json-parsing/) — Buffer sizing guidance (general advice, not Gemini-specific)

---
*Research completed: 2026-02-12*
*Ready for roadmap: yes*
