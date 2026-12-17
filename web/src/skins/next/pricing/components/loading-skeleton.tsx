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

const TAB_PLACEHOLDERS = ['t-1', 't-2', 't-3', 't-4', 't-5', 't-6'] as const
const CARD_PLACEHOLDERS = ['c-1', 'c-2', 'c-3', 'c-4', 'c-5', 'c-6'] as const

export function NextPricingSkeleton() {
  return (
    <div className='pt-12 pb-20 sm:pt-14'>
      <div className='mx-auto mb-10 flex max-w-[540px] flex-col items-center gap-6'>
        <Skeleton className='h-10 w-44 rounded-lg' />
        <Skeleton className='h-11 w-full rounded-full' />
      </div>

      <div className='mb-6 flex items-center gap-2.5 overflow-hidden'>
        {TAB_PLACEHOLDERS.map((tabId) => (
          <Skeleton key={tabId} className='h-10 w-28 shrink-0 rounded-[10px]' />
        ))}
      </div>

      <div className='grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3'>
        {CARD_PLACEHOLDERS.map((cardId) => (
          <div
            key={cardId}
            className='border-border/70 bg-card/70 space-y-3.5 rounded-[14px] border p-4'
          >
            <div className='flex items-center justify-between gap-2'>
              <div className='flex items-center gap-2'>
                <Skeleton className='size-5 rounded-full' />
                <Skeleton className='h-4 w-28' />
              </div>
              <Skeleton className='h-5 w-12 rounded-[6px]' />
            </div>
            <div className='grid grid-cols-3 gap-2'>
              <Skeleton className='h-[62px] rounded-[8px]' />
              <Skeleton className='h-[62px] rounded-[8px]' />
              <Skeleton className='h-[62px] rounded-[8px]' />
            </div>
            <div className='flex items-center justify-between'>
              <Skeleton className='h-7 w-16 rounded-[7px]' />
              <Skeleton className='size-4 rounded' />
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}
