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
import { Database, Timer } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { TooltipProvider } from '@/components/ui/tooltip'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { uptimeDisplayStyle } from '../lib/monitor-colors'
import type { MonitorStatus, MonitorView } from '../types'
import { BeatBar } from './beat-bar'

type MonitorCardProps = {
  monitor: MonitorView
  /** Slot count behind the 4-hour availability trend bar (48 × 5m). */
  slots: number
  /** Whether the global cache rate display switch is enabled. */
  showCacheRate?: boolean
  /** Server-aligned start timestamp (seconds) of the earliest 5m slot. */
  windowStartTs?: number
  /** Duration of each trend slot in seconds. */
  windowSeconds?: number
  /** Seconds until the status page refetches; omitted when the parent has no clock. */
  countdown?: number
}

function statusBadgeClass(status: MonitorStatus): string {
  switch (status) {
    case 'up':
      return 'border-transparent bg-emerald-100 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
    case 'degraded':
      return 'border-transparent bg-amber-100 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300'
    case 'down':
      return 'border-transparent bg-red-100 text-red-700 dark:bg-red-500/15 dark:text-red-300'
    default:
      return 'border-transparent bg-gray-100 text-gray-800 dark:bg-gray-500/15 dark:text-gray-300'
  }
}

function MetricTile(props: {
  icon: ReactNode
  label: string
  displayValue: string | null
  unit: string
}) {
  return (
    <div className='border-border/60 bg-muted/30 rounded-xl border px-3 py-2.5'>
      <div className='text-muted-foreground flex items-center gap-1.5 text-xs'>
        <span aria-hidden='true' className='flex items-center'>
          {props.icon}
        </span>
        <span className='truncate'>{props.label}</span>
      </div>
      <div className='mt-1 flex items-baseline gap-1'>
        <span className='text-xl leading-none font-semibold tabular-nums'>
          {props.displayValue ?? '--'}
        </span>
        {props.displayValue !== null && (
          <span className='text-muted-foreground text-xs'>{props.unit}</span>
        )}
      </div>
    </div>
  )
}

export function MonitorCard(props: MonitorCardProps) {
  const { t } = useTranslation()
  const vendorName = props.monitor.icon.split('.')[0]

  const statusLabel: Record<MonitorStatus, string> = {
    up: t('Normal'),
    degraded: t('Degraded'),
    down: t('Abnormal'),
    unknown: t('No data'),
  }

  const ttftDisplay =
    props.monitor.avg_ttft_ms > 0 ? String(props.monitor.avg_ttft_ms) : null
  const cacheRateDisplay =
    typeof props.monitor.cache_rate === 'number' &&
    Number.isFinite(props.monitor.cache_rate)
      ? props.monitor.cache_rate.toFixed(1)
      : null

  const uptimeStyle = uptimeDisplayStyle(props.monitor.uptime)

  return (
    <Card className='rounded-2xl py-5'>
      <CardHeader className='px-5'>
        <div className='flex items-center gap-3'>
          <span
            aria-hidden='true'
            className='bg-muted flex size-10 shrink-0 items-center justify-center rounded-full'
          >
            {getLobeIcon(props.monitor.icon, 22)}
          </span>
          <div className='min-w-0 flex-1'>
            <div className='flex items-start justify-between gap-2'>
              <span
                className='truncate text-sm font-semibold'
                title={props.monitor.name}
              >
                {props.monitor.name}
              </span>
              <Badge
                variant='outline'
                className={statusBadgeClass(props.monitor.status)}
              >
                {statusLabel[props.monitor.status]}
              </Badge>
            </div>
            {vendorName ? (
              <div className='text-muted-foreground mt-0.5 flex min-w-0 items-center gap-1.5 text-xs'>
                <span aria-hidden='true' className='flex shrink-0 items-center'>
                  {getLobeIcon(props.monitor.icon, 12)}
                </span>
                <span className='truncate'>{vendorName}</span>
              </div>
            ) : null}
          </div>
        </div>
      </CardHeader>

      <CardContent className='space-y-4 px-5'>
        <div
          className={cn(
            'grid gap-2',
            props.showCacheRate ? 'grid-cols-2' : 'grid-cols-1'
          )}
        >
          <MetricTile
            icon={<Timer className='size-3.5' />}
            label={t('First token')}
            displayValue={ttftDisplay}
            unit='ms'
          />
          {props.showCacheRate ? (
            <MetricTile
              icon={<Database className='size-3.5' />}
              label={t('Cache rate')}
              displayValue={cacheRateDisplay}
              unit='%'
            />
          ) : null}
        </div>

        <div className='flex items-baseline justify-between gap-2'>
          <span className='text-muted-foreground text-xs'>
            {t('Success rate')}
          </span>
          <span
            className={cn(
              'text-2xl font-semibold tabular-nums',
              uptimeStyle.className
            )}
            style={uptimeStyle.style}
          >
            {props.monitor.uptime == null
              ? '--'
              : `${props.monitor.uptime.toFixed(2)}%`}
          </span>
        </div>

        <div className='space-y-1.5'>
          <div className='text-muted-foreground flex items-center justify-between gap-2 text-xs'>
            <span>{t('Availability trend')}</span>
            {props.countdown !== undefined && (
              <span className='tabular-nums'>
                {t('Refreshing in {{seconds}}s', { seconds: props.countdown })}
              </span>
            )}
          </div>
          <TooltipProvider delay={80}>
            <BeatBar
              beats={props.monitor.beats}
              slots={props.slots}
              windowStartTs={props.windowStartTs}
              windowSeconds={props.windowSeconds}
            />
          </TooltipProvider>
        </div>
      </CardContent>
    </Card>
  )
}
