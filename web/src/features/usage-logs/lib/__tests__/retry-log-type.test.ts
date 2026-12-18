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
  EMPTY_FAILURE_LOG_DISPLAY,
  LOG_TYPE_ENUM,
  LOG_TYPE_FILTERS,
} from '../../constants'
import {
  buildApiParams,
  getLogTypeConfig,
  isDisplayableLogType,
  isRetryEmptyFailureLog,
  isTimingLogType,
} from '../utils'

describe('retry error log type support', () => {
  test('registers Retry Error (type=8) as displayable and timing-capable', () => {
    const config = getLogTypeConfig(LOG_TYPE_ENUM.RETRY)

    expect(config).toEqual({
      value: 8,
      label: 'Retry Error',
      color: 'amber',
    })
    expect(isDisplayableLogType(LOG_TYPE_ENUM.RETRY)).toBe(true)
    expect(isTimingLogType(LOG_TYPE_ENUM.RETRY)).toBe(true)
    expect(
      LOG_TYPE_FILTERS.some(
        (item) => item.value === String(LOG_TYPE_ENUM.RETRY)
      )
    ).toBe(true)
  })

  test('buildApiParams preserves type=8 for admin view and strips it for non-admin view', () => {
    const adminParams = buildApiParams({
      page: 1,
      pageSize: 20,
      searchParams: { type: [String(LOG_TYPE_ENUM.RETRY)] },
      isAdmin: true,
    })
    expect(adminParams.type).toBe(LOG_TYPE_ENUM.RETRY)

    const userParams = buildApiParams({
      page: 1,
      pageSize: 20,
      searchParams: { type: [String(LOG_TYPE_ENUM.RETRY)] },
      isAdmin: false,
    })
    expect(userParams.type).toBeUndefined()
  })

  test('buildApiParams still preserves standard type=5 error filter for non-admin view', () => {
    const userParams = buildApiParams({
      page: 1,
      pageSize: 20,
      searchParams: { type: [String(LOG_TYPE_ENUM.ERROR)] },
      isAdmin: false,
    })
    expect(userParams.type).toBe(LOG_TYPE_ENUM.ERROR)
  })

  test('getLogTypeConfig maps type=5 and type=2 empty_failure to No-output failure while preserving Retry Error on type=8', () => {
    expect(
      getLogTypeConfig(LOG_TYPE_ENUM.ERROR, { empty_failure: true })
    ).toEqual(EMPTY_FAILURE_LOG_DISPLAY)
    expect(
      getLogTypeConfig(LOG_TYPE_ENUM.CONSUME, { empty_failure: true })
    ).toEqual(EMPTY_FAILURE_LOG_DISPLAY)
    expect(
      getLogTypeConfig(LOG_TYPE_ENUM.RETRY, { empty_failure: true })
    ).toEqual({
      value: 8,
      label: 'Retry Error',
      color: 'amber',
    })
    expect(
      getLogTypeConfig(LOG_TYPE_ENUM.REFUND, { empty_failure: true })
    ).toEqual({
      value: 6,
      label: 'Refund',
      color: 'blue',
    })
    expect(
      isRetryEmptyFailureLog(LOG_TYPE_ENUM.RETRY, { empty_failure: true })
    ).toBe(true)
    expect(
      isRetryEmptyFailureLog(LOG_TYPE_ENUM.ERROR, { empty_failure: true })
    ).toBe(false)
    expect(isRetryEmptyFailureLog(LOG_TYPE_ENUM.RETRY, {})).toBe(false)
  })
})
