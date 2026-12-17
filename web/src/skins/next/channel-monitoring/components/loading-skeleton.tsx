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
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

const KPI_KEYS = ['kpi-1', 'kpi-2', 'kpi-3', 'kpi-4']
const CARD_KEYS = ['card-1', 'card-2', 'card-3', 'card-4', 'card-5', 'card-6']

const GLASS_SURFACE_CLASS = cn(
  'rounded-[14px] border p-4',
  'border-slate-200/80 bg-white/82 backdrop-blur-md',
  'dark:border-white/[0.08] dark:bg-[#141d2e]/78'
)

export function NextChannelMonitoringSkeleton() {
  return (
    <div
      data-slot='next-monitoring-skeleton'
      className='space-y-6 pt-12 pb-20 sm:pt-14'
    >
      <div className='mx-auto flex flex-col items-center gap-2.5'>
        <Skeleton className='h-9 w-40 rounded-lg' />
        <Skeleton className='h-4 w-64 rounded-md' />
      </div>

      <div className='grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-4'>
        {KPI_KEYS.map((key) => (
          <div key={key} className={GLASS_SURFACE_CLASS}>
            <div className='flex items-center justify-between gap-2'>
              <div className='flex items-center gap-2'>
                <Skeleton className='size-6 rounded-[7px]' />
                <Skeleton className='h-3.5 w-20' />
              </div>
              <Skeleton className='h-4.5 w-12 rounded-full' />
            </div>
            <Skeleton className='mt-3.5 h-7 w-24' />
          </div>
        ))}
      </div>

      <div className='flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between'>
        <div className='flex flex-wrap items-center gap-2'>
          <Skeleton className='h-8 w-20 rounded-[10px]' />
          <Skeleton className='h-8 w-20 rounded-[10px]' />
          <Skeleton className='h-8 w-18 rounded-[10px]' />
          <Skeleton className='h-8 w-18 rounded-[10px]' />
          <Skeleton className='h-8 w-22 rounded-[10px]' />
        </div>
        <div className='flex items-center gap-2'>
          <Skeleton className='h-8.5 w-48 rounded-[10px]' />
          <Skeleton className='h-8.5 w-32 rounded-[10px]' />
        </div>
      </div>

      <div className='grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3'>
        {CARD_KEYS.map((key) => (
          <div key={key} className={GLASS_SURFACE_CLASS}>
            <div className='flex items-start justify-between gap-2.5'>
              <div className='flex items-center gap-2.5'>
                <Skeleton className='size-9 rounded-[10px]' />
                <div className='space-y-1.5'>
                  <Skeleton className='h-4 w-28' />
                  <Skeleton className='h-3 w-36' />
                </div>
              </div>
              <Skeleton className='h-5 w-11 rounded-full' />
            </div>
            <div className='mt-3.5 flex items-center justify-between gap-2.5'>
              <div className='space-y-1.5'>
                <Skeleton className='h-3 w-12' />
                <Skeleton className='h-6 w-20' />
              </div>
              <div className='grid max-w-[196px] flex-1 grid-cols-2 gap-1.5'>
                <Skeleton className='h-12 rounded-[9px]' />
                <Skeleton className='h-12 rounded-[9px]' />
              </div>
            </div>
            <div className='mt-3.5 space-y-1.5'>
              <div className='flex items-center justify-between'>
                <Skeleton className='h-3 w-18' />
                <Skeleton className='h-3 w-16' />
              </div>
              <Skeleton className='h-6 w-full rounded-[2px]' />
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}
