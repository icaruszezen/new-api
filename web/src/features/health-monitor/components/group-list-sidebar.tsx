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
import { Globe, Search } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

import { GROUP_FILTER_OPTIONS } from '../constants'
import {
  formatCompactNumber,
  formatPercent,
  getRateToneClass,
} from '../lib/format'
import type { GroupFilterMode, GroupHealthItem, MetricSummary } from '../types'
import { HealthStatusDot } from './health-status-badge'

export function GroupListSidebar(props: {
  groups: GroupHealthItem[]
  globalSummary?: MetricSummary
  selectedGroup: string
  search: string
  filterMode: GroupFilterMode
  loading: boolean
  onSelectGroup: (group: string) => void
  onSearchChange: (value: string) => void
  onFilterModeChange: (mode: GroupFilterMode) => void
}) {
  const { t } = useTranslation()

  const filteredGroups = useMemo(() => {
    const query = props.search.trim().toLowerCase()
    return props.groups.filter((item) => {
      if (props.filterMode === 'active' && item.total_count <= 0) {
        return false
      }
      if (
        props.filterMode === 'abnormal' &&
        item.health_status !== 'critical' &&
        item.health_status !== 'degraded'
      ) {
        return false
      }
      if (query && !item.group.toLowerCase().includes(query)) {
        return false
      }
      return true
    })
  }, [props.groups, props.search, props.filterMode])

  const abnormalCount = useMemo(
    () =>
      props.groups.filter(
        (g) => g.health_status === 'critical' || g.health_status === 'degraded'
      ).length,
    [props.groups]
  )

  let listBody = null
  if (props.loading && props.groups.length === 0) {
    listBody = (
      <div className='space-y-2 p-1'>
        {[1, 2, 3, 4, 5].map((idx) => (
          <Skeleton key={idx} className='h-14 w-full rounded-lg' />
        ))}
      </div>
    )
  } else if (filteredGroups.length === 0) {
    listBody = (
      <div className='text-muted-foreground py-8 text-center text-xs'>
        {t('No matching groups')}
      </div>
    )
  } else {
    listBody = filteredGroups.map((item) => {
      const selected = props.selectedGroup === item.group
      return (
        <button
          key={item.group}
          type='button'
          aria-current={selected ? 'true' : undefined}
          onClick={() => props.onSelectGroup(item.group)}
          className={cn(
            'flex w-full flex-col gap-1 rounded-lg px-2.5 py-2 text-left transition-colors',
            selected
              ? 'bg-primary/10 ring-primary/30 ring-1'
              : 'hover:bg-muted/70'
          )}
        >
          <div className='flex items-center justify-between gap-2'>
            <div className='flex min-w-0 items-center gap-2'>
              <HealthStatusDot status={item.health_status} />
              <span className='truncate text-xs font-semibold'>
                {item.group}
              </span>
            </div>
            <span
              className={cn(
                'shrink-0 text-xs font-semibold tabular-nums',
                getRateToneClass(item.success_rate, 'success')
              )}
            >
              {formatPercent(item.success_rate)}
            </span>
          </div>

          <div className='text-muted-foreground flex items-center justify-between gap-2 text-[11px] tabular-nums'>
            <span>
              {formatCompactNumber(item.total_count)} {t('reqs')} ·{' '}
              {item.enabled_channel_count}/{item.total_channel_count} {t('ch')}
            </span>
            <div className='flex items-center gap-1.5'>
              {item.error_count > 0 && (
                <span className='text-rose-600 dark:text-rose-400'>
                  {formatCompactNumber(item.error_count)} {t('err')}
                </span>
              )}
              {item.retry_rate != null && item.retry_rate > 0 && (
                <span className='text-amber-600 dark:text-amber-400'>
                  R {formatPercent(item.retry_rate)}
                </span>
              )}
            </div>
          </div>
        </button>
      )
    })
  }

  return (
    <aside
      aria-label={t('Group health list')}
      data-slot='health-group-sidebar'
      className='bg-card flex flex-col overflow-hidden rounded-xl border shadow-xs lg:h-[calc(100vh-17.5rem)] lg:min-h-[520px]'
    >
      <div className='space-y-2.5 border-b p-3'>
        <div className='flex items-center justify-between gap-2'>
          <span className='text-sm font-semibold'>{t('Groups')}</span>
          <div className='flex items-center gap-1.5'>
            {abnormalCount > 0 && (
              <Badge
                variant='outline'
                className='border-rose-500/30 bg-rose-500/10 text-rose-700 dark:text-rose-400'
              >
                {abnormalCount} {t('Abnormal')}
              </Badge>
            )}
            <Badge variant='secondary'>{props.groups.length}</Badge>
          </div>
        </div>

        <div className='relative'>
          <Search
            className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
            aria-hidden='true'
          />
          <Input
            value={props.search}
            onChange={(e) => props.onSearchChange(e.target.value)}
            placeholder={t('Search groups...')}
            aria-label={t('Search groups...')}
            className='h-8 pl-8 text-xs'
          />
        </div>

        <div
          role='group'
          aria-label={t('Filter groups')}
          className='bg-muted grid grid-cols-3 gap-1 rounded-lg p-0.5'
        >
          {GROUP_FILTER_OPTIONS.map((option) => {
            const active = props.filterMode === option.value
            return (
              <button
                key={option.value}
                type='button'
                aria-pressed={active}
                onClick={() => props.onFilterModeChange(option.value)}
                className={cn(
                  'rounded-md px-2 py-1 text-[11px] font-medium transition-colors',
                  active
                    ? 'bg-background text-foreground shadow-xs'
                    : 'text-muted-foreground hover:text-foreground'
                )}
              >
                {t(option.labelKey)}
              </button>
            )
          })}
        </div>
      </div>

      {/* Pinned Global Overview Entry */}
      <div className='border-b p-2'>
        <button
          type='button'
          aria-current={props.selectedGroup === '' ? 'true' : undefined}
          onClick={() => props.onSelectGroup('')}
          className={cn(
            'flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left transition-colors',
            props.selectedGroup === ''
              ? 'bg-primary/10 text-foreground ring-primary/30 ring-1'
              : 'hover:bg-muted/70 text-foreground'
          )}
        >
          <div className='flex min-w-0 items-center gap-2'>
            <Globe
              className='text-primary size-4 shrink-0'
              aria-hidden='true'
            />
            <div className='min-w-0'>
              <div className='truncate text-xs font-semibold'>
                {t('All groups overview')}
              </div>
              <div className='text-muted-foreground text-[11px] tabular-nums'>
                {formatCompactNumber(props.globalSummary?.total_count ?? 0)}{' '}
                {t('reqs')}
              </div>
            </div>
          </div>
          <div className='shrink-0 text-right'>
            <div
              className={cn(
                'text-xs font-semibold tabular-nums',
                getRateToneClass(props.globalSummary?.success_rate, 'success')
              )}
            >
              {formatPercent(props.globalSummary?.success_rate)}
            </div>
          </div>
        </button>
      </div>

      <ScrollArea className='max-h-72 flex-1 lg:max-h-none'>
        <div className='space-y-1 p-2'>{listBody}</div>
      </ScrollArea>
    </aside>
  )
}
