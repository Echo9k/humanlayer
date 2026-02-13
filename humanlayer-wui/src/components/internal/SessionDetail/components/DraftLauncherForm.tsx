import { FolderOpen, TextSearch, Terminal, XCircle, AlertCircle } from 'lucide-react'
import type React from 'react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useHotkeys } from 'react-hotkeys-hook'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { toast } from 'sonner'
import { useStore } from '@/AppStore'
import { usePostHogTracking } from '@/hooks/usePostHogTracking'
import { POSTHOG_EVENTS } from '@/lib/telemetry/events'
import { SearchInput } from '@/components/FuzzySearchInput'
import { HotkeyScopeBoundary } from '@/components/HotkeyScopeBoundary'
import { MCPServerSelector } from '@/components/MCPServerSelector'
import { MultiDirectoryInput } from '@/components/MultiDirectoryInput'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { HOTKEY_SCOPES } from '@/hooks/hotkeys/scopes'
import { useLocalStorage } from '@/hooks/useLocalStorage'
import { useRecentPaths } from '@/hooks/useRecentPaths'
import { daemonClient } from '@/lib/daemon'
import { type Session, type MCPConfig, type CLIBackend, ViewMode } from '@/lib/daemon/types'
import { logger } from '@/lib/logging'
import { formatError } from '@/utils/errors'
import { useBackendHealth } from '@/hooks/useBackendHealth'
import { DangerouslySkipPermissionsDialog } from '../DangerouslySkipPermissionsDialog'
import { DiscardDraftDialog } from './DiscardDraftDialog'
import { CreateDirectoryDialog } from './CreateDirectoryDialog'
import { DraftLauncherInput } from './DraftLauncherInput'
import { BackendWarningModal } from './BackendWarningModal'
import { AutoFallbackModal } from './AutoFallbackModal'

interface DraftLauncherFormProps {
  session: Session | null
  onSessionUpdated?: () => void
  inheritWorkingDir?: string | null // Working directory inherited from the session that was active when Ctrl+N was pressed
  //onCreateDraft?: () => Promise<Session | null | undefined>
}

