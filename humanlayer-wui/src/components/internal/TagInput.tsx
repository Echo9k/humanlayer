import { useState, useEffect, useCallback } from 'react'
import { Plus } from 'lucide-react'
import { Tag } from '@/lib/daemon/types'
import { daemonClient } from '@/lib/daemon'
import { TagChip } from './TagChip'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Command, CommandList, CommandItem, CommandEmpty } from '@/components/ui/command'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'

interface TagInputProps {
  sessionId: string
  existingTags: Tag[]
  onTagsChanged: () => void
  compact?: boolean
}

export function TagInput({ sessionId, existingTags, onTagsChanged, compact = false }: TagInputProps) {
  const [inputValue, setInputValue] = useState('')
  const [open, setOpen] = useState(false)
  const [allTags, setAllTags] = useState<Tag[]>([])
  const [isCreating, setIsCreating] = useState(false)

  // Fetch all tags when popover opens
  useEffect(() => {
    if (open) {
      fetchAllTags()
    }
  }, [open])

  const fetchAllTags = async () => {
    try {
      const tags = await daemonClient.listTags()
      setAllTags(tags)
    } catch (error) {
      console.error('Failed to fetch tags:', error)
    }
  }

  // Filter suggestions based on input value and exclude existing tags
  const filteredSuggestions = allTags.filter(
    tag =>
      tag.name.toLowerCase().includes(inputValue.toLowerCase().trim()) &&
      !existingTags.some(existing => existing.id === tag.id),
  )

  // Handle tag selection or creation
  const handleSelectOrCreate = useCallback(
    async (tagName?: string) => {
      const normalizedInput = (tagName || inputValue).trim().toLowerCase()
      if (!normalizedInput) return

      setIsCreating(true)
      try {
        // Check if tag already exists (case-insensitive)
        const existingTag = allTags.find(t => t.name.toLowerCase() === normalizedInput)

        let tagToAdd: Tag
        if (existingTag) {
          // Use existing tag
          tagToAdd = existingTag
        } else {
          // Create new tag
          tagToAdd = await daemonClient.createTag(normalizedInput)
          // Update local tags list
          setAllTags(prev => [...prev, tagToAdd])
        }

        // Add tag to session
        await daemonClient.addTagToSession(sessionId, tagToAdd.id)

        // Clear input and close
        setInputValue('')
        setOpen(false)
        onTagsChanged()
      } catch (error) {
        console.error('Failed to add tag:', error)
      } finally {
        setIsCreating(false)
      }
    },
    [inputValue, allTags, sessionId, onTagsChanged],
  )

  // Handle tag removal
  const handleRemoveTag = async (tagId: number) => {
    try {
      await daemonClient.removeTagFromSession(sessionId, tagId)
      onTagsChanged()
    } catch (error) {
      console.error('Failed to remove tag:', error)
    }
  }

  return (
    <div className="flex flex-wrap gap-1 items-center">
      {/* Display existing tags */}
      {existingTags.map(tag => (
        <TagChip key={tag.id} tag={tag} size="sm" onRemove={() => handleRemoveTag(tag.id)} />
      ))}

      {/* Tag input */}
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          {compact ? (
            <Button variant="ghost" size="sm" className="h-5 w-5 p-0" disabled={isCreating}>
              <Plus className="h-3 w-3" />
            </Button>
          ) : (
            <Button variant="ghost" size="sm" className="h-6 px-2 text-xs" disabled={isCreating}>
              <Plus className="h-3 w-3 mr-1" />
              Add tag
            </Button>
          )}
        </PopoverTrigger>
        <PopoverContent className="w-64 p-0" align="start">
          <Command>
            <div className="p-2">
              <Input
                placeholder="Search or create tag..."
                value={inputValue}
                onChange={e => setInputValue(e.target.value)}
                onKeyDown={e => {
                  if (e.key === 'Enter') {
                    e.preventDefault()
                    handleSelectOrCreate()
                  }
                }}
                className="h-8"
                autoFocus
              />
            </div>
            <CommandList>
              {filteredSuggestions.length > 0 ? (
                filteredSuggestions.map(tag => (
                  <CommandItem
                    key={tag.id}
                    onSelect={() => handleSelectOrCreate(tag.name)}
                    className="cursor-pointer"
                  >
                    <TagChip tag={tag} size="sm" />
                  </CommandItem>
                ))
              ) : inputValue.trim() ? (
                <CommandItem onSelect={() => handleSelectOrCreate()} className="cursor-pointer">
                  <span className="text-sm">Create "{inputValue.trim()}"</span>
                </CommandItem>
              ) : (
                <CommandEmpty>Type to create a tag</CommandEmpty>
              )}
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
    </div>
  )
}
