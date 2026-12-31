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
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, test, vi } from 'vitest'

import * as activityApi from '@/features/activity/api'
import type { ActivityConfig, ActivityPrize } from '@/features/activity/types'

import { PrizePoolTab } from '../components/prize-pool-tab'

vi.mock('@/features/activity/api', async (importOriginal) => {
  const actual =
    await importOriginal<typeof import('@/features/activity/api')>()
  return {
    ...actual,
    updateAdminActivityPrizes: vi.fn(),
  }
})

function buildPrizes(): ActivityPrize[] {
  return [
    {
      id: 10,
      name: 'Keyboard',
      description: '',
      type: 'manual',
      quota: 0,
      probability_bps: 5000,
      probability: 50,
      total_stock: 10,
      remaining_stock: 4,
      unlimited_stock: false,
      image_id: 0,
      color: '#15B597',
      sort_order: 0,
      version: 7,
    },
    {
      id: 11,
      name: 'Thanks',
      description: '',
      type: 'thanks',
      quota: 0,
      probability_bps: 5000,
      probability: 50,
      total_stock: -1,
      remaining_stock: -1,
      unlimited_stock: true,
      image_id: 0,
      color: '#64748B',
      sort_order: 1,
      version: 1,
    },
  ]
}

function renderTab(prizes = buildPrizes(), config?: Partial<ActivityConfig>) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  const fullConfig: ActivityConfig | undefined = config
    ? {
        round_id: 1,
        visible: true,
        menu_title: '',
        title: 'Test Wheel',
        rules_markdown: '',
        start_time: 0,
        end_time: 0,
        daily_free_draws: 1,
        invite_reward_draws: 0,
        invite_require_topup: false,
        invite_max_draws: 0,
        topup_threshold_quota: 0,
        topup_reward_draws: 0,
        topup_max_draws: 0,
        ...config,
      }
    : undefined
  return render(
    <QueryClientProvider client={client}>
      <PrizePoolTab prizes={prizes} config={fullConfig} />
    </QueryClientProvider>
  )
}

describe('PrizePoolTab optimistic version and stock delta behavior', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  test('non-stock edit preserves stock_edited=false and forwards expected_version', async () => {
    const mockSave = vi.mocked(activityApi.updateAdminActivityPrizes)
    mockSave.mockResolvedValue(buildPrizes())

    renderTab()

    const nameInputs = screen.getAllByLabelText('Prize Name')
    fireEvent.change(nameInputs[0], {
      target: { value: 'Mechanical Keyboard' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save Prize Pool' }))

    await waitFor(() => {
      expect(mockSave).toHaveBeenCalledTimes(1)
    })
    const [payload] = mockSave.mock.calls[0]
    expect(payload[0]).toMatchObject({
      id: 10,
      name: 'Mechanical Keyboard',
      expected_version: 7,
      stock_edited: false,
      total_stock: 10,
      remaining_stock: 4,
    })
  })

  test('changing total stock auto-adjusts displayed remaining stock by delta without manual override', async () => {
    const mockSave = vi.mocked(activityApi.updateAdminActivityPrizes)
    mockSave.mockResolvedValue(buildPrizes())

    renderTab()

    const totalInput = screen.getByLabelText('Total Stock') as HTMLInputElement
    const remainingInput = screen.getByLabelText(
      'Remaining Stock'
    ) as HTMLInputElement
    fireEvent.change(totalInput, { target: { value: '15' } })

    expect(remainingInput.value).toBe('9')

    fireEvent.click(screen.getByRole('button', { name: 'Save Prize Pool' }))

    await waitFor(() => {
      expect(mockSave).toHaveBeenCalledTimes(1)
    })
    const [payload] = mockSave.mock.calls[0]
    expect(payload[0]).toMatchObject({
      id: 10,
      expected_version: 7,
      stock_edited: false,
      total_stock: 15,
      remaining_stock: 9,
    })
  })

  test('enabling guaranteed prize sends fallback payload with prizes on save', async () => {
    const mockSave = vi.mocked(activityApi.updateAdminActivityPrizes)
    mockSave.mockResolvedValue(buildPrizes())

    renderTab()

    fireEvent.click(
      screen.getByRole('switch', {
        name: 'Enable Guaranteed Prize (Direct Payout on Miss)',
      })
    )
    fireEvent.change(screen.getByLabelText('Guaranteed Prize Name'), {
      target: { value: 'Sunshine Bonus' },
    })
    fireEvent.change(screen.getByLabelText('Min Guaranteed Quota'), {
      target: { value: '50000' },
    })
    fireEvent.change(screen.getByLabelText('Max Guaranteed Quota'), {
      target: { value: '100000' },
    })
    fireEvent.change(
      screen.getByLabelText('Guaranteed Prize Description (Optional)'),
      {
        target: { value: 'Auto credited every spin' },
      }
    )

    expect(screen.getByText('Guaranteed Active')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Save Prize Pool' }))

    await waitFor(() => {
      expect(mockSave).toHaveBeenCalledTimes(1)
    })
    const [, fallbackPayload] = mockSave.mock.calls[0]
    expect(fallbackPayload).toEqual({
      enabled: true,
      name: 'Sunshine Bonus',
      description: 'Auto credited every spin',
      min_quota: 50000,
      max_quota: 100000,
    })
  })

  test('enabling guaranteed prize without a thanks sector disables saving', () => {
    const unlimitedOnly: ActivityPrize[] = [
      {
        id: 20,
        name: 'Unlimited Gift',
        description: '',
        type: 'manual',
        quota: 0,
        probability_bps: 10000,
        probability: 100,
        total_stock: -1,
        remaining_stock: -1,
        unlimited_stock: true,
        image_id: 0,
        color: '#15B597',
        sort_order: 0,
        version: 1,
      },
    ]
    renderTab(unlimitedOnly, {
      fallback_prize_enabled: true,
      fallback_prize_min_quota: 50000,
      fallback_prize_max_quota: 50000,
    })

    expect(
      screen.getByRole('button', { name: 'Save Prize Pool' })
    ).toBeDisabled()
    expect(
      screen.getByText(
        'Guaranteed prize is enabled. Please include at least one "Thanks" sector so non-winning spins can trigger it.'
      )
    ).toBeInTheDocument()
  })

  test('invalid guaranteed quota range disables saving', () => {
    renderTab(buildPrizes(), {
      fallback_prize_enabled: true,
      fallback_prize_min_quota: 100000,
      fallback_prize_max_quota: 50000,
    })

    expect(
      screen.getByRole('button', { name: 'Save Prize Pool' })
    ).toBeDisabled()
    expect(
      screen.getByText(
        'Guaranteed quota must be positive and max quota must be greater than or equal to min quota.'
      )
    ).toBeInTheDocument()
  })
})
