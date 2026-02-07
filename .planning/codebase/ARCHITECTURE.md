# Architecture

**Analysis Date:** 2026-02-07

## Pattern Overview

**Overall:** Three-tier desktop application with desktop UI (Tauri/React), backend daemon (Go), and optional CLI/MCP integration (TypeScript).

**Key Characteristics:**
- Service-oriented architecture with clear separation of concerns
- JSON-RPC 2.0 over Unix socket for local IPC communication
- SQLite for local state persistence
- Event-driven messaging via internal event bus
- Session-based management of Claude Code processes

## Layers

**Frontend UI (WUI):**
- Purpose: Desktop/web user interface for CodeLayer application
- Location: `humanlayer-wui/src/`
- Contains: React components, pages, hooks, state management
- Depends on: HTTP client to communicate with hld daemon, Tauri for desktop features
- Used by: End users (desktop application via Tauri)

**Backend Daemon (hld):**
- Purpose: Core service managing sessions, approvals, and Claude Code process lifecycle
- Location: `hld/`
- Contains: RPC handlers, HTTP server, session manager, store interface, approval manager
- Depends on: SQLite store, event bus, configuration
- Used by: WUI (HTTP/Unix socket), hlyr (Unix socket), external clients

**CLI/MCP Server (hlyr):**
- Purpose: TypeScript CLI tool and MCP (Model Context Protocol) server for Claude Code integration
- Location: `hlyr/src/`
- Contains: CLI commands, MCP protocol handlers, daemon client
- Depends on: hld daemon (via RPC), HumanLayer cloud API
- Used by: Claude Code IDE integration, command-line users

**SDKs (Multi-language):**
- Purpose: Client libraries for integrating HumanLayer functionality
- Locations: `humanlayer-ts/`, `humanlayer/` (Python), `humanlayer-ts-vercel-ai-sdk/`
- Contains: Approval request/resolution APIs, cloud integration
- Depends on: HumanLayer Cloud API
- Used by: Application developers building with HumanLayer

## Data Flow

**Session Creation Flow:**

1. User initiates via WUI (SessionTablePage) or CLI
2. Frontend/CLI calls daemon RPC `createSession()` (via `http-client` or socket)
3. Session manager (`session.Manager`) creates session record and stores in SQLite
4. Event bus publishes `SessionCreated` event
5. Session manager spawns Claude Code process with MCP socket
6. Daemon maintains session lifecycle until completion

**Approval Request Flow:**

1. Claude Code tool call occurs (e.g., bash execution)
2. Session manager identifies approval requirement
3. Local approval manager (`approval.Manager`) creates approval record in SQLite
4. Event bus publishes `ApprovalRequested` event
5. WUI subscription receives update via RPC Subscribe mechanism
6. User approves/denies via UI
7. Approval response stored, tool execution continues or fails

**Conversation Tracking:**

1. MCP communication between Claude and session process captured
2. Each message/tool call becomes `ConversationEvent` in SQLite
3. Tool calls include metadata: tool name, input, correlation to approvals
4. Conversation events indexed by session ID for efficient retrieval
5. WUI fetches and displays via daemon HTTP API

**State Synchronization:**

1. WUI maintains local AppStore with sessions, pending updates
2. Optimistic updates applied to local state for instant UI response
3. Actual updates sent to daemon RPC
4. Daemon updates SQLite and publishes event
5. WUI listens for subscription updates, merges with local state
6. Pending updates tracked to prevent UI inconsistencies

## Key Abstractions

**Session:**
- Purpose: Represents a single Claude Code session instance
- Examples: `hld/store/store.go` Session struct, `humanlayer-wui/src/lib/daemon/types.ts` Session type
- Pattern: Database record with full lifecycle (created → running → completed/failed)
- Properties: ID, RunID, ClaudeSessionID, status, metadata (model, working dir, cost, tokens, etc.)

**ConversationEvent:**
- Purpose: Atomic unit of session communication (messages, tool calls, tool results)
- Examples: `hld/store/store.go` ConversationEvent struct
- Pattern: Immutable events stored in append-only log, indexed by session ID
- Types: message (role: user/assistant/system), tool_call, tool_result, system

**Approval:**
- Purpose: Represents a request for human approval of an action
- Examples: `hld/approval/types.go`, `humanlayer-ts/src/approval.ts`
- Pattern: Local approvals stored in SQLite; can also integrate with HumanLayer Cloud API
- Lifecycle: pending → (approved|denied) with optional comment/images

**Store Interface:**
- Purpose: Abstraction for data persistence
- Location: `hld/store/store.go` ConversationStore interface
- Pattern: Interface-based design allowing multiple implementations (currently SQLite)
- Methods: CreateSession, UpdateSession, AddConversationEvent, CreateApproval, etc.

**EventBus:**
- Purpose: Publish-subscribe messaging for daemon-internal communication
- Location: `hld/bus/`
- Pattern: Simple in-memory event distribution with subscription handlers
- Events: SessionCreated, ApprovalRequested, SessionCompleted, etc.

## Entry Points

**Desktop Application (Tauri):**
- Location: `humanlayer-wui/src/main.tsx`
- Triggers: User launches CodeLayer app
- Responsibilities: Initialize React app, setup providers (theme, hotkeys, telemetry), render root router

**Daemon Server:**
- Location: `hld/cmd/hld/main.go`
- Triggers: Desktop app launches hld process, or manual startup
- Responsibilities: Load config, initialize store/session manager/approval manager, start RPC listener on Unix socket and HTTP server

**CLI/MCP Entry:**
- Location: `hlyr/src/index.ts`
- Triggers: User runs `humanlayer` CLI command or Claude Code invokes MCP
- Responsibilities: Parse CLI args, establish daemon connection, execute requested command (launch session, manage approvals, etc.)

## Error Handling

**Strategy:** Layered error handling with context preservation and user-facing messages.

**Patterns:**
- Go layer: `fmt.Errorf()` with wrapping for context, errors propagated via RPC error responses
- TypeScript layer: Custom error classes (e.g., `DaemonConnectionError`, `SessionNotFoundError`) with HTTP status codes
- WUI layer: Toast notifications for user errors, error boundaries for component crashes
- Recovery: Orphaned sessions marked as failed on daemon startup, stale sockets removed

## Cross-Cutting Concerns

**Logging:**
- Go: `log/slog` standard library with structured logging to stderr
- TypeScript: Custom logger with Tauri plugin integration for file logging
- WUI frontend: console logs captured and prefixed with [Console]
- Daemon stderr output prefixed with [Daemon] in WUI logs

**Validation:**
- Session creation: Config validation in daemon initialization
- Database operations: SQLite schema constraints and migrations
- API requests: JSON schema validation for RPC and HTTP requests
- File operations: Path traversal prevention in file snapshot and git operations

**Authentication:**
- Local: Unix socket permissions (0600) for daemon
- Cloud SDK: API keys via environment variables or config files
- MCP: No auth between local session process and daemon (same machine)

**Concurrency:**
- Daemon: Goroutines per client connection, sync.RWMutex for shared state
- Sessions: One session manager goroutine per active session, graceful shutdown coordination
- WUI: React concurrent rendering, Zustand for thread-safe state updates
- Database: SQLite connection pooling with context-based lifecycle

