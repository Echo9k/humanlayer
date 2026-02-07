# Coding Conventions

**Analysis Date:** 2026-02-07

## Naming Patterns

**Files:**
- TypeScript files: `camelCase.ts` or `PascalCase.tsx` for React components
- Go files: `snake_case.go` (standard Go convention)
- Test files: `*.test.ts`, `*.test.tsx`, `*_test.go`
- Config files: `lowercase.config.ts`, `biome.jsonc`, `tsconfig.json`

**Functions:**
- TypeScript: `camelCase` for all functions and methods
- React hooks: `useHookName` (e.g., `useStore`, `useTheme`, `useFileBrowser`)
- Go: `PascalCase` for exported functions, `camelCase` for unexported (e.g., `NewManager`, `manager.CreateApproval`)

**Variables:**
- TypeScript: `camelCase` (e.g., `mockSessions`, `selectedIndex`, `socketPath`)
- Constants: `camelCase` or `SCREAMING_SNAKE_CASE` for config constants
- Go: `camelCase` for all variables

**Types:**
- TypeScript: `PascalCase` for interfaces, types, and classes (e.g., `Session`, `DaemonError`, `ConnectionError`)
- Go: `PascalCase` for exported types, `camelCase` for unexported (e.g., `type manager struct`)
- React components: `PascalCase` (e.g., `ThemeSelector`, `ErrorBoundary`)

## Code Style

**Formatting:**
- Tool: Biome v2.2.6 (root configuration at `biome.jsonc`)
- Indent style: **Tab** (configured in biome.jsonc)
- Indent width: 4 spaces for tabs
- Line width: 120 characters max
- Format with errors: Enabled

**Linting:**
- Primary: Biome with recommended rules
- Secondary: ESLint for TypeScript packages (e.g., `humanlayer-ts/`, `hlyr/`, `humanlayer-wui/`)
- Configs: Project-specific ESLint configs in `humanlayer-ts/.eslintrc.json`, `hlyr/.eslintrc.json`

**JavaScript/TypeScript (Biome):**
- Quote style: **Single quotes** (`'string'`)
- Semicolons: **As needed** (not enforced)
- Trailing commas: **All** (in objects, arrays, parameters)
- Arrow function parens: **Avoid** where possible (e.g., `x => x`, not `(x) => x`)
- Bracket spacing: **Enabled** (e.g., `{ key: value }`)

**Prettier Overrides:**
- TypeScript projects use Prettier for additional formatting control
- `humanlayer-ts/prettier.config.cjs`:
  - Print width: 104
  - Tab width: 2
  - Semi: false
  - Single quote: true
  - Trailing comma: all

## Import Organization

**Order:**
1. External dependencies (e.g., `react`, `zustand`)
2. Type imports (e.g., `import type { Session } from '@/lib/daemon/types'`)
3. Absolute imports from project root
4. Relative imports from current directory

**Path Aliases:**
- TypeScript: Configured in `tsconfig.json` root (minimal)
- WUI: `@/*` → `./src/*` (configured in `humanlayer-wui/tsconfig.json`)
- Use path aliases consistently to avoid relative paths

**Barrel Exports:**
- Use barrel files (`index.ts`) to export public APIs
- Example: `humanlayer-ts/src/index.ts` exports all models and approval logic

## Error Handling

**Patterns:**
- TypeScript: Use custom Error classes extending `Error` for domain-specific errors
- Classes: `DaemonError`, `ConnectionError`, `RPCError` (in `humanlayer-wui/src/lib/daemon/errors.ts`)
- Error structure: Include `message`, `code`, and optional `details` fields
- Go: Use `fmt.Errorf()` with `%w` for error wrapping (enables `errors.Is()` checks)
- Async errors: Return `Promise<void>` or `Promise<T>` from async functions; don't throw from event handlers

**Example (TypeScript):**
```typescript
export class ConnectionError extends DaemonError {
  constructor(message: string, details?: any) {
    super(message, 'CONNECTION_ERROR', details)
    this.name = 'ConnectionError'
  }
}
```

**Example (Go):**
```go
if err != nil {
  return "", fmt.Errorf("failed to get session by run_id: %w", err)
}
```

## Logging

**Framework:**
- TypeScript: Custom logger wrapper (see `humanlayer-wui/src/lib/logging.ts`)
- Go: `log/slog` (standard library structured logging)

**Patterns (TypeScript):**
- Use centralized `logger` object from `@/lib/logging`
- Methods: `logger.log()`, `logger.error()`, `logger.warn()`, `logger.debug()`, `logger.trace()`
- Objects automatically serialized to JSON
- In tests: Falls back to `console.*` calls
- In Tauri app: Logs to both console (dev) and Tauri log plugin

