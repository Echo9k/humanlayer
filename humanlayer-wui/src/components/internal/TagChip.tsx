import { X } from 'lucide-react'
import { Tag } from '@/lib/daemon/types'
import { cn } from '@/lib/utils'

interface TagChipProps {
  tag: Tag
  onRemove?: () => void
  size?: 'sm' | 'md'
  onClick?: () => void
  active?: boolean
}

export function TagChip({ tag, onRemove, size = 'md', onClick, active }: TagChipProps) {
  // Parse hex color to determine text contrast
  const getTextColor = (hexColor: string): string => {
    // Remove # if present
    const hex = hexColor.replace('#', '')
    // Parse RGB values
    const r = parseInt(hex.substring(0, 2), 16)
    const g = parseInt(hex.substring(2, 4), 16)
    const b = parseInt(hex.substring(4, 6), 16)
    // Calculate luminance
    const luminance = (r * 299 + g * 587 + b * 114) / 1000
    // Return dark text for light backgrounds, light text for dark backgrounds
    return luminance > 128 ? '#1a1a1a' : '#ffffff'
  }

  const sizeClasses = {
    sm: 'text-[10px] px-1.5 py-0.5',
    md: 'text-xs px-2 py-1',
  }

  return (
    <span
      className={cn(
        'inline-flex items-center gap-1 rounded-full font-medium transition-all',
        sizeClasses[size],
        active && 'ring-2 ring-offset-1',
        onClick && 'cursor-pointer hover:opacity-80',
      )}
      style={{
        backgroundColor: tag.color,
        color: getTextColor(tag.color),
        borderColor: tag.color,
      }}
      onClick={onClick}
    >
      {tag.name}
      {onRemove && (
        <button
          onClick={e => {
            e.stopPropagation()
            onRemove()
          }}
          className="hover:opacity-70 transition-opacity"
          aria-label="Remove tag"
        >
          <X className="h-3 w-3" />
        </button>
      )}
    </span>
  )
}
