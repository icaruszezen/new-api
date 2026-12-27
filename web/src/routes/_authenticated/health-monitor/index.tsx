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
import { createFileRoute, redirect } from '@tanstack/react-router'
import z from 'zod'

import {
  HealthMonitor,
  type HealthMonitorSearchState,
} from '@/features/health-monitor'
import {
  ADMIN_PERMISSION_ACTIONS,
  ADMIN_PERMISSION_RESOURCES,
  hasPermission,
} from '@/lib/admin-permissions'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

const healthMonitorSearchSchema = z.object({
  window: z.enum(['1h', '6h', '24h', '7d']).optional().catch(undefined),
  group: z.string().optional().catch(undefined),
  model: z.string().optional().catch(undefined),
  tab: z.enum(['channels', 'models', 'errors']).optional().catch(undefined),
})

function HealthMonitorRouteComponent() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()

  const handleSearchChange = (patch: HealthMonitorSearchState) => {
    void navigate({
      search: (prev) => ({
        ...prev,
        ...patch,
      }),
      replace: true,
    })
  }

  return (
    <HealthMonitor search={search} onSearchChange={handleSearchChange} />
  )
}

export const Route = createFileRoute('/_authenticated/health-monitor/')({
  validateSearch: healthMonitorSearchSchema,
  beforeLoad: () => {
    const { auth } = useAuthStore.getState()

    if (
      !auth.user ||
      auth.user.role < ROLE.ADMIN ||
      !hasPermission(
        auth.user,
        ADMIN_PERMISSION_RESOURCES.CHANNEL,
        ADMIN_PERMISSION_ACTIONS.READ
      )
    ) {
      throw redirect({
        to: '/403',
      })
    }
  },
  component: HealthMonitorRouteComponent,
})
