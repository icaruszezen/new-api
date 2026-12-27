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

import dayjs from 'dayjs'

import { DEFAULT_SAMPLE_WINDOW_SECONDS } from '../constants'
import {
  BEAT_STATUS_DOWN,
  BEAT_STATUS_SLOW,
  BEAT_STATUS_UP,
  type Beat,
} from '../types'

/** Availability HSL hue multiplier: 0%=red(0) / 50%=yellow(60) / 100%=green(120). */
const HSL_HUE_PER_PERCENT = 1.2
const HSL_SATURATION = 72
const HSL_LIGHTNESS = 42

export type HealthScoreBand =
  | 'score0'
  | 'score1'
  | 'score2'
  | 'score3'
  | 'score4'
  | 'score5'
  | 'score6'
  | 'score7'
  | 'score8'
  | 'score9'
  | 'score10'
  | 'unknown'

/** Multi-stop green → yellow → red, matching sub2api V2 pulse cells. */
export const HEALTH_SCORE_COLORS: Record<HealthScoreBand, string> = {
  score10: '#16a34a',
  score9: '#22c55e',
  score8: '#4ade80',
  score7: '#a3e635',
  score6: '#facc15',
  score5: '#fbbf24',
  score4: '#f59e0b',
  score3: '#f97316',
  score2: '#fb7185',
  score1: '#f87171',
  score0: 'rgb(239, 67, 67)',
  unknown: '#9ca3af',
}

export const BEAT_HEIGHT_PCT = {
  up: 100,
  slow: 65,
  down: 35,
  empty: 15,
} as const

export type AlignedBeatSlot = {
  id: string
  slotTs?: number
  beat?: Beat
}

export function hslForPct(pct: number | null | undefined): string | undefined {
  if (pct === null || pct === undefined || Number.isNaN(pct)) return undefined
  const clamped = Math.max(0, Math.min(100, pct))
  const hue = clamped * HSL_HUE_PER_PERCENT
  return `hsl(${hue} ${HSL_SATURATION}% ${HSL_LIGHTNESS}%)`
}

export function scoreToBand(
  score: number | null | undefined
): HealthScoreBand {
  if (score == null || Number.isNaN(score)) return 'unknown'
  const clamped = Math.max(0, Math.min(100, score))
  const band = Math.round(clamped / 10)
  return `score${Math.max(0, Math.min(10, band))}` as HealthScoreBand
}

export function beatWindowSuccessRate(beat: Beat): number | null {
  if (
    typeof beat.success_rate === 'number' &&
    Number.isFinite(beat.success_rate)
  ) {
    return beat.success_rate
  }
  if (beat.status === BEAT_STATUS_UP || beat.status === BEAT_STATUS_SLOW) {
    return 100
  }
  if (beat.status === BEAT_STATUS_DOWN) {
    return 0
  }
  return null
}

export function beatHeightPct(status: number | undefined): number {
  if (status === BEAT_STATUS_UP) return BEAT_HEIGHT_PCT.up
  if (status === BEAT_STATUS_SLOW) return BEAT_HEIGHT_PCT.slow
  if (status === BEAT_STATUS_DOWN) return BEAT_HEIGHT_PCT.down
  return BEAT_HEIGHT_PCT.empty
}

export function beatBarColor(beat?: Beat): string {
  if (!beat) return HEALTH_SCORE_COLORS.unknown
  return HEALTH_SCORE_COLORS[scoreToBand(beatWindowSuccessRate(beat))]
}

/**
 * Aligns beats onto a continuous chronological grid when `windowStartTs` is provided
 * (leaving empty 5-minute windows as gray gaps in their true time positions),
 * or falls back to left-padding for fixtures without a server window anchor.
 */
export function buildAlignedBeatSlots(
  beats: readonly Beat[],
  slots: number,
  windowStartTs?: number,
  windowSeconds = DEFAULT_SAMPLE_WINDOW_SECONDS
): AlignedBeatSlot[] {
  const safeSlots = Math.max(0, slots)
  if (safeSlots === 0) return []

  if (
    typeof windowStartTs === 'number' &&
    windowStartTs > 0 &&
    windowSeconds > 0
  ) {
    const byTs = new Map<number, Beat>()
    for (const beat of beats) {
      byTs.set(beat.ts, beat)
    }
    return Array.from({ length: safeSlots }, (_, idx) => {
      const slotTs = windowStartTs + idx * windowSeconds
      return {
        id: `slot-${slotTs}`,
        slotTs,
        beat: byTs.get(slotTs),
      }
    })
  }

  const visible = beats.slice(-safeSlots)
  const gapCount = Math.max(0, safeSlots - visible.length)
  return [
    ...Array.from({ length: gapCount }, (_, offset) => ({
      id: `gap-${gapCount - offset}`,
    })),
    ...visible.map((beat) => ({
      id: `beat-${beat.ts}`,
      slotTs: beat.ts,
      beat,
    })),
  ]
}

export function formatBeatTimeRange(
  ts: number,
  windowSeconds = DEFAULT_SAMPLE_WINDOW_SECONDS
): string {
  if (!ts || ts <= 0) return ''
  const step = windowSeconds > 0 ? windowSeconds : DEFAULT_SAMPLE_WINDOW_SECONDS
  return `${dayjs.unix(ts).format('HH:mm')}–${dayjs.unix(ts + step).format('HH:mm')}`
}
