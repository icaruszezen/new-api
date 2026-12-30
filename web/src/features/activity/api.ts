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

import { ACTIVITY_ALLOWED_SERVED_IMAGE_TYPES } from './constants'
import type {
  ActivityAdminConfigResponse,
  ActivityAdminRecordsQuery,
  ActivityChanceLog,
  ActivityChanceLogsQuery,
  ActivityConfig,
  ActivityConfigPayload,
  ActivityDrawRecord,
  ActivityDrawResult,
  ActivityFallbackPrizePayload,
  ActivityOverviewResponse,
  ActivityPaginatedResponse,
  ActivityPrize,
  ActivityPrizePayload,
  ActivityUploadedImage,
} from './types'

type ApiEnvelope<T> = {
  success: boolean
  message?: string
  data: T
}

function unwrapEnvelope<T>(payload: ApiEnvelope<T>): T {
  if (!payload?.success) {
    throw new Error(payload?.message || 'Request failed')
  }
  return payload.data
}

export function extractActivityErrorMessage(
  error: unknown,
  fallback: string
): string {
  if (error && typeof error === 'object') {
    const maybeAxios = error as {
      response?: { data?: { message?: unknown } }
      message?: unknown
    }
    const serverMsg = maybeAxios.response?.data?.message
    if (typeof serverMsg === 'string' && serverMsg.trim() !== '') {
      return serverMsg.trim()
    }
    if (
      typeof maybeAxios.message === 'string' &&
      maybeAxios.message.trim() !== ''
    ) {
      return maybeAxios.message.trim()
    }
  }
  return fallback
}

export async function getActivityOverview(): Promise<ActivityOverviewResponse> {
  const res = await api.get<ApiEnvelope<ActivityOverviewResponse>>(
    '/api/activity/overview',
    { skipErrorHandler: true }
  )
  return unwrapEnvelope(res.data)
}

export async function getSelfActivityRecords(params: {
  p?: number
  page_size?: number
  only_winners?: boolean
}): Promise<ActivityPaginatedResponse<ActivityDrawRecord>> {
  const res = await api.get<
    ApiEnvelope<ActivityPaginatedResponse<ActivityDrawRecord>>
  >('/api/activity/records/self', {
    params: {
      p: params.p ?? 1,
      page_size: params.page_size ?? 10,
      only_winners: params.only_winners ? 'true' : undefined,
    },
  })
  return unwrapEnvelope(res.data)
}

export async function drawActivityWheel(): Promise<ActivityDrawResult> {
  const res = await api.post<ApiEnvelope<ActivityDrawResult>>(
    '/api/activity/draw',
    undefined,
    { skipErrorHandler: true }
  )
  return unwrapEnvelope(res.data)
}

export async function getActivityPrizeImageBlob(
  imageId: number
): Promise<Blob> {
  const res = await api.get<Blob>(`/api/activity/images/${imageId}`, {
    responseType: 'blob',
    disableDuplicate: true,
    skipErrorHandler: true,
  })
  const mimeType = res.data.type.split(';')[0].trim().toLowerCase()
  if (!ACTIVITY_ALLOWED_SERVED_IMAGE_TYPES.includes(mimeType)) {
    throw new Error('Unexpected prize image type')
  }
  return res.data
}

export async function getAdminActivityConfig(): Promise<ActivityAdminConfigResponse> {
  const res = await api.get<ApiEnvelope<ActivityAdminConfigResponse>>(
    '/api/activity/admin/config'
  )
  return unwrapEnvelope(res.data)
}

export async function updateAdminActivityConfig(
  payload: ActivityConfigPayload
): Promise<ActivityConfig> {
  const res = await api.put<ApiEnvelope<ActivityConfig>>(
    '/api/activity/admin/config',
    payload,
    { skipErrorHandler: true }
  )
  return unwrapEnvelope(res.data)
}

