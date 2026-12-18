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
import i18next from 'i18next'
import { z } from 'zod'

import { parseHttpStatusCodeRules } from '@/lib/http-status-code-rules'

import {
  CLAUDE_FIELD_PASSTHROUGH_TYPES,
  CHANNEL_TYPE_NEW_API,
  CHANNEL_STATUS,
  ERROR_MESSAGES,
  FIELD_PASSTHROUGH_TYPES,
  MODEL_FETCHABLE_TYPES,
  OPENAI_FIELD_PASSTHROUGH_TYPES,
} from '../constants'
import type { Channel } from '../types'
import {
  CHANNEL_TYPE_ADVANCED_CUSTOM,
  advancedCustomConfigUsesRelativeUpstreamPath,
  hasValidAdvancedCustomModelListRoute,
  parseAdvancedCustomConfig,
  stringifyAdvancedCustomConfig,
  validateAdvancedCustomConfig,
} from './advanced-custom'

// ============================================================================
// Form Validation Schema
// ============================================================================

const SUPPORTED_PROXY_PROTOCOLS = new Set([
  'http:',
  'https:',
  'socks5:',
  'socks5h:',
])

function isOptionalProxyURL(value: string | undefined): boolean {
  const trimmedValue = value?.trim() || ''
  if (!trimmedValue) return true

  const schemeSeparatorIndex = trimmedValue.indexOf('://')
  if (schemeSeparatorIndex <= 0) return false

  const authorityAndSuffix = trimmedValue.slice(schemeSeparatorIndex + 3)
  const suffixIndex = authorityAndSuffix.search(/[/?#]/)
  if (suffixIndex >= 0 && authorityAndSuffix.slice(suffixIndex) !== '/') {
    return false
  }

  try {
    const parsedURL = new URL(trimmedValue)
    return (
      SUPPORTED_PROXY_PROTOCOLS.has(parsedURL.protocol) &&
      Boolean(parsedURL.hostname) &&
      parsedURL.port !== '0'
    )
  } catch {
    return false
  }
}

export const HTTP_PROTOCOL_AUTO = 'auto'
export const HTTP_PROTOCOL_HTTP1 = 'http1'
export const MAX_HTTP2_CONNECTION_SHARDS = 8

// Same-channel retry bounds and defaults; mirror relaykit/dto/channel_settings.go.
export const MAX_CHANNEL_RETRY_TIMES = 10
export const MAX_CHANNEL_RETRY_INTERVAL_MS = 60000
export const DEFAULT_CHANNEL_RETRY_STATUS_CODES = '429,503'
export const DEFAULT_CHANNEL_RETRY_INTERVAL_MS = 200
export const MAX_RESPONSES_STREAM_RETRY_KEYWORDS = 64
export const MAX_RESPONSES_STREAM_RETRY_KEYWORD_LENGTH = 512

export function normalizeResponsesStreamRetryKeywords(
  keywords: readonly string[] | undefined | null
): string[] {
  if (!keywords || keywords.length === 0) return []
  const normalized: string[] = []
  const seen = new Set<string>()
  for (const item of keywords) {
    const trimmed = item.trim()
    if (!trimmed) continue
    const dedupKey = trimmed.toLowerCase()
    if (seen.has(dedupKey)) continue
    seen.add(dedupKey)
    normalized.push(trimmed)
  }
  return normalized
}

export function normalizeHttpProtocol(
  value: string | undefined | null
): 'auto' | 'http1' {
  const normalized = String(value || '')
    .trim()
    .toLowerCase()
  if (normalized === HTTP_PROTOCOL_HTTP1) {
    return HTTP_PROTOCOL_HTTP1
  }
  return HTTP_PROTOCOL_AUTO
}

export function normalizeHttp2ConnectionShards(
  value: number | undefined | null
): number {
  if (value == null || Number.isNaN(value) || value === 0) {
    return 1
  }
  if (value < 1) {
    return 1
  }
  if (value > MAX_HTTP2_CONNECTION_SHARDS) {
    return MAX_HTTP2_CONNECTION_SHARDS
  }
  return value
}

function parseOptionalJson(value: string | undefined): unknown {
  if (!value?.trim()) return undefined
  return JSON.parse(value)
}

function isJsonObjectValue(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isOptionalJsonObject(value: string | undefined): boolean {
  try {
    const parsed = parseOptionalJson(value)
    return parsed === undefined || isJsonObjectValue(parsed)
  } catch {
    return false
  }
}

function isOptionalModelMapping(value: string | undefined): boolean {
  try {
    const parsed = parseOptionalJson(value)
    if (parsed === undefined) return true
    if (!isJsonObjectValue(parsed)) return false
    return Object.values(parsed).every((item) => typeof item === 'string')
  } catch {
    return false
  }
}

function isOptionalStatusCodeMapping(value: string | undefined): boolean {
  try {
    const parsed = parseOptionalJson(value)
    if (parsed === undefined) return true
    if (!isJsonObjectValue(parsed)) return false
    return Object.entries(parsed).every(([from, to]) => {
      const fromCode = Number(from)
      const toCode = Number(to)
      return (
        Number.isInteger(fromCode) &&
        Number.isInteger(toCode) &&
        fromCode >= 100 &&
        fromCode <= 599 &&
        toCode >= 100 &&
        toCode <= 599
      )
    })
  } catch {
    return false
  }
}

function isCodexCredential(value: string | undefined): boolean {
  try {
    const parsed = parseOptionalJson(value)
    if (parsed === undefined) return true
    return (
      isJsonObjectValue(parsed) &&
      typeof parsed.access_token === 'string' &&
      parsed.access_token.trim().length > 0 &&
      typeof parsed.account_id === 'string' &&
      parsed.account_id.trim().length > 0
    )
  } catch {
    return false
  }
}

function isVertexJsonKey(value: string | undefined): boolean {
  try {
    const parsed = parseOptionalJson(value)
    if (parsed === undefined) return true
    if (Array.isArray(parsed)) {
      return parsed.every((item) => isJsonObjectValue(item))
    }
    return isJsonObjectValue(parsed)
  } catch {
    return false
  }
}

function addRequiredIssue(
  ctx: z.RefinementCtx,
  path: string,
  message: string
): void {
  ctx.addIssue({
    code: z.ZodIssueCode.custom,
    path: [path],
    message,
  })
}

export const channelFormSchema = z
  .object({
    name: z.string().min(1, ERROR_MESSAGES.REQUIRED_NAME),
    type: z.number().min(0, ERROR_MESSAGES.REQUIRED_TYPE),
    base_url: z.string().optional(),
    key: z.string(),
    openai_organization: z.string().optional(),
    models: z.string().min(1, ERROR_MESSAGES.REQUIRED_MODELS),
    group: z.array(z.string()).min(1, ERROR_MESSAGES.REQUIRED_GROUP),
    model_mapping: z
      .string()
      .optional()
      .refine(
        isOptionalModelMapping,
        'Model mapping must be a JSON object with string values'
      ),
    priority: z.number().optional(),
    weight: z.number().optional(),
    test_model: z.string().optional(),
    auto_ban: z.number().optional(),
    status: z.number(),
    status_code_mapping: z
      .string()
      .optional()
      .refine(
        isOptionalStatusCodeMapping,
        'Status code mapping must use valid HTTP status codes'
      ),
    tag: z.string().optional(),
    remark: z
      .string()
      .max(255, 'Remark must be less than 255 characters')
      .optional(),
    setting: z
      .string()
      .optional()
      .refine(isOptionalJsonObject, ERROR_MESSAGES.INVALID_JSON),
    param_override: z
      .string()
      .optional()
      .refine(isOptionalJsonObject, ERROR_MESSAGES.INVALID_JSON),
    header_override: z
      .string()
      .optional()
      .refine(isOptionalJsonObject, ERROR_MESSAGES.INVALID_JSON),
    settings: z
      .string()
      .optional()
      .refine(isOptionalJsonObject, ERROR_MESSAGES.INVALID_JSON),
    advanced_custom: z.string().optional(),
    other: z.string().optional(),
    // Multi-key options (not sent to backend directly)
    multi_key_mode: z.enum(['single', 'batch', 'multi_to_single']).optional(),
    multi_key_type: z.enum(['random', 'polling']).optional(),
    batch_add_set_key_prefix_2_name: z.boolean().optional(),
    key_mode: z.enum(['append', 'replace']).optional(), // For editing multi-key channels
    // Channel extra settings (stored in setting JSON, not sent directly)
    force_format: z.boolean().optional(),
    thinking_to_content: z.boolean().optional(),
    auto_set_reasoning_effort_by_model: z.boolean().optional(),
    proxy: z
      .string()
      .optional()
      .refine(isOptionalProxyURL, ERROR_MESSAGES.INVALID_PROXY),
    http_protocol: z.enum(['auto', 'http1']).optional(),
    http2_connection_shards: z.number().int().optional(),
    pass_through_body_enabled: z.boolean().optional(),
    system_prompt: z.string().optional(),
    system_prompt_override: z.boolean().optional(),
    cache_billing_ratio_enabled: z.boolean().optional(),
    cache_billing_ratio: z.number().optional(),
    cache_billing_ratio_range: z.boolean().optional(),
    cache_billing_ratio_min: z.number().optional(),
    cache_billing_ratio_max: z.number().optional(),
    image_nonstream_via_upstream_stream_enabled: z.boolean().optional(),
    stream_prelude_enabled: z.boolean().optional(),
    stream_prelude_delay_min_seconds: z.number().optional(),
    stream_prelude_delay_max_seconds: z.number().optional(),
    client_disconnect_drain_enabled: z.boolean().optional(),
    // nullish: a cleared number input stores null (see the drawer)
    retry_times: z.number().nullish(),
    retry_status_codes: z.string().optional(),
    retry_interval_ms: z.number().nullish(),
    responses_stream_pre_output_retry_enabled: z.boolean().optional(),
    responses_stream_pre_output_retry_ignore_blank_enabled: z
      .boolean()
      .optional(),
    responses_stream_pre_output_retry_keywords: z.array(z.string()).optional(),
    // Type-specific settings (stored in settings JSON)
    is_enterprise_account: z.boolean().optional(), // OpenRouter specific
    vertex_key_type: z.enum(['json', 'api_key']).optional(), // Vertex AI specific
    aws_key_type: z.enum(['ak_sk', 'api_key']).optional(), // AWS specific
    azure_responses_version: z.string().optional(), // Azure specific
    // Field passthrough controls (stored in settings JSON)
    allow_service_tier: z.boolean().optional(), // OpenAI/Anthropic
    disable_store: z.boolean().optional(), // OpenAI only
    allow_safety_identifier: z.boolean().optional(), // OpenAI only
    allow_include_obfuscation: z.boolean().optional(), // OpenAI: include usage obfuscation
    allow_inference_geo: z.boolean().optional(), // OpenAI/Anthropic: inference geography
    allow_speed: z.boolean().optional(), // Anthropic: speed mode control
    claude_beta_query: z.boolean().optional(), // Anthropic: beta query passthrough
    disable_task_polling_sleep: z.boolean().optional(),
    // Upstream model update settings (stored in settings JSON)
    upstream_model_update_check_enabled: z.boolean().optional(),
    upstream_model_update_auto_sync_enabled: z.boolean().optional(),
    upstream_model_update_ignored_models: z.string().optional(),
  })
  .superRefine((data, ctx) => {
    if (
      [3, 8, 36, 45, CHANNEL_TYPE_NEW_API].includes(data.type) &&
      !data.base_url?.trim()
    ) {
      addRequiredIssue(
        ctx,
        'base_url',
        'Base URL is required for this channel type'
      )
    }

    if (data.type === CHANNEL_TYPE_ADVANCED_CUSTOM) {
      const advancedCustomConfig = parseAdvancedCustomConfig(
        data.advanced_custom
      )
      const advancedCustomError =
        validateAdvancedCustomConfig(advancedCustomConfig)
      if (advancedCustomError) {
        addRequiredIssue(ctx, 'advanced_custom', advancedCustomError.message)
      }
      if (
        advancedCustomConfigUsesRelativeUpstreamPath(advancedCustomConfig) &&
        !data.base_url?.trim()
      ) {
        addRequiredIssue(
          ctx,
          'base_url',
          'Base URL is required when an advanced route uses an upstream path'
        )
      }
      if (
        data.upstream_model_update_check_enabled === true &&
        !hasValidAdvancedCustomModelListRoute(advancedCustomConfig)
      ) {
        addRequiredIssue(
          ctx,
          'upstream_model_update_check_enabled',
          'OpenAI Models route is required to enable upstream model checks'
        )
      }
    }

    if ([3, 18, 21, 39, 41, 49].includes(data.type) && !data.other?.trim()) {
      addRequiredIssue(
        ctx,
        'other',
        'This channel type requires additional configuration'
      )
    }

    if (data.type === 57) {
      if (data.multi_key_mode && data.multi_key_mode !== 'single') {
        addRequiredIssue(
          ctx,
          'multi_key_mode',
          'Codex channels do not support batch creation'
        )
      }
      if (data.key?.trim() && !isCodexCredential(data.key)) {
        addRequiredIssue(
          ctx,
          'key',
          'Codex credential must be a JSON object with access_token and account_id'
        )
      }
    }

    if (
      data.type === 41 &&
      data.vertex_key_type === 'json' &&
      data.key?.trim() &&
      !isVertexJsonKey(data.key)
    ) {
      addRequiredIssue(
        ctx,
        'key',
        'Vertex AI service account key must be valid JSON'
      )
    }

    if (
      data.type === 41 &&
      data.vertex_key_type === 'api_key' &&
      data.multi_key_mode &&
      data.multi_key_mode !== 'single'
    ) {
      addRequiredIssue(
        ctx,
        'multi_key_mode',
        'Vertex AI API Key mode does not support batch creation'
      )
    }

    if (data.cache_billing_ratio_enabled) {
      if (data.cache_billing_ratio_range) {
        const minRatio = data.cache_billing_ratio_min
        const maxRatio = data.cache_billing_ratio_max
        if (minRatio == null || !Number.isFinite(minRatio) || minRatio <= 0) {
          addRequiredIssue(
            ctx,
            'cache_billing_ratio_min',
            'Cache billing ratio min must be greater than 0 when range is enabled'
          )
        } else if (minRatio > 10) {
          addRequiredIssue(
            ctx,
            'cache_billing_ratio_min',
            'Cache billing ratio min must not exceed 10'
          )
        }
        if (maxRatio == null || !Number.isFinite(maxRatio) || maxRatio <= 0) {
          addRequiredIssue(
            ctx,
            'cache_billing_ratio_max',
            'Cache billing ratio max must be greater than 0 when range is enabled'
          )
        } else if (maxRatio > 10) {
          addRequiredIssue(
            ctx,
            'cache_billing_ratio_max',
            'Cache billing ratio max must not exceed 10'
          )
        } else if (
          minRatio != null &&
          Number.isFinite(minRatio) &&
          minRatio > 0 &&
          minRatio <= 10 &&
          minRatio > maxRatio
        ) {
          addRequiredIssue(
            ctx,
            'cache_billing_ratio_min',
            'Cache billing ratio min must not exceed max'
          )
        }
      } else if (
        data.cache_billing_ratio == null ||
        !Number.isFinite(data.cache_billing_ratio) ||
        data.cache_billing_ratio <= 0
      ) {
        addRequiredIssue(
          ctx,
          'cache_billing_ratio',
          'Cache billing ratio must be greater than 0 when enabled'
        )
      } else if (data.cache_billing_ratio > 10) {
        addRequiredIssue(
          ctx,
          'cache_billing_ratio',
          'Cache billing ratio must not exceed 10'
        )
      }
    }

    if (data.stream_prelude_enabled) {
      const minSeconds = data.stream_prelude_delay_min_seconds
      const maxSeconds = data.stream_prelude_delay_max_seconds
      if (
        minSeconds == null ||
        !Number.isFinite(minSeconds) ||
        minSeconds < 0
      ) {
        addRequiredIssue(
          ctx,
          'stream_prelude_delay_min_seconds',
          'Minimum delay must be greater than or equal to 0'
        )
      }
      if (maxSeconds == null || !Number.isFinite(maxSeconds)) {
        addRequiredIssue(
          ctx,
          'stream_prelude_delay_max_seconds',
          'Maximum delay must be greater than or equal to the minimum delay'
        )
      } else if (maxSeconds > 30) {
        addRequiredIssue(
          ctx,
          'stream_prelude_delay_max_seconds',
          'Maximum delay must not exceed 30 seconds'
        )
      } else if (
        minSeconds != null &&
        Number.isFinite(minSeconds) &&
        maxSeconds < minSeconds
      ) {
        addRequiredIssue(
          ctx,
          'stream_prelude_delay_max_seconds',
          'Maximum delay must be greater than or equal to the minimum delay'
        )
      }
    }

    const retryTimes = data.retry_times
    if (
      retryTimes != null &&
      (!Number.isInteger(retryTimes) ||
        retryTimes < 0 ||
        retryTimes > MAX_CHANNEL_RETRY_TIMES)
    ) {
      addRequiredIssue(
        ctx,
        'retry_times',
        'Retry times must be an integer between 0 and 10'
      )
    }
    if (retryTimes != null && retryTimes > 0) {
      const retryStatusCodes = parseHttpStatusCodeRules(data.retry_status_codes)
      if (!retryStatusCodes.ok) {
        addRequiredIssue(
          ctx,
          'retry_status_codes',
          i18next.t('Invalid status code rules: {{tokens}}', {
            tokens: retryStatusCodes.invalidTokens.join(', '),
          })
        )
      }
      const retryIntervalMs = data.retry_interval_ms
      if (
        retryIntervalMs != null &&
        (!Number.isInteger(retryIntervalMs) ||
          retryIntervalMs < 0 ||
          retryIntervalMs > MAX_CHANNEL_RETRY_INTERVAL_MS)
      ) {
        addRequiredIssue(
          ctx,
          'retry_interval_ms',
          'Retry interval must be an integer between 0 and 60000 ms'
        )
      }
    }

    const normalizedKeywords = normalizeResponsesStreamRetryKeywords(
      data.responses_stream_pre_output_retry_keywords
    )
    if (normalizedKeywords.length > MAX_RESPONSES_STREAM_RETRY_KEYWORDS) {
      addRequiredIssue(
        ctx,
        'responses_stream_pre_output_retry_keywords',
        i18next.t('At most {{max}} error keywords are allowed', {
          max: MAX_RESPONSES_STREAM_RETRY_KEYWORDS,
        })
      )
    }
    const encoder = new TextEncoder()
    if (
      normalizedKeywords.some(
        (keyword) =>
          encoder.encode(keyword).length >
          MAX_RESPONSES_STREAM_RETRY_KEYWORD_LENGTH
      )
    ) {
      addRequiredIssue(
        ctx,
        'responses_stream_pre_output_retry_keywords',
        i18next.t('Each error keyword must not exceed {{max}} bytes', {
          max: MAX_RESPONSES_STREAM_RETRY_KEYWORD_LENGTH,
        })
      )
    }

    const protocol = normalizeHttpProtocol(data.http_protocol)
    const shards = data.http2_connection_shards ?? 1
    if (shards < 1 || shards > MAX_HTTP2_CONNECTION_SHARDS) {
      addRequiredIssue(
        ctx,
        'http2_connection_shards',
        ERROR_MESSAGES.INVALID_HTTP2_CONNECTION_SHARDS
      )
    }
    if (protocol === HTTP_PROTOCOL_HTTP1 && shards > 1) {
      addRequiredIssue(
        ctx,
        'http2_connection_shards',
        ERROR_MESSAGES.INVALID_HTTP1_WITH_SHARDS
      )
    }
  })

export type ChannelFormValues = z.infer<typeof channelFormSchema>

// ============================================================================
// Default Form Values
// ============================================================================

export const CHANNEL_FORM_DEFAULT_VALUES: ChannelFormValues = {
  name: '',
  type: 1,
  base_url: '',
  key: '',
  openai_organization: '',
  models: '',
  group: ['default'],
  model_mapping: '',
  priority: 0,
  weight: 0,
  test_model: '',
  auto_ban: 1,
  status: CHANNEL_STATUS.ENABLED,
  status_code_mapping: '',
  tag: '',
  remark: '',
  setting: '',
  param_override: '',
  header_override: '',
  settings: '{}',
  other: '',
  multi_key_mode: 'single',
  multi_key_type: 'random',
  batch_add_set_key_prefix_2_name: false,
  key_mode: 'append',
  // Channel extra settings
  force_format: false,
  thinking_to_content: false,
  auto_set_reasoning_effort_by_model: false,
  proxy: '',
  http_protocol: HTTP_PROTOCOL_AUTO,
  http2_connection_shards: 1,
  pass_through_body_enabled: false,
  system_prompt: '',
  system_prompt_override: false,
  cache_billing_ratio_enabled: false,
  cache_billing_ratio: 1,
  cache_billing_ratio_range: false,
  cache_billing_ratio_min: 0.95,
  cache_billing_ratio_max: 0.99,
  image_nonstream_via_upstream_stream_enabled: false,
  stream_prelude_enabled: false,
  stream_prelude_delay_min_seconds: 0,
  stream_prelude_delay_max_seconds: 5,
  client_disconnect_drain_enabled: false,
  retry_times: undefined,
  retry_status_codes: DEFAULT_CHANNEL_RETRY_STATUS_CODES,
  retry_interval_ms: DEFAULT_CHANNEL_RETRY_INTERVAL_MS,
  responses_stream_pre_output_retry_enabled: false,
  responses_stream_pre_output_retry_ignore_blank_enabled: false,
  responses_stream_pre_output_retry_keywords: [],
  // Type-specific settings
  is_enterprise_account: false,
  vertex_key_type: 'json',
  aws_key_type: 'ak_sk',
  azure_responses_version: '',
  // Field passthrough controls
  allow_service_tier: false,
  disable_store: false,
  allow_safety_identifier: false,
  allow_include_obfuscation: false,
  allow_inference_geo: false,
  allow_speed: false,
  claude_beta_query: false,
  disable_task_polling_sleep: false,
  upstream_model_update_check_enabled: false,
  upstream_model_update_auto_sync_enabled: false,
  upstream_model_update_ignored_models: '',
  advanced_custom: '',
}

// ============================================================================
// Transform Functions
// ============================================================================

/**
 * Transform Channel from API to Form default values
 */
export function transformChannelToFormDefaults(
  channel: Channel
): ChannelFormValues {
  // Parse channel extra settings from setting field
  let extraSettings = {
    force_format: false,
    thinking_to_content: false,
    auto_set_reasoning_effort_by_model: false,
    proxy: '',
    http_protocol: HTTP_PROTOCOL_AUTO as 'auto' | 'http1',
    http2_connection_shards: 1,
    pass_through_body_enabled: false,
    system_prompt: '',
    system_prompt_override: false,
    cache_billing_ratio_enabled: false,
    cache_billing_ratio: 1,
    cache_billing_ratio_range: false,
    cache_billing_ratio_min: 0.95,
    cache_billing_ratio_max: 0.99,
    image_nonstream_via_upstream_stream_enabled: false,
    stream_prelude_enabled: false,
    stream_prelude_delay_min_seconds: 0,
    stream_prelude_delay_max_seconds: 5,
    client_disconnect_drain_enabled: false,
    retry_times: undefined as number | undefined,
    retry_status_codes: DEFAULT_CHANNEL_RETRY_STATUS_CODES,
    retry_interval_ms: DEFAULT_CHANNEL_RETRY_INTERVAL_MS,
    responses_stream_pre_output_retry_enabled: false,
    responses_stream_pre_output_retry_ignore_blank_enabled: false,
    responses_stream_pre_output_retry_keywords: [] as string[],
  }

  if (channel.setting) {
    try {
      const parsed = JSON.parse(channel.setting)
      const protocol = normalizeHttpProtocol(parsed.http_protocol)
      const shards = normalizeHttp2ConnectionShards(
        parsed.http2_connection_shards
      )
      extraSettings = {
        force_format: parsed.force_format || false,
        thinking_to_content: parsed.thinking_to_content || false,
        auto_set_reasoning_effort_by_model:
          parsed.auto_set_reasoning_effort_by_model === true,
        proxy: parsed.proxy || '',
        http_protocol: protocol,
        http2_connection_shards: protocol === HTTP_PROTOCOL_HTTP1 ? 1 : shards,
        pass_through_body_enabled: parsed.pass_through_body_enabled || false,
        system_prompt: parsed.system_prompt || '',
        system_prompt_override: parsed.system_prompt_override || false,
        cache_billing_ratio_enabled:
          parsed.cache_billing_ratio_enabled || false,
        cache_billing_ratio:
          typeof parsed.cache_billing_ratio === 'number' &&
          parsed.cache_billing_ratio > 0
            ? parsed.cache_billing_ratio
            : 1,
        cache_billing_ratio_range: parsed.cache_billing_ratio_range === true,
        cache_billing_ratio_min:
          typeof parsed.cache_billing_ratio_min === 'number' &&
          parsed.cache_billing_ratio_min > 0
            ? parsed.cache_billing_ratio_min
            : 0.95,
        cache_billing_ratio_max:
          typeof parsed.cache_billing_ratio_max === 'number' &&
          parsed.cache_billing_ratio_max > 0
            ? parsed.cache_billing_ratio_max
            : 0.99,
        image_nonstream_via_upstream_stream_enabled:
          parsed.image_nonstream_via_upstream_stream_enabled === true,
        stream_prelude_enabled: parsed.stream_prelude_enabled === true,
        stream_prelude_delay_min_seconds:
          typeof parsed.stream_prelude_delay_min_seconds === 'number' &&
          parsed.stream_prelude_delay_min_seconds >= 0
            ? parsed.stream_prelude_delay_min_seconds
            : 0,
        stream_prelude_delay_max_seconds:
          typeof parsed.stream_prelude_delay_max_seconds === 'number' &&
          parsed.stream_prelude_delay_max_seconds >= 0
            ? parsed.stream_prelude_delay_max_seconds
            : 5,
        // responses_client_disconnect_drain_enabled is the legacy Responses-only
        // key; it loads as on and is rewritten to the new key on save.
        client_disconnect_drain_enabled:
          parsed.client_disconnect_drain_enabled === true ||
          parsed.responses_client_disconnect_drain_enabled === true,
        retry_times:
          typeof parsed.retry_times === 'number' && parsed.retry_times > 0
            ? parsed.retry_times
            : undefined,
        retry_status_codes:
          typeof parsed.retry_status_codes === 'string' &&
          parsed.retry_status_codes.trim()
            ? parsed.retry_status_codes
            : DEFAULT_CHANNEL_RETRY_STATUS_CODES,
        retry_interval_ms:
          typeof parsed.retry_interval_ms === 'number'
            ? parsed.retry_interval_ms
            : DEFAULT_CHANNEL_RETRY_INTERVAL_MS,
        responses_stream_pre_output_retry_enabled:
          parsed.responses_stream_pre_output_retry_enabled === true,
        responses_stream_pre_output_retry_ignore_blank_enabled:
          parsed.responses_stream_pre_output_retry_ignore_blank_enabled ===
          true,
        responses_stream_pre_output_retry_keywords: Array.isArray(
          parsed.responses_stream_pre_output_retry_keywords
        )
          ? normalizeResponsesStreamRetryKeywords(
              parsed.responses_stream_pre_output_retry_keywords.filter(
                (item: unknown): item is string => typeof item === 'string'
              )
            )
          : [],
      }
    } catch (error) {
      // eslint-disable-next-line no-console
      console.error('Failed to parse channel setting:', error)
    }
  }

  // Parse type-specific settings from settings field
  let vertexKeyType: 'json' | 'api_key' = 'json'
  let azureResponsesVersion = ''
  let isEnterpriseAccount = false
  let awsKeyType: 'ak_sk' | 'api_key' = 'ak_sk'
  let allowServiceTier = false
  let disableStore = false
  let allowSafetyIdentifier = false
  let allowIncludeObfuscation = false
  let allowInferenceGeo = false
  let allowSpeed = false
  let claudeBetaQuery = false
  let disableTaskPollingSleep = false
  let upstreamModelUpdateCheckEnabled = false
  let upstreamModelUpdateAutoSyncEnabled = false
  let upstreamModelUpdateIgnoredModels = ''
  let advancedCustom = ''

  if (channel.settings) {
    try {
      const parsed = JSON.parse(channel.settings)
      vertexKeyType = parsed.vertex_key_type || 'json'
      azureResponsesVersion = parsed.azure_responses_version || ''
      isEnterpriseAccount = parsed.openrouter_enterprise === true
      awsKeyType = parsed.aws_key_type || 'ak_sk'
      allowServiceTier = parsed.allow_service_tier === true
      disableStore = parsed.disable_store === true
      allowSafetyIdentifier = parsed.allow_safety_identifier === true
      allowIncludeObfuscation = parsed.allow_include_obfuscation === true
      allowInferenceGeo = parsed.allow_inference_geo === true
      allowSpeed = parsed.allow_speed === true
      claudeBetaQuery = parsed.claude_beta_query === true
      disableTaskPollingSleep = parsed.disable_task_polling_sleep === true
      upstreamModelUpdateCheckEnabled =
        parsed.upstream_model_update_check_enabled === true
      upstreamModelUpdateAutoSyncEnabled =
        parsed.upstream_model_update_auto_sync_enabled === true
      upstreamModelUpdateIgnoredModels = Array.isArray(
        parsed.upstream_model_update_ignored_models
      )
        ? parsed.upstream_model_update_ignored_models.join(',')
        : ''
      if (parsed.advanced_custom) {
        advancedCustom = stringifyAdvancedCustomConfig(parsed.advanced_custom)
      }
    } catch (error) {
      // eslint-disable-next-line no-console
      console.error('Failed to parse channel settings:', error)
    }
  }

  return {
    name: channel.name || '',
    type: channel.type,
    base_url: channel.base_url || '',
    key: '', // Never populate key from backend for security
    openai_organization: channel.openai_organization || '',
    models: channel.models || '',
    group: parseGroups(channel.group || 'default'),
    model_mapping: channel.model_mapping || '',
    priority: channel.priority || 0,
    weight: channel.weight || 0,
    test_model: channel.test_model || '',
    auto_ban: channel.auto_ban ?? 1,
    status: channel.status,
    status_code_mapping: channel.status_code_mapping || '',
    tag: channel.tag || '',
    remark: channel.remark || '',
    setting: channel.setting || '',
    param_override: channel.param_override || '',
    header_override: channel.header_override || '',
    settings: channel.settings || '{}',
    other: channel.other || '',
    multi_key_mode: 'single',
    multi_key_type: channel.channel_info.multi_key_mode || 'random',
    batch_add_set_key_prefix_2_name: false,
    key_mode: 'append', // Default to append mode for editing multi-key channels
    // Channel extra settings
    ...extraSettings,
    // Type-specific settings
    is_enterprise_account: isEnterpriseAccount,
    vertex_key_type: vertexKeyType,
    azure_responses_version: azureResponsesVersion,
    aws_key_type: awsKeyType,
    allow_service_tier: allowServiceTier,
    disable_store: disableStore,
    allow_include_obfuscation: allowIncludeObfuscation,
    allow_inference_geo: allowInferenceGeo,
    allow_speed: allowSpeed,
    claude_beta_query: claudeBetaQuery,
    disable_task_polling_sleep: disableTaskPollingSleep,
    allow_safety_identifier: allowSafetyIdentifier,
    upstream_model_update_check_enabled: upstreamModelUpdateCheckEnabled,
    upstream_model_update_auto_sync_enabled: upstreamModelUpdateAutoSyncEnabled,
    upstream_model_update_ignored_models: upstreamModelUpdateIgnoredModels,
    advanced_custom: advancedCustom,
  }
}

/**
 * Build the setting JSON string from form extra settings
 */
export function buildSettingJSON(formData: ChannelFormValues): string {
  // Status codes and interval only matter while the channel retries; omitted
  // fields fall back to the backend defaults (429,503 and 200 ms).
  const retryEnabled = (formData.retry_times ?? 0) > 0
  const responsesPreOutputRetryEnabled =
    formData.responses_stream_pre_output_retry_enabled === true
  const responsesPreOutputRetryIgnoreBlankEnabled =
    formData.responses_stream_pre_output_retry_ignore_blank_enabled === true
  const normalizedResponsesPreOutputRetryKeywords =
    normalizeResponsesStreamRetryKeywords(
      formData.responses_stream_pre_output_retry_keywords
    )
  const settingObj: Record<string, unknown> = {
    force_format: formData.force_format || false,
    thinking_to_content: formData.thinking_to_content || false,
    auto_set_reasoning_effort_by_model:
      formData.auto_set_reasoning_effort_by_model === true,
    proxy: formData.proxy?.trim() || '',
    pass_through_body_enabled: formData.pass_through_body_enabled || false,
    system_prompt: formData.system_prompt || '',
    system_prompt_override: formData.system_prompt_override || false,
    cache_billing_ratio_enabled: formData.cache_billing_ratio_enabled || false,
    cache_billing_ratio:
      formData.cache_billing_ratio_enabled &&
      !formData.cache_billing_ratio_range
        ? formData.cache_billing_ratio || 1
        : undefined,
    cache_billing_ratio_range:
      formData.cache_billing_ratio_enabled && formData.cache_billing_ratio_range
        ? true
        : undefined,
    cache_billing_ratio_min:
      formData.cache_billing_ratio_enabled && formData.cache_billing_ratio_range
        ? formData.cache_billing_ratio_min
        : undefined,
    cache_billing_ratio_max:
      formData.cache_billing_ratio_enabled && formData.cache_billing_ratio_range
        ? formData.cache_billing_ratio_max
        : undefined,
    image_nonstream_via_upstream_stream_enabled:
      formData.image_nonstream_via_upstream_stream_enabled === true,
    stream_prelude_enabled: formData.stream_prelude_enabled || false,
    stream_prelude_delay_min_seconds: formData.stream_prelude_enabled
      ? (formData.stream_prelude_delay_min_seconds ?? 0)
      : undefined,
    stream_prelude_delay_max_seconds: formData.stream_prelude_enabled
      ? (formData.stream_prelude_delay_max_seconds ?? 5)
      : undefined,
    client_disconnect_drain_enabled:
      formData.client_disconnect_drain_enabled === true ? true : undefined,
    retry_times: retryEnabled ? formData.retry_times : undefined,
    retry_status_codes: retryEnabled
      ? parseHttpStatusCodeRules(formData.retry_status_codes).normalized ||
        undefined
      : undefined,
    retry_interval_ms: retryEnabled
      ? (formData.retry_interval_ms ?? undefined)
      : undefined,
    responses_stream_pre_output_retry_enabled: responsesPreOutputRetryEnabled
      ? true
      : undefined,
    responses_stream_pre_output_retry_ignore_blank_enabled:
      responsesPreOutputRetryIgnoreBlankEnabled ? true : undefined,
    responses_stream_pre_output_retry_keywords:
      normalizedResponsesPreOutputRetryKeywords.length > 0
        ? normalizedResponsesPreOutputRetryKeywords
        : undefined,
  }

  const protocol = normalizeHttpProtocol(formData.http_protocol)
  const shards =
    protocol === HTTP_PROTOCOL_HTTP1
      ? 1
      : normalizeHttp2ConnectionShards(formData.http2_connection_shards)

  // Omit defaults so unchanged channels keep equivalent JSON.
  if (protocol === HTTP_PROTOCOL_HTTP1) {
    settingObj.http_protocol = HTTP_PROTOCOL_HTTP1
  } else if (shards > 1) {
    settingObj.http2_connection_shards = shards
  }

  return JSON.stringify(settingObj)
}

/**
 * Build the settings JSON string (for type-specific config like vertex_key_type)
 */
function buildSettingsJSON(formData: ChannelFormValues): string {
  let settingsObj: Record<string, unknown> = {}

  // Try to parse existing settings first
  if (formData.settings && formData.settings !== '{}') {
    try {
      settingsObj = JSON.parse(formData.settings)
    } catch (error) {
      // eslint-disable-next-line no-console
      console.error('Failed to parse existing settings:', error)
    }
  }

  // Add vertex_key_type for Vertex AI channels (type 41)
  if (formData.type === 41) {
    settingsObj.vertex_key_type = formData.vertex_key_type || 'json'
  } else if ('vertex_key_type' in settingsObj) {
    delete settingsObj.vertex_key_type
  }

  // Add azure_responses_version for Azure channels (type 3)
  if (formData.type === 3 && formData.azure_responses_version) {
    settingsObj.azure_responses_version = formData.azure_responses_version
  } else if ('azure_responses_version' in settingsObj) {
    delete settingsObj.azure_responses_version
  }

  // Add enterprise account setting for OpenRouter (type 20)
  if (formData.type === 20) {
    settingsObj.openrouter_enterprise = formData.is_enterprise_account === true
  } else if ('openrouter_enterprise' in settingsObj) {
    delete settingsObj.openrouter_enterprise
  }

  // Add aws_key_type for AWS channels (type 33)
  if (formData.type === 33) {
    settingsObj.aws_key_type = formData.aws_key_type || 'ak_sk'
  } else if ('aws_key_type' in settingsObj) {
    delete settingsObj.aws_key_type
  }

  // Field passthrough controls:
  // - OpenAI, Anthropic, Codex, and New API: allow_service_tier
  // - OpenAI request fields: OpenAI, Codex, and New API
  // - Claude request fields: Anthropic and New API
  if (FIELD_PASSTHROUGH_TYPES.has(formData.type)) {
    settingsObj.allow_service_tier = formData.allow_service_tier === true
  } else if ('allow_service_tier' in settingsObj) {
    delete settingsObj.allow_service_tier
  }

  if (OPENAI_FIELD_PASSTHROUGH_TYPES.has(formData.type)) {
    settingsObj.disable_store = formData.disable_store === true
    settingsObj.allow_safety_identifier =
      formData.allow_safety_identifier === true
    settingsObj.allow_include_obfuscation =
      formData.allow_include_obfuscation === true
  } else {
    if ('disable_store' in settingsObj) {
      delete settingsObj.disable_store
    }
    if ('allow_safety_identifier' in settingsObj) {
      delete settingsObj.allow_safety_identifier
    }
    if ('allow_include_obfuscation' in settingsObj) {
      delete settingsObj.allow_include_obfuscation
    }
  }

  if (
    OPENAI_FIELD_PASSTHROUGH_TYPES.has(formData.type) ||
    CLAUDE_FIELD_PASSTHROUGH_TYPES.has(formData.type)
  ) {
    settingsObj.allow_inference_geo = formData.allow_inference_geo === true
  } else if ('allow_inference_geo' in settingsObj) {
    delete settingsObj.allow_inference_geo
  }

  if (CLAUDE_FIELD_PASSTHROUGH_TYPES.has(formData.type)) {
    settingsObj.allow_speed = formData.allow_speed === true
  } else if ('allow_speed' in settingsObj) {
    delete settingsObj.allow_speed
  }

  // Only the Anthropic adaptor supports forcing the Claude beta query.
  if (formData.type === 14) {
    settingsObj.claude_beta_query = formData.claude_beta_query === true
  } else if ('claude_beta_query' in settingsObj) {
    delete settingsObj.claude_beta_query
  }

  settingsObj.disable_task_polling_sleep =
    formData.disable_task_polling_sleep === true

  // Upstream model update settings (for model-fetchable channel types)
  if (MODEL_FETCHABLE_TYPES.has(formData.type)) {
    settingsObj.upstream_model_update_check_enabled =
      formData.upstream_model_update_check_enabled === true
    settingsObj.upstream_model_update_auto_sync_enabled =
      settingsObj.upstream_model_update_check_enabled === true &&
      formData.upstream_model_update_auto_sync_enabled === true
    settingsObj.upstream_model_update_ignored_models = [
      ...new Set(
        String(formData.upstream_model_update_ignored_models || '')
          .split(',')
          .map((model) => model.trim())
          .filter(Boolean)
      ),
    ]
    if (
      !Array.isArray(settingsObj.upstream_model_update_last_detected_models) ||
      settingsObj.upstream_model_update_check_enabled !== true
    ) {
      settingsObj.upstream_model_update_last_detected_models = []
    }
    if (typeof settingsObj.upstream_model_update_last_check_time !== 'number') {
      settingsObj.upstream_model_update_last_check_time = 0
    }
  }

  if (formData.type === CHANNEL_TYPE_ADVANCED_CUSTOM) {
    const advancedCustomConfig = parseAdvancedCustomConfig(
      formData.advanced_custom
    )
    if (advancedCustomConfig) {
      settingsObj.advanced_custom = advancedCustomConfig
    }
  } else if ('advanced_custom' in settingsObj) {
    delete settingsObj.advanced_custom
  }

  return JSON.stringify(settingsObj)
}

function normalizeBaseUrl(value: string | undefined): string {
  return String(value || '')
    .trim()
    .replace(/\/+$/, '')
}

/**
 * Transform form data to API payload for creating channel
 */
export function transformFormDataToCreatePayload(formData: ChannelFormValues): {
  mode: 'single' | 'batch' | 'multi_to_single'
  multi_key_mode?: 'random' | 'polling'
  batch_add_set_key_prefix_2_name?: boolean
  channel: Partial<Channel>
} {
  const mode = formData.multi_key_mode || 'single'

  const channel: Partial<Channel> = {
    name: formData.name,
    type: formData.type,
    base_url: normalizeBaseUrl(formData.base_url) || null,
    key: formData.key,
    openai_organization: formData.openai_organization || null,
    models: formData.models,
    group: formatGroups(formData.group),
    model_mapping: formData.model_mapping || null,
    priority: formData.priority || null,
    weight: formData.weight || null,
    test_model: formData.test_model || null,
    auto_ban: formData.auto_ban ?? 1,
    status: formData.status,
    status_code_mapping: formData.status_code_mapping || null,
    tag: formData.tag || null,
    remark: formData.remark || '',
    setting: buildSettingJSON(formData),
    param_override: formData.param_override || null,
    header_override: formData.header_override || null,
    settings: buildSettingsJSON(formData),
    other: formData.other || '',
  }

  // Clean up empty strings to null for optional fields
  Object.keys(channel).forEach((key) => {
    if (channel[key as keyof typeof channel] === '') {
      ;(channel as Record<string, unknown>)[key] = null
    }
  })

  return {
    mode,
    multi_key_mode:
      mode === 'multi_to_single' ? formData.multi_key_type : undefined,
    batch_add_set_key_prefix_2_name:
      mode === 'batch' ? formData.batch_add_set_key_prefix_2_name : undefined,
    channel,
  }
}

/**
 * Transform form data to API payload for updating channel
 */
export function transformFormDataToUpdatePayload(
  formData: ChannelFormValues,
  channelId: number
): Partial<Channel> {
  const payload: Partial<Channel> = {
    id: channelId,
    name: formData.name,
    type: formData.type,
    base_url: normalizeBaseUrl(formData.base_url) || null,
    openai_organization: formData.openai_organization || null,
    models: formData.models,
    group: formatGroups(formData.group),
    model_mapping: formData.model_mapping || null,
    priority: formData.priority ?? 0,
    weight: formData.weight ?? 0,
    test_model: formData.test_model || null,
    auto_ban: formData.auto_ban ?? 1,
    status_code_mapping: formData.status_code_mapping || null,
    tag: formData.tag || null,
    remark: formData.remark || '',
    setting: buildSettingJSON(formData),
    param_override: formData.param_override || null,
    header_override: formData.header_override || null,
    settings: buildSettingsJSON(formData),
    other: formData.other || '',
  }

  // Only include key if it was changed (not empty)
  if (formData.key && formData.key.trim()) {
    payload.key = formData.key
  }

  // Clean up empty strings to null for optional fields
  Object.keys(payload).forEach((key) => {
    if (payload[key as keyof typeof payload] === '') {
      ;(payload as Record<string, unknown>)[key] = null
    }
  })

  // Send explicit empty strings for nullable fields so GORM updates can clear them.
  payload.base_url = normalizeBaseUrl(formData.base_url) || ''
  payload.openai_organization = formData.openai_organization || ''
  payload.test_model = formData.test_model || ''
  payload.tag = formData.tag || ''
  payload.remark = formData.remark || ''
  payload.model_mapping = formData.model_mapping || ''
  payload.status_code_mapping = formData.status_code_mapping || ''
  payload.param_override = formData.param_override || ''
  payload.header_override = formData.header_override || ''

  return payload
}

// ============================================================================
// Validation Helpers
// ============================================================================

/**
 * Validate JSON string
 */
export function validateJSON(value: string): boolean {
  if (!value || value.trim() === '') return true
  try {
    JSON.parse(value)
    return true
  } catch {
    return false
  }
}

/**
 * Validate model mapping format
 */
export function validateModelMapping(value: string): boolean {
  if (!value || value.trim() === '') return true
  return validateJSON(value)
}

/**
 * Parse models string to array
 */
export function parseModels(models: string): string[] {
  if (!models) return []
  return models
    .split(',')
    .map((m) => m.trim())
    .filter((m) => m.length > 0)
}

/**
 * Parse groups string to array
 */
export function parseGroups(groups: string): string[] {
  if (!groups) return []
  return groups
    .split(',')
    .map((g) => g.trim())
    .filter((g) => g.length > 0)
}

/**
 * Format models array to string
 */
export function formatModels(models: string[]): string {
  return models.join(',')
}

/**
 * Format groups array to string
 */
export function formatGroups(groups: string[]): string {
  return groups.join(',')
}
