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
import { beforeEach, describe, expect, test, vi } from 'vitest'

const getMock = vi.hoisted(() => vi.fn())

vi.mock('@/lib/api', () => ({
  api: {
    get: getMock,
  },
}))

const {
  getHealthMonitorDetail,
  getHealthMonitorOverview,
  getHealthMonitorRecentErrors,
} = await import('../api')

describe('health-monitor api client', () => {
  beforeEach(() => {
    getMock.mockReset()
  })

  test('throws when backend responds with success=false so React Query enters error state', async () => {
    getMock.mockResolvedValue({
      data: { success: false, message: 'invalid window parameter' },
    })

    await expect(
      getHealthMonitorOverview({
        window: '24h',
        includeIgnored: false,
        excludeUncached: false,
      })
    ).rejects.toThrow('invalid window parameter')
  })

  test('forwards error_kind parameter only when filtered away from all', async () => {
    getMock.mockResolvedValue({
      data: { success: true, message: '', data: { items: [] } },
    })

    await getHealthMonitorDetail({
      window: '1h',
      group: 'vip',
      errorKind: 'final',
      includeIgnored: false,
      excludeUncached: false,
    })

    expect(getMock).toHaveBeenLastCalledWith('/api/health-monitor/detail', {
      params: {
        window: '1h',
        group: 'vip',
        error_kind: 'final',
        include_ignored: 'false',
        exclude_uncached: 'false',
      },
    })

    await getHealthMonitorRecentErrors({
      window: '1h',
      errorKind: 'all',
      includeIgnored: true,
      limit: 15,
    })

    expect(getMock).toHaveBeenLastCalledWith(
      '/api/health-monitor/recent-errors',
      {
        params: {
          window: '1h',
          include_ignored: 'true',
          limit: '15',
        },
      }
    )
  })
})
