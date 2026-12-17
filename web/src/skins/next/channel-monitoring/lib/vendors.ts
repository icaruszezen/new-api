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
import type { MonitorView } from '@/features/channel-monitoring/types'

import { isAbnormalMonitor } from './metrics'

export type MonitorVendorInfo = {
  id: string
  /** Static brand label or i18n key when `translatable` is true. */
  label: string
  translatable?: boolean
}

export type VendorChip = MonitorVendorInfo & {
  count: number
}

export type MonitorFilterCriteria = {
  onlyAbnormal: boolean
  vendorId: string | null
  query: string
}

type CanonicalVendorRule = {
  id: string
  label: string
  translatable?: boolean
  aliases: readonly string[]
}

/**
 * Canonical vendor normalization and priority order for icon prefixes
 * returned by the public channel monitoring endpoint.
 */
const CANONICAL_VENDORS: readonly CanonicalVendorRule[] = [
  { id: 'openai', label: 'OpenAI', aliases: ['openai'] },
  { id: 'claude', label: 'Claude', aliases: ['claude', 'anthropic'] },
  { id: 'deepseek', label: 'DeepSeek', aliases: ['deepseek'] },
  { id: 'xai', label: 'xAI', aliases: ['xai', 'grok'] },
  {
    id: 'zhipu',
    label: 'Zhipu GLM',
    translatable: true,
    aliases: ['zhipu', 'chatglm'],
  },
  { id: 'gemini', label: 'Gemini', aliases: ['gemini', 'google', 'vertexai'] },
  { id: 'qwen', label: 'Qwen', aliases: ['qwen', 'alibaba', 'alibabacloud'] },
  { id: 'moonshot', label: 'Moonshot', aliases: ['moonshot', 'kimi'] },
  { id: 'minimax', label: 'MiniMax', aliases: ['minimax'] },
  { id: 'doubao', label: 'Doubao', aliases: ['doubao', 'bytedance'] },
  { id: 'mistral', label: 'Mistral', aliases: ['mistral'] },
  { id: 'meta', label: 'Meta', aliases: ['meta', 'ollama'] },
]

const ALIAS_MAP = new Map<string, { rule: CanonicalVendorRule; rank: number }>()
CANONICAL_VENDORS.forEach((rule, rank) => {
  for (const alias of rule.aliases) {
    ALIAS_MAP.set(alias, { rule, rank })
  }
})

export function resolveMonitorVendor(
  icon: string | undefined | null
): MonitorVendorInfo | null {
  const rawPrefix = icon?.trim().split('.')[0]?.trim()
  if (!rawPrefix) {
    return null
  }

  const normalized = rawPrefix.toLowerCase()
  const matched = ALIAS_MAP.get(normalized)
  if (matched) {
    return {
      id: matched.rule.id,
      label: matched.rule.label,
      translatable: matched.rule.translatable,
    }
  }

  return {
    id: normalized,
    label: rawPrefix,
  }
}

export function extractVendorChips(
  monitors: readonly MonitorView[]
): VendorChip[] {
  const map = new Map<string, VendorChip>()

  for (const monitor of monitors) {
    const info = resolveMonitorVendor(monitor.icon)
    if (!info) {
      continue
    }
    const existing = map.get(info.id)
    if (existing) {
      existing.count += 1
    } else {
      map.set(info.id, { ...info, count: 1 })
    }
  }

  const rankOf = (id: string) => {
    const found = ALIAS_MAP.get(id)
    return found ? found.rank : CANONICAL_VENDORS.length
  }

  return [...map.values()].sort((a, b) => {
    const rankDelta = rankOf(a.id) - rankOf(b.id)
    if (rankDelta !== 0) return rankDelta
    const countDelta = b.count - a.count
    if (countDelta !== 0) return countDelta
    return a.label.localeCompare(b.label)
  })
}

export function filterMonitors(
  monitors: readonly MonitorView[],
  criteria: MonitorFilterCriteria,
  translateLabel?: (info: MonitorVendorInfo) => string
): MonitorView[] {
  const trimmedQuery = criteria.query.trim().toLowerCase()

  return monitors.filter((monitor) => {
    if (criteria.onlyAbnormal && !isAbnormalMonitor(monitor)) {
      return false
    }

    const vendor = resolveMonitorVendor(monitor.icon)
    if (criteria.vendorId !== null && vendor?.id !== criteria.vendorId) {
      return false
    }

    if (!trimmedQuery) {
      return true
    }

    if (monitor.name.toLowerCase().includes(trimmedQuery)) {
      return true
    }
    if (monitor.model.toLowerCase().includes(trimmedQuery)) {
      return true
    }
    if (vendor) {
      const displayLabel = translateLabel
        ? translateLabel(vendor)
        : vendor.label
      if (
        vendor.label.toLowerCase().includes(trimmedQuery) ||
        displayLabel.toLowerCase().includes(trimmedQuery)
      ) {
        return true
      }
    }
    return false
  })
}
