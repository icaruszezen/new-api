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
import { getCoreRowModel, useReactTable } from '@tanstack/react-table'
import { render, screen } from '@testing-library/react'
import { describe, expect, test, vi } from 'vitest'

import {
  CHANNEL_STATUS,
  CHANNEL_TYPE_OPEN_DESIGN,
  OD_HUB_MANAGED_TAG,
} from '../../constants'
import { channelSchema, type Channel } from '../../types'
import { ChannelCard } from '../channel-card'
import { useChannelsColumns } from '../channels-columns'
import { ChannelsProvider } from '../channels-provider'

vi.mock('@tanstack/react-router', () => ({
  Link: ({
    children,
    to,
    ...rest
  }: {
    children?: React.ReactNode
    to?: string
  }) => (
    <a href={to ?? ''} {...rest}>
      {children}
    </a>
  ),
}))

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: () => null,
}))

function ChannelCardHarness(props: { channel: Channel }) {
  const table = useReactTable({
    data: [props.channel],
    columns: useChannelsColumns({ enableSelection: false }),
    getCoreRowModel: getCoreRowModel(),
  })
  const row = table.getRowModel().rows[0]
  if (!row) return null
  return <ChannelCard row={row} isSelected={false} />
}

describe('ChannelCard OD-managed channel status badge', () => {
  test.each([
    { status: CHANNEL_STATUS.ENABLED, label: 'Enabled' },
    { status: CHANNEL_STATUS.MANUAL_DISABLED, label: 'Disabled' },
  ])(
    'displays $label status badge on OD-managed channel card even though power toggle is hidden',
    ({ status, label }) => {
      const channelItem = channelSchema.parse({
        id: 61,
        type: CHANNEL_TYPE_OPEN_DESIGN,
        tag: OD_HUB_MANAGED_TAG,
        key: '',
        name: '[OD 托管] OpenDesign Hub',
        status,
        group: 'default',
        models: 'kling-4.5-preview',
        created_time: 1,
        test_time: 0,
        response_time: 0,
        balance_updated_time: 0,
      })
      const queryClient = new QueryClient()

      render(
        <QueryClientProvider client={queryClient}>
          <ChannelsProvider>
            <ChannelCardHarness channel={channelItem} />
          </ChannelsProvider>
        </QueryClientProvider>
      )

      expect(screen.getByText(label)).toBeInTheDocument()
      expect(
        screen.getByRole('button', { name: /Go to OD Config/i })
      ).toHaveAttribute('href', '/od-config')
    }
  )
})