**Patterns (Go):**
- Use `slog` for structured logging
- Context-aware: Include relevant IDs and error info
- Example: `slog.Error("failed to disable expired permissions", "session_id", session.ID, "error", err)`

## Comments

**When to Comment:**
- Document public APIs and exports
- Explain non-obvious algorithmic choices
- Flag potential issues or workarounds
- Document type properties when the intent isn't immediately clear

**JSDoc/TSDoc:**
- Use for public functions and exported types
- Include `@param` tags for parameters
- Include `@returns` tag for return values
- Document exceptions or special behaviors

**Example:**
```typescript
/**
 * Parse MCP tool name format: mcp__service__method
 * @param toolName - Raw MCP tool name (e.g., 'mcp__linear__create_comment')
 * @returns Parsed service and method names
 */
export function parseMcpToolName(toolName: string): { service: string; method: string }
```

**TODO Annotations:**
- Use priority-based system (documented in `CLAUDE.md`)
- `TODO(0)`: Critical - never merge
- `TODO(1)`: High - architectural flaws, major bugs
- `TODO(2)`: Medium - minor bugs, missing features
- `TODO(3)`: Low - polish, tests, documentation
- `TODO(4)`: Questions/investigations needed
- `PERF`: Performance optimization opportunities

## Function Design

**Size Guidelines:**
- Keep functions focused on a single responsibility
- Consider breaking down functions longer than ~50 lines
- Use helper functions to improve readability

**Parameters:**
- Prefer object parameters for functions with many arguments (e.g., component props with TypeScript interfaces)
- Go: Pass `context.Context` as the first parameter for any function that might block or cancel

**Return Values:**
- TypeScript: Use explicit return types for public functions
- Go: Always return errors as the last return value
- Avoid returning `null`; use `undefined` in TypeScript or optional types

## Module Design

**Exports:**
- Export only what's needed; keep internal helpers private
- Use `export` for public items, no prefix for internal items
- Go: PascalCase for exported, camelCase for unexported

**Barrel Files:**
- Use `index.ts` or `index.tsx` to organize exports
- Re-export named exports from submodules
- Example: `src/index.ts` exports main API surface

**File Organization:**
- Group related functionality in subdirectories (e.g., `lib/daemon/`, `hooks/`, `components/`)
- Separate tests to subdirectories when there are many (e.g., `components/__tests__/`)
- Co-locate test files with source files (e.g., `utils.test.ts` next to `utils.ts`)

## TypeScript-Specific

**Configuration:**
- Use strict mode: `"strict": true` in `tsconfig.json`
- Enable unused variable/parameter checks
- No fall-through cases in switch statements

**Types:**
- Define interfaces for object shapes, use `type` for unions or primitives
- Use `type` keyword for React component props
- Avoid `any` - use `unknown` and narrow with type guards if necessary

**Generics:**
- Use for reusable components and utilities
- Keep constraints simple and well-documented

## React-Specific

**Functional Components:**
- Use function declaration or arrow functions
- React 19: Use `ref` directly as prop (don't use `forwardRef`)
- Don't use `forwardRef` - it's deprecated in React 19+

**Hooks:**
- Use Zustand for global state (see `AppStore.ts`)
- Use React hooks for local component state
- Prefix custom hooks with `use` (e.g., `useDaemonConnection`)

**State Management:**
- Zustand store: Define state interface and actions in one file
- Store structure: Group related state and actions logically
- Example: `AppStore.ts` has sessions, selections, UI state, and user settings

**Styling:**
- Use Tailwind CSS classes for styling
- Use ShadCN components from `@/components/ui/`
- Avoid custom CSS files unless necessary

## Go-Specific

**Context Usage:**
- Pass `context.Context` as the first parameter to functions that might block
- Never store context on structs - always pass as parameter
- Check context cancellation with `select { case <-ctx.Done(): ... }`

**Interfaces:**
- Define interfaces in the package that uses them, not the package that implements them
- Use small, focused interfaces (1-3 methods)

**Error Handling:**
- Always check errors: `if err != nil { return err }`
- Use error wrapping: `fmt.Errorf("context: %w", err)`
- Don't ignore errors with blank `_` without comment

**Package Organization:**
- Place related types and functions in the same file
- Use `mock_*.go` files for test mocks
- Keep tests in same package with `_test.go` suffix

---

*Convention analysis: 2026-02-07*
