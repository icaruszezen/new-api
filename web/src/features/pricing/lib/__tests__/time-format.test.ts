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
  MATCH_EQ,
  MATCH_GTE,
  MATCH_LT,
  MATCH_RANGE,
  type TimeCondition,
} from '../billing-expr'
import {
  formatTimeConditionLabel,
  formatTimeConditionsSummary,
} from '../time-format'

const identityT = (key: string) => key

function makeTimeCondition(
  overrides: Partial<TimeCondition> = {}
): TimeCondition {
  return {
    source: 'time',
    timeFunc: 'weekday',
    timezone: 'Asia/Shanghai',
    mode: MATCH_RANGE,
    value: '',
    rangeStart: '1',
    rangeEnd: '6',
    ...overrides,
  }
}

describe('formatTimeConditionLabel', () => {
  test('omits timezone suffix when includeTimezone is false', () => {
    expect(
      formatTimeConditionLabel(makeTimeCondition(), identityT, {
        includeTimezone: false,
      })
    ).toBe('Monday–Friday')
  })

  test('defaults empty timezone to UTC', () => {
    expect(
      formatTimeConditionLabel(makeTimeCondition({ timezone: '' }), identityT)
    ).toBe('Monday–Friday (UTC)')
  })

  test('falls back to explicit comparison when range bounds are invalid or out of domain', () => {
    expect(
      formatTimeConditionLabel(
        makeTimeCondition({ rangeStart: '1', rangeEnd: '7' }),
        identityT
      )
    ).toBe('Weekday ≥ 1 && < 7 (Asia/Shanghai)')

    expect(
      formatTimeConditionLabel(
        makeTimeCondition({ rangeStart: 'abc', rangeEnd: '5' }),
        identityT
      )
    ).toBe('Weekday ≥ abc && < 5 (Asia/Shanghai)')

    expect(
      formatTimeConditionLabel(
        makeTimeCondition({ rangeStart: '', rangeEnd: '6' }),
        identityT
      )
    ).toBe('Weekday ≥  && < 6 (Asia/Shanghai)')
  })

  test('formats scalar weekday equality as weekday name and non-equality with operator', () => {
    expect(
      formatTimeConditionLabel(
        makeTimeCondition({ mode: MATCH_EQ, value: '6' }),
        identityT
      )
    ).toBe('Saturday (Asia/Shanghai)')

    expect(
      formatTimeConditionLabel(
        makeTimeCondition({ mode: MATCH_GTE, value: '1' }),
        identityT
      )
    ).toBe('Weekday ≥ 1 (Asia/Shanghai)')

    expect(
      formatTimeConditionLabel(
        makeTimeCondition({ mode: MATCH_LT, value: '6' }),
        identityT
      )
    ).toBe('Weekday < 6 (Asia/Shanghai)')
  })
})

describe('formatTimeConditionsSummary', () => {
  test('returns empty string for empty conditions', () => {
    expect(formatTimeConditionsSummary([], identityT)).toBe('')
  })

  test('merges shared timezone at the end using the provided separator', () => {
    const summary = formatTimeConditionsSummary(
      [
        makeTimeCondition({
          timeFunc: 'weekday',
          rangeStart: '1',
          rangeEnd: '6',
        }),
        makeTimeCondition({
          timeFunc: 'hour',
          rangeStart: '9',
          rangeEnd: '12',
        }),
      ],
      identityT,
      ' · '
    )
    expect(summary).toBe('Monday–Friday · 09:00–12:00 (Asia/Shanghai)')
  })

  test('retains per-condition timezones when conditions use different timezones', () => {
    const summary = formatTimeConditionsSummary(
      [
        makeTimeCondition({
          timeFunc: 'weekday',
          timezone: 'Asia/Shanghai',
          rangeStart: '1',
          rangeEnd: '6',
        }),
        makeTimeCondition({
          timeFunc: 'hour',
          timezone: 'UTC',
          rangeStart: '9',
          rangeEnd: '12',
        }),
      ],
      identityT,
      ' && '
    )
    expect(summary).toBe('Monday–Friday (Asia/Shanghai) && 09:00–12:00 (UTC)')
  })
})
