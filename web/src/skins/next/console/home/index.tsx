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
import { useApiInfo } from '@/features/dashboard/hooks/use-status-data'
import { useStatus } from '@/hooks/use-status'

import { ConsoleSidebar } from './components/console-sidebar'
import { ConsoleEndpointChips } from './components/endpoint-chips'
import { ConsoleKeyManagement } from './components/key-management'
import { ConsoleStatsRow } from './components/stats-row'
import { useConsoleOverviewStats } from './hooks/use-console-overview-stats'

export function NextConsoleHome() {
  const stats = useConsoleOverviewStats()
  const apiInfo = useApiInfo()
  const { status } = useStatus()
  const docsLink =
    typeof status?.docs_link === 'string' && status.docs_link.trim()
      ? status.docs_link
      : undefined
  const serverAddress =
    typeof status?.server_address === 'string'
      ? status.server_address
      : undefined

  return (
    <div
      data-slot='next-console-home'
      data-next-console-home=''
      className='grid grid-cols-1 gap-5 pb-10 lg:grid-cols-[232px_minmax(0,1fr)] lg:items-stretch'
    >
      <ConsoleSidebar
        walletBalance={stats.walletBalance}
        runwayDescription={stats.runwayDescription}
        loading={stats.todayLoading}
        docsLink={docsLink}
      />
      <div className='flex min-w-0 flex-col gap-4'>
        <ConsoleStatsRow stats={stats} />
        <ConsoleEndpointChips items={apiInfo.items} />
        <ConsoleKeyManagement
          apiInfoItems={apiInfo.items}
          serverAddress={serverAddress}
        />
      </div>
    </div>
  )
}
