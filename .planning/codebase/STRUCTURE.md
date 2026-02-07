# Codebase Structure

**Analysis Date:** 2026-02-07

## Directory Layout

```
humanlayer/                           # Root monorepo
├── humanlayer-wui/                   # Desktop UI (React + Tauri)
│   ├── src/                          # React source code
│   │   ├── pages/                    # Route pages (SessionTablePage, SessionDetailPage, etc.)
│   │   ├── components/               # React components (internal/ for specific features)
│   │   ├── hooks/                    # Custom React hooks
│   │   ├── stores/                   # Zustand store definitions
│   │   ├── services/                 # Service layer (daemon-service, notifications, etc.)
│   │   ├── lib/                      # Utilities (daemon HTTP client, telemetry, MCP, preferences)
│   │   ├── contexts/                 # React contexts (ThemeContext)
│   │   ├── utils/                    # Utility functions
│   │   ├── types/                    # TypeScript type definitions
│   │   ├── AppStore.ts               # Main Zustand state management store
│   │   ├── main.tsx                  # React app entry point
│   │   └── router.tsx                # React Router configuration
│   ├── src-tauri/                    # Tauri desktop app configuration
│   │   ├── src/                      # Rust source code for Tauri
│   │   ├── Cargo.toml               # Rust dependencies
│   │   └── tauri.conf.json          # Tauri app configuration
│   └── package.json                 # bun/npm dependencies
│
├── hld/                              # Backend daemon (Go)
│   ├── cmd/hld/                      # Binary entry point
│   │   └── main.go                  # Server startup
│   ├── daemon/                       # Core daemon logic
│   │   ├── daemon.go                # Daemon struct, Run() method, socket/HTTP setup
│   │   ├── http_server.go           # HTTP server implementation
│   │   └── *_integration_test.go    # Integration tests
│   ├── api/                          # HTTP and RPC handlers
│   │   ├── handlers/                # Request handlers (sessions, approvals, files, git, etc.)
│   │   └── mapper/                  # Data mapping layer
│   ├── rpc/                          # JSON-RPC 2.0 server implementation
│   │   ├── server.go                # RPC server and request/response handling
│   │   ├── handlers.go              # Session RPC method handlers
│   │   ├── approval_handlers.go     # Approval RPC method handlers
│   │   ├── subscription_handlers.go # Event subscription handlers
│   │   └── types.go                 # RPC request/response types
│   ├── session/                      # Session lifecycle management
│   │   ├── manager.go               # SessionManager: create, update, stop sessions
│   │   ├── types.go                 # Session-related types
│   │   └── permission_monitor.go    # Monitors dangerous skip permissions expiry
│   ├── approval/                     # Approval request handling
│   │   ├── manager.go               # ApprovalManager: create, update, resolve approvals
│   │   └── types.go                 # Approval data structures
│   ├── store/                        # Data persistence layer
│   │   ├── store.go                 # ConversationStore interface
│   │   └── sqlite.go                # SQLite implementation of ConversationStore
│   ├── bus/                          # Event pub-sub system
│   │   └── bus.go                   # EventBus for internal messaging
│   ├── mcp/                          # MCP server implementation
│   │   └── server.go                # MCP protocol handling
│   ├── client/                       # HumanLayer cloud API client
│   │   ├── rest_client.go           # REST API client for cloud
│   │   ├── sse_client.go            # Server-Sent Events client
│   │   └── types.go                 # Cloud API types
│   ├── config/                       # Configuration
│   │   └── config.go                # Config loading and validation
│   ├── internal/                     # Internal utilities
│   │   ├── version/                 # Version info
│   │   ├── filescan/                # File scanning utilities
│   │   └── testutil/                # Test utilities
│   ├── sdk/typescript/               # Generated TypeScript client SDK
│   ├── go.mod                        # Go module definition
│   └── Makefile                      # Build and test commands
│
├── hlyr/                             # TypeScript CLI and MCP server
│   ├── src/                          # TypeScript source
│   │   ├── commands/                 # CLI command implementations
│   │   │   ├── launch.ts           # Launch Claude session command
│   │   │   ├── claude/             # Claude IDE integration commands
│   │   │   └── thoughts/           # Thoughts profile management
│   │   ├── mcp.ts                  # MCP protocol server
│   │   ├── daemonClient.ts         # Client for hld daemon communication
│   │   ├── config.ts               # Configuration loading
│   │   └── index.ts                # Entry point
│   ├── package.json                # npm dependencies
│   └── tsconfig.json               # TypeScript configuration
│
├── humanlayer-ts/                   # TypeScript SDK
│   ├── src/                          # TypeScript source
│   │   ├── approval.ts             # Approval API
│   │   ├── cloud.ts                # HumanLayer cloud API client
│   │   ├── protocol.ts             # Protocol definitions
│   │   ├── models.ts               # Data models
│   │   └── index.ts                # Public API
│   └── package.json
│
├── humanlayer/                       # Python SDK
│   ├── core/                         # Core functionality
│   │   ├── approval.py             # Approval API
│   │   ├── cloud.py                # Cloud API client
│   │   └── protocol.py             # Protocol definitions
│   ├── cli/                          # CLI interface
│   └── __init__.py
│
├── .planning/codebase/              # GSD planning documents
│   ├── ARCHITECTURE.md              # Architecture analysis
│   ├── STRUCTURE.md                 # This file
│   └── (other analysis docs)
│
├── .github/workflows/               # CI/CD pipelines
│   └── *.yml                        # Build, test, release workflows
│
├── docs/                            # User documentation (Mintlify)
├── examples/                        # Example projects and usage
├── Makefile                         # Root monorepo commands
└── package.json                     # Workspace configuration
```

