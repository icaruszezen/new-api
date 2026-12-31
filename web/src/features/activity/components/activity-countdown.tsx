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
import { CalendarClock } from 'lucide-react'
import { Fragment } from 'react'
import { useTranslation } from 'react-i18next'

type ActivityCountdownParts = {
  days: number
  hours: number
  minutes: number
  seconds: number
}

type ActivityCountdownProps = {
  mode: 'upcoming' | 'active'
  parts: ActivityCountdownParts
  accessibleLabel: string
}

function padTwo(value: number): string {
  return String(Math.max(0, Math.floor(value))).padStart(2, '0')
}

export function ActivityCountdown(props: ActivityCountdownProps) {
  const { t } = useTranslation()

  const prefixLabel = props.mode === 'upcoming' ? t('Starts in') : t('Ends in')

  const segments = [
    { key: 'days', value: padTwo(props.parts.days), unit: t('Days') },
    { key: 'hours', value: padTwo(props.parts.hours), unit: t('Hours') },
    { key: 'minutes', value: padTwo(props.parts.minutes), unit: t('Minutes') },
    { key: 'seconds', value: padTwo(props.parts.seconds), unit: t('Seconds') },
  ]

  return (
    <div
      role='timer'
      aria-label={props.accessibleLabel}
      data-slot='activity-countdown'
      className='mt-3 inline-flex flex-wrap items-center justify-center gap-2.5 rounded-2xl border border-amber-200/30 bg-[#4A060E]/45 px-3.5 py-1.5 backdrop-blur-md dark:border-amber-300/20 dark:bg-[#19060B]/65'
    >
      <span className='inline-flex items-center gap-1.5 text-xs font-medium text-amber-200/95'>
        <CalendarClock aria-hidden='true' className='size-3.5 shrink-0' />
        <span>{prefixLabel}</span>
      </span>

      <div className='flex items-center gap-1.5'>
        {segments.map((seg, idx) => (
          <Fragment key={seg.key}>
            <div className='relative flex min-w-[44px] flex-col items-center overflow-hidden rounded-[9px] border border-amber-300/35 bg-[#3B040A]/75 px-2 py-1 shadow-[inset_0_1px_0_rgb(255_241_184/0.18)] dark:border-amber-300/22 dark:bg-[#120408]/85'>
              <span
                aria-hidden='true'
                className='pointer-events-none absolute inset-x-0 top-1/2 h-px bg-amber-200/12'
              />
              <span className='relative font-mono text-sm leading-tight font-bold text-amber-50 tabular-nums sm:text-[15px]'>
                {seg.value}
              </span>
              <span className='relative text-[10px] leading-tight font-medium text-amber-200/75'>
                {seg.unit}
              </span>
            </div>
            {idx < segments.length - 1 && (
              <span
                aria-hidden='true'
                className='font-mono text-sm font-bold text-amber-200/65'
              >
                :
              </span>
            )}
          </Fragment>
        ))}
      </div>
    </div>
  )
}
