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
import { formatBucketLabel } from '../lib/format'
import type { HealthWindow, TrendMetricKey, TrendPoint } from '../types'

function buildTrendChartSpec(options: {
  trend: TrendPoint[]
  window: HealthWindow
  metric: TrendMetricKey
  resolvedTheme: string
  labels: {
    successRate: string
    cacheHitRate: string
    retryRate: string
    successCount: string
    errorCount: string
    retryCount: string
  }
}) {
  const isDark = options.resolvedTheme === 'dark'
  const textColor = isDark
    ? 'rgba(255, 255, 255, 0.68)'
    : 'rgba(15, 23, 42, 0.58)'
  const gridColor = isDark
    ? 'rgba(255, 255, 255, 0.1)'
    : 'rgba(15, 23, 42, 0.08)'

  if (options.metric === 'volume') {
    const values = options.trend.flatMap((p) => {
      const label = formatBucketLabel(p.ts, options.window)
      return [
        {
          time: label,
          series: options.labels.successCount,
          value: p.success_count,
        },
        {
          time: label,
          series: options.labels.errorCount,
          value: p.error_count,
        },
        {
          time: label,
          series: options.labels.retryCount,
          value: p.retry_count,
        },
      ]
    })

    return {
      type: 'bar' as const,
      data: [{ id: 'health-volume', values }],
      xField: 'time',
      yField: 'value',
      seriesField: 'series',
      stack: true,
      color: ['#10b981', '#f43f5e', '#f59e0b'],
      padding: { top: 14, right: 14, bottom: 8, left: 10 },
      legends: {
        visible: true,
        orient: 'top' as const,
        position: 'end' as const,
        item: { label: { style: { fill: textColor, fontSize: 11 } } },
      },
      axes: [
        {
          orient: 'bottom' as const,
          label: {
            style: { fill: textColor, fontSize: 11 },
            autoLimit: true,
            autoHide: true,
          },
          tick: { visible: false },
          domainLine: { style: { stroke: gridColor } },
        },
        {
          orient: 'left' as const,
          min: 0,
          label: { style: { fill: textColor, fontSize: 11 } },
          grid: { style: { stroke: gridColor, lineDash: [3, 3] } },
          domainLine: { visible: false },
          tick: { visible: false },
        },
      ],
      tooltip: {
        mark: { visible: false },
        dimension: { visible: true },
      },
    }
  }

  let seriesColor = '#10b981'
  let seriesName = options.labels.successRate
  if (options.metric === 'cache_hit_rate') {
    seriesColor = '#0ea5e9'
    seriesName = options.labels.cacheHitRate
  } else if (options.metric === 'retry_rate') {
    seriesColor = '#f59e0b'
    seriesName = options.labels.retryRate
  }

  const values = options.trend.map((p) => {
    let val: number | null = p.success_rate
    if (options.metric === 'cache_hit_rate') {
      val = p.cache_hit_rate
    } else if (options.metric === 'retry_rate') {
      val = p.retry_rate
    }
    return {
      time: formatBucketLabel(p.ts, options.window),
      value: val,
      requests: p.total_count,
    }
  })

  return {
    type: 'area' as const,
    data: [{ id: 'health-rate', values }],
    xField: 'time',
    yField: 'value',
    invalidType: 'break' as const,
    smooth: false,
    color: [seriesColor],
    line: {
      style: { lineWidth: 2 },
    },
    area: {
      style: { fillOpacity: 0.14 },
    },
    point: {
      visible: options.trend.length <= 24,
      style: { size: 4 },
    },
    padding: { top: 14, right: 14, bottom: 8, left: 10 },
    axes: [
      {
        orient: 'bottom' as const,
        label: {
          style: { fill: textColor, fontSize: 11 },
          autoLimit: true,
          autoHide: true,
        },
        tick: { visible: false },
        domainLine: { style: { stroke: gridColor } },
      },
      {
        orient: 'left' as const,
        min: 0,
        max: 100,
        label: {
          style: { fill: textColor, fontSize: 11 },
          formatMethod: (v: string | number) => `${v}%`,
        },
        grid: { style: { stroke: gridColor, lineDash: [3, 3] } },
        domainLine: { visible: false },
        tick: { visible: false },
      },
    ],
    tooltip: {
      mark: { visible: false },
      dimension: {
        visible: true,
        content: [
          {
            key: () => seriesName,
            value: (datum: Record<string, unknown> | undefined) => {
              const raw = datum?.value
              if (typeof raw !== 'number' || !Number.isFinite(raw)) return '--'
              return `${raw.toFixed(2)}%`
            },
          },
        ],
      },
    },
  }
}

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
  if (props.loading && props.trend.length === 0) {
    chartBody = <Skeleton className={cn('w-full rounded-lg', heightClass)} />
  } else if (!hasAnyTraffic || !spec || !themeReady) {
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
