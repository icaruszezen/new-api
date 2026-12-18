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
import { render, screen, waitFor, within } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

import type { ApiInfoItem } from '@/features/dashboard/types'
import type { ApiKey } from '@/features/keys/types'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

const apiMocks = vi.hoisted(() => ({
  getUserQuotaDates: vi.fn(),
  getUserQuotaSummary: vi.fn(),
  getApiKeys: vi.fn(),
  getApiKey: vi.fn(),
  createApiKey: vi.fn(),
  getUserGroups: vi.fn(),
  getUserModels: vi.fn(),
  getStatus: vi.fn(),
  getTokenAutoGroups: vi.fn(),
}))

const apiInfoState = vi.hoisted(() => ({
  items: [
    {
      url: 'https://api.example.com',
      route: 'default',
      description: 'Default',
      color: '',
    },
  ] as ApiInfoItem[],
}))

vi.mock('@tanstack/react-router', () => ({
  Link: (props: {
    to: string
    params?: Record<string, string>
    children: ReactNode
    className?: string
    'aria-current'?: 'page'
    'data-slot'?: string
  }) => {
    let href = props.to
    if (props.params) {
      href = Object.entries(props.params).reduce(
        (path, [key, value]) => path.replace(`$${key}`, value),
        props.to
      )
    }
    return (
      <a
        href={href}
        className={props.className}
        aria-current={props['aria-current']}
        data-slot={props['data-slot']}
      >
        {props.children}
      </a>
    )
  },
}))

vi.mock('@/features/dashboard/api', () => ({
  getUserQuotaDates: apiMocks.getUserQuotaDates,
  getUserQuotaSummary: apiMocks.getUserQuotaSummary,
}))

vi.mock('@/features/keys/api', () => ({
  getApiKeys: apiMocks.getApiKeys,
  getApiKey: apiMocks.getApiKey,
  createApiKey: apiMocks.createApiKey,
  getTokenAutoGroups: apiMocks.getTokenAutoGroups,
}))

vi.mock('@/lib/api', () => ({
  getUserGroups: apiMocks.getUserGroups,
  getUserModels: apiMocks.getUserModels,
  getStatus: apiMocks.getStatus,
}))

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: (iconName?: string | null) =>
    iconName ? <span data-testid={`vendor-icon-${iconName}`} /> : null,
}))

vi.mock('@/features/dashboard/hooks/use-status-data', () => ({
  useApiInfo: () => ({
    items: apiInfoState.items,
    loading: false,
  }),
}))

const { NextConsoleHome } = await import('../index')

const sampleKey: ApiKey = {
  id: 1,
  name: 'plus',
  key: 'd7af123443e0',
  status: 1,
  remain_quota: 0,
  used_quota: 0,
  unlimited_quota: true,
  expired_time: -1,
  created_time: 1,
  accessed_time: 0,
  group: 'special',
  auto_groups: null,
  cross_group_retry: false,
  model_limits_enabled: false,
  model_limits: '',
  allow_ips: '',
}

function renderHome() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <NextConsoleHome />
    </QueryClientProvider>
  )
}

