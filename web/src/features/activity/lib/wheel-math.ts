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
import {
  ACTIVITY_THANKS_SECTOR_COLOR,
  ACTIVITY_WHEEL_PALETTE,
} from '../constants'
import type { ActivityPrize } from '../types'

const HEX_COLOR_PATTERN = /^#[0-9a-fA-F]{6}$/

export function getPrizeSectorColor(
  prize: Pick<ActivityPrize, 'color' | 'type'>,
  index: number
): string {
  const trimmed = prize.color?.trim() ?? ''
  if (HEX_COLOR_PATTERN.test(trimmed)) {
    return trimmed
  }
  if (prize.type === 'thanks') {
    return ACTIVITY_THANKS_SECTOR_COLOR
  }
  return ACTIVITY_WHEEL_PALETTE[index % ACTIVITY_WHEEL_PALETTE.length]
}

export function isLightHexColor(hexColor: string): boolean {
  const trimmed = hexColor.trim()
  if (!HEX_COLOR_PATTERN.test(trimmed)) {
    return false
  }
  const r = Number.parseInt(trimmed.slice(1, 3), 16) / 255
  const g = Number.parseInt(trimmed.slice(3, 5), 16) / 255
  const b = Number.parseInt(trimmed.slice(5, 7), 16) / 255
  const toLinear = (channel: number) =>
    channel <= 0.03928 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4
  const luminance =
    0.2126 * toLinear(r) + 0.7152 * toLinear(g) + 0.0722 * toLinear(b)
  return luminance > 0.42
}

export function getSectorTextColor(sectorColor: string): string {
  return isLightHexColor(sectorColor) ? '#7A161E' : '#FFFDF7'
}

export function polarToCartesian(
  cx: number,
  cy: number,
  radius: number,
  angleInDegrees: number
): { x: number; y: number } {
  const angleInRadians = ((angleInDegrees - 90) * Math.PI) / 180
  return {
    x: cx + radius * Math.cos(angleInRadians),
    y: cy + radius * Math.sin(angleInRadians),
  }
}

export function describeSectorPath(
  cx: number,
  cy: number,
  radius: number,
  startAngle: number,
  endAngle: number
): string {
  const start = polarToCartesian(cx, cy, radius, endAngle)
  const end = polarToCartesian(cx, cy, radius, startAngle)
  const largeArcFlag = endAngle - startAngle <= 180 ? '0' : '1'
  return [
    'M',
    cx,
    cy,
    'L',
    start.x.toFixed(3),
    start.y.toFixed(3),
    'A',
    radius,
    radius,
    0,
    largeArcFlag,
    0,
    end.x.toFixed(3),
    end.y.toFixed(3),
    'Z',
  ].join(' ')
}

/**
 * Computes the next clockwise CSS rotation angle (in degrees) so that sector
 * `prizeIndex` (out of `totalPrizes`, drawn clockwise starting at 0 deg = 12 o'clock)
 * lands squarely beneath the fixed 12 o'clock pointer after `extraTurns` full rotations.
 */
export function computeSpinTargetAngle(
  currentRotation: number,
  prizeIndex: number,
  totalPrizes: number,
  options?: { extraTurns?: number; jitterRatio?: number }
): number {
  if (totalPrizes <= 0) {
    return currentRotation
  }
  const safeIndex = ((prizeIndex % totalPrizes) + totalPrizes) % totalPrizes
  const sliceAngle = 360 / totalPrizes
  const extraTurns = options?.extraTurns ?? 5
  const jitterRatio = Math.max(-0.25, Math.min(0.25, options?.jitterRatio ?? 0))
  const sectorCenter = (safeIndex + 0.5 + jitterRatio) * sliceAngle
  const desiredMod = (360 - (sectorCenter % 360)) % 360
  const currentMod = ((currentRotation % 360) + 360) % 360
  let delta = desiredMod - currentMod
  if (delta <= 0) {
    delta += 360
  }
  return currentRotation + extraTurns * 360 + delta
}

export function formatCountdownParts(diffSeconds: number): {
  days: number
  hours: number
  minutes: number
  seconds: number
} {
  const clamped = Math.max(0, Math.floor(diffSeconds))
  const days = Math.floor(clamped / 86400)
  const hours = Math.floor((clamped % 86400) / 3600)
  const minutes = Math.floor((clamped % 3600) / 60)
  const seconds = clamped % 60
  return { days, hours, minutes, seconds }
}

function charDisplayUnits(ch: string): number {
  return /[\u1100-\u115f\u2e80-\ua4cf\uac00-\ud7a3\uf900-\ufaff\ufe10-\ufe19\ufe30-\ufe6f\uff00-\uff60\uffe0-\uffe6]/.test(
    ch
  )
    ? 2
    : 1
}

/**
 * Truncates a wheel sector label by display width (wide CJK/fullwidth = 2 units,
 * ASCII/narrow = 1 unit) against a budget of `maxChars * 2` units so mixed
 * numbers/English + Chinese prize names fit naturally without premature clipping.
 */
export function truncateSectorLabel(label: string, maxChars: number): string {
  const chars = [...label.trim()]
  const maxUnits = Math.max(2, Math.floor(maxChars) * 2)
  let totalUnits = 0
  for (const ch of chars) {
    totalUnits += charDisplayUnits(ch)
  }
  if (totalUnits <= maxUnits) {
    return chars.join('')
  }
  const ellipsisBudget = maxUnits - 2
  let used = 0
  let kept = ''
  for (const ch of chars) {
    const w = charDisplayUnits(ch)
    if (used + w > ellipsisBudget) {
      break
    }
    used += w
    kept += ch
  }
  if (!kept && chars.length > 0) {
    kept = chars[0]
  }
  return `${kept.trimEnd()}…`
}
