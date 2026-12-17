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
import dayjs from 'dayjs'
import { useTranslation } from 'react-i18next'

import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  beatBarColor,
  beatWindowSuccessRate,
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
  /** Number of slots to render; older history is trimmed, missing history is padded. */
  slots: number
  className?: string
}

/**
 * Uniform-height availability strip for the next monitoring card.
 * Slots read left-to-right from earliest to now; every bar shares the same
 * vertical height and communicates health through color alone.
 */
export function UniformBeatBar(props: UniformBeatBarProps) {
  const { t } = useTranslation()

  const visible = props.beats.slice(-props.slots)
  const gapCount = Math.max(0, props.slots - visible.length)
  const slots: { id: string; beat?: Beat }[] = [
    ...Array.from({ length: gapCount }, (_, offset) => ({
      id: `gap-${gapCount - offset}`,
    })),
    ...visible.map((beat) => ({ id: `beat-${beat.ts}`, beat })),
  ]

  const statusLabel = (status: number): string => {
    if (status === BEAT_STATUS_UP) return t('Normal')
    if (status === BEAT_STATUS_SLOW) return t('Slow')
    if (status === BEAT_STATUS_DOWN) return t('Failed')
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
            return (
              <div
                key={slot.id}
                data-slot='beat-gap'
                className='h-full min-w-0 flex-1 rounded-[2px] bg-slate-200/80 dark:bg-white/[0.08]'
                aria-hidden='true'
              />
            )
          }

          const beat = slot.beat
          const color = beatBarColor(beat)
          const windowRate = beatWindowSuccessRate(beat)
          const timeLabel =
            beat.ts > 0 ? dayjs.unix(beat.ts).format('MM-DD HH:mm') : ''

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
                    {timeLabel ? (
                      <span className='text-background/70 font-mono text-[11px] tabular-nums'>
                        {timeLabel}
                      </span>
                    ) : null}
                  </div>
                  {beat.ttft_ms > 0 ? (
                    <span className='text-background/75 tabular-nums'>
                      {t('First token')} {beat.ttft_ms} ms
                    </span>
                  ) : null}
                  {beat.request_total &&
                  beat.request_total > 0 &&
                  windowRate !== null ? (
                    <span className='text-background/75 tabular-nums'>
                      {t('Success rate')} {windowRate.toFixed(1)}% (
                      {(beat.request_up ?? 0) + (beat.request_slow ?? 0)}/
                      {beat.request_total})
                    </span>
                  ) : null}
                </TooltipContent>
              </Tooltip>
            </div>
          )
        })}
      </div>

      <div className='text-muted-foreground/80 flex items-center justify-between text-[11px]'>
        <span>{t('Earliest')}</span>
        <span>{t('Now')}</span>
      </div>
    </div>
  )
}
