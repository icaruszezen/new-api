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

/** Mirrors setting/channel_monitoring_setting 4-hour / 5-minute trend bar defaults. */
export const DEFAULT_SAMPLE_WINDOW_SECONDS = 300
export const DEFAULT_BEAT_SLOTS = 48

/** Mirrors model.ChannelMonitorNormalRateThresholdPercent. */
export const NORMAL_SUCCESS_RATE_THRESHOLD = 98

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

/** Mirrors pkg/channelmonitor probe endpoint constants. */
export const PROBE_ENDPOINT_AUTO = ''
export const PROBE_ENDPOINT_OPENAI = 'openai'
export const PROBE_ENDPOINT_OPENAI_RESPONSE = 'openai-response'
export const PROBE_ENDPOINT_ANTHROPIC = 'anthropic'
export const PROBE_ENDPOINT_GEMINI = 'gemini'

export type ProbeEndpointType =
  | typeof PROBE_ENDPOINT_AUTO
  | typeof PROBE_ENDPOINT_OPENAI
  | typeof PROBE_ENDPOINT_OPENAI_RESPONSE
  | typeof PROBE_ENDPOINT_ANTHROPIC
  | typeof PROBE_ENDPOINT_GEMINI

export function normalizeProbeEndpointType(value?: string): ProbeEndpointType {
  switch (value?.trim()) {
    case PROBE_ENDPOINT_OPENAI:
      return PROBE_ENDPOINT_OPENAI
    case PROBE_ENDPOINT_OPENAI_RESPONSE:
      return PROBE_ENDPOINT_OPENAI_RESPONSE
    case PROBE_ENDPOINT_ANTHROPIC:
      return PROBE_ENDPOINT_ANTHROPIC
    case PROBE_ENDPOINT_GEMINI:
      return PROBE_ENDPOINT_GEMINI
    default:
      return PROBE_ENDPOINT_AUTO
  }
}

export function probeEndpointBadgeLabel(endpointType?: string): string {
  switch (normalizeProbeEndpointType(endpointType)) {
    case PROBE_ENDPOINT_OPENAI:
      return 'OpenAI Chat'
    case PROBE_ENDPOINT_OPENAI_RESPONSE:
      return 'OpenAI Responses'
    case PROBE_ENDPOINT_ANTHROPIC:
      return 'Anthropic'
    case PROBE_ENDPOINT_GEMINI:
      return 'Gemini'
    default:
      return ''
  }
}

const UNSUPPORTED_IMAGE_MODEL_SUBSTRINGS = [
  'dall-e-3',
  'dall-e-2',
  'gpt-image-1',
  'flux-',
  'flux.1-',
  'seedream',
]

/** Mirrors pkg/channelmonitor.IsUnsupportedProbeModelName. */
export function isUnsupportedProbeModelName(modelName: string): boolean {
  const lower = modelName.trim().toLowerCase()
  if (lower === '') return true
  if (lower.includes('rerank')) return true
  if (
    lower.includes('embedding') ||
    lower.startsWith('m3e') ||
    lower.includes('bge-') ||
    lower.includes('embed')
  ) {
    return true
  }
  if (lower.startsWith('imagen-')) return true
  return UNSUPPORTED_IMAGE_MODEL_SUBSTRINGS.some((token) =>
    lower.includes(token)
  )
}
