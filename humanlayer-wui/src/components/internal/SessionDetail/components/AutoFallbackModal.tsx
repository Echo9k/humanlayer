import React from 'react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { useHotkeys } from 'react-hotkeys-hook'
import { HotkeyScopeBoundary } from '@/components/HotkeyScopeBoundary'
import { HOTKEY_SCOPES } from '@/hooks/hotkeys/scopes'
import { AlertCircle, CheckCircle } from 'lucide-react'

interface AutoFallbackModalProps {
  open: boolean
  unavailableBackend: 'claude' | 'gemini'
  availableBackend: 'claude' | 'gemini'
  unavailableReason: string
  availableVersion?: string
  onSwitchBackend: () => void
  onCancel: () => void
}

export const AutoFallbackModal: React.FC<AutoFallbackModalProps> = ({
  open,
  unavailableBackend,
  availableBackend,
  unavailableReason,
  availableVersion,
  onSwitchBackend,
  onCancel,
}) => {
  const isMac = navigator.platform.includes('Mac')
  const backendLabel = availableBackend === 'gemini' ? 'Gemini CLI' : 'Claude Code'
  const unavailableLabel = unavailableBackend === 'claude' ? 'Claude' : 'Gemini'

  useHotkeys(
    'mod+enter',
    () => {
      if (open) {
        onSwitchBackend()
      }
    },
    { enabled: open, enableOnFormTags: true },
  )

  useHotkeys(
    'escape',
    ev => {
      ev.preventDefault()
      ev.stopPropagation()
      onCancel()
    },
    { enabled: open, enableOnFormTags: true, preventDefault: true },
  )

  return (
    <HotkeyScopeBoundary
      scope={HOTKEY_SCOPES.AUTO_FALLBACK}
      isActive={open}
      rootScopeDisabled={true}
      componentName="AutoFallbackModal"
    >
      <Dialog open={open} onOpenChange={onCancel}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <AlertCircle className="h-5 w-5 text-destructive" />
              {unavailableLabel} Not Available
            </DialogTitle>
            <DialogDescription>{unavailableReason}</DialogDescription>
          </DialogHeader>

          <div className="bg-muted/50 p-4 rounded-md space-y-2">
            <div className="flex items-center gap-2">
              <CheckCircle className="h-4 w-4 text-green-500" />
              <span className="font-medium">{backendLabel} is available</span>
            </div>
            {availableVersion && (
              <div className="text-sm text-muted-foreground ml-6">
                Version: {availableVersion}
              </div>
            )}
            <div className="text-sm text-muted-foreground ml-6">
              Would you like to try {backendLabel} instead?
            </div>
          </div>

          <div className="text-sm text-muted-foreground space-y-1">
            <div className="font-medium">Note: Backends have different capabilities</div>
            <ul className="list-disc pl-5 space-y-1">
              <li>Tool support and function calling behavior</li>
              <li>Prompt interpretation and response style</li>
              <li>Model-specific features and limitations</li>
            </ul>
          </div>

          <DialogFooter>
            <Button variant="outline" onClick={onCancel}>
              Cancel
              <kbd className="ml-1 px-1 py-0.5 text-xs bg-muted/50 rounded">Esc</kbd>
            </Button>
            <Button variant="default" onClick={onSwitchBackend}>
              Try {backendLabel}
              <kbd className="ml-1 px-1 py-0.5 text-xs bg-muted/50 rounded">
                {isMac ? '⌘+Enter' : 'Ctrl+Enter'}
              </kbd>
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </HotkeyScopeBoundary>
  )
}
