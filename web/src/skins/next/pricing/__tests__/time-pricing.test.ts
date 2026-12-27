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

import type { PricingModel } from '@/features/pricing/types'

import { formatTimeRuleSummary, getTimePricingInfo } from '../lib/time-pricing'

function dynamicModel(billingExpr: string): PricingModel {
  return {
    id: 1,
    model_name: 'gpt-peak',
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 1,
    enable_groups: ['default'],
    billing_mode: 'tiered_expr',
    billing_expr: billingExpr,
  }
}

describe('time-based (peak/off-peak) pricing evaluation', () => {
  test('returns inactive non-time info for non-dynamic models', () => {
    const info = getTimePricingInfo({
      id: 1,
      model_name: 'gpt-4o',
      quota_type: 0,
      model_ratio: 1,
      completion_ratio: 1,
      enable_groups: ['default'],
    })

    expect(info.hasTimePricing).toBe(false)
    expect(info.activeMultiplier).toBe(1)
    expect(info.rules).toEqual([])
  })

  test('evaluates an overnight hour range in Asia/Shanghai across midnight', () => {
    const model = dynamicModel(
      '(tier("base", p * 3 + c * 15)) * (hour("Asia/Shanghai") >= 21 || hour("Asia/Shanghai") < 6 ? 0.5 : 1)'
    )

    // 2026-06-15 14:30 UTC = 22:30 Asia/Shanghai (inside 21..6)
    const nightInfo = getTimePricingInfo(
      model,
      new Date('2026-06-15T14:30:00Z')
    )
    expect(nightInfo.hasTimePricing).toBe(true)
    expect(nightInfo.hasActiveRule).toBe(true)
    expect(nightInfo.activeMultiplier).toBe(0.5)
    expect(nightInfo.rules[0]?.active).toBe(true)

    // 2026-06-15 20:00 UTC = 04:00 next day Asia/Shanghai (inside 21..6)
    const earlyMorningInfo = getTimePricingInfo(
      model,
      new Date('2026-06-15T20:00:00Z')
    )
    expect(earlyMorningInfo.hasActiveRule).toBe(true)
    expect(earlyMorningInfo.activeMultiplier).toBe(0.5)

    // 2026-06-15 04:00 UTC = 12:00 Asia/Shanghai (outside 21..6)
    const noonInfo = getTimePricingInfo(model, new Date('2026-06-15T04:00:00Z'))
    expect(noonInfo.hasTimePricing).toBe(true)
    expect(noonInfo.hasActiveRule).toBe(false)
    expect(noonInfo.activeMultiplier).toBe(1)
  })

  test('evaluates a within-day range and weekday rules', () => {
    const model = dynamicModel(
      '(tier("base", p * 3 + c * 15)) * (hour("UTC") >= 9 && hour("UTC") < 12 ? 1.5 : 1) * (weekday("UTC") == 0 ? 0.8 : 1)'
    )

    // 2026-06-14 is Sunday (weekday 0), 10:00 UTC matches both rules
    const sundayMorning = getTimePricingInfo(
      model,
      new Date('2026-06-14T10:00:00Z')
    )
    expect(sundayMorning.hasActiveRule).toBe(true)
    expect(sundayMorning.activeMultiplier).toBeCloseTo(1.2)
    expect(sundayMorning.rules.map((r) => r.active)).toEqual([true, true])

    // 2026-06-15 is Monday, 10:00 UTC matches only the hour rule
    const mondayMorning = getTimePricingInfo(
      model,
      new Date('2026-06-15T10:00:00Z')
    )
    expect(mondayMorning.activeMultiplier).toBe(1.5)
    expect(mondayMorning.rules.map((r) => r.active)).toEqual([true, false])
  })

  test('does not auto-apply mixed param + time rules without request context', () => {
    const model = dynamicModel(
      '(tier("base", p * 3 + c * 15)) * (param("service_tier") == "fast" && hour("UTC") >= 9 && hour("UTC") < 12 ? 2 : 1)'
    )

    const info = getTimePricingInfo(model, new Date('2026-06-15T10:00:00Z'))
    expect(info.hasTimePricing).toBe(true)
    expect(info.hasActiveRule).toBe(false)
    expect(info.activeMultiplier).toBe(1)
    expect(info.rules[0]?.isPureTime).toBe(false)
  })

  test('detects raw unparsed expressions referencing time functions', () => {
    const model = dynamicModel('tier("base", p * (hour("UTC") >= 20 ? 1 : 2))')
    const info = getTimePricingInfo(model, new Date('2026-06-15T21:00:00Z'))

    expect(info.hasTimePricing).toBe(true)
    expect(info.rules).toEqual([])
    expect(info.activeMultiplier).toBe(1)
  })

  test('formats hour ranges and weekday labels cleanly', () => {
    const model = dynamicModel(
      '(tier("base", p * 3 + c * 15)) * (hour("Asia/Shanghai") >= 21 || hour("Asia/Shanghai") < 6 ? 0.5 : 1) * (weekday("Asia/Shanghai") == 0 ? 0.8 : 1)'
    )
    const info = getTimePricingInfo(model, new Date('2026-06-15T04:00:00Z'))
    const identityT = (key: string) => key

    expect(formatTimeRuleSummary(info.rules[0], identityT)).toBe(
      '21:00–06:00 (Asia/Shanghai)'
    )
    expect(formatTimeRuleSummary(info.rules[1], identityT)).toBe(
      'Sunday (Asia/Shanghai)'
    )
  })

  test('formats half-open weekday ranges as inclusive localized weekday names and deduplicates shared timezone', () => {
    const model = dynamicModel(
      '(tier("base", p * 1 + c * 4 + cr * 0.02)) * (weekday("Asia/Shanghai") >= 1 && weekday("Asia/Shanghai") < 6 && hour("Asia/Shanghai") >= 9 && hour("Asia/Shanghai") < 12 ? 2 : 1) * (weekday("Asia/Shanghai") >= 1 && weekday("Asia/Shanghai") < 6 && hour("Asia/Shanghai") >= 14 && hour("Asia/Shanghai") < 18 ? 2 : 1)'
    )

    // 2026-06-19 is Friday in Asia/Shanghai, 10:00 CST = 02:00 UTC -> active 2x
    const fridayMorning = getTimePricingInfo(
      model,
      new Date('2026-06-19T02:00:00Z')
    )
    expect(fridayMorning.hasActiveRule).toBe(true)
    expect(fridayMorning.activeMultiplier).toBe(2)

    // 2026-06-20 is Saturday in Asia/Shanghai, 10:00 CST = 02:00 UTC -> inactive 1x
    const saturdayMorning = getTimePricingInfo(
      model,
      new Date('2026-06-20T02:00:00Z')
    )
    expect(saturdayMorning.hasActiveRule).toBe(false)
    expect(saturdayMorning.activeMultiplier).toBe(1)

    const identityT = (key: string) => key
    expect(formatTimeRuleSummary(fridayMorning.rules[0], identityT)).toBe(
      'Monday–Friday · 09:00–12:00 (Asia/Shanghai)'
    )
    expect(formatTimeRuleSummary(fridayMorning.rules[1], identityT)).toBe(
      'Monday–Friday · 14:00–18:00 (Asia/Shanghai)'
    )
  })

  test.each([
    [
      'single-day weekday range collapses to one day',
      '(weekday("Asia/Shanghai") >= 1 && weekday("Asia/Shanghai") < 2 ? 2 : 1)',
      'Monday (Asia/Shanghai)',
    ],
    [
      'wrap-around weekday range crossing Sunday',
      '(weekday("Asia/Shanghai") >= 5 || weekday("Asia/Shanghai") < 1 ? 2 : 1)',
      'Friday–Sunday (Asia/Shanghai)',
    ],
    [
      'wrap-around weekday range ending at domain min (0)',
      '(weekday("Asia/Shanghai") >= 5 || weekday("Asia/Shanghai") < 0 ? 2 : 1)',
      'Friday–Saturday (Asia/Shanghai)',
    ],
    [
      'single-day wrap-around weekday range for Saturday only',
      '(weekday("Asia/Shanghai") >= 6 || weekday("Asia/Shanghai") < 0 ? 2 : 1)',
      'Saturday (Asia/Shanghai)',
    ],
    [
      'month half-open range converts to inclusive bounds',
      '(month("UTC") >= 1 && month("UTC") < 4 ? 1.5 : 1)',
      'Calendar month 1–3 (UTC)',
    ],
    [
      'month single-value range collapses to one month',
      '(month("UTC") >= 1 && month("UTC") < 2 ? 1.5 : 1)',
      'Calendar month 1 (UTC)',
    ],
    [
      'month wrap-around range ending at domain min (1) resolves to December',
      '(month("UTC") >= 11 || month("UTC") < 1 ? 1.5 : 1)',
      'Calendar month 11–12 (UTC)',
    ],
    [
      'day half-open range converts to inclusive bounds',
      '(day("UTC") >= 1 && day("UTC") < 16 ? 1.5 : 1)',
      'Day 1–15 (UTC)',
    ],
    [
      'minute half-open range converts to inclusive bounds',
      '(minute("UTC") >= 0 && minute("UTC") < 30 ? 1.5 : 1)',
      'Minute 0–29 (UTC)',
    ],
    [
      'empty weekday range (start == end) falls back to explicit comparison',
      '(weekday("UTC") >= 1 && weekday("UTC") < 1 ? 2 : 1)',
      'Weekday ≥ 1 && < 1 (UTC)',
    ],
    [
      'empty hour range (start == end) falls back to explicit comparison',
      '(hour("UTC") >= 9 && hour("UTC") < 9 ? 2 : 1)',
      'Hour ≥ 9 && < 9 (UTC)',
    ],
    [
      'single-sided weekday >= condition keeps operator form',
      '(weekday("UTC") >= 1 ? 2 : 1)',
      'Weekday ≥ 1 (UTC)',
    ],
    [
      'single-sided weekday < condition keeps operator form',
      '(weekday("UTC") < 6 ? 2 : 1)',
      'Weekday < 6 (UTC)',
    ],
    [
      'mixed timezones in one rule keep per-condition timezone suffixes',
      '(weekday("Asia/Shanghai") >= 1 && weekday("Asia/Shanghai") < 6 && hour("UTC") >= 9 && hour("UTC") < 12 ? 2 : 1)',
      'Monday–Friday (Asia/Shanghai) · 09:00–12:00 (UTC)',
    ],
  ])('formats %s', (_label, ruleExpr, expected) => {
    const model = dynamicModel(`(tier("base", p * 1 + c * 2)) * ${ruleExpr}`)
    const info = getTimePricingInfo(model, new Date('2026-06-15T10:00:00Z'))
    const identityT = (key: string) => key

    expect(info.rules).toHaveLength(1)
    expect(formatTimeRuleSummary(info.rules[0], identityT)).toBe(expected)
  })
})
