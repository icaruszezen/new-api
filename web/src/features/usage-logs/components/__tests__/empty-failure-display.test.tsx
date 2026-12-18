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
import { UsageLogsMobileList } from '../usage-logs-mobile-card'
import { UsageLogsProvider } from '../usage-logs-provider'

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: () => null,
}))

const { useCommonLogsColumns } = await import('../columns/common-logs-columns')

function buildLog(overrides: Partial<UsageLog>): UsageLog {
  return {
    id: 1,
    user_id: 1,
    created_at: 1_700_000_000,
    type: 5,
    content: 'status_code=502, upstream stream ended before response output',
    username: 'alice',
    token_name: 'default',
    model_name: 'gpt-5.1',
    quota: 0,
    prompt_tokens: 0,
    completion_tokens: 0,
    use_time: 1,
    is_stream: true,
    channel: 11,
    channel_name: 'primary-responses',
    token_id: 1,
    group: 'default',
    ip: '',
    other: '',
    request_id: 'req-empty-ui',
    upstream_request_id: '',
    ...overrides,
  }
}

function TimeStatusColumnHarness(props: { logs: UsageLog[] }) {
  const columns = useCommonLogsColumns(true)
  const timeColumn = columns.find(
    (col) => 'accessorKey' in col && col.accessorKey === 'created_at'
  )
  const table = useReactTable({
    data: props.logs,
    columns: timeColumn ? [timeColumn] : [],
    getCoreRowModel: getCoreRowModel(),
  })
  return (
    <div>
      {table.getRowModel().rows.map((row) => (
        <div key={row.id} data-testid={`row-${row.original.id}`}>
          {row.getVisibleCells().map((cell) => (
            <div key={cell.id}>
              {flexRender(cell.column.columnDef.cell, cell.getContext())}
            </div>
          ))}
        </div>
      ))}
    </div>
  )
}

function MobileListHarness(props: { logs: UsageLog[] }) {
  const columns = useCommonLogsColumns(true)
  const table = useReactTable({
    data: props.logs,
    columns,
    getCoreRowModel: getCoreRowModel(),
  })
  return <UsageLogsMobileList table={table} logCategory='common' />
}

describe('empty_failure usage logs display', () => {
  const sampleLogs: UsageLog[] = [
    buildLog({ id: 1, type: 5, other: '' }),
    buildLog({
      id: 2,
      type: 5,
      other: JSON.stringify({ empty_failure: true }),
    }),
    buildLog({
      id: 3,
      type: 2,
      other: JSON.stringify({ empty_failure: true }),
    }),
    buildLog({
      id: 4,
      type: 8,
      other: JSON.stringify({ empty_failure: true }),
    }),
  ]

  test('desktop time column renders No-output failure for type=5/2 and dual Retry Error + No-output failure for type=8', () => {
    render(
      <UsageLogsProvider>
        <TimeStatusColumnHarness logs={sampleLogs} />
      </UsageLogsProvider>
    )

    expect(screen.getByTestId('row-1')).toHaveTextContent('Error')
    expect(screen.getByTestId('row-1')).not.toHaveTextContent(
      'No-output failure'
    )

    expect(screen.getByTestId('row-2')).toHaveTextContent('No-output failure')
    expect(screen.getByTestId('row-2')).not.toHaveTextContent(/^.*Error$/)

    expect(screen.getByTestId('row-3')).toHaveTextContent('No-output failure')

    expect(screen.getByTestId('row-4')).toHaveTextContent('Retry Error')
    expect(screen.getByTestId('row-4')).toHaveTextContent('No-output failure')
  })

  test('mobile list labels empty_failure rows and keeps Retry Error distinguishable on type=8', () => {
    render(
      <UsageLogsProvider>
        <MobileListHarness logs={sampleLogs} />
      </UsageLogsProvider>
    )

    expect(screen.getAllByText('Error')).toHaveLength(1)
    expect(screen.getAllByText('Retry Error')).toHaveLength(1)
    expect(screen.getAllByText('No-output failure')).toHaveLength(2)
    expect(screen.getByText('· No-output failure')).toBeInTheDocument()
  })
})