## Directory Purposes

**humanlayer-wui/src:**
- Purpose: React frontend source code for CodeLayer desktop application
- Contains: Components, pages, hooks, state management (Zustand), services
- Key files: `AppStore.ts` (main state), `main.tsx` (entry), `router.tsx` (routes)

**humanlayer-wui/src-tauri:**
- Purpose: Tauri desktop application shell (Rust)
- Contains: Rust code for Tauri, app configuration, compiled binary, icons
- Key files: `src/main.rs` (Tauri app setup), `tauri.conf.json` (app config)

**hld/daemon:**
- Purpose: Core daemon orchestration logic
- Contains: Daemon struct, HTTP server, socket setup, session management initialization
- Key files: `daemon.go` (main orchestrator), `http_server.go` (HTTP handlers)

**hld/api/handlers:**
- Purpose: HTTP endpoint implementations
- Contains: Handlers for sessions, approvals, files, git operations, SSE, settings
- Key files: `sessions.go` (session operations), `approvals.go` (approval operations)

**hld/rpc:**
- Purpose: JSON-RPC 2.0 protocol implementation
- Contains: RPC server, request routing, method handlers
- Key files: `server.go` (RPC server), `handlers.go` (session methods), `subscription_handlers.go` (events)

**hld/session:**
- Purpose: Session lifecycle management
- Contains: SessionManager that creates, updates, and stops sessions
- Key files: `manager.go` (main orchestration), `types.go` (data structures)

**hld/store:**
- Purpose: Data persistence abstraction
- Contains: ConversationStore interface and SQLite implementation
- Key files: `store.go` (interface), `sqlite.go` (implementation with migrations)

**hlyr/src:**
- Purpose: CLI and MCP server implementation
- Contains: Command handlers, MCP protocol, daemon client
- Key files: `index.ts` (CLI entry), `mcp.ts` (MCP server), `daemonClient.ts` (RPC client)

**humanlayer-ts/src:**
- Purpose: TypeScript SDK for SDK consumers
- Contains: Approval API, cloud client, models
- Key files: `approval.ts` (main API), `cloud.ts` (cloud client)

## Key File Locations

**Entry Points:**

| Component | File | Purpose |
|-----------|------|---------|
| WUI Desktop | `humanlayer-wui/src/main.tsx` | React app initialization, provider setup |
| Daemon Server | `hld/cmd/hld/main.go` | Binary entry, config loading, daemon startup |
| CLI/MCP | `hlyr/src/index.ts` | CLI argument parsing, command routing |

**Configuration:**

| File | Purpose | Format |
|------|---------|--------|
| `humanlayer-wui/src-tauri/tauri.conf.json` | Desktop app config (window, menu, permissions) | JSON |
| `hld/config/config.go` | Daemon config loading and validation | Go (env vars read) |
| `humanlayer-wui/vite.config.ts` | Vite build configuration | TypeScript |
| `humanlayer-wui/tsconfig.json` | TypeScript compiler options | JSON |

**Core Logic:**

| File | Purpose |
|------|---------|
| `humanlayer-wui/src/AppStore.ts` | Zustand state management, optimistic updates |
| `humanlayer-wui/src/lib/daemon/http-client.ts` | HTTP client for daemon communication |
| `hld/daemon/daemon.go` | Daemon orchestration, RPC/HTTP server setup |
| `hld/session/manager.go` | Session lifecycle (create, run, stop, update) |
| `hld/store/sqlite.go` | SQLite persistence for all data |
| `hld/approval/manager.go` | Approval request and response handling |

**Testing:**

