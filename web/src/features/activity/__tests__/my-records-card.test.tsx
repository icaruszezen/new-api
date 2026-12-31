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

import * as activityApi from '../api'
import { MyRecordsCard } from '../components/my-records-card'

vi.mock('../api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api')>()
  return {
    ...actual,
    getSelfActivityRecords: vi.fn(),
  }
})

function renderCard() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <MyRecordsCard />
    </QueryClientProvider>
  )
}

describe('MyRecordsCard segmented filter', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  test('toggles aria-pressed between Winners only and All and refetches with only_winners=false', async () => {
    const mockGet = vi.mocked(activityApi.getSelfActivityRecords)
    mockGet.mockResolvedValue({ page: 1, page_size: 10, total: 0, items: [] })

    renderCard()

    const winnersBtn = screen.getByRole('button', { name: 'Winners only' })
    const allBtn = screen.getByRole('button', { name: 'All' })

    expect(winnersBtn).toHaveAttribute('aria-pressed', 'true')
    expect(allBtn).toHaveAttribute('aria-pressed', 'false')

    await waitFor(() => {
      expect(mockGet).toHaveBeenCalledWith({
        p: 1,
        page_size: 10,
        only_winners: true,
      })
    })

    fireEvent.click(allBtn)

    expect(winnersBtn).toHaveAttribute('aria-pressed', 'false')
    expect(allBtn).toHaveAttribute('aria-pressed', 'true')

    await waitFor(() => {
      expect(mockGet).toHaveBeenCalledWith({
        p: 1,
        page_size: 10,
        only_winners: false,
      })
    })
  })

  test('displays Guaranteed badge and Auto Issued status for fallback prize records', async () => {
    const mockGet = vi.mocked(activityApi.getSelfActivityRecords)
    mockGet.mockResolvedValue({
      page: 1,
      page_size: 10,
      total: 1,
      items: [
        {
          id: 99,
          round_id: 1,
          user_id: 7,
          prize_id: 11,
          original_prize_id: 0,
          prize_name: 'Sunshine Bonus',
          prize_type: 'thanks',
          prize_quota: 50000,
          prize_image_id: 0,
          is_fallback: true,
          redeem_code: null,
          claim_status: 3,
          claimed_by: 0,
          claimed_time: 1735555200,
          claim_remark: '',
          revoked_by: 0,
          revoked_time: 0,
          revoke_remark: '',
          chance_source: 'daily_free',
          created_time: 1735555200,
        },
      ],
    })

    renderCard()

    expect(await screen.findByText('Sunshine Bonus')).toBeInTheDocument()
    expect(screen.getByText('Guaranteed')).toBeInTheDocument()
    expect(screen.getByText('Auto Issued')).toBeInTheDocument()
  })
})
