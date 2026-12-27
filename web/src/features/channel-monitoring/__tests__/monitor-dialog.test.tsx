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
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, test, vi } from 'vitest'

import type { ChannelMonitor } from '../types'

const apiMocks = vi.hoisted(() => ({
  getGroupModels: vi.fn(),
}))

vi.mock('../api', () => ({
  getGroupModels: apiMocks.getGroupModels,
}))

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: (iconName?: string | null) =>
    iconName ? <span data-testid={`monitor-icon-${iconName}`} /> : null,
}))

const { MonitorDialog } = await import('../components/monitor-dialog')

function renderDialog(options: {
  editData?: ChannelMonitor
  takenGroups?: string[]
  maxCacheRatePeriodHours?: number
  onSave?: (values: unknown) => void
}) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const onSave = options.onSave ?? vi.fn()

  render(
    <QueryClientProvider client={client}>
      <MonitorDialog
        open
        onOpenChange={vi.fn()}
        editData={options.editData}
        groups={['default', 'vip']}
        takenGroups={options.takenGroups ?? []}
        maxCacheRatePeriodHours={options.maxCacheRatePeriodHours ?? 168}
        onSave={onSave}
      />
    </QueryClientProvider>
  )

  return { onSave }
}

describe('MonitorDialog', () => {
  test('loads probe models scoped to the selected group', async () => {
    apiMocks.getGroupModels.mockResolvedValue(['gpt-5', 'claude-4'])

    renderDialog({
      editData: {
        id: 'm1',
        name: 'Pro',
        group: 'vip',
        model: 'gpt-5',
        enabled: true,
        sort: 0,
      },
    })

    await waitFor(() => {
      expect(apiMocks.getGroupModels).toHaveBeenCalledWith('vip', {
        probeOnly: true,
      })
    })
  })

  test('filters unsupported non-streaming models out of the probe model picker', async () => {
    apiMocks.getGroupModels.mockResolvedValue([
      'gpt-5',
      'text-embedding-3-large',
      'dall-e-3',
      'jina-rerank-v2',
    ])
    const user = userEvent.setup()

    renderDialog({
      editData: {
        id: 'm1',
        name: 'Pro',
        group: 'vip',
        model: 'gpt-5',
        enabled: true,
        sort: 0,
      },
    })

    await waitFor(() => {
      expect(apiMocks.getGroupModels).toHaveBeenCalledWith('vip', {
        probeOnly: true,
      })
    })
    await user.click(screen.getByDisplayValue('gpt-5'))
    expect(await screen.findByRole('option', { name: 'gpt-5' })).toBeInTheDocument()
    expect(
      screen.queryByRole('option', { name: 'text-embedding-3-large' })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('option', { name: 'dall-e-3' })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('option', { name: 'jina-rerank-v2' })
    ).not.toBeInTheDocument()
  })

  test('submits selected explicit probe endpoint override', async () => {
    apiMocks.getGroupModels.mockResolvedValue(['claude-sonnet-4'])
    const user = userEvent.setup()

    const { onSave } = renderDialog({
      editData: {
        id: 'm1',
        name: 'Claude',
        group: 'vip',
        model: 'claude-sonnet-4',
        icon: 'Anthropic',
        enabled: true,
        sort: 0,
      },
    })

    await user.click(
      screen.getByDisplayValue('Auto (detect from model & channel)')
    )
    await user.click(
      await screen.findByRole('option', {
        name: 'Anthropic Messages (/v1/messages)',
      })
    )
    await user.click(screen.getByRole('button', { name: 'Update' }))

    await waitFor(() => {
      expect(onSave).toHaveBeenCalledWith(
        expect.objectContaining({
          model: 'claude-sonnet-4',
          probe_endpoint_type: 'anthropic',
        })
      )
    })
  })

  test('allows saving an unchanged legacy monitor with an unsupported probe model', async () => {
    apiMocks.getGroupModels.mockResolvedValue(['gpt-5'])
    const user = userEvent.setup()

    const { onSave } = renderDialog({
      editData: {
        id: 'm-legacy',
        name: 'Legacy',
        group: 'vip',
        model: 'text-embedding-3-small',
        enabled: true,
        sort: 0,
      },
    })

    await user.click(screen.getByRole('button', { name: 'Update' }))

    await waitFor(() => {
      expect(onSave).toHaveBeenCalledWith(
        expect.objectContaining({
          name: 'Legacy',
          model: 'text-embedding-3-small',
        })
      )
    })
  })

  test('does not fetch models before a group is chosen', async () => {
    apiMocks.getGroupModels.mockResolvedValue([])

    renderDialog({})

    await waitFor(() => {
      expect(apiMocks.getGroupModels).not.toHaveBeenCalled()
    })
    expect(
      screen.getByPlaceholderText('Select a group first')
    ).toBeInTheDocument()
  })

  test('blocks submission and reports the clash when switching to an already monitored group', async () => {
    apiMocks.getGroupModels.mockResolvedValue(['gpt-5'])
    const user = userEvent.setup()

    const { onSave } = renderDialog({
      editData: {
        id: 'm1',
        name: 'Pro',
        group: 'default',
        model: 'gpt-5',
        enabled: true,
        sort: 0,
      },
      takenGroups: ['vip'],
    })

    await user.click(screen.getByDisplayValue('default'))
    await user.click(await screen.findByRole('option', { name: 'vip' }))
    await user.click(screen.getByPlaceholderText('Search models...'))
    await user.click(await screen.findByRole('option', { name: 'gpt-5' }))
    await user.click(screen.getByRole('button', { name: 'Update' }))

    await waitFor(() => {
      expect(
        screen.getByText('This group is already monitored.')
      ).toBeInTheDocument()
    })
    expect(onSave).not.toHaveBeenCalled()
  })

  test('allows saving a legacy duplicate monitor when its group stays unchanged', async () => {
    apiMocks.getGroupModels.mockResolvedValue(['gpt-5'])
    const user = userEvent.setup()

    const { onSave } = renderDialog({
      editData: {
        id: 'm1',
        name: 'Legacy Pro',
        group: 'vip',
        model: 'gpt-5',
        enabled: true,
        sort: 0,
      },
      takenGroups: ['vip'],
    })

    await user.click(screen.getByRole('button', { name: 'Update' }))

    await waitFor(() => {
      expect(onSave).toHaveBeenCalledWith(
        expect.objectContaining({
          name: 'Legacy Pro',
          group: 'vip',
        })
      )
    })
  })

  test('allows switching back from invalid custom period to all requests without hidden validation blocking submit', async () => {
    apiMocks.getGroupModels.mockResolvedValue(['gpt-5'])
    const user = userEvent.setup()

    const { onSave } = renderDialog({
      editData: {
        id: 'm1',
        name: 'Pro',
        group: 'vip',
        model: 'gpt-5',
        icon: 'OpenAI',
        enabled: true,
        sort: 0,
      },
    })

    await user.click(screen.getByDisplayValue('All requests (retained history)'))
    await user.click(
      await screen.findByRole('option', { name: 'Custom rolling period' })
    )

    const periodInput = screen.getByLabelText('Cache rate period (hours)')
    await user.clear(periodInput)

    await user.click(screen.getByDisplayValue('Custom rolling period'))
    await user.click(
      await screen.findByRole('option', {
        name: 'All requests (retained history)',
      })
    )

    await user.click(screen.getByRole('button', { name: 'Update' }))

    await waitFor(() => {
      expect(onSave).toHaveBeenCalledWith(
        expect.objectContaining({
          cache_rate_scope: 'all',
          cache_rate_period_hours: 24,
        })
      )
    })
  })

  test('accepts negative multi-decimal cache rate offsets without snapping empty input back to 0', async () => {
    apiMocks.getGroupModels.mockResolvedValue(['gpt-5'])
    const user = userEvent.setup()

    const { onSave } = renderDialog({
      editData: {
        id: 'm1',
        name: 'Pro',
        group: 'vip',
        model: 'gpt-5',
        icon: 'OpenAI',
        enabled: true,
        sort: 0,
      },
    })

    const offsetInput = screen.getByLabelText('Cache rate display offset (%)')
    await user.clear(offsetInput)
    expect(offsetInput).toHaveValue(null)
    await user.type(offsetInput, '-2.25')

    await user.click(screen.getByRole('button', { name: 'Update' }))

    await waitFor(() => {
      expect(onSave).toHaveBeenCalledWith(
        expect.objectContaining({
          cache_rate_offset: -2.25,
        })
      )
    })
  })

  test('submits default cache rate config when edited monitor is saved', async () => {
    apiMocks.getGroupModels.mockResolvedValue(['gpt-5'])
    const user = userEvent.setup()

    const { onSave } = renderDialog({
      editData: {
        id: 'm1',
        name: 'Pro',
        group: 'vip',
        model: 'gpt-5',
        icon: 'OpenAI',
        enabled: true,
        sort: 0,
      },
    })

    await user.click(screen.getByRole('button', { name: 'Update' }))

    await waitFor(() => {
      expect(onSave).toHaveBeenCalledWith({
        name: 'Pro',
        group: 'vip',
        model: 'gpt-5',
        probe_endpoint_type: '',
        icon: 'OpenAI',
        enabled: true,
        uptime_scope: 'recent',
        cache_rate_scope: 'all',
        cache_rate_period_hours: 24,
        cache_rate_offset: 0,
      })
    })
  })

  test('submits custom rolling cache rate period and percentage offset', async () => {
    apiMocks.getGroupModels.mockResolvedValue(['gpt-5'])
    const user = userEvent.setup()

    const { onSave } = renderDialog({
      editData: {
        id: 'm1',
        name: 'Pro',
        group: 'vip',
        model: 'gpt-5',
        icon: 'OpenAI',
        enabled: true,
        sort: 0,
        uptime_scope: 'recent',
        cache_rate_scope: 'all',
      },
    })

    await user.click(screen.getByDisplayValue('All requests (retained history)'))
    await user.click(
      await screen.findByRole('option', { name: 'Custom rolling period' })
    )

    await user.click(screen.getByRole('button', { name: '6h' }))

    const offsetInput = screen.getByLabelText('Cache rate display offset (%)')
    await user.clear(offsetInput)
    await user.type(offsetInput, '2.5')

    await user.click(screen.getByRole('button', { name: 'Update' }))

    await waitFor(() => {
      expect(onSave).toHaveBeenCalledWith({
        name: 'Pro',
        group: 'vip',
        model: 'gpt-5',
        probe_endpoint_type: '',
        icon: 'OpenAI',
        enabled: true,
        uptime_scope: 'recent',
        cache_rate_scope: 'period',
        cache_rate_period_hours: 6,
        cache_rate_offset: 2.5,
      })
    })
  })

  test('rejects an empty display name', async () => {
    apiMocks.getGroupModels.mockResolvedValue(['gpt-5'])
    const user = userEvent.setup()

    const { onSave } = renderDialog({
      editData: {
        id: 'm1',
        name: '',
        group: 'vip',
        model: 'gpt-5',
        enabled: true,
        sort: 0,
      },
    })

    await user.click(screen.getByRole('button', { name: 'Update' }))

    await waitFor(() => {
      expect(onSave).not.toHaveBeenCalled()
    })
  })
})
