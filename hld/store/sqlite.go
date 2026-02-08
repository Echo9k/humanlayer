package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	claudecode "github.com/humanlayer/humanlayer/claudecode-go"
	_ "github.com/mattn/go-sqlite3"
)

// SQLiteStore implements ConversationStore using SQLite
type SQLiteStore struct {
	db *sql.DB
}

// GetDB returns the underlying database connection for testing purposes
func (s *SQLiteStore) GetDB() *sql.DB {
	return s.db
}

// NewSQLiteStore creates a new SQLite-backed store
func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	// Ensure directory exists (skip for in-memory databases)
	if dbPath != ":memory:" {
		dbDir := filepath.Dir(dbPath)
		if err := os.MkdirAll(dbDir, 0700); err != nil {
			return nil, fmt.Errorf("failed to create database directory: %w", err)
		}
	}

	// Open database
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Enable foreign keys and WAL mode for better concurrency
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to enable foreign keys: %w", err)
	}
	if _, err := db.Exec("PRAGMA journal_mode = WAL"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to enable WAL mode: %w", err)
	}

	store := &SQLiteStore{db: db}

	// Initialize schema
	if err := store.initSchema(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	// Apply migrations (this must be called AFTER initSchema for both new and existing databases)
	if err := store.applyMigrations(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to apply migrations: %w", err)
	}

	// Validate schema is in expected state
	if err := store.validateSchema(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("schema validation failed: %w", err)
	}

	slog.Info("SQLite store initialized", "path", dbPath)
	return store, nil
}

// initSchema creates the database schema if it doesn't exist
func (s *SQLiteStore) initSchema() error {
	schema := `
	-- Sessions table (metadata and configuration)
	CREATE TABLE IF NOT EXISTS sessions (
		id TEXT PRIMARY KEY,
		run_id TEXT NOT NULL UNIQUE,
		claude_session_id TEXT,
		parent_session_id TEXT,

		-- Launch configuration
		query TEXT NOT NULL,
		summary TEXT,
		model TEXT,
		working_dir TEXT,
		max_turns INTEGER,
		system_prompt TEXT,
		append_system_prompt TEXT,
		custom_instructions TEXT,
		permission_prompt_tool TEXT,
		allowed_tools TEXT,
		disallowed_tools TEXT,

		-- Runtime status
		status TEXT NOT NULL DEFAULT 'starting',
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		last_activity_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		completed_at TIMESTAMP,

		-- Results
		cost_usd REAL,
		duration_ms INTEGER,
		num_turns INTEGER,
		result_content TEXT,
		error_message TEXT,

		-- Session settings
		auto_accept_edits BOOLEAN DEFAULT 0,
		dangerously_skip_permissions BOOLEAN DEFAULT 0,
		dangerously_skip_permissions_expires_at TIMESTAMP,

		-- Archival
		archived BOOLEAN DEFAULT FALSE,
		reviewed BOOLEAN DEFAULT FALSE,

		-- Soft delete
		deleted_at TIMESTAMP NULL,

		-- Additional directories for --add-dir support
		additional_directories TEXT
	);
	CREATE INDEX IF NOT EXISTS idx_sessions_claude ON sessions(claude_session_id);
	CREATE INDEX IF NOT EXISTS idx_sessions_status ON sessions(status);
	CREATE INDEX IF NOT EXISTS idx_sessions_run_id ON sessions(run_id);
	CREATE INDEX IF NOT EXISTS idx_sessions_parent ON sessions(parent_session_id);

	-- Single conversation events table
	CREATE TABLE IF NOT EXISTS conversation_events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id TEXT NOT NULL,
		claude_session_id TEXT,
		sequence INTEGER NOT NULL,
		event_type TEXT NOT NULL,

		-- Common fields
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

		-- Message fields
		role TEXT,
		content TEXT,

		-- Tool call fields
		tool_id TEXT,
		tool_name TEXT,
		tool_input_json TEXT,

		-- Tool result fields
		tool_result_for_id TEXT,
		tool_result_content TEXT,

		-- Tool call completion and approval tracking
		is_completed BOOLEAN DEFAULT FALSE,  -- TRUE when tool result received
		approval_status TEXT,        -- NULL, 'pending', 'approved', 'denied'
		approval_id TEXT,           -- HumanLayer approval ID when correlated

		FOREIGN KEY (session_id) REFERENCES sessions(id)
	);
	CREATE INDEX IF NOT EXISTS idx_conversation_claude_session ON conversation_events(claude_session_id, sequence);
	CREATE INDEX IF NOT EXISTS idx_conversation_session ON conversation_events(session_id, sequence);
	CREATE INDEX IF NOT EXISTS idx_conversation_approval ON conversation_events(approval_id);
	CREATE INDEX IF NOT EXISTS idx_conversation_pending_approvals
		ON conversation_events(approval_status)
		WHERE approval_status = 'pending';

	-- MCP servers configuration
	CREATE TABLE IF NOT EXISTS mcp_servers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id TEXT NOT NULL,
		name TEXT NOT NULL,
		command TEXT NOT NULL,
		args_json TEXT,
		env_json TEXT,

		FOREIGN KEY (session_id) REFERENCES sessions(id)
	);
	CREATE INDEX IF NOT EXISTS idx_mcp_servers_session ON mcp_servers(session_id);

	-- Raw events for debugging
	CREATE TABLE IF NOT EXISTS raw_events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id TEXT NOT NULL,
		event_json TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

		FOREIGN KEY (session_id) REFERENCES sessions(id)
	);
	CREATE INDEX IF NOT EXISTS idx_raw_events_session ON raw_events(session_id, created_at);

	-- Schema versioning
	CREATE TABLE IF NOT EXISTS schema_version (
		version INTEGER PRIMARY KEY,
		applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		description TEXT
	);

	-- Approvals table for local approvals
	CREATE TABLE IF NOT EXISTS approvals (
		id TEXT PRIMARY KEY,
		run_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		status TEXT NOT NULL CHECK (status IN ('pending', 'approved', 'denied')),
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		responded_at DATETIME,

		-- Tool approval fields
		tool_name TEXT NOT NULL,
		tool_input TEXT NOT NULL, -- JSON

		-- Response fields
		comment TEXT, -- For denial reasons or approval notes

		FOREIGN KEY (session_id) REFERENCES sessions(id)
	);
	CREATE INDEX IF NOT EXISTS idx_approvals_pending ON approvals(status) WHERE status = 'pending';
	CREATE INDEX IF NOT EXISTS idx_approvals_session ON approvals(session_id);
	CREATE INDEX IF NOT EXISTS idx_approvals_run_id ON approvals(run_id);
	`

	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("failed to create schema: %w", err)
	}

	// Record initial schema version for new databases only
	// Migration system will handle upgrading existing databases
	_, err := s.db.Exec(`
		INSERT OR IGNORE INTO schema_version (version, description)
		VALUES (1, 'Initial schema with conversation events')
	`)
	return err
}

