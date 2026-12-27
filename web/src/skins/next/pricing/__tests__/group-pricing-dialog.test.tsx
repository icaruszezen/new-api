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
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { describe, expect, test, vi } from 'vitest'

import type { PricingModel } from '@/features/pricing/types'

import { GroupPricingDialog } from '../components/group-pricing-dialog'

vi.mock('@tanstack/react-router', () => ({
  Link: (props: { to: string; children: ReactNode; className?: string }) => (
    <a href={props.to} className={props.className}>
      {props.children}
    </a>
  ),
}))

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: (iconName?: string | null) =>
    iconName ? <span data-testid={`dialog-icon-${iconName}`} /> : null,
}))

const usableGroup = {
  default: { desc: 'Default', ratio: 1 },
  vip: { desc: 'VIP', ratio: 0.8 },
  promo: { desc: 'Promo', ratio: 0.038 },
}

const MULTI_TIER_TIME_EXPR =
  '(len <= 200000 ? tier("standard", p * 3 + c * 15 + cr * 0.3) : tier("long_context", p * 6 + c * 22.5 + cr * 0.6)) * (hour("Asia/Shanghai") >= 21 || hour("Asia/Shanghai") < 6 ? 0.5 : 1)'

function makeModel(overrides?: Partial<PricingModel>): PricingModel {
  return {
    id: 1,
    model_name: 'codex-auto-review',
    icon: 'OpenAI',
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 5,
    cache_ratio: 0.05,
    enable_groups: ['default', 'vip', 'promo'],
    group_ratio: { default: 1, vip: 0.8, promo: 0.038 },
    ...overrides,
  }
}

describe('next model square group pricing dialog', () => {
  test('sorts groups by lowest multiplier, highlights the cheapest row, and links to details', () => {
    render(
      <GroupPricingDialog
        model={makeModel()}
        usableGroup={usableGroup}
        groupRatio={{ default: 1, vip: 0.8, promo: 0.038 }}
        tokenUnit='M'
        showRechargePrice={false}
        priceRate={1}
        usdExchangeRate={1}
        onClose={vi.fn()}
      />
    )

    expect(screen.getByText('codex-auto-review')).toBeInTheDocument()
    expect(screen.getByText('from 0.038x')).toBeInTheDocument()
    expect(screen.getByText('3 available groups')).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'View model details' })
    ).toHaveAttribute('href', '/pricing/$modelId')

    const rows = screen.getAllByRole('row').slice(1)
    expect(
      rows.map((row) => within(row).getByRole('rowheader').textContent)
    ).toEqual(['promo', 'vip', 'default'])
    expect(rows[0]).toHaveAttribute('data-highlighted', 'true')
    expect(rows[1]).toHaveAttribute('data-highlighted', 'false')

    const dialog = document.querySelector('[data-slot="dialog-content"]')
    expect(dialog).toHaveClass('flex', 'flex-col', 'overflow-hidden')
  })

  test('highlights the selected group row when a group filter is active', () => {
    render(
      <GroupPricingDialog
        model={makeModel()}
        usableGroup={usableGroup}
        groupRatio={{ default: 1, vip: 0.8, promo: 0.038 }}
        tokenUnit='M'
        showRechargePrice={false}
        priceRate={1}
        usdExchangeRate={1}
        selectedGroup='vip'
        onClose={vi.fn()}
      />
    )

    const rows = screen.getAllByRole('row').slice(1)
    expect(rows[0]).toHaveAttribute('data-highlighted', 'false')
    expect(rows[1]).toHaveAttribute('data-highlighted', 'true')
  })

  test('shows active peak/off-peak time rules and expandable multi-tier prices', async () => {
    const user = userEvent.setup()
    render(
      <GroupPricingDialog
        model={makeModel({
          billing_mode: 'tiered_expr',
          billing_expr: MULTI_TIER_TIME_EXPR,
        })}
        usableGroup={usableGroup}
        groupRatio={{ default: 1, vip: 0.8, promo: 0.038 }}
        tokenUnit='M'
        showRechargePrice={false}
        priceRate={1}
        usdExchangeRate={1}
        now={new Date('2026-06-15T15:00:00Z')}
        onClose={vi.fn()}
      />
    )

    expect(screen.getByText('Peak/Off-peak pricing')).toBeInTheDocument()
    expect(screen.getByText('21:00–06:00 (Asia/Shanghai)')).toBeInTheDocument()
    expect(screen.getByText('Active now')).toBeInTheDocument()
    expect(screen.getByText('Current multiplier 0.5x')).toBeInTheDocument()

    expect(screen.queryByText('standard')).toBeNull()
    const trigger = screen.getByRole('button', {
      name: 'Expand promo tier prices',
    })
    await user.click(trigger)
    expect(trigger).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByText('standard')).toBeVisible()
    expect(screen.getByText('long_context')).toBeVisible()
  })

  test('renders weekday half-open ranges without including the excluded end day', () => {
    const weekdayPeakExpr =
      '(tier("base", p * 1 + c * 4 + cr * 0.02)) * (weekday("Asia/Shanghai") >= 1 && weekday("Asia/Shanghai") < 6 && hour("Asia/Shanghai") >= 9 && hour("Asia/Shanghai") < 12 ? 2 : 1) * (weekday("Asia/Shanghai") >= 1 && weekday("Asia/Shanghai") < 6 && hour("Asia/Shanghai") >= 14 && hour("Asia/Shanghai") < 18 ? 2 : 1)'

    render(
      <GroupPricingDialog
        model={makeModel({
          model_name: 'deepseek-v4.1-flash',
          billing_mode: 'tiered_expr',
          billing_expr: weekdayPeakExpr,
        })}
        usableGroup={usableGroup}
        groupRatio={{ default: 1, vip: 0.8, promo: 0.038 }}
        tokenUnit='M'
        showRechargePrice={false}
        priceRate={1}
        usdExchangeRate={1}
        now={new Date('2026-06-20T02:00:00Z')}
        onClose={vi.fn()}
      />
    )

    expect(
      screen.getByText('Monday–Friday · 09:00–12:00 (Asia/Shanghai)')
    ).toBeInTheDocument()
    expect(
      screen.getByText('Monday–Friday · 14:00–18:00 (Asia/Shanghai)')
    ).toBeInTheDocument()
    expect(screen.queryByText(/Saturday/)).toBeNull()
    expect(screen.queryByText(/1–6/)).toBeNull()
  })
})
