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

import { TooltipProvider } from '@/components/ui/tooltip'
import type {
  MonitorStatus,
  MonitorView,
} from '@/features/channel-monitoring/types'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { resolveMonitorVendor } from '../lib/vendors'
import { UniformBeatBar } from './uniform-beat-bar'

export type NextMonitorCardProps = {
  monitor: MonitorView
  slots: number
  /** Whether the global cache rate display switch is enabled. */
  showCacheRate?: boolean
  /** Server-aligned start timestamp (seconds) of the earliest 5m slot. */
  windowStartTs?: number
  /** Duration of each trend slot in seconds. */
  windowSeconds?: number
  /** Seconds until the next poll; omitted when auto-refresh is paused. */
  countdown?: number
}

function statusPillClass(status: MonitorStatus): string {
  switch (status) {
    case 'up':
      return 'bg-emerald-500/12 text-emerald-700 dark:bg-emerald-400/15 dark:text-emerald-300'
    case 'degraded':
      return 'bg-amber-500/12 text-amber-700 dark:bg-amber-400/15 dark:text-amber-300'
    case 'down':
      return 'bg-red-500/12 text-red-700 dark:bg-red-400/15 dark:text-red-300'
    default:
      return 'bg-slate-500/10 text-slate-600 dark:bg-white/[0.08] dark:text-slate-300'
  }
}

function uptimeValueClass(uptime: number | null): string {
  if (uptime === null || Number.isNaN(uptime)) {
    return 'text-muted-foreground'
  }
  if (uptime >= 95) {
    return 'text-emerald-600 dark:text-emerald-400'
  }
  if (uptime >= 85) {
    return 'text-amber-600 dark:text-amber-400'
  }
  return 'text-red-600 dark:text-rose-400'
}

function CompactMetricTile(props: {
  icon: ReactNode
  label: string
  displayValue: string | null
  unit: string
}) {
  return (
    <div
      className={cn(
        'min-w-0 rounded-[9px] border px-2 py-1.5',
        'border-slate-200/75 bg-slate-50/80',
        'dark:border-white/[0.06] dark:bg-[#0c1320]/70'
      )}
    >
      <div className='text-muted-foreground flex items-center gap-1 text-[10.5px] leading-tight'>
        <span aria-hidden='true' className='flex shrink-0 items-center'>
          {props.icon}
        </span>
        <span className='truncate'>{props.label}</span>
      </div>
      <div className='mt-1 flex items-baseline gap-0.5 tabular-nums'>
        <span className='text-foreground truncate text-[13.5px] leading-none font-semibold'>
          {props.displayValue ?? '--'}
        </span>
        {props.displayValue !== null ? (
          <span className='text-muted-foreground shrink-0 text-[10.5px]'>
            {props.unit}
          </span>
        ) : null}
      </div>
    </div>
  )
}

export function NextMonitorCard(props: NextMonitorCardProps) {
  const { t } = useTranslation()
  const vendor = resolveMonitorVendor(props.monitor.icon)
  let vendorLabel = ''
  if (vendor) {
    vendorLabel = vendor.translatable ? t(vendor.label) : vendor.label
  }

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

  return (
    <article
      data-slot='next-monitor-card'
      className={cn(
        'flex flex-col rounded-[14px] border p-4 transition-all duration-200',
        'border-slate-200/80 bg-white/88 shadow-[0_8px_24px_-10px_rgb(15_23_42/0.09),0_1px_3px_rgb(15_23_42/0.04)] backdrop-blur-md',
        'hover:-translate-y-0.5 hover:border-teal-400/50 hover:shadow-[0_14px_30px_-10px_rgb(15_23_42/0.14)]',
        'dark:border-white/[0.08] dark:bg-[#141d2e]/84 dark:shadow-[0_10px_28px_-12px_rgb(0_0_0/0.55),inset_0_1px_0_rgb(255_255_255/0.04)]',
        'dark:hover:border-teal-400/35 dark:hover:bg-[#182336]/92'
      )}
    >
      <div
        data-slot='monitor-card-header'
        className='flex items-start justify-between gap-2.5'
      >
        <div className='flex min-w-0 flex-1 items-center gap-2.5'>
          <span
            aria-hidden='true'
            className='flex size-9 shrink-0 items-center justify-center rounded-[10px] border border-slate-200/75 bg-slate-50/90 dark:border-white/[0.08] dark:bg-white/[0.05]'
          >
            {getLobeIcon(props.monitor.icon, 20)}
          </span>
          <div className='min-w-0 flex-1'>
            <h2
              title={props.monitor.name}
              className='text-foreground truncate text-[14.5px] leading-snug font-semibold tracking-[-0.01em]'
            >
              {props.monitor.name}
            </h2>
            {vendorLabel ? (
              <div className='text-muted-foreground mt-0.5 truncate text-[11.5px] leading-tight'>
                {vendorLabel}
              </div>
            ) : null}
          </div>
        </div>

        <span
          data-slot='monitor-status-pill'
          className={cn(
            'inline-flex shrink-0 items-center rounded-full px-2 py-0.5 text-[11px] leading-tight font-medium',
            statusPillClass(props.monitor.status)
          )}
        >
          {statusLabel[props.monitor.status]}
        </span>
      </div>

      <div
        data-slot='monitor-card-metrics'
        className='mt-3.5 flex items-center justify-between gap-2.5'
      >
        <div className='shrink-0'>
          <div className='text-muted-foreground text-[11px] leading-tight'>
            {t('Success rate')}
          </div>
          <div
            data-slot='monitor-success-rate'
            className={cn(
              'mt-1 text-[23px] leading-none font-bold tracking-tight tabular-nums',
              uptimeValueClass(props.monitor.uptime)
            )}
          >
            {props.monitor.uptime === null
              ? '--'
              : `${props.monitor.uptime.toFixed(2)}%`}
          </div>
        </div>

        {props.showCacheRate ? (
          <div
            data-slot='monitor-secondary-metrics'
            className='grid max-w-[196px] min-w-0 flex-1 grid-cols-2 gap-1.5'
          >
            <CompactMetricTile
              icon={<Timer className='size-3' />}
              label={t('First token')}
              displayValue={ttftDisplay}
              unit='ms'
            />
            <CompactMetricTile
              icon={<Database className='size-3' />}
              label={t('Cache rate')}
              displayValue={cacheRateDisplay}
              unit='%'
            />
          </div>
        ) : (
          <div
            data-slot='monitor-secondary-metrics'
            className='w-[100px] shrink-0'
          >
            <CompactMetricTile
              icon={<Timer className='size-3' />}
              label={t('First token')}
              displayValue={ttftDisplay}
              unit='ms'
            />
          </div>
        )}
      </div>

      <div className='mt-3.5 space-y-1.5'>
        <div className='text-muted-foreground flex items-center justify-between gap-2 text-[11px]'>
          <span>{t('Availability trend')}</span>
          {props.countdown !== undefined ? (
            <span className='tabular-nums'>
              {t('Refreshing in {{seconds}}s', { seconds: props.countdown })}
            </span>
          ) : null}
        </div>
        <TooltipProvider delay={80}>
          <UniformBeatBar
            beats={props.monitor.beats}
            slots={props.slots}
            windowStartTs={props.windowStartTs}
            windowSeconds={props.windowSeconds}
          />
        </TooltipProvider>
      </div>
    </article>
  )
}
