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
import type { CSSProperties } from 'react'

import {
  DEFAULT_SAMPLE_WINDOW_SECONDS,
  NORMAL_SUCCESS_RATE_THRESHOLD,
} from '../constants'
import {
  BEAT_STATUS_DOWN,
  BEAT_STATUS_SLOW,
  BEAT_STATUS_UP,
  type Beat,
} from '../types'

/**
 * Hue stops for the (0%, 98%) degraded gradient:
 * 0% -> 0° (red), 49% midpoint -> 55° (yellow), 98% -> 90° (yellow-green).
 * Values >= 98% switch crisply into emerald/green (normal); 0% stays pure red.
 */
const DEGRADED_MIDPOINT_HUE = 55
const DEGRADED_MAX_HUE = 90
const DEGRADED_BAR_SATURATION = 84
const DEGRADED_BAR_LIGHTNESS = 52

export const MONITOR_STATUS_COLORS = {
  normalFull: '#16a34a',
  normal: '#22c55e',
  abnormal: 'rgb(239, 67, 67)',
  unknown: '#9ca3af',
} as const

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

export type UptimeDisplayStyle = {
  className: string
  style?: CSSProperties
}

/**
 * Maps a success rate in [0, 98] onto a continuous hue arc:
 * 0% red (0°) -> 49% yellow (55°) -> 98% yellow-green (90°).
 */
export function degradedRateHue(pct: number): number {
  const clamped = Math.max(0, Math.min(NORMAL_SUCCESS_RATE_THRESHOLD, pct))
  const midpoint = NORMAL_SUCCESS_RATE_THRESHOLD / 2
  const hue =
    clamped <= midpoint
      ? (clamped / midpoint) * DEGRADED_MIDPOINT_HUE
      : DEGRADED_MIDPOINT_HUE +
        ((clamped - midpoint) / midpoint) *
          (DEGRADED_MAX_HUE - DEGRADED_MIDPOINT_HUE)
  return Number(hue.toFixed(1))
}

/** Continuous HSL fill colour for 5-minute windows in the (0%, 98%) degraded range. */
export function degradedGradientColor(pct: number): string {
  const hue = degradedRateHue(pct)
  return `hsl(${hue} ${DEGRADED_BAR_SATURATION}% ${DEGRADED_BAR_LIGHTNESS}%)`
}

/**
 * Shared success-rate text styling for both Classic and Next monitor cards:
 * - >= 98%: emerald green (Normal)
 * - (0%, 98%): continuous red -> yellow -> yellow-green HSL gradient (theme-adaptive lightness)
 * - 0%: red (Abnormal)
 * - null / NaN: muted gray (No data)
 */
export function uptimeDisplayStyle(
  uptime: number | null | undefined
): UptimeDisplayStyle {
  if (uptime === null || uptime === undefined || Number.isNaN(uptime)) {
    return { className: 'text-muted-foreground' }
  }
  if (uptime >= NORMAL_SUCCESS_RATE_THRESHOLD) {
    return { className: 'text-emerald-600 dark:text-emerald-400' }
  }
  if (uptime <= 0) {
    return { className: 'text-red-600 dark:text-rose-400' }
  }
  const hue = degradedRateHue(uptime)
  return {
    className:
      'text-[color:hsl(var(--uptime-hue)_78%_35%)] dark:text-[color:hsl(var(--uptime-hue)_84%_60%)]',
    style: { '--uptime-hue': String(hue) } as CSSProperties,
  }
}

export function beatWindowSuccessRate(beat: Beat): number | null {
  if (
    typeof beat.success_rate === 'number' &&
    Number.isFinite(beat.success_rate)
  ) {
    return beat.success_rate
  }
  if (beat.status === BEAT_STATUS_UP) {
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
  if (!beat) return MONITOR_STATUS_COLORS.unknown
  const rate = beatWindowSuccessRate(beat)
  if (rate === null) {
    if (beat.status === BEAT_STATUS_SLOW) {
      return degradedGradientColor(NORMAL_SUCCESS_RATE_THRESHOLD / 2)
    }
    return MONITOR_STATUS_COLORS.unknown
  }
  if (rate <= 0) return MONITOR_STATUS_COLORS.abnormal
  if (rate >= 100) return MONITOR_STATUS_COLORS.normalFull
  if (rate >= NORMAL_SUCCESS_RATE_THRESHOLD) return MONITOR_STATUS_COLORS.normal
  return degradedGradientColor(rate)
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
