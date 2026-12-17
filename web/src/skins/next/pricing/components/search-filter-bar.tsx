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
import { RotateCcw, Search, SlidersHorizontal, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  sideDrawerContentClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { Button } from '@/components/ui/button'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { PricingSidebar } from '@/features/pricing/components/pricing-sidebar'
import {
  ENDPOINT_TYPES,
  FILTER_ALL,
  QUOTA_TYPES,
  getEndpointTypeLabels,
  getQuotaTypeLabels,
} from '@/features/pricing/constants'
import type { PricingModel, PricingVendor } from '@/features/pricing/types'
import { cn } from '@/lib/utils'

export type SearchFilterBarProps = {
  searchInput: string
  onSearchChange: (value: string) => void
  onSearchClear: () => void
  totalCount: number
  quotaTypeFilter: string
  endpointTypeFilter: string
  vendorFilter: string
  groupFilter: string
  tagFilter: string
  onQuotaTypeChange: (value: string) => void
  onEndpointTypeChange: (value: string) => void
  onVendorChange: (value: string) => void
  onGroupChange: (value: string) => void
  onTagChange: (value: string) => void
  vendors: PricingVendor[]
  groups: string[]
  groupRatios?: Record<string, number>
  tags: string[]
  models: PricingModel[]
  onClearDrawerFilters: () => void
}

type ActiveChip = {
  id: string
  label: string
  value: string
  onRemove: () => void
}

export function SearchFilterBar(props: SearchFilterBarProps) {
  const { t } = useTranslation()
  const inputRef = useRef<HTMLInputElement>(null)
  const [filtersOpen, setFiltersOpen] = useState(false)

  useEffect(() => {
    function handleKeyDown(event: KeyboardEvent) {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        inputRef.current?.focus()
      }
      if (
        event.key === 'Escape' &&
        document.activeElement === inputRef.current
      ) {
        inputRef.current?.blur()
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [])

  const quotaTypeLabels = getQuotaTypeLabels(t)
  const endpointTypeLabels = getEndpointTypeLabels(t)

  const activeChips: ActiveChip[] = []
  if (props.groupFilter !== FILTER_ALL) {
    activeChips.push({
      id: 'group',
      label: t('Group'),
      value: props.groupFilter,
      onRemove: () => props.onGroupChange(FILTER_ALL),
    })
  }
  if (props.quotaTypeFilter !== QUOTA_TYPES.ALL) {
    activeChips.push({
      id: 'quotaType',
      label: t('Pricing Type'),
      value:
        quotaTypeLabels[
          props.quotaTypeFilter as keyof typeof quotaTypeLabels
        ] ?? props.quotaTypeFilter,
      onRemove: () => props.onQuotaTypeChange(QUOTA_TYPES.ALL),
    })
  }
  if (props.endpointTypeFilter !== ENDPOINT_TYPES.ALL) {
    activeChips.push({
      id: 'endpointType',
      label: t('Endpoint Type'),
      value:
        endpointTypeLabels[
          props.endpointTypeFilter as keyof typeof endpointTypeLabels
        ] ?? props.endpointTypeFilter,
      onRemove: () => props.onEndpointTypeChange(ENDPOINT_TYPES.ALL),
    })
  }
  if (props.tagFilter !== FILTER_ALL) {
    activeChips.push({
      id: 'tag',
      label: t('Model Tags'),
      value: props.tagFilter,
      onRemove: () => props.onTagChange(FILTER_ALL),
    })
  }

  const drawerFilterCount = activeChips.length
  const hasDrawerFilters = drawerFilterCount > 0

  return (
    <div className='mx-auto w-full max-w-[540px]'>
      <div
        className={cn(
          'flex h-11 items-center rounded-full border pl-4 pr-1.5 transition-all duration-200',
          'border-slate-200/90 bg-white/85 shadow-[0_10px_28px_-10px_rgb(15_23_42/0.1),0_2px_6px_-2px_rgb(15_23_42/0.04)] backdrop-blur-xl',
          'focus-within:border-teal-500/55 focus-within:ring-2 focus-within:ring-teal-500/15',
          'dark:border-white/[0.10] dark:bg-[#172031]/85 dark:shadow-[0_12px_32px_-12px_rgb(0_0_0/0.55),inset_0_1px_0_rgb(255_255_255/0.05)]',
          'dark:focus-within:border-teal-400/50 dark:focus-within:ring-teal-400/15'
        )}
      >
        <Search
          aria-hidden='true'
          className='text-muted-foreground/75 size-4 shrink-0'
        />

        <input
          ref={inputRef}
          type='text'
          value={props.searchInput}
          onChange={(event) => props.onSearchChange(event.target.value)}
          placeholder={t('Search {{count}} models...', {
            count: props.totalCount,
          })}
          aria-label={t('Search models')}
          className='placeholder:text-muted-foreground/65 text-foreground h-full min-w-0 flex-1 bg-transparent px-3 text-sm outline-none'
        />

        {props.searchInput ? (
          <button
            type='button'
            onClick={props.onSearchClear}
            aria-label={t('Clear search')}
            className='text-muted-foreground hover:text-foreground inline-flex size-7 shrink-0 items-center justify-center rounded-full transition-colors'
          >
            <X aria-hidden='true' className='size-3.5' />
          </button>
        ) : (
          <kbd className='text-muted-foreground/70 pointer-events-none mr-2 hidden shrink-0 font-mono text-[11px] sm:inline-block'>
            ⌘K
          </kbd>
        )}

        <span
          aria-hidden='true'
          className='mx-1 h-5 w-px shrink-0 bg-slate-200/90 dark:bg-white/[0.10]'
        />

        <button
          type='button'
          onClick={() => setFiltersOpen(true)}
          aria-label={
            hasDrawerFilters
              ? `${t('Filter')} (${drawerFilterCount})`
              : t('Filter')
          }
          aria-expanded={filtersOpen}
          className={cn(
            'relative inline-flex size-8 shrink-0 items-center justify-center rounded-full transition-colors',
            hasDrawerFilters
              ? 'bg-teal-500/14 text-teal-700 hover:bg-teal-500/20 dark:bg-teal-400/18 dark:text-teal-300 dark:hover:bg-teal-400/24'
              : 'text-muted-foreground hover:bg-slate-100 hover:text-foreground dark:hover:bg-white/[0.08]'
          )}
        >
          <SlidersHorizontal aria-hidden='true' className='size-4' />
          {hasDrawerFilters ? (
            <span
              data-slot='active-filter-count'
              className='absolute -top-0.5 -right-0.5 inline-flex size-4 items-center justify-center rounded-full bg-teal-600 font-mono text-[10px] font-semibold text-white tabular-nums dark:bg-teal-400 dark:text-slate-950'
            >
              {drawerFilterCount}
            </span>
          ) : null}
        </button>
      </div>

      {hasDrawerFilters ? (
        <div
          data-slot='active-filter-chips'
          className='mt-3 flex flex-wrap items-center justify-center gap-1.5'
        >
          {activeChips.map((chip) => (
            <span
              key={chip.id}
              className='inline-flex items-center gap-1 rounded-full border border-teal-500/25 bg-teal-500/10 py-0.5 pr-1 pl-2.5 text-xs text-teal-800 dark:border-teal-400/25 dark:bg-teal-400/12 dark:text-teal-200'
            >
              <span className='text-teal-700/75 dark:text-teal-300/80'>
                {chip.label}:
              </span>
              <span className='max-w-[10rem] truncate font-medium'>
                {chip.value}
              </span>
              <button
                type='button'
                onClick={chip.onRemove}
                aria-label={t('Remove {{filter}} filter', {
                  filter: `${chip.label} ${chip.value}`,
                })}
                className='inline-flex size-4 items-center justify-center rounded-full text-teal-700/80 transition-colors hover:bg-teal-500/20 hover:text-teal-900 dark:text-teal-200/80 dark:hover:bg-teal-400/25 dark:hover:text-white'
              >
                <X aria-hidden='true' className='size-3' />
              </button>
            </span>
          ))}
          <Button
            type='button'
            variant='ghost'
            size='sm'
            onClick={props.onClearDrawerFilters}
            className='text-muted-foreground hover:text-foreground h-6 rounded-full px-2 text-xs'
          >
            {t('Reset')}
          </Button>
        </div>
      ) : null}

      <Sheet open={filtersOpen} onOpenChange={setFiltersOpen}>
        <SheetContent
          side='right'
          className={sideDrawerContentClassName('sm:max-w-md')}
        >
          <SheetHeader className={sideDrawerHeaderClassName()}>
            <div className='flex items-center justify-between gap-2 pr-7'>
              <SheetTitle>{t('Filter')}</SheetTitle>
              <Button
                type='button'
                variant='ghost'
                size='sm'
                onClick={props.onClearDrawerFilters}
                disabled={!hasDrawerFilters}
                className='h-7 gap-1.5 px-2 text-xs'
              >
                <RotateCcw aria-hidden='true' className='size-3.5' />
                {t('Reset')}
              </Button>
            </div>
            <SheetDescription>
              {t('Filter models by group, type, endpoint, and tags.')}
            </SheetDescription>
          </SheetHeader>
          <div className={sideDrawerFormClassName('gap-0')}>
            <PricingSidebar
              quotaTypeFilter={props.quotaTypeFilter}
              endpointTypeFilter={props.endpointTypeFilter}
              vendorFilter={props.vendorFilter}
              groupFilter={props.groupFilter}
              tagFilter={props.tagFilter}
              onQuotaTypeChange={props.onQuotaTypeChange}
              onEndpointTypeChange={props.onEndpointTypeChange}
              onVendorChange={props.onVendorChange}
              onGroupChange={props.onGroupChange}
              onTagChange={props.onTagChange}
              vendors={props.vendors}
              groups={props.groups}
              groupRatios={props.groupRatios}
              tags={props.tags}
              models={props.models}
              hasActiveFilters={hasDrawerFilters}
              onClearFilters={props.onClearDrawerFilters}
              hideVendor
              hideHeader
              className='border-0 bg-transparent p-0 shadow-none'
            />
          </div>
        </SheetContent>
      </Sheet>
    </div>
  )
}
