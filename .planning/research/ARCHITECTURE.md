# Architecture Integration: v2.0 Features

**Project:** CodeLayer v2.0 (Gemini CLI, Session Intelligence, RPI Flow)
**Researched:** 2026-02-07
**Confidence:** HIGH

## Executive Summary

v2.0 adds six major feature categories to the existing Tauri+React+Go stack:
1. **Gemini CLI as alternative session backend** (alongside Claude Code)
2. **Session metadata** (search, tags, pins, notes)
3. **Context compaction** (create new session with summary)
4. **RPI flow tracking** (Research → Plan → Implement stages)
5. **Directory picker** (Tauri native dialog)
6. **Enhanced session hover** (computed metadata display)

All features integrate cleanly with existing architecture through:
- **SQLite schema extensions** (new columns, no table rewrites)
- **JSON-RPC API additions** (backward compatible, new methods)
- **Frontend component additions** (no rewrites, new UI layers)
- **Provider abstraction** (Claude Code and Gemini CLI as pluggable backends)

**Key insight:** The existing architecture was designed for extensibility. Session management, event tracking, and JSON-RPC APIs all support these additions without breaking changes.

## Current Architecture (Baseline)

### System Topology

```
┌─────────────────────────────────────────────────────────────┐
│                    FRONTEND (Tauri + React)                  │
│  humanlayer-wui/src/                                         │
│  ├── components/    (UI components)                          │
│  ├── lib/daemon/    (HTTPDaemonClient, HLDClient SDK)        │
│  ├── stores/        (Zustand state management)               │
│  └── hooks/         (React hooks, hotkeys)                   │
└─────────────────────────────┬───────────────────────────────┘
                              │ HTTP (JSON-RPC)
                              │ SSE (events)
┌─────────────────────────────▼───────────────────────────────┐
│                   BACKEND DAEMON (Go)                        │
│  hld/                                                        │
│  ├── api/           (HTTP handlers, OpenAPI spec)           │
│  ├── rpc/           (JSON-RPC types)                         │
│  ├── store/         (SQLite operations)                      │
│  └── server/        (Daemon orchestration)                   │
└─────────────────────────────┬───────────────────────────────┘
                              │ SQLite
┌─────────────────────────────▼───────────────────────────────┐
│                        DATABASE                              │
│  ~/.humanlayer/daemon.db                                     │
│  ├── sessions                                                │
│  ├── conversation_events                                     │
│  ├── approvals                                               │
│  ├── mcp_servers                                             │
│  └── user_settings                                           │
└──────────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────────┐
│              SESSION PROVIDERS (Parallel)                     │
│  ┌──────────────────────┐  ┌──────────────────────┐         │
│  │   Claude Code        │  │   Gemini CLI         │         │
│  │  (claudecode-go SDK) │  │  (NEW - v2.0)        │         │
│  │                      │  │                      │         │
│  │  hlyr → MCP →        │  │  gemini-cli →        │         │
│  │  Claude.ai API       │  │  Google AI API       │         │
│  └──────────────────────┘  └──────────────────────┘         │
│           ▲                          ▲                        │
│           └──────────────┬───────────┘                        │
│                          │                                    │
│              hld session launcher                             │
└──────────────────────────────────────────────────────────────┘
```

### Data Flow

**Session Creation:**
```
User (Frontend) → launchSession RPC → hld API handler
  → SQLite (INSERT sessions)
  → Provider launcher (Claude Code SDK OR Gemini CLI)
  → SSE updates → Frontend subscription
```

**Conversation Tracking:**
```
Provider (Claude/Gemini) → streaming events
  → hld event processor → SQLite (INSERT conversation_events)
  → SSE broadcast → Frontend (renders in chat)
```

**Approvals:**
```
Tool call → conversation_event (approval_status='pending')
  → Frontend shows approval UI
  → User approves/denies → sendDecision RPC
  → hld updates approval status → Provider continues
```

### SQLite Schema (Current)

| Table | Key Columns | Purpose |
|-------|-------------|---------|
| `sessions` | id, run_id, claude_session_id, parent_session_id, status, query, working_dir, model, archived, deleted_at | Session metadata and lifecycle |
| `conversation_events` | id, session_id, event_type, role, content, tool_name, approval_status | Chat messages, tool calls, results |
| `approvals` | id, session_id, status, tool_name, tool_input | Local approvals (not cloud) |
| `mcp_servers` | id, session_id, name, command, args_json | MCP server configs per session |
| `file_snapshots` | id, tool_id, session_id, file_path, content | File state before edits |
| `user_settings` | id, advanced_providers | Global user preferences |

## v2.0 Architecture Changes

### 1. Gemini CLI as Second Backend

**Problem:** Current architecture assumes Claude Code as the only session provider. Need to support Gemini CLI as an alternative.

**Solution:** Provider abstraction layer in hld with unified session interface.

#### Database Schema Changes

```sql
-- Add provider column to sessions table (Migration 9)
ALTER TABLE sessions ADD COLUMN provider TEXT NOT NULL DEFAULT 'claude-code';
-- Options: 'claude-code' | 'gemini-cli'

-- Rename claude_session_id to provider_session_id for clarity
ALTER TABLE sessions ADD COLUMN provider_session_id TEXT;
UPDATE sessions SET provider_session_id = claude_session_id WHERE claude_session_id IS NOT NULL;
-- Keep claude_session_id for backward compatibility, deprecate over time

-- Add index for provider queries
CREATE INDEX IF NOT EXISTS idx_sessions_provider ON sessions(provider);
```

#### Backend Component: Provider Interface

**New file:** `hld/providers/provider.go`

