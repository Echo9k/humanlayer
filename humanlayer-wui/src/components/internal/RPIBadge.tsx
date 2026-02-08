import { cn } from '@/lib/utils'
import type { RPIStage } from '@/lib/daemon/types'

const STAGE_CONFIG: Record<RPIStage, { label: string; bgClass: string; textClass: string; fullLabel: string }> = {
    research: { label: 'R', bgClass: 'bg-blue-100 dark:bg-blue-900/30', textClass: 'text-blue-700 dark:text-blue-300', fullLabel: 'Research' },
    plan: { label: 'P', bgClass: 'bg-purple-100 dark:bg-purple-900/30', textClass: 'text-purple-700 dark:text-purple-300', fullLabel: 'Plan' },
    implement: { label: 'I', bgClass: 'bg-orange-100 dark:bg-orange-900/30', textClass: 'text-orange-700 dark:text-orange-300', fullLabel: 'Implement' },
    review: { label: 'V', bgClass: 'bg-yellow-100 dark:bg-yellow-900/30', textClass: 'text-yellow-700 dark:text-yellow-300', fullLabel: 'Review' },
    complete: { label: '\u2713', bgClass: 'bg-green-100 dark:bg-green-900/30', textClass: 'text-green-700 dark:text-green-300', fullLabel: 'Complete' },
}

type RPIBadgeProps = {
    stage: RPIStage
    className?: string
}

export function RPIBadge({ stage, className }: RPIBadgeProps) {
    const config = STAGE_CONFIG[stage]
    if (!config) return null

    return (
        <span
            className={cn(
                'inline-flex items-center justify-center w-5 h-5 rounded text-[10px] font-semibold flex-shrink-0',
                config.bgClass,
                config.textClass,
                className,
            )}
            title={`Stage: ${config.fullLabel}`}
        >
            {config.label}
        </span>
    )
}
