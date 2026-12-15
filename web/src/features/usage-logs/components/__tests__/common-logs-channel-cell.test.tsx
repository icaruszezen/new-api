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
import {
  flexRender,
  getCoreRowModel,
  useReactTable,
} from '@tanstack/react-table'
import { render, screen } from '@testing-library/react'
import { describe, expect, test, vi } from 'vitest'

import type { UsageLog } from '../../data/schema'
import { UsageLogsProvider } from '../usage-logs-provider'

// `@lobehub/icons` cannot be resolved under vitest: it pulls in
// `@lobehub/fluent-emoji`, whose ESM entry uses an unsupported directory
// import. Only the external icon boundary is stubbed; ChannelCell itself is real.
vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: () => null,
}))

const { useCommonLogsColumns } = await import('../columns/common-logs-columns')

function buildErrorLog(overrides: Partial<UsageLog>): UsageLog {
  return {
    id: 1,
    user_id: 1,
    created_at: 1_700_000_000,
    type: 5,
    content: 'status_code=500, no available channel',
    username: 'alice',
    token_name: 'default',
    model_name: 'gpt-4o',
    quota: 0,
    prompt_tokens: 0,
    completion_tokens: 0,
    use_time: 1,
    is_stream: false,
    channel: 0,
    channel_name: '',
    token_id: 1,
    group: 'default',
    ip: '',
    other: '',
    request_id: 'req-1',
    upstream_request_id: '',
    ...overrides,
  }
}

function ChannelCellHarness(props: { log: UsageLog }) {
  const columns = useCommonLogsColumns(true)
  const channelColumn = columns.find((col) => col.id === 'channel')
  const table = useReactTable({
    data: [props.log],
    columns: channelColumn ? [channelColumn] : [],
    getCoreRowModel: getCoreRowModel(),
  })
  const cell = table.getRowModel().rows[0]?.getVisibleCells()[0]
  if (!cell) return null
  return <>{flexRender(cell.column.columnDef.cell, cell.getContext())}</>
}

function renderChannelCell(log: UsageLog) {
  return render(
    <UsageLogsProvider>
      <ChannelCellHarness log={log} />
    </UsageLogsProvider>
  )
}

describe('common logs ChannelCell', () => {
  test('omits bogus #0 badge while preserving Retry Chain button when channel is 0 with retry history', () => {
    renderChannelCell(
      buildErrorLog({
        channel: 0,
        other: JSON.stringify({
          admin_info: {
            use_channel: ['41', '42'],
          },
        }),
      })
    )

    expect(screen.queryByText('#0')).not.toBeInTheDocument()
    expect(screen.getByText('-')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Retry Chain' })
    ).toBeInTheDocument()
  })

  test('renders muted dash without #0 badge when channel is 0 and no retry history exists', () => {
    renderChannelCell(buildErrorLog({ channel: 0, other: '' }))

    expect(screen.queryByText('#0')).not.toBeInTheDocument()
    expect(screen.getByText('-')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Retry Chain' })
    ).not.toBeInTheDocument()
  })

  test('renders channel badge and Retry Chain button when channel is positive', () => {
    renderChannelCell(
      buildErrorLog({
        channel: 41,
        channel_name: 'primary',
        other: JSON.stringify({
          admin_info: {
            use_channel: ['41', '42'],
          },
        }),
      })
    )

    expect(screen.getByText('#41')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Retry Chain' })
    ).toBeInTheDocument()
  })
})
