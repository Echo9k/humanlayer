import { Filter, X } from 'lucide-react'
import { Tag } from '@/lib/daemon/types'
import { TagChip } from './TagChip'
import { Button } from '@/components/ui/button'

interface TagFilterBarProps {
  allTags: Tag[]
  activeFilters: number[]
  onAddFilter: (tagId: number) => void
  onRemoveFilter: (tagId: number) => void
  onClearAll: () => void
}

export function TagFilterBar({
  allTags,
  activeFilters,
  onAddFilter,
  onRemoveFilter,
  onClearAll,
}: TagFilterBarProps) {
  // Don't render if no tags exist and no filters active
  if (allTags.length === 0 && activeFilters.length === 0) {
    return null
  }

  return (
    <div className="flex flex-wrap gap-2 items-center py-2 px-1">
      {activeFilters.length > 0 && <Filter className="h-4 w-4 text-muted-foreground" />}

      {allTags.map(tag => {
        const isActive = activeFilters.includes(tag.id)
        return (
          <TagChip
            key={tag.id}
            tag={tag}
            size="sm"
            active={isActive}
            onClick={() => {
              if (isActive) {
                onRemoveFilter(tag.id)
              } else {
                onAddFilter(tag.id)
              }
            }}
          />
        )
      })}

      {activeFilters.length > 0 && (
        <Button variant="ghost" size="sm" onClick={onClearAll} className="h-6 px-2 text-xs">
          <X className="h-3 w-3 mr-1" />
          Clear all
        </Button>
      )}
    </div>
  )
}
