# Testing Patterns

**Analysis Date:** 2026-02-07

## Test Frameworks

**TypeScript:**
- **Jest** (humanlayer-ts SDK)
  - Config: `humanlayer-ts/jest.config.cjs`
  - Transformer: ts-jest for `.ts` and `.tsx` files
  - Environment: Node.js
  - Run: `npm test` or `jest`

- **Vitest** (hlyr CLI)
  - Config: `hlyr/vitest.config.ts`
  - Environment: Node.js
  - Globals enabled: true
  - Run: `npm test` (vitest run) or `npm run test:watch`

- **Bun test runner** (humanlayer-wui)
  - Built-in to Bun package manager
  - Imported as: `import { describe, test, expect, beforeEach } from 'bun:test'`
  - Run: `bun test`
  - No config file needed

**Go:**
- Standard library `testing` package
- Testing framework: `testify` for assertions (`assert`, `require`)
- Run: `go test ./...` or `make test`
- Integration tests marked with `_integration_test.go` (tagged with `// +build integration`)

**Assertion Library:**
- TypeScript: Built-in Jest/Vitest/Bun assertions (`expect()`)
- Go: `github.com/stretchr/testify/assert` and `github.com/stretchr/testify/require`

## Run Commands

**humanlayer-ts (Jest):**
```bash
npm test                    # Run all tests
npm test -- --watch        # Watch mode
npm test -- --coverage     # Coverage report
```

**hlyr (Vitest):**
```bash
npm test                   # Run all tests (vitest run)
npm run test:watch        # Watch mode
vitest --coverage         # Coverage report
```

**humanlayer-wui (Bun):**
```bash
bun test                  # Run all tests
bun test --watch         # Watch mode
bun test --coverage      # Coverage report
```

**hld (Go):**
```bash
go test ./...                              # Run all tests
go test ./... -v                           # Verbose output
go test -run TestName ./package            # Run specific test
go test ./... --tags=integration           # Run integration tests
make test                                  # Run all tests (if Makefile available)
```

## Test File Organization

**Location:**
- TypeScript: Co-located with source files
  - `src/utils/formatting.ts` → `src/utils/formatting.test.ts`
  - `src/AppStore.ts` → `src/AppStore.test.ts`
  - Tests in `__tests__/` subdirectories for complex test suites
  - Example: `src/hooks/__tests__/useDaemonConnection.test.ts`

- Go: Co-located with source files
  - `client.go` → `client_test.go`
  - Both files in same package

**Naming:**
- TypeScript: `*.test.ts` or `*.test.tsx` suffix
- Go: `*_test.go` suffix
- Descriptive test names: `getSessionNotificationText`, `TestClient_Health`

**Structure:**
```
TypeScript (Bun/Vitest/Jest):
src/
  utils/
    formatting.ts
    formatting.test.ts
  components/
    __tests__/
      component.test.tsx
  AppStore.ts
  AppStore.test.ts
  AppStore.sync.test.ts          # Separate test files for different aspects
  AppStore.events.test.ts

Go:
hld/
  client/
    client.go
    client_test.go
  approval/
    manager.go
    manager_test.go
```

## Test Structure

**TypeScript (Bun):**
```typescript
import { describe, test, expect, beforeEach } from 'bun:test'
import { useStore } from './AppStore'
import type { Session } from '@/lib/daemon/types'
import { createMockSessions } from './test-utils'

describe('AppStore - Range Selection', () => {
  beforeEach(() => {
    const store = useStore.getState()
    store.initSessions(mockSessions)
    store.clearSelection()
  })

  test('should select range when using selectRange', () => {
    const store = useStore.getState()
    store.selectRange(mockSessions[0].id, mockSessions[2].id)

    const state = useStore.getState()
    expect(state.selectedSessions.size).toBe(3)
    expect(state.selectedSessions.has('session-1')).toBe(true)
  })
})
```

