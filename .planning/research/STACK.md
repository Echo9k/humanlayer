# Stack Research: Gemini CLI Integration Hardening

**Domain:** CLI Backend Integration Hardening
**Researched:** 2026-02-12
**Confidence:** HIGH

## Recommended Stack

### Core Technologies

| Technology | Version | Purpose | Why Recommended |
|------------|---------|---------|-----------------|
| testify | v1.11.1+ | Assertion and mocking framework | Already in use across hld and geminicli-go. Provides testify/assert for readable assertions, testify/require for fatal checks, and testify/mock for dependency mocking. Industry standard with 24k+ GitHub stars. |
| Go standard library testing | Go 1.24+ | Test execution and organization | Go 1.24 introduces T.Context() for automatic cancellation, T.Chdir() for working directory management, and testing/synctest for concurrent code testing. Already using Go 1.24 in hld/go.mod. |
| bufio.Scanner | stdlib | Stream JSON parsing | Already in use in geminicli-go/client.go with 10MB buffer. Standard library solution with predictable behavior. Custom buffer sizing handles large tokens from CLI output. |

### Supporting Libraries

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| go.uber.org/mock | v0.5.2+ | Mock generation | Already in hld/go.mod. Use for generating mocks of Gemini CLI client for unit tests. Run `make mocks` to regenerate. |
| testcontainers-go | v0.35.0+ | Container-based integration tests | **DO NOT ADD** - Overkill for CLI testing. Gemini CLI is a local binary, not a service requiring containerization. Use exec.Command mocking instead. |
| jstream | Latest | Alternative JSON stream parser | **DO NOT ADD** - stdlib bufio.Scanner with custom buffer already handles large tokens effectively. Adding third-party parser increases complexity without clear benefit. |

### Development Tools

| Tool | Purpose | Notes |
|------|---------|-------|
| go test -tags=integration | Run integration tests | Already used across hld tests. Separates unit from integration tests requiring external binaries. |
| GODEBUG=gotestjsonbuildtext=1 | JSON test output | Go 1.24 feature. Use `go test -json` for CI integration, use GODEBUG flag if JSON output causes issues. |
| go vet | Static analysis | Go 1.24 includes new test analyzer to catch common test mistakes (wrong function signatures, incorrect usage). |

## Installation

No new dependencies required. Current stack already includes all necessary tools:

```bash
# Existing dependencies (no changes needed)
# hld/go.mod already includes:
# - github.com/stretchr/testify v1.11.1
# - go.uber.org/mock v0.5.2

# Verify Go version
go version  # Should be 1.24.0 or later
```

## Stack Additions by Hardening Area

### 1. CLI Integration Testing

**Current:** Basic unit tests in `geminicli-go/client_test.go` using testify
**Add:** Integration tests with real/mocked gemini binary

```go
// Pattern: Use build tags for integration tests
//go:build integration
// +build integration

func TestGeminiCLIAvailability(t *testing.T) {
    // Test binary detection across common paths
    client, err := geminicli.NewClient()
    // ...
}
```

**Why:** Follows existing hld pattern in `daemon/daemon_session_integration_test.go`. Build tags prevent integration tests from running in unit test suites.

### 2. Stream JSON Parsing Robustness

**Current:** `bufio.Scanner` with 10MB buffer in `geminicli-go/client.go:158`
**Enhancement:** Add error recovery and partial parse handling

**Key patterns from existing code:**
- Already handles `scanner.Err()` with `isClosedPipeError()` check (line 210-214)
- Already captures stderr in parallel goroutine (line 162-167)
- Already skips empty lines (line 171-173)

**Add:** Malformed JSON recovery pattern

```go
// Current pattern (keep):
if err := json.Unmarshal(line, &geminiEvent); err != nil {
    slog.Debug("failed to parse gemini event", "error", err, "line", string(line))
    continue  // Skip malformed events
}

// Add: Track parse failures for observability
var parseFailures atomic.Int64
if err := json.Unmarshal(line, &geminiEvent); err != nil {
    parseFailures.Add(1)
    // Log full line for debugging when failures exceed threshold
    if parseFailures.Load() > 10 {
        slog.Warn("high JSON parse failure rate", "count", parseFailures.Load())
    }
    continue
}
```

