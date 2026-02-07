# External Integrations

**Analysis Date:** 2026-02-07

## APIs & External Services

**HumanLayer Cloud API:**
- Service: Cloud-based approval and human-in-the-loop platform
- Base URL: `https://api.humanlayer.dev/humanlayer/v1`
- SDK/Client: humanlayer-ts TypeScript SDK (file: `humanlayer-ts/src/cloud.ts`)
- Auth: Bearer token (HUMANLAYER_API_KEY environment variable)
- Endpoints:
  - `POST /function_calls` - Submit function calls for approval
  - `GET /function_calls/{call_id}` - Retrieve function call status
  - `POST /contact_requests` - Create human contact requests
  - `GET /contact_requests/{call_id}` - Retrieve contact request status

**MCP (Model Context Protocol) Servers:**
- Service: Context providers for Claude Code sessions
- Implementation: Integrated via hld daemon and hlyr CLI
- SDK: @modelcontextprotocol/sdk 1.12.0 (TypeScript), mark3labs/mcp-go (Go)
- Available Server Templates (file: `humanlayer-wui/src/lib/mcp/presets.ts`):
  - **Web Research**: Brave Search, Fetch, Perplexity
  - **Development**: Git, GitHub, GitLab
  - **Data**: SQL, SQLite
  - **Communication**: Slack (read/write), Email
  - **Files**: Filesystem operations
  - **AI**: Anthropic Claude integration
- Environment Variables: Each server template has optional env keys (e.g., BRAVE_API_KEY, PERPLEXITY_API_KEY, GITHUB_PERSONAL_ACCESS_TOKEN)

## Data Storage

**Databases:**
- **Type**: SQLite (single-file embedded database)
- **Locations**:
  - Production: `~/.humanlayer/daemon.db`
  - Development: `~/.humanlayer/daemon-main.db`
  - Nightly: `~/.humanlayer/daemon-nightly.db`
- **Client**: Go standard library `database/sql` package + mattn/go-sqlite3 driver
- **Schema**: Managed via migrations in `hld/store/migration_test.go`
- **Configuration**:
  - Foreign key constraints enabled: `PRAGMA foreign_keys = ON`
  - Write-Ahead Logging mode enabled: `PRAGMA journal_mode = WAL` (better concurrency)
- **Tables**: Sessions, approvals, conversations, results, artifacts, ephemeral messages, etc.
- **Access Layer**: `hld/store/sqlite.go` - SQLiteStore implementation

**File Storage:**
- Local filesystem only - No cloud storage integration
- Paths managed via environment variables and XDG Base Directory specification
- Tauri plugin-fs provides sandboxed filesystem access in desktop app

**Caching:**
- In-memory state via Zustand (React frontend)
- Session data cached in Zustand AppStore (`humanlayer-wui/src/AppStore.ts`)
- No external cache service (Redis, Memcached)

## Authentication & Identity

**Auth Provider:**
- Custom token-based authentication to HumanLayer Cloud API
- Bearer token scheme: `Authorization: Bearer {HUMANLAYER_API_KEY}`
- No identity provider (OpenID, OAuth) for API access
- Desktop app uses local authentication (user-owned daemon)

**Implementation:**
- API Key validation at SDK initialization (`humanlayer-ts/src/cloud.ts`)
- Environment variable: `HUMANLAYER_API_KEY` (required for cloud approvals)
- No session management or JWT tokens - stateless bearer auth

## Monitoring & Observability

**Error Tracking:**
- Service: Sentry (error.io)
- SDK: @sentry/react 10.10.0, @sentry/vite-plugin 4.3.0
- Configuration: `humanlayer-wui/src/lib/telemetry/sentry.ts`
- DSN (data source name): Environment variable `VITE_SENTRY_DSN`
- Settings:
  - Disabled in development environment
  - Conservative sampling: 0% of transactions (no performance monitoring)
  - Session replay disabled for privacy
  - Aggressive data scrubbing to remove sensitive data (prompts, API keys, session data)
  - User consent check: Only sends if user opts in to telemetry
  - Automatic noise filtering for common errors
- Integration Points: Global error boundary, manual captureException() calls
- Support: Sentry organization and project via environment variables (SENTRY_ORG, SENTRY_PROJECT, SENTRY_AUTH_TOKEN)

