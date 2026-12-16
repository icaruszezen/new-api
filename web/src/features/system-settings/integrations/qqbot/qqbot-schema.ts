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
import * as z from 'zod'

import type { QQBotTarget, QQBotTargetType } from '../../types'

export const QQBOT_OPENID_PATTERN = /^[A-Za-z0-9._-]+$/
export const QQBOT_MAX_TARGETS = 50

export function isValidQQBotOpenID(raw: string): boolean {
  const trimmed = raw.trim()
  return (
    trimmed.length > 0 &&
    trimmed.length <= 128 &&
    QQBOT_OPENID_PATTERN.test(trimmed)
  )
}

export function isValidOptionalURL(
  raw: string,
  allowedSchemes: readonly string[]
): boolean {
  const trimmed = raw.trim()
  if (!trimmed) return true
  try {
    const parsed = new URL(trimmed)
    const scheme = parsed.protocol.replace(/:$/, '').toLowerCase()
    if (!allowedSchemes.includes(scheme)) return false
    if (!parsed.host) return false
    if (parsed.username || parsed.password) return false
    return true
  } catch {
    return false
  }
}

export function parseQQBotTargets(raw: string | undefined): QQBotTarget[] {
  if (!raw) return []
  const trimmed = raw.trim()
  if (!trimmed || trimmed === 'null') return []
  try {
    const parsed: unknown = JSON.parse(trimmed)
    if (!Array.isArray(parsed)) return []
    const result: QQBotTarget[] = []
    for (const item of parsed) {
      if (!item || typeof item !== 'object') continue
      const record = item as Record<string, unknown>
      const typeValue = String(record.type ?? '')
        .trim()
        .toLowerCase()
      if (typeValue !== 'c2c' && typeValue !== 'group') continue
      const openid = String(record.openid ?? '').trim()
      if (!openid) continue
      result.push({
        type: typeValue as QQBotTargetType,
        openid,
        remark: String(record.remark ?? '').trim(),
        enabled: Boolean(record.enabled),
      })
    }
    return result
  } catch {
    return []
  }
}

export function createQQBotSettingsSchema(
  t: (key: string) => string,
  hasStoredSecret: boolean
) {
  const targetSchema = z.object({
    type: z.enum(['c2c', 'group']),
    openid: z
      .string()
      .trim()
      .min(1, t('OpenID is required'))
      .max(128, t('OpenID cannot exceed 128 characters'))
      .refine(
        (val) => QQBOT_OPENID_PATTERN.test(val),
        t('OpenID contains unsupported characters')
      ),
    remark: z.string().max(100),
    enabled: z.boolean(),
  })

  return z
    .object({
      enabled: z.boolean(),
      appId: z.string(),
      appSecret: z.string(),
      sandbox: z.boolean(),
      apiBaseUrl: z
        .string()
        .refine(
          (val) => isValidOptionalURL(val, ['https', 'http']),
          t('API base URL must be a valid http or https URL')
        ),
      wsGatewayUrl: z
        .string()
        .refine(
          (val) => isValidOptionalURL(val, ['wss', 'ws']),
          t('WebSocket gateway URL must be a valid ws or wss URL')
        ),
      notifyNewTicket: z.boolean(),
      notifyUserReply: z.boolean(),
      includeTicketUrl: z.boolean(),
      targets: z
        .array(targetSchema)
        .max(
          QQBOT_MAX_TARGETS,
          t('At most 50 notification targets are allowed')
        ),
    })
    .superRefine((values, ctx) => {
      if (values.enabled && !values.appId.trim()) {
        ctx.addIssue({
          code: 'custom',
          path: ['appId'],
          message: t('AppID is required when QQ Bot is enabled'),
        })
      }
      if (values.enabled && !hasStoredSecret && !values.appSecret.trim()) {
        ctx.addIssue({
          code: 'custom',
          path: ['appSecret'],
          message: t('AppSecret is required when QQ Bot is enabled'),
        })
      }
      const seen = new Set<string>()
      values.targets.forEach((target, index) => {
        const key = `${target.type}:${target.openid.trim()}`
        if (seen.has(key)) {
          ctx.addIssue({
            code: 'custom',
            path: ['targets', index, 'openid'],
            message: t('Duplicate notification target'),
          })
          return
        }
        seen.add(key)
      })
    })
}

export type QQBotSettingsFormValues = z.infer<
  ReturnType<typeof createQQBotSettingsSchema>
>
