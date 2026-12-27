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
along with this program. If you did not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { describe, expect, test } from 'vitest'

import {
  BEAT_HEIGHT_PCT,
  MONITOR_STATUS_COLORS,
  beatBarColor,
  beatHeightPct,
  beatWindowSuccessRate,
  buildAlignedBeatSlots,
  degradedGradientColor,
  degradedRateHue,
  formatBeatTimeRange,
  uptimeDisplayStyle,
} from '../lib/monitor-colors'
import { BEAT_STATUS_DOWN, BEAT_STATUS_SLOW, BEAT_STATUS_UP } from '../types'

describe('monitor colors', () => {
  test('maps [0, 98] onto a continuous red -> yellow -> yellow-green hue arc', () => {
    expect(degradedRateHue(0)).toBe(0)
    expect(degradedRateHue(49)).toBe(55)
    expect(degradedRateHue(98)).toBe(90)
    expect(degradedRateHue(97.9)).toBe(89.9)
    expect(degradedRateHue(10)).toBe(11.2)
  })

  test('styles card uptime with emerald >=98%, continuous HSL in (0%,98%), red at 0%, and muted on null', () => {
    expect(uptimeDisplayStyle(100)).toEqual({
      className: 'text-emerald-600 dark:text-emerald-400',
    })
    expect(uptimeDisplayStyle(98)).toEqual({
      className: 'text-emerald-600 dark:text-emerald-400',
    })

    const mid = uptimeDisplayStyle(49)
    expect(mid.className).toContain('--uptime-hue')
    expect(mid.style).toEqual({ '--uptime-hue': '55' })

    const nearThreshold = uptimeDisplayStyle(97.9)
    expect(nearThreshold.style).toEqual({ '--uptime-hue': '89.9' })

    expect(uptimeDisplayStyle(0)).toEqual({
      className: 'text-red-600 dark:text-rose-400',
    })
    expect(uptimeDisplayStyle(null)).toEqual({
      className: 'text-muted-foreground',
    })
  })

  test('uses explicit success_rate and avoids fabricating 100% for degraded beats', () => {
    expect(
      beatWindowSuccessRate({
        ts: 1,
        status: BEAT_STATUS_SLOW,
        success_rate: 10,
      })
    ).toBe(10)
    expect(beatWindowSuccessRate({ ts: 1, status: BEAT_STATUS_UP })).toBe(100)
    expect(beatWindowSuccessRate({ ts: 1, status: BEAT_STATUS_SLOW })).toBeNull()
    expect(beatWindowSuccessRate({ ts: 1, status: BEAT_STATUS_DOWN })).toBe(0)
  })

  test('encodes beat height by representative status', () => {
    expect(beatHeightPct(BEAT_STATUS_UP)).toBe(BEAT_HEIGHT_PCT.up)
    expect(beatHeightPct(BEAT_STATUS_SLOW)).toBe(BEAT_HEIGHT_PCT.slow)
    expect(beatHeightPct(BEAT_STATUS_DOWN)).toBe(BEAT_HEIGHT_PCT.down)
    expect(beatHeightPct(undefined)).toBe(BEAT_HEIGHT_PCT.empty)
  })

  test('paints >=98% green, (0%,98%) continuous HSL gradient, 0% red, and missing gray', () => {
    expect(
      beatBarColor({ ts: 1, status: BEAT_STATUS_UP, success_rate: 100 })
    ).toBe(MONITOR_STATUS_COLORS.normalFull)
    expect(
      beatBarColor({ ts: 1, status: BEAT_STATUS_UP, success_rate: 98 })
    ).toBe(MONITOR_STATUS_COLORS.normal)
    expect(
      beatBarColor({ ts: 1, status: BEAT_STATUS_SLOW, success_rate: 97.9 })
    ).toBe(degradedGradientColor(97.9))
    expect(
      beatBarColor({ ts: 1, status: BEAT_STATUS_SLOW, success_rate: 49 })
    ).toBe('hsl(55 84% 52%)')
    expect(
      beatBarColor({ ts: 1, status: BEAT_STATUS_SLOW, success_rate: 10 })
    ).toBe('hsl(11.2 84% 52%)')
    expect(beatBarColor({ ts: 1, status: BEAT_STATUS_SLOW })).toBe(
      'hsl(55 84% 52%)'
    )
    expect(
      beatBarColor({ ts: 1, status: BEAT_STATUS_DOWN, success_rate: 0 })
    ).toBe(MONITOR_STATUS_COLORS.abnormal)
    expect(beatBarColor(undefined)).toBe(MONITOR_STATUS_COLORS.unknown)
  })

  test('aligns 5-minute slots chronologically and preserves interior gaps', () => {
    const start = 1_700_000_100
    const aligned = buildAlignedBeatSlots(
      [
        { ts: start, status: BEAT_STATUS_UP, success_rate: 100 },
        { ts: start + 600, status: BEAT_STATUS_SLOW, success_rate: 75 },
      ],
      4,
      start,
      300
    )

    expect(aligned).toHaveLength(4)
    expect(aligned[0].beat?.ts).toBe(start)
    expect(aligned[1].beat).toBeUndefined()
    expect(aligned[2].beat?.ts).toBe(start + 600)
    expect(aligned[3].beat).toBeUndefined()
    expect(formatBeatTimeRange(start, 300)).toMatch(/^\d{2}:\d{2}–\d{2}:\d{2}$/)
  })
})
