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
import { api, type ApiRequestConfig } from '@/lib/api'

const BASE_URL = '/api/od-hub'
const WRITE_REQUEST_CONFIG: ApiRequestConfig = { skipBusinessError: true }

export interface ODApiResponse<T> {
  success: boolean
  message: string
  data?: T
}

export interface ODConfigView {
  enabled: boolean
  base_url: string
  key_count: number
  disabled_key_count?: number
  masked_keys: string[]
  proxy: string
  managed_channel_id: number
  managed_channel_status: number
  channel_priority: number
  channel_weight: number
  drift_check_enabled: boolean
  drift_check_interval_min: number
  drift_threshold_pct: number
  last_catalog_sync_at: number
  last_drift_check_at: number
  updated_at: number
  enabled_model_count: number
  drifted_model_count: number
  drifted_models: string[]
  video_proxy_warning?: string
}

export interface ODSyncResult {
  managed_channel_id: number
  managed_channel_status: number
  enabled_model_count: number
  ability_count: number
  synced_prices: Record<string, number>
  conflicting_models?: Record<string, string[]>
}

export interface ODUpdateConfigPayload {
  enabled?: boolean
  base_url?: string
  api_keys?: string
  key_mode?: 'replace' | 'append'
  reset_key_status?: boolean
  proxy?: string
  channel_priority?: number
  channel_weight?: number
  drift_check_enabled?: boolean
  drift_check_interval_min?: number
  drift_threshold_pct?: number
}

export interface ODKeyTestResult {
  index: number
  masked_key: string
  ok: boolean
  status_code: number
  latency_ms: number
  model_count: number
  error?: string
}

export interface ODTestConfigResponse {
  total: number
  ok: number
  failed: number
  results: ODKeyTestResult[]
  video_proxy_warning?: string
}

export interface ODCatalogRefreshResult {
  total_fetched: number
  added_count: number
  updated_count: number
  supported_count: number
  synced_at: number
}

export interface ODUpstreamSpecPrice {
  spec_key: string
  label: string
  unit: string
  usd: number
  credits: number
  waiver_applied: boolean
  price_version?: string
  quote_expires_at?: string
}

export interface ODPriceDriftEntry {
  old: number
  new: number
  pct: number
}

export interface ODEstimateProbeSpec {
  spec_key: string
  label: string
  unit: string
  payload: Record<string, unknown>
}

export interface ODModelView {
  id: number
  upstream_model: string
  public_model: string
  display_name: string
  media_kind: string
  adapter_supported: boolean
  enabled: boolean
  groups: string[]
  billing_mode: 'markup' | 'manual'
  markup_multiplier: number
  site_pricing: Record<string, number>
  upstream_pricing: Record<string, ODUpstreamSpecPrice>
  capabilities: Record<string, unknown>
  probe_specs?: ODEstimateProbeSpec[]
  base_price_spec_key?: string
  has_price_drift: boolean
  price_drift: Record<string, ODPriceDriftEntry>
  last_price_probe_at: number
  updated_at: number
  conflicting_channels?: string[]
}

export interface ODModelsListData {
  models: ODModelView[]
  available_groups: string[]
  group_ratios: Record<string, number>
}

export interface ODUpdateModelPayload {
  public_model?: string
  enabled?: boolean
  groups?: string[]
  billing_mode?: 'markup' | 'manual'
  markup_multiplier?: number
  site_pricing?: Record<string, number>
  clear_price_drift?: boolean
}

export interface ODProbeModelResult {
  upstream_model: string
  public_model: string
  probed_at: number
  upstream_pricing: Record<string, ODUpstreamSpecPrice>
  site_pricing: Record<string, number>
  diff: Record<string, ODPriceDriftEntry>
  has_drift: boolean
}

export interface ODPriceSnapshot {
  id: number
  upstream_model: string
  probed_at: number
  source: 'manual' | 'scheduled'
  pricing: Record<string, ODUpstreamSpecPrice>
  diff: Record<string, ODPriceDriftEntry>
  has_drift: boolean
}

export interface ODSimulateRequest {
  upstream_model: string
  resolution: string
  duration: number
  group: string
  site_pricing?: Record<string, number>
}

export interface ODSimulateResponse {
  upstream_model: string
  public_model: string
  resolution: string
  duration: number
  group: string
  group_ratio: number
  base_price_usd: number
  resolution_ratio: number
  upstream_unit_usd: number
  upstream_cost_usd: number
  site_unit_usd: number
  site_charge_quota: number
  site_charge_usd: number
  profit_usd: number
  profit_margin_pct: number
  quota_per_unit: number
}

export interface ODOverviewBreakdownRow {
  model: string
  resolution: string
  task_count: number
  succeeded_count: number
  failed_count: number
  total_seconds: number
  success_rate_pct: number
  avg_latency_seconds: number
  revenue_usd: number
  estimated_cost_usd: number
  estimated_profit_usd: number
}