// applyMigrations applies any pending database migrations
func (s *SQLiteStore) applyMigrations() error {
	// Get current schema version
	var currentVersion int
	err := s.db.QueryRow("SELECT MAX(version) FROM schema_version").Scan(&currentVersion)
	if err != nil {
		return fmt.Errorf("failed to get current schema version: %w", err)
	}

	// Migration 2: Added constraint to ensure only resumable sessions can be parent sessions
	// (This migration already exists in production databases)

	// Migration 3: Add missing permission and tool fields
	if currentVersion < 3 {
		slog.Info("Applying migration 3: Add permission and tool fields")

		// Check if columns already exist (they might be in the schema for new databases)
		var columnCount int
		err = s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('sessions')
			WHERE name IN ('permission_prompt_tool', 'append_system_prompt', 'allowed_tools', 'disallowed_tools')
		`).Scan(&columnCount)
		if err != nil {
			return fmt.Errorf("failed to check existing columns: %w", err)
		}

		// Only add columns if they don't exist
		if columnCount < 4 {
			// SQLite requires separate ALTER TABLE statements
			alterations := []struct {
				column string
				sql    string
			}{
				{"permission_prompt_tool", "ALTER TABLE sessions ADD COLUMN permission_prompt_tool TEXT"},
				{"append_system_prompt", "ALTER TABLE sessions ADD COLUMN append_system_prompt TEXT"},
				{"allowed_tools", "ALTER TABLE sessions ADD COLUMN allowed_tools TEXT"},
				{"disallowed_tools", "ALTER TABLE sessions ADD COLUMN disallowed_tools TEXT"},
			}

			for _, alt := range alterations {
				// Check if this specific column exists
				var exists int
				err = s.db.QueryRow(`
					SELECT COUNT(*) FROM pragma_table_info('sessions') WHERE name = ?
				`, alt.column).Scan(&exists)
				if err != nil {
					return fmt.Errorf("failed to check column %s: %w", alt.column, err)
				}

				if exists == 0 {
					_, err := s.db.Exec(alt.sql)
					if err != nil {
						return fmt.Errorf("failed to add column %s: %w", alt.column, err)
					}
				}
			}
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (3, 'Add permission_prompt_tool, append_system_prompt, allowed_tools, disallowed_tools fields')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 3: %w", err)
		}

		slog.Info("Migration 3 applied successfully")
	}

	// Migration 4: Add approvals table for local approvals
	if currentVersion < 4 {
		slog.Info("Applying migration 4: Add approvals table for local approvals")

		// Create the approvals table
		_, err = s.db.Exec(`
			CREATE TABLE IF NOT EXISTS approvals (
				id TEXT PRIMARY KEY,
				run_id TEXT NOT NULL,
				session_id TEXT NOT NULL,
				status TEXT NOT NULL CHECK (status IN ('pending', 'approved', 'denied')),
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				responded_at DATETIME,

				-- Tool approval fields
				tool_name TEXT NOT NULL,
				tool_input TEXT NOT NULL, -- JSON

				-- Response fields
				comment TEXT, -- For denial reasons or approval notes

				FOREIGN KEY (session_id) REFERENCES sessions(id)
			);
			CREATE INDEX IF NOT EXISTS idx_approvals_pending ON approvals(status) WHERE status = 'pending';
			CREATE INDEX IF NOT EXISTS idx_approvals_session ON approvals(session_id);
			CREATE INDEX IF NOT EXISTS idx_approvals_run_id ON approvals(run_id);
		`)
		if err != nil {
			return fmt.Errorf("failed to create approvals table: %w", err)
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (4, 'Add approvals table for local approvals')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 4: %w", err)
		}

		slog.Info("Migration 4 applied successfully")
	}

	// Migration 5: Add index on parent_session_id for efficient tree queries
	if currentVersion < 5 {
		slog.Info("Applying migration 5: Add index on parent_session_id")

		// Create index on parent_session_id for efficient child queries
		_, err = s.db.Exec(`
			CREATE INDEX IF NOT EXISTS idx_sessions_parent ON sessions(parent_session_id)
		`)
		if err != nil {
			return fmt.Errorf("failed to create parent_session_id index: %w", err)
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (5, 'Add index on parent_session_id for efficient tree queries')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 5: %w", err)
		}

		slog.Info("Migration 5 applied successfully")
	}

	// Migration 6: Add parent_tool_use_id for sub-task tracking
	if currentVersion < 6 {
		slog.Info("Applying migration 6: Add parent_tool_use_id for sub-task tracking")

		// Check if column already exists (it might be in the schema for new databases)
		var columnExists int
		err = s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('conversation_events')
			WHERE name = 'parent_tool_use_id'
		`).Scan(&columnExists)
		if err != nil {
			return fmt.Errorf("failed to check parent_tool_use_id column: %w", err)
		}

		// Only add column if it doesn't exist
		if columnExists == 0 {
			_, err = s.db.Exec(`
				ALTER TABLE conversation_events
				ADD COLUMN parent_tool_use_id TEXT
			`)
			if err != nil {
				return fmt.Errorf("failed to add parent_tool_use_id column: %w", err)
			}
		}

		// Create index for efficient parent queries
		_, err = s.db.Exec(`
			CREATE INDEX IF NOT EXISTS idx_conversation_parent_tool
			ON conversation_events(parent_tool_use_id)
			WHERE parent_tool_use_id IS NOT NULL
		`)
		if err != nil {
			return fmt.Errorf("failed to create parent_tool_use_id index: %w", err)
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (6, 'Add parent_tool_use_id for sub-task tracking')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 6: %w", err)
		}

		slog.Info("Migration 6 applied successfully")
	}

	// Migration 7: Add file_snapshots table for Read operation tracking
	if currentVersion < 7 {
		slog.Info("Applying migration 7: Add file_snapshots table")

		_, err = s.db.Exec(`
			CREATE TABLE IF NOT EXISTS file_snapshots (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				tool_id TEXT NOT NULL,
				session_id TEXT NOT NULL,
				file_path TEXT NOT NULL, -- Relative path from tool call
				content TEXT NOT NULL,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

				FOREIGN KEY (session_id) REFERENCES sessions(id)
			);
			CREATE INDEX IF NOT EXISTS idx_snapshots_session_path
				ON file_snapshots(session_id, file_path);
			CREATE INDEX IF NOT EXISTS idx_snapshots_tool
				ON file_snapshots(tool_id);
		`)
		if err != nil {
			return fmt.Errorf("failed to create file_snapshots table: %w", err)
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (7, 'Add file_snapshots table for Read operation tracking')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 7: %w", err)
		}

		slog.Info("Migration 7 applied successfully")
	}

	// Migration 8: Add auto_accept_edits for session-level edit auto-approval
	if currentVersion < 8 {
		slog.Info("Applying migration 8: Add auto_accept_edits column")

		// Check if column already exists (it might be in the schema for new databases)
		var columnExists int
		err = s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('sessions')
			WHERE name = 'auto_accept_edits'
		`).Scan(&columnExists)
		if err != nil {
			return fmt.Errorf("failed to check auto_accept_edits column: %w", err)
		}

		// Only add column if it doesn't exist
		if columnExists == 0 {
			_, err = s.db.Exec(`
				ALTER TABLE sessions
				ADD COLUMN auto_accept_edits BOOLEAN DEFAULT 0
			`)
			if err != nil {
				return fmt.Errorf("failed to add auto_accept_edits column: %w", err)
			}
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (8, 'Add auto_accept_edits for session-level edit auto-approval')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 8: %w", err)
		}

		slog.Info("Migration 8 applied successfully")
	}

	// Migration 9: Add archived field to sessions table
	if currentVersion < 9 {
		slog.Info("Applying migration 9: Add archived field to sessions table")

		// Check if column already exists
		var columnExists int
		err = s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('sessions')
			WHERE name = 'archived'
		`).Scan(&columnExists)
		if err != nil {
			return fmt.Errorf("failed to check archived column: %w", err)
		}

		// Only add column if it doesn't exist
		if columnExists == 0 {
			_, err = s.db.Exec(`
				ALTER TABLE sessions
				ADD COLUMN archived BOOLEAN DEFAULT FALSE
			`)
			if err != nil {
				return fmt.Errorf("failed to add archived column: %w", err)
			}
		}

		// Add index for efficient filtering
		_, err = s.db.Exec(`
			CREATE INDEX IF NOT EXISTS idx_sessions_archived
			ON sessions(archived)
		`)
		if err != nil {
			return fmt.Errorf("failed to create archived index: %w", err)
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (9, 'Add archived field to sessions table for hiding old sessions')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 9: %w", err)
		}

		slog.Info("Migration 9 applied successfully")
	}

	// Migration 10: Add title column to sessions table
	if currentVersion < 10 {
		slog.Info("Applying migration 10: Add title column to sessions table")

		// Check if column already exists for idempotency
		var columnExists int
		err = s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('sessions')
			WHERE name = 'title'
		`).Scan(&columnExists)
		if err != nil {
			return fmt.Errorf("checking for title column: %w", err)
		}

		if columnExists == 0 {
			_, err = s.db.Exec(`
				ALTER TABLE sessions
				ADD COLUMN title TEXT DEFAULT ''
			`)
			if err != nil {
				return fmt.Errorf("adding title column: %w", err)
			}
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (10, 'Add title column to sessions table')
		`)
		if err != nil {
			return fmt.Errorf("recording migration 10: %w", err)
		}

		slog.Info("Migration 10 applied successfully")
	}

	// Migration 11: Add dangerously skip permissions with timeout support
	if currentVersion < 11 {
		slog.Info("Applying migration 11: Add dangerously skip permissions columns")

		// Check if columns already exist
		var skipPermissionsExists, expiryExists int
		err = s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('sessions')
			WHERE name = 'dangerously_skip_permissions'
		`).Scan(&skipPermissionsExists)
		if err != nil {
			return fmt.Errorf("failed to check dangerously_skip_permissions column: %w", err)
		}

		err = s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('sessions')
			WHERE name = 'dangerously_skip_permissions_expires_at'
		`).Scan(&expiryExists)
		if err != nil {
			return fmt.Errorf("failed to check dangerously_skip_permissions_expires_at column: %w", err)
		}

		// Add columns if they don't exist
		if skipPermissionsExists == 0 {
			_, err = s.db.Exec(`
				ALTER TABLE sessions
				ADD COLUMN dangerously_skip_permissions BOOLEAN DEFAULT 0
			`)
			if err != nil {
				return fmt.Errorf("failed to add dangerously_skip_permissions column: %w", err)
			}
		}

		if expiryExists == 0 {
			_, err = s.db.Exec(`
				ALTER TABLE sessions
				ADD COLUMN dangerously_skip_permissions_expires_at TIMESTAMP
			`)
			if err != nil {
				return fmt.Errorf("failed to add dangerously_skip_permissions_expires_at column: %w", err)
			}
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (11, 'Add dangerously skip permissions with timeout support')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 11: %w", err)
		}

		slog.Info("Migration 11 applied successfully")
	}

	// Migration 12: Add model_id column for storing full model identifier
	if currentVersion < 12 {
		slog.Info("Applying migration 12: Add model_id column")

		// Check if model_id column exists
		var modelIdExists int
		err := s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('sessions') WHERE name = 'model_id'
		`).Scan(&modelIdExists)
		if err != nil {
			return fmt.Errorf("failed to check for model_id column: %w", err)
		}

		if modelIdExists == 0 {
			_, err = s.db.Exec(`
				ALTER TABLE sessions
				ADD COLUMN model_id TEXT
			`)
			if err != nil {
				return fmt.Errorf("failed to add model_id column: %w", err)
			}
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (12, 'Add model_id column for full model identifier')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 12: %w", err)
		}

		slog.Info("Migration 12 applied successfully")
	}

	// Migration 13: Add detailed token tracking fields
	if currentVersion < 13 {
		slog.Info("Applying migration 13: Add detailed token tracking fields")

		// Check if columns already exist
		columnChecks := []string{
			"input_tokens",
			"output_tokens",
			"cache_creation_input_tokens",
			"cache_read_input_tokens",
			"effective_context_tokens",
		}

		for _, column := range columnChecks {
			var columnExists int
			err = s.db.QueryRow(`
				SELECT COUNT(*) FROM pragma_table_info('sessions')
				WHERE name = ?
			`, column).Scan(&columnExists)
			if err != nil {
				return fmt.Errorf("failed to check %s column: %w", column, err)
			}

			// Only add column if it doesn't exist
			if columnExists == 0 {
				_, err = s.db.Exec(fmt.Sprintf(`
					ALTER TABLE sessions
					ADD COLUMN %s INTEGER
				`, column))
				if err != nil {
					return fmt.Errorf("failed to add %s column: %w", column, err)
				}
			}
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (13, 'Add detailed token tracking fields (input, output, cache, effective context)')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 13: %w", err)
		}

		slog.Info("Migration 13 applied successfully")
	}

	// Migration 14: Add tool_use_id column to approvals table
	if currentVersion < 14 {
		slog.Info("Applying migration 14: Add tool_use_id column to approvals table")

		// Check if column already exists for idempotency
		var columnExists int
		err = s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('approvals')
			WHERE name = 'tool_use_id'
		`).Scan(&columnExists)
		if err != nil {
			return fmt.Errorf("failed to check tool_use_id column: %w", err)
		}

		// Only add column if it doesn't exist
		if columnExists == 0 {
			_, err = s.db.Exec(`
				ALTER TABLE approvals
				ADD COLUMN tool_use_id TEXT
			`)
			if err != nil {
				return fmt.Errorf("failed to add tool_use_id column: %w", err)
			}
		}

		// Create index for efficient lookups
		_, err = s.db.Exec(`
			CREATE INDEX IF NOT EXISTS idx_approvals_tool_use_id
			ON approvals(tool_use_id)
			WHERE tool_use_id IS NOT NULL
		`)
		if err != nil {
			return fmt.Errorf("failed to create tool_use_id index: %w", err)
		}

		// Update existing approvals to populate tool_use_id from correlated events
		_, err = s.db.Exec(`
			UPDATE approvals
			SET tool_use_id = (
				SELECT ce.tool_id
				FROM conversation_events ce
				WHERE ce.approval_id = approvals.id
				AND ce.tool_id IS NOT NULL
				LIMIT 1
			)
			WHERE EXISTS (
				SELECT 1
				FROM conversation_events ce
				WHERE ce.approval_id = approvals.id
				AND ce.tool_id IS NOT NULL
			)
		`)
		if err != nil {
			slog.Warn("Failed to populate tool_use_id for existing approvals (non-critical)", "error", err)
			// This is non-critical as existing approvals may not have correlation
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (14, 'Add tool_use_id column to approvals table for direct correlation')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 14: %w", err)
		}

		slog.Info("Migration 14 applied successfully")
	}

	// Migration 15: Add proxy configuration columns for model customization
	if currentVersion < 15 {
		slog.Info("Applying migration 15: Add proxy configuration columns")

		// Check if columns already exist for idempotency
		columnsToAdd := []struct {
			name         string
			sqlType      string
			defaultValue string
		}{
			{"proxy_enabled", "BOOLEAN", "0"},
			{"proxy_base_url", "TEXT", "''"},
			{"proxy_model_override", "TEXT", "''"},
			{"proxy_api_key", "TEXT", "''"},
		}

		for _, col := range columnsToAdd {
			var columnExists int
			err = s.db.QueryRow(`
				SELECT COUNT(*) FROM pragma_table_info('sessions')
				WHERE name = ?
			`, col.name).Scan(&columnExists)
			if err != nil {
				return fmt.Errorf("failed to check column %s: %w", col.name, err)
			}

			if columnExists == 0 {
				_, err = s.db.Exec(fmt.Sprintf(`
					ALTER TABLE sessions
					ADD COLUMN %s %s DEFAULT %s
				`, col.name, col.sqlType, col.defaultValue))
				if err != nil {
					return fmt.Errorf("failed to add column %s: %w", col.name, err)
				}
			}
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (15, 'Add proxy configuration columns for model customization')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 15: %w", err)
		}

		slog.Info("Migration 15 applied successfully")
	}

	// Migration 16: Add user settings table for preferences
	if currentVersion < 16 {
		slog.Info("Applying migration 16: Add user settings table")

		_, err := s.db.Exec(`
			CREATE TABLE IF NOT EXISTS user_settings (
				id INTEGER PRIMARY KEY CHECK (id = 1), -- Singleton row
				advanced_providers BOOLEAN NOT NULL DEFAULT FALSE,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)
		`)
		if err != nil {
			return fmt.Errorf("failed to create user_settings table: %w", err)
		}

		// Insert default row
		_, err = s.db.Exec(`
			INSERT INTO user_settings (id, advanced_providers)
			VALUES (1, FALSE)
			ON CONFLICT(id) DO NOTHING
		`)
		if err != nil {
			return fmt.Errorf("failed to insert default user settings: %w", err)
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (16, 'Add user settings table for advanced providers preference')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 16: %w", err)
		}

		slog.Info("Migration 16 applied successfully")
	}

	// Migration 17 was skipped due to migration reordering issues
	// Migration 18: Healing migration to fix schema inconsistencies from migration reordering
	if currentVersion < 18 {
		slog.Info("Applying migration 18: Healing migration for schema consistency")

		// Track what we fix for monitoring
		var fixedUserSettings bool
		var fixedAdditionalDirs bool
		var userSettingsError error
		var additionalDirsError error

		// Check and fix user_settings table independently
		var tableExists int
		err := s.db.QueryRow(`
			SELECT COUNT(*) FROM sqlite_master
			WHERE type='table' AND name='user_settings'
		`).Scan(&tableExists)
		if err != nil {
			return fmt.Errorf("failed to check user_settings table existence: %w", err)
		}

		if tableExists == 0 {
			slog.Warn("Migration 18: user_settings table missing, creating it")
			_, userSettingsError = s.db.Exec(`
				CREATE TABLE IF NOT EXISTS user_settings (
					id INTEGER PRIMARY KEY CHECK (id = 1),
					advanced_providers BOOLEAN NOT NULL DEFAULT FALSE,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
				)
			`)
			if userSettingsError != nil {
				slog.Error("Failed to create user_settings table", "error", userSettingsError)
			} else {
				// Insert default row
				_, err = s.db.Exec(`
					INSERT INTO user_settings (id, advanced_providers)
					VALUES (1, FALSE)
					ON CONFLICT(id) DO NOTHING
				`)
				if err != nil {
					slog.Error("Failed to insert default user settings", "error", err)
				} else {
					fixedUserSettings = true
				}
			}
		} else {
			slog.Info("Migration 18: user_settings table already exists")
		}

		// Check and fix additional_directories column independently
		var columnExists int
		err = s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('sessions')
			WHERE name = 'additional_directories'
		`).Scan(&columnExists)
		if err != nil {
			return fmt.Errorf("failed to check additional_directories column: %w", err)
		}

		if columnExists == 0 {
			slog.Warn("Migration 18: additional_directories column missing, adding it")
			_, additionalDirsError = s.db.Exec(`
				ALTER TABLE sessions
				ADD COLUMN additional_directories TEXT
			`)
			if additionalDirsError != nil {
				slog.Error("Failed to add additional_directories column", "error", additionalDirsError)
			} else {
				fixedAdditionalDirs = true
			}
		} else {
			slog.Info("Migration 18: additional_directories column already exists")
		}

		// Log detailed results
		if fixedUserSettings || fixedAdditionalDirs {
			slog.Info("Migration 18: Fixed schema inconsistencies",
				"fixed_user_settings", fixedUserSettings,
				"fixed_additional_directories", fixedAdditionalDirs)
		} else {
			slog.Info("Migration 18: Schema already consistent, no fixes needed")
		}

		// Return any critical errors
		if userSettingsError != nil {
			return fmt.Errorf("migration 18 failed to create user_settings: %w", userSettingsError)
		}
		if additionalDirsError != nil {
			return fmt.Errorf("migration 18 failed to add additional_directories: %w", additionalDirsError)
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (18, 'Healing migration to fix schema inconsistencies from migration reordering')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 18: %w", err)
		}

		slog.Info("Migration 18 applied successfully")
	}

	// Migration 19: Add opt_in_telemetry column for error reporting consent
	if currentVersion < 19 {
		slog.Info("Applying migration 19: Add opt_in_telemetry column for error reporting consent")

		// Check if opt_in_telemetry column already exists for idempotency
		var optInTelemetryExists int
		err := s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('user_settings')
			WHERE name = 'opt_in_telemetry'
		`).Scan(&optInTelemetryExists)
		if err != nil {
			return fmt.Errorf("failed to check opt_in_telemetry column: %w", err)
		}

		if optInTelemetryExists == 0 {
			// Add opt_in_telemetry column with NULL default (unset state)
			_, err := s.db.Exec(`
				ALTER TABLE user_settings
				ADD COLUMN opt_in_telemetry BOOLEAN DEFAULT NULL
			`)
			if err != nil {
				return fmt.Errorf("failed to add opt_in_telemetry column: %w", err)
			}
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (?, ?)
		`, 19, "Add opt_in_telemetry column for error reporting consent")
		if err != nil {
			return fmt.Errorf("failed to record migration 19: %w", err)
		}

		slog.Info("Migration 19 applied successfully")
	}

	// Migration 20: Add editor_state column for draft sessions
	if currentVersion < 20 {
		slog.Info("Applying migration 20: Adding editor_state column to sessions table")

		// Add editor_state column to sessions table
		_, err := s.db.Exec(`
			ALTER TABLE sessions ADD COLUMN editor_state TEXT
		`)
		if err != nil {
			// Check if column already exists (for idempotency)
			var columnCount int
			err = s.db.QueryRow(`
				SELECT COUNT(*) FROM pragma_table_info('sessions')
				WHERE name = 'editor_state'
			`).Scan(&columnCount)
			if err != nil {
				return fmt.Errorf("failed to check for editor_state column: %w", err)
			}
			if columnCount == 0 {
				return fmt.Errorf("failed to add editor_state column: %w", err)
			}
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (?, ?)
		`, 20, "Add editor_state column for draft session editor persistence")
		if err != nil {
			return fmt.Errorf("failed to record migration 20: %w", err)
		}

		slog.Info("Migration 20 applied successfully")
	}

	// Migration 21: Add dangerously_skip_permissions_timeout_ms column to store timeout duration
	if currentVersion < 21 {
		slog.Info("Applying migration 21: Adding dangerously_skip_permissions_timeout_ms column to sessions table")

		// Check if column already exists for idempotency
		var columnExists int
		err := s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('sessions')
			WHERE name = 'dangerously_skip_permissions_timeout_ms'
		`).Scan(&columnExists)
		if err != nil {
			return fmt.Errorf("failed to check dangerously_skip_permissions_timeout_ms column: %w", err)
		}

		if columnExists == 0 {
			// Add column to sessions table
			_, err = s.db.Exec(`
				ALTER TABLE sessions
				ADD COLUMN dangerously_skip_permissions_timeout_ms INTEGER
			`)
			if err != nil {
				return fmt.Errorf("failed to add dangerously_skip_permissions_timeout_ms column: %w", err)
			}
			slog.Info("Added dangerously_skip_permissions_timeout_ms column")
		} else {
			slog.Info("dangerously_skip_permissions_timeout_ms column already exists")
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (21, 'Add dangerously_skip_permissions_timeout_ms column to store bypass permissions timeout duration')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 21: %w", err)
		}

		slog.Info("Migration 21 applied successfully")
	}

	// Migration 22: Add indexes for session search performance
	if currentVersion < 22 {
		slog.Info("Applying migration 22: Add indexes for session search performance")

		// Add index on title for LIKE queries
		// Using a regular B-tree index which helps with LIKE 'prefix%' patterns
		_, err := s.db.Exec(`
			CREATE INDEX IF NOT EXISTS idx_sessions_title
			ON sessions(title)
		`)
		if err != nil {
			return fmt.Errorf("migration 22 failed to create title index: %w", err)
		}

		// Also add index on last_activity_at if not exists
		// This helps with ORDER BY performance
		_, err = s.db.Exec(`
			CREATE INDEX IF NOT EXISTS idx_sessions_last_activity
			ON sessions(last_activity_at DESC)
		`)
		if err != nil {
			return fmt.Errorf("migration 22 failed to create last_activity index: %w", err)
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (22, 'Add indexes for session search performance')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 22: %w", err)
		}

		slog.Info("Migration 22 applied successfully")
	}

	// Migration 23: Add approval_images table and image_paths column to approvals
	if currentVersion < 23 {
		slog.Info("Applying migration 23: Add approval_images table and image_paths column")

		// Create approval_images table
		_, err := s.db.Exec(`
			CREATE TABLE IF NOT EXISTS approval_images (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				approval_id TEXT NOT NULL,
				file_path TEXT NOT NULL,
				mime_type TEXT NOT NULL,
				size_bytes INTEGER NOT NULL,
				created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
				FOREIGN KEY (approval_id) REFERENCES approvals(id) ON DELETE CASCADE
			)
		`)
		if err != nil {
			return fmt.Errorf("migration 23 failed to create approval_images table: %w", err)
		}

		// Add index on approval_id for faster lookups
		_, err = s.db.Exec(`
			CREATE INDEX IF NOT EXISTS idx_approval_images_approval_id
			ON approval_images(approval_id)
		`)
		if err != nil {
			return fmt.Errorf("migration 23 failed to create approval_images index: %w", err)
		}

		// Add image_paths column to approvals table (JSON array of file paths)
		// Check if column already exists first
		var exists int
		err = s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('approvals') WHERE name = 'image_paths'
		`).Scan(&exists)
		if err != nil {
			return fmt.Errorf("migration 23 failed to check image_paths column: %w", err)
		}

		if exists == 0 {
			_, err = s.db.Exec(`ALTER TABLE approvals ADD COLUMN image_paths TEXT`)
			if err != nil {
				return fmt.Errorf("migration 23 failed to add image_paths column: %w", err)
			}
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (23, 'Add approval_images table and image_paths column')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 23: %w", err)
		}

		slog.Info("Migration 23 applied successfully")
	}

	// Migration 24: Add reviewed field to sessions table for marking sessions as checked
	if currentVersion < 24 {
		slog.Info("Applying migration 24: Add reviewed field to sessions table")

		// Check if column already exists
		var columnExists int
		err = s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('sessions')
			WHERE name = 'reviewed'
		`).Scan(&columnExists)
		if err != nil {
			return fmt.Errorf("failed to check reviewed column: %w", err)
		}

		// Only add column if it doesn't exist
		if columnExists == 0 {
			_, err = s.db.Exec(`
				ALTER TABLE sessions
				ADD COLUMN reviewed BOOLEAN DEFAULT FALSE
			`)
			if err != nil {
				return fmt.Errorf("failed to add reviewed column: %w", err)
			}
		}

		// Add index for efficient filtering
		_, err = s.db.Exec(`
			CREATE INDEX IF NOT EXISTS idx_sessions_reviewed
			ON sessions(reviewed)
		`)
		if err != nil {
			return fmt.Errorf("failed to create reviewed index: %w", err)
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (24, 'Add reviewed field to sessions table for marking sessions as checked')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 24: %w", err)
		}

		slog.Info("Migration 24 applied successfully")
	}

	// Migration 25: Add deleted_at column for soft delete support
	if currentVersion < 25 {
		slog.Info("Applying migration 25: Add deleted_at column for soft delete support")

		// Check if deleted_at column already exists for idempotency
		var deletedAtExists int
		err := s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('sessions')
			WHERE name = 'deleted_at'
		`).Scan(&deletedAtExists)
		if err != nil {
			return fmt.Errorf("failed to check for deleted_at column: %w", err)
		}

		if deletedAtExists == 0 {
			// Add deleted_at column
			_, err = s.db.Exec(`ALTER TABLE sessions ADD COLUMN deleted_at TIMESTAMP NULL`)
			if err != nil {
				return fmt.Errorf("failed to add deleted_at column: %w", err)
			}
		}

		// Add index for efficient filtering
		_, err = s.db.Exec(`
			CREATE INDEX IF NOT EXISTS idx_sessions_deleted_at
			ON sessions(deleted_at)
		`)
		if err != nil {
			return fmt.Errorf("failed to create deleted_at index: %w", err)
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (25, 'Add deleted_at column for soft delete support')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 25: %w", err)
		}

		slog.Info("Migration 25 applied successfully")
	}

	// Migration 26: Add FTS5 search, tags, and pinning support
	if currentVersion < 26 {
		slog.Info("Applying migration 26: Add FTS5 search, tags, and pinning support")

		// Check if pinned column already exists for idempotency
		var pinnedExists int
		err := s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('sessions')
			WHERE name = 'pinned'
		`).Scan(&pinnedExists)
		if err != nil {
			return fmt.Errorf("failed to check for pinned column: %w", err)
		}

		if pinnedExists == 0 {
			// Add pinned column to sessions table
			_, err = s.db.Exec(`ALTER TABLE sessions ADD COLUMN pinned BOOLEAN DEFAULT FALSE`)
			if err != nil {
				return fmt.Errorf("failed to add pinned column: %w", err)
			}
		}

		// Create index on pinned column (partial index for TRUE values only)
		_, err = s.db.Exec(`
			CREATE INDEX IF NOT EXISTS idx_sessions_pinned
			ON sessions(pinned) WHERE pinned = TRUE
		`)
		if err != nil {
			return fmt.Errorf("failed to create pinned index: %w", err)
		}

		// Create tags table
		_, err = s.db.Exec(`
			CREATE TABLE IF NOT EXISTS tags (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				name TEXT NOT NULL UNIQUE COLLATE NOCASE,
				color TEXT NOT NULL,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)
		`)
		if err != nil {
			return fmt.Errorf("failed to create tags table: %w", err)
		}

		_, err = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_tags_name ON tags(name)`)
		if err != nil {
			return fmt.Errorf("failed to create tags name index: %w", err)
		}

		// Create session_tags junction table
		_, err = s.db.Exec(`
			CREATE TABLE IF NOT EXISTS session_tags (
				session_id TEXT NOT NULL,
				tag_id INTEGER NOT NULL,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				PRIMARY KEY (session_id, tag_id),
				FOREIGN KEY (session_id) REFERENCES sessions(id) ON DELETE CASCADE,
				FOREIGN KEY (tag_id) REFERENCES tags(id) ON DELETE CASCADE
			)
		`)
		if err != nil {
			return fmt.Errorf("failed to create session_tags table: %w", err)
		}

		_, err = s.db.Exec(`
			CREATE INDEX IF NOT EXISTS idx_session_tags_session ON session_tags(session_id)
		`)
		if err != nil {
			return fmt.Errorf("failed to create session_tags session index: %w", err)
		}

		_, err = s.db.Exec(`
			CREATE INDEX IF NOT EXISTS idx_session_tags_tag ON session_tags(tag_id)
		`)
		if err != nil {
			return fmt.Errorf("failed to create session_tags tag index: %w", err)
		}

		// Check if FTS5 virtual table already exists
		var ftsExists int
		err = s.db.QueryRow(`
			SELECT COUNT(*) FROM sqlite_master
			WHERE type='table' AND name='sessions_fts'
		`).Scan(&ftsExists)
		if err != nil {
			return fmt.Errorf("failed to check for FTS5 table: %w", err)
		}

		if ftsExists == 0 {
			// Create FTS5 virtual table WITHOUT external content (FTS5 will store its own data)
			// External content pattern is complex with triggers, so we use standard FTS5
			_, err = s.db.Exec(`
				CREATE VIRTUAL TABLE sessions_fts USING fts5(
					session_id UNINDEXED,
					session_name,
					session_summary,
					conversation_content,
					tag_names,
					tokenize='porter unicode61 remove_diacritics 0',
					prefix='2 3'
				)
			`)
			if err != nil {
				return fmt.Errorf("failed to create FTS5 table: %w", err)
			}
		}

		// Create FTS5 sync triggers (use IF NOT EXISTS for idempotency)
		_, err = s.db.Exec(`
			CREATE TRIGGER IF NOT EXISTS sessions_fts_insert AFTER INSERT ON sessions BEGIN
				INSERT INTO sessions_fts(session_id, session_name, session_summary, conversation_content, tag_names)
				VALUES (
					new.id,
					new.query,
					COALESCE(new.summary, ''),
					'',
					''
				);
			END
		`)
		if err != nil {
			return fmt.Errorf("failed to create sessions_fts_insert trigger: %w", err)
		}

		_, err = s.db.Exec(`
			CREATE TRIGGER IF NOT EXISTS sessions_fts_update AFTER UPDATE ON sessions BEGIN
				DELETE FROM sessions_fts WHERE session_id = old.id;
				INSERT INTO sessions_fts(session_id, session_name, session_summary, conversation_content, tag_names)
				VALUES (
					new.id,
					new.query,
					COALESCE(new.summary, ''),
					COALESCE((SELECT GROUP_CONCAT(ce.content, ' ') FROM conversation_events ce WHERE ce.session_id = new.id AND ce.content IS NOT NULL), ''),
					COALESCE((SELECT GROUP_CONCAT(t.name, ' ') FROM session_tags st JOIN tags t ON st.tag_id = t.id WHERE st.session_id = new.id), '')
				);
			END
		`)
		if err != nil {
			return fmt.Errorf("failed to create sessions_fts_update trigger: %w", err)
		}

		_, err = s.db.Exec(`
			CREATE TRIGGER IF NOT EXISTS sessions_fts_delete AFTER DELETE ON sessions BEGIN
				DELETE FROM sessions_fts WHERE session_id = old.id;
			END
		`)
		if err != nil {
			return fmt.Errorf("failed to create sessions_fts_delete trigger: %w", err)
		}

		// Trigger to update conversation_content when conversation events are added
		_, err = s.db.Exec(`
			CREATE TRIGGER IF NOT EXISTS conversation_fts_update AFTER INSERT ON conversation_events BEGIN
				DELETE FROM sessions_fts WHERE session_id = new.session_id;
				INSERT INTO sessions_fts(session_id, session_name, session_summary, conversation_content, tag_names)
				SELECT s.id, s.query, COALESCE(s.summary, ''),
					COALESCE((SELECT GROUP_CONCAT(ce.content, ' ') FROM conversation_events ce WHERE ce.session_id = s.id AND ce.content IS NOT NULL), ''),
					COALESCE((SELECT GROUP_CONCAT(t.name, ' ') FROM session_tags st JOIN tags t ON st.tag_id = t.id WHERE st.session_id = s.id), '')
				FROM sessions s WHERE s.id = new.session_id;
			END
		`)
		if err != nil {
			return fmt.Errorf("failed to create conversation_fts_update trigger: %w", err)
		}

		// Triggers to update tag_names when tags are added/removed
		_, err = s.db.Exec(`
			CREATE TRIGGER IF NOT EXISTS session_tags_fts_insert AFTER INSERT ON session_tags BEGIN
				DELETE FROM sessions_fts WHERE session_id = new.session_id;
				INSERT INTO sessions_fts(session_id, session_name, session_summary, conversation_content, tag_names)
				SELECT s.id, s.query, COALESCE(s.summary, ''),
					COALESCE((SELECT GROUP_CONCAT(ce.content, ' ') FROM conversation_events ce WHERE ce.session_id = s.id AND ce.content IS NOT NULL), ''),
					COALESCE((SELECT GROUP_CONCAT(t.name, ' ') FROM session_tags st JOIN tags t ON st.tag_id = t.id WHERE st.session_id = s.id), '')
				FROM sessions s WHERE s.id = new.session_id;
			END
		`)
		if err != nil {
			return fmt.Errorf("failed to create session_tags_fts_insert trigger: %w", err)
		}

		_, err = s.db.Exec(`
			CREATE TRIGGER IF NOT EXISTS session_tags_fts_delete AFTER DELETE ON session_tags BEGIN
				DELETE FROM sessions_fts WHERE session_id = old.session_id;
				INSERT INTO sessions_fts(session_id, session_name, session_summary, conversation_content, tag_names)
				SELECT s.id, s.query, COALESCE(s.summary, ''),
					COALESCE((SELECT GROUP_CONCAT(ce.content, ' ') FROM conversation_events ce WHERE ce.session_id = s.id AND ce.content IS NOT NULL), ''),
					COALESCE((SELECT GROUP_CONCAT(t.name, ' ') FROM session_tags st JOIN tags t ON st.tag_id = t.id WHERE st.session_id = s.id), '')
				FROM sessions s WHERE s.id = old.session_id;
			END
		`)
		if err != nil {
			return fmt.Errorf("failed to create session_tags_fts_delete trigger: %w", err)
		}

		// Populate FTS5 index for existing sessions (one-time backfill)
		if ftsExists == 0 {
			_, err = s.db.Exec(`
				INSERT INTO sessions_fts(session_id, session_name, session_summary, conversation_content, tag_names)
				SELECT s.id, s.query, COALESCE(s.summary, ''),
					COALESCE((SELECT GROUP_CONCAT(ce.content, ' ') FROM conversation_events ce WHERE ce.session_id = s.id AND ce.content IS NOT NULL), ''),
					''
				FROM sessions s WHERE s.deleted_at IS NULL
			`)
			if err != nil {
				return fmt.Errorf("failed to backfill FTS5 index: %w", err)
			}
		}

		// Record migration
		_, err = s.db.Exec(`
			INSERT INTO schema_version (version, description)
			VALUES (26, 'Add FTS5 search, tags, and pinning support')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 26: %w", err)
		}

		slog.Info("Migration 26 applied successfully")
	}

	// Migration 27: Add RPI stage tracking columns
	if currentVersion < 27 {
		slog.Info("Applying migration 27: Add RPI stage tracking columns")

		// Check if rpi_stage column already exists for idempotency
		var rpiStageExists int
		err := s.db.QueryRow(`
			SELECT COUNT(*) FROM pragma_table_info('sessions') WHERE name='rpi_stage'
		`).Scan(&rpiStageExists)
		if err != nil {
			return fmt.Errorf("failed to check rpi_stage column: %w", err)
		}

		if rpiStageExists == 0 {
			_, err = s.db.Exec(`
				ALTER TABLE sessions ADD COLUMN rpi_stage TEXT DEFAULT 'research'
					CHECK(rpi_stage IN ('research', 'plan', 'implement', 'review', 'complete'))
			`)
			if err != nil {
				return fmt.Errorf("failed to add rpi_stage column: %w", err)
			}

			_, err = s.db.Exec(`
				ALTER TABLE sessions ADD COLUMN rpi_stage_source TEXT DEFAULT 'auto'
					CHECK(rpi_stage_source IN ('auto', 'manual'))
			`)
			if err != nil {
				return fmt.Errorf("failed to add rpi_stage_source column: %w", err)
			}

			_, err = s.db.Exec(`
				CREATE INDEX IF NOT EXISTS idx_sessions_rpi_stage ON sessions(rpi_stage)
			`)
			if err != nil {
				return fmt.Errorf("failed to create rpi_stage index: %w", err)
			}
		}

		_, err = s.db.Exec(`
			INSERT OR IGNORE INTO schema_version (version, description)
			VALUES (27, 'Add RPI stage tracking')
		`)
		if err != nil {
			return fmt.Errorf("failed to record migration 27: %w", err)
		}

		slog.Info("Migration 27 applied successfully")
	}

	return nil
}

// validateSchema ensures the database schema is in the expected state
func (s *SQLiteStore) validateSchema() error {
	// Validate user_settings table exists
	var userSettingsExists int
	err := s.db.QueryRow(`
		SELECT COUNT(*) FROM sqlite_master
		WHERE type='table' AND name='user_settings'
	`).Scan(&userSettingsExists)
	if err != nil {
		return fmt.Errorf("failed to validate user_settings table: %w", err)
	}
	if userSettingsExists == 0 {
		return fmt.Errorf("schema validation failed: user_settings table missing")
	}

	// Validate additional_directories column exists
	var additionalDirsExists int
	err = s.db.QueryRow(`
		SELECT COUNT(*) FROM pragma_table_info('sessions')
		WHERE name = 'additional_directories'
	`).Scan(&additionalDirsExists)
	if err != nil {
		return fmt.Errorf("failed to validate additional_directories column: %w", err)
	}
	if additionalDirsExists == 0 {
		return fmt.Errorf("schema validation failed: additional_directories column missing")
	}

	// Validate pinned column exists
	var pinnedExists int
	err = s.db.QueryRow(`
		SELECT COUNT(*) FROM pragma_table_info('sessions')
		WHERE name = 'pinned'
	`).Scan(&pinnedExists)
	if err != nil {
		return fmt.Errorf("failed to validate pinned column: %w", err)
	}
	if pinnedExists == 0 {
		return fmt.Errorf("schema validation failed: pinned column missing")
	}

	// Validate FTS5 table exists
	var ftsExists int
	err = s.db.QueryRow(`
		SELECT COUNT(*) FROM sqlite_master
		WHERE type='table' AND name='sessions_fts'
	`).Scan(&ftsExists)
	if err != nil {
		return fmt.Errorf("failed to validate FTS5 table: %w", err)
	}
	if ftsExists == 0 {
		return fmt.Errorf("schema validation failed: sessions_fts table missing")
	}

	// Validate schema version is at least 27
	var currentVersion int
	err = s.db.QueryRow("SELECT MAX(version) FROM schema_version").Scan(&currentVersion)
	if err != nil {
		return fmt.Errorf("failed to get schema version: %w", err)
	}
	if currentVersion < 27 {
		return fmt.Errorf("schema validation failed: version %d is less than required 27", currentVersion)
	}

	slog.Info("Schema validation successful",
		"version", currentVersion,
		"user_settings_table", "present",
		"additional_directories_column", "present",
		"pinned_column", "present",
		"fts5_table", "present")

	return nil
}

// Close closes the database connection
func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

// CreateSession creates a new session
func (s *SQLiteStore) CreateSession(ctx context.Context, session *Session) error {
	query := `
		INSERT INTO sessions (
			id, run_id, claude_session_id, parent_session_id,
			query, summary, title, model, model_id, working_dir, max_turns, system_prompt, append_system_prompt, custom_instructions,
			permission_prompt_tool, allowed_tools, disallowed_tools,
			status, created_at, last_activity_at, auto_accept_edits, archived, dangerously_skip_permissions, dangerously_skip_permissions_expires_at,
			dangerously_skip_permissions_timeout_ms,
			proxy_enabled, proxy_base_url, proxy_model_override, proxy_api_key, additional_directories, editor_state
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	_, err := s.db.ExecContext(ctx, query,
		session.ID, session.RunID, session.ClaudeSessionID, session.ParentSessionID,
		session.Query, session.Summary, session.Title, session.Model, session.ModelID, session.WorkingDir, session.MaxTurns,
		session.SystemPrompt, session.AppendSystemPrompt, session.CustomInstructions,
		session.PermissionPromptTool, session.AllowedTools, session.DisallowedTools,
		session.Status, session.CreatedAt, session.LastActivityAt, session.AutoAcceptEdits, session.Archived,
		session.DangerouslySkipPermissions, session.DangerouslySkipPermissionsExpiresAt,
		session.DangerouslySkipPermissionsTimeoutMs,
		session.ProxyEnabled, session.ProxyBaseURL, session.ProxyModelOverride, session.ProxyAPIKey,
		session.AdditionalDirectories, session.EditorState,
	)
	if err != nil {
		return fmt.Errorf("failed to create session: %w", err)
	}
	return nil
}

// UpdateSession updates session fields
func (s *SQLiteStore) UpdateSession(ctx context.Context, sessionID string, updates SessionUpdate) error {
	query := `UPDATE sessions SET`
	args := []interface{}{}
	setParts := []string{}

	if updates.LastActivityAt != nil {
		setParts = append(setParts, "last_activity_at = ?")
		args = append(args, *updates.LastActivityAt)
	}
	if updates.ClaudeSessionID != nil {
		setParts = append(setParts, "claude_session_id = ?")
		args = append(args, *updates.ClaudeSessionID)
	}
	if updates.Query != nil {
		setParts = append(setParts, "query = ?")
		args = append(args, *updates.Query)
	}
	if updates.Status != nil {
		setParts = append(setParts, "status = ?")
		args = append(args, *updates.Status)
	}
	if updates.CompletedAt != nil {
		setParts = append(setParts, "completed_at = ?")
		args = append(args, *updates.CompletedAt)
	}
	if updates.CostUSD != nil {
		setParts = append(setParts, "cost_usd = ?")
		args = append(args, *updates.CostUSD)
	}
	if updates.InputTokens != nil {
		setParts = append(setParts, "input_tokens = ?")
		args = append(args, *updates.InputTokens)
	}
	if updates.OutputTokens != nil {
		setParts = append(setParts, "output_tokens = ?")
		args = append(args, *updates.OutputTokens)
	}
	if updates.CacheCreationInputTokens != nil {
		setParts = append(setParts, "cache_creation_input_tokens = ?")
		args = append(args, *updates.CacheCreationInputTokens)
	}
	if updates.CacheReadInputTokens != nil {
		setParts = append(setParts, "cache_read_input_tokens = ?")
		args = append(args, *updates.CacheReadInputTokens)
	}
	if updates.EffectiveContextTokens != nil {
		setParts = append(setParts, "effective_context_tokens = ?")
		args = append(args, *updates.EffectiveContextTokens)
	}
	if updates.DurationMS != nil {
		setParts = append(setParts, "duration_ms = ?")
		args = append(args, *updates.DurationMS)
	}
	if updates.NumTurns != nil {
		setParts = append(setParts, "num_turns = ?")
		args = append(args, *updates.NumTurns)
	}
	if updates.ResultContent != nil {
		setParts = append(setParts, "result_content = ?")
		args = append(args, *updates.ResultContent)
	}
	if updates.ErrorMessage != nil {
		setParts = append(setParts, "error_message = ?")
		args = append(args, *updates.ErrorMessage)
	}
	if updates.Summary != nil {
		setParts = append(setParts, "summary = ?")
		args = append(args, *updates.Summary)
	}
	if updates.Title != nil {
		setParts = append(setParts, "title = ?")
		args = append(args, *updates.Title)
	}
	if updates.AutoAcceptEdits != nil {
		setParts = append(setParts, "auto_accept_edits = ?")
		args = append(args, *updates.AutoAcceptEdits)
	}
	if updates.DangerouslySkipPermissions != nil {
		setParts = append(setParts, "dangerously_skip_permissions = ?")
		args = append(args, *updates.DangerouslySkipPermissions)
	}
	if updates.DangerouslySkipPermissionsExpiresAt != nil {
		setParts = append(setParts, "dangerously_skip_permissions_expires_at = ?")
		if *updates.DangerouslySkipPermissionsExpiresAt != nil {
			args = append(args, **updates.DangerouslySkipPermissionsExpiresAt)
		} else {
			args = append(args, nil)
		}
	}
	if updates.DangerouslySkipPermissionsTimeoutMs != nil {
		setParts = append(setParts, "dangerously_skip_permissions_timeout_ms = ?")
		args = append(args, *updates.DangerouslySkipPermissionsTimeoutMs)
	}
	if updates.Model != nil {
		setParts = append(setParts, "model = ?")
		args = append(args, *updates.Model)
	}
	if updates.ModelID != nil {
		setParts = append(setParts, "model_id = ?")
		args = append(args, *updates.ModelID)
	}
	if updates.Archived != nil {
		setParts = append(setParts, "archived = ?")
		args = append(args, *updates.Archived)
	}
	if updates.Reviewed != nil {
		setParts = append(setParts, "reviewed = ?")
		args = append(args, *updates.Reviewed)
	}
	if updates.Pinned != nil {
		setParts = append(setParts, "pinned = ?")
		args = append(args, *updates.Pinned)
	}
	// Handle proxy field updates
	if updates.ProxyEnabled != nil {
		setParts = append(setParts, "proxy_enabled = ?")
		args = append(args, *updates.ProxyEnabled)
	}
	if updates.ProxyBaseURL != nil {
		setParts = append(setParts, "proxy_base_url = ?")
		args = append(args, *updates.ProxyBaseURL)
	}
	if updates.ProxyModelOverride != nil {
		setParts = append(setParts, "proxy_model_override = ?")
		args = append(args, *updates.ProxyModelOverride)
	}
	if updates.ProxyAPIKey != nil {
		setParts = append(setParts, "proxy_api_key = ?")
		args = append(args, *updates.ProxyAPIKey)
	}
	if updates.AdditionalDirectories != nil {
		setParts = append(setParts, "additional_directories = ?")
		args = append(args, *updates.AdditionalDirectories)
	}
	if updates.WorkingDir != nil {
		setParts = append(setParts, "working_dir = ?")
		args = append(args, *updates.WorkingDir)
	}
	if updates.EditorState != nil {
		setParts = append(setParts, "editor_state = ?")
		args = append(args, *updates.EditorState)
	}

	if len(setParts) == 0 {
		// No fields to update is OK - this is a no-op
		return nil
	}

	query += " " + strings.Join(setParts, ", ")

	query += " WHERE id = ?"
	args = append(args, sessionID)

	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to update session: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("session not found: %s", sessionID)
	}

	return nil
}