export async function updateAdminActivityPrizes(
  prizes: ActivityPrizePayload[],
  fallbackPrize?: ActivityFallbackPrizePayload
): Promise<ActivityPrize[]> {
  const body: {
    prizes: ActivityPrizePayload[]
    fallback_prize?: ActivityFallbackPrizePayload
  } = { prizes }
  if (fallbackPrize !== undefined) {
    body.fallback_prize = fallbackPrize
  }
  const res = await api.put<ApiEnvelope<ActivityPrize[]>>(
    '/api/activity/admin/prizes',
    body,
    { skipErrorHandler: true }
  )
  return unwrapEnvelope(res.data)
}

export async function uploadActivityPrizeImage(
  file: File
): Promise<ActivityUploadedImage> {
  const formData = new FormData()
  formData.append('file', file)
  const res = await api.post<ApiEnvelope<ActivityUploadedImage>>(
    '/api/activity/admin/images',
    formData,
    {
      headers: { 'Content-Type': 'multipart/form-data' },
      skipErrorHandler: true,
    }
  )
  return unwrapEnvelope(res.data)
}

export async function resetAdminActivityRound(options?: {
  restore_stock?: boolean
}): Promise<ActivityConfig> {
  const res = await api.post<ApiEnvelope<ActivityConfig>>(
    '/api/activity/admin/rounds/reset',
    { restore_stock: options?.restore_stock ?? false },
    { skipErrorHandler: true }
  )
  return unwrapEnvelope(res.data)
}

export async function getAdminActivityRecords(
  query: ActivityAdminRecordsQuery
): Promise<ActivityPaginatedResponse<ActivityDrawRecord>> {
  const res = await api.get<
    ApiEnvelope<ActivityPaginatedResponse<ActivityDrawRecord>>
  >('/api/activity/admin/records', {
    params: {
      p: query.p ?? 1,
      page_size: query.page_size ?? 15,
      keyword: query.keyword || undefined,
      redeem_code: query.redeem_code || undefined,
      prize_id: query.prize_id || undefined,
      prize_type: query.prize_type || undefined,
      claim_status:
        query.claim_status !== undefined ? query.claim_status : undefined,
      round_id: query.round_id || undefined,
      only_winners: query.only_winners ? 'true' : undefined,
    },
  })
  return unwrapEnvelope(res.data)
}

export async function verifyActivityRedeemCode(
  code: string
): Promise<ActivityDrawRecord> {
  const res = await api.get<ApiEnvelope<ActivityDrawRecord>>(
    '/api/activity/admin/records/verify',
    {
      params: { code: code.trim() },
      skipErrorHandler: true,
    }
  )
  return unwrapEnvelope(res.data)
}

export async function claimActivityRecord(
  recordId: number,
  remark: string
): Promise<ActivityDrawRecord> {
  const res = await api.post<ApiEnvelope<ActivityDrawRecord>>(
    `/api/activity/admin/records/${recordId}/claim`,
    { remark },
    { skipErrorHandler: true }
  )
  return unwrapEnvelope(res.data)
}

export async function revokeActivityRecordClaim(
  recordId: number,
  remark: string
): Promise<ActivityDrawRecord> {
  const res = await api.post<ApiEnvelope<ActivityDrawRecord>>(
    `/api/activity/admin/records/${recordId}/revoke`,
    { remark },
    { skipErrorHandler: true }
  )
  return unwrapEnvelope(res.data)
}

export async function adjustAdminActivityUserDraws(payload: {
  user_id?: number
  username?: string
  delta: number
  remark: string
}): Promise<{ bonus_draws: number; round_id: number; user_id: number }> {
  const res = await api.post<
    ApiEnvelope<{ bonus_draws: number; round_id: number; user_id: number }>
  >('/api/activity/admin/chances/adjust', payload, {
    skipErrorHandler: true,
  })
  return unwrapEnvelope(res.data)
}

export async function getAdminActivityChanceLogs(
  query: ActivityChanceLogsQuery
): Promise<ActivityPaginatedResponse<ActivityChanceLog>> {
  const res = await api.get<
    ApiEnvelope<ActivityPaginatedResponse<ActivityChanceLog>>
  >('/api/activity/admin/chances/logs', {
    params: {
      p: query.p ?? 1,
      page_size: query.page_size ?? 15,
      keyword: query.keyword || undefined,
      round_id: query.round_id || undefined,
      source: query.source || undefined,
    },
  })
  return unwrapEnvelope(res.data)
}
