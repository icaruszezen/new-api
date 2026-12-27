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
import {
  Activity,
  AlertCircle,
  CheckCircle2,
  DatabaseZap,
  Repeat2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

import {
  formatCompactNumber,
  formatLatencyMs,
  formatMs,
  formatPercent,
  getRateToneClass,
} from '../lib/format'
import type { MetricSummary } from '../types'

export function KpiOverview(props: {
  summary?: MetricSummary
  loading: boolean
  includeIgnored: boolean
  excludeUncached: boolean
}) {
  const { t } = useTranslation()
  const s = props.summary

  if (props.loading && !s) {
    return (
      <div className='grid grid-cols-2 gap-3 lg:grid-cols-5'>
        {['reqs', 'success', 'cache', 'retry', 'errors'].map((key) => (
          <Card key={key} className='py-3'>
            <CardContent className='space-y-2 px-4'>
              <Skeleton className='h-3.5 w-20' />
              <Skeleton className='h-7 w-24' />
              <Skeleton className='h-3 w-28' />
            </CardContent>
          </Card>
        ))}
      </div>
    )
  }

  const totalCount = s?.total_count ?? 0
  const successCount = s?.success_count ?? 0
  const errorCount = s?.error_count ?? 0
  const ignoredErrors = s?.ignored_errors ?? 0

  return (
    <div
      data-slot='health-kpi-overview'
      className='grid grid-cols-2 gap-3 lg:grid-cols-5'
    >
      {/* Total Requests & Latency */}
      <Tooltip>
        <TooltipTrigger
          render={
            <Card className='cursor-default py-3 shadow-xs'>
              <CardContent className='space-y-1 px-4'>
                <div className='text-muted-foreground flex items-center justify-between text-xs'>
                  <span>{t('Total requests')}</span>
                  <Activity className='size-3.5 shrink-0' aria-hidden='true' />
                </div>
                <div className='text-xl font-semibold tracking-tight tabular-nums sm:text-2xl'>
                  {formatCompactNumber(totalCount)}
                </div>
                <div className='text-muted-foreground flex flex-wrap items-center gap-x-2 text-[11px] tabular-nums'>
                  <span>
                    {t('Avg latency')}:{' '}
                    {formatLatencyMs(s?.avg_latency_ms, s?.latency_sample_count)}
                  </span>
                  <span>TTFT: {formatMs(s?.avg_ttft_ms)}</span>
                </div>
              </CardContent>
            </Card>
          }
        />
        <TooltipContent side='bottom' className='max-w-xs'>
          <div className='space-y-1 text-xs'>
            <div>
              {t(
                'Avg latency is estimated from second-precision consumption logs (with streaming TTFT as a lower bound for sub-second requests).'
              )}
            </div>
          </div>
        </TooltipContent>
      </Tooltip>

      {/* Success Rate */}
      <Card className='py-3 shadow-xs'>
        <CardContent className='space-y-1 px-4'>
          <div className='text-muted-foreground flex items-center justify-between text-xs'>
            <span>
              {props.includeIgnored
                ? t('Raw success rate')
                : t('Effective success rate')}
            </span>
            <CheckCircle2 className='size-3.5 shrink-0' aria-hidden='true' />
          </div>
          <div
            className={cn(
              'text-xl font-semibold tracking-tight tabular-nums sm:text-2xl',
              getRateToneClass(s?.success_rate, 'success')
            )}
          >
            {formatPercent(s?.success_rate)}
          </div>
          <div className='text-muted-foreground text-[11px] tabular-nums'>
            {t('Success')}: {formatCompactNumber(successCount)}
            {!props.includeIgnored && ignoredErrors > 0 && (
              <span className='ml-1.5'>
                ({t('Raw')}: {formatPercent(s?.raw_success_rate)})
              </span>
            )}
          </div>
        </CardContent>
      </Card>

      {/* Cache Hit Rate */}
      <Tooltip>
        <TooltipTrigger
          render={
            <Card className='cursor-default py-3 shadow-xs'>
              <CardContent className='space-y-1 px-4'>
                <div className='text-muted-foreground flex items-center justify-between text-xs'>
                  <span>{t('Cache hit rate')}</span>
                  <DatabaseZap
                    className='size-3.5 shrink-0'
                    aria-hidden='true'
                  />
                </div>
                <div
                  className={cn(
                    'text-xl font-semibold tracking-tight tabular-nums sm:text-2xl',
                    getRateToneClass(s?.cache_hit_rate, 'cache')
                  )}
                >
                  {formatPercent(s?.cache_hit_rate)}
                </div>
                <div className='text-muted-foreground flex flex-wrap items-center gap-x-2 text-[11px] tabular-nums'>
                  <span>
                    {t('Write')}: {formatPercent(s?.cache_write_rate)}
                  </span>
                  <span>
                    {t('Total')}: {formatPercent(s?.cache_total_rate)}
                  </span>
                </div>
              </CardContent>
            </Card>
          }
        />
        <TooltipContent side='bottom' className='max-w-xs'>
          <div className='space-y-1 text-xs'>
            <div className='font-medium'>
              {props.excludeUncached
                ? t('Cache metrics (cached requests only)')
                : t('Cache metrics (all eligible requests)')}
            </div>
            <div>
              {t('Cache read')}:{' '}
              {formatCompactNumber(s?.cache_read_tokens ?? 0)} (
              {formatPercent(s?.cache_hit_rate)})
            </div>
            <div>
              {t('Cache write')}:{' '}
              {formatCompactNumber(s?.cache_write_tokens ?? 0)} (
              {formatPercent(s?.cache_write_rate)})
            </div>
            <div>
              {t('Total input')}:{' '}
              {formatCompactNumber(s?.cache_input_tokens ?? 0)}
            </div>
          </div>
        </TooltipContent>
      </Tooltip>

      {/* Retry Rate & Recovery */}
      <Tooltip>
        <TooltipTrigger
          render={
            <Card className='cursor-default py-3 shadow-xs'>
              <CardContent className='space-y-1 px-4'>
                <div className='text-muted-foreground flex items-center justify-between text-xs'>
                  <span>{t('Retry rate')}</span>
                  <Repeat2 className='size-3.5 shrink-0' aria-hidden='true' />
                </div>
                <div
                  className={cn(
                    'text-xl font-semibold tracking-tight tabular-nums sm:text-2xl',
                    getRateToneClass(s?.retry_rate, 'retry')
                  )}
                >
                  {formatPercent(s?.retry_rate)}
                </div>
                <div className='text-muted-foreground text-[11px] tabular-nums'>
                  {t('Recovery')}: {formatPercent(s?.retry_recovery_rate)} (
                  {formatCompactNumber(s?.retried_request_count ?? 0)})
                </div>
              </CardContent>
            </Card>
          }
        />
        <TooltipContent side='bottom' className='max-w-xs'>
          <div className='space-y-1 text-xs'>
            <div>
              {t('Retried requests')}:{' '}
              {formatCompactNumber(s?.retried_request_count ?? 0)}
            </div>
            <div>
              {t('Recovered after retry')}:{' '}
              {formatCompactNumber(s?.retried_success_count ?? 0)} (
              {formatPercent(s?.retry_recovery_rate)})
            </div>
            <div>
              {t('Same-channel retries')}:{' '}
              {formatCompactNumber(s?.same_channel_retries ?? 0)}
            </div>
            <div>
              {t('Cross-channel failovers')}:{' '}
              {formatCompactNumber(s?.cross_channel_retries ?? 0)}
            </div>
          </div>
        </TooltipContent>
      </Tooltip>

      {/* Error Count */}
      <Card className='col-span-2 py-3 shadow-xs lg:col-span-1'>
        <CardContent className='space-y-1 px-4'>
          <div className='text-muted-foreground flex items-center justify-between text-xs'>
            <span>{t('Failed requests')}</span>
            <AlertCircle className='size-3.5 shrink-0' aria-hidden='true' />
          </div>
          <div
            className={cn(
              'text-xl font-semibold tracking-tight tabular-nums sm:text-2xl',
              errorCount > 0
                ? 'text-rose-600 dark:text-rose-400'
                : 'text-foreground'
            )}
          >
            {formatCompactNumber(errorCount)}
          </div>
          <div className='text-muted-foreground text-[11px] tabular-nums'>
            {t('Client ignored')}: {formatCompactNumber(ignoredErrors)}
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
