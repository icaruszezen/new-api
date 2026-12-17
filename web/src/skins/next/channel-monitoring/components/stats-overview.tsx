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
import { AlertTriangle, Check, Percent, Timer } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import type {
  ChannelMonitoringStats,
  OnlineSummaryTone,
  SuccessRateSummaryTone,
} from '../lib/metrics'

export type StatsOverviewProps = {
  stats: ChannelMonitoringStats
}

const KPI_CARD_CLASS = cn(
  'flex flex-col justify-between rounded-[14px] border px-4 py-3.5 transition-colors',
  'border-slate-200/80 bg-white/88 shadow-[0_8px_24px_-10px_rgb(15_23_42/0.09),0_1px_3px_rgb(15_23_42/0.04)] backdrop-blur-md',
  'dark:border-white/[0.08] dark:bg-[#141d2e]/84 dark:shadow-[0_10px_28px_-12px_rgb(0_0_0/0.55),inset_0_1px_0_rgb(255_255_255/0.04)]'
)

const NEUTRAL_PILL_CLASS =
  'bg-slate-100/90 text-slate-600 dark:bg-white/[0.06] dark:text-slate-300'

function onlineBadgeStyle(tone: OnlineSummaryTone): {
  pillClass: string
  dotClass: string | null
  labelKey: string
} {
  switch (tone) {
    case 'healthy':
      return {
        pillClass:
          'bg-emerald-500/12 text-emerald-700 dark:bg-emerald-400/15 dark:text-emerald-300',
        dotClass: 'bg-emerald-500 dark:bg-emerald-400',
        labelKey: 'Normal',
      }
    case 'degraded':
      return {
        pillClass:
          'bg-amber-500/12 text-amber-700 dark:bg-amber-400/15 dark:text-amber-300',
        dotClass: 'bg-amber-500 dark:bg-amber-400',
        labelKey: 'Partial issues',
      }
    case 'down':
      return {
        pillClass:
          'bg-red-500/12 text-red-700 dark:bg-red-400/15 dark:text-red-300',
        dotClass: 'bg-red-500 dark:bg-red-400',
        labelKey: 'All abnormal',
      }
    default:
      return {
        pillClass: NEUTRAL_PILL_CLASS,
        dotClass: null,
        labelKey: 'No data',
      }
  }
}

function successRateBadgeStyle(tone: SuccessRateSummaryTone): {
  pillClass: string
  valueClass: string
  labelKey: string
} {
  switch (tone) {
    case 'stable':
      return {
        pillClass: NEUTRAL_PILL_CLASS,
        valueClass: 'text-teal-600 dark:text-teal-400',
        labelKey: 'Stable',
      }
    case 'fluctuating':
      return {
        pillClass:
          'bg-amber-500/12 text-amber-700 dark:bg-amber-400/15 dark:text-amber-300',
        valueClass: 'text-amber-600 dark:text-amber-400',
        labelKey: 'Minor fluctuation',
      }
    case 'abnormal':
      return {
        pillClass:
          'bg-red-500/12 text-red-700 dark:bg-red-400/15 dark:text-red-300',
        valueClass: 'text-red-600 dark:text-rose-400',
        labelKey: 'Abnormal',
      }
    default:
      return {
        pillClass: NEUTRAL_PILL_CLASS,
        valueClass: 'text-muted-foreground',
        labelKey: 'No data',
      }
  }
}

