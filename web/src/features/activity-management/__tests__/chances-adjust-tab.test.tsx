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

import { ChancesAdjustTab } from '../components/chances-adjust-tab'

vi.mock('@/features/activity/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/features/activity/api')>()
  return {
    ...actual,
    adjustAdminActivityUserDraws: vi.fn(),
    getAdminActivityChanceLogs: vi.fn(),
  }
})

function renderTab() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <ChancesAdjustTab currentRoundId={1} />
    </QueryClientProvider>
  )
}

describe('ChancesAdjustTab numeric username safety', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(activityApi.getAdminActivityChanceLogs).mockResolvedValue({
      page: 1,
      page_size: 15,
      total: 0,
      items: [],
    })
  })

  test('submits pure-numeric username as username instead of user_id in default username mode', async () => {
    const mockAdjust = vi.mocked(activityApi.adjustAdminActivityUserDraws)
    mockAdjust.mockResolvedValue({ bonus_draws: 3, round_id: 1, user_id: 99 })

    renderTab()

    fireEvent.change(screen.getByLabelText('Username'), {
      target: { value: '123456' },
    })
    fireEvent.change(screen.getByLabelText('Delta (+add / -deduct)'), {
      target: { value: '2' },
    })
    fireEvent.change(screen.getByLabelText('Remark'), {
      target: { value: 'numeric username test' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Apply Adjustment' }))

    await waitFor(() => {
      expect(mockAdjust).toHaveBeenCalledWith(
        {
          username: '123456',
          delta: 2,
          remark: 'numeric username test',
        },
        expect.anything()
      )
    })
  })
})
