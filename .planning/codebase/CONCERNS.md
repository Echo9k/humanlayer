# Codebase Concerns

**Analysis Date:** 2026-02-07

## Tech Debt

**Session Lifecycle Incomplete:**
- Issue: Session creation only supports draft mode; non-draft direct creation not yet implemented
- Files: `hld/session/manager.go` (line 181)
- Impact: LaunchSession must always create drafts first, cannot create active sessions directly
- Fix approach: Implement direct non-draft session creation in daemon, update API and WUI launch flow

**Approval Manager Retry Logic Not Shipped:**
- Issue: LinkConversationEventToApprovalUsingToolID may fail silently without proper retry logic
- Files: `hld/approval/manager.go` (line 376)
- Impact: Tool approvals could fail to link to conversation events, leaving orphaned data
- Fix approach: Implement retry mechanism with exponential backoff before shipping to production

**Draft Session State Synchronization:**
- Issue: DraftSessionPage doesn't know which draft was created by child component; must refetch all sessions
- Files: `humanlayer-wui/src/pages/DraftSessionPage.tsx` (line 96)
- Impact: Performance overhead; potential race conditions if draft created during refresh
- Fix approach: Pass created session ID from child to parent component via callback

## Known Bugs

**Draft Creation ID Passing:**
- Symptoms: Parent component can't determine which draft was just created, must fetch all sessions
- Files: `humanlayer-wui/src/pages/DraftSessionPage.tsx` (lines 76-98)
- Trigger: Create new draft without existing draft ID in URL
- Workaround: Component works but inefficiently refetches entire session list

**Database Column Order Fragility:**
- Symptoms: Session data appears empty or corrupted after schema changes
- Files: `hld/store/sqlite.go` (multiple SELECT statements)
- Trigger: Adding/removing columns without maintaining exact order in SELECT vs Scan()
- Mitigation: CLAUDE.md documents this explicitly; developers must verify column order matches Scan() parameters (documented fragility)

**ConversationStream Virtual Scrolling Missing:**
- Symptoms: Long conversations slow down UI, all events rendered in DOM
- Files: `humanlayer-wui/src/components/internal/ConversationStream/ConversationStream.tsx` (line 15)
- Trigger: Session with 100+ conversation events
- Workaround: None; performance degrades with large conversations

## Security Considerations

**Dangerous Skip Permissions Expiry Logic:**
- Risk: Time comparison relies on system clock; clock skew could extend or shorten bypass window
- Files: `hld/approval/manager.go` (line 47), `humanlayer-wui/src/components/internal/SessionDetail/components/DraftLauncherForm.tsx` (line 72)
- Current mitigation: Server-side expiry check in approval manager; client-side UI respects expiry
- Recommendations:
  - Use UTC time consistently
  - Add server-side grace period validation
  - Log all permission bypass events for audit trail

**Type Safety in Window Environment Configuration:**
- Risk: Dynamic window properties (`window as any.__HUMANLAYER_DAEMON_URL`) not type-safe
- Files: `humanlayer-wui/src/services/daemon-service.ts` (lines 90-101)
- Current mitigation: Only used in dev/test environments
- Recommendations: Create proper TypeScript declarations for Daemon environment variables

**Tauri Runtime Panic Risks:**
- Risk: Multiple `.unwrap()` calls can panic if conditions not met
- Files: `humanlayer-wui/src-tauri/src/lib.rs` (lines 28, 55, 185, 220), `daemon.rs` (lines 47, 83, 106, 163, 167)
- Current mitigation: Mostly in initialization code; unlikely to trigger in normal operation
- Recommendations: Replace `.unwrap()` with proper error propagation; use `.expect()` with context only in genuinely impossible cases

**Environment Variable Secrets:**
- Risk: `.env` files may contain sensitive API keys
- Files: Not in repo (properly excluded)
- Current mitigation: `.gitignore` configured, CLAUDE.md warns against reading env files
- Recommendations: Continue using separate env files; never commit credentials

## Performance Bottlenecks

**Large Complex React Components:**
- Problem: Multiple components over 1000 lines with 15+ hooks causing re-render overhead
- Files:
  - `AppStore.ts` (1261 lines) - Central state store
  - `ActiveSession.tsx` (1187 lines) - 16 hooks, 8 useState + 8 useEffect
  - `ResponseEditor.tsx` (1179 lines)
  - `SessionTable.tsx` (1166 lines)