// HardDeleteSession permanently deletes a session from the database
func (s *SQLiteStore) HardDeleteSession(ctx context.Context, sessionID string) error {
	query := `DELETE FROM sessions WHERE id = ?`
	result, err := s.db.ExecContext(ctx, query, sessionID)
	if err != nil {
		return fmt.Errorf("failed to delete session: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// SoftDeleteSession marks a session as deleted by setting deleted_at timestamp
func (s *SQLiteStore) SoftDeleteSession(ctx context.Context, sessionID string) error {
	query := `UPDATE sessions SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`
	result, err := s.db.ExecContext(ctx, query, time.Now(), sessionID)
	if err != nil {
		return fmt.Errorf("failed to soft delete session: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// RestoreSession clears the deleted_at timestamp to restore a soft-deleted session
func (s *SQLiteStore) RestoreSession(ctx context.Context, sessionID string) error {
	query := `UPDATE sessions SET deleted_at = NULL WHERE id = ? AND deleted_at IS NOT NULL`
	result, err := s.db.ExecContext(ctx, query, sessionID)
	if err != nil {
		return fmt.Errorf("failed to restore session: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// GetSession retrieves a session by ID
func (s *SQLiteStore) GetSession(ctx context.Context, sessionID string) (*Session, error) {
	query := `
		SELECT id, run_id, claude_session_id, parent_session_id,
			query, summary, title, model, model_id, working_dir, max_turns, system_prompt, append_system_prompt, custom_instructions,
			permission_prompt_tool, allowed_tools, disallowed_tools,
			status, created_at, last_activity_at, completed_at,
			cost_usd, input_tokens, output_tokens, cache_creation_input_tokens, cache_read_input_tokens, effective_context_tokens,
			duration_ms, num_turns, result_content, error_message, auto_accept_edits, archived, reviewed,
			dangerously_skip_permissions, dangerously_skip_permissions_expires_at, dangerously_skip_permissions_timeout_ms,
			proxy_enabled, proxy_base_url, proxy_model_override, proxy_api_key, additional_directories, editor_state, deleted_at, pinned,
			rpi_stage, rpi_stage_source
		FROM sessions WHERE id = ?
	`

	var session Session
	var claudeSessionID, parentSessionID, summary, title, model, modelID, workingDir, systemPrompt, appendSystemPrompt, customInstructions sql.NullString
	var permissionPromptTool, allowedTools, disallowedTools sql.NullString
	var completedAt sql.NullTime
	var costUSD sql.NullFloat64
	var inputTokens, outputTokens, cacheCreationInputTokens, cacheReadInputTokens, effectiveContextTokens sql.NullInt64
	var durationMS, numTurns sql.NullInt64
	var resultContent, errorMessage sql.NullString
	var archived sql.NullBool
	var reviewed sql.NullBool
	var dangerouslySkipPermissionsExpiresAt sql.NullTime
	var dangerouslySkipPermissionsTimeoutMs sql.NullInt64
	var proxyEnabled sql.NullBool
	var proxyBaseURL, proxyModelOverride, proxyAPIKey sql.NullString
	var additionalDirectories sql.NullString
	var editorState sql.NullString
	var deletedAt sql.NullTime

	err := s.db.QueryRowContext(ctx, query, sessionID).Scan(
		&session.ID, &session.RunID, &claudeSessionID, &parentSessionID,
		&session.Query, &summary, &title, &model, &modelID, &workingDir, &session.MaxTurns,
		&systemPrompt, &appendSystemPrompt, &customInstructions,
		&permissionPromptTool, &allowedTools, &disallowedTools,
		&session.Status, &session.CreatedAt, &session.LastActivityAt, &completedAt,
		&costUSD, &inputTokens, &outputTokens, &cacheCreationInputTokens, &cacheReadInputTokens, &effectiveContextTokens,
		&durationMS, &numTurns, &resultContent, &errorMessage, &session.AutoAcceptEdits,
		&archived, &reviewed, &session.DangerouslySkipPermissions, &dangerouslySkipPermissionsExpiresAt, &dangerouslySkipPermissionsTimeoutMs,
		&proxyEnabled, &proxyBaseURL, &proxyModelOverride, &proxyAPIKey, &additionalDirectories, &editorState, &deletedAt, &session.Pinned,
		&session.RPIStage, &session.RPIStageSource,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("session not found: %s", sessionID)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get session: %w", err)
	}

	// Handle nullable fields
	session.ClaudeSessionID = claudeSessionID.String
	session.ParentSessionID = parentSessionID.String
	session.Summary = summary.String
	session.Title = title.String
	session.Model = model.String
	session.ModelID = modelID.String
	session.WorkingDir = workingDir.String
	session.SystemPrompt = systemPrompt.String
	session.AppendSystemPrompt = appendSystemPrompt.String
	session.CustomInstructions = customInstructions.String
	session.PermissionPromptTool = permissionPromptTool.String
	session.AllowedTools = allowedTools.String
	session.DisallowedTools = disallowedTools.String
	session.ResultContent = resultContent.String
	session.ErrorMessage = errorMessage.String
	if completedAt.Valid {
		session.CompletedAt = &completedAt.Time
	}
	if costUSD.Valid {
		session.CostUSD = &costUSD.Float64
	}
	if inputTokens.Valid {
		tokens := int(inputTokens.Int64)
		session.InputTokens = &tokens
	}
	if outputTokens.Valid {
		tokens := int(outputTokens.Int64)
		session.OutputTokens = &tokens
	}
	if cacheCreationInputTokens.Valid {
		tokens := int(cacheCreationInputTokens.Int64)
		session.CacheCreationInputTokens = &tokens
	}
	if cacheReadInputTokens.Valid {
		tokens := int(cacheReadInputTokens.Int64)
		session.CacheReadInputTokens = &tokens
	}
	if effectiveContextTokens.Valid {
		tokens := int(effectiveContextTokens.Int64)
		session.EffectiveContextTokens = &tokens
	}
	if durationMS.Valid {
		duration := int(durationMS.Int64)
		session.DurationMS = &duration
	}
	if numTurns.Valid {
		turns := int(numTurns.Int64)
		session.NumTurns = &turns
	}

	// Handle archived field - default to false if NULL
	session.Archived = archived.Valid && archived.Bool
	session.Reviewed = reviewed.Valid && reviewed.Bool

	// Handle dangerously skip permissions expires at
	if dangerouslySkipPermissionsExpiresAt.Valid {
		session.DangerouslySkipPermissionsExpiresAt = &dangerouslySkipPermissionsExpiresAt.Time
	}

	// Handle dangerously skip permissions timeout ms
	if dangerouslySkipPermissionsTimeoutMs.Valid {
		session.DangerouslySkipPermissionsTimeoutMs = &dangerouslySkipPermissionsTimeoutMs.Int64
	}

	// Handle proxy fields
	session.ProxyEnabled = proxyEnabled.Valid && proxyEnabled.Bool
	session.ProxyBaseURL = proxyBaseURL.String
	session.ProxyModelOverride = proxyModelOverride.String
	session.ProxyAPIKey = proxyAPIKey.String

	// Handle additional directories
	session.AdditionalDirectories = additionalDirectories.String

	// Handle editor state
	if editorState.Valid {
		session.EditorState = &editorState.String
	}

	// Handle deleted_at
	if deletedAt.Valid {
		session.DeletedAt = &deletedAt.Time
	}

	return &session, nil
}

// GetSessionByRunID retrieves a session by its run_id
func (s *SQLiteStore) GetSessionByRunID(ctx context.Context, runID string) (*Session, error) {
	query := `
		SELECT id, run_id, claude_session_id, parent_session_id,
			query, summary, title, model, model_id, working_dir, max_turns, system_prompt, append_system_prompt, custom_instructions,
			permission_prompt_tool, allowed_tools, disallowed_tools,
			status, created_at, last_activity_at, completed_at,
			cost_usd, input_tokens, output_tokens, cache_creation_input_tokens, cache_read_input_tokens, effective_context_tokens,
			duration_ms, num_turns, result_content, error_message, auto_accept_edits, archived, reviewed,
			dangerously_skip_permissions, dangerously_skip_permissions_expires_at, dangerously_skip_permissions_timeout_ms,
			proxy_enabled, proxy_base_url, proxy_model_override, proxy_api_key, additional_directories, editor_state, deleted_at, pinned,
			rpi_stage, rpi_stage_source
		FROM sessions
		WHERE run_id = ?
	`

	var session Session
	var claudeSessionID, parentSessionID, summary, title, model, modelID, workingDir, systemPrompt, appendSystemPrompt, customInstructions sql.NullString
	var permissionPromptTool, allowedTools, disallowedTools sql.NullString
	var completedAt sql.NullTime
	var costUSD sql.NullFloat64
	var inputTokens, outputTokens, cacheCreationInputTokens, cacheReadInputTokens, effectiveContextTokens sql.NullInt64
	var durationMS, numTurns sql.NullInt64
	var resultContent, errorMessage sql.NullString
	var archived sql.NullBool
	var reviewed sql.NullBool
	var dangerouslySkipPermissionsExpiresAt sql.NullTime
	var dangerouslySkipPermissionsTimeoutMs sql.NullInt64
	var proxyEnabled sql.NullBool
	var proxyBaseURL, proxyModelOverride, proxyAPIKey sql.NullString
	var additionalDirectories sql.NullString
	var editorState sql.NullString
	var deletedAt sql.NullTime

	err := s.db.QueryRowContext(ctx, query, runID).Scan(
		&session.ID, &session.RunID, &claudeSessionID, &parentSessionID,
		&session.Query, &summary, &title, &model, &modelID, &workingDir, &session.MaxTurns,
		&systemPrompt, &appendSystemPrompt, &customInstructions,
		&permissionPromptTool, &allowedTools, &disallowedTools,
		&session.Status, &session.CreatedAt, &session.LastActivityAt, &completedAt,
		&costUSD, &inputTokens, &outputTokens, &cacheCreationInputTokens, &cacheReadInputTokens, &effectiveContextTokens,
		&durationMS, &numTurns, &resultContent, &errorMessage, &session.AutoAcceptEdits,
		&archived, &reviewed, &session.DangerouslySkipPermissions, &dangerouslySkipPermissionsExpiresAt, &dangerouslySkipPermissionsTimeoutMs,
		&proxyEnabled, &proxyBaseURL, &proxyModelOverride, &proxyAPIKey, &additionalDirectories, &editorState, &deletedAt, &session.Pinned,
		&session.RPIStage, &session.RPIStageSource,
	)
	if err == sql.ErrNoRows {
		return nil, nil // No session found
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get session by run_id: %w", err)
	}

	// Convert nullable fields
	session.ClaudeSessionID = claudeSessionID.String
	session.ParentSessionID = parentSessionID.String
	session.Summary = summary.String
	session.Title = title.String
	session.Model = model.String
	session.ModelID = modelID.String
	session.WorkingDir = workingDir.String
	session.SystemPrompt = systemPrompt.String
	session.AppendSystemPrompt = appendSystemPrompt.String
	session.CustomInstructions = customInstructions.String
	session.PermissionPromptTool = permissionPromptTool.String
	session.AllowedTools = allowedTools.String
	session.DisallowedTools = disallowedTools.String
	session.ResultContent = resultContent.String
	session.ErrorMessage = errorMessage.String
	if completedAt.Valid {
		session.CompletedAt = &completedAt.Time
	}
	if costUSD.Valid {
		session.CostUSD = &costUSD.Float64
	}
	if inputTokens.Valid {
		tokens := int(inputTokens.Int64)
		session.InputTokens = &tokens
	}
	if outputTokens.Valid {
		tokens := int(outputTokens.Int64)
		session.OutputTokens = &tokens
	}
	if cacheCreationInputTokens.Valid {
		tokens := int(cacheCreationInputTokens.Int64)
		session.CacheCreationInputTokens = &tokens
	}
	if cacheReadInputTokens.Valid {
		tokens := int(cacheReadInputTokens.Int64)
		session.CacheReadInputTokens = &tokens
	}
	if effectiveContextTokens.Valid {
		tokens := int(effectiveContextTokens.Int64)
		session.EffectiveContextTokens = &tokens
	}
	if durationMS.Valid {
		duration := int(durationMS.Int64)
		session.DurationMS = &duration
	}
	if numTurns.Valid {
		turns := int(numTurns.Int64)
		session.NumTurns = &turns
	}

	// Handle archived field - default to false if NULL
	session.Archived = archived.Valid && archived.Bool
	session.Reviewed = reviewed.Valid && reviewed.Bool

	// Handle dangerously skip permissions expires at
	if dangerouslySkipPermissionsExpiresAt.Valid {
		session.DangerouslySkipPermissionsExpiresAt = &dangerouslySkipPermissionsExpiresAt.Time
	}

	// Handle dangerously skip permissions timeout ms
	if dangerouslySkipPermissionsTimeoutMs.Valid {
		session.DangerouslySkipPermissionsTimeoutMs = &dangerouslySkipPermissionsTimeoutMs.Int64
	}

	// Handle proxy fields
	session.ProxyEnabled = proxyEnabled.Valid && proxyEnabled.Bool
	session.ProxyBaseURL = proxyBaseURL.String
	session.ProxyModelOverride = proxyModelOverride.String
	session.ProxyAPIKey = proxyAPIKey.String

	// Handle additional directories
	session.AdditionalDirectories = additionalDirectories.String

	// Handle editor state
	if editorState.Valid {
		session.EditorState = &editorState.String
	}

	// Handle deleted_at
	if deletedAt.Valid {
		session.DeletedAt = &deletedAt.Time
	}

	return &session, nil
}

// ListSessions retrieves all sessions
func (s *SQLiteStore) ListSessions(ctx context.Context) ([]*Session, error) {
	query := `
		SELECT id, run_id, claude_session_id, parent_session_id,
			query, summary, title, model, model_id, working_dir, max_turns, system_prompt, append_system_prompt, custom_instructions,
			permission_prompt_tool, allowed_tools, disallowed_tools,
			status, created_at, last_activity_at, completed_at,
			cost_usd, input_tokens, output_tokens, cache_creation_input_tokens, cache_read_input_tokens, effective_context_tokens,
		duration_ms, num_turns, result_content, error_message, auto_accept_edits, archived, reviewed,
			dangerously_skip_permissions, dangerously_skip_permissions_expires_at, dangerously_skip_permissions_timeout_ms,
			proxy_enabled, proxy_base_url, proxy_model_override, proxy_api_key, additional_directories, editor_state, deleted_at, pinned,
			rpi_stage, rpi_stage_source
		FROM sessions
		WHERE deleted_at IS NULL
		ORDER BY pinned DESC, last_activity_at DESC
	`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var sessions []*Session
	for rows.Next() {
		var session Session
		var claudeSessionID, parentSessionID, summary, title, model, modelID, workingDir, systemPrompt, appendSystemPrompt, customInstructions sql.NullString
		var permissionPromptTool, allowedTools, disallowedTools sql.NullString
		var completedAt sql.NullTime
		var costUSD sql.NullFloat64
		var inputTokens, outputTokens, cacheCreationInputTokens, cacheReadInputTokens, effectiveContextTokens sql.NullInt64
		var durationMS, numTurns sql.NullInt64
		var resultContent, errorMessage sql.NullString
		var archived sql.NullBool
		var reviewed sql.NullBool
		var dangerouslySkipPermissionsExpiresAt sql.NullTime
		var dangerouslySkipPermissionsTimeoutMs sql.NullInt64
		var proxyEnabled sql.NullBool
		var proxyBaseURL, proxyModelOverride, proxyAPIKey sql.NullString
		var additionalDirectories sql.NullString
		var editorState sql.NullString
		var deletedAt sql.NullTime

		err := rows.Scan(
			&session.ID, &session.RunID, &claudeSessionID, &parentSessionID,
			&session.Query, &summary, &title, &model, &modelID, &workingDir, &session.MaxTurns,
			&systemPrompt, &appendSystemPrompt, &customInstructions,
			&permissionPromptTool, &allowedTools, &disallowedTools,
			&session.Status, &session.CreatedAt, &session.LastActivityAt, &completedAt,
			&costUSD, &inputTokens, &outputTokens, &cacheCreationInputTokens, &cacheReadInputTokens, &effectiveContextTokens,
			&durationMS, &numTurns, &resultContent, &errorMessage, &session.AutoAcceptEdits,
			&archived, &reviewed, &session.DangerouslySkipPermissions, &dangerouslySkipPermissionsExpiresAt, &dangerouslySkipPermissionsTimeoutMs,
			&proxyEnabled, &proxyBaseURL, &proxyModelOverride, &proxyAPIKey, &additionalDirectories, &editorState, &deletedAt, &session.Pinned,
			&session.RPIStage, &session.RPIStageSource,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan session: %w", err)
		}

		// Handle nullable fields
		session.ClaudeSessionID = claudeSessionID.String
		session.ParentSessionID = parentSessionID.String
		session.Summary = summary.String
		session.Title = title.String
		session.Model = model.String
		session.ModelID = modelID.String
		session.WorkingDir = workingDir.String
		session.SystemPrompt = systemPrompt.String
		session.AppendSystemPrompt = appendSystemPrompt.String
		session.CustomInstructions = customInstructions.String
		session.PermissionPromptTool = permissionPromptTool.String
		session.AllowedTools = allowedTools.String
		session.DisallowedTools = disallowedTools.String
		session.ResultContent = resultContent.String
		session.ErrorMessage = errorMessage.String
		if completedAt.Valid {
			session.CompletedAt = &completedAt.Time
		}
		if costUSD.Valid {
			session.CostUSD = &costUSD.Float64
		}
		if inputTokens.Valid {
			tokens := int(inputTokens.Int64)
			session.InputTokens = &tokens
		}
		if outputTokens.Valid {
			tokens := int(outputTokens.Int64)
			session.OutputTokens = &tokens
		}
		if cacheCreationInputTokens.Valid {
			tokens := int(cacheCreationInputTokens.Int64)
			session.CacheCreationInputTokens = &tokens
		}
		if cacheReadInputTokens.Valid {
			tokens := int(cacheReadInputTokens.Int64)
			session.CacheReadInputTokens = &tokens
		}
		if effectiveContextTokens.Valid {
			tokens := int(effectiveContextTokens.Int64)
			session.EffectiveContextTokens = &tokens
		}
		if durationMS.Valid {
			duration := int(durationMS.Int64)
			session.DurationMS = &duration
		}
		if numTurns.Valid {
			turns := int(numTurns.Int64)
			session.NumTurns = &turns
		}
		session.ResultContent = resultContent.String
		session.ErrorMessage = errorMessage.String

		// Handle archived field - default to false if NULL
		session.Archived = archived.Valid && archived.Bool
		session.Reviewed = reviewed.Valid && reviewed.Bool

		// Handle dangerously skip permissions expires at
		if dangerouslySkipPermissionsExpiresAt.Valid {
			session.DangerouslySkipPermissionsExpiresAt = &dangerouslySkipPermissionsExpiresAt.Time
		}

		// Handle dangerously skip permissions timeout ms
		if dangerouslySkipPermissionsTimeoutMs.Valid {
			session.DangerouslySkipPermissionsTimeoutMs = &dangerouslySkipPermissionsTimeoutMs.Int64
		}

		// Handle proxy fields
		session.ProxyEnabled = proxyEnabled.Valid && proxyEnabled.Bool
		session.ProxyBaseURL = proxyBaseURL.String
		session.ProxyModelOverride = proxyModelOverride.String
		session.ProxyAPIKey = proxyAPIKey.String

		// Handle additional directories
		session.AdditionalDirectories = additionalDirectories.String

		// Handle editor state
		if editorState.Valid {
			session.EditorState = &editorState.String
		}

		// Handle deleted_at
		if deletedAt.Valid {
			session.DeletedAt = &deletedAt.Time
		}

		sessions = append(sessions, &session)
	}

	return sessions, nil
}

// SearchSessionsByTitle searches for sessions by title using SQL LIKE
func (s *SQLiteStore) SearchSessionsByTitle(ctx context.Context, query string, limit int) ([]*Session, error) {
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}

	// Build the SQL query with LIKE pattern
	// Use % wildcards for substring matching anywhere in title
	// Filter to only leaf sessions (sessions with no children)
	// Filter to only "normal" sessions (not archived, not draft, not discarded)
	sqlQuery := `
		SELECT id, run_id, claude_session_id, parent_session_id,
			query, summary, title, model, model_id, working_dir, max_turns, system_prompt, append_system_prompt, custom_instructions,
			permission_prompt_tool, allowed_tools, disallowed_tools,
			status, created_at, last_activity_at, completed_at,
			cost_usd, input_tokens, output_tokens, cache_creation_input_tokens, cache_read_input_tokens, effective_context_tokens,
			duration_ms, num_turns, result_content, error_message, auto_accept_edits, archived, reviewed,
			dangerously_skip_permissions, dangerously_skip_permissions_expires_at, dangerously_skip_permissions_timeout_ms,
			proxy_enabled, proxy_base_url, proxy_model_override, proxy_api_key, additional_directories, editor_state, deleted_at, pinned,
			rpi_stage, rpi_stage_source
		FROM sessions
		WHERE 1=1
		AND NOT EXISTS (
			SELECT 1 FROM sessions children
			WHERE children.parent_session_id = sessions.id
		)
		AND (archived IS NULL OR archived = 0)
		AND status != 'draft'
		AND status != 'discarded'
		AND deleted_at IS NULL`

	var args []interface{}

	// Search across title, summary, and query fields to match UI display logic
	// UI shows: title || summary || query, so search should match this behavior
	if query != "" {
		sqlQuery += " AND (title LIKE ? OR summary LIKE ? OR query LIKE ?)"
		args = append(args, "%"+query+"%", "%"+query+"%", "%"+query+"%")
	}

	// Order by last activity and limit
	// Look at 20 most recent sessions for performance
	sqlQuery += `
		ORDER BY last_activity_at DESC
		LIMIT 20`

	// Then apply the user's limit in Go after fetching
	rows, err := s.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("search sessions query: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var sessions []*Session
	for rows.Next() {
		var session Session
		var claudeSessionID, parentSessionID, summary, title, model, modelID, workingDir, systemPrompt, appendSystemPrompt, customInstructions sql.NullString
		var permissionPromptTool, allowedTools, disallowedTools sql.NullString
		var completedAt sql.NullTime
		var costUSD sql.NullFloat64
		var inputTokens, outputTokens, cacheCreationInputTokens, cacheReadInputTokens, effectiveContextTokens sql.NullInt64
		var durationMS, numTurns sql.NullInt64
		var resultContent, errorMessage sql.NullString
		var archived sql.NullBool
		var reviewed sql.NullBool
		var dangerouslySkipPermissionsExpiresAt sql.NullTime
		var dangerouslySkipPermissionsTimeoutMs sql.NullInt64
		var proxyEnabled sql.NullBool
		var proxyBaseURL, proxyModelOverride, proxyAPIKey sql.NullString
		var additionalDirectories sql.NullString
		var editorState sql.NullString
		var deletedAt sql.NullTime

		err := rows.Scan(
			&session.ID, &session.RunID, &claudeSessionID, &parentSessionID,
			&session.Query, &summary, &title, &model, &modelID, &workingDir, &session.MaxTurns,
			&systemPrompt, &appendSystemPrompt, &customInstructions,
			&permissionPromptTool, &allowedTools, &disallowedTools,
			&session.Status, &session.CreatedAt, &session.LastActivityAt, &completedAt,
			&costUSD, &inputTokens, &outputTokens, &cacheCreationInputTokens, &cacheReadInputTokens, &effectiveContextTokens,
			&durationMS, &numTurns, &resultContent, &errorMessage, &session.AutoAcceptEdits,
			&archived, &reviewed, &session.DangerouslySkipPermissions, &dangerouslySkipPermissionsExpiresAt, &dangerouslySkipPermissionsTimeoutMs,
			&proxyEnabled, &proxyBaseURL, &proxyModelOverride, &proxyAPIKey, &additionalDirectories, &editorState, &deletedAt, &session.Pinned,
			&session.RPIStage, &session.RPIStageSource,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan session: %w", err)
		}

		// Handle nullable fields
		session.ClaudeSessionID = claudeSessionID.String
		session.ParentSessionID = parentSessionID.String
		session.Summary = summary.String
		session.Title = title.String
		session.Model = model.String
		session.ModelID = modelID.String
		session.WorkingDir = workingDir.String
		session.SystemPrompt = systemPrompt.String
		session.AppendSystemPrompt = appendSystemPrompt.String
		session.CustomInstructions = customInstructions.String
		session.PermissionPromptTool = permissionPromptTool.String
		session.AllowedTools = allowedTools.String
		session.DisallowedTools = disallowedTools.String
		session.ResultContent = resultContent.String
		session.ErrorMessage = errorMessage.String
		if completedAt.Valid {
			session.CompletedAt = &completedAt.Time
		}
		if costUSD.Valid {
			session.CostUSD = &costUSD.Float64
		}
		if inputTokens.Valid {
			tokens := int(inputTokens.Int64)
			session.InputTokens = &tokens
		}
		if outputTokens.Valid {
			tokens := int(outputTokens.Int64)
			session.OutputTokens = &tokens
		}
		if cacheCreationInputTokens.Valid {
			tokens := int(cacheCreationInputTokens.Int64)
			session.CacheCreationInputTokens = &tokens
		}
		if cacheReadInputTokens.Valid {
			tokens := int(cacheReadInputTokens.Int64)
			session.CacheReadInputTokens = &tokens
		}
		if effectiveContextTokens.Valid {
			tokens := int(effectiveContextTokens.Int64)
			session.EffectiveContextTokens = &tokens
		}
		if durationMS.Valid {
			duration := int(durationMS.Int64)
			session.DurationMS = &duration
		}
		if numTurns.Valid {
			turns := int(numTurns.Int64)
			session.NumTurns = &turns
		}
		session.ResultContent = resultContent.String
		session.ErrorMessage = errorMessage.String

		// Handle archived field - default to false if NULL
		session.Archived = archived.Valid && archived.Bool
		session.Reviewed = reviewed.Valid && reviewed.Bool

		// Handle dangerously skip permissions expires at
		if dangerouslySkipPermissionsExpiresAt.Valid {
			session.DangerouslySkipPermissionsExpiresAt = &dangerouslySkipPermissionsExpiresAt.Time
		}

		// Handle dangerously skip permissions timeout ms
		if dangerouslySkipPermissionsTimeoutMs.Valid {
			session.DangerouslySkipPermissionsTimeoutMs = &dangerouslySkipPermissionsTimeoutMs.Int64
		}

		// Handle proxy fields
		session.ProxyEnabled = proxyEnabled.Valid && proxyEnabled.Bool
		session.ProxyBaseURL = proxyBaseURL.String
		session.ProxyModelOverride = proxyModelOverride.String
		session.ProxyAPIKey = proxyAPIKey.String

		// Handle additional directories
		session.AdditionalDirectories = additionalDirectories.String

		// Handle editor state
		if editorState.Valid {
			session.EditorState = &editorState.String
		}

		// Handle deleted_at
		if deletedAt.Valid {
			session.DeletedAt = &deletedAt.Time
		}

		sessions = append(sessions, &session)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration: %w", err)
	}

	// Apply the user's requested limit
	if len(sessions) > limit {
		sessions = sessions[:limit]
	}

	return sessions, nil
}

// GetExpiredDangerousPermissionsSessions returns sessions where dangerous permissions have expired
func (s *SQLiteStore) GetExpiredDangerousPermissionsSessions(ctx context.Context) ([]*Session, error) {
	now := time.Now()
	query := `
		SELECT id, run_id, claude_session_id, parent_session_id,
			query, summary, title, model, model_id, working_dir, max_turns, system_prompt, append_system_prompt, custom_instructions,
			permission_prompt_tool, allowed_tools, disallowed_tools,
			status, created_at, last_activity_at, completed_at,
			cost_usd, input_tokens, output_tokens, cache_creation_input_tokens, cache_read_input_tokens, effective_context_tokens,
		duration_ms, num_turns, result_content, error_message, auto_accept_edits, archived, reviewed,
			dangerously_skip_permissions, dangerously_skip_permissions_expires_at, dangerously_skip_permissions_timeout_ms,
			proxy_enabled, proxy_base_url, proxy_model_override, proxy_api_key, additional_directories, editor_state, deleted_at, pinned,
			rpi_stage, rpi_stage_source
		FROM sessions
		WHERE dangerously_skip_permissions = 1
			AND dangerously_skip_permissions_expires_at IS NOT NULL
			AND dangerously_skip_permissions_expires_at < ?
			AND status IN ('running', 'waiting_input', 'starting')
			AND deleted_at IS NULL
		ORDER BY dangerously_skip_permissions_expires_at ASC
	`

	rows, err := s.db.QueryContext(ctx, query, now)
	if err != nil {
		return nil, fmt.Errorf("failed to query expired dangerous skip permissions sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var sessions []*Session
	for rows.Next() {
		var session Session
		var claudeSessionID, parentSessionID, summary, title, model, modelID, workingDir, systemPrompt, appendSystemPrompt, customInstructions sql.NullString
		var permissionPromptTool, allowedTools, disallowedTools sql.NullString
		var completedAt sql.NullTime
		var costUSD sql.NullFloat64
		var inputTokens, outputTokens, cacheCreationInputTokens, cacheReadInputTokens, effectiveContextTokens sql.NullInt64
		var durationMS, numTurns sql.NullInt64
		var resultContent, errorMessage sql.NullString
		var archived sql.NullBool
		var reviewed sql.NullBool
		var dangerouslySkipPermissionsExpiresAt sql.NullTime
		var dangerouslySkipPermissionsTimeoutMs sql.NullInt64
		var proxyEnabled sql.NullBool
		var proxyBaseURL, proxyModelOverride, proxyAPIKey sql.NullString
		var additionalDirectories sql.NullString
		var editorState sql.NullString
		var deletedAt sql.NullTime

		err := rows.Scan(
			&session.ID, &session.RunID, &claudeSessionID, &parentSessionID,
			&session.Query, &summary, &title, &model, &modelID, &workingDir, &session.MaxTurns,
			&systemPrompt, &appendSystemPrompt, &customInstructions,
			&permissionPromptTool, &allowedTools, &disallowedTools,
			&session.Status, &session.CreatedAt, &session.LastActivityAt, &completedAt,
			&costUSD, &inputTokens, &outputTokens, &cacheCreationInputTokens, &cacheReadInputTokens, &effectiveContextTokens,
			&durationMS, &numTurns, &resultContent, &errorMessage, &session.AutoAcceptEdits,
			&archived, &reviewed, &session.DangerouslySkipPermissions, &dangerouslySkipPermissionsExpiresAt, &dangerouslySkipPermissionsTimeoutMs,
			&proxyEnabled, &proxyBaseURL, &proxyModelOverride, &proxyAPIKey, &additionalDirectories, &editorState, &deletedAt, &session.Pinned,
			&session.RPIStage, &session.RPIStageSource,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan session: %w", err)
		}

		// Handle nullable fields
		session.ClaudeSessionID = claudeSessionID.String
		session.ParentSessionID = parentSessionID.String
		session.Summary = summary.String
		session.Title = title.String
		session.Model = model.String
		session.ModelID = modelID.String
		session.WorkingDir = workingDir.String
		session.SystemPrompt = systemPrompt.String
		session.AppendSystemPrompt = appendSystemPrompt.String
		session.CustomInstructions = customInstructions.String
		session.PermissionPromptTool = permissionPromptTool.String
		session.AllowedTools = allowedTools.String
		session.DisallowedTools = disallowedTools.String
		session.ResultContent = resultContent.String
		session.ErrorMessage = errorMessage.String
		if completedAt.Valid {
			session.CompletedAt = &completedAt.Time
		}
		if costUSD.Valid {
			session.CostUSD = &costUSD.Float64
		}
		if inputTokens.Valid {
			tokens := int(inputTokens.Int64)
			session.InputTokens = &tokens
		}
		if outputTokens.Valid {
			tokens := int(outputTokens.Int64)
			session.OutputTokens = &tokens
		}
		if cacheCreationInputTokens.Valid {
			tokens := int(cacheCreationInputTokens.Int64)
			session.CacheCreationInputTokens = &tokens
		}
		if cacheReadInputTokens.Valid {
			tokens := int(cacheReadInputTokens.Int64)
			session.CacheReadInputTokens = &tokens
		}
		if effectiveContextTokens.Valid {
			tokens := int(effectiveContextTokens.Int64)
			session.EffectiveContextTokens = &tokens
		}
		if durationMS.Valid {
			duration := int(durationMS.Int64)
			session.DurationMS = &duration
		}
		if numTurns.Valid {
			turns := int(numTurns.Int64)
			session.NumTurns = &turns
		}
		session.ResultContent = resultContent.String
		session.ErrorMessage = errorMessage.String

		// Handle archived field - default to false if NULL
		session.Archived = archived.Valid && archived.Bool
		session.Reviewed = reviewed.Valid && reviewed.Bool

		// Handle dangerously skip permissions expires at
		if dangerouslySkipPermissionsExpiresAt.Valid {
			session.DangerouslySkipPermissionsExpiresAt = &dangerouslySkipPermissionsExpiresAt.Time
		}

		// Handle dangerously skip permissions timeout ms
		if dangerouslySkipPermissionsTimeoutMs.Valid {
			session.DangerouslySkipPermissionsTimeoutMs = &dangerouslySkipPermissionsTimeoutMs.Int64
		}

		// Handle proxy fields
		session.ProxyEnabled = proxyEnabled.Valid && proxyEnabled.Bool
		session.ProxyBaseURL = proxyBaseURL.String
		session.ProxyModelOverride = proxyModelOverride.String
		session.ProxyAPIKey = proxyAPIKey.String

		// Handle additional directories
		session.AdditionalDirectories = additionalDirectories.String

		// Handle editor state
		if editorState.Valid {
			session.EditorState = &editorState.String
		}

		// Handle deleted_at
		if deletedAt.Valid {
			session.DeletedAt = &deletedAt.Time
		}

		sessions = append(sessions, &session)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}

	return sessions, nil
}

// GetRecentWorkingDirs retrieves recently used working directories
func (s *SQLiteStore) GetRecentWorkingDirs(ctx context.Context, limit int) ([]RecentPath, error) {
	if limit <= 0 {
		limit = 20 // Default to 20 recent paths
	}

	query := `
		SELECT
			working_dir as path,
			datetime(MAX(last_activity_at)) as last_used,
			COUNT(*) as usage_count
		FROM sessions
		WHERE working_dir IS NOT NULL
			AND working_dir != ''
			AND working_dir != '.'
		GROUP BY working_dir
		ORDER BY MAX(last_activity_at) DESC
		LIMIT ?
	`

	rows, err := s.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("query recent paths: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var paths []RecentPath
	for rows.Next() {
		var p RecentPath
		var lastUsedStr string
		if err := rows.Scan(&p.Path, &lastUsedStr, &p.UsageCount); err != nil {
			return nil, fmt.Errorf("scan recent path: %w", err)
		}
		// Parse the datetime string from SQLite
		if t, err := time.Parse("2006-01-02 15:04:05", lastUsedStr); err == nil {
			p.LastUsed = t
		}
		paths = append(paths, p)
	}

	return paths, rows.Err()
}

// GetUserSettings retrieves the user settings from the database
func (s *SQLiteStore) GetUserSettings(ctx context.Context) (*UserSettings, error) {
	var settings UserSettings
	err := s.db.QueryRowContext(ctx, `
		SELECT advanced_providers, opt_in_telemetry, created_at, updated_at
		FROM user_settings WHERE id = 1
	`).Scan(&settings.AdvancedProviders, &settings.OptInTelemetry, &settings.CreatedAt, &settings.UpdatedAt)

	if err == sql.ErrNoRows {
		// Return defaults if not found (for backwards compatibility)
		return &UserSettings{
			AdvancedProviders: false,
			CreatedAt:         time.Now(),
			UpdatedAt:         time.Now(),
		}, nil
	}
	return &settings, err
}

// UpdateUserSettings updates the user settings in the database
func (s *SQLiteStore) UpdateUserSettings(ctx context.Context, settings UserSettings) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE user_settings
		SET advanced_providers = ?, opt_in_telemetry = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = 1
	`, settings.AdvancedProviders, settings.OptInTelemetry)
	return err
}

// AddConversationEvent adds a new conversation event
func (s *SQLiteStore) AddConversationEvent(ctx context.Context, event *ConversationEvent) error {
	// Use a transaction to avoid race conditions with sequence numbers
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Get next sequence number for this claude session within the transaction
	var maxSeq sql.NullInt64
	err = tx.QueryRowContext(ctx,
		"SELECT MAX(sequence) FROM conversation_events WHERE claude_session_id = ?",
		event.ClaudeSessionID,
	).Scan(&maxSeq)
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("failed to get max sequence: %w", err)
	}

	event.Sequence = int(maxSeq.Int64) + 1

	query := `
		INSERT INTO conversation_events (
			session_id, claude_session_id, sequence, event_type,
			role, content,
			tool_id, tool_name, tool_input_json, parent_tool_use_id,
			tool_result_for_id, tool_result_content,
			is_completed, approval_status, approval_id
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	result, err := tx.ExecContext(ctx, query,
		event.SessionID, event.ClaudeSessionID, event.Sequence, event.EventType,
		event.Role, event.Content,
		event.ToolID, event.ToolName, event.ToolInputJSON, event.ParentToolUseID,
		event.ToolResultForID, event.ToolResultContent,
		event.IsCompleted, event.ApprovalStatus, event.ApprovalID,
	)
	if err != nil {
		return fmt.Errorf("failed to add conversation event: %w", err)
	}

	id, err := result.LastInsertId()
	if err == nil {
		event.ID = id
	}

	return tx.Commit()
}

// GetConversation retrieves all events for a Claude session
func (s *SQLiteStore) GetConversation(ctx context.Context, claudeSessionID string) ([]*ConversationEvent, error) {
	query := `
		SELECT id, session_id, claude_session_id, sequence, event_type, created_at,
			role, content,
			tool_id, tool_name, tool_input_json, parent_tool_use_id,
			tool_result_for_id, tool_result_content,
			is_completed, approval_status, approval_id
		FROM conversation_events
		WHERE claude_session_id = ?
		ORDER BY sequence
	`

	rows, err := s.db.QueryContext(ctx, query, claudeSessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get conversation: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var events []*ConversationEvent
	for rows.Next() {
		event := &ConversationEvent{}
		err := rows.Scan(
			&event.ID, &event.SessionID, &event.ClaudeSessionID,
			&event.Sequence, &event.EventType, &event.CreatedAt,
			&event.Role, &event.Content,
			&event.ToolID, &event.ToolName, &event.ToolInputJSON, &event.ParentToolUseID,
			&event.ToolResultForID, &event.ToolResultContent,
			&event.IsCompleted, &event.ApprovalStatus, &event.ApprovalID,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan event: %w", err)
		}
		events = append(events, event)
	}

	return events, nil
}

// GetSessionConversation retrieves all events for a session including parent history
func (s *SQLiteStore) GetSessionConversation(ctx context.Context, sessionID string) ([]*ConversationEvent, error) {
	// Walk up the parent chain to get all related claude session IDs
	claudeSessionIDs := []string{}
	currentID := sessionID
	isFirstSession := true

	for currentID != "" {
		var claudeSessionID sql.NullString
		var parentID sql.NullString

		err := s.db.QueryRowContext(ctx,
			"SELECT claude_session_id, parent_session_id FROM sessions WHERE id = ?",
			currentID,
		).Scan(&claudeSessionID, &parentID)
		if err != nil {
			if err == sql.ErrNoRows {
				// If the requested session doesn't exist, return error
				if isFirstSession {
					return nil, fmt.Errorf("session not found: %s", sessionID)
				}
				// Otherwise, parent not found, just stop walking
				break
			}
			return nil, fmt.Errorf("failed to get session: %w", err)
		}
		isFirstSession = false

		// Add claude session ID if present (in reverse order for chronological events)
		if claudeSessionID.Valid && claudeSessionID.String != "" {
			claudeSessionIDs = append([]string{claudeSessionID.String}, claudeSessionIDs...)
		}

		// Move to parent
		if parentID.Valid {
			currentID = parentID.String
		} else {
			currentID = ""
		}
	}

	if len(claudeSessionIDs) == 0 {
		// No claude sessions yet, return empty
		return []*ConversationEvent{}, nil
	}

	// Get all events for all claude session IDs in chronological order
	placeholders := make([]string, len(claudeSessionIDs))
	args := make([]interface{}, len(claudeSessionIDs))
	for i, id := range claudeSessionIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	// Build query that orders by the position in the claude session ID list first
	// This ensures parent events come before child events
	orderCases := make([]string, len(claudeSessionIDs))
	for i := range claudeSessionIDs {
		orderCases[i] = fmt.Sprintf("WHEN claude_session_id = ? THEN %d", i)
		args = append(args, claudeSessionIDs[i])
	}

	query := fmt.Sprintf(`
		SELECT id, session_id, claude_session_id, sequence, event_type, created_at,
			role, content,
			tool_id, tool_name, tool_input_json, parent_tool_use_id,
			tool_result_for_id, tool_result_content,
			is_completed, approval_status, approval_id
		FROM conversation_events
		WHERE claude_session_id IN (%s)
		ORDER BY
			CASE %s END,
			sequence
	`, strings.Join(placeholders, ","), strings.Join(orderCases, " "))

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get conversation: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var events []*ConversationEvent
	for rows.Next() {
		event := &ConversationEvent{}
		err := rows.Scan(
			&event.ID, &event.SessionID, &event.ClaudeSessionID,
			&event.Sequence, &event.EventType, &event.CreatedAt,
			&event.Role, &event.Content,
			&event.ToolID, &event.ToolName, &event.ToolInputJSON, &event.ParentToolUseID,
			&event.ToolResultForID, &event.ToolResultContent,
			&event.IsCompleted, &event.ApprovalStatus, &event.ApprovalID,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan event: %w", err)
		}
		events = append(events, event)
	}

	return events, nil
}

// GetPendingToolCall finds the most recent uncompleted tool call for a given session and tool name
func (s *SQLiteStore) GetPendingToolCall(ctx context.Context, sessionID string, toolName string) (*ConversationEvent, error) {
	// Find the most recent uncompleted tool call by sequence number (temporal proximity)
	query := `
		SELECT id, session_id, claude_session_id, sequence, event_type, created_at,
			role, content,
			tool_id, tool_name, tool_input_json,
			tool_result_for_id, tool_result_content,
			is_completed, approval_status, approval_id
		FROM conversation_events
		WHERE tool_name = ?
		  AND session_id = ?
		  AND event_type = 'tool_call'
		  AND is_completed = FALSE
		ORDER BY sequence DESC  -- Most recent first
		LIMIT 1
	`

	event := &ConversationEvent{}
	err := s.db.QueryRowContext(ctx, query, toolName, sessionID).Scan(
		&event.ID, &event.SessionID, &event.ClaudeSessionID,
		&event.Sequence, &event.EventType, &event.CreatedAt,
		&event.Role, &event.Content,
		&event.ToolID, &event.ToolName, &event.ToolInputJSON,
		&event.ToolResultForID, &event.ToolResultContent,
		&event.IsCompleted, &event.ApprovalStatus, &event.ApprovalID,
	)
	if err == sql.ErrNoRows {
		return nil, nil // No pending tool call found
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get pending tool call: %w", err)
	}

	return event, nil
}

// GetUncorrelatedPendingToolCall finds the most recent uncompleted tool call without approval correlation
func (s *SQLiteStore) GetUncorrelatedPendingToolCall(ctx context.Context, sessionID string, toolName string) (*ConversationEvent, error) {
	// Find the most recent uncompleted tool call by sequence number without approval
	query := `
		SELECT id, session_id, claude_session_id, sequence, event_type, created_at,
			role, content,
			tool_id, tool_name, tool_input_json,
			tool_result_for_id, tool_result_content,
			is_completed, approval_status, approval_id
		FROM conversation_events
		WHERE tool_name = ?
		  AND session_id = ?
		  AND event_type = 'tool_call'
		  AND is_completed = FALSE
		  AND (approval_status IS NULL OR approval_status = '')
		ORDER BY sequence DESC  -- Most recent first
		LIMIT 1
	`

	event := &ConversationEvent{}
	err := s.db.QueryRowContext(ctx, query, toolName, sessionID).Scan(
		&event.ID, &event.SessionID, &event.ClaudeSessionID,
		&event.Sequence, &event.EventType, &event.CreatedAt,
		&event.Role, &event.Content,
		&event.ToolID, &event.ToolName, &event.ToolInputJSON,
		&event.ToolResultForID, &event.ToolResultContent,
		&event.IsCompleted, &event.ApprovalStatus, &event.ApprovalID,
	)
	if err == sql.ErrNoRows {
		return nil, nil // No pending tool call found
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get uncorrelated pending tool call: %w", err)
	}

	return event, nil
}

// GetPendingToolCalls finds all uncompleted tool calls for a given session
func (s *SQLiteStore) GetPendingToolCalls(ctx context.Context, sessionID string) ([]*ConversationEvent, error) {
	query := `
		SELECT id, session_id, claude_session_id, sequence, event_type, created_at,
			role, content,
			tool_id, tool_name, tool_input_json,
			tool_result_for_id, tool_result_content,
			is_completed, approval_status, approval_id
		FROM conversation_events
		WHERE session_id = ?
		  AND event_type = 'tool_call'
		  AND is_completed = FALSE
		ORDER BY sequence DESC
	`

	rows, err := s.db.QueryContext(ctx, query, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get pending tool calls: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var events []*ConversationEvent
	for rows.Next() {
		event := &ConversationEvent{}
		err := rows.Scan(
			&event.ID, &event.SessionID, &event.ClaudeSessionID,
			&event.Sequence, &event.EventType, &event.CreatedAt,
			&event.Role, &event.Content,
			&event.ToolID, &event.ToolName, &event.ToolInputJSON,
			&event.ToolResultForID, &event.ToolResultContent,
			&event.IsCompleted, &event.ApprovalStatus, &event.ApprovalID,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan event: %w", err)
		}
		events = append(events, event)
	}

	return events, nil
}

// GetToolCallByID retrieves a specific tool call by its ID
func (s *SQLiteStore) GetToolCallByID(ctx context.Context, toolID string) (*ConversationEvent, error) {
	query := `
		SELECT id, session_id, claude_session_id, sequence, event_type, created_at,
			role, content,
			tool_id, tool_name, tool_input_json, parent_tool_use_id,
			tool_result_for_id, tool_result_content,
			is_completed, approval_status, approval_id
		FROM conversation_events
		WHERE tool_id = ?
		  AND event_type = 'tool_call'
		LIMIT 1
	`

	event := &ConversationEvent{}
	err := s.db.QueryRowContext(ctx, query, toolID).Scan(
		&event.ID, &event.SessionID, &event.ClaudeSessionID,
		&event.Sequence, &event.EventType, &event.CreatedAt,
		&event.Role, &event.Content,
		&event.ToolID, &event.ToolName, &event.ToolInputJSON, &event.ParentToolUseID,
		&event.ToolResultForID, &event.ToolResultContent,
		&event.IsCompleted, &event.ApprovalStatus, &event.ApprovalID,
	)
	if err == sql.ErrNoRows {
		return nil, nil // Tool call not found
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get tool call by ID: %w", err)
	}

	return event, nil
}

// MarkToolCallCompleted marks a tool call as completed when its result is received
func (s *SQLiteStore) MarkToolCallCompleted(ctx context.Context, toolID string, sessionID string) error {
	query := `
		UPDATE conversation_events
		SET is_completed = TRUE
		WHERE tool_id = ?
		  AND session_id = ?
		  AND event_type = 'tool_call'
	`

	result, err := s.db.ExecContext(ctx, query, toolID, sessionID)
	if err != nil {
		return fmt.Errorf("failed to mark tool call completed: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		slog.Debug("no matching tool call found to mark completed",
			"tool_id", toolID,
			"session_id", sessionID)
	}

	return nil
}

// CorrelateApproval correlates an approval with a tool call
func (s *SQLiteStore) CorrelateApproval(ctx context.Context, sessionID string, toolName string, approvalID string) error {
	// Find the pending tool call
	toolCall, err := s.GetPendingToolCall(ctx, sessionID, toolName)
	if err != nil {
		return fmt.Errorf("failed to find pending tool call: %w", err)
	}
	if toolCall == nil {
		slog.Debug("no matching tool call found for approval",
			"session_id", sessionID,
			"tool_name", toolName,
			"approval_id", approvalID)
		return nil // Not an error - approval might be for a different session
	}

	// Ensure it doesn't already have an approval
	if toolCall.ApprovalStatus != "" {
		slog.Warn("tool call already has approval status",
			"tool_id", toolCall.ToolID,
			"existing_status", toolCall.ApprovalStatus,
			"approval_id", approvalID)
		return nil
	}

	slog.Debug("found tool call to correlate",
		"event_id", toolCall.ID,
		"tool_id", toolCall.ToolID,
		"session_id", sessionID,
		"tool_name", toolName,
		"approval_id", approvalID)

	// Update the found event
	updateQuery := `
		UPDATE conversation_events
		SET approval_status = 'pending', approval_id = ?
		WHERE id = ?
	`

	result, err := s.db.ExecContext(ctx, updateQuery, approvalID, toolCall.ID)
	if err != nil {
		return fmt.Errorf("failed to correlate approval: %w", err)
	}

	rows, _ := result.RowsAffected()
	slog.Info("updated tool call with approval",
		"event_id", toolCall.ID,
		"rows_affected", rows)

	return nil
}

// LinkConversationEventToApprovalUsingToolID correlates an approval with a specific tool call by tool_id
func (s *SQLiteStore) LinkConversationEventToApprovalUsingToolID(ctx context.Context, sessionID string, toolID string, approvalID string) error {
	// Update the tool call directly by tool_id
	updateQuery := `
		UPDATE conversation_events
		SET approval_status = 'pending', approval_id = ?
		WHERE session_id = ?
		  AND tool_id = ?
		  AND event_type = 'tool_call'
		  AND is_completed = FALSE
		  AND (approval_status IS NULL OR approval_status = '')
	`

	result, err := s.db.ExecContext(ctx, updateQuery, approvalID, sessionID, toolID)
	if err != nil {
		return fmt.Errorf("failed to correlate approval by tool_id: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		slog.Debug("no matching tool call found for approval by tool_id",
			"session_id", sessionID,
			"tool_id", toolID,
			"approval_id", approvalID)
		return nil // Not an error
	}

	slog.Info("correlated approval with tool call by tool_id",
		"tool_id", toolID,
		"session_id", sessionID,
		"approval_id", approvalID,
		"rows_affected", rows)

	return nil
}

// UpdateApprovalStatus updates the status of an approval
func (s *SQLiteStore) UpdateApprovalStatus(ctx context.Context, approvalID string, status string) error {
	// Special handling for resolved status - don't overwrite approved/denied
	if status == ApprovalStatusResolved {
		query := `
			UPDATE conversation_events
			SET approval_status = ?
			WHERE approval_id = ? AND approval_status = ?
		`
		_, err := s.db.ExecContext(ctx, query, status, approvalID, ApprovalStatusPending)
		if err != nil {
			return fmt.Errorf("failed to update approval status: %w", err)
		}
		return nil
	}

	// For approved/denied, always update
	query := `
		UPDATE conversation_events
		SET approval_status = ?
		WHERE approval_id = ?
	`

	_, err := s.db.ExecContext(ctx, query, status, approvalID)
	if err != nil {
		return fmt.Errorf("failed to update approval status: %w", err)
	}
	return nil
}

// StoreMCPServers stores MCP server configurations
func (s *SQLiteStore) StoreMCPServers(ctx context.Context, sessionID string, servers []MCPServer) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	query := `
		INSERT INTO mcp_servers (session_id, name, command, args_json, env_json)
		VALUES (?, ?, ?, ?, ?)
	`

	for _, server := range servers {
		_, err := tx.ExecContext(ctx, query,
			sessionID, server.Name, server.Command, server.ArgsJSON, server.EnvJSON)
		if err != nil {
			return fmt.Errorf("failed to insert MCP server: %w", err)
		}
	}

	return tx.Commit()
}

// GetMCPServers retrieves MCP servers for a session
func (s *SQLiteStore) GetMCPServers(ctx context.Context, sessionID string) ([]MCPServer, error) {
	query := `
		SELECT id, session_id, name, command, args_json, env_json
		FROM mcp_servers
		WHERE session_id = ?
		ORDER BY id
	`

	rows, err := s.db.QueryContext(ctx, query, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get MCP servers: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var servers []MCPServer
	for rows.Next() {
		var server MCPServer
		err := rows.Scan(
			&server.ID, &server.SessionID, &server.Name,
			&server.Command, &server.ArgsJSON, &server.EnvJSON,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan MCP server: %w", err)
		}
		servers = append(servers, server)
	}

	return servers, nil
}

// StoreRawEvent stores a raw event for debugging
func (s *SQLiteStore) StoreRawEvent(ctx context.Context, sessionID string, eventJSON string) error {
	query := `
		INSERT INTO raw_events (session_id, event_json)
		VALUES (?, ?)
	`

	_, err := s.db.ExecContext(ctx, query, sessionID, eventJSON)
	if err != nil {
		return fmt.Errorf("failed to store raw event: %w", err)
	}
	return nil
}

// CreateApproval creates a new approval
func (s *SQLiteStore) CreateApproval(ctx context.Context, approval *Approval) error {
	// Validate status
	if !approval.Status.IsValid() {
		return fmt.Errorf("invalid approval status: %s", approval.Status)
	}

	query := `
		INSERT INTO approvals (
			id, run_id, session_id, tool_use_id, status, created_at,
			tool_name, tool_input, comment
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	_, err := s.db.ExecContext(ctx, query,
		approval.ID, approval.RunID, approval.SessionID, approval.ToolUseID, approval.Status.String(), approval.CreatedAt,
		approval.ToolName, string(approval.ToolInput), approval.Comment,
	)
	if err != nil {
		return fmt.Errorf("failed to create approval: %w", err)
	}
	return nil
}

// GetApproval retrieves an approval by ID
func (s *SQLiteStore) GetApproval(ctx context.Context, id string) (*Approval, error) {
	query := `
		SELECT id, run_id, session_id, tool_use_id, status, created_at, responded_at,
			tool_name, tool_input, comment
		FROM approvals WHERE id = ?
	`

	var approval Approval
	var toolUseID sql.NullString
	var respondedAt sql.NullTime
	var comment sql.NullString
	var statusStr string
	var toolInputStr string

	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&approval.ID, &approval.RunID, &approval.SessionID, &toolUseID, &statusStr,
		&approval.CreatedAt, &respondedAt,
		&approval.ToolName, &toolInputStr, &comment,
	)
	if err == sql.ErrNoRows {
		return nil, &NotFoundError{Type: "approval", ID: id}
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get approval: %w", err)
	}

	// Convert status string to ApprovalStatus
	approval.Status = ApprovalStatus(statusStr)
	if !approval.Status.IsValid() {
		return nil, fmt.Errorf("invalid approval status in database: %s", statusStr)
	}

	// Handle nullable fields
	if toolUseID.Valid {
		approval.ToolUseID = &toolUseID.String
	}
	if respondedAt.Valid {
		approval.RespondedAt = &respondedAt.Time
	}
	approval.Comment = comment.String
	approval.ToolInput = json.RawMessage(toolInputStr)

	return &approval, nil
}

// GetPendingApprovals retrieves all pending approvals for a session
func (s *SQLiteStore) GetPendingApprovals(ctx context.Context, sessionID string) ([]*Approval, error) {
	query := `
		SELECT id, run_id, session_id, tool_use_id, status, created_at, responded_at,
			tool_name, tool_input, comment
		FROM approvals
		WHERE session_id = ? AND status = ?
		ORDER BY created_at ASC
	`

	rows, err := s.db.QueryContext(ctx, query, sessionID, ApprovalStatusLocalPending.String())
	if err != nil {
		return nil, fmt.Errorf("failed to get pending approvals: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var approvals []*Approval
	for rows.Next() {
		var approval Approval
		var toolUseID sql.NullString
		var respondedAt sql.NullTime
		var comment sql.NullString
		var statusStr string
		var toolInputStr string

		err := rows.Scan(
			&approval.ID, &approval.RunID, &approval.SessionID, &toolUseID, &statusStr,
			&approval.CreatedAt, &respondedAt,
			&approval.ToolName, &toolInputStr, &comment,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan approval: %w", err)
		}

		// Convert status string to ApprovalStatus
		approval.Status = ApprovalStatus(statusStr)
		if !approval.Status.IsValid() {
			return nil, fmt.Errorf("invalid approval status in database: %s", statusStr)
		}

		// Handle nullable fields
		if toolUseID.Valid {
			approval.ToolUseID = &toolUseID.String
		}
		if respondedAt.Valid {
			approval.RespondedAt = &respondedAt.Time
		}
		approval.Comment = comment.String
		approval.ToolInput = json.RawMessage(toolInputStr)

		approvals = append(approvals, &approval)
	}

	return approvals, nil
}

// UpdateApprovalResponse updates the status and comment of an approval
func (s *SQLiteStore) UpdateApprovalResponse(ctx context.Context, id string, status ApprovalStatus, comment string) error {
	// Validate status
	if !status.IsValid() {
		return fmt.Errorf("invalid approval status: %s", status)
	}

	// Check current status first
	approval, err := s.GetApproval(ctx, id)
	if err != nil {
		return err // This already returns proper error types
	}

	// Check if already decided
	if approval.Status != ApprovalStatusLocalPending {
		return &AlreadyDecidedError{ID: id, Status: approval.Status.String()}
	}

	query := `
		UPDATE approvals
		SET status = ?, comment = ?, responded_at = CURRENT_TIMESTAMP
		WHERE id = ? AND status = ?
	`

	result, err := s.db.ExecContext(ctx, query, status.String(), comment, id, ApprovalStatusLocalPending.String())
	if err != nil {
		return fmt.Errorf("failed to update approval response: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		// This shouldn't happen since we checked above, but just in case
		return &NotFoundError{Type: "approval", ID: id}
	}

	return nil
}

// StoreApprovalImages stores image paths for an approval decision
func (s *SQLiteStore) StoreApprovalImages(ctx context.Context, approvalID string, imagePaths []string) error {
	if len(imagePaths) == 0 {
		return nil // Nothing to store
	}

	// Store as JSON array in the approvals table
	imagePathsJSON, err := json.Marshal(imagePaths)
	if err != nil {
		return fmt.Errorf("failed to marshal image paths: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		UPDATE approvals SET image_paths = ? WHERE id = ?
	`, string(imagePathsJSON), approvalID)
	if err != nil {
		return fmt.Errorf("failed to store image paths: %w", err)
	}

	// Also insert into approval_images table for detailed tracking
	for _, path := range imagePaths {
		// Try to get file info for size and mime type
		var sizeBytes int64 = 0
		mimeType := "image/unknown"

		// Determine mime type from extension
		ext := strings.ToLower(filepath.Ext(path))
		switch ext {
		case ".png":
			mimeType = "image/png"
		case ".jpg", ".jpeg":
			mimeType = "image/jpeg"
		case ".gif":
			mimeType = "image/gif"
		case ".webp":
			mimeType = "image/webp"
		}

		// Try to get file size (best effort)
		if info, err := os.Stat(path); err == nil {
			sizeBytes = info.Size()
		}

		_, err = s.db.ExecContext(ctx, `
			INSERT INTO approval_images (approval_id, file_path, mime_type, size_bytes)
			VALUES (?, ?, ?, ?)
		`, approvalID, path, mimeType, sizeBytes)
		if err != nil {
			// Log but don't fail - the JSON storage is the primary record
			slog.Warn("Failed to insert approval image record",
				"error", err,
				"approval_id", approvalID,
				"file_path", path)
		}
	}

	return nil
}

// Helper function to convert MCP config to store format
func MCPServersFromConfig(sessionID string, config map[string]claudecode.MCPServer) ([]MCPServer, error) {
	// First, collect all server names and sort them for deterministic ordering
	names := make([]string, 0, len(config))
	for name := range config {
		names = append(names, name)
	}
	// Sort names to ensure consistent ordering
	sort.Strings(names)

	servers := make([]MCPServer, 0, len(config))
	for _, name := range names {
		server := config[name]

		// For HTTP servers, store the configuration differently
		// We'll use Command field to store the type, ArgsJSON for URL, and EnvJSON for headers
		var command string
		var argsJSON string
		var envJSON string

		if server.Type == "http" {
			// HTTP server
			command = "http"                             // Use "http" as the command to indicate HTTP type
			argsJSON = fmt.Sprintf(`["%s"]`, server.URL) // Store URL as single-element array

			// Store headers in EnvJSON
			headersData, err := json.Marshal(server.Headers)
			if err != nil {
				return nil, fmt.Errorf("failed to marshal headers: %w", err)
			}
			envJSON = string(headersData)
		} else {
			// Traditional stdio server
			command = server.Command

			argsData, err := json.Marshal(server.Args)
			if err != nil {
				return nil, fmt.Errorf("failed to marshal args: %w", err)
			}
			argsJSON = string(argsData)

			envData, err := json.Marshal(server.Env)
			if err != nil {
				return nil, fmt.Errorf("failed to marshal env: %w", err)
			}
			envJSON = string(envData)
		}

		servers = append(servers, MCPServer{
			SessionID: sessionID,
			Name:      name,
			Command:   command,
			ArgsJSON:  argsJSON,
			EnvJSON:   envJSON,
		})
	}
	return servers, nil
}

// CreateFileSnapshot stores a new file snapshot
func (s *SQLiteStore) CreateFileSnapshot(ctx context.Context, snapshot *FileSnapshot) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO file_snapshots (
			tool_id, session_id, file_path, content
		) VALUES (?, ?, ?, ?)
	`, snapshot.ToolID, snapshot.SessionID, snapshot.FilePath, snapshot.Content)
	return err
}

// GetFileSnapshots retrieves all snapshots for a session
func (s *SQLiteStore) GetFileSnapshots(ctx context.Context, sessionID string) ([]FileSnapshot, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, tool_id, session_id, file_path, content, created_at
		FROM file_snapshots
		WHERE session_id = ?
		ORDER BY created_at DESC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var snapshots []FileSnapshot
	for rows.Next() {
		var s FileSnapshot
		if err := rows.Scan(&s.ID, &s.ToolID, &s.SessionID, &s.FilePath,
			&s.Content, &s.CreatedAt); err != nil {
			return nil, err
		}
		snapshots = append(snapshots, s)
	}
	return snapshots, rows.Err()
}

// GetSessionCount returns the total number of sessions
func (s *SQLiteStore) GetSessionCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sessions").Scan(&count)
	return count, err
}

// GetApprovalCount returns the total number of approvals
func (s *SQLiteStore) GetApprovalCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM approvals").Scan(&count)
	return count, err
}

// GetEventCount returns the total number of conversation events
func (s *SQLiteStore) GetEventCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM conversation_events").Scan(&count)
	return count, err
}

// SearchSessionsFTS searches sessions using FTS5 full-text search
func (s *SQLiteStore) SearchSessionsFTS(ctx context.Context, query string, limit int) ([]*SearchResult, error) {
	// Sanitize query to prevent FTS5 syntax errors
	query = strings.TrimSpace(query)
	if query == "" {
		return []*SearchResult{}, nil
	}
	
	// Escape double quotes and wrap in quotes for phrase search
	query = strings.ReplaceAll(query, `"`, `""`)
	query = fmt.Sprintf(`"%s"`, query)
	
	// Set default and max limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	
	// FTS5 query with BM25 ranking and column weights
	// Weights: session_name=10.0, session_summary=5.0, tag_names=3.0, conversation_content=1.0
	sqlQuery := `
		SELECT 
			s.id, s.run_id, s.claude_session_id, s.parent_session_id,
			s.query, s.summary, s.title, s.model, s.model_id, s.working_dir, s.max_turns, 
			s.system_prompt, s.append_system_prompt, s.custom_instructions,
			s.permission_prompt_tool, s.allowed_tools, s.disallowed_tools,
			s.status, s.created_at, s.last_activity_at, s.completed_at,
			s.cost_usd, s.input_tokens, s.output_tokens, s.cache_creation_input_tokens, 
			s.cache_read_input_tokens, s.effective_context_tokens,
			s.duration_ms, s.num_turns, s.result_content, s.error_message, 
			s.auto_accept_edits, s.archived, s.reviewed,
			s.dangerously_skip_permissions, s.dangerously_skip_permissions_expires_at, s.dangerously_skip_permissions_timeout_ms,
			s.proxy_enabled, s.proxy_base_url, s.proxy_model_override, s.proxy_api_key, 
			s.additional_directories, s.editor_state, s.deleted_at, s.pinned,
			s.rpi_stage, s.rpi_stage_source,
			snippet(sessions_fts, -1, '<mark>', '</mark>', '...', 20) as snippet,
			bm25(sessions_fts, 10.0, 5.0, 1.0, 3.0) as rank
		FROM sessions_fts
		JOIN sessions s ON sessions_fts.session_id = s.id
		WHERE sessions_fts MATCH ?
			AND s.deleted_at IS NULL
		ORDER BY rank ASC
		LIMIT ?
	`
	
	rows, err := s.db.QueryContext(ctx, sqlQuery, query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to search sessions: %w", err)
	}
	defer rows.Close()
	
	var results []*SearchResult
	for rows.Next() {
		var session Session
		var claudeSessionID, parentSessionID, summary, title, model, modelID, workingDir, systemPrompt, appendSystemPrompt, customInstructions sql.NullString
		var permissionPromptTool, allowedTools, disallowedTools sql.NullString
		var completedAt sql.NullTime
		var costUSD sql.NullFloat64
		var inputTokens, outputTokens, cacheCreationInputTokens, cacheReadInputTokens, effectiveContextTokens sql.NullInt64
		var durationMS, numTurns sql.NullInt64
		var resultContent, errorMessage sql.NullString
		var archived sql.NullBool
		var reviewed sql.NullBool
		var dangerouslySkipPermissionsExpiresAt sql.NullTime
		var dangerouslySkipPermissionsTimeoutMs sql.NullInt64
		var proxyEnabled sql.NullBool
		var proxyBaseURL, proxyModelOverride, proxyAPIKey sql.NullString
		var additionalDirectories sql.NullString
		var editorState sql.NullString
		var deletedAt sql.NullTime
		var snippet string
		var rank float64
		
		err := rows.Scan(
			&session.ID, &session.RunID, &claudeSessionID, &parentSessionID,
			&session.Query, &summary, &title, &model, &modelID, &workingDir, &session.MaxTurns,
			&systemPrompt, &appendSystemPrompt, &customInstructions,
			&permissionPromptTool, &allowedTools, &disallowedTools,
			&session.Status, &session.CreatedAt, &session.LastActivityAt, &completedAt,
			&costUSD, &inputTokens, &outputTokens, &cacheCreationInputTokens, &cacheReadInputTokens, &effectiveContextTokens,
			&durationMS, &numTurns, &resultContent, &errorMessage, &session.AutoAcceptEdits,
			&archived, &reviewed, &session.DangerouslySkipPermissions, &dangerouslySkipPermissionsExpiresAt, &dangerouslySkipPermissionsTimeoutMs,
			&proxyEnabled, &proxyBaseURL, &proxyModelOverride, &proxyAPIKey, &additionalDirectories, &editorState, &deletedAt, &session.Pinned,
			&session.RPIStage, &session.RPIStageSource,
			&snippet, &rank,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan search result: %w", err)
		}
		
		// Handle nullable fields
		session.ClaudeSessionID = claudeSessionID.String
		session.ParentSessionID = parentSessionID.String
		session.Summary = summary.String
		session.Title = title.String
		session.Model = model.String
		session.ModelID = modelID.String
		session.WorkingDir = workingDir.String
		session.SystemPrompt = systemPrompt.String
		session.AppendSystemPrompt = appendSystemPrompt.String
		session.CustomInstructions = customInstructions.String
		session.PermissionPromptTool = permissionPromptTool.String
		session.AllowedTools = allowedTools.String
		session.DisallowedTools = disallowedTools.String
		session.ResultContent = resultContent.String
		session.ErrorMessage = errorMessage.String
		if completedAt.Valid {
			session.CompletedAt = &completedAt.Time
		}
		if costUSD.Valid {
			session.CostUSD = &costUSD.Float64
		}
		if inputTokens.Valid {
			tokens := int(inputTokens.Int64)
			session.InputTokens = &tokens
		}
		if outputTokens.Valid {
			tokens := int(outputTokens.Int64)
			session.OutputTokens = &tokens
		}
		if cacheCreationInputTokens.Valid {
			tokens := int(cacheCreationInputTokens.Int64)
			session.CacheCreationInputTokens = &tokens
		}
		if cacheReadInputTokens.Valid {
			tokens := int(cacheReadInputTokens.Int64)
			session.CacheReadInputTokens = &tokens
		}
		if effectiveContextTokens.Valid {
			tokens := int(effectiveContextTokens.Int64)
			session.EffectiveContextTokens = &tokens
		}
		if durationMS.Valid {
			ms := int(durationMS.Int64)
			session.DurationMS = &ms
		}
		if numTurns.Valid {
			turns := int(numTurns.Int64)
			session.NumTurns = &turns
		}
		if archived.Valid {
			session.Archived = archived.Bool
		}
		if reviewed.Valid {
			session.Reviewed = reviewed.Bool
		}
		if dangerouslySkipPermissionsExpiresAt.Valid {
			session.DangerouslySkipPermissionsExpiresAt = &dangerouslySkipPermissionsExpiresAt.Time
		}
		if dangerouslySkipPermissionsTimeoutMs.Valid {
			session.DangerouslySkipPermissionsTimeoutMs = &dangerouslySkipPermissionsTimeoutMs.Int64
		}
		if proxyEnabled.Valid {
			session.ProxyEnabled = proxyEnabled.Bool
		}
		session.ProxyBaseURL = proxyBaseURL.String
		session.ProxyModelOverride = proxyModelOverride.String
		session.ProxyAPIKey = proxyAPIKey.String
		session.AdditionalDirectories = additionalDirectories.String
		if editorState.Valid {
			session.EditorState = &editorState.String
		}
		if deletedAt.Valid {
			session.DeletedAt = &deletedAt.Time
		}
		
		results = append(results, &SearchResult{
			Session: &session,
			Snippet: snippet,
			Rank:    rank,
		})
	}
	
	return results, rows.Err()
}

// CreateTag creates a new tag with case-insensitive unique name
func (s *SQLiteStore) CreateTag(ctx context.Context, name string, color string) (*Tag, error) {
	// Normalize tag name (lowercase and trim)
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return nil, fmt.Errorf("tag name cannot be empty")
	}
	
	result, err := s.db.ExecContext(ctx,
		"INSERT INTO tags (name, color) VALUES (?, ?)",
		name, color,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create tag: %w", err)
	}
	
	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("failed to get tag ID: %w", err)
	}
	
	return s.GetTag(ctx, id)
}

// ListTags returns all tags ordered by name
func (s *SQLiteStore) ListTags(ctx context.Context) ([]*Tag, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, name, color, created_at FROM tags ORDER BY name ASC",
	)
	if err != nil {
		return nil, fmt.Errorf("failed to list tags: %w", err)
	}
	defer rows.Close()
	
	var tags []*Tag
	for rows.Next() {
		var tag Tag
		if err := rows.Scan(&tag.ID, &tag.Name, &tag.Color, &tag.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan tag: %w", err)
		}
		tags = append(tags, &tag)
	}
	
	return tags, rows.Err()
}

// GetTag retrieves a tag by ID
func (s *SQLiteStore) GetTag(ctx context.Context, id int64) (*Tag, error) {
	var tag Tag
	err := s.db.QueryRowContext(ctx,
		"SELECT id, name, color, created_at FROM tags WHERE id = ?",
		id,
	).Scan(&tag.ID, &tag.Name, &tag.Color, &tag.CreatedAt)
	
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("tag not found: %d", id)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get tag: %w", err)
	}
	
	return &tag, nil
}

// DeleteTag deletes a tag (CASCADE will remove session_tags entries)
func (s *SQLiteStore) DeleteTag(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM tags WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to delete tag: %w", err)
	}
	
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}
	
	if rows == 0 {
		return fmt.Errorf("tag not found: %d", id)
	}
	
	return nil
}

// AddTagToSession adds a tag to a session
func (s *SQLiteStore) AddTagToSession(ctx context.Context, sessionID string, tagID int64) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT OR IGNORE INTO session_tags (session_id, tag_id) VALUES (?, ?)",
		sessionID, tagID,
	)
	if err != nil {
		return fmt.Errorf("failed to add tag to session: %w", err)
	}
	return nil
}

// RemoveTagFromSession removes a tag from a session
func (s *SQLiteStore) RemoveTagFromSession(ctx context.Context, sessionID string, tagID int64) error {
	_, err := s.db.ExecContext(ctx,
		"DELETE FROM session_tags WHERE session_id = ? AND tag_id = ?",
		sessionID, tagID,
	)
	if err != nil {
		return fmt.Errorf("failed to remove tag from session: %w", err)
	}
	return nil
}

// GetSessionTags retrieves all tags for a session
func (s *SQLiteStore) GetSessionTags(ctx context.Context, sessionID string) ([]*Tag, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.name, t.color, t.created_at
		FROM tags t
		JOIN session_tags st ON t.id = st.tag_id
		WHERE st.session_id = ?
		ORDER BY t.name ASC
	`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get session tags: %w", err)
	}
	defer rows.Close()
	
	var tags []*Tag
	for rows.Next() {
		var tag Tag
		if err := rows.Scan(&tag.ID, &tag.Name, &tag.Color, &tag.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan tag: %w", err)
		}
		tags = append(tags, &tag)
	}
	
	return tags, rows.Err()
}

// GetSessionsByTag retrieves all sessions with a specific tag
func (s *SQLiteStore) GetSessionsByTag(ctx context.Context, tagID int64) ([]*Session, error) {
	query := `
		SELECT s.id, s.run_id, s.claude_session_id, s.parent_session_id,
			s.query, s.summary, s.title, s.model, s.model_id, s.working_dir, s.max_turns, 
			s.system_prompt, s.append_system_prompt, s.custom_instructions,
			s.permission_prompt_tool, s.allowed_tools, s.disallowed_tools,
			s.status, s.created_at, s.last_activity_at, s.completed_at,
			s.cost_usd, s.input_tokens, s.output_tokens, s.cache_creation_input_tokens, 
			s.cache_read_input_tokens, s.effective_context_tokens,
			s.duration_ms, s.num_turns, s.result_content, s.error_message, 
			s.auto_accept_edits, s.archived, s.reviewed,
			s.dangerously_skip_permissions, s.dangerously_skip_permissions_expires_at, s.dangerously_skip_permissions_timeout_ms,
			s.proxy_enabled, s.proxy_base_url, s.proxy_model_override, s.proxy_api_key, 
			s.additional_directories, s.editor_state, s.deleted_at, s.pinned,
			s.rpi_stage, s.rpi_stage_source
		FROM sessions s
		JOIN session_tags st ON s.id = st.session_id
		WHERE st.tag_id = ? AND s.deleted_at IS NULL
		ORDER BY s.last_activity_at DESC
	`
	
	rows, err := s.db.QueryContext(ctx, query, tagID)
	if err != nil {
		return nil, fmt.Errorf("failed to get sessions by tag: %w", err)
	}
	defer rows.Close()
	
	var sessions []*Session
	for rows.Next() {
		var session Session
		var claudeSessionID, parentSessionID, summary, title, model, modelID, workingDir, systemPrompt, appendSystemPrompt, customInstructions sql.NullString
		var permissionPromptTool, allowedTools, disallowedTools sql.NullString
		var completedAt sql.NullTime
		var costUSD sql.NullFloat64
		var inputTokens, outputTokens, cacheCreationInputTokens, cacheReadInputTokens, effectiveContextTokens sql.NullInt64
		var durationMS, numTurns sql.NullInt64
		var resultContent, errorMessage sql.NullString
		var archived sql.NullBool
		var reviewed sql.NullBool
		var dangerouslySkipPermissionsExpiresAt sql.NullTime
		var dangerouslySkipPermissionsTimeoutMs sql.NullInt64
		var proxyEnabled sql.NullBool
		var proxyBaseURL, proxyModelOverride, proxyAPIKey sql.NullString
		var additionalDirectories sql.NullString
		var editorState sql.NullString
		var deletedAt sql.NullTime
		
		err := rows.Scan(
			&session.ID, &session.RunID, &claudeSessionID, &parentSessionID,
			&session.Query, &summary, &title, &model, &modelID, &workingDir, &session.MaxTurns,
			&systemPrompt, &appendSystemPrompt, &customInstructions,
			&permissionPromptTool, &allowedTools, &disallowedTools,
			&session.Status, &session.CreatedAt, &session.LastActivityAt, &completedAt,
			&costUSD, &inputTokens, &outputTokens, &cacheCreationInputTokens, &cacheReadInputTokens, &effectiveContextTokens,
			&durationMS, &numTurns, &resultContent, &errorMessage, &session.AutoAcceptEdits,
			&archived, &reviewed, &session.DangerouslySkipPermissions, &dangerouslySkipPermissionsExpiresAt, &dangerouslySkipPermissionsTimeoutMs,
			&proxyEnabled, &proxyBaseURL, &proxyModelOverride, &proxyAPIKey, &additionalDirectories, &editorState, &deletedAt, &session.Pinned,
			&session.RPIStage, &session.RPIStageSource,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan session: %w", err)
		}
		
		// Handle nullable fields
		session.ClaudeSessionID = claudeSessionID.String
		session.ParentSessionID = parentSessionID.String
		session.Summary = summary.String
		session.Title = title.String
		session.Model = model.String
		session.ModelID = modelID.String
		session.WorkingDir = workingDir.String
		session.SystemPrompt = systemPrompt.String
		session.AppendSystemPrompt = appendSystemPrompt.String
		session.CustomInstructions = customInstructions.String
		session.PermissionPromptTool = permissionPromptTool.String
		session.AllowedTools = allowedTools.String
		session.DisallowedTools = disallowedTools.String
		session.ResultContent = resultContent.String
		session.ErrorMessage = errorMessage.String
		if completedAt.Valid {
			session.CompletedAt = &completedAt.Time
		}
		if costUSD.Valid {
			session.CostUSD = &costUSD.Float64
		}
		if inputTokens.Valid {
			tokens := int(inputTokens.Int64)
			session.InputTokens = &tokens
		}
		if outputTokens.Valid {
			tokens := int(outputTokens.Int64)
			session.OutputTokens = &tokens
		}
		if cacheCreationInputTokens.Valid {
			tokens := int(cacheCreationInputTokens.Int64)
			session.CacheCreationInputTokens = &tokens
		}
		if cacheReadInputTokens.Valid {
			tokens := int(cacheReadInputTokens.Int64)
			session.CacheReadInputTokens = &tokens
		}
		if effectiveContextTokens.Valid {
			tokens := int(effectiveContextTokens.Int64)
			session.EffectiveContextTokens = &tokens
		}
		if durationMS.Valid {
			ms := int(durationMS.Int64)
			session.DurationMS = &ms
		}
		if numTurns.Valid {
			turns := int(numTurns.Int64)
			session.NumTurns = &turns
		}
		if archived.Valid {
			session.Archived = archived.Bool
		}
		if reviewed.Valid {
			session.Reviewed = reviewed.Bool
		}
		if dangerouslySkipPermissionsExpiresAt.Valid {
			session.DangerouslySkipPermissionsExpiresAt = &dangerouslySkipPermissionsExpiresAt.Time
		}
		if dangerouslySkipPermissionsTimeoutMs.Valid {
			session.DangerouslySkipPermissionsTimeoutMs = &dangerouslySkipPermissionsTimeoutMs.Int64
		}
		if proxyEnabled.Valid {
			session.ProxyEnabled = proxyEnabled.Bool
		}
		session.ProxyBaseURL = proxyBaseURL.String
		session.ProxyModelOverride = proxyModelOverride.String
		session.ProxyAPIKey = proxyAPIKey.String
		session.AdditionalDirectories = additionalDirectories.String
		if editorState.Valid {
			session.EditorState = &editorState.String
		}
		if deletedAt.Valid {
			session.DeletedAt = &deletedAt.Time
		}
		
		sessions = append(sessions, &session)
	}
	
	return sessions, rows.Err()
}

// TogglePinSession toggles the pinned status of a session
func (s *SQLiteStore) TogglePinSession(ctx context.Context, sessionID string) error {
	result, err := s.db.ExecContext(ctx,
		"UPDATE sessions SET pinned = NOT pinned WHERE id = ?",
		sessionID,
	)
	if err != nil {
		return fmt.Errorf("failed to toggle pin session: %w", err)
	}
	
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}
	
	if rows == 0 {
		return fmt.Errorf("session not found: %s", sessionID)
	}
	
	return nil
}

// SetPinSession sets the pinned status of a session
func (s *SQLiteStore) SetPinSession(ctx context.Context, sessionID string, pinned bool) error {
	result, err := s.db.ExecContext(ctx,
		"UPDATE sessions SET pinned = ? WHERE id = ?",
		pinned, sessionID,
	)
	if err != nil {
		return fmt.Errorf("failed to set pin session: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rows == 0 {
		return fmt.Errorf("session not found: %s", sessionID)
	}

	return nil
}

// UpdateRPIStage updates the RPI stage for a session
func (s *SQLiteStore) UpdateRPIStage(ctx context.Context, sessionID string, stage string, source string) error {
	validStages := map[string]bool{
		"research": true, "plan": true, "implement": true,
		"review": true, "complete": true,
	}
	if !validStages[stage] {
		return fmt.Errorf("invalid RPI stage: %s", stage)
	}
	validSources := map[string]bool{"auto": true, "manual": true}
	if !validSources[source] {
		return fmt.Errorf("invalid RPI stage source: %s", source)
	}
	_, err := s.db.ExecContext(ctx,
		"UPDATE sessions SET rpi_stage = ?, rpi_stage_source = ? WHERE id = ?",
		stage, source, sessionID,
	)
	return err
}

// DetectAndUpdateRPIStage analyzes conversation events and updates the RPI stage
func (s *SQLiteStore) DetectAndUpdateRPIStage(ctx context.Context, sessionID string) (string, error) {
	// Check if stage source is manual — respect manual overrides
	var currentStage, currentSource string
	err := s.db.QueryRowContext(ctx,
		"SELECT COALESCE(rpi_stage, 'research'), COALESCE(rpi_stage_source, 'auto') FROM sessions WHERE id = ?",
		sessionID,
	).Scan(&currentStage, &currentSource)
	if err != nil {
		return "", fmt.Errorf("failed to get current RPI stage: %w", err)
	}

	// Do not auto-detect if manually overridden
	if currentSource == "manual" {
		return currentStage, nil
	}

	// Fetch recent conversation events
	events, err := s.GetSessionConversation(ctx, sessionID)
	if err != nil {
		return "", fmt.Errorf("failed to get conversation events: %w", err)
	}

	// Detect stage
	newStage := DetectRPIStage(events, currentStage)

	// Update only if stage changed
	if currentStage != newStage {
		err = s.UpdateRPIStage(ctx, sessionID, newStage, "auto")
		if err != nil {
			return "", fmt.Errorf("failed to update RPI stage: %w", err)
		}
	}

	return newStage, nil
}
