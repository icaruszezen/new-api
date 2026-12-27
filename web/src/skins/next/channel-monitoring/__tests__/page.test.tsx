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
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, test, vi } from 'vitest'

import {
  BEAT_STATUS_DOWN,
  BEAT_STATUS_UP,
  type MonitorView,
} from '@/features/channel-monitoring/types'

const statusMocks = vi.hoisted(() => ({
  useMonitoringStatus: vi.fn(),
  useRefreshCountdown: vi.fn(),
}))

vi.mock('@/features/channel-monitoring/hooks/use-monitoring-status', () => ({
  MONITORING_REFRESH_MS: 60_000,
  useMonitoringStatus: statusMocks.useMonitoringStatus,
  useRefreshCountdown: statusMocks.useRefreshCountdown,
}))

vi.mock('../../public-shell', () => ({
  NextPublicShell: (props: { children: ReactNode; atmosphere?: ReactNode }) => (
    <div data-testid='next-public-shell'>
      {props.atmosphere}
      {props.children}
    </div>
  ),
}))

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: (iconName?: string | null) =>
    iconName ? <span data-testid={`monitor-icon-${iconName}`} /> : null,
}))

const { NextChannelMonitoring } = await import('../index')

const SAMPLE_MONITORS: MonitorView[] = [
  {
    id: 'm1',
    name: 'gpt pool',
    icon: 'OpenAI',
    status: 'up',
    avg_ttft_ms: 2000,
    uptime: 99.5,
    cache_rate: 84.2,
    beats: [{ ts: 1_700_000_100, status: BEAT_STATUS_UP, success_rate: 100 }],
  },
  {
    id: 'm2',
    name: 'kiro channel',
    icon: 'Claude.Color',
    status: 'down',
    avg_ttft_ms: 0,
    uptime: 65.08,
    cache_rate: 76.5,
    beats: [{ ts: 1_700_000_100, status: BEAT_STATUS_DOWN, success_rate: 0 }],
  },
  {
    id: 'm3',
    name: 'grok heavy',
    icon: 'Grok',
    status: 'degraded',
    avg_ttft_ms: 4000,
    uptime: 94.0,
    cache_rate: null,
    beats: [{ ts: 1_700_000_100, status: BEAT_STATUS_UP, success_rate: 100 }],
  },
]

function mockLoadedState(overrides: Record<string, unknown> = {}) {
  const refetch = vi.fn().mockResolvedValue(undefined)
  statusMocks.useRefreshCountdown.mockReturnValue(45)
  statusMocks.useMonitoringStatus.mockReturnValue({
    data: {
      enabled: true,
      show_cache_rate: false,
      sample_window_seconds: 300,
      beat_limit: 48,
      window_start_ts: 1_700_000_100,
      monitors: SAMPLE_MONITORS,
    },
    isLoading: false,
    isFetching: false,
    isError: false,
    dataUpdatedAt: Date.now(),
    backoffSeconds: 0,
    refetch,
    ...overrides,
  })
  return { refetch }
}