**Why:** Current approach already resilient (skips bad lines, continues parsing). Enhancement adds observability without changing core behavior.

### 3. Error Detection for CLI Availability

**Current:** `exec.LookPath` fallback to hardcoded paths in `geminicli-go/client.go:24-46`
**Enhancement:** Validate binary versions to detect broken installations

**Pattern from hld/session/manager.go (lines 140-150):**
```go
if _, statErr := os.Stat(path); statErr != nil {
    return fmt.Errorf("path does not exist: %s", path)
} else if execErr := claudecode.IsExecutable(path); execErr != nil {
    return fmt.Errorf("path is not executable: %s: %w", path, execErr)
}
```

**Add to geminicli.NewClient():**
```go
// After finding binary, verify it works
func (c *Client) validate() error {
    version, err := c.GetVersion()
    if err != nil {
        return fmt.Errorf("gemini binary found but not functional: %w", err)
    }
    // Basic sanity check
    if !strings.Contains(version, "gemini") && !strings.Contains(version, "Gemini") {
        return fmt.Errorf("unexpected version output: %s", version)
    }
    return nil
}
```

**Why:** Prevents confusing errors when binary exists but is corrupted/incompatible. Follows error handling patterns already established in hld codebase.

### 4. Gemini CLI Specific Considerations

**Current:** MCP settings management in `geminicli-go/setup.go`
**Status:** Already handles:
- Settings file read/write with field preservation (lines 72-114)
- Environment variable substitution ($HUMANLAYER_SESSION_ID, etc.)
- Idempotent registration (lines 42-55)

**No additions needed.** Existing implementation follows best practices:
- Uses `json.RawMessage` to preserve unknown fields
- Comprehensive tests in `client_test.go:214-317`
- Error handling for missing directories

## Alternatives Considered

| Recommended | Alternative | When to Use Alternative |
|-------------|-------------|-------------------------|
| bufio.Scanner with custom buffer | jstream library | Never for this use case. Gemini CLI outputs line-delimited JSON, not nested streaming objects. Scanner is simpler and sufficient. |
| testify/mock with go.uber.org/mock | Hand-written mocks | Never. Code generation eliminates boilerplate and keeps mocks in sync with interfaces. |
| Build tags for integration tests | Separate test directories | Never. Build tags are Go idiom, work with `go test` flags naturally. Used consistently across hld codebase. |
| Table-driven tests | Individual test functions | Use individual functions only for complex setup/teardown. Table-driven tests are Go standard for variations. |

## What NOT to Use

| Avoid | Why | Use Instead |
|-------|-----|-------------|
| testcontainers-go | Gemini CLI is a local binary, not a containerized service. Containers add complexity and slow down tests. | Direct exec.Command with mocked binaries in test fixtures |
| Third-party JSON parsers (sonic, easyjson, jsonparser) | These optimize for performance, not robustness. Gemini CLI output is line-delimited; stdlib Scanner handles this correctly. | stdlib encoding/json + bufio.Scanner |
| Ginkgo/Gomega | Introduces BDD-style DSL different from existing test style. Hld codebase uses testify + stdlib consistently. | testify + stdlib testing package |
| gomock (older mock framework) | Deprecated. Replaced by go.uber.org/mock (same maintainers). Hld already uses uber.org/mock v0.5.2. | go.uber.org/mock |

## Testing Patterns for Hardening

### Pattern 1: CLI Binary Availability Detection

**File:** `geminicli-go/client_test.go` (add integration test)

