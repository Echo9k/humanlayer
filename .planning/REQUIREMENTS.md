# Requirements: CodeLayer v1.1 Gemini CLI Backend

**Defined:** 2026-02-12
**Core Value:** The brainstorming loop — users can iterate on ideas with AI across multiple rounds until the concept is polished and ready to implement.

## v1.1 Requirements

Requirements for Gemini CLI backend hardening. Each maps to roadmap phases.

### Concurrent Safety

- [ ] **SAFE-01**: Settings file writes use file locking to prevent corruption during concurrent session launches
- [ ] **SAFE-02**: Session launches use minimal environment construction (PATH/HOME/USER only) to prevent variable leakage
- [ ] **SAFE-03**: Database migration backfills cli_backend='claude' for existing NULL rows

### Error Handling

- [ ] **ERR-01**: Launch failures use structured error types with categories (binary_not_found, permission_denied, start_failed, config_invalid)
- [ ] **ERR-02**: Error messages include actionable recovery steps with installation commands for missing backends
- [ ] **ERR-03**: Stream parser tracks dropped event count and surfaces warning when events are lost
- [ ] **ERR-04**: Buffer overflow errors include context about last successful event and session info

### Health Reporting

- [ ] **HLTH-01**: Health endpoint reports availability status for both Claude and Gemini backends
- [ ] **HLTH-02**: Health response includes version information for each available backend
- [ ] **HLTH-03**: System degrades gracefully — reports degraded (not failed) when one backend unavailable
- [ ] **HLTH-04**: Health checks use caching (10s TTL) to prevent version check timeouts

### Frontend UX

- [ ] **UX-01**: Draft form shows backend availability status before user attempts launch
- [ ] **UX-02**: Backend switching shows warning about potential feature differences
- [ ] **UX-03**: Auto-fallback modal offers to switch backend when selected backend is unavailable

## Future Requirements

Deferred to v1.2+. Tracked but not in current roadmap.

### Configuration

- **CFG-01**: Backend-specific configuration UI for custom binary paths
- **CFG-02**: Health check dashboard (dedicated settings page)

### Advanced

- **ADV-01**: Proactive health monitoring with background polling
- **ADV-02**: Session migration between backends
- **ADV-03**: Advanced diagnostics (PATH contents, binary permissions)

## Out of Scope

| Feature | Reason |
|---------|--------|
| Automatic backend selection | Unpredictable behavior, user confusion about which CLI ran |
| Real-time mid-session switching | Incompatible session state formats, different tool capabilities |
| Deep binary validation (feature detection) | Expensive startup checks, false negatives, version-specific fragility |
| Unified abstraction over all backends | Lowest-common-denominator features, hides backend-specific strengths |
| Additional providers beyond Gemini | One expansion at a time — validate pattern before adding more |

## Traceability

Which phases cover which requirements. Updated during roadmap creation.

| Requirement | Phase | Status |
|-------------|-------|--------|
| SAFE-01 | Phase 5 | Pending |
| SAFE-02 | Phase 5 | Pending |
| SAFE-03 | Phase 5 | Pending |
| ERR-01 | Phase 6 | Pending |
| ERR-02 | Phase 6 | Pending |
| ERR-03 | Phase 6 | Pending |
| ERR-04 | Phase 6 | Pending |
| HLTH-01 | Phase 7 | Pending |
| HLTH-02 | Phase 7 | Pending |
| HLTH-03 | Phase 7 | Pending |
| HLTH-04 | Phase 7 | Pending |
| UX-01 | Phase 8 | Pending |
| UX-02 | Phase 8 | Pending |
| UX-03 | Phase 8 | Pending |

**Coverage:**
- v1.1 requirements: 14 total
- Mapped to phases: 14
- Unmapped: 0

---
*Requirements defined: 2026-02-12*
*Last updated: 2026-02-12 after roadmap creation*
