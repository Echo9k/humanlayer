import React from 'react'
import { Session, SessionStatus } from '@/lib/daemon/types'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../ui/table'
import { Tooltip, TooltipContent, TooltipTrigger } from '../ui/tooltip'
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuShortcut,
  ContextMenuTrigger,
} from '@/components/ui/context-menu'
import { useHotkeys } from 'react-hotkeys-hook'
import { useEffect, useRef, useState } from 'react'
import {
  CircleOff,
  CheckSquare,
  Square,
  CheckCircle2,
  Circle,
  Pencil,
  ShieldOff,
  ChevronRight,
  ChevronDown,
  Folder,
  ArrowUp,
  ArrowDown,
  ArrowUpDown,
  Trash2,
  Archive,
  ArchiveRestore,
  Star,
} from 'lucide-react'
import { SentryErrorBoundary } from '@/components/ErrorBoundary'
import { getStatusTextClass } from '@/utils/component-utils'
import { usePostHogTracking } from '@/hooks/usePostHogTracking'
import { POSTHOG_EVENTS } from '@/lib/telemetry/events'
import {
  formatTimestamp,
  formatAbsoluteTimestamp,
  truncate,
  extractTextFromEditorState,
} from '@/utils/formatting'
import { highlightMatches } from '@/lib/fuzzy-search'
import { cn } from '@/lib/utils'
import { useStore } from '@/AppStore'
import { useSessionLauncher } from '@/hooks/useSessionLauncher'
import { toast } from 'sonner'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { daemonClient } from '@/lib/daemon/client'
import { renderSessionStatus } from '@/utils/sessionStatus'
import { logger } from '@/lib/logging'
import { HOTKEY_SCOPES } from '@/hooks/hotkeys/scopes'
import { HotkeyScopeBoundary } from '../HotkeyScopeBoundary'
import { SessionsEmptyState } from './SessionsEmptyState'
import { ArchivedSessionsEmptyState } from './ArchivedSessionsEmptyState'
import { showUndoToast } from '@/utils/undoToast'
import { TOAST_IDS } from '@/constants/toastIds'
import { groupSessionsByFolder, getShortFolderName } from '@/utils/sessionGrouping'
import { SessionSortColumn, SortDirection } from '@/lib/preferences'
import { TagChip } from './TagChip'
import { RPIBadge } from './RPIBadge'

interface SessionTableProps {
  sessions: Session[]
  handleFocusSession?: (session: Session) => void
  handleBlurSession?: () => void
  handleFocusNextSession?: () => void
  handleFocusPreviousSession?: () => void
  handleActivateSession?: (session: Session) => void
  focusedSession: Session | null
  searchText?: string
  matchedSessions?: Map<string, any>
  isArchivedView?: boolean // Add this to indicate if showing archived sessions
  isDraftsView?: boolean // Add this to indicate if showing drafts view
  onNavigateToSessions?: () => void // For archived view navigation
  onBypassPermissions?: (sessionIds: string[]) => void
  groupByFolder?: boolean // Group sessions by working directory
  sortColumn?: SessionSortColumn // Current sort column
  sortDirection?: SortDirection // Current sort direction
  onSortChange?: (column: SessionSortColumn) => void // Handler for sort changes
}

// Sortable table header component
interface SortableHeaderProps {
  column: SessionSortColumn
  label: string
  currentColumn?: SessionSortColumn
  currentDirection?: SortDirection
  onSort?: (column: SessionSortColumn) => void
  className?: string
}

function SortableHeader({
  column,
  label,
  currentColumn,
  currentDirection,
  onSort,
  className,
}: SortableHeaderProps) {
  const isActive = currentColumn === column

  return (
    <TableHead
      className={cn('cursor-pointer select-none hover:bg-muted/50 transition-colors', className)}
      onClick={() => onSort?.(column)}
    >
      <div className="flex items-center gap-1">
        <span>{label}</span>
        {isActive ? (
          currentDirection === 'asc' ? (
            <ArrowUp className="h-3.5 w-3.5 text-foreground" />
          ) : (
            <ArrowDown className="h-3.5 w-3.5 text-foreground" />
          )
        ) : (
          <ArrowUpDown className="h-3.5 w-3.5 text-muted-foreground/50" />
        )}
      </div>
    </TableHead>
  )
}

