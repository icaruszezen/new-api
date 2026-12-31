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
import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, test, vi } from 'vitest'

import { LuckyWheel } from '../components/lucky-wheel'
import type { ActivityPrize } from '../types'

const SAMPLE_PRIZES: ActivityPrize[] = [
  {
    id: 1,
    name: 'Keyboard',
    description: 'Mechanical',
    type: 'manual',
    quota: 0,
    probability_bps: 2000,
    probability: 20,
    total_stock: 5,
    remaining_stock: 3,
    unlimited_stock: false,
    image_id: 0,
    color: '#C81E2B',
    sort_order: 0,
  },
  {
    id: 2,
    name: 'Thanks',
    description: '',
    type: 'thanks',
    quota: 0,
    probability_bps: 8000,
    probability: 80,
    total_stock: -1,
    remaining_stock: -1,
    unlimited_stock: true,
    image_id: 0,
    color: '#FFF5E1',
    sort_order: 1,
  },
]

function renderWheel(ui: React.ReactElement) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>)
}

describe('LuckyWheel', () => {
  test('triggers onSpin when active and clicked', () => {
    const onSpin = vi.fn()
    renderWheel(
      <LuckyWheel
        prizes={SAMPLE_PRIZES}
        rotation={0}
        spinning={false}
        disabled={false}
        onSpin={onSpin}
      />
    )

    const spinBtn = screen.getByRole('button', { name: 'Spin' })
    expect(spinBtn).not.toBeDisabled()
    fireEvent.click(spinBtn)
    expect(onSpin).toHaveBeenCalledTimes(1)
  })

  test('disables spin button and shows custom disabled label when disabled', () => {
    const onSpin = vi.fn()
    renderWheel(
      <LuckyWheel
        prizes={SAMPLE_PRIZES}
        rotation={0}
        spinning={false}
        disabled
        disabledLabel='No Chances'
        onSpin={onSpin}
      />
    )

    const spinBtn = screen.getByRole('button', { name: 'No Chances' })
    expect(spinBtn).toBeDisabled()
    fireEvent.click(spinBtn)
    expect(onSpin).not.toHaveBeenCalled()
  })

  test('disables spin button while spinning and switches marquee bulbs to chase mode', () => {
    const onSpin = vi.fn()
    const { container } = renderWheel(
      <LuckyWheel
        prizes={SAMPLE_PRIZES}
        rotation={1800}
        spinning
        disabled={false}
        onSpin={onSpin}
      />
    )

    const spinBtn = screen.getByRole('button', { name: 'Spinning' })
    expect(spinBtn).toBeDisabled()

    const bulbs = container.querySelectorAll('[data-slot="lucky-wheel-bulb"]')
    expect(bulbs.length).toBe(24)
    expect(bulbs[0]).toHaveClass('activity-bulb-chase')
  })

  test('adapts sector label text color to contrast dark crimson and light champagne sectors', () => {
    renderWheel(
      <LuckyWheel
        prizes={SAMPLE_PRIZES}
        rotation={0}
        spinning={false}
        disabled={false}
        onSpin={vi.fn()}
      />
    )

    expect(screen.getByText('Keyboard')).toHaveAttribute('fill', '#FFFDF7')
    expect(screen.getByText('Thanks')).toHaveAttribute('fill', '#7A161E')
  })

  test('displays guaranteed prize name on thanks sectors when fallback is enabled', () => {
    renderWheel(
      <LuckyWheel
        prizes={SAMPLE_PRIZES}
        rotation={0}
        spinning={false}
        disabled={false}
        fallbackPrizeEnabled
        fallbackPrizeName='Bonus'
        onSpin={vi.fn()}
      />
    )

    expect(screen.getByText('Bonus')).toBeInTheDocument()
    expect(screen.queryByText('Thanks')).not.toBeInTheDocument()
    expect(screen.getByText('Keyboard')).toBeInTheDocument()
  })
})
