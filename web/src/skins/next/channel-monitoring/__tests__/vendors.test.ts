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
import { describe, expect, test } from 'vitest'

import type { MonitorView } from '@/features/channel-monitoring/types'

import {
  extractVendorChips,
  filterMonitors,
  resolveMonitorVendor,
} from '../lib/vendors'

function makeMonitor(overrides: Partial<MonitorView> = {}): MonitorView {
  return {
    id: 'm1',
    name: 'Monitor',
    model: 'gpt-5',
    icon: 'OpenAI',
    status: 'up',
    avg_ttft_ms: 1000,
    ping_ms: 30,
    uptime: 99.5,
    beats: [],
    ...overrides,
  }
}

describe('channel monitoring vendor extraction and filtering', () => {
  test('normalizes known vendor icon aliases and falls back to icon prefix for unknown vendors', () => {
    expect(resolveMonitorVendor('OpenAI')).toEqual({
      id: 'openai',
      label: 'OpenAI',
      translatable: undefined,
    })
    expect(resolveMonitorVendor('Claude.Color')).toEqual({
      id: 'claude',
      label: 'Claude',
      translatable: undefined,
    })
    expect(resolveMonitorVendor('Anthropic')).toEqual({
      id: 'claude',
      label: 'Claude',
      translatable: undefined,
    })
    expect(resolveMonitorVendor('Grok')).toEqual({
      id: 'xai',
      label: 'xAI',
      translatable: undefined,
    })
    expect(resolveMonitorVendor('XAI')).toEqual({
      id: 'xai',
      label: 'xAI',
      translatable: undefined,
    })
    expect(resolveMonitorVendor('Zhipu.Color')).toEqual({
      id: 'zhipu',
      label: 'Zhipu GLM',
      translatable: true,
    })
    expect(resolveMonitorVendor('CustomProvider.Color')).toEqual({
      id: 'customprovider',
      label: 'CustomProvider',
    })
    expect(resolveMonitorVendor('')).toBeNull()
  })

  test('derives deduplicated vendor chips ordered by featured priority', () => {
    const chips = extractVendorChips([
      makeMonitor({ id: '1', icon: 'Zhipu.Color' }),
      makeMonitor({ id: '2', icon: 'Grok' }),
      makeMonitor({ id: '3', icon: 'XAI' }),
      makeMonitor({ id: '4', icon: 'OpenAI' }),
      makeMonitor({ id: '5', icon: 'Claude.Color' }),
      makeMonitor({ id: '6', icon: 'DeepSeek.Color' }),
      makeMonitor({ id: '7', icon: '' }),
    ])

    expect(chips.map((c) => [c.id, c.count])).toEqual([
      ['openai', 1],
      ['claude', 1],
      ['deepseek', 1],
      ['xai', 2],
      ['zhipu', 1],
    ])
  })

  test('combines abnormal status, vendor filter, and keyword search across name, model, and translated vendor label', () => {
    const monitors = [
      makeMonitor({
        id: 'openai-up',
        name: 'gpt pool',
        model: 'gpt-5-sol',
        icon: 'OpenAI',
        status: 'up',
      }),
      makeMonitor({
        id: 'claude-down',
        name: 'kiro channel',
        model: 'claude-sonnet-4',
        icon: 'Claude.Color',
        status: 'down',
      }),
      makeMonitor({
        id: 'zhipu-degraded',
        name: 'glm channel',
        model: 'glm-4.7',
        icon: 'Zhipu.Color',
        status: 'degraded',
      }),
    ]

    expect(
      filterMonitors(monitors, {
        onlyAbnormal: true,
        vendorId: 'claude',
        query: '',
      }).map((m) => m.id)
    ).toEqual(['claude-down'])

    expect(
      filterMonitors(
        monitors,
        {
          onlyAbnormal: false,
          vendorId: null,
          query: '智谱',
        },
        (info) => (info.id === 'zhipu' ? '智谱 GLM' : info.label)
      ).map((m) => m.id)
    ).toEqual(['zhipu-degraded'])

    expect(
      filterMonitors(monitors, {
        onlyAbnormal: false,
        vendorId: null,
        query: 'sonnet',
      }).map((m) => m.id)
    ).toEqual(['claude-down'])
  })
})
