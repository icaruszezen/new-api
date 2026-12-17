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

import { FILTER_ALL } from '@/features/pricing/constants'

import { VendorTabs, type VendorTabItem } from '../components/vendor-tabs'
import { OTHER_VENDOR_GROUP_ID } from '../lib/group-by-vendor'

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: (iconName?: string | null) =>
    iconName ? <span data-testid={`tab-icon-${iconName}`} /> : null,
}))

const tabs: VendorTabItem[] = [
  { id: 'OpenAI', name: 'OpenAI', icon: 'OpenAI', count: 18 },
  { id: 'Anthropic', name: 'Anthropic', icon: 'Claude', count: 8 },
  { id: OTHER_VENDOR_GROUP_ID, name: '', count: 2 },
]

describe('next model square vendor tabs', () => {
  test('renders All Models and vendor tabs with counts and notifies on selection', async () => {
    const user = userEvent.setup()
    const onSelectVendor = vi.fn()

    render(
      <VendorTabs
        tabs={tabs}
        totalCount={28}
        selectedVendor={FILTER_ALL}
        onSelectVendor={onSelectVendor}
      />
    )

    const allTab = screen.getByRole('tab', { name: /All Models/ })
    const openaiTab = screen.getByRole('tab', { name: /OpenAI/ })
    const otherTab = screen.getByRole('tab', { name: /Other/ })

    expect(allTab).toHaveAttribute('aria-selected', 'true')
    expect(allTab).toHaveTextContent('28')
    expect(openaiTab).toHaveAttribute('aria-selected', 'false')
    expect(openaiTab).toHaveTextContent('18')
    expect(otherTab).toHaveTextContent('2')
    expect(screen.getByTestId('tab-icon-OpenAI')).toBeInTheDocument()

    await user.click(openaiTab)
    expect(onSelectVendor).toHaveBeenCalledWith('OpenAI')

    await user.click(otherTab)
    expect(onSelectVendor).toHaveBeenCalledWith(OTHER_VENDOR_GROUP_ID)
  })
})
