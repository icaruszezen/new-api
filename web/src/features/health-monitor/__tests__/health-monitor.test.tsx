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
import type { ReactNode } from 'react'
import { beforeAll, beforeEach, describe, expect, test, vi } from 'vitest'

import { TooltipProvider } from '@/components/ui/tooltip'

import type {
  HealthDetailResponse,
  HealthOverviewResponse,
  HealthRecentErrorsResponse,
  MetricSummary,
} from '../types'

const apiMocks = vi.hoisted(() => ({
  getHealthMonitorOverview: vi.fn(),
  getHealthMonitorDetail: vi.fn(),
  getHealthMonitorRecentErrors: vi.fn(),
}))

vi.mock('../api', () => ({
  getHealthMonitorOverview: apiMocks.getHealthMonitorOverview,
  getHealthMonitorDetail: apiMocks.getHealthMonitorDetail,
  getHealthMonitorRecentErrors: apiMocks.getHealthMonitorRecentErrors,
}))

vi.mock('@tanstack/react-router', () => ({
  Link: (
    props: {
      children?: ReactNode
      to?: string
      search?: unknown
      params?: unknown
    } & Record<string, unknown>
  ) => {
    const { children, to, search: _search, params: _params, ...rest } = props
    return (
      <a href={to ?? '#'} {...rest}>
        {children}
      </a>
    )
  },
}))

vi.mock('@visactor/react-vchart', () => ({
  VChart: () => <div data-testid='mock-vchart' />,
}))

vi.mock('@/lib/use-chart-theme', () => ({
  useChartTheme: () => ({ resolvedTheme: 'light', themeReady: true }),
}))

const { HealthMonitor } = await import('../index')

function makeSummary(overrides: Partial<MetricSummary> = {}): MetricSummary {
  return {
    health_status: 'healthy',
    total_count: 100,
    success_count: 99,
    error_count: 1,
    ignored_errors: 2,
    success_rate: 99,
    raw_success_rate: 97.06,
    avg_latency_ms: 1200,
    latency_sample_count: 99,
    avg_ttft_ms: 350,
    ttft_sample_count: 80,
    cache_hit_rate: 45,
    cache_write_rate: 10,
    cache_total_rate: 55,
    cache_input_tokens: 100000,
    cache_read_tokens: 45000,
    cache_write_tokens: 10000,
    cache_sample_count: 90,
    cached_request_count: 60,
    retried_request_count: 4,
    retried_success_count: 3,
    retry_rate: 4,
    retry_recovery_rate: 75,
    same_channel_retries: 2,
    cross_channel_retries: 3,
    retry_switch_out_count: 3,
    ...overrides,
  }
}

function makeOverview(
  overrides: Partial<HealthOverviewResponse> = {}
): HealthOverviewResponse {
  return {
    collector: {
      log_consume_enabled: true,
      error_log_enabled: false,
      backfill_completed: true,
      backfill_completed_at: 1766800000,
      syncing: false,
      last_sync_at: 1766800100,
      last_processed_rows: 120,
    },
    window: {
      window: '24h',
      granularity: 300,
      start_ts: 1766713800,
      end_ts: 1766800200,
      bucket_count: 288,
    },
    summary: makeSummary(),
    groups: [
      {
        ...makeSummary({
          health_status: 'critical',
          total_count: 50,
          success_count: 40,
          error_count: 10,
          success_rate: 80,
          retry_rate: 16,
        }),
        group: 'vip',
        enabled_channel_count: 1,
        total_channel_count: 2,
      },
      {
        ...makeSummary({
          health_status: 'healthy',
          total_count: 50,
          success_count: 50,
          error_count: 0,
          success_rate: 100,
        }),
        group: 'default',
        enabled_channel_count: 2,
        total_channel_count: 2,
      },
    ],
    available_models: ['gpt-4o', 'claude-sonnet-4'],
    ...overrides,
  }
}

