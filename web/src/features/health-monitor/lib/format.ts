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

import type { HealthWindow } from '../types'

export function formatPercent(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) return '--'
  if (value === 100) return '100%'
  if (value === 0) return '0%'
  return `${value.toFixed(value >= 10 ? 1 : 2)}%`
}

export function formatCompactNumber(value: number): string {
  if (!Number.isFinite(value) || value === 0) return '0'
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(1)}M`
  if (value >= 10_000) return `${(value / 1_000).toFixed(1)}K`
  return value.toLocaleString()
}

export function formatMs(ms: number | null | undefined): string {
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return '--'
  if (ms >= 1000) return `${(ms / 1000).toFixed(2)}s`
  return `${Math.round(ms)}ms`
}

export function formatLatencyMs(
  ms: number | null | undefined,
  sampleCount?: number
): string {
  if (sampleCount !== undefined && sampleCount <= 0) return '--'
  if (ms == null || !Number.isFinite(ms) || ms < 0) return '--'
  if (ms === 0) {
    return sampleCount !== undefined && sampleCount > 0 ? '<1s' : '--'
  }
  return formatMs(ms)
}

export function formatBucketLabel(ts: number, window: HealthWindow): string {
  const d = dayjs.unix(ts)
  if (window === '7d') {
    return d.format('MM-DD HH:00')
  }
  return d.format('HH:mm')
}

export function formatBucketTooltipTitle(
  ts: number,
  window: HealthWindow
): string {
  const d = dayjs.unix(ts)
  if (window === '7d') {
    return d.format('MM-DD HH:00')
  }
  return d.format('MM-DD HH:mm')
}

export function formatTimestamp(ts: number): string {
  if (!ts || ts <= 0) return '--'
  return dayjs.unix(ts).format('MM-DD HH:mm:ss')
}

export function getRateToneClass(
  value: number | null | undefined,
  mode: 'success' | 'retry' | 'cache'
): string {
  if (value == null || !Number.isFinite(value)) {
    return 'text-muted-foreground'
  }
  if (mode === 'success') {
    if (value >= 98) return 'text-emerald-600 dark:text-emerald-400'
    if (value >= 90) return 'text-amber-600 dark:text-amber-400'
    return 'text-rose-600 dark:text-rose-400'
  }
  if (mode === 'retry') {
    if (value >= 10) return 'text-amber-600 dark:text-amber-400'
    if (value > 0) return 'text-foreground'
    return 'text-muted-foreground'
  }
  if (value >= 50) return 'text-emerald-600 dark:text-emerald-400'
  if (value >= 20) return 'text-sky-600 dark:text-sky-400'
  return 'text-foreground'
}

export function buildUsageLogsSearch(options: {
  group?: string
  channelId?: number
  model?: string
  requestId?: string
  errorOnly?: boolean
  startTs?: number
  endTs?: number
  granularity?: number
}) {
  const search: {
    group?: string
    channel?: string
    model?: string
    requestId?: string
    type?: ('5' | '8')[]
    startTime?: number
    endTime?: number
  } = {}

  if (options.group && options.group !== 'unknown') {
    search.group = options.group
  }
  if (typeof options.channelId === 'number' && options.channelId > 0) {
    search.channel = String(options.channelId)
  }
  if (options.model && options.model !== 'unknown') {
    search.model = options.model
  }
  if (options.requestId) {
    search.requestId = options.requestId
  }
  if (options.errorOnly) {
    search.type = ['5', '8']
  }
  // Usage logs search params expect Unix timestamps in milliseconds.
  // endTs is the start of the final bucket, so extend by granularity to include the live bucket.
  if (options.startTs && options.startTs > 0) {
    search.startTime = options.startTs * 1000
  }
  if (options.endTs && options.endTs > 0) {
    const endSec =
      options.endTs +
      (options.granularity && options.granularity > 0 ? options.granularity : 0)
    search.endTime = endSec * 1000
  }
  return search
}

export function buildChannelsPageSearch(options: {
  group?: string
  channelName?: string
}) {
  const search: {
    group?: string[]
    filter?: string
  } = {}
  if (options.group && options.group !== 'unknown') {
    search.group = [options.group]
  }
  if (options.channelName) {
    search.filter = options.channelName
  }
  return search
}
