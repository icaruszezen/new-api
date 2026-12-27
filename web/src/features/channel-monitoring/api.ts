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
  ChannelMonitor,
  ChannelMonitoringStatus,
  ChannelMonitorsConfig,
} from './types'

type ApiResponse<T> = {
  success: boolean
  message: string
  data: T
}

export async function getChannelMonitoringStatus(): Promise<ChannelMonitoringStatus> {
  const res = await api.get<ApiResponse<ChannelMonitoringStatus>>(
    '/api/channel-monitoring/status',
    { skipErrorHandler: true }
  )
  return res.data.data
}

export async function getChannelMonitoringConfig(): Promise<ChannelMonitorsConfig> {
  const res = await api.get<ApiResponse<ChannelMonitorsConfig>>(
    '/api/channel-monitoring/config'
  )
  return res.data.data
}

/**
 * Partial update: omitted fields are left untouched, so toggling a switch
 * does not have to resend the whole monitor list.
 */
export async function updateChannelMonitoringConfig(update: {
  enabled?: boolean
  show_cache_rate?: boolean
  cache_rate_exclude_uncached?: boolean
  monitors?: ChannelMonitor[]
}) {
  const res = await api.put<ApiResponse<ChannelMonitorsConfig>>(
    '/api/channel-monitoring/config',
    update
  )
  return res.data
}

export async function resetChannelMonitor(id: string) {
  const res = await api.post<ApiResponse<null>>(
    `/api/channel-monitoring/${encodeURIComponent(id)}/reset`
  )
  return res.data
}

export async function resetChannelMonitorCacheRate(id: string) {
  const res = await api.post<ApiResponse<null>>(
    `/api/channel-monitoring/${encodeURIComponent(id)}/reset-cache-rate`
  )
  return res.data
}

export async function getGroupModels(
  group: string,
  options?: { probeOnly?: boolean }
): Promise<string[]> {
  const params: Record<string, string | boolean> = { group }
  if (options?.probeOnly) {
    params.probe_only = true
  }
  const res = await api.get<ApiResponse<string[]>>('/api/group/models', {
    params,
  })
  return res.data.data ?? []
}
