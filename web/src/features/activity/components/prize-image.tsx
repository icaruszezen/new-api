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
          'size-12 shrink-0 rounded-[12px] border border-red-200/70 bg-[#FFF7F3] object-cover dark:border-amber-200/15 dark:bg-[#14070B]',
          props.className
        )}
      />
    )
  }

  let fallbackIcon = (
    <Gift
      aria-hidden='true'
      className={cn(
        'size-5 text-[#C81E2B] dark:text-amber-300',
        props.iconClassName
      )}
    />
  )
  let containerTone =
    'border-amber-300/65 bg-gradient-to-br from-red-50 via-amber-50/90 to-orange-50/70 dark:border-amber-300/20 dark:from-red-950/70 dark:via-[#2A0E14] dark:to-amber-950/40'

  if (props.type === 'quota' || props.isFallback) {
    fallbackIcon = (
      <Coins
        aria-hidden='true'
        className={cn(
          'size-5 text-[#B45309] dark:text-amber-300',
          props.iconClassName
        )}
      />
    )
    containerTone =
      'border-amber-300/60 bg-gradient-to-br from-amber-50 to-orange-50/80 dark:border-amber-300/20 dark:from-amber-950/55 dark:to-[#24100C]'
  } else if (props.type === 'thanks') {
    fallbackIcon = (
      <Sparkles
        aria-hidden='true'
        className={cn(
          'size-5 text-rose-400/90 dark:text-rose-300/70',
          props.iconClassName
        )}
      />
    )
    containerTone =
      'border-red-200/50 bg-[#FFF6F2] dark:border-white/[0.08] dark:bg-[#180A0F]'
  }

  return (
    <div
      className={cn(
        'flex size-12 shrink-0 items-center justify-center rounded-[12px] border',
        containerTone,
        props.className
      )}
    >
      {fallbackIcon}
    </div>
  )
}
