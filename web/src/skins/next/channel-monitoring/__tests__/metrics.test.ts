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
      makeMonitor({ id: '1', status: 'up', uptime: 99.8, avg_ttft_ms: 1000 }),
      makeMonitor({
        id: '2',
        status: 'degraded',
        uptime: 95.0,
        avg_ttft_ms: 3000,
      }),
      makeMonitor({ id: '3', status: 'down', uptime: 60.0, avg_ttft_ms: 0 }),
      makeMonitor({
        id: '4',
        status: 'unknown',
        uptime: null,
        avg_ttft_ms: 0,
      }),
    ]

    const stats = computeChannelMonitoringStats(monitors)

    expect(stats.total).toBe(4)
    expect(stats.online).toBe(1)
    expect(stats.abnormal).toBe(2)
    expect(stats.avgSuccessRate).toBeCloseTo((99.8 + 95.0 + 60.0) / 3, 4)
    expect(stats.avgFirstTokenMs).toBe(2000)
    expect(stats.onlineTone).toBe('degraded')
    expect(stats.successRateTone).toBe('abnormal')
  })

  test('returns healthy and stable tones when all sampled monitors are up with high uptime', () => {
    const stats = computeChannelMonitoringStats([
      makeMonitor({ id: '1', status: 'up', uptime: 99.2, avg_ttft_ms: 800 }),
      makeMonitor({ id: '2', status: 'up', uptime: 98.8, avg_ttft_ms: 1200 }),
    ])

    expect(stats.online).toBe(2)
    expect(stats.abnormal).toBe(0)
    expect(stats.onlineTone).toBe('healthy')
    expect(stats.successRateTone).toBe('stable')
    expect(stats.avgFirstTokenMs).toBe(1000)
  })

  test('returns down tone when no monitor is up and at least one is abnormal', () => {
    const stats = computeChannelMonitoringStats([
      makeMonitor({ id: '1', status: 'down', uptime: 0, avg_ttft_ms: 0 }),
      makeMonitor({
        id: '2',
        status: 'degraded',
        uptime: 92,
        avg_ttft_ms: 900,
      }),
    ])

    expect(stats.online).toBe(0)
    expect(stats.abnormal).toBe(2)
    expect(stats.onlineTone).toBe('down')
    expect(stats.avgSuccessRate).toBeCloseTo(46, 4)
  })

  test('returns fluctuating tone when average uptime is between 85 and 95 percent', () => {
    const stats = computeChannelMonitoringStats([
      makeMonitor({ id: '1', status: 'up', uptime: 91.5 }),
    ])

    expect(stats.successRateTone).toBe('fluctuating')
  })

  test('returns empty defaults when there are no monitors or no measured samples', () => {
    const emptyStats = computeChannelMonitoringStats([])
    expect(emptyStats).toEqual({
      total: 0,
      online: 0,
      abnormal: 0,
      avgSuccessRate: null,
      avgFirstTokenMs: null,
      onlineTone: 'empty',
      successRateTone: 'empty',
    })

    const unknownOnly = computeChannelMonitoringStats([
      makeMonitor({ status: 'unknown', uptime: null, avg_ttft_ms: 0 }),
    ])
    expect(unknownOnly.onlineTone).toBe('empty')
    expect(unknownOnly.successRateTone).toBe('empty')
    expect(unknownOnly.avgSuccessRate).toBeNull()
    expect(unknownOnly.avgFirstTokenMs).toBeNull()
  })

  test('identifies degraded and down monitors as abnormal', () => {
    expect(isAbnormalMonitor(makeMonitor({ status: 'up' }))).toBe(false)
    expect(isAbnormalMonitor(makeMonitor({ status: 'unknown' }))).toBe(false)
    expect(isAbnormalMonitor(makeMonitor({ status: 'degraded' }))).toBe(true)
    expect(isAbnormalMonitor(makeMonitor({ status: 'down' }))).toBe(true)
  })
})