function makeDetail(
  overrides: Partial<HealthDetailResponse> = {}
): HealthDetailResponse {
  return {
    window: {
      window: '24h',
      granularity: 300,
      start_ts: 1766713800,
      end_ts: 1766800200,
      bucket_count: 288,
    },
    scope: 'global',
    group: '',
    target: makeSummary(),
    trend: [
      {
        ts: 1766800200,
        total_count: 100,
        success_count: 99,
        error_count: 1,
        retry_count: 4,
        success_rate: 99,
        cache_hit_rate: 45,
        retry_rate: 4,
        avg_ttft_ms: 350,
      },
    ],
    channels: [
      {
        ...makeSummary({
          health_status: 'critical',
          total_count: 40,
          success_count: 30,
          error_count: 10,
          success_rate: 75,
        }),
        channel_id: 101,
        channel_name: 'OpenAI Primary',
        channel_type: 1,
        status: 1,
        priority: 10,
        weight: 5,
        groups: ['vip', 'default'],
        multi_group: true,
        deleted: false,
        removed_from_group: false,
      },
    ],
    models: [
      {
        ...makeSummary(),
        model_name: 'gpt-4o',
      },
    ],
    errors: [
      {
        fingerprint_hash: 'abc123',
        status_code: 502,
        error_type: 'server_error',
        error_code: 'upstream_502',
        normalized_message: 'upstream 502 bad gateway <id>',
        sample_message: 'upstream 502 bad gateway req_abc123456',
        sample_request_id: 'req-err-1',
        is_retry_error: true,
        is_ignored: false,
        is_retry_exhausted: false,
        is_group_level: false,
        group_name: 'vip',
        channel_id: 101,
        channel_name: 'OpenAI Primary',
        model_name: 'gpt-4o',
        count: 8,
        share: 80,
        last_seen_at: 1766800150,
      },
      {
        fingerprint_hash: 'def456',
        status_code: 429,
        error_type: 'service_unavailable',
        error_code: 'service_unavailable',
        normalized_message: 'upstream 429 rate limit exceeded',
        sample_message: 'upstream 429 rate limit exceeded',
        sample_request_id: 'req-err-2',
        is_retry_error: false,
        is_ignored: false,
        is_retry_exhausted: true,
        is_group_level: true,
        group_name: 'vip',
        channel_id: 0,
        channel_name: '',
        model_name: 'gpt-4o',
        count: 2,
        share: 20,
        last_seen_at: 1766800160,
      },
    ],
    total_error_count: 10,
    ...overrides,
  }
}

function makeRecentErrors(): HealthRecentErrorsResponse {
  return {
    window: {
      window: '24h',
      granularity: 300,
      start_ts: 1766713800,
      end_ts: 1766800200,
      bucket_count: 288,
    },
    items: [
      {
        id: 501,
        created_at: 1766800150,
        log_type: 8,
        is_retry_error: true,
        is_ignored: false,
        is_retry_exhausted: false,
        is_group_level: false,
        group_name: 'vip',
        channel_id: 101,
        channel_name: 'OpenAI Primary',
        model_name: 'gpt-4o',
        username: 'alice',
        token_name: 'prod',
        use_time: 2,
        is_stream: true,
        request_id: 'req-err-1',
        upstream_request_id: 'up-1',
        status_code: 502,
        error_type: 'server_error',
        error_code: 'upstream_502',
        message: 'upstream 502 bad gateway req_abc123456',
        use_channel: ['101', '102'],
      },
    ],
  }
}

function renderHealthMonitor() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <TooltipProvider>
        <HealthMonitor />
      </TooltipProvider>
    </QueryClientProvider>
  )
}

