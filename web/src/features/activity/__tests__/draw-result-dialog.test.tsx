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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { describe, expect, test, vi } from 'vitest'

import { DrawResultDialog } from '../components/draw-result-dialog'
import type { ActivityDrawResult } from '../types'

function buildResult(
  overrides: Partial<ActivityDrawResult['record']>
): ActivityDrawResult {
  return {
    degraded: false,
    prize: {
      id: 2,
      name: overrides.prize_name ?? 'Thanks',
      description: 'Auto-credited reward',
      type: overrides.prize_type ?? 'thanks',
      quota: overrides.prize_quota ?? 0,
      probability_bps: 10000,
      probability: 100,
      total_stock: -1,
      remaining_stock: -1,
      unlimited_stock: true,
      image_id: 0,
      color: '#F3DFC8',
      sort_order: 0,
    },
    record: {
      id: 1,
      round_id: 1,
      user_id: 1,
      prize_id: 2,
      original_prize_id: 0,
      prize_name: 'Thanks',
      prize_type: 'thanks',
      prize_quota: 0,
      prize_image_id: 0,
      is_fallback: false,
      redeem_code: null,
      claim_status: 0,
      claimed_by: 0,
      claimed_time: 0,
      claim_remark: '',
      revoked_by: 0,
      revoked_time: 0,
      revoke_remark: '',
      chance_source: 'daily_free',
      created_time: 1735555200,
      ...overrides,
    },
    draw_summary: {
      round_id: 1,
      daily_free_total: 1,
      daily_free_used: 1,
      daily_free_remaining: 0,
      bonus_draws: 0,
      total_available_draws: 0,
      invite_draws_awarded: 0,
      topup_cumulative_quota: 0,
      topup_draws_awarded: 0,
      next_topup_remaining_quota: 0,
      total_draws_used: 1,
    },
  }
}

function renderDialog(result: ActivityDrawResult) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <DrawResultDialog open result={result} onOpenChange={vi.fn()} />
    </QueryClientProvider>
  )
}

describe('DrawResultDialog festive and consolation prize rendering', () => {
  test('renders festive celebratory header, confetti, badge, and credited banner when is_fallback is true', () => {
    renderDialog(
      buildResult({
        prize_name: 'Sunshine Bonus',
        prize_type: 'thanks',
        prize_quota: 50000,
        is_fallback: true,
        claim_status: 3,
      })
    )

    expect(screen.getByText('Guaranteed Prize Awarded!')).toBeInTheDocument()
    expect(screen.getByText('Sunshine Bonus')).toBeInTheDocument()
    expect(screen.getByText('Guaranteed')).toBeInTheDocument()
    expect(
      screen.getByText(/Automatically credited to your account:/)
    ).toBeInTheDocument()
    expect(
      document.querySelector('[data-slot="draw-result-header-festive"]')
    ).toBeInTheDocument()
    expect(
      document.querySelector('[data-slot="draw-result-confetti"]')
    ).toBeInTheDocument()
  })

  test('renders gilded redeem code voucher for manual gift winners', () => {
    renderDialog(
      buildResult({
        prize_name: 'Mechanical Keyboard',
        prize_type: 'manual',
        prize_quota: 0,
        redeem_code: 'ACT-8888-9999',
        claim_status: 1,
      })
    )

    expect(
      screen.getByText('Congratulations! You won a prize')
    ).toBeInTheDocument()
    expect(screen.getByText('Mechanical Keyboard')).toBeInTheDocument()
    expect(screen.getByText('ACT-8888-9999')).toBeInTheDocument()
    expect(
      document.querySelector('[data-slot="draw-result-confetti"]')
    ).toBeInTheDocument()
  })

  test('renders calm header without confetti or credited banner when plain thanks is drawn', () => {
    renderDialog(
      buildResult({
        prize_name: 'Thanks',
        prize_type: 'thanks',
        prize_quota: 0,
        is_fallback: false,
        claim_status: 0,
      })
    )

    expect(screen.getByText('Thank you for participating')).toBeInTheDocument()
    expect(screen.queryByText('Guaranteed')).not.toBeInTheDocument()
    expect(
      screen.queryByText(/Automatically credited to your account:/)
    ).not.toBeInTheDocument()
    expect(
      document.querySelector('[data-slot="draw-result-header-calm"]')
    ).toBeInTheDocument()
    expect(
      document.querySelector('[data-slot="draw-result-confetti"]')
    ).not.toBeInTheDocument()
  })
})
