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
import { RefreshCw, Search, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { cn } from '@/lib/utils'

import type { VendorChip } from '../lib/vendors'

export type RefreshMode = '30s' | '60s' | 'paused'

export type FilterToolbarProps = {
  onlyAbnormal: boolean
  selectedVendor: string | null
  vendors: readonly VendorChip[]
  searchQuery: string
  refreshMode: RefreshMode
  isFetching: boolean
  backoffSeconds: number
  onSelectAll: () => void
  onToggleAbnormal: () => void
  onToggleVendor: (vendorId: string) => void
  onSearchChange: (value: string) => void
  onRefreshModeChange: (mode: RefreshMode) => void
  onRefreshNow: () => void
}

const FILTER_PILL_BASE =
  'inline-flex h-8 shrink-0 items-center rounded-[10px] border px-3 text-[13px] font-medium whitespace-nowrap transition-all duration-150 focus-visible:ring-2 focus-visible:ring-teal-500/50 focus-visible:outline-none'

const FILTER_PILL_INACTIVE =
  'border-slate-200/85 bg-white/82 text-slate-600 shadow-[0_2px_8px_-4px_rgb(15_23_42/0.07)] hover:border-slate-300 hover:bg-white hover:text-slate-900 dark:border-white/[0.09] dark:bg-[#141d2e]/78 dark:text-slate-300 dark:hover:border-white/[0.18] dark:hover:bg-[#192438]/90 dark:hover:text-white'

const FILTER_PILL_ACTIVE =
  'border-teal-400/90 bg-teal-500/[0.11] text-teal-800 shadow-[0_0_0_1px_rgb(20_184_166/0.2),0_4px_12px_-4px_rgb(20_184_166/0.22)] dark:border-teal-400/80 dark:bg-teal-400/[0.16] dark:text-teal-100 dark:shadow-[0_0_16px_-4px_rgb(45_212_191/0.35),inset_0_1px_0_rgb(255_255_255/0.08)]'

const ABNORMAL_PILL_ACTIVE =
  'border-amber-400/90 bg-amber-500/[0.12] text-amber-800 shadow-[0_0_0_1px_rgb(245_158_11/0.18)] dark:border-amber-400/75 dark:bg-amber-400/[0.16] dark:text-amber-100'

function refreshLabel(
  mode: RefreshMode,
  t: (key: string, opts?: Record<string, unknown>) => string
): string {
  if (mode === '30s') {
    return t('Auto refresh: {{seconds}}s', { seconds: 30 })
  }
  if (mode === '60s') {
    return t('Auto refresh: {{seconds}}s', { seconds: 60 })
  }
  return t('Auto refresh: Paused')
}

export function FilterToolbar(props: FilterToolbarProps) {
  const { t } = useTranslation()
  const isAllActive = !props.onlyAbnormal && props.selectedVendor === null
  const isPaused = props.refreshMode === 'paused'
  const isBackoff = props.backoffSeconds > 0

  return (
    <div
      data-slot='monitoring-filter-toolbar'
      className='flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between'
    >
      <div
        role='group'
        aria-label={t('Filter channels')}
        className='flex flex-wrap items-center gap-2'
      >
        <button
          type='button'
          aria-pressed={isAllActive}
          onClick={props.onSelectAll}
          className={cn(
            FILTER_PILL_BASE,
            isAllActive ? FILTER_PILL_ACTIVE : FILTER_PILL_INACTIVE
          )}
        >
          {t('All channels')}
        </button>

        <button
          type='button'
          aria-pressed={props.onlyAbnormal}
          onClick={props.onToggleAbnormal}
          className={cn(
            FILTER_PILL_BASE,
            props.onlyAbnormal ? ABNORMAL_PILL_ACTIVE : FILTER_PILL_INACTIVE
          )}
        >
          {t('Abnormal only')}
        </button>

        {props.vendors.length > 0 ? (
          <span
            aria-hidden='true'
            className='mx-0.5 hidden h-4 w-px bg-slate-200/90 sm:inline-block dark:bg-white/[0.10]'
          />
        ) : null}

        {props.vendors.map((vendor) => {
          const active = props.selectedVendor === vendor.id
          const label = vendor.translatable ? t(vendor.label) : vendor.label

          return (
            <button
              key={vendor.id}
              type='button'
              aria-pressed={active}
              onClick={() => props.onToggleVendor(vendor.id)}
              className={cn(
                FILTER_PILL_BASE,
                active ? FILTER_PILL_ACTIVE : FILTER_PILL_INACTIVE
              )}
            >
              {label}
            </button>
          )
        })}
      </div>

      <div className='flex flex-wrap items-center gap-2 sm:flex-nowrap'>
        <div
          className={cn(
            'flex h-8.5 min-w-0 flex-1 items-center rounded-[10px] border px-2.5 transition-all sm:w-48 sm:flex-none lg:w-52',
            'border-slate-200/85 bg-white/82 shadow-[0_2px_8px_-4px_rgb(15_23_42/0.07)] backdrop-blur-md',
            'focus-within:border-teal-500/60 focus-within:ring-2 focus-within:ring-teal-500/15',
            'dark:border-white/[0.09] dark:bg-[#141d2e]/82 dark:focus-within:border-teal-400/55 dark:focus-within:ring-teal-400/15'
          )}
        >
          <Search
            aria-hidden='true'
            className='text-muted-foreground/75 size-3.5 shrink-0'
          />
          <input
            type='text'
            value={props.searchQuery}
            onChange={(event) => props.onSearchChange(event.target.value)}
            placeholder={t('Search channels...')}
            aria-label={t('Search channels')}
            className='placeholder:text-muted-foreground/65 text-foreground h-full min-w-0 flex-1 bg-transparent px-2 text-[13px] outline-none'
          />
          {props.searchQuery ? (
            <button
              type='button'
              onClick={() => props.onSearchChange('')}
              aria-label={t('Clear search')}
              className='text-muted-foreground hover:text-foreground inline-flex size-5 shrink-0 items-center justify-center rounded-full transition-colors'
            >
              <X aria-hidden='true' className='size-3' />
            </button>
          ) : null}
        </div>

        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <button
                type='button'
                data-slot='auto-refresh-trigger'
                className={cn(
                  'inline-flex h-8.5 shrink-0 items-center gap-1.5 rounded-[10px] border px-3 text-[13px] font-medium whitespace-nowrap transition-all focus-visible:ring-2 focus-visible:ring-teal-500/50 focus-visible:outline-none',
                  isPaused
                    ? FILTER_PILL_INACTIVE
                    : 'border-teal-400/65 bg-teal-500/[0.08] text-teal-700 shadow-[0_2px_10px_-4px_rgb(20_184_166/0.18)] hover:border-teal-400 hover:bg-teal-500/[0.13] dark:border-teal-400/35 dark:bg-teal-400/[0.10] dark:text-teal-300 dark:hover:border-teal-400/55 dark:hover:bg-teal-400/[0.16]'
                )}
              >
                <RefreshCw
                  aria-hidden='true'
                  className={cn(
                    'size-3.5 shrink-0',
                    props.isFetching && 'animate-spin'
                  )}
                />
                <span>{refreshLabel(props.refreshMode, t)}</span>
              </button>
            }
          />

          <DropdownMenuContent align='end' className='w-44'>
            <DropdownMenuItem
              disabled={isBackoff || props.isFetching}
              onSelect={props.onRefreshNow}
            >
              <RefreshCw aria-hidden='true' className='size-3.5' />
              <span>
                {isBackoff
                  ? t('Retry in {{seconds}}s', {
                      seconds: props.backoffSeconds,
                    })
                  : t('Refresh now')}
              </span>
            </DropdownMenuItem>

            <DropdownMenuSeparator />

            <DropdownMenuGroup>
              <DropdownMenuLabel>{t('Refresh interval')}</DropdownMenuLabel>
              <DropdownMenuRadioGroup
                value={props.refreshMode}
                onValueChange={(value) => {
                  if (
                    value === '30s' ||
                    value === '60s' ||
                    value === 'paused'
                  ) {
                    props.onRefreshModeChange(value)
                  }
                }}
              >
                <DropdownMenuRadioItem value='30s' closeOnClick>
                  {t('Every {{seconds}}s', { seconds: 30 })}
                </DropdownMenuRadioItem>
                <DropdownMenuRadioItem value='60s' closeOnClick>
                  {t('Every {{seconds}}s', { seconds: 60 })}
                </DropdownMenuRadioItem>
                <DropdownMenuRadioItem value='paused' closeOnClick>
                  {t('Paused')}
                </DropdownMenuRadioItem>
              </DropdownMenuRadioGroup>
            </DropdownMenuGroup>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>
  )
}
