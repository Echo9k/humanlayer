# Domain Pitfalls: v2.0 Integration Architecture

**Domain:** Multi-backend AI session management, desktop app architecture
**Researched:** 2026-02-07

## Critical Pitfalls

Mistakes that cause rewrites or major issues.

### Pitfall 1: FTS5 Not Enabled in SQLite Build

**What goes wrong:** Create FTS5 virtual table fails with "no such module: fts5" error. Search feature completely broken.

**Why it happens:** FTS5 is optional in SQLite, not included in all builds. Default go-sqlite3 doesn't enable it.

**Consequences:**
- Session search doesn't work
- Database migrations fail on user machines
- Silent failure if not caught early (error only appears on FTS5 table creation)

**Prevention:**
1. Compile with `-tags "fts5"` build flag:
   ```bash
   go build -tags "fts5" -o hld ./cmd/hld
   ```

2. Verify FTS5 at startup:
   ```go
   func checkFTS5Support(db *sql.DB) error {
       _, err := db.Exec(`CREATE VIRTUAL TABLE _fts5_test USING fts5(content)`)
       if err != nil {
           return fmt.Errorf("SQLite FTS5 not available: %w", err)
       }
       db.Exec(`DROP TABLE _fts5_test`)
       return nil
   }
   ```

3. Show clear error message to user if FTS5 missing:
   ```
   "Search functionality requires SQLite FTS5. Please update CodeLayer."
   ```

4. Add to build pipeline (Makefile, CI):
   ```makefile
   build: test-fts5
   	go build -tags "fts5" -o hld ./cmd/hld

   test-fts5:
   	@echo "Testing FTS5 support..."
   	@go run -tags "fts5" ./cmd/testfts5
   ```

**Detection:**
- Unit test: Create FTS5 table in test DB
- Integration test: Run full search flow
- User report: "Search isn't working"

---

### Pitfall 2: Provider Event Format Mismatches

**What goes wrong:** Gemini CLI outputs different event format than Claude Code. Conversation events don't parse correctly, sessions show garbled messages.

**Why it happens:** Each AI provider has its own event stream format. Assuming uniform format causes parsing errors.

**Consequences:**
- Gemini sessions fail to display messages
- Tool calls not tracked correctly
- Approval workflow breaks
- Users can't see what Gemini is doing

**Prevention:**
1. Define provider interface with normalized Event type:
   ```go
   type Event struct {
       Type      string      // "message" | "tool_call" | "tool_result"
       Role      string      // "user" | "assistant"
       Content   string
       ToolName  string
       ToolInput map[string]interface{}
       // ... other normalized fields
   }
   ```

2. Each provider implementation maps to standard format:
   ```go
   func (p *GeminiCLIProvider) parseEvent(raw []byte) (Event, error) {
       // Parse Gemini-specific JSON
       // Map to normalized Event struct
       // Handle Gemini-specific edge cases
   }
   ```

3. Validate event format in provider implementation tests:
   ```go
   func TestGeminiEventParsing(t *testing.T) {
       testCases := []struct {
           rawEvent string
           expected Event
       }{
           {`{"type": "message", "text": "Hello"}`, Event{Type: "message", Content: "Hello"}},
           // ... more cases
       }
       // Test each case
   }
   ```

4. Add provider-specific event logging for debugging:
   ```go
   logger.Debug("Raw Gemini event", "event", string(rawEvent))
   ```

**Detection:**
- Gemini sessions show empty messages
- Tool calls don't appear in conversation
- Console errors: "failed to parse event"
- Test failures in provider integration tests

---

### Pitfall 3: Unbounded Session Metadata Growth

**What goes wrong:** FTS5 index grows indefinitely, large notes/tags bloat database, performance degrades over time.

**Why it happens:** No limits on tag count, note length, or indexed content size.

**Consequences:**
- Database file size ballooning (>1GB)
- Search slowdown (FTS5 index too large)
- localStorage quota exceeded (if caching metadata)
- UI slowdown (rendering 100+ tags per session)

**Prevention:**
1. Enforce limits at API layer:
   ```go
   const (
       MaxTags      = 20
       MaxTagLength = 30
       MaxNoteSize  = 50_000 // 50KB, ~10 pages of text
   )

   func (h *Handler) UpdateSessionMetadata(req MetadataUpdateRequest) error {
       if len(req.Tags) > MaxTags {
           return fmt.Errorf("too many tags (max %d)", MaxTags)
       }
       for _, tag := range req.Tags {
           if len(tag) > MaxTagLength {
               return fmt.Errorf("tag too long (max %d chars)", MaxTagLength)
           }
       }
       if len(req.Notes) > MaxNoteSize {
           return fmt.Errorf("notes too large (max %d bytes)", MaxNoteSize)
       }
       // ... proceed with update
   }
   ```