**Product Analytics:**
- Service: PostHog (posthog.com)
- SDK: posthog-js 1.279.3
- Configuration: `humanlayer-wui/src/lib/telemetry/posthog.ts`
- API Key: Environment variable `VITE_PUBLIC_POSTHOG_KEY`
- API Host: `VITE_PUBLIC_POSTHOG_HOST` (default: https://us.i.posthog.com)
- Settings:
  - Opt-out by default (privacy-first)
  - Disabled in test environments
  - Autocapture disabled (manual event tracking only)
  - Session recording disabled
  - Surveys disabled
  - Anonymous user profiles (no persistent user identification)
- Events: App version, platform (desktop), build type (nightly/stable) as super properties
- Privacy: Data sanitization via `posthog-sanitizer.ts` to remove sensitive information

**Logging:**
- Frontend: Console logging with Tauri plugin-log integration
- Backend (hld): Standard Go `log/slog` with structured logging
- Daemon logs: `~/.humanlayer/logs/daemon-*.log` (timestamped files)
- WUI logs: Platform-specific directories with daemon stderr output
  - macOS: `~/Library/Logs/dev.humanlayer.wui/`
  - Linux: `~/.config/dev.humanlayer.wui/logs/`
  - Windows: `%APPDATA%\dev.humanlayer.wui\logs\`
- Log rotation: 50MB automatic rotation in WUI

## CI/CD & Deployment

**Hosting:**
- Local/self-hosted: hld daemon runs on user's machine
- Cloud API: HumanLayer Cloud (managed service)
- Desktop app: Tauri bundles frontend + daemon binary
- Distribution: macOS (dmg, app), Linux (deb, rpm), Windows (msi)

**CI Pipeline:**
- Service: GitHub Actions (`.github/workflows/`)
- Commands:
  - `make setup` - Resolve dependencies across monorepo
  - `make check-test` - Run all checks and tests
  - `make check` - Linting and type checking
  - `make test` - All test suites
  - `make build-frontend` - Build CodeLayer WUI
- Nightly builds: macOS release artifacts via workflow trigger
- Deployment: Binary distribution (deb, dmg, msi packages)

## Environment Configuration

**Required env vars for Cloud API:**
- `HUMANLAYER_API_KEY` - Bearer token for HumanLayer Cloud API access

**Optional env vars for WUI:**
- `VITE_HUMANLAYER_DAEMON_URL` - Override daemon connection (e.g., http://localhost:7777)
- `VITE_HUMANLAYER_DAEMON_HTTP_HOST` - Daemon host (default: localhost)
- `VITE_HUMANLAYER_DAEMON_HTTP_PORT` - Daemon port (default: 7777)
- `VITE_SENTRY_DSN` - Sentry error tracking DSN
- `SENTRY_ORG` - Sentry organization ID (for CI/CD)
- `SENTRY_PROJECT` - Sentry project ID
- `SENTRY_AUTH_TOKEN` - Sentry authentication token
- `VITE_PUBLIC_POSTHOG_KEY` - PostHog API key (starts with `phc_`)
- `VITE_PUBLIC_POSTHOG_HOST` - PostHog API host (default: https://us.i.posthog.com)
- `VITE_APP_VERSION` - Application version (set during CI/CD build, format: 0.1.0-YYYYMMDD-HHMMSS-{build-type})
- `HUMANLAYER_DATABASE_PATH` - SQLite database location (default: ~/.humanlayer/daemon.db)

**Config files:**
- `.env.example` - Example environment variables
- `.env.local.example` - Local development configuration (PostHog, Sentry)
- `hlyr/config.md` - CLI configuration documentation
- Configuration precedence: CLI flags > Environment variables > Config files > Defaults

**Secrets location:**
- Environment variables (managed by build system/deployment platform)
- `.env.local` files (development only, .gitignored)
- Never committed to git repository

## Webhooks & Callbacks

**Incoming:**
- None detected - WUI polls daemon for session updates
- MCP servers can receive context protocol messages (request/response)

**Outgoing:**
- HumanLayer Cloud API: HTTP POST requests to create function calls and contact requests
- Sentry: HTTP POST to send error events (https://sentry.io)
- PostHog: HTTP POST to send analytics events (https://us.i.posthog.com)
- Tauri plugins can trigger OS notifications and file operations

## Data Communication

**Client → Daemon Communication:**
- Protocol: JSON-RPC over HTTP (REST API)
- Socket: Unix socket at `~/.humanlayer/daemon.sock` or HTTP endpoint
- API Base: `http://localhost:7777/api/v1`
- Specification: OpenAPI schema (`hld/api/openapi.yaml`)
- SDK: TypeScript SDK auto-generated from OpenAPI (`@humanlayer/hld-sdk`)

**Daemon → Cloud API Communication:**
- Protocol: JSON over HTTPS
- Base URL: `https://api.humanlayer.dev/humanlayer/v1`
- Auth: Bearer token in Authorization header
- Body: JSON payloads for function calls and contact requests

**Frontend → Daemon Communication:**
- Protocol: REST/JSON-RPC via HTTP fetch API
- Connection: HTTPDaemonClient (`humanlayer-wui/src/lib/daemon/http-client.ts`)
- Error handling: SDK generated from OpenAPI spec with type safety

---

*Integration audit: 2026-02-07*
