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
import { describe, expect, test } from 'vitest'

import { TooltipProvider } from '@/components/ui/tooltip'

import { BeatBar } from '../components/beat-bar'
import { formatBeatTimeRange } from '../lib/monitor-colors'
import {
  BEAT_STATUS_DOWN,
  BEAT_STATUS_SLOW,
  BEAT_STATUS_UP,
  type Beat,
} from '../types'

function beat(ts: number, status: number, successRate?: number): Beat {
  return { ts, status, success_rate: successRate }
}

function renderedSlots() {
  return [...screen.getByRole('img').children] as HTMLElement[]
}

function slotTrigger(slot: HTMLElement) {
  return (
    slot.querySelector<HTMLElement>('[data-slot="tooltip-trigger"]') ?? slot
  )
}

describe('BeatBar', () => {
  test('pads missing history so short series keep the full bar width', () => {
    render(<BeatBar beats={[beat(10, BEAT_STATUS_UP)]} slots={5} />)

    const rendered = renderedSlots()
    expect(rendered).toHaveLength(5)
    expect(rendered.slice(0, 4).every((el) => el.ariaHidden === 'true')).toBe(
      true
    )
  })

  test('aligns 12 five-minute slots across 1 hour with interior empty gaps', () => {
    const start = 1_700_000_100
    render(
      <TooltipProvider delay={0}>
        <BeatBar
          beats={[
            beat(start, BEAT_STATUS_UP, 100),
            beat(start + 600, BEAT_STATUS_DOWN, 0),
          ]}
          slots={4}
          windowStartTs={start}
          windowSeconds={300}
        />
      </TooltipProvider>
    )

    const rendered = renderedSlots()
    expect(rendered).toHaveLength(4)
    expect(rendered[0].querySelector('[data-slot="beat-gap"]')).toBeNull()
    expect(rendered[1].querySelector('[data-slot="beat-gap"]')).not.toBeNull()
    expect(rendered[2].querySelector('[data-slot="beat-gap"]')).toBeNull()
    expect(rendered[3].querySelector('[data-slot="beat-gap"]')).not.toBeNull()
  })

  test('reveals No data and 5-minute time range when hovering an aligned empty slot', async () => {
    const user = userEvent.setup()
    const start = 1_700_000_100
    const expectedGapRange = formatBeatTimeRange(start + 300, 300)
    render(
      <TooltipProvider delay={0}>
        <BeatBar
          beats={[beat(start, BEAT_STATUS_UP, 100)]}
          slots={2}
          windowStartTs={start}
          windowSeconds={300}
        />
      </TooltipProvider>
    )

    const rendered = renderedSlots()
    await user.hover(slotTrigger(rendered[1]))

    expect(await screen.findByText('No data')).toBeInTheDocument()
    expect(screen.getByText(expectedGapRange)).toBeInTheDocument()
  })

  test('colours each slot by window success rate', () => {
    render(
      <BeatBar
        beats={[
          beat(10, BEAT_STATUS_UP, 100),
          beat(15, BEAT_STATUS_UP, 98),
          beat(20, BEAT_STATUS_SLOW, 97.9),
          beat(25, BEAT_STATUS_SLOW, 10),
          beat(30, BEAT_STATUS_DOWN, 0),
        ]}
        slots={5}
      />
    )

    const rendered = renderedSlots()
    expect(slotTrigger(rendered[0])).toHaveStyle({
      backgroundColor: 'rgb(22, 163, 74)',
    })
    expect(slotTrigger(rendered[1])).toHaveStyle({
      backgroundColor: 'rgb(34, 197, 94)',
    })
    expect(slotTrigger(rendered[2])).toHaveStyle({
      backgroundColor: 'rgb(250, 204, 21)',
    })
    expect(slotTrigger(rendered[3])).toHaveStyle({
      backgroundColor: 'rgb(234, 88, 12)',
    })
    expect(slotTrigger(rendered[4])).toHaveStyle({
      backgroundColor: 'rgb(239, 67, 67)',
    })
  })

  test('encodes representative status as bar height', () => {
    render(
      <BeatBar
        beats={[
          beat(10, BEAT_STATUS_UP),
          beat(20, BEAT_STATUS_SLOW),
          beat(30, BEAT_STATUS_DOWN),
        ]}
        slots={3}
      />
    )

    const rendered = renderedSlots()
    expect(slotTrigger(rendered[0])).toHaveStyle({ height: '100%' })
    expect(slotTrigger(rendered[1])).toHaveStyle({ height: '65%' })
    expect(slotTrigger(rendered[2])).toHaveStyle({ height: '35%' })
  })

  test('lays every slot on an equal flex track so filled and empty cells stay the same width', () => {
    render(<BeatBar beats={[beat(10, BEAT_STATUS_UP)]} slots={5} />)

    expect(screen.getByRole('img')).toHaveClass('flex')
    expect(screen.getByRole('img')).toHaveClass('items-end')
    expect(
      renderedSlots().every((slot) => slot.className.includes('min-w-0'))
    ).toBe(true)
    expect(
      renderedSlots().every((slot) => slot.className.includes('flex-1'))
    ).toBe(true)
  })

  test('renders 1h ago and Now axis labels', () => {
    render(<BeatBar beats={[]} slots={12} />)

    expect(screen.getByText('1h ago')).toBeInTheDocument()
    expect(screen.getByText('Now')).toBeInTheDocument()
  })

  test('renders an all-empty bar when there is no history at all', () => {
    render(<BeatBar beats={[]} slots={4} />)

    const rendered = renderedSlots()
    expect(rendered).toHaveLength(4)
    expect(rendered.every((el) => el.ariaHidden === 'true')).toBe(true)
  })

  test('reveals 5-minute time range, status and success rate on hover without first token latency', async () => {
    const user = userEvent.setup()
    const ts = 1_700_000_100
    const expectedRange = formatBeatTimeRange(ts, 300)
    render(
      <TooltipProvider delay={0}>
        <BeatBar
          beats={[beat(ts, BEAT_STATUS_SLOW, 85.5)]}
          slots={1}
          windowStartTs={ts}
          windowSeconds={300}
        />
      </TooltipProvider>
    )

    await user.hover(slotTrigger(renderedSlots()[0]))

    expect(await screen.findByText('Degraded')).toBeInTheDocument()
    expect(screen.getByText(expectedRange)).toBeInTheDocument()
    expect(screen.getByText('Success rate 85.5%')).toBeInTheDocument()
    expect(screen.queryByText(/First token/i)).not.toBeInTheDocument()
  })

  test('keeps hover details off the page-muted colour so they stay readable', async () => {
    const user = userEvent.setup()
    render(
      <TooltipProvider delay={0}>
        <BeatBar beats={[beat(1_700_000_100, BEAT_STATUS_UP, 100)]} slots={1} />
      </TooltipProvider>
    )

    await user.hover(slotTrigger(renderedSlots()[0]))

    const tooltip = (await screen.findByText('Normal')).closest(
      '[data-slot="tooltip-content"]'
    )

    expect(tooltip).not.toBeNull()
    expect(tooltip?.outerHTML).not.toContain('text-muted-foreground')
  })
})
