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

/** Beat status codes shared with the backend status bar colours. */
export const BEAT_STATUS_UP = 1
export const BEAT_STATUS_SLOW = 2
export const BEAT_STATUS_DOWN = 3

export type MonitorStatus = 'up' | 'degraded' | 'down' | 'unknown'

export type Beat = {
  ts: number
  status: number
  success_rate?: number | null
}

/**
 * Public status card payload. The backend deliberately omits group, channel,
 * probe model, and offset configuration so the page stays safe without auth.
 */
export type MonitorView = {
  id: string
  name: string
  icon: string
  status: MonitorStatus
  avg_ttft_ms: number
  /** Null means no samples yet; 0 means every sample failed. */
  uptime: number | null
  /** Present only when show_cache_rate is enabled and samples exist. */
  cache_rate?: number | null
  beats: Beat[]
}

export type ChannelMonitoringStatus = {
  enabled: boolean
  show_cache_rate: boolean
  sample_window_seconds: number
  /** Slot count behind the 4-hour availability trend bar (48 × 5m). */
  beat_limit: number
  /** Unix timestamp (seconds) of the earliest 5-minute slot in the bar. */
  window_start_ts?: number
  monitors: MonitorView[]
}

/** Admin-side monitor configuration. */
export type ChannelMonitor = {
  id: string
  name: string
  group: string
  model: string
  icon?: string
  enabled: boolean
  sort: number
  /** Empty = auto-detect; otherwise explicit endpoint protocol for idle probes. */
  probe_endpoint_type?: string
  /** recent = last 4 hours (48 × 5m); all = retained hourly totals. */
  uptime_scope?: string
  /** all = retained hourly totals (default); period = custom rolling hours. */
  cache_rate_scope?: string
  /** Rolling window in hours when cache_rate_scope is period. */
  cache_rate_period_hours?: number
  /** Display-only percentage adjustment (-100 to +100). */
  cache_rate_offset?: number
}

export type AdminMonitor = ChannelMonitor & {
  resolved_icon: string
}

export type ChannelMonitorsConfig = {
  enabled: boolean
  show_cache_rate: boolean
  cache_rate_exclude_uncached: boolean
  max_cache_rate_period_hours: number
  monitors: AdminMonitor[]
}
