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
import { render, screen } from '@testing-library/react'
import { describe, expect, test } from 'vitest'

import { DynamicPricingBreakdown } from '../dynamic-pricing-breakdown'

const WEEKDAY_PEAK_EXPR =
  '(tier("base", p * 1 + c * 4 + cr * 0.02)) * (weekday("Asia/Shanghai") >= 1 && weekday("Asia/Shanghai") < 6 && hour("Asia/Shanghai") >= 9 && hour("Asia/Shanghai") < 12 ? 2 : 1) * (weekday("Asia/Shanghai") >= 1 && weekday("Asia/Shanghai") < 6 && hour("Asia/Shanghai") >= 14 && hour("Asia/Shanghai") < 18 ? 2 : 1)'

describe('DynamicPricingBreakdown time condition display', () => {
  test('formats weekday and hour ranges cleanly without appending :00 to discrete units or including the exclusive end', () => {
    render(<DynamicPricingBreakdown billingExpr={WEEKDAY_PEAK_EXPR} />)

    expect(
      screen.getByText('Monday–Friday && 09:00–12:00 (Asia/Shanghai)')
    ).toBeInTheDocument()
    expect(
      screen.getByText('Monday–Friday && 14:00–18:00 (Asia/Shanghai)')
    ).toBeInTheDocument()
    expect(screen.queryByText(/1:00~6:00/)).toBeNull()
  })

  test('formats month, day, and minute ranges as inclusive discrete values with Calendar month key', () => {
    const expr =
      '(tier("base", p * 1 + c * 2)) * (month("UTC") >= 1 && month("UTC") < 4 ? 1.5 : 1) * (day("UTC") >= 1 && day("UTC") < 16 ? 1.2 : 1) * (minute("UTC") >= 0 && minute("UTC") < 30 ? 0.9 : 1)'

    render(<DynamicPricingBreakdown billingExpr={expr} />)

    expect(screen.getByText('Calendar month 1–3 (UTC)')).toBeInTheDocument()
    expect(screen.getByText('Day 1–15 (UTC)')).toBeInTheDocument()
    expect(screen.getByText('Minute 0–29 (UTC)')).toBeInTheDocument()
  })

  test('keeps timezone attached to each time condition when mixed with param conditions', () => {
    const expr =
      '(tier("base", p * 1 + c * 2)) * (param("service_tier") == "fast" && weekday("Asia/Shanghai") >= 1 && weekday("Asia/Shanghai") < 6 && hour("Asia/Shanghai") >= 9 && hour("Asia/Shanghai") < 12 ? 2 : 1)'

    render(<DynamicPricingBreakdown billingExpr={expr} />)

    expect(
      screen.getByText(
        'Body param service_tier = fast && Monday–Friday (Asia/Shanghai) && 09:00–12:00 (Asia/Shanghai)'
      )
    ).toBeInTheDocument()
  })

  test('formats traced request_rules from usage logs using inclusive weekday names', () => {
    render(
      <DynamicPricingBreakdown
        billingExpr={WEEKDAY_PEAK_EXPR}
        requestRules={[
          {
            cond: 'weekday("Asia/Shanghai") >= 1 && weekday("Asia/Shanghai") < 6 && hour("Asia/Shanghai") >= 9 && hour("Asia/Shanghai") < 12',
            multiplier: 2,
            matched: true,
          },
        ]}
        compact
      />
    )

    expect(
      screen.getByText('Monday–Friday && 09:00–12:00 (Asia/Shanghai)')
    ).toBeInTheDocument()
    expect(screen.getByText('2x · Matched')).toBeInTheDocument()
  })

  test('wraps long conditional multiplier text at word boundaries rather than mid-word', () => {
    render(<DynamicPricingBreakdown billingExpr={WEEKDAY_PEAK_EXPR} />)

    const label = screen.getByText(
      'Monday–Friday && 09:00–12:00 (Asia/Shanghai)'
    )
    expect(label).toHaveClass('min-w-0', 'wrap-break-word')
    expect(label).not.toHaveClass('break-all')
  })
})
