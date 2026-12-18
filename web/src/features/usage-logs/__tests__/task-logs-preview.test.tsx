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

  test('does not treat protocol-relative result_url or non-URL http text as previewable video URL', () => {
    const protocolRelativeTask: TaskLog = {
      id: 3,
      user_id: 1,
      platform: '61',
      task_id: 'task_od_proto_rel',
      action: TASK_ACTIONS.TEXT_GENERATE,
      channel_id: 9,
      submit_time: 1734480000,
      finish_time: 1734480100,
      progress: '100%',
      status: 'SUCCESS',
      fail_reason: '',
      result_url: '//evil.example.com/v1/videos/task_od_proto_rel/content',
    }

    const nonUrlHttpTask: TaskLog = {
      id: 4,
      user_id: 1,
      platform: '61',
      task_id: 'task_od_http_text',
      action: TASK_ACTIONS.TEXT_GENERATE,
      channel_id: 9,
      submit_time: 1734480000,
      finish_time: 1734480100,
      progress: '100%',
      status: 'SUCCESS',
      fail_reason: 'http timeout',
      result_url: 'http-not-a-url',
    }

    const bareSlashTask: TaskLog = {
      id: 7,
      user_id: 1,
      platform: '61',
      task_id: 'task_od_bare_slash',
      action: TASK_ACTIONS.TEXT_GENERATE,
      channel_id: 9,
      submit_time: 1734480000,
      finish_time: 1734480100,
      progress: '100%',
      status: 'SUCCESS',
      fail_reason: '',
      result_url: '/',
    }

    const backslashRelativeTask: TaskLog = {
      id: 8,
      user_id: 1,
      platform: '61',
      task_id: 'task_od_backslash',
      action: TASK_ACTIONS.TEXT_GENERATE,
      channel_id: 9,
      submit_time: 1734480000,
      finish_time: 1734480100,
      progress: '100%',
      status: 'SUCCESS',
      fail_reason: '',
      result_url: '/\\evil.example.com/v1/videos/x/content',
    }

    const hostlessSchemeTask: TaskLog = {
      id: 9,
      user_id: 1,
      platform: '61',
      task_id: 'task_od_hostless',
      action: TASK_ACTIONS.TEXT_GENERATE,
      channel_id: 9,
      submit_time: 1734480000,
      finish_time: 1734480100,
      progress: '100%',
      status: 'SUCCESS',
      fail_reason: '',
      result_url: 'https://',
    }

    render(
      <TaskLogsPreviewHarness
        rows={[
          protocolRelativeTask,
          nonUrlHttpTask,
          bareSlashTask,
          backslashRelativeTask,
          hostlessSchemeTask,
        ]}
      />
    )

    expect(
      screen.queryByRole('link', { name: /Click to preview video/i })
    ).not.toBeInTheDocument()
  })

  test('URI-component encodes trimmed task_id in video preview href and skips empty or whitespace task_id', () => {
    const specialIdTask: TaskLog = {
      id: 5,
      user_id: 1,
      platform: '61',
      task_id: ' task/with?query=1#frag ',
      action: TASK_ACTIONS.GENERATE,
      channel_id: 9,
      submit_time: 1734480000,
      finish_time: 1734480100,
      progress: '100%',
      status: 'SUCCESS',
      fail_reason: '',
      result_url: '/v1/videos/encoded/content',
    }

    const emptyIdTask: TaskLog = {
      id: 6,
      user_id: 1,
      platform: '61',
      task_id: '',
      action: TASK_ACTIONS.GENERATE,
      channel_id: 9,
      submit_time: 1734480000,
      finish_time: 1734480100,
      progress: '100%',
      status: 'SUCCESS',
      fail_reason: '',
      result_url: 'https://site.example.com/v1/videos/empty/content',
    }

    const whitespaceIdTask: TaskLog = {
      id: 10,
      user_id: 1,
      platform: '61',
      task_id: '   ',
      action: TASK_ACTIONS.GENERATE,
      channel_id: 9,
      submit_time: 1734480000,
      finish_time: 1734480100,
      progress: '100%',
      status: 'SUCCESS',
      fail_reason: '',
      result_url: '/v1/videos/whitespace/content',
    }

    render(
      <TaskLogsPreviewHarness
        rows={[specialIdTask, emptyIdTask, whitespaceIdTask]}
      />
    )

    const links = screen.getAllByRole('link', {
      name: /Click to preview video/i,
    })
    expect(links).toHaveLength(1)
    expect(links[0]).toHaveAttribute(
      'href',
      '/v1/videos/task%2Fwith%3Fquery%3D1%23frag/content'
    )
  })
})
