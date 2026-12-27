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
import type {
  GroupFilterMode,
  HealthErrorKind,
  HealthStatus,
  HealthWindow,
  TrendMetricKey,
} from './types'

export const HEALTH_WINDOW_OPTIONS: readonly {
  value: HealthWindow
  labelKey: string
}[] = [
  { value: '1h', labelKey: 'Last 1 hour' },
  { value: '6h', labelKey: 'Last 6 hours' },
  { value: '24h', labelKey: 'Last 24 hours' },
  { value: '7d', labelKey: 'Last 7 days' },
] as const

export const GROUP_FILTER_OPTIONS: readonly {
  value: GroupFilterMode
  labelKey: string
}[] = [
  { value: 'all', labelKey: 'All' },
  { value: 'active', labelKey: 'With traffic' },
  { value: 'abnormal', labelKey: 'Abnormal only' },
] as const

export const ERROR_KIND_OPTIONS: readonly {
  value: HealthErrorKind
  labelKey: string
}[] = [
  { value: 'all', labelKey: 'All errors' },
  { value: 'final', labelKey: 'Final failures' },
  { value: 'retry', labelKey: 'Retry failures' },
] as const

export const TREND_METRIC_OPTIONS: readonly {
  value: TrendMetricKey
  labelKey: string
}[] = [
  { value: 'success_rate', labelKey: 'Success rate' },
  { value: 'cache_hit_rate', labelKey: 'Cache hit rate' },
  { value: 'retry_rate', labelKey: 'Retry rate' },
  { value: 'volume', labelKey: 'Requests & Errors' },
] as const

export const HEALTH_STATUS_META: Record<
  HealthStatus,
  {
    labelKey: string
    dotClass: string
    badgeClass: string
    textClass: string
  }
> = {
  healthy: {
    labelKey: 'Healthy',
    dotClass: 'bg-emerald-500',
    badgeClass:
      'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400',
    textClass: 'text-emerald-600 dark:text-emerald-400',
  },
  degraded: {
    labelKey: 'Degraded',
    dotClass: 'bg-amber-500',
    badgeClass:
      'border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-400',
    textClass: 'text-amber-600 dark:text-amber-400',
  },
  critical: {
    labelKey: 'Critical',
    dotClass: 'bg-rose-500',
    badgeClass:
      'border-rose-500/30 bg-rose-500/10 text-rose-700 dark:text-rose-400',
    textClass: 'text-rose-600 dark:text-rose-400',
  },
  idle: {
    labelKey: 'No traffic',
    dotClass: 'bg-muted-foreground/40',
    badgeClass: 'border-border bg-muted/60 text-muted-foreground',
    textClass: 'text-muted-foreground',
  },
}

export const HEALTH_AUTO_REFRESH_MS = 60 * 1000
