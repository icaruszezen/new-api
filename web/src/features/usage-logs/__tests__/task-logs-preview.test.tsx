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
import { describe, expect, test } from 'vitest'

import { useTaskLogsColumns } from '../components/columns/task-logs-columns'
import { TASK_ACTIONS } from '../constants'
import type { TaskLog } from '../types'

function TaskLogsPreviewHarness(props: { rows: TaskLog[] }) {
  const columns = useTaskLogsColumns(false)
  const table = useReactTable({
    data: props.rows,
    columns,
    getCoreRowModel: getCoreRowModel(),
  })

  return (
    <table>
      <tbody>
        {table.getRowModel().rows.map((row) => (
          <tr key={row.id}>
            {row.getVisibleCells().map((cell) => (
              <td key={cell.id}>
                {flexRender(cell.column.columnDef.cell, cell.getContext())}
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  )
}

describe('task-logs-columns video preview link', () => {
  test('shows video preview link when successful video task stores proxy URL in result_url with empty fail_reason', () => {
    const task: TaskLog = {
      id: 1,
      user_id: 1,
      platform: '61',
      task_id: 'task_od_preview_1',
      action: TASK_ACTIONS.TEXT_GENERATE,
      channel_id: 9,
      submit_time: 1734480000,
      finish_time: 1734480100,
      progress: '100%',
      status: 'SUCCESS',
      fail_reason: '',
      result_url:
        'https://site.example.com/v1/videos/task_od_preview_1/content',
    }

    render(<TaskLogsPreviewHarness rows={[task]} />)

    const link = screen.getByRole('link', { name: /Click to preview video/i })
    expect(link).toHaveAttribute('href', '/v1/videos/task_od_preview_1/content')
  })

  test('shows video preview link when result_url is a relative proxy path (empty ServerAddress)', () => {
    const task: TaskLog = {
      id: 2,
      user_id: 1,
      platform: '61',
      task_id: 'task_od_rel_1',
      action: TASK_ACTIONS.TEXT_GENERATE,
      channel_id: 9,
      submit_time: 1734480000,
      finish_time: 1734480100,
      progress: '100%',
      status: 'SUCCESS',
      fail_reason: '',
      result_url: '/v1/videos/task_od_rel_1/content',
    }

    render(<TaskLogsPreviewHarness rows={[task]} />)

    const link = screen.getByRole('link', { name: /Click to preview video/i })
    expect(link).toHaveAttribute('href', '/v1/videos/task_od_rel_1/content')
  })
})
