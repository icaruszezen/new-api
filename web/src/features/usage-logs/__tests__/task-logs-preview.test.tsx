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
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { AxiosHeaders, type AxiosResponse } from 'axios'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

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

function makeBlobResponse(
  bytes = 'fake-mp4-bytes',
  contentType = 'video/mp4'
): AxiosResponse<Blob> {
  return {
    data: new Blob([bytes], { type: contentType }),
    status: 200,
    statusText: 'OK',
    headers: { 'content-type': contentType },
    config: { headers: new AxiosHeaders() },
  }
}

describe('task-logs-columns video preview modal and platform label', () => {
  beforeEach(() => {
    vi.stubGlobal('URL', {
      ...URL,
      createObjectURL: vi.fn(() => 'blob:http://localhost/video-preview-mock'),
      revokeObjectURL: vi.fn(),
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  test('renders OpenDesign platform label for numeric channel type 61 and opens authenticated video preview modal', async () => {
    const getSpy = vi
      .spyOn(api, 'get')
      .mockResolvedValueOnce(makeBlobResponse())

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

    expect(screen.getByText(/OpenDesign/)).toBeInTheDocument()
    expect(screen.queryByText(/^61/)).not.toBeInTheDocument()

    const previewBtn = screen.getByRole('button', {
      name: /Click to preview video/i,
    })
    fireEvent.click(previewBtn)

    await waitFor(() => {
      expect(getSpy).toHaveBeenCalledWith(
        '/v1/videos/task_od_preview_1/content',
        expect.objectContaining({
          responseType: 'blob',
          skipErrorHandler: true,
          disableDuplicate: true,
        })
      )
    })

    await waitFor(() => {
      const downloadLink = screen.getByRole('link', { name: /Download/i })
      expect(downloadLink).toHaveAttribute(
        'href',
        'blob:http://localhost/video-preview-mock'
      )
      expect(downloadLink).toHaveAttribute('download', 'task_od_preview_1.mp4')
    })
  })

  test('shows preview button when result_url is a relative proxy path and displays server error with Retry on failure', async () => {
    const errBlob = new Blob(
      [
        JSON.stringify({
          error: { message: 'request blocked: private IP (Fetch Settings)' },
        }),
      ],
      { type: 'application/json' }
    )
    const getSpy = vi
      .spyOn(api, 'get')
      .mockRejectedValueOnce({ response: { status: 403, data: errBlob } })
      .mockResolvedValueOnce(makeBlobResponse())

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

    fireEvent.click(
      screen.getByRole('button', { name: /Click to preview video/i })
    )

    await waitFor(() => {
      expect(
        screen.getByText(/request blocked: private IP \(Fetch Settings\)/i)
      ).toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('button', { name: /Retry/i }))

    await waitFor(() => {
      expect(getSpy).toHaveBeenCalledTimes(2)
      expect(
        screen.getByRole('link', { name: /Download/i })
      ).toBeInTheDocument()
    })
  })

  test('does not treat protocol-relative result_url or non-URL http text as previewable video URL', () => {
    const rows: TaskLog[] = [
      {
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
      },
      {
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
      },
      {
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
      },
      {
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
      },
      {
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
      },
    ]

    render(<TaskLogsPreviewHarness rows={rows} />)

    expect(
      screen.queryByRole('button', { name: /Click to preview video/i })
    ).not.toBeInTheDocument()
  })

  test('URI-component encodes trimmed task_id when requesting video preview and skips empty or whitespace task_id', async () => {
    const getSpy = vi
      .spyOn(api, 'get')
      .mockResolvedValueOnce(makeBlobResponse())

    const rows: TaskLog[] = [
      {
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
      },
      {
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
      },
      {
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
      },
    ]

    render(<TaskLogsPreviewHarness rows={rows} />)

    const buttons = screen.getAllByRole('button', {
      name: /Click to preview video/i,
    })
    expect(buttons).toHaveLength(1)
    fireEvent.click(buttons[0])

    await waitFor(() => {
      expect(getSpy).toHaveBeenCalledWith(
        '/v1/videos/task%2Fwith%3Fquery%3D1%23frag/content',
        expect.objectContaining({ responseType: 'blob' })
      )
    })
  })
})
