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
import { Coins, Gift, Sparkles } from 'lucide-react'

import { cn } from '@/lib/utils'

import { usePrizeImageUrl } from '../hooks/use-prize-image-url'
import type { ActivityPrizeType } from '../types'

type PrizeImageProps = {
  imageId: number
  name: string
  type: ActivityPrizeType
  isFallback?: boolean
  className?: string
  iconClassName?: string
}

export function PrizeImage(props: PrizeImageProps) {
  const imageUrl = usePrizeImageUrl(props.imageId)

  if (imageUrl) {
    return (
      <img
        src={imageUrl}
        alt={props.name}
        className={cn(
          'size-12 shrink-0 rounded-[10px] border border-slate-200/75 bg-slate-50/80 object-cover dark:border-white/[0.09] dark:bg-[#0c1320]/80',
          props.className
        )}
      />
    )
  }

  let fallbackIcon = (
    <Gift
      aria-hidden='true'
      className={cn(
        'size-5 text-amber-500 dark:text-amber-400',
        props.iconClassName
      )}
    />
  )
  if (props.type === 'quota' || props.isFallback) {
    fallbackIcon = (
      <Coins
        aria-hidden='true'
        className={cn(
          'size-5 text-teal-600 dark:text-teal-400',
          props.iconClassName
        )}
      />
    )
  } else if (props.type === 'thanks') {
    fallbackIcon = (
      <Sparkles
        aria-hidden='true'
        className={cn(
          'size-5 text-slate-400 dark:text-slate-500',
          props.iconClassName
        )}
      />
    )
  }

  return (
    <div
      className={cn(
        'flex size-12 shrink-0 items-center justify-center rounded-[10px] border border-slate-200/75 bg-slate-50/80 dark:border-white/[0.08] dark:bg-[#0c1320]/80',
        props.className
      )}
    >
      {fallbackIcon}
    </div>
  )
}