2. Truncate indexed content in FTS5:
   ```sql
   -- Trigger to truncate before FTS indexing
   CREATE TRIGGER sessions_fts_insert AFTER INSERT ON sessions BEGIN
     INSERT INTO sessions_fts(session_id, query, summary, notes, tags)
     VALUES (
       new.id,
       new.query,
       new.summary,
       SUBSTR(COALESCE(new.notes, ''), 1, 50000),  -- Limit indexed notes
       COALESCE(new.tags, '')
     );
   END;
   ```

3. UI validation:
   ```typescript
   <Textarea
     maxLength={50000}
     value={notes}
     onChange={handleNotesChange}
     placeholder="Add notes (max 50,000 characters)"
   />
   ```

4. Periodic cleanup (optional):
   ```go
   // Run monthly: vacuum FTS5 index
   func (s *SQLiteStore) VacuumFTS5() error {
       _, err := s.db.Exec(`INSERT INTO sessions_fts(sessions_fts) VALUES('optimize')`)
       return err
   }
   ```

**Detection:**
- Database file size monitoring
- FTS5 query time metrics
- User reports: "App is slow"
- localStorage quota errors

---

### Pitfall 4: Race Condition in Stage Detection

**What goes wrong:** Multiple conversation events arrive simultaneously, RPI stage detection runs in parallel, stage flips back and forth incorrectly.

**Why it happens:** Async event processing without locking or sequencing.

**Consequences:**
- Stage indicator flickers between stages
- User sees "Research" → "Plan" → "Research" in quick succession
- Incorrect stage recorded in database
- RPI progress visualization breaks

**Prevention:**
1. Use transaction to ensure atomic stage updates:
   ```go
   func (s *SQLiteStore) UpdateStageIfChanged(sessionID string, newStage string) error {
       tx, err := s.db.Begin()
       if err != nil {
           return err
       }
       defer tx.Rollback()

       // Get current stage
       var currentStage string
       err = tx.QueryRow(`SELECT rpi_stage FROM sessions WHERE id = ?`, sessionID).Scan(&currentStage)
       if err != nil {
           return err
       }

       // Only update if different
       if currentStage != newStage {
           _, err = tx.Exec(`UPDATE sessions SET rpi_stage = ? WHERE id = ?`, newStage, sessionID)
           if err != nil {
               return err
           }
       }

       return tx.Commit()
   }
   ```

2. Sequence event processing (single goroutine per session):
   ```go
   // In session manager
   type SessionEventQueue struct {
       events chan ConversationEvent
       done   chan struct{}
   }

   func (q *SessionEventQueue) Start() {
       go func() {
           for event := range q.events {
               // Process events sequentially
               q.processEvent(event)
           }
       }()
   }
   ```

3. Debounce stage changes (only update after 1 second of stability):
   ```go
   var stageChangeTimer *time.Timer

   func handleStageDetection(sessionID, newStage string) {
       if stageChangeTimer != nil {
           stageChangeTimer.Stop()
       }

       stageChangeTimer = time.AfterFunc(1*time.Second, func() {
           updateSessionStage(sessionID, newStage)
       })
   }
   ```

4. Log stage transitions for debugging:
   ```go
   logger.Info("RPI stage changed", "session_id", sessionID, "old_stage", oldStage, "new_stage", newStage)
   ```

**Detection:**
- Unit test: Send rapid events, verify stage stability
- Integration test: Concurrent session updates
- User report: "Stage keeps changing"
- Logs: Multiple stage updates in quick succession

---

### Pitfall 5: Directory Picker Permissions Denied

**What goes wrong:** Tauri dialog.open() fails with permission error on some operating systems or sandboxed environments.

**Why it happens:** macOS Gatekeeper, Linux sandboxing (Flatpak/Snap), Windows UAC restrictions.

**Consequences:**
- Directory picker doesn't open
- User gets cryptic error message
- Feature appears broken, user can't set working directory