```go
//go:build integration
// +build integration

func TestClientAvailability(t *testing.T) {
    tests := []struct {
        name    string
        setup   func(t *testing.T) string  // Returns path to test binary
        wantErr bool
    }{
        {
            name: "valid binary in PATH",
            setup: func(t *testing.T) string {
                // Create mock binary in temp dir, add to PATH
                dir := t.TempDir()
                binary := filepath.Join(dir, "gemini")
                // Write minimal script that responds to --version
                script := "#!/bin/bash\necho 'Gemini CLI v1.0.0'"
                require.NoError(t, os.WriteFile(binary, []byte(script), 0755))
                t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
                return binary
            },
            wantErr: false,
        },
        {
            name: "binary exists but not executable",
            setup: func(t *testing.T) string {
                dir := t.TempDir()
                binary := filepath.Join(dir, "gemini")
                require.NoError(t, os.WriteFile(binary, []byte("fake"), 0644))  // No exec bit
                return binary
            },
            wantErr: true,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            path := tt.setup(t)
            client := geminicli.NewClientWithPath(path)
            err := client.validate()  // Need to add this method
            if tt.wantErr {
                require.Error(t, err)
            } else {
                require.NoError(t, err)
            }
        })
    }
}
```

**Why:** Table-driven test with subtests. Follows Go 1.24 best practices and existing hld test patterns.

### Pattern 2: Stream Parsing Edge Cases

**File:** `geminicli-go/stream_adapter_test.go` (new file)

```go
func TestStreamParsingRobustness(t *testing.T) {
    tests := []struct {
        name           string
        input          string
        expectedEvents int
        expectedErrors int
    }{
        {
            name: "valid events only",
            input: `{"type":"init","session_id":"abc"}
{"type":"message","role":"assistant","content":"hello"}
{"type":"result","status":"success"}`,
            expectedEvents: 3,
            expectedErrors: 0,
        },
        {
            name: "malformed JSON in stream",
            input: `{"type":"init","session_id":"abc"}
{bad json}
{"type":"message","role":"assistant","content":"hello"}`,
            expectedEvents: 2,  // Should skip bad line and continue
            expectedErrors: 0,  // Errors logged, not returned
        },
        {
            name: "empty lines",
            input: `{"type":"init"}

{"type":"message"}

{"type":"result"}`,
            expectedEvents: 3,  // Should skip empty/whitespace lines
            expectedErrors: 0,
        },
        {
            name: "large content (>64KB)",
            input: fmt.Sprintf(`{"type":"message","content":"%s"}`, strings.Repeat("x", 100000)),
            expectedEvents: 1,  // Should handle with 10MB buffer
            expectedErrors: 0,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            session := claudecode.NewSession(claudecode.SessionConfig{}, nil)

            // Parse input as stream
            reader := strings.NewReader(tt.input)
            stderr := strings.NewReader("")

            // This requires extracting parseStreamingJSON or making it testable
            // Consider making it a method on Client that accepts io.Reader

            var events []claudecode.StreamEvent
            go func() {
                for event := range session.Events {
                    events = append(events, event)
                }
            }()

            // Parse stream (would call extracted method here)

            session.CloseEvents()
            assert.Len(t, events, tt.expectedEvents)
        })
    }
}
```

**Why:** Tests current behavior (skip malformed JSON, handle large tokens). Validates 10MB buffer is sufficient.

### Pattern 3: Error Message Quality

**Current issue:** Stderr captured but only shown if result is nil (client.go:219-225)

**Enhancement:** Always include stderr in Result for debugging

```go
// In parseStreamingJSON, always populate stderr:
stderrWg.Wait()
if result := session.GetResult(); result != nil {
    result.StderrOutput = stderrBuf.String()
} else {
    // Create minimal result with stderr for debugging
    session.SetResult(&claudecode.Result{
        Type:         "result",
        Subtype:      "error",
        IsError:      true,
        StderrOutput: stderrBuf.String(),
    })
}
```

**Test:**
```go
func TestStderrCaptureOnError(t *testing.T) {
    // Launch session that will fail
    // Verify result.StderrOutput contains useful diagnostic info
}
```

## Version Compatibility