describe('HealthMonitor page interactions', () => {
  beforeAll(() => {
    if (typeof Element !== 'undefined' && !Element.prototype.getAnimations) {
      Element.prototype.getAnimations = () => []
    }
  })

  beforeEach(() => {
    vi.clearAllMocks()
    apiMocks.getHealthMonitorOverview.mockResolvedValue(makeOverview())
    apiMocks.getHealthMonitorDetail.mockResolvedValue(makeDetail())
    apiMocks.getHealthMonitorRecentErrors.mockResolvedValue(makeRecentErrors())
  })

  test('renders collector warning banner when ERROR_LOG_ENABLED is false and lists groups in left rail', async () => {
    renderHealthMonitor()

    expect(
      await screen.findByText(/Log collection prerequisites incomplete/i)
    ).toBeInTheDocument()

    const sidebar = screen.getByLabelText(/Group health list/i)
    expect(within(sidebar).getByText('vip')).toBeInTheDocument()
    expect(within(sidebar).getByText('default')).toBeInTheDocument()
  })

  test('filters abnormal groups and switches selected group to request group-scoped details', async () => {
    const user = userEvent.setup()
    renderHealthMonitor()

    const sidebar = await screen.findByLabelText(/Group health list/i)
    await user.click(
      within(sidebar).getByRole('button', { name: /Abnormal only/i })
    )

    expect(within(sidebar).getByText('vip')).toBeInTheDocument()
    expect(within(sidebar).queryByText('default')).not.toBeInTheDocument()

    await user.click(within(sidebar).getByText('vip'))

    await waitFor(() => {
      expect(apiMocks.getHealthMonitorDetail).toHaveBeenCalledWith(
        expect.objectContaining({ group: 'vip', window: '24h' })
      )
    })
  })

  test('toggling client-error and uncached switches refetches overview with updated flags', async () => {
    const user = userEvent.setup()
    renderHealthMonitor()

    await screen.findByText('OpenAI Primary')

    const excludeClientSwitch = screen.getByRole('switch', {
      name: /Exclude client errors/i,
    })
    await user.click(excludeClientSwitch)

    await waitFor(() => {
      expect(apiMocks.getHealthMonitorOverview).toHaveBeenCalledWith(
        expect.objectContaining({ includeIgnored: true })
      )
    })

    const excludeUncachedSwitch = screen.getByRole('switch', {
      name: /Exclude uncached requests/i,
    })
    await user.click(excludeUncachedSwitch)

    await waitFor(() => {
      expect(apiMocks.getHealthMonitorOverview).toHaveBeenCalledWith(
        expect.objectContaining({ excludeUncached: true })
      )
    })
  })

  test('switches to Errors tab, expands sample, and loads recent raw error logs on demand', async () => {
    const user = userEvent.setup()
    renderHealthMonitor()

    await screen.findByText('OpenAI Primary')
    await user.click(screen.getByRole('tab', { name: /Error summary/i }))

    expect(
      await screen.findByText('upstream 502 bad gateway <id>')
    ).toBeInTheDocument()

    await user.click(screen.getAllByRole('button', { name: /^Sample$/i })[0])
    expect(
      screen.getByText('upstream 502 bad gateway req_abc123456')
    ).toBeInTheDocument()

    expect(apiMocks.getHealthMonitorRecentErrors).not.toHaveBeenCalled()
    await user.click(
      screen.getByRole('button', { name: /Recent raw error logs/i })
    )

    await waitFor(() => {
      expect(apiMocks.getHealthMonitorRecentErrors).toHaveBeenCalledTimes(1)
    })
    expect(await screen.findByText(/101 -> 102/)).toBeInTheDocument()
  })

  test('clicking a channel row opens the Channel Detail Drawer and loads channel-scoped detail', async () => {
    const user = userEvent.setup()
    renderHealthMonitor()

    const channelCell = await screen.findByText('OpenAI Primary')
    await user.click(channelCell)

    await waitFor(() => {
      expect(apiMocks.getHealthMonitorDetail).toHaveBeenCalledWith(
        expect.objectContaining({ channelId: 101 })
      )
    })

    expect(
      await screen.findByRole('heading', { name: /#101 OpenAI Primary/i })
    ).toBeInTheDocument()
  })

  test('error stage filter switches detail query between all, final, and retry failures and badges retry exhausted items', async () => {
    const user = userEvent.setup()
    renderHealthMonitor()

    await screen.findByText('OpenAI Primary')
    await user.click(screen.getByRole('tab', { name: /Error summary/i }))

    expect(await screen.findByText(/Retry exhausted/i)).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: /Final failures/i }))

    await waitFor(() => {
      expect(apiMocks.getHealthMonitorDetail).toHaveBeenCalledWith(
        expect.objectContaining({ errorKind: 'final' })
      )
    })
  })

  test('pressing Enter on a link button inside a channel row does not open the channel drawer', async () => {
    const user = userEvent.setup()
    renderHealthMonitor()

    await screen.findByText('OpenAI Primary')
    const usageLogsLink = screen.getByLabelText(/View usage logs/i)
    usageLogsLink.focus()
    await user.keyboard('{Enter}')

    expect(
      screen.queryByRole('heading', { name: /#101 OpenAI Primary/i })
    ).not.toBeInTheDocument()
  })

  test('preserves a selected model option in the select even when absent from the active window available_models', async () => {
    const onSearchChange = vi.fn()
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    render(
      <QueryClientProvider client={client}>
        <TooltipProvider>
          <HealthMonitor
            search={{ window: '1h', group: 'vip', model: 'legacy-model-x' }}
            onSearchChange={onSearchChange}
          />
        </TooltipProvider>
      </QueryClientProvider>
    )

    const modelSelect = await screen.findByLabelText(/Filter by model/i)
    expect((modelSelect as HTMLSelectElement).value).toBe('legacy-model-x')

    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: /Last 7 days/i }))
    expect(onSearchChange).toHaveBeenCalledWith({ window: '7d' })
  })
})