**Prevention:**
1. Handle permission errors gracefully:
   ```typescript
   async function handleDirectoryPicker() {
       try {
           const selected = await open({ directory: true })
           if (selected) {
               setWorkingDirectory(selected as string)
           }
       } catch (error) {
           if (error.message.includes('Permission denied')) {
               toast.error('Permission Denied', {
                   description: 'Please grant CodeLayer permission to access files in System Settings → Privacy → Files.',
               })
           } else {
               toast.error('Failed to open directory picker', {
                   description: error.message,
               })
           }
       }
   }
   ```

2. Fallback to text input if picker fails:
   ```typescript
   const [useTextInput, setUseTextInput] = useState(false)

   if (useTextInput) {
       return <Input value={workingDirectory} onChange={...} />
   }

   return (
       <>
           <Button onClick={handleDirectoryPicker}>Browse</Button>
           <Button variant="ghost" onClick={() => setUseTextInput(true)}>Type path manually</Button>
       </>
   )
   ```

3. Document required permissions in setup guide:
   ```markdown
   ## macOS Setup
   Grant CodeLayer "Files and Folders" permission in System Settings → Privacy.

   ## Linux (Flatpak)
   Allow filesystem access: `flatpak override --user --filesystem=home dev.humanlayer.codelayer`
   ```

4. Check permissions at startup (macOS):
   ```rust
   // In Tauri setup
   use tauri::api::dialog;

   fn check_permissions() -> bool {
       // Try to access home directory
       let home = std::env::var("HOME").unwrap();
       std::fs::read_dir(home).is_ok()
   }
   ```

**Detection:**
- User report: "Browse button doesn't work"
- Error logs: "PermissionDenied" or "EACCES"
- Platform-specific: More common on macOS App Store builds

---

## Moderate Pitfalls

Fixable issues, not catastrophic.

### Pitfall 6: Hover Card Performance with Large Sessions

**What goes wrong:** Opening hover card on session with 10,000 events takes 5+ seconds to compute progress.

**Why it happens:** Computing progress on every hover without caching.

**Prevention:**
- Cache computed metadata in memory (5min TTL)
- Compute metadata asynchronously, show "Loading..." state
- Limit progress calculation to recent N events
- Add database index on tool calls

### Pitfall 7: Gemini CLI Not Installed

**What goes wrong:** User selects Gemini provider, but CLI not installed. Silent failure or cryptic error.

**Why it happens:** Assuming Gemini CLI available without checking.

**Prevention:**
- Check for Gemini CLI at startup: `exec.Command("gemini-cli", "--version")`
- Show clear error: "Gemini CLI not found. Install from https://..."
- Gray out provider selector if CLI missing
- Add "Install Gemini CLI" button that opens installation guide

### Pitfall 8: FTS5 Trigger Failures on Bulk Operations

**What goes wrong:** Bulk deleting 100 sessions triggers 100 FTS5 updates, one fails, entire transaction rolls back.

**Why it happens:** SQLite triggers fire per row, any trigger failure fails transaction.

**Prevention:**
- Wrap trigger bodies in `BEGIN ... EXCEPTION ... END` (not in SQLite, requires app-level handling)
- Separate FTS5 updates from main transaction (eventual consistency)
- Rebuild FTS5 index on errors instead of failing transaction

### Pitfall 9: Tags with Commas Breaking Parsing

**What goes wrong:** User creates tag "bug, urgent" with comma, stored as JSON array `["bug, urgent"]`, but UI splits on commas: ["bug", " urgent"].

**Why it happens:** Inconsistent tag parsing (JSON vs comma-delimited).

**Prevention:**
- Store tags as JSON array: `["bug", "urgent"]`
- Never use comma-delimited format
- UI: Add tags via chip input, not comma-separated text field
- Validate: Reject tags containing commas

### Pitfall 10: Context Compaction Creates Infinite Loop

**What goes wrong:** User compacts session A → creates session B → compacts B → creates C → ... → runs out of sessions/context.

**Why it happens:** No limit on compaction depth.

**Prevention:**
- Limit compaction chain depth: Max 5 levels (session → parent → grandparent → ...)
- Show warning: "This session is 5 levels deep. Consider starting fresh instead."
- Disable compact button if depth >= 5

---

## Minor Pitfalls

Annoyances, not blockers.

### Pitfall 11: Search Results Ordering Unpredictable

**What goes wrong:** FTS5 returns results by relevance, but user expects chronological (most recent first).

**Prevention:**
- Add sort parameter to search: `ORDER BY rank` (relevance) or `ORDER BY created_at DESC` (recency)
- UI: Add sort dropdown in search results

