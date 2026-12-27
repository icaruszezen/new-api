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
import userEvent from '@testing-library/user-event'
import { describe, expect, test, vi } from 'vitest'

import type { AdminMonitor } from '../types'

const apiMocks = vi.hoisted(() => ({
  getChannelMonitoringConfig: vi.fn(),
  getGroupModels: vi.fn(),
  resetChannelMonitor: vi.fn(),
  resetChannelMonitorCacheRate: vi.fn(),
  updateChannelMonitoringConfig: vi.fn(),
}))

vi.mock('../api', () => ({
  getChannelMonitoringConfig: apiMocks.getChannelMonitoringConfig,
  getGroupModels: apiMocks.getGroupModels,
  resetChannelMonitor: apiMocks.resetChannelMonitor,
  resetChannelMonitorCacheRate: apiMocks.resetChannelMonitorCacheRate,
  updateChannelMonitoringConfig: apiMocks.updateChannelMonitoringConfig,
}))

vi.mock('@/features/users/api', () => ({
  getGroups: vi
    .fn()
    .mockResolvedValue({ success: true, data: ['default', 'vip'] }),
}))

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: (iconName?: string | null) =>
    iconName ? <span data-testid={`monitor-icon-${iconName}`} /> : null,
}))

const { ChannelMonitoringSettings } = await import('../settings')

function monitor(overrides: Partial<AdminMonitor> = {}): AdminMonitor {
  return {
    id: 'm1',
    name: 'Pro',
    group: 'default',
    model: 'gpt-5',
    enabled: true,
    sort: 0,
    resolved_icon: 'OpenAI',
    ...overrides,
  }
}

function renderSettings() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <ChannelMonitoringSettings />
    </QueryClientProvider>
  )
}

describe('ChannelMonitoringSettings load error', () => {
  test('shows an error instead of an empty monitor list when config fails', async () => {
    apiMocks.getChannelMonitoringConfig.mockRejectedValue(new Error('network'))

    renderSettings()

    expect(
      await screen.findByText('Failed to load channel monitoring settings.')
    ).toBeInTheDocument()
    expect(
      screen.queryByText('No monitors have been configured yet.')
    ).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument()
  })
})

