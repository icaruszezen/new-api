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

import {
  buildChannelsPageSearch,
  buildUsageLogsSearch,
  formatCompactNumber,
  formatMs,
  formatPercent,
  getRateToneClass,
} from '../lib/format'

describe('health-monitor format helpers', () => {
  test('formatPercent renders null/undefined as -- and clamps precision cleanly', () => {
    expect(formatPercent(null)).toBe('--')
    expect(formatPercent(undefined)).toBe('--')
    expect(formatPercent(100)).toBe('100%')
    expect(formatPercent(0)).toBe('0%')
    expect(formatPercent(98.45)).toBe('98.5%')
    expect(formatPercent(4.25)).toBe('4.25%')
  })

  test('formatCompactNumber formats zero, small, K, and M counts', () => {
    expect(formatCompactNumber(0)).toBe('0')
    expect(formatCompactNumber(950)).toBe('950')
    expect(formatCompactNumber(12500)).toBe('12.5K')
    expect(formatCompactNumber(2_400_000)).toBe('2.4M')
  })

  test('formatMs formats milliseconds and seconds', () => {
    expect(formatMs(0)).toBe('--')
    expect(formatMs(null)).toBe('--')
    expect(formatMs(420)).toBe('420ms')
    expect(formatMs(1850)).toBe('1.85s')
  })

  test('getRateToneClass classifies success, retry, and cache thresholds', () => {
    expect(getRateToneClass(99, 'success')).toContain('emerald')
    expect(getRateToneClass(94, 'success')).toContain('amber')
    expect(getRateToneClass(82, 'success')).toContain('rose')
    expect(getRateToneClass(15, 'retry')).toContain('amber')
    expect(getRateToneClass(60, 'cache')).toContain('emerald')
    expect(getRateToneClass(null, 'success')).toContain('muted')
  })

  test('buildUsageLogsSearch omits unknown group and includes error types when errorOnly is set', () => {
    expect(
      buildUsageLogsSearch({
        group: 'unknown',
        channelId: 42,
        model: 'gpt-4o',
        errorOnly: true,
        startTs: 1000,
        endTs: 2000,
      })
    ).toEqual({
      channel: '42',
      model: 'gpt-4o',
      type: ['5', '8'],
      startTime: 1000,
      endTime: 2000,
    })

    expect(
      buildUsageLogsSearch({
        group: 'vip',
        requestId: 'req-123',
      })
    ).toEqual({
      group: 'vip',
      requestId: 'req-123',
    })
  })

  test('buildChannelsPageSearch wraps valid group in array and skips unknown', () => {
    expect(
      buildChannelsPageSearch({ group: 'vip', channelName: 'Primary' })
    ).toEqual({
      group: ['vip'],
      filter: 'Primary',
    })
    expect(buildChannelsPageSearch({ group: 'unknown' })).toEqual({})
  })
})
