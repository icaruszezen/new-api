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
export type HealthWindow = '1h' | '6h' | '24h' | '7d'

export type HealthStatus = 'critical' | 'degraded' | 'healthy' | 'idle'

export type HealthDetailTab = 'channels' | 'models' | 'errors'

export type HealthErrorKind = 'all' | 'final' | 'retry'

export type GroupFilterMode = 'all' | 'active' | 'abnormal'

export type TrendMetricKey =
  | 'success_rate'
  | 'cache_hit_rate'
  | 'retry_rate'
  | 'volume'

export interface WindowSpec {
  window: HealthWindow
  granularity: number
  start_ts: number
  end_ts: number
  bucket_count: number
}

export interface CollectorStatus {
  log_consume_enabled: boolean
  error_log_enabled: boolean
  backfill_completed: boolean
  backfill_completed_at: number
  syncing: boolean
  last_sync_at: number
  last_sync_error?: string
  last_processed_rows: number
}

export interface MetricSummary {
  health_status: HealthStatus
  total_count: number
  success_count: number
  error_count: number
  ignored_errors: number
  success_rate: number | null
  raw_success_rate: number | null
  avg_latency_ms: number
  latency_sample_count: number
  avg_ttft_ms: number
  ttft_sample_count: number
  cache_hit_rate: number | null
  cache_write_rate: number | null
  cache_total_rate: number | null
  cache_input_tokens: number
  cache_read_tokens: number
  cache_write_tokens: number
  cache_sample_count: number
  cached_request_count: number
  retried_request_count: number
  retried_success_count: number
  retry_rate: number | null
  retry_recovery_rate: number | null
  same_channel_retries: number
  cross_channel_retries: number
  retry_switch_out_count: number
}

export interface GroupHealthItem extends MetricSummary {
  group: string
  enabled_channel_count: number
  total_channel_count: number
}

export interface ChannelHealthItem extends MetricSummary {
  channel_id: number
  channel_name: string
  channel_type: number
  status: number
  priority: number
  weight: number
  groups: string[]
  multi_group: boolean
  deleted: boolean
  removed_from_group: boolean
}

export interface ModelHealthItem extends MetricSummary {
  model_name: string
}

export interface TrendPoint {
  ts: number
  total_count: number
  success_count: number
  error_count: number
  retry_count: number
  success_rate: number | null
  cache_hit_rate: number | null
  retry_rate: number | null
  avg_ttft_ms: number
}

export interface ErrorSummaryItem {
  fingerprint_hash: string
  status_code: number
  error_type: string
  error_code: string
  normalized_message: string
  sample_message: string
  sample_request_id: string
  is_retry_error: boolean
  is_ignored: boolean
  is_retry_exhausted: boolean
  is_group_level: boolean
  group_name: string
  channel_id: number
  channel_name: string
  model_name: string
  count: number
  share: number
  last_seen_at: number
}

export interface RecentErrorItem {
  id: number
  created_at: number
  log_type: number
  is_retry_error: boolean
  is_ignored: boolean
  is_retry_exhausted: boolean
  is_group_level: boolean
  group_name: string
  channel_id: number
  channel_name: string
  model_name: string
  username: string
  token_name: string
  use_time: number
  is_stream: boolean
  request_id: string
  upstream_request_id: string
  status_code: number
  error_type: string
  error_code: string
  message: string
  real_error?: string
  retry_exhausted_reason?: string
  use_channel?: string[]
}

export interface HealthOverviewResponse {
  collector: CollectorStatus
  window: WindowSpec
  summary: MetricSummary
  groups: GroupHealthItem[]
  available_models: string[]
}

export interface HealthDetailResponse {
  window: WindowSpec
  scope: 'global' | 'group' | 'channel'
  group: string
  channel_id?: number
  channel_name?: string
  channel_deleted?: boolean
  target: MetricSummary
  trend: TrendPoint[]
  channels: ChannelHealthItem[]
  models: ModelHealthItem[]
  errors: ErrorSummaryItem[]
  total_error_count: number
}

export interface HealthRecentErrorsResponse {
  window: WindowSpec
  items: RecentErrorItem[]
}

export interface HealthQueryParams {
  window: HealthWindow
  group?: string
  channelId?: number
  model?: string
  errorKind?: HealthErrorKind
  includeIgnored: boolean
  excludeUncached: boolean
}
