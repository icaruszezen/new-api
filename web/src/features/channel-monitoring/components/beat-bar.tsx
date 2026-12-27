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
along with this program. If you did not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useTranslation } from 'react-i18next'

import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

import { DEFAULT_SAMPLE_WINDOW_SECONDS } from '../constants'
import {
  beatBarColor,
  beatHeightPct,
  beatWindowSuccessRate,
  buildAlignedBeatSlots,
  formatBeatTimeRange,
} from '../lib/monitor-colors'
import {
  BEAT_STATUS_DOWN,
  BEAT_STATUS_SLOW,
  BEAT_STATUS_UP,
  type Beat,
} from '../types'

type BeatBarProps = {
  beats: Beat[]
  /** Number of slots to render (48 × 5m = 4 hours). */
  slots: number
  /** Server-aligned start timestamp (seconds) of the earliest slot. */
  windowStartTs?: number
  /** Duration of each slot in seconds (defaults to 300). */
  windowSeconds?: number
  className?: string
}

/**
 * 4-hour availability trend strip (48 × 5-minute slots). Slots align left-to-right
 * from 4h ago to now; missing 5-minute intervals stay visible as gray gaps.
 * Colour follows each 5-minute window's success rate; height follows its status.
 */
export function BeatBar(props: BeatBarProps) {
  const { t } = useTranslation()
  const windowSeconds = props.windowSeconds ?? DEFAULT_SAMPLE_WINDOW_SECONDS
  const slots = buildAlignedBeatSlots(
    props.beats,
    props.slots,
    props.windowStartTs,
    windowSeconds
  )

  const statusLabel = (status: number) => {
    if (status === BEAT_STATUS_UP) return t('Normal')
    if (status === BEAT_STATUS_SLOW) return t('Degraded')
    if (status === BEAT_STATUS_DOWN) return t('Abnormal')
    return t('No data')
  }

  return (
    <div className={cn('space-y-1.5', props.className)}>
      <div
        className='flex h-8 items-end gap-[2px]'
        role='img'
        aria-label={t('Availability trend')}
      >
        {slots.map((slot) => {
          const heightPct = beatHeightPct(slot.beat?.status)
          const color = beatBarColor(slot.beat)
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
                  className='min-w-0 flex-1 rounded-[2px]'
                  style={{ height: `${heightPct}%`, backgroundColor: color }}
                  aria-hidden='true'
                />
              )
            }
            return (
              <div
                key={slot.id}
                className='flex h-full min-w-0 flex-1 items-end'
              >
                <Tooltip>
                  <TooltipTrigger
                    render={
                      <div className='flex h-full w-full items-end'>
                        <div
                          data-slot='beat-gap'
                          className='w-full rounded-[2px] transition-opacity hover:opacity-70'
                          style={{
                            height: `${heightPct}%`,
                            backgroundColor: color,
                          }}
                        />
                      </div>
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
          const timeRange = formatBeatTimeRange(beat.ts, windowSeconds)
          const successRate = beatWindowSuccessRate(beat)
          return (
            <div key={slot.id} className='flex h-full min-w-0 flex-1 items-end'>
              <Tooltip>
                <TooltipTrigger
                  render={
                    <div
                      className='w-full rounded-[2px] transition-opacity hover:opacity-70'
                      style={{
                        height: `${heightPct}%`,
                        backgroundColor: color,
                      }}
                    />
                  }
                />
                {/*
                  The tooltip surface is inverted (bg-foreground), so page-level
                  muted text would be unreadable in both themes; secondary lines
                  dim the tooltip's own foreground instead.
                */}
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
                  {successRate !== null && (
                    <span className='text-background/75 tabular-nums'>
                      {t('Success rate')} {successRate.toFixed(1)}%
                    </span>
                  )}
                </TooltipContent>
              </Tooltip>
            </div>
          )
        })}
      </div>
      <div className='text-muted-foreground flex items-center justify-between text-[10px] font-medium tracking-[0.14em] uppercase'>
        <span>{t('4h ago')}</span>
        <span>{t('Now')}</span>
      </div>
    </div>
  )
}
