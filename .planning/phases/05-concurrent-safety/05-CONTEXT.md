# Phase 5: Concurrent Safety - Context

**Gathered:** 2026-02-12
**Status:** Ready for planning

<domain>
## Phase Boundary

Multiple CLI sessions can launch simultaneously without corrupting shared state. Covers file locking on JSON settings, environment variable isolation between sessions, database migration for cli_backend column, and structured launch error types. Error UI, health checks, and user communication are separate phases.

</domain>

<decisions>
## Implementation Decisions

### Lock contention behavior
- Retry with exponential backoff (up to ~2s) when file lock is held, then fail
- On timeout, show specific lock error: "Settings file locked by another session. Try again or check for stale processes."
- Auto-clean stale locks: if lock holder PID is dead, break the lock and proceed
- Lock scope: release immediately after write completes — don't hold through CLI launch

### Error detail level
- Typed Go struct: LaunchError with Category, Message, Path, Recovery, Metadata fields
- Rich metadata on errors: include binary path checked, env context, OS info for debugging
- Phase 6 (Error Visibility) can selectively expose fields to the UI
- Error categories as defined in requirements: binary_not_found, permission_denied, start_failed, config_invalid

### Migration strategy
- Auto-migrate on daemon startup — zero friction, users never run a separate command
- Log what changed: "Backfilled N sessions to cli_backend='claude'" in daemon log
- On migration failure: start in degraded mode with error logged, don't refuse to start
- Default backend for new sessions: configurable via env var (e.g., HUMANLAYER_DEFAULT_BACKEND), defaulting to 'claude'
- cli_backend column should store arbitrary string values (not enum) — future backends coming

### Claude's Discretion
- Recovery hint content and whether to include them in LaunchError
- Error type package location (shared package vs launcher package)
- Exact backoff timing and jitter for lock retries
- Lock file format and location

</decisions>

<specifics>
## Specific Ideas

- Future backends planned: Baseten, OpenRouter — design cli_backend as a flexible string field, not a two-option type
- Configurable default backend suggests a config/env pattern already exists in hld — follow that pattern

</specifics>

<deferred>
## Deferred Ideas

- Baseten backend support — future milestone
- OpenRouter backend support — future milestone

</deferred>

---

*Phase: 05-concurrent-safety*
*Context gathered: 2026-02-12*