| File | Purpose |
|------|---------|
| `humanlayer-wui/src/AppStore.test.ts` | Store tests (sessions, selection, state) |
| `hld/daemon/*_integration_test.go` | End-to-end daemon tests |
| `hld/store/sqlite_test.go` | Store implementation tests |
| `hld/rpc/handlers_test.go` | RPC method tests |

## Naming Conventions

**Files:**

| Pattern | Example | Context |
|---------|---------|---------|
| Component: PascalCase + .tsx | `SessionTable.tsx` | React components |
| Hook: use + PascalCase + .ts | `useSessionLauncher.ts` | React hooks |
| Service: PascalCase + Service + .ts | `NotificationService.tsx` | Service classes |
| Store: camelCase + Store + .ts | `AppStore.ts` | Zustand stores |
| Handler: PascalCase + .go | `handlers.go` | RPC handlers |
| Manager: camelCase + Manager + .go | `sessionManager` (struct field) | Manager classes |
| Test: *_test.go or .test.ts | `AppStore.test.ts` | Test files |
| Integration test: *_integration_test.go | `daemon_integration_test.go` | End-to-end tests |

**Directories:**

| Pattern | Example | Context |
|---------|---------|---------|
| Feature pages: PascalCase | `SessionTablePage.tsx` | Route pages |
| Component groups: lowercase | `internal/ConversationStream/` | Feature components |
| Services: lowercase | `services/` | Service layer |
| Utilities: lowercase | `lib/`, `utils/` | Helper functions |
| Tests: \_\_tests\_\_ | `hooks/__tests__/` | Test directories |

**Variables/Functions:**

| Pattern | Context |
|---------|---------|
| camelCase | Functions, variables, methods |
| PascalCase | Classes, types, interfaces, components |
| UPPER_SNAKE_CASE | Constants |
| snake_case (Go) | Very rare; follow Go conventions (exported must be PascalCase) |

## Where to Add New Code

**New Session Feature:**
- Logic: `hld/session/manager.go` method
- RPC method: `hld/rpc/handlers.go` + `rpc.SessionHandlers.Register()`
- HTTP endpoint: `hld/api/handlers/sessions.go`
- WUI hook: `humanlayer-wui/src/hooks/useSessionLauncher.ts` (if CLI-facing)
- WUI state: `humanlayer-wui/src/AppStore.ts` action method
- UI component: `humanlayer-wui/src/pages/SessionDetailPage.tsx` or `components/`

**New Approval Type:**
- Manager: `hld/approval/manager.go`
- Store: `hld/store/sqlite.go` (add methods to ConversationStore interface)
- RPC: `hld/rpc/approval_handlers.go`
- HTTP: `hld/api/handlers/approvals.go`
- WUI: `humanlayer-wui/src/components/internal/SessionDetail/` (approval display components)

**New UI Component:**
- Component file: `humanlayer-wui/src/components/internal/[FeatureName]/[ComponentName].tsx`
- Hook if stateful: `humanlayer-wui/src/hooks/use[ComponentName].ts`
- Test: `humanlayer-wui/src/components/internal/[FeatureName]/__tests__/[ComponentName].test.ts`
- Update: Add to relevant parent component or page

**New Utility/Helper:**
- Shared helpers: `humanlayer-wui/src/lib/[category]/` (e.g., `lib/preferences.ts`)
- UI utilities: `humanlayer-wui/src/utils/`
- Go utilities: `hld/internal/[category]/`
- TypeScript utilities: `hlyr/src/utils/`

**New Database Migration:**
- Add schema change to: `hld/store/sqlite.go` (schema version + migration)
- Update `ConversationStore` interface if new operations needed
- Implement in SQLite struct

## Special Directories

**humanlayer-wui/dist:**
- Purpose: Built frontend assets
- Generated: Yes (build output)
- Committed: No (.gitignore)

**humanlayer-wui/node_modules:**
- Purpose: npm dependencies
- Generated: Yes (bun install/npm install)
- Committed: No (.gitignore)

**hld/sdk/typescript:**
- Purpose: Generated TypeScript client from OpenAPI spec
- Generated: Yes (make generate-sdks)
- Committed: Yes (needed for build, regenerated in CI)
- Command: `make generate-sdks` from root

**humanlayer-wui/src-tauri/gen:**
- Purpose: Tauri generated types and schemas
- Generated: Yes (bun run tauri dev)
- Committed: No (.gitignore)

**humanlayer-wui/src-tauri/target:**
- Purpose: Rust build artifacts
- Generated: Yes (cargo build)
- Committed: No (.gitignore)

**~/.humanlayer/:**
- Purpose: Runtime databases and sockets
- Files: `daemon.db`, `daemon-dev.db`, `daemon.sock`, logs
- Committed: No (user data directory)