```go
package providers

import (
	"context"
	"io"
)

// Provider defines the interface for session backends (Claude Code, Gemini CLI)
type Provider interface {
	// Name returns provider identifier: "claude-code" | "gemini-cli"
	Name() string

	// Launch starts a new session with given configuration
	Launch(ctx context.Context, config SessionConfig) (*Session, error)

	// Continue resumes an existing session with new message
	Continue(ctx context.Context, sessionID string, message string) error

	// Interrupt stops a running session
	Interrupt(ctx context.Context, sessionID string) error

	// StreamEvents returns an event stream for the session
	StreamEvents(ctx context.Context, sessionID string) (<-chan Event, error)
}

type SessionConfig struct {
	Query                string
	WorkingDir           string
	Model                string
	SystemPrompt         string
	AdditionalDirectories []string
	MCPServers           []MCPServer
	// ... other config fields
}

type Event struct {
	Type      string      // "message" | "tool_call" | "tool_result" | "status"
	Data      interface{} // Event-specific payload
	Timestamp time.Time
}
```

**Implementation:** `hld/providers/claudecode/provider.go`

```go
package claudecode

import "github.com/humanlayer/humanlayer/claudecode-go"

type ClaudeCodeProvider struct {
	client *claudecode.Client
}

func (p *ClaudeCodeProvider) Name() string {
	return "claude-code"
}

func (p *ClaudeCodeProvider) Launch(ctx context.Context, config SessionConfig) (*Session, error) {
	// Existing claudecode-go SDK integration
	// ... implementation
}
```

**Implementation:** `hld/providers/gemini/provider.go`

```go
package gemini

type GeminiCLIProvider struct {
	// Gemini CLI wrapper
}

func (p *GeminiCLIProvider) Name() string {
	return "gemini-cli"
}

func (p *GeminiCLIProvider) Launch(ctx context.Context, config SessionConfig) (*Session, error) {
	// Shell out to `gemini-cli` command
	// Parse streaming JSON events
	// Map to unified Event format
}
```

#### Frontend Changes

**New UI component:** `ProviderSelector.tsx`

```typescript
// In draft launcher, add provider dropdown
interface ProviderOption {
  id: 'claude-code' | 'gemini-cli'
  name: string
  model: string // Default model for provider
}

const providers: ProviderOption[] = [
  { id: 'claude-code', name: 'Claude Code', model: 'sonnet' },
  { id: 'gemini-cli', name: 'Gemini CLI', model: 'gemini-2.0-flash-exp' },
]

// Add to DraftLauncherInput
<Select value={selectedProvider} onValueChange={setSelectedProvider}>
  {providers.map(p => (
    <SelectItem key={p.id} value={p.id}>{p.name}</SelectItem>
  ))}
</Select>
```

**RPC call modification:**

```typescript
// In HTTPDaemonClient.launchSession()
await this.client!.createSession({
  query: params.query,
  provider: params.provider, // NEW: 'claude-code' | 'gemini-cli'
  model: params.model,
  // ... existing params
})
```

#### Build Order
1. Add `provider` column to SQLite schema (migration)
2. Create provider interface in Go (`hld/providers/provider.go`)
3. Refactor existing Claude Code launcher to implement interface
4. Add Gemini CLI provider implementation
5. Update RPC handler to dispatch based on provider
6. Add frontend provider selector component
7. Integration testing with both providers

**Risk:** Gemini CLI event format may differ from Claude Code. Mitigation: Provider implementation maps to unified Event type.

---

### 2. Session Search, Tags, Pins, Notes

**Problem:** Users need to organize and find sessions among hundreds of entries. Current system only has `archived` boolean and `working_dir` grouping.

**Solution:** Add metadata columns and full-text search with SQLite FTS5.

#### Database Schema Changes

```sql
-- Migration 10: Add session metadata
ALTER TABLE sessions ADD COLUMN tags TEXT; -- JSON array: ["bug", "feature-x"]
ALTER TABLE sessions ADD COLUMN pinned BOOLEAN DEFAULT 0;
ALTER TABLE sessions ADD COLUMN notes TEXT; -- Markdown notes

-- Create FTS5 virtual table for full-text search
CREATE VIRTUAL TABLE IF NOT EXISTS sessions_fts USING fts5(
  session_id UNINDEXED,
  query,
  summary,
  notes,
  tags,
  content='sessions',
  content_rowid='rowid'
);

-- Populate FTS table with existing data
INSERT INTO sessions_fts(session_id, query, summary, notes, tags)
SELECT id, query, summary, COALESCE(notes, ''), COALESCE(tags, '') FROM sessions;

-- Trigger to keep FTS in sync
CREATE TRIGGER sessions_fts_insert AFTER INSERT ON sessions BEGIN
  INSERT INTO sessions_fts(session_id, query, summary, notes, tags)
  VALUES (new.id, new.query, new.summary, COALESCE(new.notes, ''), COALESCE(new.tags, ''));
END;

CREATE TRIGGER sessions_fts_update AFTER UPDATE ON sessions BEGIN
  UPDATE sessions_fts SET
    query = new.query,
    summary = new.summary,
    notes = COALESCE(new.notes, ''),
    tags = COALESCE(new.tags, '')
  WHERE session_id = new.id;
END;

CREATE TRIGGER sessions_fts_delete AFTER DELETE ON sessions BEGIN
  DELETE FROM sessions_fts WHERE session_id = old.id;
END;

-- Index for pinned sessions
CREATE INDEX IF NOT EXISTS idx_sessions_pinned ON sessions(pinned) WHERE pinned = 1;
```

#### Backend RPC Methods

**New methods in `hld/api/handlers/sessions.go`:**