function SessionTableInner({
  sessions,
  handleFocusSession,
  handleBlurSession,
  handleFocusNextSession,
  handleFocusPreviousSession,
  handleActivateSession,
  focusedSession,
  searchText,
  matchedSessions,
  isArchivedView = false,
  isDraftsView = false,
  onNavigateToSessions,
  onBypassPermissions,
  groupByFolder = false,
  sortColumn,
  sortDirection,
  onSortChange,
}: SessionTableProps) {
  const isSessionLauncherOpen = useSessionLauncher(state => state.isOpen)
  const tableRef = useRef<HTMLTableElement>(null)
  const { trackEvent } = usePostHogTracking()
  const {
    archiveSession,
    selectedSessions,
    toggleSessionSelection,
    clearSelection,
    bulkArchiveSessions,
    bulkSelect,
    bulkDiscardDrafts,
    deleteSession,
    restoreSession,
    bulkDeleteSessions,
    bulkRestoreSessions,
    updateSessionOptimistic,
    sessionTags,
    fetchSessionTags,
  } = useStore()

  // Fetch session tags when sessions change
  useEffect(() => {
    sessions.forEach(session => {
      if (!sessionTags.has(session.id)) {
        fetchSessionTags(session.id)
      }
    })
  }, [sessions, sessionTags, fetchSessionTags])

  // State for collapsed folder groups (only used when groupByFolder is enabled)
  const [collapsedFolders, setCollapsedFolders] = useState<Set<string>>(new Set())

  const toggleFolderCollapsed = (folder: string) => {
    setCollapsedFolders(prev => {
      const next = new Set(prev)
      if (next.has(folder)) {
        next.delete(folder)
      } else {
        next.add(folder)
      }
      return next
    })
  }

  // Group sessions by folder when groupByFolder is enabled
  const sessionGroups = groupByFolder ? groupSessionsByFolder(sessions) : null

  // Determine scope based on archived state
  const tableScope = isArchivedView ? HOTKEY_SCOPES.SESSIONS_ARCHIVED : HOTKEY_SCOPES.SESSIONS

  // State for inline editing
  const [editingSessionId, setEditingSessionId] = useState<string | null>(null)
  const [editValue, setEditValue] = useState('')

  // Helper functions for inline editing
  const startEdit = (sessionId: string, currentTitle: string, currentSummary: string) => {
    setEditingSessionId(sessionId)
    setEditValue(currentTitle || currentSummary || '')
  }

  const saveEdit = async () => {
    if (!editingSessionId) return

    try {
      await daemonClient.updateSessionTitle(editingSessionId, editValue)

      // Update the session in the store
      useStore.getState().updateSession(editingSessionId, { title: editValue })

      setEditingSessionId(null)
      setEditValue('')
    } catch (error) {
      toast.error('Failed to update session title', {
        description: error instanceof Error ? error.message : 'Unknown error',
      })
    }
  }

  const cancelEdit = () => {
    setEditingSessionId(null)
    setEditValue('')
  }

  // Direct discard handlers (no confirmation modal)
  const handleSingleDiscardDraft = async (sessionId: string) => {
    try {
      const currentSession = sessions.find(s => s.id === sessionId)

      // Find next session to focus
      const currentIndex = sessions.findIndex(s => s.id === sessionId)
      let nextSession = null
      if (currentIndex > 0) {
        nextSession = sessions[currentIndex - 1]
      } else if (currentIndex < sessions.length - 1) {
        nextSession = sessions[currentIndex + 1]
      }

      await daemonClient.deleteDraftSession(sessionId)

      // Track draft deletion event with metadata (from main branch)
      trackEvent(POSTHOG_EVENTS.DRAFT_DELETED, {
        had_content: currentSession?.query?.trim() !== '',
        lifetime_seconds: currentSession?.createdAt
          ? Math.floor((Date.now() - new Date(currentSession.createdAt).getTime()) / 1000)
          : undefined,
      })

      // Update status to 'discarded' instead of removing from state
      // This allows undo functionality to work properly
      useStore.getState().updateSessionStatus(sessionId, 'discarded')

      if (nextSession && handleFocusSession) {
        handleFocusSession(nextSession)
      }

      // Show undo toast for draft deletion
      showUndoToast({
        title: 'Draft discarded',
        description: currentSession?.title || currentSession?.summary || 'Untitled draft',
        toastId: TOAST_IDS.draftDeleteUndo(sessionId),
        onUndo: async () => {
          // Use the bulk restore endpoint for single draft restoration
          // The regular updateSession can't restore discarded drafts
          const response = await daemonClient.bulkRestoreDrafts({ session_ids: [sessionId] })

          if (!response.success) {
            throw new Error('Failed to restore draft')
          }

          // Refresh to show restored draft - this should re-fetch all sessions/drafts
          await useStore.getState().refreshSessions()

          // Get the updated sessions from the store after refresh
          const updatedSessions = useStore.getState().sessions
          const restoredDraft = updatedSessions.find(s => s.id === sessionId)
          if (restoredDraft) {
            handleFocusSession?.(restoredDraft)
          } else {
            // Try fetching directly as a fallback
            const sessions = await daemonClient.listSessions()
            const directRestoredDraft = sessions.find(s => s.id === sessionId)
            if (directRestoredDraft) {
              handleFocusSession?.(directRestoredDraft)
            }
          }
        },
      })

      await useStore.getState().refreshSessions()
    } catch (error) {
      toast.error('Failed to discard draft', {
        description: error instanceof Error ? error.message : 'Unknown error',
      })
    }
  }

  const handleBulkDiscardDrafts = async (draftIds: string[]) => {
    try {
      const nonSelectedSessions = sessions.filter(s => !draftIds.includes(s.id))

      await bulkDiscardDrafts(draftIds)

      // Track draft deletion events (from main branch)
      draftIds.forEach(draftId => {
        const draftSession = sessions.find(s => s.id === draftId)
        trackEvent(POSTHOG_EVENTS.DRAFT_DELETED, {
          had_content: draftSession?.query?.trim() !== '',
          lifetime_seconds: draftSession?.createdAt
            ? Math.floor((Date.now() - new Date(draftSession.createdAt).getTime()) / 1000)
            : undefined,
        })
      })

      if (nonSelectedSessions.length > 0 && handleFocusSession) {
        handleFocusSession(nonSelectedSessions[0])
      }

      // Show undo toast for bulk draft deletion
      const timestamp = Date.now()
      showUndoToast({
        title: `Discarded ${draftIds.length} drafts`,
        toastId: TOAST_IDS.bulkDraftDeleteUndo(timestamp),
        onUndo: async () => {
          // Use the new bulk restore endpoint
          const response = await daemonClient.bulkRestoreDrafts({ session_ids: draftIds })

          if (!response.success && response.failed_sessions?.length) {
            const successCount = draftIds.length - response.failed_sessions.length
            toast.warning(`Restored ${successCount} of ${draftIds.length} drafts`, {
              description: `${response.failed_sessions.length} drafts could not be restored`,
              duration: 5000,
            })
          }
          // No success toast when undo is successful - just silently restore

          // Refresh sessions to show restored drafts
          await useStore.getState().refreshSessions()
        },
      })

      await useStore.getState().refreshSessions()
    } catch (error) {
      toast.error('Failed to discard drafts', {
        description: error instanceof Error ? error.message : 'Unknown error',
      })
    }
  }

  // Helper to render highlighted text
  const renderHighlightedText = (text: string, sessionId: string) => {
    if (!searchText || !matchedSessions) return text

    const matchData = matchedSessions.get(sessionId)
    if (!matchData) return text

    // Find matches for the summary field
    const summaryMatch = matchData.matches?.find((m: any) => m.key === 'summary')
    if (!summaryMatch || !summaryMatch.indices) return text

    const segments = highlightMatches(text, summaryMatch.indices)
    return (
      <>
        {segments.map((segment, i) => (
          <span key={i} className={cn(segment.highlighted && 'bg-accent/40 font-medium')}>
            {segment.text}
          </span>
        ))}
      </>
    )
  }

  const handleRowClick = (session: Session) => {
    if (selectedSessions.size > 0) {
      toggleSessionSelection(session.id)
      return null
    }
    handleActivateSession?.(session)
  }

  // Scope is now managed by parent component or initially active
  // No need for manual scope management here

  // Scroll focused session into view
  useEffect(() => {
    if (focusedSession && tableRef.current) {
      const focusedRow = tableRef.current.querySelector(`[data-session-id="${focusedSession.id}"]`)
      if (focusedRow) {
        focusedRow.scrollIntoView({ behavior: 'auto', block: 'nearest' })
      }
    }
  }, [focusedSession])

  useHotkeys(
    'j, ArrowDown',
    () => {
      handleFocusNextSession?.()
    },
    {
      scopes: [tableScope],
      enabled: !isSessionLauncherOpen,
    },
    [handleFocusNextSession],
  )

  useHotkeys(
    'k, ArrowUp',
    () => {
      handleFocusPreviousSession?.()
    },
    {
      scopes: [tableScope],
      enabled: !isSessionLauncherOpen,
    },
    [handleFocusPreviousSession],
  )

  // Bulk selection with shift+j/k and shift+arrow keys
  useHotkeys(
    'shift+j, shift+ArrowDown',
    () => {
      if (focusedSession && sessions.length > 0) {
        bulkSelect(focusedSession.id, 'desc')
      }
    },
    {
      scopes: [tableScope],
      enabled: !isSessionLauncherOpen,
      preventDefault: true,
    },
    [focusedSession, sessions, bulkSelect],
  )

  useHotkeys(
    'shift+k, shift+ArrowUp',
    () => {
      if (focusedSession && sessions.length > 0) {
        bulkSelect(focusedSession.id, 'asc')
      }
    },
    {
      scopes: [tableScope],
      enabled: !isSessionLauncherOpen,
      preventDefault: true,
    },
    [focusedSession, sessions, bulkSelect],
  )

  // Select all with meta+a (Cmd+A on Mac, Ctrl+A on Windows/Linux)
  useHotkeys(
    'meta+a, ctrl+a',
    () => {
      // Toggle all sessions - if all are selected, deselect all; otherwise select all
      const allSelected = sessions.every(s => selectedSessions.has(s.id))

      sessions.forEach(session => {
        if (allSelected) {
          // Deselect all if all are selected
          if (selectedSessions.has(session.id)) {
            toggleSessionSelection(session.id)
          }
        } else {
          // Select all if not all are selected
          if (!selectedSessions.has(session.id)) {
            toggleSessionSelection(session.id)
          }
        }
      })
    },
    {
      scopes: [tableScope],
      enabled: !isSessionLauncherOpen,
      preventDefault: true,
    },
    [sessions, selectedSessions, toggleSessionSelection],
  )

  useHotkeys(
    'enter',
    () => {
      if (focusedSession) {
        handleActivateSession?.(focusedSession)
      }
    },
    { scopes: [tableScope], enabled: !isSessionLauncherOpen },
  )

  // Track if g>e was recently pressed to prevent 'e' from firing
  const gePressedRef = useRef<number | null>(null)

  // Handle g>e navigation (to prevent 'e' from archiving)
  useHotkeys(
    'g>e',
    () => {
      console.log('[SessionTable] g>e captured, blocking archive')
      gePressedRef.current = Date.now()
    },
    {
      preventDefault: true,
      scopes: [tableScope],
      enabled: !isSessionLauncherOpen,
    },
  )

  // Archive/unarchive hotkey
  useHotkeys(
    'e',
    async () => {
      console.log('[SessionTable] archive hotkey "e" fired')

      // Check if g>e was pressed recently (within 50ms)
      if (gePressedRef.current && Date.now() - gePressedRef.current < 50) {
        console.log('[SessionTable] Blocking archive due to recent g>e press')
        return
      }

      try {
        // Find the current session from the sessions array to get the latest archived status
        logger.log('Archive hotkey pressed:', {
          currentSession: sessions.find(s => s.id === focusedSession?.id),
          selectedSessions,
        })

        // If there are selected sessions, bulk archive them
        if (selectedSessions.size > 0) {
          logger.log('selectedSessions', selectedSessions)

          // Convert selectedSessions Set to array and get the sessions
          const selectedSessionObjects = Array.from(selectedSessions)
            .map(sessionId => sessions.find(s => s.id === sessionId))
            .filter(Boolean)

          // Separate drafts from non-drafts
          const draftSessions = selectedSessionObjects.filter(s => s?.status === SessionStatus.Draft)
          const nonDraftSessions = selectedSessionObjects.filter(s => s?.status !== SessionStatus.Draft)

          if (draftSessions.length > 0 && nonDraftSessions.length > 0) {
            // Mixed selection: warn user
            toast.warning(
              'Cannot archive sessions and discard drafts in one operation. Please select only sessions or only drafts.',
            )
            return
          }

          if (draftSessions.length > 0) {
            // Immediately discard drafts without confirmation
            await handleBulkDiscardDrafts(draftSessions.map(s => s!.id))
            return
          }

          // Original archive logic for non-drafts
          const archivedStatuses = selectedSessionObjects.map(s => s?.archived)
          const allSameStatus = archivedStatuses.every(status => status === archivedStatuses[0])

          if (!allSameStatus) {
            toast.warning(
              'Cannot bulk change archived status for archived and unarchived sessions at the same time (deselect one or the other)',
            )
            return
          }

          const isArchiving = !archivedStatuses[0] // If all are unarchived, we're archiving

          // Find next session to focus after bulk archive
          const nonSelectedSessions = sessions.filter(s => !selectedSessions.has(s.id))
          const nextFocusSession = nonSelectedSessions.length > 0 ? nonSelectedSessions[0] : null

          await bulkArchiveSessions(Array.from(selectedSessions), isArchiving)

          // Track the bulk archive/unarchive event
          trackEvent(
            isArchiving ? POSTHOG_EVENTS.SESSION_ARCHIVED : POSTHOG_EVENTS.SESSION_UNARCHIVED,
            {
              count: selectedSessions.size,
            },
          )

          // Focus next available session
          if (nextFocusSession && handleFocusSession) {
            handleFocusSession(nextFocusSession)
          }

          // Show undo toast for bulk archive
          const timestamp = Date.now()
          const sessionIds = Array.from(selectedSessions)

          if (isArchiving) {
            showUndoToast({
              title: `Archived ${selectedSessions.size} sessions`,
              toastId: TOAST_IDS.bulkArchiveUndo(timestamp),
              onUndo: async () => {
                await bulkArchiveSessions(sessionIds, false)
                await useStore.getState().refreshSessions()
              },
            })
          } else {
            showUndoToast({
              title: `Unarchived ${selectedSessions.size} sessions`,
              toastId: TOAST_IDS.bulkUnarchiveUndo(timestamp),
              onUndo: async () => {
                await bulkArchiveSessions(sessionIds, true)
                await useStore.getState().refreshSessions()
              },
            })
          }
        } else {
          // Single session archive
          const currentSession = sessions.find(s => s.id === focusedSession?.id)
          if (!currentSession) {
            logger.log('No current session found')
            return
          }

          // Handle drafts - discard instead of archive
          if (currentSession.status === SessionStatus.Draft) {
            // Immediately discard draft without confirmation
            await handleSingleDiscardDraft(currentSession.id)
            return
          }

          // Find the index of current session and determine next focus
          const currentIndex = sessions.findIndex(s => s.id === currentSession.id)
          let nextFocusSession = null

          if (currentIndex > 0) {
            // Focus previous session if available
            nextFocusSession = sessions[currentIndex - 1]
          } else if (currentIndex < sessions.length - 1) {
            // Focus next session if no previous
            nextFocusSession = sessions[currentIndex + 1]
          }

          // Archive logic
          const isArchiving = !currentSession.archived

          await archiveSession(currentSession.id, isArchiving)

          // Track the archive/unarchive event
          trackEvent(
            isArchiving ? POSTHOG_EVENTS.SESSION_ARCHIVED : POSTHOG_EVENTS.SESSION_UNARCHIVED,
            {
              count: 1,
            },
          )

          // Set focus to the determined session
          if (nextFocusSession && handleFocusSession) {
            handleFocusSession(nextFocusSession)
          }

          // Show undo toast for archive operation
          if (isArchiving) {
            showUndoToast({
              title: 'Session archived',
              description: currentSession.title || currentSession.summary || 'Untitled session',
              toastId: TOAST_IDS.archiveUndo(currentSession.id),
              onUndo: async () => {
                await archiveSession(currentSession.id, false)
                // Refresh sessions to update the UI
                await useStore.getState().refreshSessions()
                // Focus the unarchived session
                const sessions = useStore.getState().sessions
                const restoredSession = sessions.find(s => s.id === currentSession.id)
                if (restoredSession && handleFocusSession) {
                  handleFocusSession(restoredSession)
                }
              },
            })
          } else {
            showUndoToast({
              title: 'Session unarchived',
              description: currentSession.title || currentSession.summary || 'Untitled session',
              toastId: TOAST_IDS.unarchiveUndo(currentSession.id),
              onUndo: async () => {
                await archiveSession(currentSession.id, true)
                // Refresh sessions to update the UI
                await useStore.getState().refreshSessions()
              },
            })
          }
        }
      } catch (error) {
        toast.error('Failed to archive session', {
          description: error instanceof Error ? error.message : 'Unknown error',
        })
      }
    },
    {
      scopes: [tableScope],
      enabled: !isSessionLauncherOpen && (focusedSession !== null || selectedSessions.size > 0),
      preventDefault: true,
      enableOnFormTags: false,
    },
    [
      focusedSession,
      sessions,
      archiveSession,
      selectedSessions,
      bulkArchiveSessions,
      bulkDiscardDrafts,
      handleFocusSession,
      trackEvent,
    ],
  )

  // Toggle selection hotkey
  useHotkeys(
    'x',
    () => {
      if (focusedSession) {
        toggleSessionSelection(focusedSession.id)
      }
    },
    {
      scopes: [tableScope],
      enabled: !isSessionLauncherOpen && focusedSession !== null,
      preventDefault: true,
      enableOnFormTags: false,
    },
    [focusedSession, toggleSessionSelection],
  )

  // Rename session hotkey
  useHotkeys(
    'shift+r',
    () => {
      if (focusedSession) {
        startEdit(focusedSession.id, focusedSession.title || '', focusedSession.summary || '')
      }
    },
    {
      scopes: [tableScope],
      enabled: !isSessionLauncherOpen && focusedSession !== null && editingSessionId === null,
      preventDefault: true,
      enableOnFormTags: false,
    },
    [focusedSession, startEdit, editingSessionId],
  )

  // Bypass permissions hotkey
  const isInlineRenameOpen = editingSessionId !== null
  useHotkeys(
    'alt+y, option+y',
    () => {
      if (!focusedSession && selectedSessions.size === 0) {
        return
      }

      // Get sessions to bypass
      const sessionsToBypass =
        selectedSessions.size > 0
          ? Array.from(selectedSessions)
          : focusedSession
            ? [focusedSession.id]
            : []

      if (sessionsToBypass.length > 0) {
        onBypassPermissions?.(sessionsToBypass)
      }
    },
    {
      scopes: [tableScope],
      enabled: !isSessionLauncherOpen && !isInlineRenameOpen,
      preventDefault: true,
    },
    [focusedSession, selectedSessions, onBypassPermissions, isInlineRenameOpen],
  )

  // Shared delete handler (used by hotkey, context menu, toolbar)
  const handleDeleteSession = async (session: Session) => {
    try {
      const currentIndex = sessions.findIndex(s => s.id === session.id)

      // Find next session to focus
      let nextFocusSession = null
      if (currentIndex > 0) {
        nextFocusSession = sessions[currentIndex - 1]
      } else if (currentIndex < sessions.length - 1) {
        nextFocusSession = sessions[currentIndex + 1]
      }

      // Call deleteSession (which handles dim + backend call + retry)
      await deleteSession(session.id)

      // Navigate to next session
      if (nextFocusSession && handleFocusSession) {
        handleFocusSession(nextFocusSession)
      }

      // Track delete event
      trackEvent(POSTHOG_EVENTS.SESSION_DELETED, { count: 1 })

      // Show undo toast (5 seconds)
      showUndoToast({
        title: 'Session deleted',
        description: session.title || session.summary || 'Untitled session',
        toastId: TOAST_IDS.deleteUndo(session.id),
        duration: 5000,
        onUndo: async () => {
          await restoreSession(session.id)
          await useStore.getState().refreshSessions()
          // Focus restored session
          const restoredSession = useStore.getState().sessions.find(s => s.id === session.id)
          if (restoredSession && handleFocusSession) {
            handleFocusSession(restoredSession)
          }
        },
      })
    } catch (error) {
      // Show error toast with Retry button
      const errorMessage = error instanceof Error ? error.message : 'Unknown error'
      toast.error('Failed to delete session', {
        description: errorMessage,
        duration: 10000,
        action: {
          label: 'Retry',
          onClick: async () => {
            try {
              await deleteSession(session.id)
              toast.success('Session deleted')
            } catch (retryError) {
              toast.error('Retry failed', {
                description: retryError instanceof Error ? retryError.message : 'Unknown error',
              })
            }
          },
        },
      })
      throw error
    }
  }

  const handleBulkDeleteSessions = async (sessionIds: string[]) => {
    try {
      // Find next session to focus
      const nonSelectedSessions = sessions.filter(s => !sessionIds.includes(s.id))
      const nextFocusSession = nonSelectedSessions.length > 0 ? nonSelectedSessions[0] : null

      // Call bulkDeleteSessions (which handles dim + backend call + retry)
      await bulkDeleteSessions(sessionIds)

      // Navigate to next session
      if (nextFocusSession && handleFocusSession) {
        handleFocusSession(nextFocusSession)
      }

      // Track bulk delete event
      trackEvent(POSTHOG_EVENTS.SESSION_DELETED, { count: sessionIds.length })

      // Show undo toast (5 seconds)
      const timestamp = Date.now()
      showUndoToast({
        title: `Deleted ${sessionIds.length} sessions`,
        toastId: TOAST_IDS.bulkDeleteUndo(timestamp),
        duration: 5000,
        onUndo: async () => {
          await bulkRestoreSessions(sessionIds)
          await useStore.getState().refreshSessions()
          // Focus first restored session if available
          const restoredSessions = useStore.getState().sessions.filter(s => sessionIds.includes(s.id))
          if (restoredSessions.length > 0 && handleFocusSession) {
            handleFocusSession(restoredSessions[0])
          }
        },
      })
    } catch (error) {
      // Show error toast with Retry button
      const errorMessage = error instanceof Error ? error.message : 'Unknown error'
      toast.error('Failed to delete sessions', {
        description: errorMessage,
        duration: 10000,
        action: {
          label: 'Retry',
          onClick: async () => {
            try {
              await bulkDeleteSessions(sessionIds)
              toast.success(`Deleted ${sessionIds.length} sessions`)
            } catch (retryError) {
              toast.error('Retry failed', {
                description: retryError instanceof Error ? retryError.message : 'Unknown error',
              })
            }
          },
        },
      })
      throw error
    }
  }

  // Context menu handlers
  const handleDeleteFromContextMenu = async (session: Session) => {
    await handleDeleteSession(session)
  }

  const handleArchiveFromContextMenu = async (session: Session) => {
    try {
      // Find next session to focus
      const currentIndex = sessions.findIndex(s => s.id === session.id)
      let nextFocusSession = null
      if (currentIndex > 0) {
        nextFocusSession = sessions[currentIndex - 1]
      } else if (currentIndex < sessions.length - 1) {
        nextFocusSession = sessions[currentIndex + 1]
      }

      const isArchiving = !session.archived
      await archiveSession(session.id, isArchiving)

      // Track the archive/unarchive event
      trackEvent(isArchiving ? POSTHOG_EVENTS.SESSION_ARCHIVED : POSTHOG_EVENTS.SESSION_UNARCHIVED, {
        count: 1,
      })

      // Set focus to the determined session
      if (nextFocusSession && handleFocusSession) {
        handleFocusSession(nextFocusSession)
      }

      // Show undo toast for archive operation
      if (isArchiving) {
        showUndoToast({
          title: 'Session archived',
          description: session.title || session.summary || 'Untitled session',
          toastId: TOAST_IDS.archiveUndo(session.id),
          onUndo: async () => {
            await archiveSession(session.id, false)
            await useStore.getState().refreshSessions()
            const restoredSession = useStore.getState().sessions.find(s => s.id === session.id)
            if (restoredSession && handleFocusSession) {
              handleFocusSession(restoredSession)
            }
          },
        })
      } else {
        showUndoToast({
          title: 'Session unarchived',
          description: session.title || session.summary || 'Untitled session',
          toastId: TOAST_IDS.unarchiveUndo(session.id),
          onUndo: async () => {
            await archiveSession(session.id, true)
            await useStore.getState().refreshSessions()
          },
        })
      }
    } catch (error) {
      toast.error('Failed to archive session', {
        description: error instanceof Error ? error.message : 'Unknown error',
      })
    }
  }

  // Delete session hotkey (D,D - like vim's dd to delete a line)
  useHotkeys(
    'd>d',
    async () => {
      logger.log('[SessionTable] delete hotkey "d>d" fired')

      // Handle bulk delete
      if (selectedSessions.size > 0) {
        const sessionIds = Array.from(selectedSessions)
        await handleBulkDeleteSessions(sessionIds)
      } else if (focusedSession) {
        // Single session delete
        await handleDeleteSession(focusedSession)
      }
    },
    {
      scopes: [tableScope],
      enabled:
        !isSessionLauncherOpen &&
        !isInlineRenameOpen &&
        (focusedSession !== null || selectedSessions.size > 0),
      preventDefault: true,
    },
    [
      focusedSession,
      sessions,
      selectedSessions,
      isInlineRenameOpen,
      isSessionLauncherOpen,
      deleteSession,
      restoreSession,
      bulkDeleteSessions,
      bulkRestoreSessions,
      handleFocusSession,
      trackEvent,
    ],
  )

  // Helper to render a session row
  const renderSessionRow = (session: Session, hideWorkingDir = false) => (
    <ContextMenu key={session.id}>
      <ContextMenuTrigger asChild>
        <TableRow
          data-session-id={session.id}
          onMouseEnter={() => {
            handleFocusSession?.(session)
          }}
          onMouseLeave={() => {
            handleBlurSession?.()
          }}
          onClick={() => handleRowClick(session)}
          className={cn(
            'cursor-pointer transition-colors duration-200 border-l-2',
            focusedSession?.id === session.id
              ? ['border-l-[var(--terminal-accent)]', 'bg-accent/10']
              : 'border-l-transparent',
            session.archived && 'opacity-60',
            session._isDeleting && 'opacity-50 pointer-events-none',
          )}
        >
          <TableCell
            className="w-[40px]"
            onClick={e => {
              e.stopPropagation()
              toggleSessionSelection(session.id)
            }}
          >
            <div className="flex items-center justify-center">
              <div
                className={cn(
                  'transition-all duration-200 ease-in-out',
                  focusedSession?.id === session.id || selectedSessions.size > 0
                    ? 'opacity-100 scale-100'
                    : 'opacity-0 scale-75',
                )}
              >
                {selectedSessions.has(session.id) ? (
                  <CheckSquare className="w-4 h-4 text-primary" />
                ) : (
                  <Square className="w-4 h-4 text-muted-foreground" />
                )}
              </div>
            </div>
          </TableCell>
          <TableCell
            className="w-[40px]"
            onClick={e => {
              e.stopPropagation()
              daemonClient.togglePinSession(session.id).then(() => {
                useStore.getState().refreshSessions()
              })
            }}
          >
            <div className="flex items-center justify-center">
              <Tooltip>
                <TooltipTrigger asChild>
                  <div className="cursor-pointer">
                    {session.pinned ? (
                      <Star className="w-4 h-4 text-yellow-500" fill="currentColor" />
                    ) : (
                      <Star className="w-4 h-4 text-muted-foreground hover:text-yellow-500" />
                    )}
                  </div>
                </TooltipTrigger>
                <TooltipContent>{session.pinned ? 'Unpin session' : 'Pin session'}</TooltipContent>
              </Tooltip>
            </div>
          </TableCell>
          {isArchivedView && (
            <TableCell
              className="w-[40px]"
              onClick={e => {
                e.stopPropagation()
                updateSessionOptimistic(session.id, { reviewed: !session.reviewed })
              }}
            >
              <div className="flex items-center justify-center">
                <Tooltip>
                  <TooltipTrigger asChild>
                    <div className="cursor-pointer">
                      {session.reviewed ? (
                        <CheckCircle2 className="w-4 h-4 text-green-500" />
                      ) : (
                        <Circle className="w-4 h-4 text-muted-foreground hover:text-green-500/50" />
                      )}
                    </div>
                  </TooltipTrigger>
                  <TooltipContent>
                    {session.reviewed ? 'Mark as not reviewed' : 'Mark as reviewed'}
                  </TooltipContent>
                </Tooltip>
              </div>
            </TableCell>
          )}
          {!isDraftsView && (
            <TableCell className={getStatusTextClass(session.status)}>
              {session.status !== SessionStatus.Failed && (
                <>
                  {session.dangerouslySkipPermissions ? (
                    <>
                      <ShieldOff
                        className="inline-block w-4 h-4 text-[var(--terminal-error)] animate-pulse-error align-text-bottom"
                        strokeWidth={3}
                      />{' '}
                    </>
                  ) : session.autoAcceptEdits ? (
                    <span className="align-text-top text-[var(--terminal-warning)] text-base leading-none animate-pulse-warning">
                      {'⏵⏵ '}
                    </span>
                  ) : null}
                </>
              )}
              {renderSessionStatus(session)}
            </TableCell>
          )}
          {!hideWorkingDir && (
            <TableCell className="max-w-[200px]">
              <Tooltip>
                <TooltipTrigger asChild>
                  {/* Sets direction RTL with ellipsis at the start, and uses an inner <bdo> LTR override to keep the entire path (slashes/tilde) in logical order*/}
                  <span
                    className="block truncate cursor-help text-sm"
                    style={{
                      direction: 'rtl',
                      textAlign: 'left',
                      overflow: 'hidden',
                      whiteSpace: 'nowrap',
                      textOverflow: 'ellipsis',
                    }}
                  >
                    <bdo dir="ltr" style={{ unicodeBidi: 'bidi-override' }}>
                      {session.workingDir || '-'}
                    </bdo>
                  </span>
                </TooltipTrigger>
                <TooltipContent className="max-w-[600px]">
                  <span className="font-mono text-sm">
                    {session.workingDir || 'No working directory'}
                  </span>
                </TooltipContent>
              </Tooltip>
            </TableCell>
          )}
          <TableCell>
            {editingSessionId === session.id ? (
              <div className="flex items-center gap-2">
                <Input
                  value={editValue}
                  onChange={e => setEditValue(e.target.value)}
                  onKeyDown={e => {
                    if (e.key === 'Enter') {
                      e.preventDefault()
                      saveEdit()
                    } else if (e.key === 'Escape') {
                      e.preventDefault()
                      cancelEdit()
                    }
                  }}
                  onClick={e => e.stopPropagation()}
                  className="h-7 text-sm"
                  autoFocus
                />
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={e => {
                    e.stopPropagation()
                    saveEdit()
                  }}
                  className="h-7 px-2"
                >
                  Save
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={e => {
                    e.stopPropagation()
                    cancelEdit()
                  }}
                  className="h-7 px-2"
                >
                  Cancel
                </Button>
              </div>
            ) : (
              <div className="flex items-center gap-2 group">
                <div className="flex items-center gap-1 flex-wrap">
                  {/* RPI stage badge */}
                  <RPIBadge stage={session.rpiStage || 'research'} />
                  <span>
                    {renderHighlightedText(
                      session.title ||
                        session.summary ||
                        (session.query ? truncate(session.query, 80) : '') ||
                        truncate(extractTextFromEditorState(session.editorState), 80),
                      session.id,
                    )}
                  </span>
                  {/* Tag chips */}
                  {(sessionTags.get(session.id) || []).slice(0, 3).map(tag => (
                    <TagChip key={tag.id} tag={tag} size="sm" />
                  ))}
                  {(sessionTags.get(session.id) || []).length > 3 && (
                    <span className="text-xs text-muted-foreground">
                      +{(sessionTags.get(session.id) || []).length - 3}
                    </span>
                  )}
                </div>
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={e => {
                    e.stopPropagation()
                    startEdit(session.id, session.title || '', session.summary || '')
                  }}
                  className="h-5 w-5 p-0 opacity-0 group-hover:opacity-100 transition-opacity shrink-0"
                >
                  <Pencil className="h-3 w-3" />
                </Button>
              </div>
            )}
          </TableCell>
          <TableCell>{session.model || <CircleOff className="w-4 h-4" />}</TableCell>
          <TableCell>
            <Tooltip>
              <TooltipTrigger asChild>
                <span className="cursor-help">{formatTimestamp(session.createdAt)}</span>
              </TooltipTrigger>
              <TooltipContent>{formatAbsoluteTimestamp(session.createdAt)}</TooltipContent>
            </Tooltip>
          </TableCell>
          <TableCell>
            <Tooltip>
              <TooltipTrigger asChild>
                <span className="cursor-help">{formatTimestamp(session.lastActivityAt)}</span>
              </TooltipTrigger>
              <TooltipContent>{formatAbsoluteTimestamp(session.lastActivityAt)}</TooltipContent>
            </Tooltip>
          </TableCell>
        </TableRow>
      </ContextMenuTrigger>

      <ContextMenuContent className="w-48">
        {/* Archive / Unarchive */}
        <ContextMenuItem onClick={() => handleArchiveFromContextMenu(session)}>
          {session.archived ? (
            <>
              <ArchiveRestore className="mr-2 h-4 w-4" />
              Unarchive
              <ContextMenuShortcut>E</ContextMenuShortcut>
            </>
          ) : (
            <>
              <Archive className="mr-2 h-4 w-4" />
              Archive
              <ContextMenuShortcut>E</ContextMenuShortcut>
            </>
          )}
        </ContextMenuItem>

        {/* Select */}
        <ContextMenuItem onClick={() => toggleSessionSelection(session.id)}>
          {selectedSessions.has(session.id) ? (
            <>
              <CheckSquare className="mr-2 h-4 w-4" />
              Deselect
              <ContextMenuShortcut>X</ContextMenuShortcut>
            </>
          ) : (
            <>
              <Square className="mr-2 h-4 w-4" />
              Select
              <ContextMenuShortcut>X</ContextMenuShortcut>
            </>
          )}
        </ContextMenuItem>

        {/* Delete — only for archived sessions */}
        {session.archived && (
          <>
            <ContextMenuSeparator />
            <ContextMenuItem variant="destructive" onClick={() => handleDeleteFromContextMenu(session)}>
              <Trash2 className="mr-2 h-4 w-4" />
              Delete
              <ContextMenuShortcut>D D</ContextMenuShortcut>
            </ContextMenuItem>
          </>
        )}
      </ContextMenuContent>
    </ContextMenu>
  )

  // Calculate column count for folder header colspan
  // Checkbox(1) + Pin(1) + Reviewed(0/1) + Status(0/1) + WorkingDir(0/1) + Title(1) + Model(1) + Created(1) + LastActivity(1)
  const columnCount = isDraftsView ? 7 : 8

  // Get selected session objects for bulk operations
  const selectedSessionObjects = Array.from(selectedSessions)
    .map(sessionId => sessions.find(s => s.id === sessionId))
    .filter(Boolean)

  return (
    <HotkeyScopeBoundary
      scope={tableScope}
      componentName={`SessionTable-${isArchivedView ? 'archived' : 'normal'}`}
    >
      {sessions.length > 0 ? (
        <>
          {/* Bulk action toolbar */}
          {selectedSessions.size > 0 && (
            <div className="flex items-center gap-2 mb-3 p-2 bg-muted/30 rounded-md border">
              <span className="text-sm text-muted-foreground">{selectedSessions.size} selected</span>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => {
                  const allSelected = sessions.every(s => selectedSessions.has(s.id))
                  sessions.forEach(session => {
                    if (allSelected) {
                      if (selectedSessions.has(session.id)) toggleSessionSelection(session.id)
                    } else {
                      if (!selectedSessions.has(session.id)) toggleSessionSelection(session.id)
                    }
                  })
                }}
              >
                {sessions.every(s => selectedSessions.has(s.id)) ? 'Deselect All' : 'Select All'}
              </Button>
              <div className="flex gap-2 ml-auto">
                {/* Delete Selected - only when all selected are archived */}
                {selectedSessionObjects.every(s => s?.archived) && (
                  <Button
                    variant="destructive"
                    size="sm"
                    onClick={() => handleBulkDeleteSessions(Array.from(selectedSessions))}
                  >
                    <Trash2 className="mr-2 h-4 w-4" />
                    Delete Selected
                  </Button>
                )}
                <Button variant="outline" size="sm" onClick={() => clearSelection()}>
                  Clear Selection
                </Button>
              </div>
            </div>
          )}
          {/* TODO(2): Fix ref warning - Table component needs forwardRef */}
          <Table ref={tableRef}>
            <TableHeader>
              <TableRow>
                <TableHead className="w-[40px]"></TableHead>
                <TableHead className="w-[40px]"></TableHead>
                {isArchivedView && (
                  <TableHead className="w-[40px]">
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <span className="text-xs text-muted-foreground cursor-help">[x]</span>
                      </TooltipTrigger>
                      <TooltipContent>Mark as reviewed</TooltipContent>
                    </Tooltip>
                  </TableHead>
                )}
                {!isDraftsView && (
                  <SortableHeader
                    column="status"
                    label="Status"
                    currentColumn={sortColumn}
                    currentDirection={sortDirection}
                    onSort={onSortChange}
                  />
                )}
                {!groupByFolder && (
                  <SortableHeader
                    column="workingDir"
                    label="Working Directory"
                    currentColumn={sortColumn}
                    currentDirection={sortDirection}
                    onSort={onSortChange}
                  />
                )}
                <SortableHeader
                  column="title"
                  label="Title"
                  currentColumn={sortColumn}
                  currentDirection={sortDirection}
                  onSort={onSortChange}
                />
                <SortableHeader
                  column="model"
                  label="Model"
                  currentColumn={sortColumn}
                  currentDirection={sortDirection}
                  onSort={onSortChange}
                />
                <SortableHeader
                  column="createdAt"
                  label="Started"
                  currentColumn={sortColumn}
                  currentDirection={sortDirection}
                  onSort={onSortChange}
                />
                <SortableHeader
                  column="lastActivityAt"
                  label="Last Activity"
                  currentColumn={sortColumn}
                  currentDirection={sortDirection}
                  onSort={onSortChange}
                />
              </TableRow>
            </TableHeader>
            <TableBody>
              {groupByFolder && sessionGroups
                ? // Grouped rendering
                  sessionGroups.map(group => {
                    const isCollapsed = collapsedFolders.has(group.folder)
                    return (
                      <React.Fragment key={`group-${group.folder}`}>
                        {/* Folder header row */}
                        <TableRow
                          className="bg-muted/30 hover:bg-muted/50 cursor-pointer border-l-2 border-l-transparent"
                          onClick={() => toggleFolderCollapsed(group.folder)}
                        >
                          <TableCell colSpan={columnCount - 1} className="py-2">
                            <div className="flex items-center gap-2">
                              {isCollapsed ? (
                                <ChevronRight className="w-4 h-4 text-muted-foreground" />
                              ) : (
                                <ChevronDown className="w-4 h-4 text-muted-foreground" />
                              )}
                              <Folder className="w-4 h-4 text-muted-foreground" />
                              <Tooltip>
                                <TooltipTrigger asChild>
                                  <span className="font-medium text-sm">
                                    {getShortFolderName(group.folder)}
                                  </span>
                                </TooltipTrigger>
                                <TooltipContent className="max-w-[600px]">
                                  <span className="font-mono text-sm">{group.displayName}</span>
                                </TooltipContent>
                              </Tooltip>
                              <span className="text-xs text-muted-foreground">
                                ({group.sessions.length})
                              </span>
                            </div>
                          </TableCell>
                        </TableRow>
                        {/* Session rows for this group */}
                        {!isCollapsed && group.sessions.map(session => renderSessionRow(session, true))}
                      </React.Fragment>
                    )
                  })
                : // Flat rendering
                  sessions.map(session => renderSessionRow(session, false))}
            </TableBody>
          </Table>
        </>
      ) : isArchivedView ? (
        <ArchivedSessionsEmptyState onNavigateBack={() => onNavigateToSessions?.()} />
      ) : (
        <SessionsEmptyState />
      )}
    </HotkeyScopeBoundary>
  )
}

// Export wrapped version with error boundary
export default function SessionTable(props: SessionTableProps) {
  return (
    <SentryErrorBoundary
      variant="session-detail"
      componentName="SessionTable"
      handleRefresh={() => {
        window.location.href = '/#/'
      }}
      refreshButtonText="Reload Sessions"
    >
      <SessionTableInner {...props} />
    </SentryErrorBoundary>
  )
}
