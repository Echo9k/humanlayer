import React, { useState } from 'react'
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

interface BackendWarningModalProps {
  open: boolean
  fromBackend: 'claude' | 'gemini'
  toBackend: 'claude' | 'gemini'
  onConfirm: () => void
  onCancel: () => void
}

export const BackendWarningModal: React.FC<BackendWarningModalProps> = ({
  open,
  toBackend,
  onConfirm,
  onCancel,
}) => {
  const isMac = navigator.platform.includes('Mac')
  const [dontShowAgain, setDontShowAgain] = useState(false)

  const handleConfirm = () => {
    if (dontShowAgain) {
      localStorage.setItem('suppress-backend-warning', 'true')
    }
    onConfirm()
  }

  useHotkeys(
    'mod+enter',
    () => {
      if (open) {
        handleConfirm()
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

  const backendLabel = toBackend === 'gemini' ? 'Gemini CLI' : 'Claude Code'

  return (
    <HotkeyScopeBoundary
      scope={HOTKEY_SCOPES.BACKEND_WARNING}
      isActive={open}
      rootScopeDisabled={true}
      componentName="BackendWarningModal"
    >
      <Dialog open={open} onOpenChange={onCancel}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Switch to {backendLabel}?</DialogTitle>
            <DialogDescription className="space-y-3">
              <div>Backends have different capabilities. Switching may affect:</div>
              <ul className="list-disc pl-5 space-y-1">
                <li>Tool support and function calling behavior</li>
                <li>Prompt interpretation and response style</li>
                <li>Model-specific features and limitations</li>
              </ul>
            </DialogDescription>
          </DialogHeader>
          <div className="flex items-center gap-2">
            <input
              type="checkbox"
              id="dont-show-again"
              checked={dontShowAgain}
              onChange={(e) => setDontShowAgain(e.target.checked)}
            />
            <label htmlFor="dont-show-again" className="text-sm text-muted-foreground cursor-pointer">
              Don't show this again
            </label>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={onCancel}>
              Cancel
              <kbd className="ml-1 px-1 py-0.5 text-xs bg-muted/50 rounded">Esc</kbd>
            </Button>
            <Button variant="default" onClick={handleConfirm}>
              Continue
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