export interface ODOverviewStats {
  managed_channel_id: number
  start_timestamp: number
  end_timestamp: number
  total_tasks: number
  succeeded_tasks: number
  failed_tasks: number
  in_progress_tasks: number
  success_rate_pct: number
  total_revenue_quota: number
  total_revenue_usd: number
  estimated_upstream_cost_usd: number
  estimated_profit_usd: number
  estimated_margin_pct: number
  month_estimated_cost_usd: number
  monthly_budget_reference_usd: number
  breakdown: ODOverviewBreakdownRow[]
  conflicting_models?: Record<string, string[]>
}

export const odConfigQueryKeys = {
  all: ['od-hub'] as const,
  config: () => [...odConfigQueryKeys.all, 'config'] as const,
  models: () => [...odConfigQueryKeys.all, 'models'] as const,
  snapshots: (upstreamModel: string) =>
    [...odConfigQueryKeys.all, 'snapshots', upstreamModel] as const,
  overview: (rangeKey: string) =>
    [...odConfigQueryKeys.all, 'overview', rangeKey] as const,
}

export async function getODConfig(): Promise<ODConfigView> {
  const res = await api.get<ODApiResponse<ODConfigView>>(`${BASE_URL}/config`)
  if (!res.data.success || !res.data.data) {
    throw new Error(res.data.message || 'Failed to load OD Hub config')
  }
  return res.data.data
}

export async function updateODConfig(payload: ODUpdateConfigPayload) {
  const res = await api.put<
    ODApiResponse<{ config: ODConfigView; sync: ODSyncResult }>
  >(`${BASE_URL}/config`, payload, WRITE_REQUEST_CONFIG)
  return res.data
}

export async function testODConfig(payload: {
  base_url?: string
  api_keys?: string
  proxy?: string
}) {
  const res = await api.post<ODApiResponse<ODTestConfigResponse>>(
    `${BASE_URL}/config/test`,
    payload,
    WRITE_REQUEST_CONFIG
  )
  return res.data
}

export async function refreshODUpstreamModels() {
  const res = await api.post<ODApiResponse<ODCatalogRefreshResult>>(
    `${BASE_URL}/upstream/models/refresh`,
    {},
    WRITE_REQUEST_CONFIG
  )
  return res.data
}

export async function listODModels(): Promise<ODModelsListData> {
  const res = await api.get<ODApiResponse<ODModelsListData>>(
    `${BASE_URL}/models`
  )
  if (!res.data.success || !res.data.data) {
    throw new Error(res.data.message || 'Failed to load OD Hub models')
  }
  return res.data.data
}

export async function updateODModel(
  upstreamModel: string,
  payload: ODUpdateModelPayload
) {
  const res = await api.put<
    ODApiResponse<{ model: ODModelView; sync: ODSyncResult }>
  >(
    `${BASE_URL}/models/${encodeURIComponent(upstreamModel)}`,
    payload,
    WRITE_REQUEST_CONFIG
  )
  return res.data
}

export async function probeODPricing(upstreamModel?: string) {
  const res = await api.post<ODApiResponse<ODProbeModelResult[]>>(
    `${BASE_URL}/pricing/probe`,
    upstreamModel ? { upstream_model: upstreamModel } : {},
    WRITE_REQUEST_CONFIG
  )
  return res.data
}

export async function listODPriceSnapshots(
  upstreamModel: string,
  limit = 20
): Promise<ODPriceSnapshot[]> {
  const res = await api.get<ODApiResponse<ODPriceSnapshot[]>>(
    `${BASE_URL}/pricing/snapshots`,
    {
      params: { upstream_model: upstreamModel, limit },
    }
  )
  return res.data.data ?? []
}

export async function simulateODPricing(payload: ODSimulateRequest) {
  const res = await api.post<ODApiResponse<ODSimulateResponse>>(
    `${BASE_URL}/pricing/simulate`,
    payload,
    WRITE_REQUEST_CONFIG
  )
  return res.data
}

export async function getODOverview(
  startTimestamp: number,
  endTimestamp: number
): Promise<ODOverviewStats> {
  const res = await api.get<ODApiResponse<ODOverviewStats>>(
    `${BASE_URL}/overview`,
    {
      params: {
        start_timestamp: startTimestamp,
        end_timestamp: endTimestamp,
      },
    }
  )
  if (!res.data.success || !res.data.data) {
    throw new Error(res.data.message || 'Failed to load OD Hub overview')
  }
  return res.data.data
}

export async function syncODManagedChannel() {
  const res = await api.post<ODApiResponse<ODSyncResult>>(
    `${BASE_URL}/sync`,
    {},
    WRITE_REQUEST_CONFIG
  )
  return res.data
}
