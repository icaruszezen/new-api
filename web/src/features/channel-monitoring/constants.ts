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

/** Mirrors pkg/channelmonitor.MaxMonitorNameLength. */
export const MAX_MONITOR_NAME_LENGTH = 64

/** Mirrors pkg/channelmonitor.MaxMonitors. */
export const MAX_MONITORS = 50

/** Mirrors setting/channel_monitoring_setting 1-hour / 5-minute trend bar defaults. */
export const DEFAULT_SAMPLE_WINDOW_SECONDS = 300
export const DEFAULT_BEAT_SLOTS = 12

/** Mirrors pkg/channelmonitor.UptimeScopeRecent / UptimeScopeAll. */
export const UPTIME_SCOPE_RECENT = 'recent'
export const UPTIME_SCOPE_ALL = 'all'

export type UptimeScope = typeof UPTIME_SCOPE_RECENT | typeof UPTIME_SCOPE_ALL

export function normalizeUptimeScope(scope?: string): UptimeScope {
  return scope === UPTIME_SCOPE_ALL ? UPTIME_SCOPE_ALL : UPTIME_SCOPE_RECENT
}

/** Mirrors pkg/channelmonitor cache rate constants. */
export const CACHE_RATE_SCOPE_ALL = 'all'
export const CACHE_RATE_SCOPE_PERIOD = 'period'
export const DEFAULT_CACHE_RATE_PERIOD_HOURS = 24
export const MIN_CACHE_RATE_PERIOD_HOURS = 1
export const DEFAULT_MAX_CACHE_RATE_PERIOD_HOURS = 168
export const CACHE_RATE_PERIOD_PRESETS = [1, 6, 12, 24, 72] as const
export const MIN_CACHE_RATE_OFFSET = -100
export const MAX_CACHE_RATE_OFFSET = 100

export type CacheRateScope =
  | typeof CACHE_RATE_SCOPE_ALL
  | typeof CACHE_RATE_SCOPE_PERIOD

export function normalizeCacheRateScope(scope?: string): CacheRateScope {
  return scope === CACHE_RATE_SCOPE_PERIOD
    ? CACHE_RATE_SCOPE_PERIOD
    : CACHE_RATE_SCOPE_ALL
}

export function normalizeCacheRatePeriodHours(
  hours?: number,
  maxHours = DEFAULT_MAX_CACHE_RATE_PERIOD_HOURS
): number {
  const effectiveMax = Math.max(MIN_CACHE_RATE_PERIOD_HOURS, Math.floor(maxHours))
  if (typeof hours !== 'number' || !Number.isFinite(hours) || hours < MIN_CACHE_RATE_PERIOD_HOURS) {
    return Math.min(DEFAULT_CACHE_RATE_PERIOD_HOURS, effectiveMax)
  }
  return Math.min(Math.floor(hours), effectiveMax)
}

export function formatCacheRateOffset(offset?: number): string {
  if (typeof offset !== 'number' || !Number.isFinite(offset) || offset === 0) {
    return ''
  }
  const sign = offset > 0 ? '+' : ''
  return `${sign}${offset}%`
}
