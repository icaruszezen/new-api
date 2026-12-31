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

import { ACTIVITY_THANKS_SECTOR_COLOR } from '../constants'
import {
  computeSpinTargetAngle,
  formatCountdownParts,
  getPrizeSectorColor,
  getSectorTextColor,
  isLightHexColor,
  truncateSectorLabel,
} from '../lib/wheel-math'

describe('wheel-math', () => {
  test('computeSpinTargetAngle lands inside target sector under top pointer across consecutive spins', () => {
    const totalPrizes = 6
    const slice = 360 / totalPrizes

    let rotation = 0
    for (const targetIndex of [0, 3, 5, 2]) {
      const next = computeSpinTargetAngle(rotation, targetIndex, totalPrizes, {
        extraTurns: 5,
        jitterRatio: 0,
      })
      expect(next - rotation).toBeGreaterThanOrEqual(5 * 360)

      // Angle at the fixed 12 o'clock pointer in wheel-local coordinates
      const pointerLocalAngle = (((360 - (next % 360)) % 360) + 360) % 360
      const expectedCenter = (targetIndex + 0.5) * slice
      expect(pointerLocalAngle).toBeCloseTo(expectedCenter, 4)
      rotation = next
    }
  })

  test('formatCountdownParts clamps negative durations and splits days/hours/minutes/seconds', () => {
    expect(formatCountdownParts(-10)).toEqual({
      days: 0,
      hours: 0,
      minutes: 0,
      seconds: 0,
    })
    expect(formatCountdownParts(90061)).toEqual({
      days: 1,
      hours: 1,
      minutes: 1,
      seconds: 1,
    })
  })

  test('getPrizeSectorColor prefers valid hex, falls back to warm champagne for thanks, and uses festive palette otherwise', () => {
    expect(getPrizeSectorColor({ color: '#12AB34', type: 'manual' }, 0)).toBe(
      '#12AB34'
    )
    expect(getPrizeSectorColor({ color: 'invalid', type: 'thanks' }, 0)).toBe(
      ACTIVITY_THANKS_SECTOR_COLOR
    )
    expect(getPrizeSectorColor({ color: '', type: 'quota' }, 1)).toMatch(
      /^#[0-9A-F]{6}$/i
    )
  })

  test('getSectorTextColor chooses high-contrast dark burgundy on light/champagne sectors and warm ivory on dark/red sectors', () => {
    expect(isLightHexColor('#FFF5E1')).toBe(true)
    expect(isLightHexColor('#FDE6B8')).toBe(true)
    expect(isLightHexColor('#C81E2B')).toBe(false)
    expect(isLightHexColor('#9E1422')).toBe(false)
    expect(isLightHexColor('invalid')).toBe(false)

    expect(getSectorTextColor('#FFF5E1')).toBe('#7A161E')
    expect(getSectorTextColor('#C81E2B')).toBe('#FFFDF7')
  })

  test('truncateSectorLabel shortens long labels by CJK/ASCII display width', () => {
    expect(truncateSectorLabel('VIP', 5)).toBe('VIP')
    expect(truncateSectorLabel('定制机械键盘', 7)).toBe('定制机械键盘')
    expect(truncateSectorLabel('$0.5 幸运红包', 7)).toBe('$0.5 幸运红包')
    expect(truncateSectorLabel('$50 算力大礼包', 7)).toBe('$50 算力大礼包')
    expect(truncateSectorLabel('VIP 专属纪念徽章', 7)).toBe('VIP 专属纪念…')
    expect(truncateSectorLabel('Mechanical Keyboard', 6)).toBe('Mechanical…')
  })
})
