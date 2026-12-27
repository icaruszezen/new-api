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
import { describe, expect, test, vi } from 'vitest'

import { formatBeatTimeRange } from '@/features/channel-monitoring/lib/monitor-colors'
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
    icon: 'OpenAI',
    status: 'up',
    avg_ttft_ms: 8922,
    uptime: 99.26,
    cache_rate: 82.4,
    beats: [
      { ts: 1_700_000_100, status: BEAT_STATUS_UP, success_rate: 100 },
      { ts: 1_700_000_400, status: BEAT_STATUS_SLOW, success_rate: 80 },
      { ts: 1_700_000_700, status: BEAT_STATUS_DOWN, success_rate: 0 },
    ],
    ...overrides,
  }
}

describe('NextMonitorCard', () => {
  test('renders header identity without probe model and shows only first token when cache rate display is off', () => {
    render(
      <NextMonitorCard
        monitor={makeMonitor()}
        slots={12}
        showCacheRate={false}
        countdown={42}
      />
    )

    expect(screen.getByText('gpt混池监控')).toBeInTheDocument()
    expect(screen.getByText('OpenAI')).toBeInTheDocument()
    expect(screen.getByTestId('monitor-icon-OpenAI')).toBeInTheDocument()
    expect(screen.getByText('Normal')).toBeInTheDocument()
    expect(screen.getByText('99.26%')).toBeInTheDocument()
    expect(screen.getByText('First token')).toBeInTheDocument()
    expect(screen.getByText('8922')).toBeInTheDocument()
    expect(screen.queryByText('Ping')).not.toBeInTheDocument()
    expect(screen.queryByText('Cache rate')).not.toBeInTheDocument()
    expect(screen.getByText('Refreshing in 42s')).toBeInTheDocument()
    expect(screen.getByText('4h ago')).toBeInTheDocument()
    expect(screen.getByText('Now')).toBeInTheDocument()
  })

  test('shows first token and cache rate side by side when cache rate display is on', () => {
    render(
      <NextMonitorCard
        monitor={makeMonitor({ cache_rate: 83.46 })}
        slots={12}
        showCacheRate
      />
    )

    expect(screen.getByText('First token')).toBeInTheDocument()
    expect(screen.getByText('Cache rate')).toBeInTheDocument()
    expect(screen.getByText('83.5')).toBeInTheDocument()
    expect(screen.getByText('%')).toBeInTheDocument()
    expect(screen.queryByText('Ping')).not.toBeInTheDocument()
  })

  test('renders uniform-height beat slots with chronological gaps matching the 4-hour slot count', () => {
    const start = 1_700_000_100
    const { container } = render(
      <NextMonitorCard
        monitor={makeMonitor()}
        slots={48}
        windowStartTs={start}
        windowSeconds={300}
      />
    )

    const gaps = container.querySelectorAll('[data-slot="beat-gap"]')
    const cells = container.querySelectorAll('[data-slot="beat-cell"]')
    expect(gaps).toHaveLength(45)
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
          uptime: null,
          cache_rate: null,
          status: 'unknown',
        })}
        slots={12}
        showCacheRate
      />
    )

    expect(screen.getAllByText('--')).toHaveLength(3)
    expect(screen.getByText('No data')).toBeInTheDocument()

    rerender(
      <NextMonitorCard
        monitor={makeMonitor({ uptime: 0, status: 'down' })}
        slots={12}
        showCacheRate
      />
    )
    expect(screen.getByText('0.00%')).toBeInTheDocument()
    expect(screen.getByText('0.00%')).toHaveClass('text-red-600')
    expect(screen.getByText('Abnormal')).toBeInTheDocument()
  })

  test('applies emerald >=98%, continuous HSL in (0%,98%), and red at 0% to the success rate value', () => {
    const { rerender } = render(
      <NextMonitorCard monitor={makeMonitor({ uptime: 98 })} slots={12} />
    )
    expect(screen.getByText('98.00%')).toHaveClass('text-emerald-600')

    rerender(
      <NextMonitorCard monitor={makeMonitor({ uptime: 97.9 })} slots={12} />
    )
    expect(screen.getByText('97.90%')).toHaveStyle({ '--uptime-hue': '89.9' })

    rerender(
      <NextMonitorCard monitor={makeMonitor({ uptime: 49 })} slots={12} />
    )
    expect(screen.getByText('49.00%')).toHaveStyle({ '--uptime-hue': '55' })

    rerender(
      <NextMonitorCard monitor={makeMonitor({ uptime: 0 })} slots={12} />
    )
    expect(screen.getByText('0.00%')).toHaveClass('text-red-600')
  })

  test('shows status, 5-minute range, and window success rate on beat hover without first token or request counts', async () => {
    const user = userEvent.setup()
    const ts = 1_700_000_100
    const expectedRange = formatBeatTimeRange(ts, 300)

    const { container } = render(
      <NextMonitorCard
        monitor={makeMonitor({
          beats: [
            {
              ts,
              status: BEAT_STATUS_SLOW,
              success_rate: 90,
            },
          ],
        })}
        slots={12}
        windowStartTs={ts}
        windowSeconds={300}
      />
    )

    const cell = container.querySelector('[data-slot="beat-cell"]')
    expect(cell).toBeInstanceOf(HTMLElement)
    if (!(cell instanceof HTMLElement)) {
      throw new Error('Expected beat cell element to be rendered')
    }
    await user.hover(cell)

    const tooltip = await screen.findByText(expectedRange)
    const tooltipContent = tooltip.closest('[data-slot="tooltip-content"]')
    expect(tooltipContent).toBeInstanceOf(HTMLElement)
    if (!(tooltipContent instanceof HTMLElement)) {
      throw new Error('Expected tooltip content element to be rendered')
    }
    expect(within(tooltipContent).getByText('Degraded')).toBeInTheDocument()
    expect(
      within(tooltipContent).getByText('Success rate 90.0%')
    ).toBeInTheDocument()
    expect(
      within(tooltipContent).queryByText(/First token|18\/20/)
    ).not.toBeInTheDocument()
  })

  test('shows No data and 5-minute range when hovering an empty aligned beat slot', async () => {
    const user = userEvent.setup()
    const start = 1_700_000_100
    const expectedGapRange = formatBeatTimeRange(start + 300, 300)

    const { container } = render(
      <NextMonitorCard
        monitor={makeMonitor({
          beats: [{ ts: start, status: BEAT_STATUS_UP, success_rate: 100 }],
        })}
        slots={2}
        windowStartTs={start}
        windowSeconds={300}
      />
    )

    const gap = container.querySelector('[data-slot="beat-gap"]')
    expect(gap).toBeInstanceOf(HTMLElement)
    if (!(gap instanceof HTMLElement)) {
      throw new Error('Expected beat gap element to be rendered')
    }
    await user.hover(gap)

    const tooltip = await screen.findByText(expectedGapRange)
    const tooltipContent = tooltip.closest('[data-slot="tooltip-content"]')
    expect(tooltipContent).toBeInstanceOf(HTMLElement)
    if (!(tooltipContent instanceof HTMLElement)) {
      throw new Error('Expected tooltip content element to be rendered')
    }
    expect(within(tooltipContent).getByText('No data')).toBeInTheDocument()
  })
})
