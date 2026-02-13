---
phase: 05-concurrent-safety
plan: 01
subsystem: cli-clients
tags: [concurrency, file-locking, environment-isolation]
dependency_graph:
  requires: []
  provides:
    - safe-concurrent-settings-writes
    - isolated-subprocess-environments
  affects:
    - geminicli-go
    - claudecode-go
tech_stack:
  added:
    - github.com/gofrs/flock@v0.13.0
    - github.com/cenkalti/backoff/v4@v4.3.0
  patterns:
    - exponential-backoff-retry
    - stale-lock-detection
    - minimal-environment-construction
key_files:
  created:
    - geminicli-go/setup.go
    - geminicli-go/setup_test.go
    - geminicli-go/client.go
    - geminicli-go/client_test.go
    - geminicli-go/go.mod
    - geminicli-go/go.sum
  modified:
    - claudecode-go/client.go
    - hld/session/manager.go
decisions:
  - lock-file-location: Adjacent to settings.json (path + ".lock")
  - backoff-parameters: 50ms initial, 500ms max, 2s timeout
  - stale-detection: PID-based with 30s fallback
  - lock-scope: Released immediately after write, not held during CLI launch
  - minimal-env-vars: PATH, HOME, USER, TERM only + session-specific
metrics:
  duration_minutes: 3.2
  tasks_completed: 2
  tests_added: 5
  files_modified: 8
  commits: 4
  deviations: 2
completed: 2026-02-13
---

# Phase 05 Plan 01: Concurrent Safety for Settings and Environment

**One-liner:** File locking with exponential backoff and stale detection for Gemini settings writes, plus minimal environment construction to prevent variable leakage between concurrent sessions.

## Overview

Made concurrent session launches safe by adding file locking to Gemini settings writes (preventing JSON corruption) and replacing os.Environ() with minimal environment construction in both CLI clients (preventing HUMANLAYER_SESSION_ID leakage).

## Tasks Completed

### Task 1: File Locking for Settings Writes

**Commit:** `35621914`

Added gofrs/flock and cenkalti/backoff/v4 dependencies to geminicli-go. Implemented three-function locking system:

1. **lockSettingsFile**: Acquires lock with exponential backoff (50ms-500ms, 2s timeout), detects and cleans stale locks
2. **isLockStale**: PID-based detection with 30s age fallback
3. **writePIDToLockFile**: Writes current PID for stale detection

Updated writeGeminiSettings to acquire lock before write and release immediately after (not held during CLI launch per user decision).

**Tests added:**
- TestConcurrentSettingsWrite: 10 goroutines produce valid JSON
- TestStaleLockCleanup: Auto-removes orphaned locks
- TestLockReleasedAfterWrite: Verifies lock not held after write

### Task 2: Minimal Environment Construction

**Commit:** `ea548be0`

Added buildMinimalEnv function to both claudecode-go/client.go and geminicli-go/client.go (duplicated since separate Go modules). Function builds environment from scratch with only:
- PATH, HOME, USER, TERM from current environment
- Session-specific variables from config.Env map

Replaced os.Environ() calls in both Launch() functions with buildMinimalEnv(config.Env). ALWAYS sets cmd.Env (even when config.Env is nil) to prevent Go from inheriting parent's full environment.

**Tests added:**
- TestBuildMinimalEnv: Verifies essential vars + session vars present
- TestBuildMinimalEnvIsolation: Proves arbitrary env vars don't leak

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Read-during-write race condition**
- **Found during:** Task 1 verification
- **Issue:** readGeminiSettings didn't acquire lock, allowing reads during writes causing "unexpected end of JSON input" errors in TestConcurrentSettingsWrite
- **Fix:** Added lock acquisition to readGeminiSettings with 1s timeout before reading file
- **Files modified:** geminicli-go/setup.go
- **Commit:** `58f8efac`

**2. [Rule 1 - Bug] Missing runtime import**
- **Found during:** Final verification
- **Issue:** hld/session/manager.go used runtime.GOOS and runtime.GOARCH without importing runtime package, blocking hld compilation
- **Fix:** Added runtime import to package imports
- **Files modified:** hld/session/manager.go
- **Commit:** `fafed397`

## Verification Results

All verification steps passed:

```bash
✓ cd geminicli-go && go test ./... -v -run "TestConcurrent|TestStaleLock|TestLockReleased"
  - TestConcurrentSettingsWrite: PASS (ran 5 times, all passed)
  - TestStaleLockCleanup: PASS
  - TestLockReleasedAfterWrite: PASS

✓ cd geminicli-go && go test ./... -v -run "TestBuildMinimalEnv"
  - TestBuildMinimalEnv: PASS
  - TestBuildMinimalEnvIsolation: PASS

✓ cd claudecode-go && go build ./...
✓ cd geminicli-go && go build ./...
✓ cd hld && go build ./...

✓ No os.Environ() calls remain in claudecode-go/client.go or geminicli-go/client.go
```

## Success Criteria Met

- [x] File locking with exponential backoff (50ms initial, 500ms max, 2s timeout) protects concurrent settings.json writes
- [x] Stale lock detection via PID check auto-cleans orphaned locks from crashed processes
- [x] Lock released immediately after write (not held during CLI launch)
- [x] Both CLI clients use minimal env (PATH/HOME/USER/TERM only + session vars)
- [x] os.Environ() removed from all subprocess launch paths
- [x] All new tests pass

## Technical Notes

**Lock file location:** Adjacent to settings.json at `~/.gemini/settings.json.lock` per user discretion.

**Stale lock algorithm:**
1. Try to parse PID from lock file
2. If PID found, check if process running via os.FindProcess + signal(0)
3. If unparseable or empty, fall back to 30s age check
4. If stale, remove lock file and retry immediately

**Environment isolation guarantee:** When cmd.Env is nil, Go inherits parent's full environment. We ALWAYS explicitly set cmd.Env = buildMinimalEnv() to prevent this.

**Read/write locking:** Both reads and writes acquire the same file lock, preventing all race conditions. Reads use shorter 1s timeout since they're faster operations.

## Self-Check

Verifying all claimed artifacts exist and commits are recorded.

```bash
✓ geminicli-go/setup.go exists and contains lockSettingsFile
✓ geminicli-go/setup_test.go exists with 3 locking tests
✓ geminicli-go/client.go exists with buildMinimalEnv
✓ geminicli-go/client_test.go exists with 2 env tests
✓ claudecode-go/client.go contains buildMinimalEnv
✓ geminicli-go/go.mod contains gofrs/flock and cenkalti/backoff/v4

✓ Commit 35621914 exists (Task 1)
✓ Commit ea548be0 exists (Task 2)
✓ Commit 58f8efac exists (Deviation 1)
✓ Commit fafed397 exists (Deviation 2)
```

## Self-Check: PASSED

All files exist, all commits recorded, all tests pass.
