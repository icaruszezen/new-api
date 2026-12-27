/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useTranslation } from 'react-i18next'

import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { DEFAULT_SAMPLE_WINDOW_SECONDS } from '@/features/channel-monitoring/constants'
import {
  beatBarColor,
  beatWindowSuccessRate,
  buildAlignedBeatSlots,
  formatBeatTimeRange,
} from '@/features/channel-monitoring/lib/monitor-colors'
import {
  BEAT_STATUS_DOWN,
  BEAT_STATUS_SLOW,
  BEAT_STATUS_UP,
  type Beat,
} from '@/features/channel-monitoring/types'
import { cn } from '@/lib/utils'

export type UniformBeatBarProps = {
  beats: readonly Beat[]
  /** Number of slots to render (48 × 5m = 4 hours). */
  slots: number
  /** Server-aligned start timestamp (seconds) of the earliest 5m slot. */
  windowStartTs?: number
  /** Duration of each slot in seconds (defaults to 300). */
  windowSeconds?: number
  className?: string
}

/**
 * Uniform-height 4-hour availability strip for the next monitoring card.
 * Slots align chronologically from 4h ago to now; every bar shares the same
 * vertical height and communicates health through color alone.
 */
export function UniformBeatBar(props: UniformBeatBarProps) {
  const { t } = useTranslation()
  const windowSeconds = props.windowSeconds ?? DEFAULT_SAMPLE_WINDOW_SECONDS
  const slots = buildAlignedBeatSlots(
    props.beats,
    props.slots,
    props.windowStartTs,
    windowSeconds
  )

  const statusLabel = (status: number): string => {
    if (status === BEAT_STATUS_UP) return t('Normal')
    if (status === BEAT_STATUS_SLOW) return t('Degraded')
    if (status === BEAT_STATUS_DOWN) return t('Abnormal')
    return t('No data')
  }

  return (
    <div className={cn('space-y-1.5', props.className)}>
      <div
        data-slot='uniform-beat-bar'
        className='flex h-6 items-stretch gap-[2px]'
        role='img'
        aria-label={t('Availability trend')}
      >
        {slots.map((slot) => {
          if (!slot.beat) {
            const emptyTimeRange =
              slot.slotTs && slot.slotTs > 0
                ? formatBeatTimeRange(slot.slotTs, windowSeconds)
                : ''
            if (!emptyTimeRange) {
              return (
                <div
                  key={slot.id}
                  data-slot='beat-gap'
                  className='h-full min-w-0 flex-1 rounded-[2px] bg-slate-200/80 dark:bg-white/[0.08]'
                  aria-hidden='true'
                />
              )
            }
            return (
              <div key={slot.id} className='h-full min-w-0 flex-1'>
                <Tooltip>
                  <TooltipTrigger
                    render={
                      <div
                        data-slot='beat-gap'
                        className='h-full w-full rounded-[2px] bg-slate-200/80 transition-opacity hover:opacity-75 dark:bg-white/[0.08]'
                      />
                    }
                  />
                  <TooltipContent
                    side='top'
                    className='flex flex-col items-start gap-0.5 text-xs'
                  >
                    <div className='flex items-center gap-2'>
                      <span className='font-medium'>{t('No data')}</span>
                      <span className='text-background/70 font-mono text-[11px] tabular-nums'>
                        {emptyTimeRange}
                      </span>
                    </div>
                  </TooltipContent>
                </Tooltip>
              </div>
            )
          }

          const beat = slot.beat
          const color = beatBarColor(beat)
          const timeRange = formatBeatTimeRange(beat.ts, windowSeconds)
          const successRate = beatWindowSuccessRate(beat)

          return (
            <div key={slot.id} className='h-full min-w-0 flex-1'>
              <Tooltip>
                <TooltipTrigger
                  render={
                    <div
                      data-slot='beat-cell'
                      className='h-full w-full rounded-[2px] transition-opacity hover:opacity-75'
                      style={{ backgroundColor: color }}
                    />
                  }
                />
                <TooltipContent
                  side='top'
                  className='flex flex-col items-start gap-0.5 text-xs'
                >
                  <div className='flex items-center gap-2'>
                    <span className='font-medium'>
                      {statusLabel(beat.status)}
                    </span>
                    {timeRange ? (
                      <span className='text-background/70 font-mono text-[11px] tabular-nums'>
                        {timeRange}
                      </span>
                    ) : null}
                  </div>
                  {successRate !== null ? (
                    <span className='text-background/75 tabular-nums'>
                      {t('Success rate')} {successRate.toFixed(1)}%
                    </span>
                  ) : null}
                </TooltipContent>
              </Tooltip>
            </div>
          )
        })}
      </div>

      <div className='text-muted-foreground/80 flex items-center justify-between text-[11px]'>
        <span>{t('4h ago')}</span>
        <span>{t('Now')}</span>
      </div>
    </div>
  )
}