describe('NextChannelMonitoring page', () => {
  beforeEach(() => {
    statusMocks.useMonitoringStatus.mockReset()
    statusMocks.useRefreshCountdown.mockReset()
  })

  test('renders atmosphere, visible title, global KPI cards, and keeps KPI totals global when filters change', async () => {
    const user = userEvent.setup()
    mockLoadedState()

    render(<NextChannelMonitoring />)

    expect(screen.getByTestId('monitoring-atmosphere')).toBeInTheDocument()
    expect(
      screen.getByRole('heading', { level: 1, name: 'Channel Monitoring' })
    ).toBeVisible()

    const statsSection = screen.getByRole('region', {
      name: 'Channel Monitoring',
    })
    expect(
      within(statsSection).getByText('Online channels')
    ).toBeInTheDocument()
    expect(within(statsSection).getByText('Anomalies')).toBeInTheDocument()
    expect(
      within(statsSection).queryByText('Global avg. success rate')
    ).not.toBeInTheDocument()
    expect(
      within(statsSection).queryByText('Avg. first token latency')
    ).not.toBeInTheDocument()
    expect(within(statsSection).getByText('1')).toBeInTheDocument()
    expect(within(statsSection).getByText('3')).toBeInTheDocument()
    expect(within(statsSection).getByText('2')).toBeInTheDocument()

    // Combine abnormal-only and Claude vendor filter
    await user.click(screen.getByRole('button', { name: 'Abnormal only' }))
    expect(screen.queryByText('gpt pool')).not.toBeInTheDocument()
    expect(screen.getByText('kiro channel')).toBeInTheDocument()
    expect(screen.getByText('grok heavy')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Claude' }))
    expect(screen.getByText('kiro channel')).toBeInTheDocument()
    expect(screen.queryByText('grok heavy')).not.toBeInTheDocument()

    // Global KPI summary stays unchanged after filtering
    expect(within(statsSection).getByText('3')).toBeInTheDocument()
    expect(within(statsSection).getByText('2')).toBeInTheDocument()

    // Clicking All channels resets both abnormal and vendor filters
    await user.click(screen.getByRole('button', { name: 'All channels' }))
    expect(screen.getByText('gpt pool')).toBeInTheDocument()
    expect(screen.getByText('kiro channel')).toBeInTheDocument()
    expect(screen.getByText('grok heavy')).toBeInTheDocument()
  })

  test('filters by search query and lets users reset filters from the empty state', async () => {
    const user = userEvent.setup()
    mockLoadedState()

    render(<NextChannelMonitoring />)

    const searchInput = screen.getByRole('textbox', { name: 'Search channels' })
    await user.type(searchInput, 'non-existent-model')

    expect(screen.getByText('No matching channels found.')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Reset filters' }))
    expect(screen.getByText('gpt pool')).toBeInTheDocument()
    expect(searchInput).toHaveValue('')
  })

  test('defaults auto-refresh to 60s, switches intervals, pauses countdown, and triggers manual refresh', async () => {
    const user = userEvent.setup()
    const { refetch } = mockLoadedState()

    render(<NextChannelMonitoring />)

    expect(statusMocks.useMonitoringStatus).toHaveBeenLastCalledWith({
      refreshIntervalMs: 60_000,
    })
    expect(screen.getAllByText('Refreshing in 45s')).toHaveLength(3)

    // Switch to 30s
    await user.click(screen.getByRole('button', { name: 'Auto refresh: 60s' }))
    await user.click(screen.getByRole('menuitemradio', { name: 'Every 30s' }))
    expect(statusMocks.useMonitoringStatus).toHaveBeenLastCalledWith({
      refreshIntervalMs: 30_000,
    })

    // Pause auto-refresh hides card countdowns
    await user.click(screen.getByRole('button', { name: 'Auto refresh: 30s' }))
    await user.click(screen.getByRole('menuitemradio', { name: 'Paused' }))
    expect(statusMocks.useMonitoringStatus).toHaveBeenLastCalledWith({
      refreshIntervalMs: false,
    })
    expect(screen.queryByText('Refreshing in 45s')).not.toBeInTheDocument()

    // Manual refresh calls refetch
    await user.click(
      screen.getByRole('button', { name: 'Auto refresh: Paused' })
    )
    await user.click(screen.getByRole('menuitem', { name: 'Refresh now' }))
    expect(refetch).toHaveBeenCalledTimes(1)
  })

  test('renders loading skeleton, disabled state, empty monitors state, and error backoff state', () => {
    statusMocks.useRefreshCountdown.mockReturnValue(0)
    statusMocks.useMonitoringStatus.mockReturnValue({
      data: undefined,
      isLoading: true,
      isFetching: true,
      isError: false,
      dataUpdatedAt: 0,
      backoffSeconds: 0,
      refetch: vi.fn(),
    })

    const { rerender, container } = render(<NextChannelMonitoring />)
    expect(
      container.querySelector('[data-slot="next-monitoring-skeleton"]')
    ).toBeInTheDocument()

    statusMocks.useMonitoringStatus.mockReturnValue({
      data: undefined,
      isLoading: false,
      isFetching: false,
      isError: true,
      dataUpdatedAt: 0,
      backoffSeconds: 15,
      refetch: vi.fn(),
    })
    rerender(<NextChannelMonitoring />)
    expect(screen.getByRole('button', { name: 'Retry in 15s' })).toBeDisabled()

    statusMocks.useMonitoringStatus.mockReturnValue({
      data: {
        enabled: false,
        show_cache_rate: false,
        sample_window_seconds: 300,
        beat_limit: 48,
        monitors: [],
      },
      isLoading: false,
      isFetching: false,
      isError: false,
      dataUpdatedAt: Date.now(),
      backoffSeconds: 0,
      refetch: vi.fn(),
    })
    rerender(<NextChannelMonitoring />)
    expect(
      screen.getByText('Channel monitoring is not enabled.')
    ).toBeInTheDocument()

    statusMocks.useMonitoringStatus.mockReturnValue({
      data: {
        enabled: true,
        show_cache_rate: false,
        sample_window_seconds: 300,
        beat_limit: 48,
        monitors: [],
      },
      isLoading: false,
      isFetching: false,
      isError: false,
      dataUpdatedAt: Date.now(),
      backoffSeconds: 0,
      refetch: vi.fn(),
    })
    rerender(<NextChannelMonitoring />)
    expect(
      screen.getByText('No monitors have been configured yet.')
    ).toBeInTheDocument()
  })
})
