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
  HEALTH_SCORE_COLORS,
  beatBarColor,
  beatHeightPct,
  beatWindowSuccessRate,
  buildAlignedBeatSlots,
  formatBeatTimeRange,
  scoreToBand,
  uptimeValueClass,
} from '../lib/monitor-colors'
import { BEAT_STATUS_DOWN, BEAT_STATUS_SLOW, BEAT_STATUS_UP } from '../types'

describe('monitor colors', () => {
  test('aligns card uptime text colour with the 98% normal and 0% abnormal boundaries', () => {
    expect(uptimeValueClass(100)).toContain('text-emerald-600')
    expect(uptimeValueClass(98)).toContain('text-emerald-600')
    expect(uptimeValueClass(97.99)).toContain('text-amber-600')
    expect(uptimeValueClass(50)).toContain('text-amber-600')
    expect(uptimeValueClass(0.01)).toContain('text-amber-600')
    expect(uptimeValueClass(0)).toContain('text-red-600')
    expect(uptimeValueClass(null)).toBe('text-muted-foreground')
  })

  test('maps window success rate onto calibrated bands aligned with 98% and 0% boundaries', () => {
    expect(scoreToBand(100)).toBe('score10')
    expect(scoreToBand(98)).toBe('score9')
    expect(scoreToBand(97.9)).toBe('score8')
    expect(scoreToBand(80)).toBe('score7')
    expect(scoreToBand(50)).toBe('score5')
    expect(scoreToBand(10)).toBe('score2')
    expect(scoreToBand(0.1)).toBe('score1')
    expect(scoreToBand(0)).toBe('score0')
    expect(scoreToBand(null)).toBe('unknown')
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

  test('paints normal, degraded, and abnormal windows with distinct calibrated colours', () => {
    expect(
      beatBarColor({
        ts: 1,
        status: BEAT_STATUS_UP,
        success_rate: 98,
      })
    ).toBe(HEALTH_SCORE_COLORS.score9)
    expect(
      beatBarColor({
        ts: 1,
        status: BEAT_STATUS_SLOW,
        success_rate: 97.9,
      })
    ).toBe(HEALTH_SCORE_COLORS.score8)
    expect(
      beatBarColor({
        ts: 1,
        status: BEAT_STATUS_SLOW,
        success_rate: 10,
      })
    ).toBe(HEALTH_SCORE_COLORS.score2)
    expect(
      beatBarColor({
        ts: 1,
        status: BEAT_STATUS_SLOW,
      })
    ).toBe(HEALTH_SCORE_COLORS.score6)
    expect(
      beatBarColor({
        ts: 1,
        status: BEAT_STATUS_DOWN,
        success_rate: 0,
      })
    ).toBe(HEALTH_SCORE_COLORS.score0)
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