describe('next console homepage layout', () => {
  beforeEach(() => {
    apiInfoState.items = [
      {
        url: 'https://api.example.com',
        route: 'default',
        description: 'Default',
        color: '',
      },
    ]
    useAuthStore.getState().auth.setUser({
      id: 1,
      username: 'tester',
      role: ROLE.USER,
      request_count: 71703,
    })
    useAuthStore.setState((state) => ({
      auth: { ...state.auth, accessToken: 'test-token' },
    }))
    apiMocks.getUserQuotaDates.mockResolvedValue({
      success: true,
      data: [
        {
          created_at: 1,
          count: 107,
          token_used: 16100000,
          prompt_tokens: 1000,
          cache_tokens: 250,
        },
      ],
    })
    apiMocks.getUserQuotaSummary.mockResolvedValue({
      success: true,
      data: {
        token_used: 42000000,
        prompt_tokens: 2000,
        cache_tokens: 900,
        cache_sampled_count: 640,
      },
    })
    apiMocks.getApiKeys.mockResolvedValue({
      success: true,
      data: {
        items: [sampleKey],
        total: 1,
        page: 1,
        page_size: 50,
      },
    })
    apiMocks.getUserGroups.mockResolvedValue({
      success: true,
      data: { special: { desc: 'Sale', ratio: 0.12 } },
    })
    apiMocks.getUserModels.mockResolvedValue({ success: true, data: [] })
    apiMocks.getStatus.mockResolvedValue({})
    apiMocks.getTokenAutoGroups.mockResolvedValue({
      success: true,
      data: { groups: [], max_count: 3 },
    })
  })

  afterEach(() => {
    useAuthStore.getState().auth.reset()
    vi.clearAllMocks()
  })

  test('does not fetch usage stats before a session token exists', () => {
    useAuthStore.getState().auth.reset()

    renderHome()

    expect(apiMocks.getUserQuotaDates).not.toHaveBeenCalled()
    expect(apiMocks.getUserQuotaSummary).not.toHaveBeenCalled()
  })

  test('renders the sidebar, three usage cards, standalone access routes card, and key table', async () => {
    renderHome()

    const sidebar = screen.getByRole('complementary', {
      name: 'Console navigation',
    })
    expect(
      within(sidebar).getByRole('heading', { name: 'Wallet balance' })
    ).toBeVisible()
    expect(within(sidebar).getByText('Balance depleted')).toBeVisible()
    expect(
      within(sidebar).getByRole('link', { name: 'Key Management' })
    ).toHaveAttribute('aria-current', 'page')
    expect(
      within(sidebar).getByRole('link', { name: 'Recharge' })
    ).toBeVisible()
    expect(
      within(sidebar).getByRole('link', { name: 'Personal Center' })
    ).toBeVisible()
    expect(
      within(sidebar).getByRole('link', { name: 'Usage records' })
    ).toBeVisible()
    expect(
      within(sidebar).getByRole('link', { name: 'Referral Rebate' })
    ).toBeVisible()
    expect(
      within(sidebar).getByRole('link', { name: 'Usage docs' })
    ).toBeVisible()

    expect(screen.getByRole('heading', { name: "Today's calls" })).toBeVisible()
    expect(
      screen.getByRole('heading', { name: "Today's tokens" })
    ).toBeVisible()
    expect(
      screen.getByRole('heading', { name: 'Lifetime tokens' })
    ).toBeVisible()
    expect(screen.getByRole('heading', { name: 'Access Routes' })).toBeVisible()
    expect(
      screen.getByRole('heading', { name: 'Key Management' })
    ).toBeVisible()

    await waitFor(() => {
      expect(screen.getByText('plus')).toBeVisible()
    })
    expect(screen.getByText('sk-d7af123443e0')).toBeVisible()
    expect(screen.getByText('special')).toBeVisible()
    expect(screen.getByText('0.12x')).toBeVisible()
    expect(screen.getByRole('columnheader', { name: 'Status' })).toBeVisible()
    expect(screen.getByRole('columnheader', { name: 'Quota' })).toBeVisible()
    expect(screen.getByRole('columnheader', { name: 'Group' })).toBeVisible()
    expect(screen.getByRole('columnheader', { name: 'Expires' })).toBeVisible()
    expect(screen.queryByRole('columnheader', { name: 'Created' })).toBeNull()
    expect(screen.queryByRole('columnheader', { name: 'Last Used' })).toBeNull()
    expect(screen.getByText('https://api.example.com')).toBeVisible()
    expect(screen.getByText('Default')).not.toHaveAttribute('data-tone')
  })

  test('places the equal-height sidebar beside three independent KPI cards, access routes, and key management', () => {
    renderHome()

    const root = document.querySelector('[data-slot="next-console-home"]')
    const sidebar = screen.getByRole('complementary', {
      name: 'Console navigation',
    })
    const stats = screen.getByRole('region', { name: "Today's usage" })
    const routes = screen.getByRole('region', { name: 'Access Routes' })
    const keys = document.querySelector('[data-slot="console-key-management"]')

    expect(root).toHaveClass('lg:items-stretch')
    expect(sidebar).toHaveClass('lg:h-full')
    expect(sidebar.nextElementSibling).toContainElement(stats)
    expect(stats.nextElementSibling).toBe(routes)
    expect(routes.nextElementSibling).toBe(keys as HTMLElement)

    const cells = stats.querySelectorAll('[data-slot="console-stat-cell"]')
    expect(cells).toHaveLength(3)
    expect(stats).toHaveClass('sm:grid-cols-3')
    for (const cell of cells) {
      expect(cell).toHaveClass('rounded-[14px]', 'border')
    }
  })

  test('keeps only test connection and new key buttons in the key management header', () => {
    renderHome()

    const keys = document.querySelector(
      '[data-slot="console-key-management"]'
    ) as HTMLElement
    const testConnection = within(keys).getByRole('button', {
      name: 'Test Connection',
    })
    const newKey = within(keys).getByRole('button', { name: 'New key' })

    expect(testConnection.nextElementSibling).toBe(newKey)
    expect(within(keys).queryByRole('link', { name: 'Usage docs' })).toBeNull()
  })

  test('hides the access routes section when no endpoints are configured', () => {
    apiInfoState.items = []

    renderHome()

    expect(screen.queryByRole('region', { name: 'Access Routes' })).toBeNull()
    expect(screen.queryByRole('heading', { name: 'Access Routes' })).toBeNull()
  })

  test('estimates remaining days from wallet quota and today spend', async () => {
    useAuthStore.getState().auth.setUser({
      id: 1,
      username: 'tester',
      role: ROLE.USER,
      quota: 500,
    })
    apiMocks.getUserQuotaDates.mockResolvedValue({
      success: true,
      data: [{ created_at: 1, count: 1, token_used: 10, quota: 100 }],
    })

    renderHome()

    await waitFor(() => {
      expect(screen.getByText('About 5 days left')).toBeVisible()
    })
    expect(
      screen.getByRole('heading', { name: 'Wallet balance' })
    ).toBeVisible()
  })

  test('shows lifetime tokens and cache read rates from the usage APIs', async () => {
    renderHome()

    await waitFor(() => {
      expect(screen.getByText('42M')).toBeVisible()
    })

    expect(screen.getByText('Cache read rate 25%')).toBeVisible()
    expect(screen.getByText('Cache read rate 45%')).toBeVisible()
    expect(screen.queryByText(/Input .* · Output/)).toBeNull()
  })

  test('reports the cache read rate as pending while the sample is too thin', async () => {
    apiMocks.getUserQuotaDates.mockResolvedValue({
      success: true,
      data: [
        {
          created_at: 1,
          count: 3,
          token_used: 500,
          prompt_tokens: 400,
          cache_tokens: 100,
        },
      ],
    })
    apiMocks.getUserQuotaSummary.mockResolvedValue({
      success: true,
      data: {
        token_used: 500,
        prompt_tokens: 400,
        cache_tokens: 100,
        cache_sampled_count: 3,
      },
    })

    renderHome()

    await waitFor(() => {
      expect(screen.getAllByText('Cache read rate pending')).toHaveLength(2)
    })
    expect(screen.queryByText(/Cache read rate --/)).toBeNull()
  })

  test('reports the cache read rate as pending when legacy buckets carry no input tokens', async () => {
    apiMocks.getUserQuotaDates.mockResolvedValue({
      success: true,
      data: [{ created_at: 1, count: 900, token_used: 500 }],
    })
    apiMocks.getUserQuotaSummary.mockResolvedValue({
      success: true,
      data: { token_used: 500 },
    })

    renderHome()

    await waitFor(() => {
      expect(screen.getAllByText('Cache read rate pending')).toHaveLength(2)
    })
  })

  test('keeps the key table structure when the user has no keys', async () => {
    apiMocks.getApiKeys.mockResolvedValue({
      success: true,
      data: { items: [], total: 0, page: 1, page_size: 50 },
    })

    renderHome()

    await waitFor(() => {
      expect(screen.getByText('No API keys yet')).toBeVisible()
    })
    expect(
      screen.getByRole('heading', { name: 'Key Management' })
    ).toBeVisible()
    expect(screen.getByRole('columnheader', { name: 'Name' })).toBeVisible()
  })
})