| Package | Compatible With | Notes |
|---------|-----------------|-------|
| testify v1.11.1 | Go 1.18+ | Current version in all modules. Stable API. |
| go.uber.org/mock v0.5.2 | Go 1.20+ | Latest version. Renamed from golang/mock. |
| bufio (stdlib) | All Go versions | Buffer() method available since Go 1.0 |
| encoding/json (stdlib) | All Go versions | Decoder handles streaming, Unmarshal for lines |

**Go version alignment:**
- hld: Go 1.24.0 (hld/go.mod:3)
- claudecode-go: Go 1.21 (claudecode-go/go.mod:3)
- geminicli-go: Go 1.21 (geminicli-go/go.mod:3)

**Recommendation:** Align geminicli-go to Go 1.24 to use T.Context() and T.Chdir() in tests. No breaking changes for library consumers (minimum version still 1.21).

## Implementation Priorities

### High Priority (Critical Path)

1. **Binary validation in NewClient()** - Prevents confusing errors when gemini is installed but broken
2. **Integration test suite** - Validates real gemini CLI interactions (with build tags)
3. **Stderr always captured** - Current code only shows stderr if result is nil, making debugging difficult

### Medium Priority (Hardening)

4. **Parse failure observability** - Track malformed JSON events, alert if threshold exceeded
5. **Stream parsing edge case tests** - Validate large tokens, empty lines, malformed JSON handling
6. **Version detection tests** - Ensure GetVersion() handles different output formats

### Low Priority (Polish)

7. **Table-driven CLI availability tests** - Test binary detection across different PATH configurations
8. **Benchmark stream parsing** - Validate 10MB buffer handles expected load without allocations
9. **Fuzzing for JSON parsing** - Go 1.24 built-in fuzzing for edge cases

## Sources

### Official Documentation
- [Go 1.24 Release Notes](https://go.dev/doc/go1.24) - Testing improvements (T.Context, T.Chdir, synctest)
- [Go bufio package](https://pkg.go.dev/bufio) - Scanner buffer sizing and limits
- [Go os/exec package](https://pkg.go.dev/os/exec) - LookPath and Command error handling
- [Gemini CLI Documentation](https://geminicli.com/docs/) - Official docs for output format and behavior
- [Gemini CLI GitHub](https://github.com/google-gemini/gemini-cli) - Source of truth for stream-json format

### Testing Best Practices (2026)
- [Go Testing Excellence: Table-Driven Tests](https://dasroot.net/posts/2026/01/go-testing-excellence-table-driven-tests-mocking/) - Current patterns
- [Table-Driven Tests in Go: A Practical Guide](https://medium.com/@mojimich2015/table-driven-tests-in-go-a-practical-guide-8135dcbc27ca) - 2026 best practices
- [Testcontainers for Go](https://golang.testcontainers.org/) - Evaluated and rejected for this use case
- [Integration Testing in Go](https://dasroot.net/posts/2026/01/testing-in-go-unit-integration-benchmark-tests/) - Build tag patterns

### Stream Parsing and Error Handling
- [High-performance JSON parsing in Go](https://www.cockroachlabs.com/blog/high-performance-json-parsing/) - Buffer sizing guidance
- [Advanced command execution in Go with os/exec](https://blog.kowalczyk.info/article/wOYk/advanced-command-execution-in-go-with-osexec.html) - Binary detection patterns
- [Writing Integration Tests for a Go CLI Application](https://lucapette.me/writing/writing-integration-tests-for-a-go-cli-application/) - Real-world patterns

### Existing Codebase Patterns
- `hld/daemon/daemon_session_integration_test.go` - Integration test structure with build tags
- `hld/TESTING.md` - Database isolation and test organization requirements
- `geminicli-go/client.go` - Current stream parsing implementation
- `hld/session/manager.go` - Binary validation patterns for Claude CLI

---
*Stack research for: Gemini CLI Integration Hardening*
*Researched: 2026-02-12*
*Focus: Testing frameworks, stream parsing robustness, error detection, CLI-specific tooling*