```go
// SearchSessions searches across query, summary, notes, tags
func (h *Handler) SearchSessions(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("query")
	limit := getIntParam(r, "limit", 50)

	// FTS5 MATCH query
	results, err := h.store.SearchSessions(r.Context(), query, limit)
	// Returns ranked results with snippets
}

// UpdateSessionMetadata updates tags, notes, pinned
func (h *Handler) UpdateSessionMetadata(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string   `json:"session_id"`
		Tags      []string `json:"tags,omitempty"`
		Notes     string   `json:"notes,omitempty"`
		Pinned    *bool    `json:"pinned,omitempty"`
	}

	// Partial updates - only update provided fields
	err := h.store.UpdateSessionMetadata(req)
}
```

**Store implementation:** `hld/store/sqlite.go`

```go
func (s *SQLiteStore) SearchSessions(ctx context.Context, query string, limit int) ([]Session, error) {
	// Use FTS5 MATCH for full-text search
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.* FROM sessions s
		JOIN sessions_fts fts ON s.id = fts.session_id
		WHERE sessions_fts MATCH ?
		ORDER BY rank
		LIMIT ?
	`, query, limit)
	// Parse and return results
}

func (s *SQLiteStore) UpdateSessionMetadata(ctx context.Context, sessionID string, updates MetadataUpdates) error {
	// Build dynamic UPDATE statement based on provided fields
	// JSON serialize tags array
	// Update sessions table
}
```

#### Frontend Components

**New component:** `SessionSearch.tsx`

```typescript
// Global search component (Cmd+K shortcut)
export function SessionSearch() {
  const [query, setQuery] = useState('')
  const [results, setResults] = useState<Session[]>([])

  // Debounced search as user types
  const debouncedSearch = useDebouncedCallback(async (q: string) => {
    const { data } = await daemonClient.searchSessions({ query: q, limit: 20 })
    setResults(data)
  }, 300)

  return (
    <CommandDialog open={open} onOpenChange={setOpen}>
      <CommandInput placeholder="Search sessions..." onValueChange={debouncedSearch} />
      <CommandList>
        {results.map(session => (
          <CommandItem key={session.id} onSelect={() => navigateToSession(session.id)}>
            <div>
              <div>{session.summary || session.query}</div>
              <div className="text-xs text-muted">
                {session.tags?.map(tag => <Badge key={tag}>{tag}</Badge>)}
              </div>
            </div>
          </CommandItem>
        ))}
      </CommandList>
    </CommandDialog>
  )
}
```

**Enhanced session list row:**

```typescript
// In SessionTable.tsx row rendering
<TableRow>
  {/* Existing columns */}
  <TableCell>
    {session.pinned && <Pin className="h-4 w-4 text-yellow-500" />}
    {session.tags?.map(tag => (
      <Badge key={tag} variant="secondary">{tag}</Badge>
    ))}
  </TableCell>
  <TableCell>
    <DropdownMenu>
      <DropdownMenuItem onClick={() => openTagEditor(session.id)}>
        Edit Tags
      </DropdownMenuItem>
      <DropdownMenuItem onClick={() => togglePin(session.id)}>
        {session.pinned ? 'Unpin' : 'Pin'}
      </DropdownMenuItem>
      <DropdownMenuItem onClick={() => openNotesDialog(session.id)}>
        Add Note
      </DropdownMenuItem>
    </DropdownMenu>
  </TableCell>
