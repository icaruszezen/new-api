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
import { VChart } from '@visactor/react-vchart'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { useChartTheme } from '@/lib/use-chart-theme'
import { cn } from '@/lib/utils'
import { VCHART_OPTION } from '@/lib/vchart'

import { TREND_METRIC_OPTIONS } from '../constants'
import { buildTrendChartSpec } from '../lib/trend-chart-spec'
import type { HealthWindow, TrendMetricKey, TrendPoint } from '../types'

export function HealthTrendChart(props: {
  trend: TrendPoint[]
  window: HealthWindow
  loading: boolean
  title?: string
  compact?: boolean
}) {
  const { t } = useTranslation()
  const [metric, setMetric] = useState<TrendMetricKey>('success_rate')
  const { resolvedTheme, themeReady } = useChartTheme()

  const hasAnyTraffic = useMemo(
    () => props.trend.some((p) => p.total_count > 0 || p.retry_count > 0),
    [props.trend]
  )

  const spec = useMemo(() => {
    if (!hasAnyTraffic || props.trend.length === 0) return null
    return buildTrendChartSpec({
      trend: props.trend,
      window: props.window,
      metric,
      resolvedTheme,
      labels: {
        successRate: t('Success rate'),
        cacheHitRate: t('Cache hit rate'),
        retryRate: t('Retry rate'),
        successCount: t('Success'),
        errorCount: t('Failed'),
        retryCount: t('Retries'),
      },
    })
  }, [hasAnyTraffic, props.trend, props.window, metric, resolvedTheme, t])

  const heightClass = props.compact ? 'h-48' : 'h-56'

  let chartBody = null
  if (!themeReady || (props.loading && props.trend.length === 0)) {
    chartBody = <Skeleton className={cn('w-full rounded-lg', heightClass)} />
  } else if (!hasAnyTraffic || !spec) {
    chartBody = (
      <div
        className={cn(
          'text-muted-foreground flex items-center justify-center rounded-lg border border-dashed text-xs',
          heightClass
        )}
      >
        {t('No traffic data in the selected time window')}
      </div>
    )
  } else {
    chartBody = (
      <div className={cn('w-full', heightClass)}>
        <VChart spec={spec} option={VCHART_OPTION} />
      </div>
    )
  }

  return (
    <Card className='py-3 shadow-xs'>
      <CardHeader className='flex flex-row flex-wrap items-center justify-between gap-2 px-4 pb-2'>
        <CardTitle className='text-sm font-semibold'>
          {props.title ?? t('Health trend')}
        </CardTitle>
        <div
          role='group'
          aria-label={t('Trend metric')}
          className='bg-muted inline-flex flex-wrap rounded-lg p-0.5'
        >
          {TREND_METRIC_OPTIONS.map((opt) => {
            const active = metric === opt.value
            return (
              <button
                key={opt.value}
                type='button'
                aria-pressed={active}
                onClick={() => setMetric(opt.value)}
                className={cn(
                  'rounded-md px-2 py-1 text-[11px] font-medium transition-colors',
                  active
                    ? 'bg-background text-foreground shadow-xs'
                    : 'text-muted-foreground hover:text-foreground'
                )}
              >
                {t(opt.labelKey)}
              </button>
            )
          })}
        </div>
      </CardHeader>
      <CardContent className='px-4'>{chartBody}</CardContent>
    </Card>
  )
}