**TypeScript (Vitest):**
```typescript
import { describe, it, expect } from 'vitest'
import { resolveProfileForRepo } from './thoughtsConfig.js'

describe('Profile Resolution', () => {
  describe('resolveProfileForRepo()', () => {
    it('should resolve default config for string mappings', () => {
      const result = resolveProfileForRepo(mockConfig, '/path/to/legacy')
      expect(result.thoughtsRepo).toBe('~/thoughts')
    })
  })
})
```

**TypeScript (Jest):**
```typescript
test('Humanlayer#requireApproval()', async () => {
  const mockBackend: any = {
    functions: jest.fn(),
    contacts: jest.fn(),
  }

  const functions: any = {
    add: jest.fn(),
    get: jest.fn(),
  }

  mockBackend.functions.mockReturnValue(functions)

  const ret = await wrapped({ bar: 'baz' })

  expect(functions.add).toHaveBeenCalledWith({...})
})
```

**Go:**
```go
func TestClient_Health(t *testing.T) {
  server, socketPath := newMockRPCServer(t)
  defer server.stop()
  server.start()

  time.Sleep(10 * time.Millisecond)

  c, err := New(socketPath)
  require.NoError(t, err)
  defer func() { _ = c.Close() }()

  err = c.Health()
  assert.NoError(t, err)
}
```

## Mocking

**Framework:**
- TypeScript (Jest): `jest.fn()`, `jest.mock()`
- TypeScript (Vitest): `vi.fn()`, `vi.mock()`
- TypeScript (Bun): Basic function mocking with manual fakes
- Go: Hand-written mock structs or code generation with `make mocks`

**Patterns (TypeScript):**
```typescript
// Jest
const mockBackend: any = {
  functions: jest.fn(),
  contacts: jest.fn(),
}
mockBackend.functions.mockReturnValue(functions)

// Vitest - similar interface
const mockFn = vi.fn()
```

**Patterns (Go):**
```go
type mockRPCServer struct {
  socketPath string
  listener   net.Listener
  handlers   map[string]func(params json.RawMessage) (interface{}, error)
  shutdown   chan struct{}
}

// Use mock_*.go files for generated mocks
// Generate with: make mocks
```

**What to Mock:**
- External API calls and network requests
- Long-running operations (file I/O, database)
- Non-deterministic operations (timers, random data)
- Complex dependencies that slow down tests

**What NOT to Mock:**
- Business logic and pure functions
- Type validation
- Store state management (Zustand) - test real store behavior
- Database operations in integration tests

## Fixtures and Factories

**Test Data Pattern (TypeScript):**
```typescript
// src/test-utils.ts
export function createMockSession(overrides: Partial<Session> = {}): Session {
  const id = overrides.id || `session-${Math.random().toString(36).substring(7)}`
  const timestamp = new Date()

  return {
    id,
    runId: `run-${id}`,
    summary: 'Test session',
    query: 'Test query',
    status: SessionStatus.Running,
    workingDir: '/home/user/project',
    model: 'claude-3',
    createdAt: timestamp,
    lastActivityAt: timestamp,
    archived: false,
    autoAcceptEdits: false,
    dangerouslySkipPermissions: false,
    dangerouslySkipPermissionsExpiresAt: undefined,
    ...overrides,
  }
}

export function createMockSessions(count: number, overrides: Partial<Session>[] = []): Session[] {
  return Array.from({ length: count }, (_, index) => {
    const baseTime = new Date('2024-01-01T00:00:00Z')
    baseTime.setMinutes(index * 2)
    const startTime = baseTime.toISOString()

    return createMockSession({
      id: `session-${index + 1}`,
      summary: `Session ${index + 1}`,
      ...overrides[index],
    })
  })
}
```

**Location:**
- TypeScript: `src/test-utils.ts` (shared across project) or `stores/demo/test-utils.ts` (module-specific)
- Go: `internal/testutil/` package for shared test utilities

