# Technology Stack

**Analysis Date:** 2026-02-07

## Languages

**Primary:**
- TypeScript 5.6-5.9 - Frontend (React), CLI tools (hlyr), SDK client libraries
- Go 1.21-1.24 - Backend daemon (hld), client SDK (claudecode-go)
- Rust 2021 - Tauri desktop shell (humanlayer-wui)

**Secondary:**
- Python - SDK available (humanlayer)
- JavaScript - Configuration and build scripts

## Runtime

**Environment:**
- Node.js ≥20 - TypeScript projects, hlyr CLI, humanlayer-ts SDK
- Go 1.21-1.24 - hld daemon, claudecode-go SDK
- Tauri 2.7 - Desktop application runtime (Chromium-based)

**Package Manager:**
- bun@1.2.23 - Root workspace package manager (monorepo)
- npm - Alternative for individual TypeScript packages
- go - Go module system
- Cargo - Rust dependency management
- Poetry - Python SDK dependency management

## Frameworks

**Core:**
- React 19.1.0 - Frontend UI (CodeLayer WUI)
- Tauri 2.7 - Desktop app shell wrapping React frontend
- Gin 1.10.1 (Go) - HTTP API framework for hld daemon
- Vite 6.3.5 - Frontend build tool and dev server

**UI Components:**
- Radix UI - Unstyled, accessible component primitives
- ShadCN/UI - Radix-based pre-styled components (recommended pattern)
- TailwindCSS 4.1.10 - Utility-first CSS framework
- TipTap 3.0.9 - Rich text/markdown editor with extensions
- Lucide React 0.528.0 - Icon library

**State Management:**
- Zustand 5.0.5 - Global state management (AppStore)
- React Router 7.6.3 - Frontend routing

**Testing:**
- Jest 29.7.0 - Unit testing (humanlayer-ts SDK)
- Vitest 3.1.4 - Unit testing (hlyr, alternative to Jest)
- Bun test runner - Unit testing (humanlayer-wui, native Bun runtime)
- Go testify - Go assertion library
- Go standard testing package

**Build/Dev:**
- Turbo 2.5.8 - Monorepo task orchestration
- tsup 8.5.0 - TypeScript bundler (hlyr CLI)
- tsc 5.6-5.9 - TypeScript compiler
- Vite 6.3.5 - Development server and build tool
- Tauri CLI 2 - Desktop app build and dev commands
- Cargo (Rust) - Rust build system

**Dev Tools:**
- ESLint 9.29.0 - Code linting
- Prettier 3.5.3 - Code formatting
- Biome 2.2.6 - Alternative linter/formatter (monorepo)
- TypeScript ESLint - TypeScript linting rules

## Key Dependencies

**Critical:**
- @tauri-apps/* - Tauri plugins: API, clipboard, dialog, filesystem, global shortcuts, logging, notifications, opener
- gin-gonic/gin - REST API framework for hld daemon
- mattn/go-sqlite3 - SQLite driver for Go
- getkin/kin-openapi - OpenAPI specification parsing (Go)

**Frontend UI:**
- @radix-ui/* - 11 Radix UI component packages (checkbox, collapsible, dialog, dropdown, label, popover, scroll-area, select, slot, switch, tabs, tooltip)
- class-variance-authority 0.7.1 - Composable component styling
- clsx 2.1.1 - Conditional CSS class utilities
- cmdk 1.1.1 - Command palette/search component

**Markdown & Rich Text:**
- react-markdown 9.0.0 - Markdown rendering
- remark-gfm 4.0.0 - GitHub Flavored Markdown support
- react-syntax-highlighter 15.5.0 - Code syntax highlighting
- ansi-regex 6.1.0 - ANSI escape sequence parsing
- strip-ansi 7.1.0 - Remove ANSI escape codes

**Observability & Analytics:**
- @sentry/react 10.10.0 - Error tracking and reporting
- @sentry/vite-plugin 4.3.0 - Sentry integration with Vite
- posthog-js 1.279.3 - Product analytics

**Utilities:**
- date-fns 4.1.0 - Date manipulation library
- nanoid 5.1.6 - URL-friendly unique ID generator
- lodash.keyby 4.6.0 - Lodash utility for keying arrays
- next-themes 0.4.6 - Theme (dark/light mode) management
- react-hotkeys-hook 5.1.0 - Keyboard shortcut handling
- react-resizable-panels 4.4.1 - Resizable panel component
- fuzzy 0.1.3 - Fuzzy matching
- lowlight 3.3.0 - Code highlighting

**CLI & Terminal:**
- @clack/prompts 0.11.0 - Beautiful CLI prompts
- chalk 5.4.1 - Terminal color output
- commander 14.0.0 - CLI argument parsing
- dotenv 16.5.0 - Environment variable loading
- @modelcontextprotocol/sdk 1.12.0 - MCP (Model Context Protocol) SDK

**Go Dependencies:**
- mark3labs/mcp-go 0.37.0 - MCP server implementation (Go)
- r3labs/sse 2.10.0 - Server-sent events (Go)
- spf13/viper 1.20.1 - Configuration management (Go)
- stretchr/testify 1.11.1 - Testing assertions (Go)
- go.uber.org/mock 0.5.2 - Mock code generation (Go)
- google/uuid 1.6.0 - UUID generation (Go)

**Internal SDKs:**
- @humanlayer/sdk - TypeScript SDK package (local workspace)
- @humanlayer/hld-sdk - TypeScript bindings for hld Go API (generated from OpenAPI)

## Configuration

**Environment:**
- Development: Uses `daemon-main.db` SQLite database (separate from production)
- Production: Uses `daemon.db` SQLite database, nightly uses `daemon-nightly.db`
- Configuration via environment variables (Vite: `VITE_*` prefixed for frontend)
- Configuration files: `.env.example`, `.env.local.example` in humanlayer-wui

**Build:**
- `vite.config.ts` - Vite build configuration with Sentry plugin support
- `tsconfig.json` - TypeScript configuration (root + per-package)
- `tsconfig.node.json` - Node-specific TypeScript configuration
- `.prettierrc` / `prettier.config.cjs` - Code formatting rules
- `.eslintrc.*` / `eslint.config.mjs` - Linting configuration
- `jest.config.cjs` - Jest testing configuration
- `vitest.config.ts` - Vitest testing configuration
- `Cargo.toml` - Rust dependencies and build configuration
- `tauri.conf.json` - Tauri desktop app configuration
- `go.mod` - Go module definitions

**TypeScript:**
- Strict mode enabled
- Path aliases: `@` maps to `src/`
- Source maps enabled for production builds (for Sentry)
- Module: ESM (modern module system)

## Platform Requirements

**Development:**
- Node.js 20+ with bun 1.2.23 or npm
- Go 1.21+ (varies by project: 1.24 for hld, 1.21 for claudecode-go)
- Rust 2021 edition (for Tauri desktop builds)
- Python 3.8+ (for Python SDK development with Poetry)
- Git (version control)
- SQLite 3 (for daemon database)

**Production:**
- Tauri desktop app bundles for Linux (deb, rpm), macOS (dmg, app), Windows (msi)
- Daemon runs on Linux/macOS/Windows
- CLI (hlyr) runs on any system with Node.js 16+
- Cloud backend: HumanLayer Cloud API (https://api.humanlayer.dev/humanlayer/v1)

**Deployment:**
- Linux/macOS/Windows desktop applications via Tauri
- Command-line tool distribution via npm
- Go daemon binary bundled with desktop app or standalone
- Python SDK via PyPI (poetry build)
- TypeScript SDK via npm registry

---

*Stack analysis: 2026-02-07*
