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
  type Row,
  type Table as TanstackTable,
} from '@tanstack/react-table'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DISABLED_ROW_DESKTOP, useDataTable } from '@/components/data-table'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Progress } from '@/components/ui/progress'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { ApiKeyTimestampCell } from '@/features/keys/components/api-key-timestamp-cell'
import {
  useApiKeysColumns,
  useGroupRatios,
} from '@/features/keys/components/api-keys-columns'
import { ApiKeysMobileList } from '@/features/keys/components/api-keys-mobile-list'
import { useApiKeys } from '@/features/keys/components/api-keys-provider'
import { DataTableRowActions } from '@/features/keys/components/data-table-row-actions'
import {
  API_KEY_STATUSES,
  isDisabledApiKeyRow,
} from '@/features/keys/constants'
import type { ApiKey } from '@/features/keys/types'
import { useMediaQuery } from '@/hooks'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuota } from '@/lib/format'
import { cn } from '@/lib/utils'

import { ConsoleKeyGroupCell } from './key-group-cell'

type ConsoleKeyListProps = {
  isLoading: boolean
  keys: ApiKey[]
}

const STATUS_PILL_STYLES: Record<string, string> = {
  success:
    'bg-emerald-500/12 text-emerald-700 dark:bg-emerald-400/15 dark:text-emerald-300',
  warning:
    'bg-amber-500/12 text-amber-700 dark:bg-amber-400/15 dark:text-amber-300',
  danger: 'bg-rose-500/12 text-rose-700 dark:bg-rose-400/15 dark:text-rose-300',
  neutral:
    'bg-slate-500/12 text-slate-600 dark:bg-white/[0.08] dark:text-slate-300',
}

function ConsoleStatusPill(props: { status: number }) {
  const { t } = useTranslation()
  const statusConfig = API_KEY_STATUSES[props.status]
  if (!statusConfig) return null

  const toneClass =
    STATUS_PILL_STYLES[statusConfig.variant ?? 'neutral'] ??
    STATUS_PILL_STYLES.neutral

  return (
    <span
      data-slot='console-key-status-pill'
      className={cn(
        'inline-flex items-center rounded-[6px] px-2 py-0.5 text-xs font-medium whitespace-nowrap',
        toneClass
      )}
    >
      {t(statusConfig.label)}
    </span>
  )
}

function getQuotaProgressColor(percentage: number): string {
  if (percentage <= 10) return '[&_[data-slot=progress-indicator]]:bg-rose-500'
  if (percentage <= 30) return '[&_[data-slot=progress-indicator]]:bg-amber-500'
  return '[&_[data-slot=progress-indicator]]:bg-emerald-500'
}

function ConsoleLimitedQuotaBar(props: { used: number; remaining: number }) {
  const { t } = useTranslation()
  const total = props.used + props.remaining
  const percentage = total > 0 ? (props.remaining / total) * 100 : 0

  return (
    <Tooltip>
      <TooltipTrigger render={<div className='w-[104px] space-y-1' />}>
        <div className='flex justify-between gap-1 text-xs'>
          <span className='font-medium tabular-nums'>
            {formatQuota(props.remaining)}
          </span>
          <span className='text-muted-foreground tabular-nums'>
            {formatQuota(total)}
          </span>
        </div>
        <Progress
          value={percentage}
          className={cn('h-1.5', getQuotaProgressColor(percentage))}
        />
      </TooltipTrigger>
      <TooltipContent>
        <div className='space-y-1 text-xs'>
          <div>
            {t('Used:')} {formatQuota(props.used)}
          </div>
          <div>
            {t('Remaining:')} {formatQuota(props.remaining)} (
            {percentage.toFixed(1)}%)
          </div>
          <div>
            {t('Total:')} {formatQuota(total)}
          </div>
        </div>
      </TooltipContent>
    </Tooltip>
  )
}