export const DraftLauncherForm: React.FC<DraftLauncherFormProps> = ({
  session,
  onSessionUpdated,
  inheritWorkingDir,
}) => {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const titleInputRef = useRef<HTMLInputElement>(null)
  const { trackEvent } = usePostHogTracking()

  // Core Form State
  const [sessionId, setSessionId] = useState<string | null>(null)
  const [title, setTitle] = useState(session?.title ?? session?.summary ?? '')

  // Title undo/redo history
  const [titleHistory, setTitleHistory] = useState<string[]>([session?.title ?? session?.summary ?? ''])
  const [titleHistoryIndex, setTitleHistoryIndex] = useState(0)
  const isUndoRedoRef = useRef(false)

  // Refs for mutable values to avoid re-render issues
  const titleRef = useRef(title)
  const workingDirectoryRef = useRef(session?.workingDir ?? inheritWorkingDir ?? '')
  const additionalDirectoriesRef = useRef<string[]>(session?.additionalDirectories ?? [])
  const sessionIdRef = useRef<string | null>(null)
  const draftCreatingRef = useRef(false)
  const mcpConfigRef = useRef<MCPConfig | undefined>(undefined)

  // Local Storage State
  // Priority: session's workingDir > inherited from previous session > localStorage
  const [workingDirectory, setWorkingDirectory] = useLocalStorage(
    'draft-working-directory',
    session?.workingDir ?? inheritWorkingDir ?? '',
  )
  const [additionalDirectories, setAdditionalDirectories] = useLocalStorage<string[]>(
    'draft-additional-directories',
    session?.additionalDirectories ?? [],
  )
  const [
    defaultAutoAcceptEditsSetting,
    setDefaultAutoAcceptEditsSetting,
    defaultAutoAcceptEditsSettingChecked,
  ] = useLocalStorage('draft-auto-accept', session?.autoAcceptEdits ?? false)
  const [
    defaultDangerouslyBypassPermissionsSetting,
    setDefaultDangerouslyBypassPermissionsSetting,
    defaultDangerouslyBypassPermissionsSettingChecked,
  ] = useLocalStorage('draft-bypass-permissions', session?.dangerouslySkipPermissions ?? false)
  const [savedBypassTimeout, setSavedBypassTimeout] = useState<number | null>(15)

  // CLI Backend Persistence
  const [cliBackend, setCliBackend] = useLocalStorage<CLIBackend>(
    'draft-cli-backend',
    (session?.cliBackend as CLIBackend) || 'claude',
  )
  const cliBackendRef = useRef<CLIBackend>((session?.cliBackend as CLIBackend) || 'claude')

  // Model/Provider Persistence (via useLocalStorage)
  const [lastUsedModel, setLastUsedModel, lastUsedModelLoaded] = useLocalStorage('draft-last-model', '')
  const [lastUsedProvider, setLastUsedProvider, lastUsedProviderLoaded] = useLocalStorage(
    'draft-last-provider',
    'anthropic',
  )
  const [lastUsedProxyModel, setLastUsedProxyModel, lastUsedProxyModelLoaded] = useLocalStorage(
    'draft-last-proxy-model',
    '',
  )
  const [lastUsedProxyBaseUrl, setLastUsedProxyBaseUrl, lastUsedProxyBaseUrlLoaded] = useLocalStorage(
    'draft-last-proxy-base-url',
    '',
  )

  const [, setAcceptEditsEnabled] = useState(session?.autoAcceptEdits ?? false)
  const [, setDangerouslyBypassPermissionsEnabled] = useState(
    session?.dangerouslySkipPermissions ?? false,
  )

  // Model/Provider State
  const [model, setModel] = useState(session?.model ?? '')

  const [proxyEnabled, setProxyEnabled] = useState(session?.proxyEnabled ?? false)
  const [proxyBaseUrl, setProxyBaseUrl] = useState<string | null>(session?.proxyBaseUrl ?? null)
  const [proxyModelOverride, setProxyModelOverride] = useState<string | null>(
    session?.proxyModelOverride ?? null,
  )
  const [, setProvider] = useState<'anthropic' | 'baseten' | 'openrouter'>(
    session?.proxyBaseUrl
      ? session?.proxyBaseUrl?.includes('baseten.co')
        ? 'baseten'
        : 'openrouter'
      : 'anthropic',
  )

  // MCP Config State
  const [mcpConfig, setMcpConfig] = useState<MCPConfig | undefined>(undefined)

  // Backend health status
  const { health: backendHealth } = useBackendHealth()

  // Backend warning modal state
  const [showBackendWarning, setShowBackendWarning] = useState(false)
  const [pendingBackendSwitch, setPendingBackendSwitch] = useState<CLIBackend | null>(null)

  // Auto-fallback modal state
  const [showAutoFallback, setShowAutoFallback] = useState(false)
  const [autoFallbackInfo, setAutoFallbackInfo] = useState<{
    unavailableBackend: CLIBackend
    availableBackend: CLIBackend
    unavailableReason: string
    availableVersion?: string
  } | null>(null)

  // UI State
  const [isLaunchingDraft, setIsLaunchingDraft] = useState(false)
  const [showDiscardDraftDialog, setShowDiscardDraftDialog] = useState(false)
  const [dangerousSkipPermissionsDialogOpen, setDangerousSkipPermissionsDialogOpen] = useState(false)
  const [showCreateDirectoryDialog, setShowCreateDirectoryDialog] = useState(false)
  const [directoryToCreate, setDirectoryToCreate] = useState<string | null>(null)
  // Sync timer for debouncing updates
  const syncTimerRef = useRef<NodeJS.Timeout | null>(null)
  // Title history timer for debouncing history entries
  const titleHistoryTimerRef = useRef<NodeJS.Timeout | null>(null)

  // Hooks
  const { paths: recentPaths } = useRecentPaths()
  const responseEditor = useStore(state => state.responseEditor)
  const refreshSessions = useStore(state => state.refreshSessions)

  const draftCreatedRef = useRef<boolean>(!!session) // if a session is passed in then the draft has already been created

  // ======== KEEP REFS IN SYNC WITH STATE ========
  useEffect(() => {
    titleRef.current = title
  }, [title])

  useEffect(() => {
    workingDirectoryRef.current = workingDirectory
  }, [workingDirectory])

  useEffect(() => {
    additionalDirectoriesRef.current = additionalDirectories
  }, [additionalDirectories])

  // Sync working directory from session or inherited value when loading
  // This overrides the stale localStorage value with the correct value
  useEffect(() => {
    if (session?.workingDir) {
      // Existing draft: use session's working directory
      setWorkingDirectory(session.workingDir)
      workingDirectoryRef.current = session.workingDir
    } else if (inheritWorkingDir) {
      // New draft created from another session: use inherited working directory
      setWorkingDirectory(inheritWorkingDir)
      workingDirectoryRef.current = inheritWorkingDir
    }

    // Also sync additional directories from session
    if (session?.additionalDirectories) {
      setAdditionalDirectories(session.additionalDirectories)
      additionalDirectoriesRef.current = session.additionalDirectories
    }
  }, [session?.id, inheritWorkingDir]) // Run when session ID or inherited dir changes

  useEffect(() => {
    sessionIdRef.current = sessionId
  }, [sessionId])

  useEffect(() => {
    mcpConfigRef.current = mcpConfig
  }, [mcpConfig])

  useEffect(() => {
    cliBackendRef.current = cliBackend
  }, [cliBackend])

  // ======== NAVIGATION AND INITIAL LOAD ========

  // Handle navigation and focus on mount
  useEffect(() => {
    // Check for session ID in query params
    const draftId = searchParams.get('id')

    // Set sessionId from query param or null
    if (draftId) {
      setSessionId(draftId)
    }

    // Always focus title input on mount
    if (titleInputRef.current) {
      titleInputRef.current.focus()
    }
  }, []) // Run only once on mount

  // Load localStorage values once they're ready
  useEffect(() => {
    // Only apply localStorage values if:
    // 1. We don't have a session (creating new draft)
    // 2. All localStorage values have been loaded
    if (
      !session &&
      lastUsedProviderLoaded &&
      lastUsedProxyModelLoaded &&
      lastUsedProxyBaseUrlLoaded &&
      lastUsedModelLoaded
    ) {
      if (lastUsedProvider === 'anthropic' && lastUsedModel) {
        setModel(lastUsedModel)
        setProvider('anthropic')
        setProxyEnabled(false)
        setProxyBaseUrl(null)
        setProxyModelOverride(null)
      } else if (lastUsedProvider === 'openrouter' && lastUsedProxyModel && lastUsedProxyBaseUrl) {
        setModel('')
        setProvider('openrouter')
        setProxyEnabled(true)
        setProxyBaseUrl(lastUsedProxyBaseUrl)
        setProxyModelOverride(lastUsedProxyModel)
      } else if (lastUsedProvider === 'baseten') {
        // Don't require lastUsedProxyModel - it could be empty
        setModel('')
        setProvider('baseten')
        setProxyEnabled(true)
        setProxyBaseUrl(lastUsedProxyBaseUrl || 'https://inference.baseten.co/v1')
        setProxyModelOverride(lastUsedProxyModel || '')
      }
    }
  }, [
    session,
    lastUsedProvider,
    lastUsedModel,
    lastUsedProxyModel,
    lastUsedProxyBaseUrl,
    lastUsedProviderLoaded,
    lastUsedModelLoaded,
    lastUsedProxyModelLoaded,
    lastUsedProxyBaseUrlLoaded,
  ])

  // if there is no session set the value to the default, otherwise leave it at what the session specifies
  useEffect(() => {
    if (!session && defaultDangerouslyBypassPermissionsSettingChecked) {
      setDangerouslyBypassPermissionsEnabled(defaultDangerouslyBypassPermissionsSetting)
    }
  }, [session, defaultDangerouslyBypassPermissionsSettingChecked])

  useEffect(() => {
    if (!session && defaultDangerouslyBypassPermissionsSettingChecked)
      setAcceptEditsEnabled(defaultAutoAcceptEditsSetting)
  }, [session, defaultAutoAcceptEditsSettingChecked])

  // ======== DRAFT CREATION ========

  // Create draft when user starts typing (title or prompt) - stable callback with refs
  const handleCreateDraft = useCallback(async () => {
    // Check if already creating to prevent race conditions
    if (draftCreatingRef.current || sessionIdRef.current || draftCreatedRef.current) {
      return sessionIdRef.current
    }
    draftCreatingRef.current = true
    draftCreatedRef.current = true

    try {
      const response = await daemonClient.launchSession({
        query: '',
        working_dir: workingDirectoryRef.current,
        mcp_config: mcpConfigRef.current,
        draft: true,
        cli_backend: cliBackendRef.current,
      })

      const newSessionId = response.sessionId
      setSessionId(newSessionId)
      sessionIdRef.current = newSessionId

      // Notify parent that draft was created if callback provided
      if (onSessionUpdated) {
        onSessionUpdated()
      }

      return newSessionId
    } catch (error) {
      logger.error('Failed to create draft:', error)
      draftCreatedRef.current = false
      return null
    } finally {
      draftCreatingRef.current = false
    }
  }, [onSessionUpdated]) // Add onSessionUpdated as dependency

  // Listen for editor changes and trigger draft creation if needed
  useEffect(() => {
    if (responseEditor) {
      const handleEditorUpdate = () => {
        const content = responseEditor.getText()

        // Only trigger if we have content and no session yet
        if (content.trim() && !sessionIdRef.current && !draftCreatingRef.current) {
          handleCreateDraft()
        }
      }

      responseEditor.on('update', handleEditorUpdate)
      return () => {
        responseEditor?.off('update', handleEditorUpdate)
      }
    }
  }, [responseEditor, handleCreateDraft]) // Stable handleCreateDraft as dependency

  // ======== DRAFT UPDATES ========

  // Force immediate sync (for navigation) - uses refs for current values
  const syncImmediately = useCallback(async () => {
    const currentSessionId = sessionIdRef.current

    // Only sync if we have a valid sessionId
    if (!currentSessionId) {
      return
    }

    // Clear any pending timer
    if (syncTimerRef.current) {
      clearTimeout(syncTimerRef.current)
      syncTimerRef.current = null
    }

    try {
      const editorStateJson = responseEditor ? JSON.stringify(responseEditor.getJSON()) : '{}'

      await daemonClient.updateSession(currentSessionId, {
        title: titleRef.current,
        workingDir: workingDirectoryRef.current,
        additionalDirectories: additionalDirectoriesRef.current,
        autoAcceptEdits: defaultAutoAcceptEditsSetting,
        dangerouslySkipPermissions: defaultDangerouslyBypassPermissionsSetting,
        editorState: editorStateJson,
        model,
        proxyEnabled,
        proxyBaseUrl: proxyBaseUrl || undefined,
        proxyModelOverride: proxyModelOverride || undefined,
        cliBackend: cliBackendRef.current,
      })
    } catch (error) {
      logger.error('Failed to sync draft:', error)
    }
  }, [
    // Only depend on values that don't change frequently
    defaultAutoAcceptEditsSetting,
    defaultDangerouslyBypassPermissionsSetting,
    model,
    proxyEnabled,
    proxyBaseUrl,
    proxyModelOverride,
    cliBackend,
    responseEditor,
  ])

  // Sync draft to daemon (debounced) - checks sessionIdRef
  const syncToDaemon = useCallback(() => {
    // Don't sync if we don't have a valid sessionId
    if (!sessionIdRef.current) {
      return
    }

    // Clear any existing timer
    if (syncTimerRef.current) {
      clearTimeout(syncTimerRef.current)
    }

    // Set new timer for debounced sync
    syncTimerRef.current = setTimeout(async () => {
      await syncImmediately()
    }, 500)
  }, [syncImmediately]) // Only depend on stable syncImmediately

  // Watch for changes and trigger sync
  useEffect(() => {
    if (sessionId) syncToDaemon()
  }, [
    sessionId,
    title,
    workingDirectory,
    additionalDirectories,
    defaultAutoAcceptEditsSetting,
    defaultDangerouslyBypassPermissionsSetting,
    model,
    proxyEnabled,
    proxyBaseUrl,
    proxyModelOverride,
    cliBackend,
    // Intentionally omit syncToDaemon to avoid infinite re-renders
  ])

  // ======== RESPONSE EDITOR INTEGRATION ========

  // Handle editor content change from DraftLauncherInput - stable callback
  const handleEditorContentChange = useCallback(async () => {
    const currentSessionId = sessionIdRef.current

    if (!currentSessionId) {
      // Create draft on first content change
      const newSessionId = await handleCreateDraft()
      if (newSessionId) {
        // Sync will happen automatically via the effect
        return
      }
    }

    // If draft exists, trigger sync
    if (currentSessionId) {
      syncToDaemon()
    }
  }, [handleCreateDraft, syncToDaemon])

  // ======== USER INTERACTIONS ========

  // Push a new title to history (debounced to avoid too many entries)
  const pushTitleToHistory = useCallback(
    (newTitle: string) => {
      // Don't push if this is from an undo/redo operation
      if (isUndoRedoRef.current) {
        return
      }

      // Clear any existing timer
      if (titleHistoryTimerRef.current) {
        clearTimeout(titleHistoryTimerRef.current)
      }

      // Debounce the history push to avoid creating an entry for every keystroke
      titleHistoryTimerRef.current = setTimeout(() => {
        setTitleHistory(prev => {
          // Remove any forward history when typing new content
          const newHistory = prev.slice(0, titleHistoryIndex + 1)
          // Only add if different from the last entry
          if (newHistory[newHistory.length - 1] !== newTitle) {
            newHistory.push(newTitle)
            setTitleHistoryIndex(newHistory.length - 1)
          }
          return newHistory
        })
      }, 500)
    },
    [titleHistoryIndex],
  )

  // Handle title undo
  const handleTitleUndo = useCallback(() => {
    if (titleHistoryIndex > 0) {
      isUndoRedoRef.current = true
      const newIndex = titleHistoryIndex - 1
      const previousTitle = titleHistory[newIndex]
      setTitleHistoryIndex(newIndex)
      setTitle(previousTitle)
      titleRef.current = previousTitle
      syncToDaemon()
      // Reset the flag after a brief delay to allow state to settle
      setTimeout(() => {
        isUndoRedoRef.current = false
      }, 0)
    }
  }, [titleHistoryIndex, titleHistory, syncToDaemon])

  // Handle title redo
  const handleTitleRedo = useCallback(() => {
    if (titleHistoryIndex < titleHistory.length - 1) {
      isUndoRedoRef.current = true
      const newIndex = titleHistoryIndex + 1
      const nextTitle = titleHistory[newIndex]
      setTitleHistoryIndex(newIndex)
      setTitle(nextTitle)
      titleRef.current = nextTitle
      syncToDaemon()
      // Reset the flag after a brief delay to allow state to settle
      setTimeout(() => {
        isUndoRedoRef.current = false
      }, 0)
    }
  }, [titleHistoryIndex, titleHistory, syncToDaemon])

  // Handle title change - trigger draft creation or sync
  const handleTitleChange = useCallback(
    (e: React.ChangeEvent<HTMLInputElement>) => {
      const newTitle = e.target.value
      setTitle(newTitle)
      titleRef.current = newTitle

      // Push to history (debounced)
      pushTitleToHistory(newTitle)

      if (newTitle.trim() && !sessionIdRef.current) {
        handleCreateDraft()
      } else if (sessionIdRef.current) {
        syncToDaemon()
      }
    },
    [handleCreateDraft, syncToDaemon, pushTitleToHistory],
  )

  // Handle working directory change - trigger draft creation or sync
  const handleWorkingDirectoryChange = useCallback(
    (value: string) => {
      setWorkingDirectory(value)
      workingDirectoryRef.current = value

      if (!sessionIdRef.current && value.trim()) {
        handleCreateDraft()
      } else if (sessionIdRef.current) {
        syncToDaemon()
      }
    },
    [setWorkingDirectory, handleCreateDraft, syncToDaemon],
  )

  // Handle additional directories change - trigger draft creation or sync
  const handleAdditionalDirectoriesChange = useCallback(
    (dirs: string[]) => {
      setAdditionalDirectories(dirs)
      additionalDirectoriesRef.current = dirs

      if (!sessionIdRef.current && dirs.length > 0) {
        handleCreateDraft()
      } else if (sessionIdRef.current) {
        syncToDaemon()
      }
    },
    [setAdditionalDirectories, handleCreateDraft, syncToDaemon],
  )

  // Apply CLI backend change (extracted from handleCliBackendChange for warning modal)
  const applyCliBackendChange = useCallback(
    (value: CLIBackend) => {
      setCliBackend(value)
      cliBackendRef.current = value

      // Reset model when switching backends
      if (value === 'gemini') {
        setModel('')
        setProxyEnabled(false)
        setProxyBaseUrl(null)
        setProxyModelOverride(null)
      }

      if (!sessionIdRef.current && value) {
        handleCreateDraft()
      } else if (sessionIdRef.current) {
        syncToDaemon()
      }
    },
    [setCliBackend, handleCreateDraft, syncToDaemon],
  )

  // Handle CLI backend change
  const handleCliBackendChange = useCallback(
    (value: CLIBackend) => {
      // Only warn when CHANGING backends (not initial selection or same value)
      if (value !== cliBackend) {
        // Check localStorage suppression
        const suppressed = localStorage.getItem('suppress-backend-warning') === 'true'
        if (!suppressed) {
          setPendingBackendSwitch(value)
          setShowBackendWarning(true)
          return // Don't apply yet - wait for modal confirmation
        }
      }

      // Apply the change (original logic)
      applyCliBackendChange(value)
    },
    [cliBackend, applyCliBackendChange],
  )

  // Handle backend warning modal confirmation
  const handleBackendWarningConfirm = useCallback(() => {
    setShowBackendWarning(false)
    if (pendingBackendSwitch) {
      applyCliBackendChange(pendingBackendSwitch)
      setPendingBackendSwitch(null)
    }
  }, [pendingBackendSwitch, applyCliBackendChange])

  // Handle backend warning modal cancel
  const handleBackendWarningCancel = useCallback(() => {
    setShowBackendWarning(false)
    setPendingBackendSwitch(null)
  }, [])

  // Handle model/provider changes
  const handleModelChange = useCallback(
    (config: {
      model?: string
      proxyEnabled: boolean
      proxyBaseUrl?: string
      proxyModelOverride?: string
      provider: 'anthropic' | 'openrouter' | 'baseten'
    }) => {
      // Update local state with new configuration
      setModel(config.model || '')
      setProxyEnabled(config.proxyEnabled)
      setProxyBaseUrl(config.proxyBaseUrl || null)
      setProxyModelOverride(config.proxyModelOverride || null)
      setProvider(config.provider)

      // Save current configuration to localStorage for next draft
      if (config.provider === 'anthropic') {
        setLastUsedProvider('anthropic')
        setLastUsedModel(config.model || '')
        setLastUsedProxyModel('')
        setLastUsedProxyBaseUrl('')
      } else if (config.provider === 'openrouter') {
        setLastUsedProvider('openrouter')
        setLastUsedModel('')
        setLastUsedProxyModel(config.proxyModelOverride || '')
        setLastUsedProxyBaseUrl('https://openrouter.ai/api/v1')
      } else if (config.provider === 'baseten') {
        setLastUsedProvider('baseten')
        setLastUsedModel('')
        setLastUsedProxyModel(config.proxyModelOverride || '')
        setLastUsedProxyBaseUrl('https://inference.baseten.co/v1')
      }

      if (onSessionUpdated) {
        onSessionUpdated()
      }
    },
    [
      setLastUsedProvider,
      setLastUsedModel,
      setLastUsedProxyModel,
      setLastUsedProxyBaseUrl,
      onSessionUpdated,
    ],
  )

  // Handle launching a draft session
  const handleLaunchDraft = useCallback(
    async (
      settings: { autoAcceptEdits: boolean; dangerouslySkipPermissions: boolean },
      createDirectoryIfNotExists = false,
    ) => {
      if (isLaunchingDraft) return

      // Validate that we have a session
      if (!sessionId) {
        toast.error('No draft session to launch')
        return
      }

      const workingDir = workingDirectory
      if (!workingDir) {
        toast.error('Please select a working directory', {
          description: 'You must choose a directory before launching the session',
        })
        return
      }

      // Get the current prompt directly from the store's responseEditor
      const storeState = useStore.getState()
      const currentPrompt = storeState.responseEditor?.getText() || ''

      if (!currentPrompt.trim()) {
        toast.error('Please enter a prompt before launching')
        return
      }

      try {
        setIsLaunchingDraft(true)

        // Prepare update payload with all necessary settings
        const updatePayload: any = {
          additionalDirectories: additionalDirectoriesRef.current,
          autoAcceptEdits: settings.autoAcceptEdits,
          dangerouslySkipPermissions: settings.dangerouslySkipPermissions,
          dangerouslySkipPermissionsTimeoutMs: savedBypassTimeout
            ? savedBypassTimeout * 60 * 1000
            : undefined, // Convert minutes to milliseconds
        }

        // If using Baseten, include the API key from localStorage
        if (proxyEnabled && proxyBaseUrl && proxyBaseUrl.includes('baseten.co')) {
          const basetenApiKey = localStorage.getItem('humanlayer-baseten-api-key')
          if (basetenApiKey) {
            updatePayload.proxyApiKey = basetenApiKey
          }
        }

        // If using OpenRouter, include the API key from localStorage
        if (proxyEnabled && proxyBaseUrl && proxyBaseUrl.includes('openrouter.ai')) {
          const openrouterApiKey = localStorage.getItem('humanlayer-openrouter-api-key')
          if (openrouterApiKey) {
            updatePayload.proxyApiKey = openrouterApiKey
          }
        }

        // Apply the settings to the draft session before launching
        await daemonClient.updateSession(sessionId, updatePayload)

        // Launch the draft session with the prompt
        await daemonClient.launchDraftSession(sessionId, currentPrompt, createDirectoryIfNotExists)

        // Track session creation event (from draft)
        trackEvent(POSTHOG_EVENTS.SESSION_CREATED, {
          model: model || proxyModelOverride || undefined,
          provider: proxyEnabled
            ? proxyBaseUrl?.includes('baseten')
              ? 'baseten'
              : 'openrouter'
            : 'anthropic',
          from_draft: true,
        })

        // Store working directory in localStorage
        localStorage.setItem('humanlayer-last-working-dir', workingDir)

        // Clear the input after successful launch
        storeState.responseEditor?.commands.setContent('')
        localStorage.removeItem(`response-input.${sessionId}`)
        localStorage.removeItem('draft-additional-directories')

        // Refresh sessions to update the session list, set view mode to 'normal'
        await storeState.refreshSessions()
        await storeState.setViewMode(ViewMode.Normal)

        // Navigate directly to the launched session
        navigate(`/sessions/${sessionId}`)
      } catch (error: any) {
        // Check if it's a 422 directory not found error
        if (error.status === 422 && error.data?.error === 'directory_not_found') {
          setDirectoryToCreate(error.data.path)
          setShowCreateDirectoryDialog(true)
          setIsLaunchingDraft(false)
          return // Don't show error toast, let user decide via dialog
        }

        // Check for structured launch errors (400 with category code)
        if (error.status === 400 && error.data?.error) {
          const errDetail = error.data.error
          const category = errDetail.code as string
          const recovery = errDetail.details?.recovery as string | undefined

          // Build actionable toast based on category
          let title = 'Failed to launch session'
          let description = errDetail.message || 'Unknown launch error'
          let duration = 5000

          switch (category) {
            case 'binary_not_found': {
              // Check if alternative backend is available for auto-fallback
              const currentBackend = cliBackendRef.current
              const alternativeBackend: CLIBackend = currentBackend === 'claude' ? 'gemini' : 'claude'
              const altHealth = alternativeBackend === 'claude' ? backendHealth.claude : backendHealth.gemini

              if (altHealth?.available) {
                // Show auto-fallback modal instead of just a toast
                setAutoFallbackInfo({
                  unavailableBackend: currentBackend,
                  availableBackend: alternativeBackend,
                  unavailableReason: recovery || errDetail.message || `${currentBackend} binary not found`,
                  availableVersion: altHealth.version ?? undefined,
                })
                setShowAutoFallback(true)
                setIsLaunchingDraft(false)
                return // Don't show toast - modal handles communication
              }

              // No alternative available - show toast as before
              title = 'CLI binary not found'
              description = recovery || errDetail.message
              duration = 10000
              break
            }
            case 'permission_denied':
              title = 'Permission denied'
              description = recovery || errDetail.message
              duration = 8000
              break
            case 'start_failed':
              title = 'Failed to start CLI'
              description = recovery || errDetail.message
              break
            case 'config_invalid':
              title = 'Invalid configuration'
              description = recovery || errDetail.message
              break
          }

          toast.error(title, {
            description,
            duration,
            closeButton: true,
          })
          setIsLaunchingDraft(false)
          return
        }

        // Other errors
        toast.error('Failed to launch draft session', {
          description: await formatError(error),
        })
        setIsLaunchingDraft(false)
      }
    },
    [
      sessionId,
      workingDirectory,
      isLaunchingDraft,
      navigate,
      savedBypassTimeout,
      trackEvent,
      model,
      proxyModelOverride,
      proxyEnabled,
      proxyBaseUrl,
      backendHealth,
    ],
  )

  // Handle auto-fallback modal - switch backend and retry
  const handleAutoFallbackSwitch = useCallback(() => {
    setShowAutoFallback(false)
    if (autoFallbackInfo) {
      // Switch backend and retry launch
      applyCliBackendChange(autoFallbackInfo.availableBackend)

      // Small delay to allow state to settle, then retry
      setTimeout(() => {
        handleLaunchDraft({
          autoAcceptEdits: defaultAutoAcceptEditsSetting,
          dangerouslySkipPermissions: defaultDangerouslyBypassPermissionsSetting,
        })
      }, 100)
    }
    setAutoFallbackInfo(null)
  }, [autoFallbackInfo, applyCliBackendChange, handleLaunchDraft, defaultAutoAcceptEditsSetting, defaultDangerouslyBypassPermissionsSetting])

  // Handle auto-fallback modal cancel
  const handleAutoFallbackCancel = useCallback(() => {
    setShowAutoFallback(false)
    setAutoFallbackInfo(null)
  }, [])

  // Handle discard draft
  const handleDiscardDraft = useCallback(async () => {
    // Get the current prompt directly from the store's responseEditor
    const currentPrompt = useStore.getState().responseEditor?.getText() || ''

    // Check if there's any content
    const hasContent = title.trim() !== '' || currentPrompt.trim() !== ''
    if (hasContent) {
      setShowDiscardDraftDialog(true)
    } else {
      // Track draft launcher exited event (no content to save)
      trackEvent(POSTHOG_EVENTS.DRAFT_LAUNCHER_EXITED, {})
      // Refresh sessions before navigating back
      await refreshSessions()
      navigate(-1)
    }
  }, [navigate, title, refreshSessions, trackEvent])

  const confirmDiscardDraft = useCallback(async () => {
    try {
      if (sessionId) {
        await daemonClient.deleteDraftSession(sessionId)

        // Track draft deletion event
        trackEvent(POSTHOG_EVENTS.DRAFT_DELETED, {
          had_content: true, // We know there was content if this confirmation was triggered
          lifetime_seconds: session?.createdAt
            ? Math.floor((Date.now() - new Date(session.createdAt).getTime()) / 1000)
            : undefined,
        })

        // Also track draft launcher exited (user chose to discard and exit)
        trackEvent(POSTHOG_EVENTS.DRAFT_LAUNCHER_EXITED, {})

        localStorage.removeItem(`response-input.${sessionId}`)
        await refreshSessions()
      }
      navigate(-1)
    } catch (error) {
      toast.error('Failed to discard draft', {
        description: error instanceof Error ? error.message : 'Unknown error',
      })
    }
  }, [sessionId, navigate, refreshSessions, trackEvent, session?.createdAt])

  // Handle toggling auto-accept
  const handleToggleAutoAccept = useCallback(() => {
    const newValue = !defaultAutoAcceptEditsSetting
    setAcceptEditsEnabled(newValue)
    setDefaultAutoAcceptEditsSetting(newValue)
  }, [defaultAutoAcceptEditsSetting, setDefaultAutoAcceptEditsSetting])

  // Handle toggling bypass permissions
  const handleToggleBypass = useCallback(() => {
    if (defaultDangerouslyBypassPermissionsSetting) {
      setDangerousSkipPermissionsDialogOpen(false)
      setDefaultDangerouslyBypassPermissionsSetting(false)
      setSavedBypassTimeout(null) // Clear timeout when disabling
    } else {
      setDangerousSkipPermissionsDialogOpen(true)
    }
  }, [defaultDangerouslyBypassPermissionsSetting, setDefaultDangerouslyBypassPermissionsSetting])

  // Handle bypass dialog confirmation
  const handleDangerousSkipPermissionsConfirm = useCallback(
    async (timeoutMinutes: number | null) => {
      setDefaultDangerouslyBypassPermissionsSetting(true)
      setSavedBypassTimeout(timeoutMinutes)
      setDangerousSkipPermissionsDialogOpen(false)
    },
    [setDefaultDangerouslyBypassPermissionsSetting],
  )

  // Handle directory creation confirmation - retry launch with directory creation enabled
  const handleConfirmCreateDirectory = useCallback(() => {
    setShowCreateDirectoryDialog(false)
    setDirectoryToCreate(null)
    // Retry the launch with the same settings but directory creation enabled
    handleLaunchDraft(
      {
        autoAcceptEdits: defaultAutoAcceptEditsSetting,
        dangerouslySkipPermissions: defaultDangerouslyBypassPermissionsSetting,
      },
      true, // createDirectoryIfNotExists
    )
  }, [handleLaunchDraft, defaultAutoAcceptEditsSetting, defaultDangerouslyBypassPermissionsSetting])

  // ======== HOTKEYS ========

  // Escape key handler
  useHotkeys(
    'escape',
    async () => {
      if (responseEditor?.isFocused) {
        responseEditor.commands.blur()
        return
      }

      const activeElement = document.activeElement
      const isFormElementFocused =
        activeElement?.tagName === 'INPUT' ||
        activeElement?.tagName === 'TEXTAREA' ||
        activeElement?.tagName === 'SELECT'

      if (isFormElementFocused && activeElement instanceof HTMLElement) {
        activeElement.blur()
        return
      }

      // Sync immediately before navigating away
      await syncImmediately()
      // Refresh sessions to ensure the draft list is up to date
      await refreshSessions()
      navigate(-1)
    },
    {
      scopes: [HOTKEY_SCOPES.DRAFT_LAUNCHER],
      enableOnFormTags: true,
    },
    [responseEditor, navigate, syncImmediately, refreshSessions],
  )

  // Enter key to refocus the prompt input
  useHotkeys(
    'enter',
    e => {
      const activeElement = document.activeElement
      const isInputFocused =
        activeElement?.tagName === 'INPUT' ||
        activeElement?.tagName === 'TEXTAREA' ||
        activeElement?.getAttribute('contenteditable') === 'true'

      if (!isInputFocused && responseEditor && !responseEditor.isFocused) {
        e.preventDefault()
        responseEditor.commands.focus()
      }
    },
    {
      scopes: [HOTKEY_SCOPES.DRAFT_LAUNCHER],
      enableOnFormTags: false,
      enableOnContentEditable: false,
    },
    [responseEditor],
  )

  // 'e' key to discard draft
  useHotkeys(
    'e',
    e => {
      e.preventDefault()
      handleDiscardDraft()
    },
    {
      scopes: [HOTKEY_SCOPES.DRAFT_LAUNCHER],
      enableOnFormTags: false,
      enableOnContentEditable: false,
    },
    [handleDiscardDraft],
  )

  // Shift+R to focus title
  useHotkeys(
    'shift+r',
    e => {
      e.preventDefault()
      if (titleInputRef.current) {
        titleInputRef.current.focus()
      }
    },
    {
      scopes: [HOTKEY_SCOPES.DRAFT_LAUNCHER],
      enableOnFormTags: false,
      enableOnContentEditable: false,
    },
  )

  // Alt+A / Option+A to toggle auto-accept
  useHotkeys(
    'alt+a, option+a',
    e => {
      e.preventDefault()
      handleToggleAutoAccept()
    },
    {
      enableOnFormTags: ['INPUT', 'TEXTAREA', 'SELECT'],
      enableOnContentEditable: true,
      scopes: [HOTKEY_SCOPES.DRAFT_LAUNCHER],
    },
    [handleToggleAutoAccept],
  )

  // Alt+Y / Option+Y to toggle bypass permissions
  useHotkeys(
    'alt+y, option+y',
    e => {
      e.preventDefault()
      handleToggleBypass()
    },
    {
      enableOnFormTags: ['INPUT', 'TEXTAREA', 'SELECT'],
      enableOnContentEditable: true,
      scopes: [HOTKEY_SCOPES.DRAFT_LAUNCHER],
    },
    [handleToggleBypass],
  )

  // Create a session for DraftLauncherInput, always using local draft state
  // as the source of truth for draft-specific fields (cliBackend, model, proxy)
  const displaySession = session
    ? {
        ...session,
        cliBackend: cliBackend,
        model: model,
        proxyEnabled: proxyEnabled,
        proxyBaseUrl: proxyBaseUrl ?? undefined,
        proxyModelOverride: proxyModelOverride ?? undefined,
      }
    : ({
        id: sessionId || null,
        status: 'draft' as any,
        query: '',
        summary: '',
        title: title,
        createdAt: new Date(),
        lastActivityAt: new Date(),
        runId: '',
        workingDir: workingDirectory,
        model: model,
        proxyEnabled: proxyEnabled,
        proxyBaseUrl: proxyBaseUrl,
        proxyModelOverride: proxyModelOverride,
        autoAcceptEdits: defaultAutoAcceptEditsSetting,
        dangerouslySkipPermissions: defaultDangerouslyBypassPermissionsSetting,
        cliBackend: cliBackend,
      } as Session)

  return (
    <HotkeyScopeBoundary scope={HOTKEY_SCOPES.DRAFT_LAUNCHER} componentName="DraftLauncherForm">
      <div className="flex flex-col h-full">
        {/* Title and Directory Selection */}
        <div className="px-2">
          <div className="mb-2">
            <Label className="text-xs mb-1 uppercase tracking-wider text-muted-foreground">
              <TextSearch className="h-3 w-3 inline-block mr-1" /> title
            </Label>
            <Input
              ref={titleInputRef}
              placeholder="Describe this session..."
              className="mt-1"
              value={title}
              onChange={handleTitleChange}
              onKeyDown={e => {
                const key = e.key.toLowerCase()
                // Handle undo (Cmd/Ctrl+Z)
                if ((e.metaKey || e.ctrlKey) && key === 'z' && !e.shiftKey) {
                  e.preventDefault()
                  handleTitleUndo()
                }
                // Handle redo (Cmd/Ctrl+Shift+Z or Cmd/Ctrl+Y)
                if ((e.metaKey || e.ctrlKey) && ((key === 'z' && e.shiftKey) || key === 'y')) {
                  e.preventDefault()
                  handleTitleRedo()
                }
              }}
            />
          </div>

          <div className="mb-2">
            <Label className="text-xs mb-1 uppercase tracking-wider text-muted-foreground">
              <FolderOpen className="h-3 w-3 inline-block mr-1" /> working directory
            </Label>
            <SearchInput
              placeholder="Select a directory to work in..."
              className="mt-1"
              recentDirectories={recentPaths}
              value={workingDirectory}
              onChange={handleWorkingDirectoryChange}
              onSubmit={value => {
                if (value) {
                  handleWorkingDirectoryChange(value)
                }
              }}
            />
          </div>

          <div className="mb-2">
            <MultiDirectoryInput
              directories={additionalDirectories}
              onDirectoriesChange={handleAdditionalDirectoriesChange}
              recentDirectories={recentPaths}
            />
          </div>

          {/* CLI Backend Selection */}
          <div className="mb-2">
            <Label className="text-xs mb-1 uppercase tracking-wider text-muted-foreground">
              <Terminal className="h-3 w-3 inline-block mr-1" /> cli backend
            </Label>
            <Select value={cliBackend} onValueChange={v => handleCliBackendChange(v as CLIBackend)}>
              <SelectTrigger className="mt-1 w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="claude">
                  <div className="flex items-center gap-2">
                    <span>Claude Code</span>
                    {backendHealth.claude?.available === false && (
                      <XCircle className="h-3.5 w-3.5 text-destructive" />
                    )}
                  </div>
                </SelectItem>
                <SelectItem value="gemini">
                  <div className="flex items-center gap-2">
                    <span>Gemini CLI</span>
                    {backendHealth.gemini?.available === false && (
                      <XCircle className="h-3.5 w-3.5 text-destructive" />
                    )}
                  </div>
                </SelectItem>
              </SelectContent>
            </Select>
            {/* Inline status message for unavailable backend */}
            {cliBackend === 'claude' && backendHealth.claude?.available === false && (
              <div className="flex items-center gap-1.5 text-destructive text-xs mt-1">
                <AlertCircle className="h-3 w-3 flex-shrink-0" />
                <span>Claude binary not found. Install from claude.ai/code or switch to Gemini.</span>
              </div>
            )}
            {cliBackend === 'gemini' && backendHealth.gemini?.available === false && (
              <div className="flex items-center gap-1.5 text-destructive text-xs mt-1">
                <AlertCircle className="h-3 w-3 flex-shrink-0" />
                <span>Gemini CLI not found. Install with: npm install -g @google/gemini-cli</span>
              </div>
            )}
          </div>

          {/* MCP Server Selection */}
          <div className="mb-2">
            <MCPServerSelector
              onConfigChange={useCallback((config: MCPConfig | undefined) => {
                setMcpConfig(config)
                mcpConfigRef.current = config
                // Note: MCP config sync to daemon would require updateSession to support mcp_config
                // For now, MCP config is set when draft is created or when session is launched
              }, [])}
            />
          </div>

          {/* Draft Launcher Input */}
          <DraftLauncherInput
            session={displaySession}
            workingDirectoryRef={workingDirectoryRef}
            onLaunchDraft={handleLaunchDraft}
            onDiscardDraft={handleDiscardDraft}
            isLaunchingDraft={isLaunchingDraft}
            onModelChange={handleModelChange}
            onToggleAutoAccept={handleToggleAutoAccept}
            onToggleBypass={handleToggleBypass}
            dangerouslyBypassPermissionsEnabled={defaultDangerouslyBypassPermissionsSetting}
            autoAcceptEditsEnabled={defaultAutoAcceptEditsSetting}
            onContentChange={handleEditorContentChange}
          />
        </div>

        {/* Empty space to push content to top */}
        <div className="flex-1" />

        {/* Status indicator */}
        {sessionId &&
          (title.trim() !== '' || useStore.getState().responseEditor?.getText().trim() !== '') && (
            <div className="px-2 pb-2">
              <span className="text-xs text-muted-foreground">Draft saved • ID: {sessionId}</span>
            </div>
          )}

        {/* Discard Draft Dialog */}
        <DiscardDraftDialog
          open={showDiscardDraftDialog}
          onConfirm={confirmDiscardDraft}
          onCancel={() => setShowDiscardDraftDialog(false)}
        />

        {/* Dangerously Skip Permissions Dialog */}
        <DangerouslySkipPermissionsDialog
          open={dangerousSkipPermissionsDialogOpen}
          onOpenChange={setDangerousSkipPermissionsDialogOpen}
          onConfirm={handleDangerousSkipPermissionsConfirm}
        />

        {/* Create Directory Dialog */}
        <CreateDirectoryDialog
          open={showCreateDirectoryDialog}
          directoryPath={directoryToCreate}
          onConfirm={handleConfirmCreateDirectory}
          onCancel={() => {
            setShowCreateDirectoryDialog(false)
            setDirectoryToCreate(null)
          }}
        />

        {/* Backend Warning Modal */}
        <BackendWarningModal
          open={showBackendWarning}
          fromBackend={cliBackend}
          toBackend={pendingBackendSwitch || cliBackend}
          onConfirm={handleBackendWarningConfirm}
          onCancel={handleBackendWarningCancel}
        />

        {/* Auto-Fallback Modal */}
        {autoFallbackInfo && (
          <AutoFallbackModal
            open={showAutoFallback}
            unavailableBackend={autoFallbackInfo.unavailableBackend}
            availableBackend={autoFallbackInfo.availableBackend}
            unavailableReason={autoFallbackInfo.unavailableReason}
            availableVersion={autoFallbackInfo.availableVersion}
            onSwitchBackend={handleAutoFallbackSwitch}
            onCancel={handleAutoFallbackCancel}
          />
        )}
      </div>
    </HotkeyScopeBoundary>
  )
}
