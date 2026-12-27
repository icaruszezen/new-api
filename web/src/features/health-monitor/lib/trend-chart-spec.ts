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
import type { HealthWindow, TrendMetricKey, TrendPoint } from '../types'
import { formatBucketLabel, formatBucketTooltipTitle } from './format'

export function buildTrendChartSpec(options: {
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

  const formatAxisBucket = (raw: string | number) => {
    const ts = Number(raw)
    if (!Number.isFinite(ts) || ts <= 0) return String(raw)
    return formatBucketLabel(ts, options.window)
  }

  const formatTitleBucket = (datum: Record<string, unknown> | undefined) => {
    const ts = Number(datum?.bucketKey)
    if (!Number.isFinite(ts) || ts <= 0) return ''
    return formatBucketTooltipTitle(ts, options.window)
  }

  if (options.metric === 'volume') {
    // Stack only mutually exclusive outcomes (Success + Failed) so total bar height equals
    // exact volume, and overlay Retries as a line series to avoid double-counting.
    const barValues = options.trend.flatMap((p) => {
      const bucketKey = String(p.ts)
      return [
        {
          bucketKey,
          series: options.labels.successCount,
          value: p.success_count,
        },
        {
          bucketKey,
          series: options.labels.errorCount,
          value: p.error_count,
        },
      ]
    })
    const retryLineValues = options.trend.map((p) => ({
      bucketKey: String(p.ts),
      series: options.labels.retryCount,
      value: p.retry_count,
    }))

    return {
      type: 'common' as const,
      data: [
        { id: 'health-volume-bars', values: barValues },
        { id: 'health-volume-retries', values: retryLineValues },
      ],
      series: [
        {
          type: 'bar' as const,
          id: 'health-volume-bar-series',
          dataId: 'health-volume-bars',
          xField: 'bucketKey',
          yField: 'value',
          seriesField: 'series',
          stack: true,
        },
        {
          type: 'line' as const,
          id: 'health-volume-retry-series',
          dataId: 'health-volume-retries',
          xField: 'bucketKey',
          yField: 'value',
          seriesField: 'series',
          line: {
            style: { lineWidth: 2 },
          },
          point: {
            visible: options.trend.length <= 24,
            style: { size: 4 },
          },
        },
      ],
      color: {
        type: 'ordinal' as const,
        domain: [
          options.labels.successCount,
          options.labels.errorCount,
          options.labels.retryCount,
        ],
        range: ['#10b981', '#f43f5e', '#f59e0b'],
      },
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
          type: 'band' as const,
          label: {
            style: { fill: textColor, fontSize: 11 },
            autoLimit: true,
            autoHide: true,
            formatMethod: formatAxisBucket,
          },
          tick: { visible: false },
          domainLine: { style: { stroke: gridColor } },
        },
        {
          orient: 'left' as const,
          type: 'linear' as const,
          min: 0,
          label: { style: { fill: textColor, fontSize: 11 } },
          grid: { style: { stroke: gridColor, lineDash: [3, 3] } },
          domainLine: { visible: false },
          tick: { visible: false },
        },
      ],
      tooltip: {
        mark: { visible: false },
        dimension: {
          visible: true,
          title: {
            value: formatTitleBucket,
          },
        },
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
      bucketKey: String(p.ts),
      value: val,
      requests: p.total_count,
    }
  })

  return {
    type: 'area' as const,
    data: [{ id: 'health-rate', values }],
    xField: 'bucketKey',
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
          formatMethod: formatAxisBucket,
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
        title: {
          value: formatTitleBucket,
        },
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