- Cause: Monolithic design; should split into smaller, focused components
- Improvement path: Extract sub-components with isolated hooks, use React.memo for expensive renders

**Unoptimized Conversation Rendering:**
- Problem: All ConversationEvent components rendered regardless of viewport visibility
- Files: `humanlayer-wui/src/components/internal/ConversationStream/ConversationStream.tsx` (line 15)
- Cause: TODO(3) indicates virtual scrolling not implemented
- Improvement path: Implement react-window or similar virtualization; measure impact with 500+ event sessions

**180+ useEffect Hooks Across WUI:**
- Problem: High hook count indicates significant re-rendering and potential race conditions
- Files: All React components in `humanlayer-wui/src/components/`
- Cause: Component-level state management before proper Zustand migration
- Improvement path: Audit useEffect dependencies; move state to AppStore where possible; consolidate effect logic

**Promise Handling Patterns:**
- Problem: 22 `.then()/.catch()` chains found instead of async/await
- Files: Multiple TypeScript files in WUI
- Cause: Legacy code patterns
- Improvement path: Systematically migrate to async/await for readability and error handling

## Fragile Areas

**Session Manager Initialization:**
- Files: `hld/session/manager.go` (lines 41-89)
- Why fragile: Claude client initialization happens asynchronously in background; caller can't verify availability
- Safe modification: Always check claudeClientErr before assuming client is available; add health check endpoint
- Test coverage: Manager initialization tested but Claude unavailability edge case may not be fully covered

**Draft Session State Machine:**
- Files: `humanlayer-wui/src/pages/DraftSessionPage.tsx`
- Why fragile: Complex state synchronization between parent/child components; multiple refresh points
- Safe modification: Add explicit state machine for draft lifecycle (new → loaded → submitted)
- Test coverage: Limited test coverage for draft creation flow

**SQL Migration System:**
- Files: `hld/store/sqlite.go` (lines 236-299)
- Why fragile: Column existence checks via pragma; ALTER TABLE failures leave partial state
- Safe modification: Wrap migrations in transactions; add rollback on failure
- Test coverage: Migration tests exist but edge cases (corrupted schema) may not be handled

**Response Editor State:**
- Files: `humanlayer-wui/src/components/internal/SessionDetail/components/ResponseEditor.tsx` (1179 lines)
- Why fragile: Large component with complex TipTap editor state; keyboard shortcut conflicts possible
- Safe modification: Extract keyboard handling to custom hook; separate editor state from component
- Test coverage: Editor state management needs explicit test coverage

**Approval Linking Logic:**
- Files: `hld/approval/manager.go` (lines 370-400)
- Why fragile: TODO(1) indicates retry not shipped; single failure orphans approval record
- Safe modification: Implement retry queue before shipping to production
- Test coverage: Single-attempt scenario tested; retry scenarios not covered

## Scaling Limits

**SQLite Database Concurrency:**
- Current capacity: Single writer, multiple readers (WAL mode enables some concurrency)
- Limit: Heavy concurrent writes will fail; sessions data can block approvals
- Scaling path: Migrate to PostgreSQL for multi-writer concurrency if daemon scales beyond single process

**AppStore Global State:**
- Current capacity: In-memory Set/Map for 100-1000 sessions typical
- Limit: selectedSessions Set, notifiedItems Set, pendingUpdates Map not garbage collected
- Scaling path: Implement LRU eviction for notification cache; pagination for very large session lists

**Conversation Event Memory:**
- Current capacity: Loaded entirely in memory; 1000+ events become slow
- Limit: Rendering 1000+ events with full DOM nodes causes browser memory spike
- Scaling path: Implement windowed loading; pagination; or virtual scrolling for large sessions

**Daemon Socket Connection Pool:**
- Current capacity: Single HTTP client connection per request
- Limit: Bottleneck with many simultaneous operations
- Scaling path: Connection pooling, or switch to persistent WebSocket connection

## Dependencies at Risk

