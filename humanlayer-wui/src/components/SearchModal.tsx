import { useState, useEffect, useCallback } from 'react'
import { useNavigate } from 'react-router-dom'
import { useHotkeys } from 'react-hotkeys-hook'
import Highlighter from 'react-highlight-words'
import { formatDistanceToNow } from 'date-fns'
import { Clock, Pin } from 'lucide-react'
import {
  CommandDialog,
  CommandInput,
  CommandList,
  CommandEmpty,
  CommandGroup,
  CommandItem,
} from '@/components/ui/command'
import { useStore } from '@/AppStore'
import { daemonClient } from '@/lib/daemon'
import { useDebounce } from '@/hooks/useDebounce'
import { HOTKEY_SCOPES } from '@/hooks/hotkeys/scopes'
import type { SearchResult } from '@/lib/daemon/types'

const RECENT_SEARCHES_KEY = 'codelayer:recent-searches'
const MAX_RECENT_SEARCHES = 10

interface RecentSearch {
  query: string
  timestamp: number
}

export function SearchModal() {
  const navigate = useNavigate()
  const isSearchModalOpen = useStore(state => state.isSearchModalOpen)
  const setSearchModalOpen = useStore(state => state.setSearchModalOpen)
  const clearActiveSessionDetail = useStore(state => state.clearActiveSessionDetail)

  const [query, setQuery] = useState('')
  const [results, setResults] = useState<SearchResult[]>([])
  const [isLoading, setIsLoading] = useState(false)
  const [recentSearches, setRecentSearches] = useState<RecentSearch[]>([])

  const debouncedQuery = useDebounce(query, 150)

  // Load recent searches on mount
  useEffect(() => {
    try {
      const stored = localStorage.getItem(RECENT_SEARCHES_KEY)
      if (stored) {
        const parsed = JSON.parse(stored) as RecentSearch[]
        setRecentSearches(parsed)
      }
    } catch (error) {
      console.error('Failed to load recent searches:', error)
    }
  }, [])

  // Save recent search
  const saveRecentSearch = useCallback((searchQuery: string) => {
    if (!searchQuery.trim()) return

    setRecentSearches(prev => {
      // Remove duplicates and add new search at the beginning
      const filtered = prev.filter(s => s.query !== searchQuery)
      const newSearches = [{ query: searchQuery, timestamp: Date.now() }, ...filtered].slice(
        0,
        MAX_RECENT_SEARCHES,
      )

      // Persist to localStorage
      try {
        localStorage.setItem(RECENT_SEARCHES_KEY, JSON.stringify(newSearches))
      } catch (error) {
        console.error('Failed to save recent searches:', error)
      }

      return newSearches
    })
  }, [])

  // Perform FTS5 search
  useEffect(() => {
    if (!debouncedQuery.trim()) {
      setResults([])
      setIsLoading(false)
      return
    }

    const searchSessions = async () => {
      setIsLoading(true)
      try {
        const response = await daemonClient.searchSessionsFTS(debouncedQuery, 20)
        setResults(response.results)
      } catch (error) {
        console.error('Search failed:', error)
        setResults([])
      } finally {
        setIsLoading(false)
      }
    }

    searchSessions()
  }, [debouncedQuery])

  // Handle result selection
  const handleSelectResult = useCallback(
    (result: SearchResult) => {
      saveRecentSearch(query)
      setSearchModalOpen(false)
      clearActiveSessionDetail()
      navigate(`/sessions/${result.id}`)
      // Reset for next open
      setQuery('')
      setResults([])
    },
    [query, navigate, saveRecentSearch, setSearchModalOpen, clearActiveSessionDetail],
  )

  // Handle recent search selection
  const handleSelectRecentSearch = useCallback((recentQuery: string) => {
    setQuery(recentQuery)
  }, [])

  // Register Cmd+K hotkey
  useHotkeys(
    'mod+k',
    e => {
      e.preventDefault()
      setSearchModalOpen(!isSearchModalOpen)
    },
    {
      scopes: [HOTKEY_SCOPES.ROOT],
      enableOnFormTags: true,
      preventDefault: true,
    },
    [isSearchModalOpen, setSearchModalOpen],
  )

  // Reset state on close
  useEffect(() => {
    if (!isSearchModalOpen) {
      setQuery('')
      setResults([])
      setIsLoading(false)
    }
  }, [isSearchModalOpen])

  return (
    <CommandDialog
      open={isSearchModalOpen}
      onOpenChange={setSearchModalOpen}
      title="Search Sessions"
      description="Find any session by name, content, or tags"
      className="max-w-2xl"
      showCloseButton={false}
    >
      <CommandInput
        placeholder="Search sessions..."
        value={query}
        onValueChange={setQuery}
        className="h-12"
      />
      <CommandList>
        {isLoading && (
          <div className="py-6 text-center text-sm text-muted-foreground">Searching...</div>
        )}

        {!isLoading && !query.trim() && recentSearches.length === 0 && (
          <CommandEmpty>
            <div className="py-6 text-center text-sm text-muted-foreground">
              Type to search sessions...
            </div>
          </CommandEmpty>
        )}

        {!isLoading && !query.trim() && recentSearches.length > 0 && (
          <CommandGroup heading="Recent Searches">
            {recentSearches.map(recent => (
              <CommandItem
                key={recent.query}
                onSelect={() => handleSelectRecentSearch(recent.query)}
                className="px-4 py-3 cursor-pointer"
              >
                <Clock className="w-4 h-4 mr-2 text-muted-foreground" />
                <span>{recent.query}</span>
              </CommandItem>
            ))}
          </CommandGroup>
        )}

        {!isLoading && query.trim() && results.length === 0 && (
          <CommandEmpty>No sessions found for "{query}"</CommandEmpty>
        )}

        {!isLoading && query.trim() && results.length > 0 && (
          <CommandGroup heading="Search Results">
            {results.map(result => (
              <CommandItem
                key={result.id}
                onSelect={() => handleSelectResult(result)}
                className="px-4 py-3 cursor-pointer flex flex-col items-start gap-2"
              >
                <div className="flex items-center gap-2 w-full">
                  {result.pinned && <Pin className="w-3 h-3 text-accent" />}
                  <Highlighter
                    searchWords={query.split(/\s+/)}
                    textToHighlight={result.session_name || 'Untitled Session'}
                    highlightClassName="bg-yellow-200/50 font-semibold"
                    className="font-medium"
                  />
                  <span
                    className={`ml-auto w-2 h-2 rounded-full ${
                      result.status === 'running'
                        ? 'bg-[--terminal-success]'
                        : result.status === 'waiting_input'
                          ? 'bg-[--terminal-warning]'
                          : result.status === 'failed'
                            ? 'bg-[--terminal-error]'
                            : 'bg-muted-foreground'
                    }`}
                  />
                </div>

                {result.snippet && (
                  <div
                    className="text-sm text-muted-foreground w-full line-clamp-2"
                    dangerouslySetInnerHTML={{ __html: result.snippet }}
                  />
                )}

                <div className="flex items-center gap-2 w-full text-xs text-muted-foreground">
                  {result.tags && result.tags.length > 0 && (
                    <div className="flex items-center gap-1">
                      {result.tags.slice(0, 3).map(tag => (
                        <span
                          key={tag.id}
                          className="px-2 py-0.5 rounded-sm text-xs"
                          style={{
                            backgroundColor: `${tag.color}20`,
                            color: tag.color,
                            borderColor: tag.color,
                            borderWidth: '1px',
                          }}
                        >
                          {tag.name}
                        </span>
                      ))}
                      {result.tags.length > 3 && (
                        <span className="text-muted-foreground">+{result.tags.length - 3}</span>
                      )}
                    </div>
                  )}
                  <span className="ml-auto">
                    {formatDistanceToNow(new Date(result.last_activity_at), { addSuffix: true })}
                  </span>
                </div>
              </CommandItem>
            ))}
          </CommandGroup>
        )}
      </CommandList>
    </CommandDialog>
  )
}
