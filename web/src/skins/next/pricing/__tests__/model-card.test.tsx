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
import userEvent from '@testing-library/user-event'
import { describe, expect, test, vi } from 'vitest'

import type { PricingModel } from '@/features/pricing/types'

import { ModelCard } from '../components/model-card'

const copyMock = vi.fn().mockResolvedValue(true)

vi.mock('@/hooks/use-copy-to-clipboard', () => ({
  useCopyToClipboard: () => ({
    copiedText: null,
    copyToClipboard: copyMock,
  }),
}))

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: (iconName?: string | null) =>
    iconName ? <span data-testid={`model-icon-${iconName}`} /> : null,
}))

function makeModel(overrides?: Partial<PricingModel>): PricingModel {
  return {
    id: 1,
    model_name: 'gpt-6-astra',
    icon: 'OpenAI',
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 5,
    cache_ratio: 0.1,
    enable_groups: ['default', 'promo'],
    group_ratio: { default: 1, promo: 0.038 },
    ...overrides,
  }
}

describe('next model square card', () => {
  test('renders three pricing tiles, opens group dialog on card click, and copies without opening dialog', async () => {
    copyMock.mockClear()
    const user = userEvent.setup()
    const onSelect = vi.fn()
    const model = makeModel()

    render(
      <ModelCard
        model={model}
        tokenUnit='M'
        showRechargePrice={false}
        priceRate={1}
        usdExchangeRate={1}
        onSelect={onSelect}
      />
    )

    expect(screen.getByText('gpt-6-astra')).toBeInTheDocument()
    expect(screen.getByText('0.038x')).toBeInTheDocument()
    expect(screen.getByText('Input')).toBeInTheDocument()
    expect(screen.getByText('Output')).toBeInTheDocument()
    expect(screen.getByText('Cached input')).toBeInTheDocument()
    expect(screen.getByTestId('model-icon-OpenAI')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Copy gpt-6-astra' }))
    expect(copyMock).toHaveBeenCalledWith('gpt-6-astra')
    expect(onSelect).not.toHaveBeenCalled()

    await user.click(
      screen.getByRole('button', { name: 'View gpt-6-astra group pricing' })
    )
    expect(onSelect).toHaveBeenCalledWith(model)
  })

  test('renders a single per-request tile for fixed-price models', () => {
    render(
      <ModelCard
        model={makeModel({ quota_type: 1, model_price: 0.5 })}
        tokenUnit='M'
        showRechargePrice={false}
        priceRate={1}
        usdExchangeRate={1}
        onSelect={vi.fn()}
      />
    )

    expect(screen.getByText('Per Request')).toBeInTheDocument()
    expect(screen.getByText('/ request')).toBeInTheDocument()
    expect(screen.queryByText('Cached input')).toBeNull()
  })

  test('places peak/off-peak and tiered badges together in the footer so the model name stays unobstructed', () => {
    render(
      <ModelCard
        model={makeModel({
          model_name: 'claude-opus-4-6',
          billing_mode: 'tiered_expr',
          billing_expr:
            '(len <= 200000 ? tier("standard", p * 3 + c * 15) : tier("long", p * 6 + c * 30)) * (hour("Asia/Shanghai") >= 21 || hour("Asia/Shanghai") < 6 ? 0.5 : 1)',
        })}
        tokenUnit='M'
        showRechargePrice={false}
        priceRate={1}
        usdExchangeRate={1}
        now={new Date('2026-06-15T15:00:00Z')}
        onSelect={vi.fn()}
      />
    )

    const header = document.querySelector('[data-slot="model-card-header"]')
    const footer = document.querySelector('[data-slot="model-card-footer"]')
    const peakBadge = screen.getByText('Peak/Off-peak')
    const tieredBadge = screen.getByText('Tiered')

    expect(header).toBeTruthy()
    expect(footer).toBeTruthy()
    expect(header).not.toContainElement(peakBadge)
    expect(header).not.toContainElement(tieredBadge)
    expect(footer).toContainElement(peakBadge)
    expect(footer).toContainElement(tieredBadge)
  })
})
