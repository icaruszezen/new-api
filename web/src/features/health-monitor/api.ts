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
import { api } from '@/lib/api'

import type {
  HealthDetailResponse,
  HealthErrorKind,
  HealthOverviewResponse,
  HealthQueryParams,
  HealthRecentErrorsResponse,
  HealthWindow,
} from './types'

type ApiResponse<T> = {
  success: boolean
  message: string
  data: T
}

function unwrapApiData<T>(payload: ApiResponse<T> | undefined): T {
  if (!payload || payload.success !== true) {
    throw new Error(payload?.message || 'Request failed')
  }
  return payload.data
}

function buildQueryParams(params: HealthQueryParams): Record<string, string> {
  const query: Record<string, string> = {
    window: params.window,
    include_ignored: String(params.includeIgnored),
    exclude_uncached: String(params.excludeUncached),
  }
  if (params.group) {
    query.group = params.group
  }
  if (typeof params.channelId === 'number' && params.channelId > 0) {
    query.channel_id = String(params.channelId)
  }
  if (params.model) {
    query.model = params.model
  }
  if (params.errorKind && params.errorKind !== 'all') {
    query.error_kind = params.errorKind
  }
  return query
}

export async function getHealthMonitorOverview(
  params: HealthQueryParams
): Promise<HealthOverviewResponse> {
  const res = await api.get<ApiResponse<HealthOverviewResponse>>(
    '/api/health-monitor/overview',
    { params: buildQueryParams(params) }
  )
  return unwrapApiData(res.data)
}

export async function getHealthMonitorDetail(
  params: HealthQueryParams
): Promise<HealthDetailResponse> {
  const res = await api.get<ApiResponse<HealthDetailResponse>>(
    '/api/health-monitor/detail',
    { params: buildQueryParams(params) }
  )
  return unwrapApiData(res.data)
}

export async function getHealthMonitorRecentErrors(params: {
  window: HealthWindow
  group?: string
  channelId?: number
  model?: string
  errorKind?: HealthErrorKind
  includeIgnored: boolean
  limit?: number
}): Promise<HealthRecentErrorsResponse> {
  const query: Record<string, string> = {
    window: params.window,
    include_ignored: String(params.includeIgnored),
    limit: String(params.limit ?? 20),
  }
  if (params.group) {
    query.group = params.group
  }
  if (typeof params.channelId === 'number' && params.channelId > 0) {
    query.channel_id = String(params.channelId)
  }
  if (params.model) {
    query.model = params.model
  }
  if (params.errorKind && params.errorKind !== 'all') {
    query.error_kind = params.errorKind
  }
  const res = await api.get<ApiResponse<HealthRecentErrorsResponse>>(
    '/api/health-monitor/recent-errors',
    { params: query }
  )
  return unwrapApiData(res.data)
}