</TableRow>
```

**Notes editor component:**

```typescript
// Dialog with markdown editor for session notes
export function SessionNotesDialog({ session }: { session: Session }) {
  const [notes, setNotes] = useState(session.notes || '')

  const handleSave = async () => {
    await daemonClient.updateSession(session.id, { notes })
    toast.success('Notes saved')
  }

  return (
    <Dialog>
      <DialogContent>
        <DialogTitle>Session Notes</DialogTitle>
        <Textarea value={notes} onChange={e => setNotes(e.target.value)} rows={10} />
        <Button onClick={handleSave}>Save</Button>
      </DialogContent>
    </Dialog>
  )
}
```

#### Build Order
1. Add metadata columns to SQLite (migration)
2. Create FTS5 virtual table and triggers
3. Add backend RPC methods (search, updateMetadata)
4. Add search to HTTPDaemonClient
5. Build SessionSearch component (Cmd+K)
6. Add tag badges to session list
7. Build tag editor component
8. Build notes dialog component
9. Add pin icon and toggle handler

**Risk:** FTS5 not available in some SQLite builds. Mitigation: Bundle SQLite with FTS5 enabled in Tauri app.

---

### 3. Context Compaction (New Session from Summary)

**Problem:** Sessions grow large, context windows fill up. Users need to start fresh while preserving continuity.

**Solution:** "Compact" button that summarizes current session and creates new session with summary as initial context.

#### Backend Flow

**New RPC method:** `CompactSession`

```go
func (h *Handler) CompactSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string `json:"session_id"`
	}
	json.NewDecoder(r.Body).Decode(&req)

	// 1. Get current session and all conversation events
	session := h.store.GetSession(req.SessionID)
	events := h.store.GetConversationEvents(req.SessionID)

	// 2. Generate summary using provider's model
	summary := h.summarizeSession(session, events)
	// Uses same AI model as session (Claude or Gemini) with prompt:
	// "Summarize the key accomplishments and current state of this session..."

	// 3. Create new session with summary as system prompt
	newSession := h.store.CreateSession(SessionConfig{
		Query: "Continue from previous session",
		WorkingDir: session.WorkingDir,
		Provider: session.Provider,
		Model: session.Model,
		ParentSessionID: session.ID, // Link to parent
		AppendSystemPrompt: fmt.Sprintf(
			"Previous session summary:\n%s\n\nContinue from here.",
			summary,
		),
	})

	// 4. Return new session ID
	json.NewEncoder(w).Encode(map[string]string{
		"new_session_id": newSession.ID,
		"summary": summary,
	})
}
```

**Summarization helper:**

```go
func (h *Handler) summarizeSession(session Session, events []ConversationEvent) string {
	// Build prompt from conversation history
	prompt := "Summarize this AI coding session:\n\n"
	for _, event := range events {
		if event.Role == "user" {
			prompt += fmt.Sprintf("User: %s\n", event.Content)
		} else if event.Role == "assistant" {
			prompt += fmt.Sprintf("Assistant: %s\n", truncate(event.Content, 200))
		}
	}
	prompt += "\n\nProvide a concise summary of what was accomplished and the current state."

	// Call provider's AI model
	provider := h.getProviderForSession(session)
	summary, err := provider.GenerateSummary(context.Background(), prompt)
	if err != nil {
		// Fallback: extract key messages
		return h.fallbackSummary(events)
	}
	return summary
}
```

#### Frontend Component

**Button in session header:**

```typescript
// In SessionDetail header
export function SessionHeader({ session }: { session: Session }) {
  const handleCompact = async () => {
    const { new_session_id, summary } = await daemonClient.compactSession(session.id)

    toast.success('Session compacted', {
      description: summary,
      action: {
        label: 'Open New Session',
        onClick: () => navigateToSession(new_session_id),
      },
    })
  }

  return (
    <div className="flex items-center gap-2">
      <h2>{session.summary || session.query}</h2>
      <Tooltip>
        <TooltipTrigger asChild>
          <Button variant="ghost" size="sm" onClick={handleCompact}>
            <Minimize2 className="h-4 w-4" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>
          Compact session (create new session with summary)
        </TooltipContent>
      </Tooltip>
    </div>
  )
}
```

**Context indicator:**

```typescript
// Show context usage in status bar
export function ContextIndicator({ session }: { session: Session }) {
  const { effectiveContextTokens, contextLimit } = session
  const percentage = (effectiveContextTokens / contextLimit) * 100

  return (
    <div className="flex items-center gap-1">
      <span className="text-xs">Context:</span>
      <Progress value={percentage} className="w-20 h-2" />
      <span className="text-xs">{percentage.toFixed(0)}%</span>
      {percentage > 80 && (
        <Badge variant="warning">Consider compacting</Badge>
      )}
    </div>
  )
}
```

#### Build Order
1. Add `CompactSession` RPC method in hld
2. Implement summarization with provider AI call
3. Add fallback summary extraction
4. Add `compactSession` to HTTPDaemonClient
5. Build compact button in session header
6. Add context usage indicator
7. Add toast with "Open New Session" action

**Risk:** Summarization quality depends on AI model. Mitigation: Provide manual summary option if auto-summary unsatisfactory.

---

### 4. RPI Flow State Tracking

**Problem:** Users follow Research → Plan → Implement workflow but have no visibility into which stage a session is in.

**Solution:** Track RPI stage markers in conversation events and display current stage in UI.

#### Database Schema

```sql
-- Migration 11: Add RPI tracking
ALTER TABLE sessions ADD COLUMN rpi_stage TEXT DEFAULT 'research';
-- Options: 'research' | 'plan' | 'implement' | 'review' | 'complete'

-- Track stage transitions in conversation events
ALTER TABLE conversation_events ADD COLUMN rpi_marker TEXT;
-- Set when assistant emits stage markers like "## Research Phase" or "## Implementation"

CREATE INDEX IF NOT EXISTS idx_sessions_rpi_stage ON sessions(rpi_stage);
```

#### Backend Logic

**Stage detection:** Parse assistant messages for RPI markers

```go
func (h *Handler) detectRPIStageChange(event ConversationEvent) *string {
	if event.Role != "assistant" {
		return nil
	}

	content := strings.ToLower(event.Content)

	// Look for markdown headers indicating stage
	if strings.Contains(content, "## research") || strings.Contains(content, "## researching") {
		stage := "research"
		return &stage
	}
	if strings.Contains(content, "## plan") || strings.Contains(content, "## planning") {
		stage := "plan"
		return &stage
	}
	if strings.Contains(content, "## implement") || strings.Contains(content, "## building") {
		stage := "implement"
		return &stage
	}
	if strings.Contains(content, "## review") {
		stage := "review"
		return &stage
	}

	return nil
}

// Update session stage when marker detected
func (h *Handler) onConversationEvent(sessionID string, event ConversationEvent) {
	if stage := h.detectRPIStageChange(event); stage != nil {
		h.store.UpdateSession(sessionID, SessionUpdates{
			RPIStage: stage,
		})

		// Also mark the event
		h.store.UpdateConversationEvent(event.ID, ConversationEventUpdates{
			RPIMarker: stage,
		})
	}
}
```

**Manual stage control:** Allow users to manually set stage

```go
func (h *Handler) SetRPIStage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string `json:"session_id"`
		Stage     string `json:"stage"` // research | plan | implement | review | complete
	}
	json.NewDecoder(r.Body).Decode(&req)

	err := h.store.UpdateSession(req.SessionID, SessionUpdates{
		RPIStage: &req.Stage,
	})
	// Return updated session
}
```

#### Frontend Components

**Stage indicator in session header:**

```typescript
const stageConfig = {
  research: { label: 'Research', icon: Search, color: 'blue' },
  plan: { label: 'Planning', icon: FileText, color: 'purple' },
  implement: { label: 'Building', icon: Code, color: 'green' },
  review: { label: 'Review', icon: Eye, color: 'orange' },
  complete: { label: 'Complete', icon: CheckCircle, color: 'gray' },
}