**Usage:**
```typescript
const mockSessions: Session[] = createMockSessions(8)
const customSession = createMockSession({ archived: true })
```

## Coverage

**Requirements:**
- No enforced coverage targets in this codebase
- Focus on testing critical paths and edge cases
- Store tests are critical for complex state management (see `CLAUDE.md`)

**View Coverage:**
```bash
# Jest
npm test -- --coverage

# Vitest
vitest --coverage

# Go
go test -cover ./...
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

## Test Types

**Unit Tests:**
- Scope: Single function or small module
- Approach: Test with various inputs and verify outputs
- Isolation: Mock external dependencies
- Examples: `formatting.test.ts`, `AppStore.test.ts`, `client_test.go`

**Integration Tests:**
- Scope: Multiple components working together
- Approach: Use real databases (SQLite), real file I/O, real stores
- Isolation: Database isolation - each test gets fresh data
- Go: Marked with `_integration_test.go` and tagged `// +build integration`
- Run: `go test -tags=integration ./...`
- Examples: `hld/integration_test.go`, `hld/store/sqlite_integration_test.go`

**E2E Tests:**
- Framework: Not extensively used in main codebase
- Location: `hld/e2e/` for daemon e2e tests
- Approach: Test via RPC API or HTTP endpoints
- Example: `hld/e2e/test-utils.ts` provides helpers

## Common Patterns

**Async Testing (JavaScript):**
```typescript
test('should handle async operations', async () => {
  const result = await asyncFunction()
  expect(result).toBe(expectedValue)
})

// With before/after
beforeEach(async () => {
  await setup()
})

afterEach(async () => {
  await cleanup()
})
```

**Async Testing (Go):**
```go
func TestAsync(t *testing.T) {
  ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
  defer cancel()

  result, err := asyncFunc(ctx)
  require.NoError(t, err)
  assert.Equal(t, expected, result)
}
```

**Error Testing:**
```typescript
// TypeScript
test('should throw ConnectionError on failed connection', () => {
  expect(() => {
    connectToServer('invalid-path')
  }).toThrow(ConnectionError)
})

// Or with async
test('should reject with error', async () => {
  await expect(asyncFailingFn()).rejects.toThrow('error message')
})
```

**Go:**
```go
func TestError(t *testing.T) {
  _, err := failingFunc()
  require.Error(t, err)
  assert.Equal(t, expectedError, err)

  // Type assertion for custom errors
  var customErr *CustomError
  require.ErrorAs(t, err, &customErr)
}
```

**Store Testing (Zustand - humanlayer-wui):**
```typescript
test('should update state correctly', () => {
  const store = useStore.getState()

  // Before
  expect(store.selectedSessions.size).toBe(0)

  // Action
  store.toggleSessionSelection('session-1')

  // After - get fresh state
  const state = useStore.getState()
  expect(state.selectedSessions.has('session-1')).toBe(true)
})

// Test with beforeEach setup
beforeEach(() => {
  const store = useStore.getState()
  store.initSessions(mockSessions)
  store.clearSelection()
})
```

**Database Testing (Go - SQLite):**
- See `TESTING.md` in `hld/` directory for database isolation strategy
- Use in-memory databases or temporary directories for tests
- Clean up database files in `defer` blocks or test cleanup

## Test Development Workflow

**For TypeScript:**
1. Write test first (TDD for critical logic)
2. Run in watch mode: `npm run test:watch`
3. Implement code to pass test
4. Check with linter: `npm run lint`
5. Commit with tests passing

**For Go:**
1. Write test in `*_test.go` file
2. Run: `go test ./package -run TestName -v`
3. Implement code to pass
4. Run full suite: `go test ./...`
5. Add to CI if new feature

**For Complex State (Zustand):**
1. Write failing tests first
2. Test both individual actions and action sequences
3. Test state isolation between tests with `beforeEach`
4. Verify store actions don't have side effects

---

*Testing analysis: 2026-02-07*