export function StatsOverview(props: StatsOverviewProps) {
  const { t } = useTranslation()
  const onlineBadge = onlineBadgeStyle(props.stats.onlineTone)
  const successBadge = successRateBadgeStyle(props.stats.successRateTone)
  const hasAnomalies = props.stats.abnormal > 0
  const anomalyUnit = props.stats.abnormal === 1 ? t('issue') : t('issues')

  return (
    <section
      aria-label={t('Channel Monitoring')}
      data-slot='monitoring-stats-overview'
      className='grid grid-cols-1 gap-3 sm:grid-cols-2 sm:gap-3.5 lg:grid-cols-4'
    >
      <div className={KPI_CARD_CLASS} data-slot='kpi-online-channels'>
        <div className='flex items-center justify-between gap-2'>
          <div className='flex min-w-0 items-center gap-2'>
            <span
              aria-hidden='true'
              className='flex size-6 shrink-0 items-center justify-center rounded-[7px] bg-emerald-500/12 text-emerald-600 dark:bg-emerald-400/15 dark:text-emerald-400'
            >
              <Check className='size-3.5' strokeWidth={2.5} />
            </span>
            <span className='text-muted-foreground truncate text-xs font-medium'>
              {t('Online channels')}
            </span>
          </div>
          <span
            className={cn(
              'inline-flex shrink-0 items-center gap-1 rounded-full px-2 py-0.5 text-[11px] leading-tight font-medium',
              onlineBadge.pillClass
            )}
          >
            {onlineBadge.dotClass ? (
              <span
                aria-hidden='true'
                className={cn('size-1.5 rounded-full', onlineBadge.dotClass)}
              />
            ) : null}
            {t(onlineBadge.labelKey)}
          </span>
        </div>
        <div className='mt-3 flex items-baseline gap-1 tabular-nums'>
          <span className='text-foreground text-[26px] leading-none font-bold tracking-tight'>
            {props.stats.online}
          </span>
          <span
            aria-hidden='true'
            className='text-muted-foreground/55 text-[19px] leading-none font-medium'
          >
            /
          </span>
          <span className='text-muted-foreground/80 text-[20px] leading-none font-semibold'>
            {props.stats.total}
          </span>
        </div>
      </div>

      <div className={KPI_CARD_CLASS} data-slot='kpi-success-rate'>
        <div className='flex items-center justify-between gap-2'>
          <div className='flex min-w-0 items-center gap-2'>
            <span
              aria-hidden='true'
              className='flex size-6 shrink-0 items-center justify-center rounded-[7px] bg-teal-500/12 text-teal-600 dark:bg-teal-400/15 dark:text-teal-300'
            >
              <Percent className='size-3.5' strokeWidth={2.25} />
            </span>
            <span className='text-muted-foreground truncate text-xs font-medium'>
              {t('Global avg. success rate')}
            </span>
          </div>
          <span
            className={cn(
              'inline-flex shrink-0 items-center rounded-full px-2 py-0.5 text-[11px] leading-tight font-medium',
              successBadge.pillClass
            )}
          >
            {t(successBadge.labelKey)}
          </span>
        </div>
        <div className='mt-3 tabular-nums'>
          <span
            className={cn(
              'text-[26px] leading-none font-bold tracking-tight',
              successBadge.valueClass
            )}
          >
            {props.stats.avgSuccessRate === null
              ? '--'
              : `${props.stats.avgSuccessRate.toFixed(2)}%`}
          </span>
        </div>
      </div>

      <div className={KPI_CARD_CLASS} data-slot='kpi-first-token'>
        <div className='flex items-center justify-between gap-2'>
          <div className='flex min-w-0 items-center gap-2'>
            <span
              aria-hidden='true'
              className='flex size-6 shrink-0 items-center justify-center rounded-[7px] bg-slate-500/10 text-slate-600 dark:bg-white/[0.07] dark:text-slate-300'
            >
              <Timer className='size-3.5' strokeWidth={2.25} />
            </span>
            <span className='text-muted-foreground truncate text-xs font-medium'>
              {t('Avg. first token latency')}
            </span>
          </div>
          <span
            className={cn(
              'inline-flex shrink-0 items-center rounded-full px-2 py-0.5 text-[11px] leading-tight font-medium',
              NEUTRAL_PILL_CLASS
            )}
          >
            {t('Network average')}
          </span>
        </div>
        <div className='mt-3 flex items-baseline gap-1 tabular-nums'>
          <span className='text-foreground text-[26px] leading-none font-bold tracking-tight'>
            {props.stats.avgFirstTokenMs === null
              ? '--'
              : props.stats.avgFirstTokenMs.toLocaleString()}
          </span>
          {props.stats.avgFirstTokenMs !== null ? (
            <span className='text-muted-foreground text-sm font-medium'>
              ms
            </span>
          ) : null}
        </div>
      </div>

      <div className={KPI_CARD_CLASS} data-slot='kpi-anomalies'>
        <div className='flex items-center justify-between gap-2'>
          <div className='flex min-w-0 items-center gap-2'>
            <span
              aria-hidden='true'
              className={cn(
                'flex size-6 shrink-0 items-center justify-center rounded-[7px]',
                hasAnomalies
                  ? 'bg-amber-500/12 text-amber-600 dark:bg-amber-400/15 dark:text-amber-400'
                  : 'bg-emerald-500/12 text-emerald-600 dark:bg-emerald-400/15 dark:text-emerald-400'
              )}
            >
              {hasAnomalies ? (
                <AlertTriangle className='size-3.5' strokeWidth={2.25} />
              ) : (
                <Check className='size-3.5' strokeWidth={2.5} />
              )}
            </span>
            <span className='text-muted-foreground truncate text-xs font-medium'>
              {t('Anomalies')}
            </span>
          </div>
          <span
            className={cn(
              'inline-flex shrink-0 items-center rounded-full px-2 py-0.5 text-[11px] leading-tight font-medium',
              hasAnomalies
                ? 'bg-amber-500/12 text-amber-700 dark:bg-amber-400/15 dark:text-amber-300'
                : 'bg-emerald-500/12 text-emerald-700 dark:bg-emerald-400/15 dark:text-emerald-300'
            )}
          >
            {hasAnomalies ? t('Needs attention') : t('All clear')}
          </span>
        </div>
        <div className='mt-3 flex items-baseline gap-1.5 tabular-nums'>
          <span
            className={cn(
              'text-[26px] leading-none font-bold tracking-tight',
              hasAnomalies
                ? 'text-amber-600 dark:text-amber-400'
                : 'text-foreground'
            )}
          >
            {props.stats.abnormal}
          </span>
          <span
            className={cn(
              'text-sm font-medium',
              hasAnomalies
                ? 'text-amber-600/90 dark:text-amber-400/90'
                : 'text-muted-foreground'
            )}
          >
            {anomalyUnit}
          </span>
        </div>
      </div>
    </section>
  )
}
