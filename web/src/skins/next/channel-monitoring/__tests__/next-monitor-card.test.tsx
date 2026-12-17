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
import dayjs from 'dayjs'
import { describe, expect, test, vi } from 'vitest'

import {
  BEAT_STATUS_DOWN,
  BEAT_STATUS_SLOW,
  BEAT_STATUS_UP,
  type MonitorView,
} from '@/features/channel-monitoring/types'

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: (iconName?: string | null) =>
    iconName ? <span data-testid={`monitor-icon-${iconName}`} /> : null,
}))

const { NextMonitorCard } = await import('../components/next-monitor-card')

function makeMonitor(overrides: Partial<MonitorView> = {}): MonitorView {
  return {
    id: 'm1',
    name: 'gpt混池监控',
    model: 'gpt-6.1-sol',
    icon: 'OpenAI',
    status: 'up',
    avg_ttft_ms: 8922,
    ping_ms: 2,
    uptime: 99.26,
    beats: [
      { ts: 1_700_000_000, status: BEAT_STATUS_UP, ttft_ms: 800 },
      { ts: 1_700_000_060, status: BEAT_STATUS_SLOW, ttft_ms: 4200 },
      { ts: 1_700_000_120, status: BEAT_STATUS_DOWN, ttft_ms: 0 },
    ],
    ...overrides,
  }
}

describe('NextMonitorCard', () => {
  test('renders header identity, side-by-side success rate and compact latency tiles, and countdown', () => {
    render(
      <NextMonitorCard monitor={makeMonitor()} slots={10} countdown={42} />
    )

    expect(screen.getByText('gpt混池监控')).toBeInTheDocument()
    expect(screen.getByText('OpenAI')).toBeInTheDocument()
    expect(screen.getByText('gpt-6.1-sol')).toBeInTheDocument()
    expect(screen.getByTestId('monitor-icon-OpenAI')).toBeInTheDocument()
    expect(screen.getByText('Normal')).toBeInTheDocument()
    expect(screen.getByText('99.26%')).toBeInTheDocument()
    expect(screen.getByText('First token')).toBeInTheDocument()
    expect(screen.getByText('8922')).toBeInTheDocument()
    expect(screen.getByText('Ping')).toBeInTheDocument()
    expect(screen.getByText('2')).toBeInTheDocument()
    expect(screen.getByText('Refreshing in 42s')).toBeInTheDocument()
    expect(screen.getByText('Earliest')).toBeInTheDocument()
    expect(screen.getByText('Now')).toBeInTheDocument()
  })

  test('renders uniform-height beat slots with padded gaps matching the requested slot count', () => {
    const { container } = render(
      <NextMonitorCard monitor={makeMonitor()} slots={10} />
    )

    const gaps = container.querySelectorAll('[data-slot="beat-gap"]')
    const cells = container.querySelectorAll('[data-slot="beat-cell"]')
    expect(gaps).toHaveLength(7)
    expect(cells).toHaveLength(3)

    for (const cell of cells) {
      expect(cell).toHaveClass('h-full')
    }
    expect(screen.queryByText(/Refreshing in/)).not.toBeInTheDocument()
  })

  test('falls back to dashes for unmeasured metrics and preserves 0.00% when every sample failed', () => {
    const { rerender } = render(
      <NextMonitorCard
        monitor={makeMonitor({
          avg_ttft_ms: 0,
          ping_ms: 0,
          uptime: null,
          status: 'unknown',
        })}
        slots={5}
      />
    )

    expect(screen.getAllByText('--')).toHaveLength(3)
    expect(screen.getByText('No data')).toBeInTheDocument()

    rerender(
      <NextMonitorCard
        monitor={makeMonitor({ uptime: 0, status: 'down' })}
        slots={5}
      />
    )
    expect(screen.getByText('0.00%')).toBeInTheDocument()
    expect(screen.getByText('Abnormal')).toBeInTheDocument()
  })

  test('shows status, timestamp, and first token latency on beat hover without request counts', async () => {
    const user = userEvent.setup()
    const ts = 1_700_000_000
    const expectedTime = dayjs.unix(ts).format('MM-DD HH:mm')

    const { container } = render(
      <NextMonitorCard
        monitor={makeMonitor({
          beats: [
            {
              ts,
              status: BEAT_STATUS_UP,
              ttft_ms: 800,
              request_total: 20,
              request_up: 18,
              request_slow: 0,
              request_down: 2,
            },
          ],
        })}
        slots={5}
      />
    )

    const cell = container.querySelector('[data-slot="beat-cell"]')
    expect(cell).toBeInstanceOf(HTMLElement)
    if (!(cell instanceof HTMLElement)) {
      throw new Error('Expected beat cell element to be rendered')
    }
    await user.hover(cell)

    const tooltip = await screen.findByText(expectedTime)
    const tooltipContent = tooltip.closest('[data-slot="tooltip-content"]')
    expect(tooltipContent).toBeInstanceOf(HTMLElement)
    if (!(tooltipContent instanceof HTMLElement)) {
      throw new Error('Expected tooltip content element to be rendered')
    }
    expect(within(tooltipContent).getByText('Normal')).toBeInTheDocument()
    expect(
      within(tooltipContent).getByText('First token 800 ms')
    ).toBeInTheDocument()
    expect(
      within(tooltipContent).queryByText(/Success rate|18\/20/)
    ).not.toBeInTheDocument()
  })
})
