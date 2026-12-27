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
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'

import { HEALTH_STATUS_META } from '../constants'
import type { HealthStatus } from '../types'

export function HealthStatusDot(props: {
  status: HealthStatus
  className?: string
}) {
  const meta = HEALTH_STATUS_META[props.status] ?? HEALTH_STATUS_META.idle
  return (
    <span
      aria-hidden='true'
      className={cn(
        'inline-block size-2 shrink-0 rounded-full',
        meta.dotClass,
        props.className
      )}
    />
  )
}

export function HealthStatusBadge(props: {
  status: HealthStatus
  className?: string
}) {
  const { t } = useTranslation()
  const meta = HEALTH_STATUS_META[props.status] ?? HEALTH_STATUS_META.idle

  return (
    <Badge
      variant='outline'
      className={cn('gap-1.5 font-medium', meta.badgeClass, props.className)}
    >
      <span
        aria-hidden='true'
        className={cn('size-1.5 shrink-0 rounded-full', meta.dotClass)}
      />
      <span>{t(meta.labelKey)}</span>
    </Badge>
  )
}
