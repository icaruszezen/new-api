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
import { ApiKeyCell } from '@/features/keys/components/api-keys-cells'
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
    'border-emerald-500/20 bg-emerald-500/10 text-emerald-600 dark:border-emerald-400/20 dark:bg-emerald-500/15 dark:text-emerald-400',
  warning:
    'border-amber-500/20 bg-amber-500/10 text-amber-700 dark:border-amber-400/20 dark:bg-amber-500/15 dark:text-amber-300',
  danger:
    'border-rose-500/20 bg-rose-500/10 text-rose-600 dark:border-rose-400/20 dark:bg-rose-500/15 dark:text-rose-400',
  neutral:
    'border-slate-400/20 bg-slate-500/10 text-slate-600 dark:border-white/[0.1] dark:bg-white/[0.06] dark:text-slate-300',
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
        'inline-flex items-center rounded-[6px] border px-2 py-0.5 text-[11.5px] font-medium whitespace-nowrap',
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
      <TooltipTrigger render={<div className='w-[96px] space-y-1' />}>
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
            className='focus-visible:ring-ring/50 cursor-help rounded text-[13px] whitespace-nowrap text-slate-600 focus-visible:ring-2 focus-visible:outline-none dark:text-slate-300'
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
    <div className='px-5 pb-5'>
      <div
        className='overflow-x-auto rounded-[10px] border border-slate-200/80 bg-white/45 dark:border-white/[0.07] dark:bg-[#111928]/45'
        data-slot='console-key-desktop-table'
      >
        <table className='w-full min-w-[44rem] text-left text-sm'>
          <thead>
            {props.table.getHeaderGroups().map((headerGroup) => (
              <tr
                key={headerGroup.id}
                className='bg-slate-50/95 text-xs font-medium text-slate-500 dark:bg-white/[0.035] dark:text-slate-400'
              >
                {headerGroup.headers.map((header) => {
                  const isActions = header.column.id === 'actions'
                  return (
                    <th
                      key={header.id}
                      className={cn(
                        'px-2.5 py-2.5 font-medium whitespace-nowrap first:pl-4 last:pr-4',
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
              <tr className='border-t border-slate-200/75 dark:border-white/[0.06]'>
                <td colSpan={columns.length} className='px-4 py-6'>
                  <Skeleton className='h-8 w-full' />
                </td>
              </tr>
            ) : null}
            {!props.isLoading && props.table.getRowModel().rows.length === 0 ? (
              <tr className='border-t border-slate-200/75 dark:border-white/[0.06]'>
                <td
                  colSpan={columns.length}
                  className='text-muted-foreground px-4 py-8 text-center'
                >
                  {t('No API keys yet')}
                </td>
              </tr>
            ) : null}
            {props.table.getRowModel().rows.map((row) => (
              <tr
                key={row.id}
                className={cn(
                  'border-t border-slate-200/75 transition-colors hover:bg-slate-50/70 dark:border-white/[0.06] dark:hover:bg-white/[0.025]',
                  isDisabledApiKeyRow(row.original) && DISABLED_ROW_DESKTOP
                )}
              >
                {row.getVisibleCells().map((cell) => {
                  const isActions = cell.column.id === 'actions'
                  return (
                    <td
                      key={cell.id}
                      className={cn(
                        'px-2.5 py-3 align-middle first:pl-4 last:pr-4',
                        isActions && 'text-end'
                      )}
                    >
                      {flexRender(
                        cell.column.columnDef.cell,
                        cell.getContext()
                      )}
                    </td>
                  )
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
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
          if (columnId === 'key') {
            return {
              ...column,
              cell: ({ row }: { row: Row<ApiKey> }) => (
                <div className='[&_button:first-child]:text-[13px] [&_button:first-child]:text-slate-700 dark:[&_button:first-child]:text-slate-200 [&_button:last-child]:ml-1 [&_button:last-child]:size-6 [&_button:last-child]:rounded-[6px] [&_button:last-child]:text-slate-400 dark:[&_button:last-child]:text-slate-500 [&_button:last-child_svg]:size-3.5 [&_button:last-child:hover]:text-slate-700 dark:[&_button:last-child:hover]:text-slate-200'>
                  <ApiKeyCell apiKey={row.original} />
                </div>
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
                      className='text-[13px] whitespace-nowrap text-slate-600 dark:text-slate-300'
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
                <div className='flex justify-end'>
                  <DataTableRowActions
                    row={row}
                    overflow='delete'
                    tone='subtle'
                  />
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
                    className='max-w-[12.5rem]'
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
      <div className='px-4 pb-4'>
        <ApiKeysMobileList
          table={table}
          isLoading={props.isLoading}
          showGroupRatio
          className='rounded-[10px] border border-slate-200/80 bg-white/45 dark:border-white/[0.07] dark:bg-[#111928]/45 [&>div]:border-slate-200/70 [&>div]:bg-transparent dark:[&>div]:border-white/[0.06]'
          emptyTitle={t('No API keys yet')}
          emptyDescription=''
          renderRowActions={(row) => (
            <DataTableRowActions row={row} overflow='delete' tone='subtle' />
          )}
          renderGroup={(apiKey) => (
            <div
              data-slot='console-key-mobile-group-row'
              className='flex items-center justify-between gap-2 text-xs'
            >
              <span className='text-muted-foreground shrink-0'>
                {t('Group')}
              </span>
              <ConsoleKeyGroupCell
                apiKey={apiKey}
                ratio={groupRatios[apiKey.group ?? '']}
                onSwitched={triggerRefresh}
                className='min-w-0'
              />
            </div>
          )}
        />
      </div>
    )
  }

  return <ConsoleKeyDesktopTable table={table} isLoading={props.isLoading} />
}