export function RPIStageIndicator({ session }: { session: Session }) {
  const stage = stageConfig[session.rpiStage || 'research']

  return (
    <Badge variant={stage.color}>
      <stage.icon className="h-3 w-3 mr-1" />
      {stage.label}
    </Badge>
  )
}
```

**Stage selector (manual control):**

```typescript
export function RPIStageSelector({ session }: { session: Session }) {
  const handleStageChange = async (stage: string) => {
    await daemonClient.setRPIStage(session.id, stage)
    toast.success(`Stage changed to ${stage}`)
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="sm">
          <RPIStageIndicator session={session} />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent>
        {Object.entries(stageConfig).map(([key, config]) => (
          <DropdownMenuItem key={key} onClick={() => handleStageChange(key)}>
            <config.icon className="h-4 w-4 mr-2" />
            {config.label}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
```

**Progress visualization:**

```typescript
// Stepper showing RPI stages
export function RPIProgressStepper({ session }: { session: Session }) {
  const stages = ['research', 'plan', 'implement', 'review', 'complete']
  const currentIndex = stages.indexOf(session.rpiStage || 'research')

  return (
    <div className="flex items-center gap-2">
      {stages.map((stage, index) => (
        <React.Fragment key={stage}>
          <div className={cn(
            "flex items-center gap-1",
            index <= currentIndex ? "text-primary" : "text-muted"
          )}>
            <div className={cn(
              "w-6 h-6 rounded-full flex items-center justify-center",
              index < currentIndex && "bg-primary text-primary-foreground",
              index === currentIndex && "border-2 border-primary",
              index > currentIndex && "border border-muted"
            )}>
              {index < currentIndex ? <Check className="h-4 w-4" /> : index + 1}
            </div>
            <span className="text-xs">{stageConfig[stage].label}</span>
          </div>
          {index < stages.length - 1 && (
            <div className={cn(
              "h-0.5 w-8",
              index < currentIndex ? "bg-primary" : "bg-muted"
            )} />
          )}
        </React.Fragment>
      ))}
    </div>
  )
}
```

#### Build Order
1. Add `rpi_stage` column to sessions table
2. Add `rpi_marker` column to conversation_events
3. Implement stage detection in event handler
4. Add `SetRPIStage` RPC method
5. Add stage indicator component
6. Add stage selector dropdown
7. Add progress stepper component
8. Wire up to session header

**Risk:** Stage detection heuristics may miss custom workflows. Mitigation: Manual stage control always available.

---

### 5. Directory Picker (Tauri Native Dialog)

**Problem:** Users type directory paths manually or paste them. Filesystem browsing is faster and less error-prone.

**Solution:** Add native directory picker button using existing `@tauri-apps/plugin-dialog`.

#### Frontend Implementation

**Already installed:** `@tauri-apps/plugin-dialog@2.4.2`

**Pattern from existing code:**

```typescript
// Currently used for image selection (DraftLauncherInput.tsx line 344)
import { open } from '@tauri-apps/plugin-dialog'

const selected = await open({
  multiple: true,
  filters: [{ name: 'Images', extensions: ['png', 'jpg', 'jpeg', 'gif', 'webp'] }],
})
```

**New directory picker component:**

```typescript
// components/DirectoryPicker.tsx
import { open } from '@tauri-apps/plugin-dialog'
import { FolderOpen } from 'lucide-react'

interface DirectoryPickerProps {
  value?: string
  onChange: (path: string) => void
  multiple?: boolean
}

export function DirectoryPicker({ value, onChange, multiple = false }: DirectoryPickerProps) {
  const handleBrowse = async () => {
    try {
      const selected = await open({
        directory: true,
        multiple,
        defaultPath: value || undefined,
      })

      if (selected) {
        if (Array.isArray(selected)) {
          // Multiple directories - join with commas
          onChange(selected.join(','))
        } else {
          onChange(selected)
        }
      }
    } catch (error) {
      logger.error('Directory picker error:', error)
      toast.error('Failed to open directory picker')
    }
  }

  return (
    <div className="flex items-center gap-2">
      <Input value={value} onChange={e => onChange(e.target.value)} placeholder="/path/to/directory" />
      <Button variant="outline" size="sm" onClick={handleBrowse}>
        <FolderOpen className="h-4 w-4" />
      </Button>
    </div>
  )
}
```

**Integration in draft launcher:**

```typescript
// DraftLauncherInput.tsx - replace text input with DirectoryPicker
<DirectoryPicker
  value={workingDirectory}
  onChange={setWorkingDirectory}
  multiple={false}
/>

// For additional directories
<DirectoryPicker
  value={additionalDirectories.join(',')}
  onChange={paths => setAdditionalDirectories(paths.split(','))}
  multiple={true}
/>
```

**Integration in new session dialog:**

```typescript
// Wherever users enter working directory for new sessions
<FormField>
  <FormLabel>Working Directory</FormLabel>
  <DirectoryPicker value={workingDir} onChange={setWorkingDir} />
</FormField>
```

#### Build Order
1. Create `DirectoryPicker` component
2. Replace working directory text inputs in draft launcher
3. Replace directory inputs in new session dialog
4. Add to multi-directory selector
5. Test on macOS, Linux, Windows (different dialog styles)

**Risk:** None - plugin already installed and tested. This is purely UI enhancement.

---

### 6. Enhanced Session Hover (Computed Metadata)

**Problem:** Session list shows only title/query. Users want to see progress and current objective at a glance.

**Solution:** Compute metadata from conversation events and display in enhanced tooltip.

#### Backend Changes

**Add computed fields to SessionState:**

```go
// hld/rpc/types.go
type SessionState struct {
	// ... existing fields ...

	// Computed metadata (not stored in DB)
	Progress          *SessionProgress `json:"progress,omitempty"`
	CurrentObjective  string           `json:"current_objective,omitempty"`
	LastUserMessage   string           `json:"last_user_message,omitempty"`
	PendingApprovals  int              `json:"pending_approvals"`
}

type SessionProgress struct {
	CompletedTasks int     `json:"completed_tasks"`
	TotalTasks     int     `json:"total_tasks"`
	Percentage     float64 `json:"percentage"`
}
```

**Compute in GetSession RPC:**

```go
func (h *Handler) GetSession(sessionID string) SessionState {
	session := h.store.GetSession(sessionID)
	events := h.store.GetConversationEvents(sessionID)

	// Compute progress
	progress := h.computeProgress(events)

	// Extract current objective (last assistant message with "objective" keyword)
	objective := h.extractObjective(events)

	// Get last user message
	lastUserMsg := h.getLastUserMessage(events)

	// Count pending approvals
	pendingApprovals := h.store.CountPendingApprovals(sessionID)

	return SessionState{
		// ... existing fields ...
		Progress:         progress,
		CurrentObjective: objective,
		LastUserMessage:  lastUserMsg,
		PendingApprovals: pendingApprovals,
	}
}

func (h *Handler) computeProgress(events []ConversationEvent) *SessionProgress {
	completed := 0
	total := 0

	for _, event := range events {
		if event.EventType == "tool_call" && event.ToolName == "write_file" {
			total++
			if event.IsCompleted {
				completed++
			}
		}
	}

	if total == 0 {
		return nil
	}

	return &SessionProgress{
		CompletedTasks: completed,
		TotalTasks:     total,
		Percentage:     float64(completed) / float64(total) * 100,
	}
}

func (h *Handler) extractObjective(events []ConversationEvent) string {
	// Look backward for most recent assistant message mentioning objective
	for i := len(events) - 1; i >= 0; i-- {
		event := events[i]
		if event.Role == "assistant" && strings.Contains(strings.ToLower(event.Content), "objective") {
			// Extract sentence with "objective"
			lines := strings.Split(event.Content, "\n")
			for _, line := range lines {
				if strings.Contains(strings.ToLower(line), "objective") {
					return strings.TrimSpace(line)
				}
			}
		}
	}
	return ""
}
```

#### Frontend Component

**Enhanced session row hover:**

```typescript
// components/SessionHoverCard.tsx
interface SessionHoverCardProps {
  session: Session
  children: React.ReactNode
}

export function SessionHoverCard({ session, children }: SessionHoverCardProps) {
  return (
    <HoverCard openDelay={500}>
      <HoverCardTrigger asChild>
        {children}
      </HoverCardTrigger>
      <HoverCardContent side="right" className="w-80">
        <div className="space-y-2">
          <div>
            <h4 className="font-semibold">{session.summary || session.query}</h4>
            <p className="text-xs text-muted-foreground">
              {formatDistanceToNow(new Date(session.lastActivityAt))} ago
            </p>
          </div>

          {session.currentObjective && (
            <div className="border-l-2 border-primary pl-2">
              <p className="text-sm">{session.currentObjective}</p>
            </div>
          )}

          {session.progress && (
            <div>
              <div className="flex items-center justify-between text-xs mb-1">
                <span>Progress</span>
                <span>{session.progress.percentage.toFixed(0)}%</span>
              </div>
              <Progress value={session.progress.percentage} />
              <p className="text-xs text-muted-foreground mt-1">
                {session.progress.completedTasks} of {session.progress.totalTasks} tasks
              </p>
            </div>
          )}

          {session.pendingApprovals > 0 && (
            <Badge variant="warning">
              {session.pendingApprovals} pending approval{session.pendingApprovals !== 1 ? 's' : ''}
            </Badge>
          )}

          <div className="flex items-center gap-2 text-xs text-muted-foreground">
            <span>{session.model}</span>
            <span>•</span>
            <span>{session.provider}</span>
            {session.rpiStage && (
              <>
                <span>•</span>
                <RPIStageIndicator session={session} />
              </>
            )}
          </div>
        </div>
      </HoverCardContent>
    </HoverCard>
  )
}
```

**Usage in session list:**

```typescript
// SessionTable.tsx
{sessions.map(session => (
  <SessionHoverCard key={session.id} session={session}>
    <TableRow onClick={() => navigateToSession(session.id)}>
      {/* Row content */}
    </TableRow>
  </SessionHoverCard>
))}
```

#### Build Order
1. Add computed fields to `SessionState` type (Go)
2. Implement progress computation in store
3. Implement objective extraction
4. Update `GetSession` RPC to include computed fields
5. Update frontend `Session` type with new fields
6. Build `SessionHoverCard` component
7. Wrap session rows in hover card
8. Add loading states for hover card (data might not be cached)

**Risk:** Computing metadata on every hover could be slow for large sessions. Mitigation: Cache computed metadata in memory, invalidate on session updates.

---

## Integration Points Summary

| Feature | Backend Changes | Frontend Changes | New Components |
|---------|----------------|------------------|----------------|
| Gemini CLI | Provider interface, new launcher | Provider selector | `providers/gemini/` |
| Session metadata | 3 columns, FTS5 table | Search dialog, tag editor | `SessionSearch.tsx`, `TagEditor.tsx` |
| Context compaction | CompactSession RPC, summarization | Compact button, context meter | `ContextIndicator.tsx` |
| RPI flow | `rpi_stage` column, stage detection | Stage indicator, stepper | `RPIStageIndicator.tsx`, `RPIProgressStepper.tsx` |
| Directory picker | None (frontend only) | DirectoryPicker component | `DirectoryPicker.tsx` |
| Session hover | Computed fields in GetSession | HoverCard with metadata | `SessionHoverCard.tsx` |

## Build Order: Suggested Phasing

**Phase 1: Foundational (No UI changes)**
1. SQLite migrations (all schema changes)
2. Provider interface and abstraction
3. Backend RPC methods for metadata

**Phase 2: Metadata & Search**
1. Session search functionality
2. Tags, pins, notes UI
3. Enhanced hover cards

**Phase 3: RPI Flow**
1. Stage tracking backend
2. Stage indicators and progress UI
3. Manual stage control

**Phase 4: Context Management**
1. Context compaction backend
2. Compact button and context meter
3. Parent session linking UI

**Phase 5: Provider Expansion**
1. Gemini CLI provider implementation
2. Provider selector UI
3. Integration testing with both providers

**Phase 6: UX Polish**
1. Directory picker integration
2. Keyboard shortcuts for new features
3. Performance optimization (caching, lazy loading)

## Data Model Changes

### Sessions Table (Additions)

| Column | Type | Purpose | Default |
|--------|------|---------|---------|
| `provider` | TEXT | Session backend (claude-code, gemini-cli) | 'claude-code' |
| `provider_session_id` | TEXT | Replaces claude_session_id | NULL |
| `tags` | TEXT | JSON array of tags | NULL |
| `pinned` | BOOLEAN | Pin to top of list | 0 |
| `notes` | TEXT | User notes (markdown) | NULL |
| `rpi_stage` | TEXT | Current RPI stage | 'research' |

### Conversation Events Table (Additions)

| Column | Type | Purpose | Default |
|--------|------|---------|---------|
| `rpi_marker` | TEXT | RPI stage marker if this event triggered stage change | NULL |

### New Tables

**sessions_fts (FTS5 Virtual Table)**
- Full-text search index
- Columns: session_id, query, summary, notes, tags
- Auto-synced via triggers

## API Changes (Backward Compatible)

### New RPC Methods

| Method | Purpose | Parameters |
|--------|---------|------------|
| `POST /sessions/search` | Full-text search | `query`, `limit` |
| `PATCH /sessions/{id}/metadata` | Update tags, notes, pinned | `tags[]`, `notes`, `pinned` |
| `POST /sessions/{id}/compact` | Create new session with summary | `session_id` |
| `PATCH /sessions/{id}/rpi-stage` | Set RPI stage manually | `stage` |

### Modified RPC Methods

| Method | Changes |
|--------|---------|
| `POST /sessions` | Add `provider` parameter (default: 'claude-code') |
| `GET /sessions/{id}` | Include computed fields: `progress`, `currentObjective`, `pendingApprovals` |
| `GET /sessions` | Include new columns in response |

### TypeScript Client Updates

```typescript
// lib/daemon/types.ts additions

export interface Session {
  // ... existing fields ...
  provider?: 'claude-code' | 'gemini-cli'
  tags?: string[]
  pinned?: boolean
  notes?: string
  rpiStage?: 'research' | 'plan' | 'implement' | 'review' | 'complete'

  // Computed fields
  progress?: SessionProgress
  currentObjective?: string
  lastUserMessage?: string
  pendingApprovals?: number
}

export interface SessionProgress {
  completedTasks: number
  totalTasks: number
  percentage: number
}
```

## Dependencies

### No New Package Dependencies Required
- All frontend features use existing packages:
  - `@tauri-apps/plugin-dialog` (already installed)
  - `@radix-ui` components (already installed)
  - `zustand` for state (already installed)
  - `sonner` for toasts (already installed)

### Backend Dependencies
- SQLite with FTS5 enabled (compile flag: `-DSQLITE_ENABLE_FTS5`)
- No new Go packages required

## Performance Considerations

### SQLite Query Performance

| Operation | Expected Impact | Mitigation |
|-----------|----------------|------------|
| FTS5 search | O(log n) on indexed fields | Already fast, limit results to 50 |
| Session list with computed fields | N queries if done naively | Batch queries, cache computed data |
| Context compaction summarization | 5-30 seconds (AI call) | Show loading state, run async |

### Frontend Performance

| Operation | Expected Impact | Mitigation |
|-----------|----------------|------------|
| Hover card data fetch | Extra RPC call per hover | Cache session data in Zustand, 5min TTL |
| Search as-you-type | Debounce required | 300ms debounce (already standard) |
| Real-time stage updates | SSE subscription overhead | Already using SSE, minimal impact |

### Caching Strategy

**Frontend:**
```typescript
// Add to AppStore
interface AppStore {
  // Existing state...

  // New: Session metadata cache
  sessionMetadataCache: Map<string, {
    data: SessionMetadata
    expiresAt: number
  }>

  getSessionMetadata: (sessionId: string) => SessionMetadata | null
  setSessionMetadata: (sessionId: string, data: SessionMetadata) => void
  invalidateSessionMetadata: (sessionId: string) => void
}

// Cache computed fields for 5 minutes
const CACHE_TTL = 5 * 60 * 1000
```

**Backend:**
- No in-memory caching initially (SQLite is fast enough)
- If performance issues arise, add Redis or in-memory map with TTL

## Testing Strategy

### Unit Tests

**Backend:**
- Provider interface mocking
- Stage detection logic
- Summarization fallback
- Search query building
- Metadata updates

**Frontend:**
- DirectoryPicker dialog mocking
- SessionHoverCard rendering
- RPI stage selector state
- Tag editor validation

### Integration Tests

**Critical paths:**
1. Launch Gemini CLI session → verify provider field set correctly
2. Search sessions → verify FTS5 returns correct results
3. Compact session → verify new session created with parent link
4. Tag session → verify FTS5 re-indexed
5. Stage detection → verify automatic stage transitions

### Manual Testing Checklist

- [ ] Gemini CLI session launches successfully
- [ ] Session search finds results across all fields
- [ ] Tags appear in session list and search
- [ ] Pin keeps session at top of list
- [ ] Notes save and persist across restarts
- [ ] Context compaction creates linked session
- [ ] RPI stage automatically detected from messages
- [ ] Manual stage change works
- [ ] Directory picker opens native dialog
- [ ] Hover card shows progress and objective
- [ ] All features work on macOS, Linux, Windows

## Migration Path

### Database Migrations

**Migration 9: Provider support**
```sql
ALTER TABLE sessions ADD COLUMN provider TEXT NOT NULL DEFAULT 'claude-code';
ALTER TABLE sessions ADD COLUMN provider_session_id TEXT;
UPDATE sessions SET provider_session_id = claude_session_id WHERE claude_session_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_sessions_provider ON sessions(provider);
```

**Migration 10: Session metadata**
```sql
ALTER TABLE sessions ADD COLUMN tags TEXT;
ALTER TABLE sessions ADD COLUMN pinned BOOLEAN DEFAULT 0;
ALTER TABLE sessions ADD COLUMN notes TEXT;
CREATE INDEX IF NOT EXISTS idx_sessions_pinned ON sessions(pinned) WHERE pinned = 1;

CREATE VIRTUAL TABLE IF NOT EXISTS sessions_fts USING fts5(...);
-- + triggers (see section 2)
```

**Migration 11: RPI tracking**
```sql
ALTER TABLE sessions ADD COLUMN rpi_stage TEXT DEFAULT 'research';
ALTER TABLE conversation_events ADD COLUMN rpi_marker TEXT;
CREATE INDEX IF NOT EXISTS idx_sessions_rpi_stage ON sessions(rpi_stage);
```

### Rollback Safety

All migrations are **additive** (new columns, new tables, new indexes).
- No data loss on rollback
- Old code ignores new columns
- Forward-only migration (no down migrations needed)

## Open Questions

1. **Gemini CLI installation**: How is Gemini CLI installed/bundled? Separate download or included in CodeLayer package?
   - **Recommendation**: Separate installation initially, document setup process. Future: auto-installer.

2. **Summarization cost**: Context compaction calls AI model for summary. Who pays?
   - **Recommendation**: User's existing API key (same as session). Show cost estimate before summarizing.

3. **Tag taxonomy**: Free-form tags or predefined categories?
   - **Recommendation**: Free-form initially. Can add suggested tags later based on common patterns.

4. **Pin persistence**: Should pinned sessions sync across machines?
   - **Recommendation**: Local only (SQLite). Cloud sync is out of scope.

5. **Progress computation accuracy**: File edits might not reflect true progress (could be unrelated refactors).
   - **Recommendation**: Start simple (count completed tool calls). Iterate based on user feedback.

6. **RPI stage prompting**: Should CodeLayer inject RPI stage markers into system prompts?
   - **Recommendation**: Yes, append to system prompt: "You are currently in the [research/plan/implement] stage."

## Success Criteria

### Feature Complete
- [ ] Can launch sessions with both Claude Code and Gemini CLI
- [ ] Can search sessions by content, find results instantly
- [ ] Can tag, pin, and annotate sessions
- [ ] Can compact session and continue in new session with summary
- [ ] RPI stage visible and accurate
- [ ] Directory picker works on all platforms
- [ ] Hover card shows meaningful progress data

### Performance
- [ ] Search results return in < 200ms for 1000 sessions
- [ ] Hover card data loads in < 100ms (cached)
- [ ] Compact session completes in < 30s

### Stability
- [ ] No regressions in existing features
- [ ] All migrations run successfully on existing databases
- [ ] No crashes when switching providers mid-workflow

---

## Appendix: File Locations

### New Files (to be created)

**Backend:**
- `hld/providers/provider.go` - Provider interface
- `hld/providers/claudecode/provider.go` - Claude Code impl
- `hld/providers/gemini/provider.go` - Gemini CLI impl
- `hld/migrations/009_add_provider.sql`
- `hld/migrations/010_add_metadata.sql`
- `hld/migrations/011_add_rpi_stage.sql`

**Frontend:**
- `humanlayer-wui/src/components/SessionSearch.tsx`
- `humanlayer-wui/src/components/TagEditor.tsx`
- `humanlayer-wui/src/components/DirectoryPicker.tsx`
- `humanlayer-wui/src/components/SessionHoverCard.tsx`
- `humanlayer-wui/src/components/ProviderSelector.tsx`
- `humanlayer-wui/src/components/RPIStageIndicator.tsx`
- `humanlayer-wui/src/components/RPIProgressStepper.tsx`
- `humanlayer-wui/src/components/ContextIndicator.tsx`

### Modified Files

**Backend:**
- `hld/store/sqlite.go` - New store methods
- `hld/api/handlers/sessions.go` - New RPC handlers
- `hld/rpc/types.go` - New types

**Frontend:**
- `humanlayer-wui/src/lib/daemon/types.ts` - Type additions
- `humanlayer-wui/src/lib/daemon/http-client.ts` - New RPC calls
- `humanlayer-wui/src/components/internal/SessionTable.tsx` - Hover cards
- `humanlayer-wui/src/components/internal/SessionDetail/components/DraftLauncherInput.tsx` - Provider selector, directory picker

---

**Document confidence:** HIGH - based on existing codebase patterns, established SQLite practices, and Tauri plugin APIs
**Last updated:** 2026-02-07
**Valid until:** Architecture stable for 90 days (barring major framework changes)
