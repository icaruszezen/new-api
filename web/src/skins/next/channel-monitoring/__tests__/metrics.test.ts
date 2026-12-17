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
  computeChannelMonitoringStats,
  isAbnormalMonitor,
} from '../lib/metrics'

function makeMonitor(overrides: Partial<MonitorView> = {}): MonitorView {
  return {
    id: 'm1',
    name: 'gpt-channel',
    model: 'gpt-5',
    icon: 'OpenAI',
    status: 'up',
    avg_ttft_ms: 1200,
    ping_ms: 40,
    uptime: 99.5,
    beats: [],
    ...overrides,
  }
}

describe('channel monitoring metrics', () => {
  test('counts up as online, degraded and down as abnormal, and unknown in total only', () => {
    const monitors = [
      makeMonitor({ id: '1', status: 'up' }),
      makeMonitor({ id: '2', status: 'degraded' }),
      makeMonitor({ id: '3', status: 'down' }),
      makeMonitor({ id: '4', status: 'unknown' }),
    ]

    const stats = computeChannelMonitoringStats(monitors)

    expect(stats.total).toBe(4)
    expect(stats.online).toBe(1)
    expect(stats.abnormal).toBe(2)
    expect(stats.onlineTone).toBe('degraded')
  })

  test('returns healthy tone when all sampled monitors are up', () => {
    const stats = computeChannelMonitoringStats([
      makeMonitor({ id: '1', status: 'up' }),
      makeMonitor({ id: '2', status: 'up' }),
    ])

    expect(stats.online).toBe(2)
    expect(stats.abnormal).toBe(0)
    expect(stats.onlineTone).toBe('healthy')
  })

  test('returns down tone when no monitor is up and at least one is abnormal', () => {
    const stats = computeChannelMonitoringStats([
      makeMonitor({ id: '1', status: 'down' }),
      makeMonitor({ id: '2', status: 'degraded' }),
    ])

    expect(stats.online).toBe(0)
    expect(stats.abnormal).toBe(2)
    expect(stats.onlineTone).toBe('down')
  })

  test('returns empty defaults when there are no monitors or no measured samples', () => {
    const emptyStats = computeChannelMonitoringStats([])
    expect(emptyStats).toEqual({
      total: 0,
      online: 0,
      abnormal: 0,
      onlineTone: 'empty',
    })

    const unknownOnly = computeChannelMonitoringStats([
      makeMonitor({ status: 'unknown' }),
    ])
    expect(unknownOnly.onlineTone).toBe('empty')
  })

  test('identifies degraded and down monitors as abnormal', () => {
    expect(isAbnormalMonitor(makeMonitor({ status: 'up' }))).toBe(false)
    expect(isAbnormalMonitor(makeMonitor({ status: 'unknown' }))).toBe(false)
    expect(isAbnormalMonitor(makeMonitor({ status: 'degraded' }))).toBe(true)
    expect(isAbnormalMonitor(makeMonitor({ status: 'down' }))).toBe(true)
  })
})
