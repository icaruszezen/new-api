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
  QQBotReconnectResponse,
  QQBotSaveResponse,
  QQBotStatusResponse,
  QQBotTargetType,
  QQBotTestResponse,
  SaveQQBotSettingsRequest,
  UpdateOptionResponse,
} from '../../types'

export const QQBOT_STATUS_QUERY_KEY = ['qqbot-status'] as const

export async function getQQBotStatus() {
  const res = await api.get<QQBotStatusResponse>('/api/option/qqbot/status')
  return res.data
}

export async function saveQQBotSettings(request: SaveQQBotSettingsRequest) {
  const res = await api.post<QQBotSaveResponse>(
    '/api/option/qqbot/save',
    request
  )
  return res.data
}

export async function reconnectQQBot() {
  const res = await api.post<QQBotReconnectResponse>(
    '/api/option/qqbot/reconnect'
  )
  return res.data
}

export async function testQQBotNotify(target?: {
  type: QQBotTargetType
  openid: string
}) {
  const res = await api.post<QQBotTestResponse>(
    '/api/option/qqbot/test',
    target ?? {}
  )
  return res.data
}

export async function clearQQBotRecentContacts() {
  const res = await api.delete<UpdateOptionResponse>(
    '/api/option/qqbot/recent-contacts'
  )
  return res.data
}