**Tauri Version Mismatches:**
- Risk: Monorepo has separate Cargo.lock files; version conflicts between `humanlayer-wui/src-tauri` and system
- Impact: `bun run tauri build` fails with "Found version mismatched Tauri packages" error
- Workaround: Run `cd src-tauri && cargo update` before building
- Migration plan: Unify Tauri version management; consider workspace Cargo.toml

**TipTap Editor Complexity:**
- Risk: ResponseEditor depends on TipTap with custom extensions; major version upgrades risky
- Files: `humanlayer-wui/src/components/internal/SessionDetail/components/ResponseEditor.tsx`
- Impact: Editor state management tightly coupled to TipTap internals
- Migration plan: Minimize TipTap API usage; consider simpler rich text alternatives if possible

**MCP Protocol Stability:**
- Risk: Model Context Protocol (MCP) integration in `hld/session/manager.go` uses early SDK
- Files: `hld/session/manager.go` (MCP server configuration), `humanlayer-ts-vercel-ai-sdk`
- Impact: Protocol spec changes require code updates across TypeScript/Go implementations
- Migration plan: Monitor MCP spec releases; pin to stable versions; abstract MCP client behind interface

## Missing Critical Features

**Session Interruption Not Reversible:**
- Problem: Once session interrupted, cannot resume or undo
- Files: `humanlayer-wui/src/AppStore.ts` (interruptSession method)
- Blocks: Users cannot recover from accidental interruption

**Bulk Operations Lack Confirmation:**
- Problem: Bulk archive, delete, delete-draft operations proceed after brief toast
- Files: `humanlayer-wui/src/components/internal/SessionTable.tsx`
- Blocks: Risk of accidental data loss on multi-select operations

**Audit Trail for Approvals Missing:**
- Problem: No logging of who approved/denied approvals or when
- Files: `hld/approval/manager.go`
- Blocks: Cannot trace approval decisions; security/compliance gap

**MCP Server Dynamic Discovery Missing:**
- Problem: MCP servers must be manually configured; no auto-discovery mechanism
- Files: `humanlayer-wui/src/components/MCPServerSelector.tsx`
- Blocks: Users must know MCP server addresses; difficult UX for dynamic environments

## Test Coverage Gaps

**Draft Session Creation Flow:**
- What's not tested: Parent-child communication when draft created; session refresh timing
- Files: `humanlayer-wui/src/pages/DraftSessionPage.tsx`, `humanlayer-wui/src/components/internal/SessionDetail/components/DraftLauncherForm.tsx`
- Risk: Race conditions between draft creation and parent refresh; timing-dependent failures
- Priority: High - affects core workflow

**Database Migration Edge Cases:**
- What's not tested: Schema corruption recovery; partial migration failures; concurrent access during migration
- Files: `hld/store/sqlite.go` (migration system)
- Risk: Database inaccessible if migration fails halfway
- Priority: High - affects production deployments

**Approval Retry Logic:**
- What's not tested: Network failures during LinkConversationEventToApprovalUsingToolID
- Files: `hld/approval/manager.go`
- Risk: Orphaned approval records; silent failures
- Priority: Critical - blocking production release per TODO(1)

**Session Interruption Edge Cases:**
- What's not tested: Interrupt during startup, during completing, or with pending approvals
- Files: `humanlayer-wui/src/AppStore.ts`, `hld/session/manager.go`
- Risk: Dangling processes; inconsistent state
- Priority: High - core feature

**Type-Safe Conversation Events:**
- What's not tested: Type safety of conversation: any[] in AppStore
- Files: `humanlayer-wui/src/AppStore.ts` (line 36)
- Risk: Type mismatches cause runtime errors in ConversationStream
- Priority: Medium - improves developer experience

**Large Component Re-render Prevention:**
- What's not tested: React.memo effectiveness; unnecessary re-renders in ActiveSession
- Files: `humanlayer-wui/src/components/internal/SessionDetail/components/ActiveSession.tsx`
- Risk: Performance degradation with large session lists
- Priority: Medium - affects user experience at scale

**Tauri Window State Persistence:**
- What's not tested: Window state restoration on app reopen; edge cases with multi-monitor setups
- Files: `humanlayer-wui/src-tauri/src/lib.rs` (WindowState struct)
- Risk: Windows appear off-screen or oversized
- Priority: Low - cosmetic but annoying

---

*Concerns audit: 2026-02-07*
