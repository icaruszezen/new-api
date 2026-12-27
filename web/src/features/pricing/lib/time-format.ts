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
  TIME_FUNC_RANGES,
  type TimeCondition,
  type TimeFunc,
} from './billing-expr'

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

const TIME_OP_LABELS: Record<string, string> = {
  [MATCH_EQ]: '=',
  [MATCH_GTE]: '≥',
  [MATCH_LT]: '<',
}

export type FormatTimeConditionOptions = {
  includeTimezone?: boolean
}

export function formatTimeConditionLabel(
  condition: TimeCondition,
  t: (key: string) => string,
  options?: FormatTimeConditionOptions
): string {
  const includeTimezone = options?.includeTimezone ?? true
  const tz = condition.timezone || 'UTC'
  const tzSuffix = includeTimezone ? ` (${tz})` : ''
  const fnLabel = t(
    TIME_FUNC_LABEL_KEYS[condition.timeFunc] || condition.timeFunc
  )

  if (condition.mode === MATCH_RANGE) {
    const startText = condition.rangeStart.trim()
    const endText = condition.rangeEnd.trim()
    const start = Number(startText)
    const end = Number(endText)
    const [min, max] = TIME_FUNC_RANGES[condition.timeFunc]
    const validBounds =
      startText !== '' &&
      endText !== '' &&
      Number.isInteger(start) &&
      Number.isInteger(end) &&
      start >= min &&
      start <= max &&
      end >= min &&
      end <= max

    if (!validBounds || start === end) {
      return `${fnLabel} ≥ ${condition.rangeStart} && < ${condition.rangeEnd}${tzSuffix}`
    }

    if (condition.timeFunc === 'hour') {
      const startHour = String(start).padStart(2, '0')
      const endHour = String(end).padStart(2, '0')
      return `${startHour}:00–${endHour}:00${tzSuffix}`
    }

    // Half-open [start, end) on a cyclic integer domain [min, max] matches
    // through inclusiveEnd = (end === min ? max : end - 1).
    const inclusiveEnd = end === min ? max : end - 1

    if (condition.timeFunc === 'weekday') {
      const startKey = WEEKDAY_LABEL_KEYS[start]
      const endKey = WEEKDAY_LABEL_KEYS[inclusiveEnd]
      const startLabel = startKey ? t(startKey) : String(start)
      const endLabel = endKey ? t(endKey) : String(inclusiveEnd)
      if (start === inclusiveEnd) {
        return `${startLabel}${tzSuffix}`
      }
      return `${startLabel}–${endLabel}${tzSuffix}`
    }

    if (start === inclusiveEnd) {
      return `${fnLabel} ${start}${tzSuffix}`
    }
    return `${fnLabel} ${start}–${inclusiveEnd}${tzSuffix}`
  }

  if (condition.timeFunc === 'weekday' && condition.mode === MATCH_EQ) {
    const valueText = condition.value.trim()
    const dayIndex = valueText === '' ? Number.NaN : Number(valueText)
    const dayKey = WEEKDAY_LABEL_KEYS[dayIndex]
    const dayLabel = dayKey ? t(dayKey) : condition.value
    return `${dayLabel}${tzSuffix}`
  }

  return `${fnLabel} ${TIME_OP_LABELS[condition.mode] || '='} ${condition.value}${tzSuffix}`
}

export function formatTimeConditionsSummary(
  conditions: TimeCondition[],
  t: (key: string) => string,
  separator = ' · '
): string {
  if (conditions.length === 0) return ''

  const sharedTimezone = conditions[0].timezone || 'UTC'
  const allShareTimezone = conditions.every(
    (condition) => (condition.timezone || 'UTC') === sharedTimezone
  )

  if (allShareTimezone) {
    const body = conditions
      .map((condition) =>
        formatTimeConditionLabel(condition, t, { includeTimezone: false })
      )
      .join(separator)
    return `${body} (${sharedTimezone})`
  }

  return conditions
    .map((condition) =>
      formatTimeConditionLabel(condition, t, { includeTimezone: true })
    )
    .join(separator)
}
