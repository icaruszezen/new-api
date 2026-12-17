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

import {
  ENDPOINT_TYPES,
  FILTER_ALL,
  QUOTA_TYPES,
} from '@/features/pricing/constants'

import {
  SearchFilterBar,
  type SearchFilterBarProps,
} from '../components/search-filter-bar'

vi.mock('@/features/pricing/components/pricing-sidebar', () => ({
  PricingSidebar: (props: { hideVendor?: boolean }) => (
    <div
      data-testid='pricing-sidebar'
      data-hide-vendor={String(Boolean(props.hideVendor))}
    />
  ),
}))

function renderBar(overrides?: Partial<SearchFilterBarProps>) {
  const props: SearchFilterBarProps = {
    searchInput: '',
    onSearchChange: vi.fn(),
    onSearchClear: vi.fn(),
    totalCount: 68,
    quotaTypeFilter: QUOTA_TYPES.ALL,
    endpointTypeFilter: ENDPOINT_TYPES.ALL,
    vendorFilter: FILTER_ALL,
    groupFilter: FILTER_ALL,
    tagFilter: FILTER_ALL,
    onQuotaTypeChange: vi.fn(),
    onEndpointTypeChange: vi.fn(),
    onVendorChange: vi.fn(),
    onGroupChange: vi.fn(),
    onTagChange: vi.fn(),
    vendors: [],
    groups: ['default', 'vip'],
    tags: ['reasoning'],
    models: [],
    onClearDrawerFilters: vi.fn(),
    ...overrides,
  }
  return { props, ...render(<SearchFilterBar {...props} />) }
}

describe('next model square search and filter bar', () => {
  test('renders total model count in the search placeholder and focuses on Cmd+K', async () => {
    const user = userEvent.setup()
    renderBar({ totalCount: 68 })

    const input = screen.getByPlaceholderText('Search 68 models...')
    expect(input).not.toHaveFocus()

    await user.keyboard('{Meta>}k{/Meta}')
    expect(input).toHaveFocus()
  })

  test('opens the filter sheet with vendor hidden and shows active filter chips', async () => {
    const user = userEvent.setup()
    const onGroupChange = vi.fn()
    const onClearDrawerFilters = vi.fn()
    renderBar({
      groupFilter: 'vip',
      tagFilter: 'reasoning',
      onGroupChange,
      onClearDrawerFilters,
    })

    const filterBtn = screen.getByRole('button', { name: 'Filter (2)' })
    expect(filterBtn).toHaveTextContent('2')

    const chips = document.querySelector('[data-slot="active-filter-chips"]')
    expect(chips).toBeInTheDocument()
    expect(chips).toHaveTextContent('vip')
    expect(chips).toHaveTextContent('reasoning')

    await user.click(
      screen.getByRole('button', { name: 'Remove Group vip filter' })
    )
    expect(onGroupChange).toHaveBeenCalledWith(FILTER_ALL)

    await user.click(screen.getByRole('button', { name: 'Reset' }))
    expect(onClearDrawerFilters).toHaveBeenCalledTimes(1)

    await user.click(filterBtn)
    const sidebar = await screen.findByTestId('pricing-sidebar')
    expect(sidebar).toHaveAttribute('data-hide-vendor', 'true')
  })

  test('hides the active filter chips row when only vendor filter is active', () => {
    renderBar({ vendorFilter: 'OpenAI' })

    expect(
      document.querySelector('[data-slot="active-filter-chips"]')
    ).toBeNull()
    expect(
      document.querySelector('[data-slot="active-filter-count"]')
    ).toBeNull()
  })
})
