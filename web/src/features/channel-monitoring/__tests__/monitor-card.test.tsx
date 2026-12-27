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
import { describe, expect, test, vi } from 'vitest'

import { BEAT_STATUS_UP, type MonitorView } from '../types'

// `@lobehub/icons` cannot be resolved under vitest: it pulls in
// `@lobehub/fluent-emoji`, whose ESM entry uses an unsupported directory
// import. Only the external icon boundary is stubbed; the card itself is real.
vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: (iconName?: string | null) =>
    iconName ? <span data-testid={`monitor-icon-${iconName}`} /> : null,
}))

const { MonitorCard } = await import('../components/monitor-card')

function monitor(overrides: Partial<MonitorView> = {}): MonitorView {
  return {
    id: 'm1',
    name: 'ChatGPT-Pro',
    icon: 'OpenAI',
    status: 'up',
    avg_ttft_ms: 3201,
    uptime: 91.1543,
    cache_rate: 83.5,
    beats: [{ ts: 1_700_000_100, status: BEAT_STATUS_UP, success_rate: 100 }],
    ...overrides,
  }
}

function renderCard(
  overrides: Partial<MonitorView> = {},
  extras: {
    slots?: number
    showCacheRate?: boolean
    countdown?: number
  } = {}
) {
  return render(
    <MonitorCard
      monitor={monitor(overrides)}
      slots={extras.slots ?? 12}
      showCacheRate={extras.showCacheRate}
      countdown={extras.countdown}
    />
  )
}

describe('MonitorCard', () => {
  test('shows only first-token latency in a single-column row when cache rate display is disabled', () => {
    renderCard({}, { showCacheRate: false })

    expect(screen.getByText('ChatGPT-Pro')).toBeInTheDocument()
    expect(screen.getByText('First token')).toBeInTheDocument()
    expect(screen.getByText('3201')).toBeInTheDocument()
    expect(screen.queryByText('Endpoint ping')).not.toBeInTheDocument()
    expect(screen.queryByText('Cache rate')).not.toBeInTheDocument()

    const metricRow = screen.getByText('First token').closest('.grid')
    expect(metricRow).toHaveClass('grid-cols-1')
    expect(metricRow?.childElementCount).toBe(1)
  })

  test('shows first token and cache rate side by side when cache rate display is enabled', () => {
    renderCard({ cache_rate: 83.46 }, { showCacheRate: true })

    expect(screen.getByText('First token')).toBeInTheDocument()
    expect(screen.getByText('Cache rate')).toBeInTheDocument()
    expect(screen.getByText('83.5')).toBeInTheDocument()
    expect(screen.getByText('%')).toBeInTheDocument()
    expect(screen.queryByText('Endpoint ping')).not.toBeInTheDocument()

    const metricRow = screen.getByText('First token').closest('.grid')
    expect(metricRow).toHaveClass('grid-cols-2')
    expect(metricRow?.childElementCount).toBe(2)
  })

  test('renders uptime with two decimals so small regressions stay visible', () => {
    renderCard({ uptime: 91.1543 })

    expect(screen.getByText('91.15%')).toBeInTheDocument()
  })

  test('paints the success rate with emerald >=98%, continuous HSL in (0%,98%), and red at 0%', () => {
    const { rerender } = renderCard({ uptime: 0 })
    expect(screen.getByText('0.00%')).toHaveClass('text-red-600')

    rerender(<MonitorCard monitor={monitor({ uptime: 49 })} slots={12} />)
    expect(screen.getByText('49.00%')).toHaveStyle({ '--uptime-hue': '55' })

    rerender(<MonitorCard monitor={monitor({ uptime: 97.9 })} slots={12} />)
    expect(screen.getByText('97.90%')).toHaveStyle({ '--uptime-hue': '89.9' })

    rerender(<MonitorCard monitor={monitor({ uptime: 98 })} slots={12} />)
    expect(screen.getByText('98.00%')).toHaveClass('text-emerald-600')

    rerender(<MonitorCard monitor={monitor({ uptime: null })} slots={12} />)
    const fallback = screen.getByText('Success rate').parentElement
      ?.lastElementChild
    expect(fallback).toHaveClass('text-muted-foreground')
  })

  test('labels success rate separately and puts the trend caption on the beat bar', () => {
    renderCard({}, { slots: 12 })

    expect(screen.getByText('Success rate')).toBeInTheDocument()
    expect(screen.getByText('Availability trend')).toBeInTheDocument()
  })

  test('shows the refresh countdown next to the trend caption when provided', () => {
    renderCard({}, { countdown: 3 })

    const caption = screen.getByText('Availability trend')
    const countdown = screen.getByText('Refreshing in 3s')
    expect(countdown.parentElement).toBe(caption.parentElement)
  })

  test('keeps the avatar circular and the name truncating', () => {
    renderCard()

    const avatarIcon = screen.getAllByTestId('monitor-icon-OpenAI')[0]
    expect(avatarIcon.parentElement).toHaveClass('size-10')
    expect(avatarIcon.parentElement).toHaveClass('rounded-full')
    expect(screen.getByText('ChatGPT-Pro')).toHaveClass('truncate')

    const caption = screen.getByText('Availability trend')
    const bar = screen.getByRole('img')
    const follows =
      caption.compareDocumentPosition(bar) & Node.DOCUMENT_POSITION_FOLLOWING
    expect(follows).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
  })

  test('falls back to a dash for metrics that have no measurement yet', () => {
    renderCard(
      { avg_ttft_ms: 0, uptime: null, cache_rate: null },
      { showCacheRate: true }
    )

    // Three placeholders: first token, cache rate and success rate.
    expect(screen.getAllByText('--')).toHaveLength(3)
  })

  test('shows 0.00% when every recorded sample failed', () => {
    renderCard({ uptime: 0, status: 'down' })

    expect(screen.getByText('0.00%')).toBeInTheDocument()
    expect(screen.queryByText('--')).not.toBeInTheDocument()
  })

  test.each([
    ['up' as const, 'Normal'],
    ['degraded' as const, 'Degraded'],
    ['down' as const, 'Abnormal'],
    ['unknown' as const, 'No data'],
  ])('maps the %s status to the %s badge', (status, label) => {
    renderCard({ status })

    expect(screen.getByText(label)).toBeInTheDocument()
  })
})
