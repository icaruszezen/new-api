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
import { ChevronLeft, ChevronRight, LayoutGrid } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { FILTER_ALL } from '@/features/pricing/constants'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { OTHER_VENDOR_GROUP_ID } from '../lib/group-by-vendor'

export type VendorTabItem = {
  id: string
  name: string
  icon?: string
  count: number
}

export type VendorTabsProps = {
  tabs: VendorTabItem[]
  totalCount: number
  selectedVendor: string
  onSelectVendor: (vendorId: string) => void
}

const SCROLL_STEP_PX = 280

export function VendorTabs(props: VendorTabsProps) {
  const { t } = useTranslation()
  const scrollRef = useRef<HTMLDivElement>(null)
  const [canScrollLeft, setCanScrollLeft] = useState(false)
  const [canScrollRight, setCanScrollRight] = useState(false)

  const syncScrollState = useCallback(() => {
    const el = scrollRef.current
    if (!el) return
    setCanScrollLeft(el.scrollLeft > 4)
    setCanScrollRight(el.scrollLeft + el.clientWidth < el.scrollWidth - 4)
  }, [])

  useEffect(() => {
    syncScrollState()
    const el = scrollRef.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(syncScrollState)
    observer.observe(el)
    return () => observer.disconnect()
  }, [syncScrollState, props.tabs.length])

  const scrollByDirection = (direction: 'left' | 'right') => {
    const el = scrollRef.current
    if (!el) return
    const delta = direction === 'right' ? SCROLL_STEP_PX : -SCROLL_STEP_PX
    el.scrollBy({ left: delta, behavior: 'smooth' })
  }

  const isAllActive = props.selectedVendor === FILTER_ALL

  return (
    <div className='relative'>
      {canScrollLeft ? (
        <div className='pointer-events-none absolute inset-y-0 left-0 z-10 flex items-center bg-linear-to-r from-[#f5fcfc] via-[#f5fcfc]/90 to-transparent pr-5 dark:from-[#0b1521] dark:via-[#0b1521]/90'>
          <button
            type='button'
            onClick={() => scrollByDirection('left')}
            aria-label={t('Scroll vendors left')}
            className='pointer-events-auto inline-flex size-7 items-center justify-center rounded-full border border-slate-200/90 bg-white/95 text-slate-600 shadow-sm transition-colors hover:border-slate-300 hover:text-slate-950 dark:border-white/[0.12] dark:bg-[#192336]/95 dark:text-slate-300 dark:hover:border-white/[0.24] dark:hover:text-white'
          >
            <ChevronLeft aria-hidden='true' className='size-4' />
          </button>
        </div>
      ) : null}

      <div
        ref={scrollRef}
        role='tablist'
        aria-label={t('Filter by vendor')}
        onScroll={syncScrollState}
        className='flex [scrollbar-width:none] items-center gap-2.5 overflow-x-auto py-1 [&::-webkit-scrollbar]:hidden'
      >
        <button
          type='button'
          role='tab'
          aria-selected={isAllActive}
          onClick={() => props.onSelectVendor(FILTER_ALL)}
          className={cn(
            'inline-flex h-10 shrink-0 items-center gap-2 rounded-[10px] border px-3.5 text-sm font-medium transition-all duration-200',
            isAllActive
              ? 'border-teal-400/90 bg-teal-500/[0.09] text-teal-900 shadow-[0_0_0_1px_rgb(20_184_166/0.22),0_4px_14px_-4px_rgb(20_184_166/0.2)] dark:border-teal-400/80 dark:bg-teal-400/[0.13] dark:text-teal-50 dark:shadow-[0_0_18px_-4px_rgb(45_212_191/0.35),inset_0_1px_0_rgb(255_255_255/0.08)]'
              : 'border-slate-200/85 bg-white/85 text-slate-700 shadow-[0_2px_10px_-4px_rgb(15_23_42/0.07)] hover:border-slate-300 hover:bg-white hover:text-slate-950 dark:border-white/[0.08] dark:bg-[#161f30]/80 dark:text-slate-200 dark:hover:border-white/[0.16] dark:hover:bg-[#1c273c]/90 dark:hover:text-white'
          )}
        >
          <LayoutGrid
            aria-hidden='true'
            className={cn(
              'size-4 shrink-0',
              isAllActive
                ? 'text-teal-600 dark:text-teal-300'
                : 'text-muted-foreground'
            )}
          />
          <span>{t('All Models')}</span>
          <span
            className={cn(
              'inline-flex min-w-5 items-center justify-center rounded-full px-1.5 py-0.5 font-mono text-[11px] font-medium tabular-nums',
              isAllActive
                ? 'bg-teal-500/18 text-teal-700 dark:bg-teal-400/20 dark:text-teal-200'
                : 'bg-slate-100 text-slate-500 dark:bg-white/[0.07] dark:text-slate-400'
            )}
          >
            {props.totalCount}
          </span>
        </button>

        {props.tabs.map((tab) => {
          const active = props.selectedVendor === tab.id
          const label =
            tab.id === OTHER_VENDOR_GROUP_ID || !tab.name
              ? t('Other')
              : tab.name

          return (
            <button
              key={tab.id}
              type='button'
              role='tab'
              aria-selected={active}
              onClick={() => props.onSelectVendor(tab.id)}
              className={cn(
                'inline-flex h-10 shrink-0 items-center gap-2 rounded-[10px] border px-3.5 text-sm font-medium transition-all duration-200',
                active
                  ? 'border-teal-400/90 bg-teal-500/[0.09] text-teal-900 shadow-[0_0_0_1px_rgb(20_184_166/0.22),0_4px_14px_-4px_rgb(20_184_166/0.2)] dark:border-teal-400/80 dark:bg-teal-400/[0.13] dark:text-teal-50 dark:shadow-[0_0_18px_-4px_rgb(45_212_191/0.35),inset_0_1px_0_rgb(255_255_255/0.08)]'
                  : 'border-slate-200/85 bg-white/85 text-slate-700 shadow-[0_2px_10px_-4px_rgb(15_23_42/0.07)] hover:border-slate-300 hover:bg-white hover:text-slate-950 dark:border-white/[0.08] dark:bg-[#161f30]/80 dark:text-slate-200 dark:hover:border-white/[0.16] dark:hover:bg-[#1c273c]/90 dark:hover:text-white'
              )}
            >
              {tab.icon ? (
                <span
                  aria-hidden='true'
                  className='flex size-4 shrink-0 items-center justify-center'
                >
                  {getLobeIcon(tab.icon, 16)}
                </span>
              ) : null}
              <span className='whitespace-nowrap'>{label}</span>
              <span
                className={cn(
                  'inline-flex min-w-5 items-center justify-center rounded-full px-1.5 py-0.5 font-mono text-[11px] font-medium tabular-nums',
                  active
                    ? 'bg-teal-500/18 text-teal-700 dark:bg-teal-400/20 dark:text-teal-200'
                    : 'bg-slate-100 text-slate-500 dark:bg-white/[0.07] dark:text-slate-400'
                )}
              >
                {tab.count}
              </span>
            </button>
          )
        })}
      </div>

      {canScrollRight ? (
        <div className='pointer-events-none absolute inset-y-0 right-0 z-10 flex items-center bg-linear-to-l from-[#f5f6fe] via-[#f5f6fe]/90 to-transparent pl-5 dark:from-[#101424] dark:via-[#101424]/90'>
          <button
            type='button'
            onClick={() => scrollByDirection('right')}
            aria-label={t('Scroll vendors right')}
            className='pointer-events-auto inline-flex size-7 items-center justify-center rounded-full border border-slate-200/90 bg-white/95 text-slate-600 shadow-sm transition-colors hover:border-slate-300 hover:text-slate-950 dark:border-white/[0.12] dark:bg-[#192336]/95 dark:text-slate-300 dark:hover:border-white/[0.24] dark:hover:text-white'
          >
            <ChevronRight aria-hidden='true' className='size-4' />
          </button>
        </div>
      ) : null}
    </div>
  )
}