describe('ChannelMonitoringSettings toggles and reset', () => {
  test('toggles global show_cache_rate and cache_rate_exclude_uncached switches', async () => {
    apiMocks.getChannelMonitoringConfig.mockResolvedValue({
      enabled: true,
      show_cache_rate: false,
      cache_rate_exclude_uncached: false,
      max_cache_rate_period_hours: 168,
      monitors: [monitor()],
    })
    apiMocks.updateChannelMonitoringConfig.mockResolvedValue({
      success: true,
      message: '',
      data: {
        enabled: true,
        show_cache_rate: true,
        cache_rate_exclude_uncached: false,
        max_cache_rate_period_hours: 168,
        monitors: [monitor()],
      },
    })

    const user = userEvent.setup()
    renderSettings()

    expect(await screen.findByText('Pro')).toBeInTheDocument()
    await user.click(screen.getByRole('switch', { name: 'Show cache rate' }))
    await waitFor(() => {
      expect(apiMocks.updateChannelMonitoringConfig).toHaveBeenCalledWith({
        show_cache_rate: true,
      })
    })

    await user.click(
      screen.getByRole('switch', { name: 'Only count cached requests' })
    )
    await waitFor(() => {
      expect(apiMocks.updateChannelMonitoringConfig).toHaveBeenCalledWith({
        cache_rate_exclude_uncached: true,
      })
    })
  })

  test('asks for confirmation then resets cache rate only for the selected monitor', async () => {
    apiMocks.getChannelMonitoringConfig.mockResolvedValue({
      enabled: true,
      show_cache_rate: true,
      cache_rate_exclude_uncached: false,
      max_cache_rate_period_hours: 168,
      monitors: [
        monitor({
          cache_rate_scope: 'period',
          cache_rate_period_hours: 12,
          cache_rate_offset: 2,
        }),
      ],
    })
    apiMocks.resetChannelMonitorCacheRate.mockResolvedValue({
      success: true,
      message: '',
      data: null,
    })

    const user = userEvent.setup()
    renderSettings()

    expect(await screen.findByText('Pro')).toBeInTheDocument()
    expect(screen.getByText('Cache offset +2%')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Reset cache rate' }))

    const dialog = await screen.findByRole('alertdialog')
    expect(
      within(dialog).getByText(
        'This will clear recorded cache rate history for Pro and restart sampling from now. Availability stats, first-token latency, and trend bars will be kept.'
      )
    ).toBeInTheDocument()

    await user.click(
      within(dialog).getByRole('button', { name: 'Reset cache rate' })
    )

    await waitFor(() => {
      expect(apiMocks.resetChannelMonitorCacheRate).toHaveBeenCalledWith('m1')
    })
  })

  test('asks for confirmation then resets the selected monitor history', async () => {
    apiMocks.getChannelMonitoringConfig.mockResolvedValue({
      enabled: true,
      show_cache_rate: false,
      cache_rate_exclude_uncached: false,
      max_cache_rate_period_hours: 168,
      monitors: [monitor()],
    })
    apiMocks.resetChannelMonitor.mockResolvedValue({
      success: true,
      message: '',
      data: null,
    })

    const user = userEvent.setup()
    renderSettings()

    expect(await screen.findByText('Pro')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Reset history' }))

    const dialog = await screen.findByRole('alertdialog')
    expect(
      within(dialog).getByText(
        'This will delete all recorded samples, uptime stats, and cache rate history for Pro. Monitoring will start over.'
      )
    ).toBeInTheDocument()

    await user.click(
      within(dialog).getByRole('button', { name: 'Reset history' })
    )

    await waitFor(() => {
      expect(apiMocks.resetChannelMonitor).toHaveBeenCalledWith('m1')
    })
  })

  test('hides reset buttons when the monitor has not been saved yet', async () => {
    apiMocks.getChannelMonitoringConfig.mockResolvedValue({
      enabled: true,
      show_cache_rate: false,
      cache_rate_exclude_uncached: false,
      max_cache_rate_period_hours: 168,
      monitors: [monitor({ id: '' })],
    })

    renderSettings()

    expect(await screen.findByText('Pro')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Reset history' })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Reset cache rate' })
    ).not.toBeInTheDocument()
  })

  test('clears monitor id when editing a monitor to switch its group', async () => {
    apiMocks.getChannelMonitoringConfig.mockResolvedValue({
      enabled: true,
      show_cache_rate: true,
      cache_rate_exclude_uncached: false,
      max_cache_rate_period_hours: 168,
      monitors: [monitor({ id: 'm1', group: 'default', model: 'gpt-5' })],
    })
    apiMocks.getGroupModels.mockResolvedValue(['gpt-5', 'claude-sonnet-4'])
    apiMocks.updateChannelMonitoringConfig.mockResolvedValue({
      success: true,
      message: '',
      data: {
        enabled: true,
        show_cache_rate: true,
        cache_rate_exclude_uncached: false,
        max_cache_rate_period_hours: 168,
        monitors: [monitor({ id: 'm-new', group: 'vip', model: 'gpt-5' })],
      },
    })

    const user = userEvent.setup()
    renderSettings()

    expect(await screen.findByText('Pro')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Edit' }))

    await user.click(await screen.findByDisplayValue('default'))
    await user.click(await screen.findByRole('option', { name: 'vip' }))
    await user.click(screen.getByPlaceholderText('Search models...'))
    await user.click(await screen.findByRole('option', { name: 'gpt-5' }))
    await user.click(screen.getByRole('button', { name: 'Update' }))

    await waitFor(() => {
      expect(apiMocks.updateChannelMonitoringConfig).toHaveBeenCalledWith({
        monitors: [
          expect.objectContaining({
            id: '',
            group: 'vip',
            model: 'gpt-5',
          }),
        ],
      })
    })
  })

  test('renders explicit probe endpoint badge and persists endpoint override', async () => {
    apiMocks.getChannelMonitoringConfig.mockResolvedValue({
      enabled: true,
      show_cache_rate: false,
      cache_rate_exclude_uncached: false,
      max_cache_rate_period_hours: 168,
      monitors: [
        monitor({
          id: 'm1',
          group: 'default',
          model: 'claude-sonnet-4',
          probe_endpoint_type: 'anthropic',
        }),
      ],
    })
    apiMocks.getGroupModels.mockResolvedValue(['claude-sonnet-4'])
    apiMocks.updateChannelMonitoringConfig.mockResolvedValue({
      success: true,
      message: '',
      data: {
        enabled: true,
        show_cache_rate: false,
        cache_rate_exclude_uncached: false,
        max_cache_rate_period_hours: 168,
        monitors: [
          monitor({
            id: 'm1',
            group: 'default',
            model: 'claude-sonnet-4',
            probe_endpoint_type: 'openai-response',
          }),
        ],
      },
    })

    const user = userEvent.setup()
    renderSettings()

    expect(await screen.findByText('Anthropic')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Edit' }))

    await user.click(
      await screen.findByDisplayValue('Anthropic Messages (/v1/messages)')
    )
    await user.click(
      await screen.findByRole('option', {
        name: 'OpenAI Responses (/v1/responses)',
      })
    )
    await user.click(screen.getByRole('button', { name: 'Update' }))

    await waitFor(() => {
      expect(apiMocks.updateChannelMonitoringConfig).toHaveBeenCalledWith({
        monitors: [
          expect.objectContaining({
            id: 'm1',
            probe_endpoint_type: 'openai-response',
          }),
        ],
      })
    })
  })
})