### Pitfall 12: Pin Icon Not Visible in Dark Mode

**What goes wrong:** Yellow pin icon on dark background is hard to see.

**Prevention:**
- Use contrasting colors: `text-yellow-400` (dark mode) vs `text-yellow-600` (light mode)
- Add outline: `className="stroke-current"`

### Pitfall 13: Provider Name Case Sensitivity

**What goes wrong:** Backend stores `provider='claude-code'`, frontend checks `provider==='Claude Code'`, doesn't match.

**Prevention:**
- Normalize to lowercase in database: `'claude-code'`, `'gemini-cli'`
- TypeScript enum:
  ```typescript
  export enum Provider {
    ClaudeCode = 'claude-code',
    GeminiCLI = 'gemini-cli',
  }
  ```

### Pitfall 14: Notes Dialog Loses Unsaved Changes on Close

**What goes wrong:** User types notes, clicks outside dialog, notes lost.

**Prevention:**
- Autosave on change (debounced 1 second)
- Show "Unsaved changes" warning on close
- Restore draft from localStorage if dialog reopened

### Pitfall 15: Search Query Too Short, FTS5 Errors

**What goes wrong:** FTS5 MATCH fails on queries < 3 characters with "no such token" error.

**Prevention:**
- Minimum query length: 3 characters
- Show placeholder: "Type at least 3 characters to search"
- Use LIKE fallback for short queries:
  ```sql
  WHERE query LIKE '%' || ? || '%' OR summary LIKE '%' || ? || '%'
  ```

---

## Phase-Specific Warnings

| Phase Topic | Likely Pitfall | Mitigation |
|-------------|---------------|------------|
| **Phase 1: Gemini CLI** | Event format mismatches | Provider interface tests, event normalization |
| **Phase 1: Migrations** | FTS5 not enabled | Build tags, startup check |
| **Phase 2: Search** | Slow queries on large DBs | FTS5 optimization, result limit |
| **Phase 2: Tags** | Tag explosion (100+ per session) | Enforce max 20 tags |
| **Phase 3: Compaction** | Summarization failures | Fallback to manual summary |
| **Phase 3: RPI Stage** | Race conditions in stage updates | Sequential event processing |
| **Phase 4: Directory Picker** | Permission denied errors | Fallback to text input |
| **Phase 4: Hover Cards** | Performance with large sessions | Caching, async computation |
| **Phase 5: Integration** | Provider switching mid-session | Document: Can't change provider after launch |

---

## Sources

### Primary (HIGH confidence)

- **Existing codebase patterns:** SQLite usage, event handling, Tauri integration patterns
- **SQLite FTS5 documentation:** Common pitfalls, trigger behavior, optimization
- **Tauri plugin documentation:** Permission requirements, error handling

### Secondary (MEDIUM confidence)

- **Go concurrency patterns:** Race condition prevention in event processing
- **React performance:** Hover card rendering, caching strategies
- **Desktop app sandboxing:** macOS Gatekeeper, Linux Flatpak/Snap restrictions

### Tertiary (LOW confidence)

- **Gemini CLI specifics:** Event format assumptions (not yet validated with actual Gemini CLI)
- **User behavior:** Compaction loop, tag explosion (hypothetical, not observed yet)

---

## Metadata

**Confidence:** HIGH for SQLite/Tauri/Go pitfalls (proven patterns), MEDIUM for Gemini CLI pitfalls (not yet tested), LOW for user behavior pitfalls (hypothetical)

**Research date:** 2026-02-07
**Valid until:** 90 days (technology pitfalls stable, new Gemini CLI versions may introduce new issues)

---

## Pre-Deployment Checklist

Before shipping v2.0, verify:

- [ ] FTS5 enabled in production builds
- [ ] Provider interface tested with both Claude Code and Gemini CLI
- [ ] Session metadata limits enforced (tags, notes)
- [ ] Race conditions tested (concurrent events)
- [ ] Directory picker permissions documented per platform
- [ ] Hover card caching implemented
- [ ] Gemini CLI availability checked at startup
- [ ] FTS5 triggers handle bulk operations
- [ ] Tag input uses chip component (not comma-delimited text)
- [ ] Compaction depth limited
- [ ] Search query validation (min length)
- [ ] Notes autosave implemented
- [ ] Provider name normalization consistent
- [ ] Pin icon contrast verified in dark mode
- [ ] Search results sortable
