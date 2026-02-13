import { useState, useEffect, useCallback } from 'react'
import { daemonClient } from '@/lib/daemon'
import { logger } from '@/lib/logging'

interface BackendHealthState {
  claude: { available: boolean; version?: string; error?: string } | null
  gemini: { available: boolean; version?: string; error?: string } | null
  status: 'ok' | 'degraded' | 'unavailable' | null
  loading: boolean
}

export function useBackendHealth(): {
  health: BackendHealthState
  refreshHealth: () => Promise<void>
} {
  const [health, setHealth] = useState<BackendHealthState>({
    claude: null,
    gemini: null,
    status: null,
    loading: true,
  })

  const refreshHealth = useCallback(async () => {
    try {
      const response = await daemonClient.health()

      // Extract backend health from dependencies
      const claudeHealth = response.dependencies?.claude
      const geminiHealth = response.dependencies?.gemini

      setHealth({
        claude: claudeHealth ? {
          available: claudeHealth.available,
          version: claudeHealth.version,
          error: claudeHealth.error,
        } : null,
        gemini: geminiHealth ? {
          available: geminiHealth.available,
          version: geminiHealth.version,
          error: geminiHealth.error,
        } : null,
        status: response.status,
        loading: false,
      })
    } catch (err) {
      // Daemon unreachable - set all to null
      logger.error('Failed to fetch backend health:', err)
      setHealth({
        claude: null,
        gemini: null,
        status: null,
        loading: false,
      })
    }
  }, [])

  // Initial fetch on mount
  useEffect(() => {
    refreshHealth()
  }, [refreshHealth])

  // Poll at 60-second intervals (server caches at 10s TTL)
  useEffect(() => {
    const interval = setInterval(refreshHealth, 60000)
    return () => clearInterval(interval)
  }, [refreshHealth])

  return {
    health,
    refreshHealth,
  }
}