function ConsoleUnlimitedQuotaText(props: { used: number }) {
  const { t } = useTranslation()
  const formattedUsed = formatQuota(props.used)

  return (
    <Popover>
      <PopoverTrigger
        render={
          <button
            type='button'
            data-slot='console-key-quota-unlimited'
            className='text-foreground/90 focus-visible:ring-ring/50 cursor-help rounded text-sm whitespace-nowrap focus-visible:ring-2 focus-visible:outline-none'
            aria-label={`${t('Unlimited')}; ${t('Used:')} ${formattedUsed}`}
          />
        }
      >
        {t('Unlimited')}
      </PopoverTrigger>
      <PopoverContent className='w-auto p-2' side='top'>
        <span className='text-xs'>
          {t('Used:')} {formattedUsed}
        </span>
      </PopoverContent>
    </Popover>
  )
}

function ConsoleKeyDesktopTable(props: {
  isLoading: boolean
  table: TanstackTable<ApiKey>
}) {
  const { t } = useTranslation()
  const columns = props.table.getAllColumns()

  return (
    <div className='overflow-x-auto' data-slot='console-key-desktop-table'>
      <table className='w-full min-w-[44rem] text-left text-sm'>
        <thead>
          {props.table.getHeaderGroups().map((headerGroup) => (
            <tr
              key={headerGroup.id}
              className='text-muted-foreground border-t border-slate-200/75 text-xs font-medium dark:border-white/[0.06]'
            >
              {headerGroup.headers.map((header) => {
                const isActions = header.column.id === 'actions'
                return (
                  <th
                    key={header.id}
                    className={cn(
                      'px-2.5 py-3 font-medium whitespace-nowrap first:pl-5 last:pr-5',
                      isActions && 'text-end'
                    )}
                  >
                    {header.isPlaceholder
                      ? null
                      : flexRender(
                          header.column.columnDef.header,
                          header.getContext()
                        )}
                  </th>
                )
              })}
            </tr>
          ))}
        </thead>
        <tbody>
          {props.isLoading ? (
            <tr className='border-t border-slate-200/70 dark:border-white/[0.06]'>
              <td colSpan={columns.length} className='px-5 py-6'>
                <Skeleton className='h-8 w-full' />
              </td>
            </tr>
          ) : null}
          {!props.isLoading && props.table.getRowModel().rows.length === 0 ? (
            <tr className='border-t border-slate-200/70 dark:border-white/[0.06]'>
              <td
                colSpan={columns.length}
                className='text-muted-foreground px-5 py-8 text-center'
              >
                {t('No API keys yet')}
              </td>
            </tr>
          ) : null}
          {props.table.getRowModel().rows.map((row) => (
            <tr
              key={row.id}
              className={cn(
                'border-t border-slate-200/70 transition-colors hover:bg-slate-900/[0.02] dark:border-white/[0.06] dark:hover:bg-white/[0.025]',
                isDisabledApiKeyRow(row.original) && DISABLED_ROW_DESKTOP
              )}
            >
              {row.getVisibleCells().map((cell) => {
                const isActions = cell.column.id === 'actions'
                return (
                  <td
                    key={cell.id}
                    className={cn(
                      'px-2.5 py-3.5 align-middle first:pl-5 last:pr-5',
                      isActions && 'text-end'
                    )}
                  >
                    {flexRender(cell.column.columnDef.cell, cell.getContext())}
                  </td>
                )
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

export function ConsoleKeyList(props: ConsoleKeyListProps) {
  const { t, i18n } = useTranslation()
  const { triggerRefresh } = useApiKeys()
  const [now, setNow] = useState(() => Date.now())
  const isMobile = useMediaQuery('(max-width: 640px)')
  const allColumns = useApiKeysColumns(now)
  const groupRatios = useGroupRatios()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const justNowLabel = t('Just now')

  const columns = useMemo(
    () =>
      allColumns
        .filter((column) => {
          const columnId =
            column.id ??
            ('accessorKey' in column ? column.accessorKey : undefined)
          return (
            columnId !== 'select' &&
            columnId !== 'created_time' &&
            columnId !== 'accessed_time' &&
            columnId !== 'model_limits' &&
            columnId !== 'allow_ips'
          )
        })
        .map((column) => {
          const columnId =
            column.id ??
            ('accessorKey' in column ? column.accessorKey : undefined)
          if (columnId === 'name') {
            return {
              ...column,
              cell: ({ row }: { row: Row<ApiKey> }) => (
                <span
                  title={row.original.name}
                  className='text-foreground block max-w-[7.5rem] truncate font-medium'
                >
                  {row.original.name}
                </span>
              ),
            }
          }
          if (columnId === 'status') {
            return {
              ...column,
              cell: ({ row }: { row: Row<ApiKey> }) => (
                <ConsoleStatusPill status={row.original.status} />
              ),
            }
          }
          if (columnId === 'quota') {
            return {
              ...column,
              cell: ({ row }: { row: Row<ApiKey> }) => {
                if (row.original.unlimited_quota) {
                  return (
                    <ConsoleUnlimitedQuotaText used={row.original.used_quota} />
                  )
                }
                return (
                  <ConsoleLimitedQuotaBar
                    used={row.original.used_quota}
                    remaining={row.original.remain_quota}
                  />
                )
              },
            }
          }
          if (columnId === 'expired_time') {
            return {
              ...column,
              cell: ({ row }: { row: Row<ApiKey> }) => {
                const expiredTime = row.original.expired_time
                if (expiredTime === -1) {
                  return (
                    <span
                      data-slot='console-key-expires-never'
                      className='text-muted-foreground text-sm whitespace-nowrap'
                    >
                      {t('Never')}
                    </span>
                  )
                }
                const isExpired = expiredTime * 1000 < now
                return (
                  <ApiKeyTimestampCell
                    timestamp={expiredTime}
                    now={now}
                    locale={locale}
                    justNowLabel={justNowLabel}
                    className={cn(
                      isExpired ? 'text-destructive' : 'text-muted-foreground'
                    )}
                  />
                )
              },
            }
          }
          if (columnId === 'actions') {
            return {
              ...column,
              cell: ({ row }: { row: Row<ApiKey> }) => (
                <div className='flex justify-end [&>div]:ml-0 [&>div]:gap-0.5'>
                  <DataTableRowActions row={row} overflow='delete' />
                </div>
              ),
            }
          }
          if (columnId === 'group') {
            return {
              ...column,
              cell: ({ row }: { row: Row<ApiKey> }) => {
                const group = row.original.group ?? ''
                return (
                  <ConsoleKeyGroupCell
                    apiKey={row.original}
                    ratio={groupRatios[group]}
                    onSwitched={triggerRefresh}
                    className='max-w-[13rem]'
                  />
                )
              },
            }
          }
          return column
        }),
    [allColumns, groupRatios, justNowLabel, locale, now, t, triggerRefresh]
  )

  useEffect(() => {
    const intervalId = window.setInterval(() => {
      setNow(Date.now())
    }, 30_000)

    return () => window.clearInterval(intervalId)
  }, [])

  const { table } = useDataTable({
    data: props.keys,
    columns,
    enableRowSelection: false,
    columnVisibilityStorageKey: false,
    columnSizingStorageKey: false,
    getRowId: (row) => String(row.id),
    manualPagination: true,
    pagination: { pageIndex: 0, pageSize: Math.max(props.keys.length, 1) },
  })

  if (isMobile) {
    return (
      <ApiKeysMobileList
        table={table}
        isLoading={props.isLoading}
        showGroupRatio
        className='rounded-none border-x-0 border-t border-b-0 border-slate-200/75 bg-transparent dark:border-white/[0.06] [&>div]:border-slate-200/70 [&>div]:bg-transparent dark:[&>div]:border-white/[0.06]'
        emptyTitle={t('No API keys yet')}
        emptyDescription=''
        renderRowActions={(row) => (
          <DataTableRowActions row={row} overflow='delete' />
        )}
        renderGroup={(apiKey) => (
          <div
            data-slot='console-key-mobile-group-row'
            className='flex items-center justify-between gap-2 text-xs'
          >
            <span className='text-muted-foreground shrink-0'>{t('Group')}</span>
            <ConsoleKeyGroupCell
              apiKey={apiKey}
              ratio={groupRatios[apiKey.group ?? '']}
              onSwitched={triggerRefresh}
              className='min-w-0'
            />
          </div>
        )}
      />
    )
  }

  return <ConsoleKeyDesktopTable table={table} isLoading={props.isLoading} />
}
