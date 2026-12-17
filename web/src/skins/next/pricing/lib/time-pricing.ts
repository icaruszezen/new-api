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
  MATCH_EQ,
  MATCH_GTE,
  MATCH_LT,
  MATCH_RANGE,
  SOURCE_TIME,
  splitBillingExprAndRequestRules,
  tryParseRequestRuleExpr,
  type RequestCondition,
  type TimeCondition,
  type TimeFunc,
} from '@/features/pricing/lib/billing-expr'
import { isDynamicPricingModel } from '@/features/pricing/lib/dynamic-price'
import type { PricingModel } from '@/features/pricing/types'

export type EvaluatedTimeRule = {
  id: string
  conditions: TimeCondition[]
  multiplier: number
  active: boolean
  isPureTime: boolean
}

export type TimePricingInfo = {
  hasTimePricing: boolean
  rules: EvaluatedTimeRule[]
  activeMultiplier: number
  hasActiveRule: boolean
}

const RAW_TIME_FUNC_RE = /\b(?:hour|minute|weekday|month|day)\s*\(/

const WEEKDAY_INDEX: Record<string, number> = {
  Sun: 0,
  Mon: 1,
  Tue: 2,
  Wed: 3,
  Thu: 4,
  Fri: 5,
  Sat: 6,
}

const WEEKDAY_LABEL_KEYS: Record<number, string> = {
  0: 'Sunday',
  1: 'Monday',
  2: 'Tuesday',
  3: 'Wednesday',
  4: 'Thursday',
  5: 'Friday',
  6: 'Saturday',
}

const TIME_FUNC_LABEL_KEYS: Record<TimeFunc, string> = {
  hour: 'Hour',
  minute: 'Minute',
  weekday: 'Weekday',
  month: 'Calendar month',
  day: 'Day',
}

function getTimePartValue(
  timeFunc: TimeFunc,
  timezone: string,
  now: Date
): number | null {
  let formatter: Intl.DateTimeFormat
  try {
    formatter = new Intl.DateTimeFormat('en-US', {
      timeZone: timezone || 'UTC',
      hour: '2-digit',
      minute: '2-digit',
      weekday: 'short',
      month: 'numeric',
      day: 'numeric',
      hourCycle: 'h23',
    })
  } catch {
    formatter = new Intl.DateTimeFormat('en-US', {
      timeZone: 'UTC',
      hour: '2-digit',
      minute: '2-digit',
      weekday: 'short',
      month: 'numeric',
      day: 'numeric',
      hourCycle: 'h23',
    })
  }

  const parts = formatter.formatToParts(now)
  const findPart = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((part) => part.type === type)?.value

  switch (timeFunc) {
    case 'hour': {
      const raw = Number(findPart('hour'))
      if (!Number.isFinite(raw)) return null
      return raw % 24
    }
    case 'minute': {
      const raw = Number(findPart('minute'))
      return Number.isFinite(raw) ? raw : null
    }
    case 'weekday': {
      const raw = findPart('weekday')
      return raw && raw in WEEKDAY_INDEX ? WEEKDAY_INDEX[raw] : null
    }
    case 'month': {
      const raw = Number(findPart('month'))
      return Number.isFinite(raw) ? raw : null
    }
    case 'day': {
      const raw = Number(findPart('day'))
      return Number.isFinite(raw) ? raw : null
    }
  }
}

export function evaluateTimeCondition(
  condition: TimeCondition,
  now: Date = new Date()
): boolean {
  const current = getTimePartValue(condition.timeFunc, condition.timezone, now)
  if (current === null) return false

  if (condition.mode === MATCH_RANGE) {
    const start = Number(condition.rangeStart)
    const end = Number(condition.rangeEnd)
    if (!Number.isFinite(start) || !Number.isFinite(end)) return false
    if (start > end) {
      return current >= start || current < end
    }
    return current >= start && current < end
  }

  const target = Number(condition.value)
  if (!Number.isFinite(target)) return false

  switch (condition.mode) {
    case MATCH_EQ:
      return current === target
    case MATCH_GTE:
      return current >= target
    case MATCH_LT:
      return current < target
    default:
      return false
  }
}

function isTimeCondition(cond: RequestCondition): cond is TimeCondition {
  return cond.source === SOURCE_TIME
}

export function getTimePricingInfo(
  model: PricingModel,
  now: Date = new Date()
): TimePricingInfo {
  const empty: TimePricingInfo = {
    hasTimePricing: false,
    rules: [],
    activeMultiplier: 1,
    hasActiveRule: false,
  }

  if (!isDynamicPricingModel(model) || !model.billing_expr) {
    return empty
  }

  const { requestRuleExpr } = splitBillingExprAndRequestRules(
    model.billing_expr
  )
  const parsedGroups = requestRuleExpr
    ? tryParseRequestRuleExpr(requestRuleExpr)
    : null

  if (!parsedGroups || parsedGroups.length === 0) {
    return {
      ...empty,
      hasTimePricing: RAW_TIME_FUNC_RE.test(model.billing_expr),
    }
  }

  const rules: EvaluatedTimeRule[] = []
  let activeMultiplier = 1
  let hasActiveRule = false

  parsedGroups.forEach((group, index) => {
    const timeConditions = group.conditions.filter(isTimeCondition)
    if (timeConditions.length === 0) return

    const multiplier = Number(group.multiplier)
    if (!Number.isFinite(multiplier) || multiplier <= 0) return

    const isPureTime = timeConditions.length === group.conditions.length
    const active =
      isPureTime &&
      timeConditions.every((condition) => evaluateTimeCondition(condition, now))

    if (active) {
      activeMultiplier *= multiplier
      hasActiveRule = true
    }

    rules.push({
      id: `${index}-${group.multiplier}`,
      conditions: timeConditions,
      multiplier,
      active,
      isPureTime,
    })
  })

  return {
    hasTimePricing: rules.length > 0,
    rules,
    activeMultiplier,
    hasActiveRule,
  }
}

function padTwo(value: string): string {
  const numeric = Number(value)
  if (!Number.isFinite(numeric)) return value
  return String(Math.trunc(numeric)).padStart(2, '0')
}

export function formatTimeConditionLabel(
  condition: TimeCondition,
  t: (key: string) => string
): string {
  const tz = condition.timezone || 'UTC'

  if (condition.timeFunc === 'hour' && condition.mode === MATCH_RANGE) {
    return `${padTwo(condition.rangeStart)}:00–${padTwo(condition.rangeEnd)}:00 (${tz})`
  }

  if (condition.timeFunc === 'weekday' && condition.mode === MATCH_EQ) {
    const dayIndex = Number(condition.value)
    const dayKey = WEEKDAY_LABEL_KEYS[dayIndex]
    const dayLabel = dayKey ? t(dayKey) : condition.value
    return `${dayLabel} (${tz})`
  }

  const fnLabel = t(
    TIME_FUNC_LABEL_KEYS[condition.timeFunc] || condition.timeFunc
  )
  if (condition.mode === MATCH_RANGE) {
    return `${fnLabel} ${condition.rangeStart}–${condition.rangeEnd} (${tz})`
  }

  const opMap: Record<string, string> = {
    [MATCH_EQ]: '=',
    [MATCH_GTE]: '≥',
    [MATCH_LT]: '<',
  }
  return `${fnLabel} ${opMap[condition.mode] || '='} ${condition.value} (${tz})`
}

export function formatTimeRuleSummary(
  rule: EvaluatedTimeRule,
  t: (key: string) => string
): string {
  return rule.conditions
    .map((condition) => formatTimeConditionLabel(condition, t))
    .join(' · ')
}
