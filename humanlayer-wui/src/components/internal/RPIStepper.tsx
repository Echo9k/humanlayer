import { CheckCircle2, Circle, RotateCcw } from 'lucide-react'
import { cn } from '@/lib/utils'
import type { RPIStage, RPIStageSource } from '@/lib/daemon/types'
import { Button } from '@/components/ui/button'
import {
    Tooltip,
    TooltipContent,
    TooltipTrigger,
} from '@/components/ui/tooltip'

const STAGES: Array<{ value: RPIStage; label: string; description: string }> = [
    { value: 'research', label: 'Research', description: 'Understanding & docs' },
    { value: 'plan', label: 'Plan', description: 'Design & breakdown' },
    { value: 'implement', label: 'Implement', description: 'Building & coding' },
    { value: 'review', label: 'Review', description: 'Testing & verification' },
    { value: 'complete', label: 'Complete', description: 'Finished & delivered' },
]

type RPIStepperProps = {
    currentStage: RPIStage
    stageSource?: RPIStageSource
    onStageClick?: (stage: RPIStage) => void
    onResetToAuto?: () => void
    className?: string
}

export function RPIStepper({ currentStage, stageSource, onStageClick, onResetToAuto, className }: RPIStepperProps) {
    const currentIndex = STAGES.findIndex(s => s.value === currentStage)

    return (
        <div className={cn('flex items-center gap-1', className)}>
            <div
                className="flex items-center gap-1"
                role="group"
                aria-label={`RPI stage: ${currentStage}`}
            >
                {STAGES.map((stage, index) => {
                    const isCompleted = index < currentIndex
                    const isActive = index === currentIndex

                    return (
                        <div key={stage.value} className="flex items-center gap-1">
                            <Tooltip>
                                <TooltipTrigger asChild>
                                    <button
                                        type="button"
                                        onClick={() => onStageClick?.(stage.value)}
                                        disabled={!onStageClick}
                                        className={cn(
                                            'flex flex-col items-center gap-0.5 transition-colors rounded px-1 py-0.5',
                                            onStageClick && 'cursor-pointer hover:bg-accent',
                                            !onStageClick && 'cursor-default',
                                        )}
                                        aria-label={`${stage.label}${isActive ? ' (current)' : ''}${isCompleted ? ' (completed)' : ''}`}
                                    >
                                        {isCompleted ? (
                                            <CheckCircle2 className="h-4 w-4 text-green-600 dark:text-green-400" />
                                        ) : isActive ? (
                                            <Circle className="h-4 w-4 fill-blue-600 text-blue-600 dark:fill-blue-400 dark:text-blue-400" />
                                        ) : (
                                            <Circle className="h-4 w-4 text-muted-foreground/40" />
                                        )}
                                        <span className={cn(
                                            'text-[10px] leading-tight',
                                            isActive && 'font-semibold text-blue-600 dark:text-blue-400',
                                            isCompleted && 'text-green-600 dark:text-green-400',
                                            !isActive && !isCompleted && 'text-muted-foreground/60',
                                        )}>
                                            {stage.label}
                                        </span>
                                    </button>
                                </TooltipTrigger>
                                <TooltipContent side="bottom" className="text-xs">
                                    {stage.description}
                                </TooltipContent>
                            </Tooltip>

                            {/* Connector line */}
                            {index < STAGES.length - 1 && (
                                <div className={cn(
                                    'h-px w-4 flex-shrink-0',
                                    isCompleted ? 'bg-green-600 dark:bg-green-400' : 'bg-muted-foreground/20',
                                )} />
                            )}
                        </div>
                    )
                })}
            </div>

            {/* Manual override indicator + reset button */}
            {stageSource === 'manual' && onResetToAuto && (
                <Tooltip>
                    <TooltipTrigger asChild>
                        <Button
                            variant="ghost"
                            size="icon"
                            className="h-5 w-5 ml-1"
                            onClick={onResetToAuto}
                        >
                            <RotateCcw className="h-3 w-3 text-muted-foreground" />
                        </Button>
                    </TooltipTrigger>
                    <TooltipContent side="bottom" className="text-xs">
                        Reset to auto-detection
                    </TooltipContent>
                </Tooltip>
            )}
        </div>
    )
}
