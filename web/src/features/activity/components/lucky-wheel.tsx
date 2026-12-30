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
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { usePrizeImageUrlMap } from '../hooks/use-prize-image-url'
import {
  describeSectorPath,
  getPrizeSectorColor,
  polarToCartesian,
  truncateSectorLabel,
} from '../lib/wheel-math'
import type { ActivityPrize } from '../types'

type LuckyWheelProps = {
  prizes: ActivityPrize[]
  rotation: number
  spinning: boolean
  disabled: boolean
  disabledLabel?: string
  fallbackPrizeEnabled?: boolean
  fallbackPrizeName?: string
  onSpin: () => void
}

const VIEWBOX_SIZE = 440
const CENTER = VIEWBOX_SIZE / 2
const OUTER_RIM_RADIUS = 212
const WHEEL_RADIUS = 192
const DOT_COUNT = 24

export function LuckyWheel(props: LuckyWheelProps) {
  const { t } = useTranslation()

  const imageIds = useMemo(
    () => props.prizes.map((p) => p.image_id),
    [props.prizes]
  )
  const imageUrls = usePrizeImageUrlMap(imageIds)

  const count = props.prizes.length
  const sliceAngle = count > 0 ? 360 / count : 360

  const rimDots = useMemo(() => {
    return Array.from({ length: DOT_COUNT }, (_, idx) => {
      const deg = (idx * 360) / DOT_COUNT
      const pt = polarToCartesian(CENTER, CENTER, OUTER_RIM_RADIUS - 10, deg)
      return { idx, x: pt.x, y: pt.y, bright: idx % 2 === 0 }
    })
  }, [])

  let maxLabelChars = 5
  let fontSize = 10
  let thumbRadius = 13
  if (count <= 6) {
    maxLabelChars = 10
    fontSize = 13
    thumbRadius = 22
  } else if (count <= 10) {
    maxLabelChars = 7
    fontSize = 11.5
    thumbRadius = 17
  }

  let centerLabel = t('Spin')
  if (props.spinning) {
    centerLabel = t('Spinning')
  } else if (props.disabled && props.disabledLabel) {
    centerLabel = props.disabledLabel
  }

  const getSectorDisplayName = (prize: ActivityPrize): string => {
    if (props.fallbackPrizeEnabled && prize.type === 'thanks') {
      const customName = props.fallbackPrizeName?.trim()
      if (customName) {
        return customName
      }
      return t('Guaranteed Prize')
    }
    return prize.name
  }

  const renderWheelSectors = () => {
    if (count === 0) {
      return <circle cx={CENTER} cy={CENTER} r={WHEEL_RADIUS} fill='#1E293B' />
    }
    if (count === 1) {
      const singlePrize = props.prizes[0]
      return (
        <g>
          <circle
            cx={CENTER}
            cy={CENTER}
            r={WHEEL_RADIUS}
            fill={getPrizeSectorColor(singlePrize, 0)}
          />
          <text
            x={CENTER}
            y={CENTER - 82}
            textAnchor='middle'
            fill='#FFFFFF'
            fontSize='16'
            fontWeight='600'
          >
            {truncateSectorLabel(getSectorDisplayName(singlePrize), 16)}
          </text>
        </g>
      )
    }

    return props.prizes.map((prize, idx) => {
      const startDeg = idx * sliceAngle
      const endDeg = (idx + 1) * sliceAngle
      const midDeg = startDeg + sliceAngle / 2
      const color = getPrizeSectorColor(prize, idx)
      const imageUrl =
        prize.image_id > 0 ? imageUrls[prize.image_id] : undefined
      const isSoldOut = !prize.unlimited_stock && prize.remaining_stock <= 0
      const displayName = getSectorDisplayName(prize)

      const textRadius = imageUrl ? WHEEL_RADIUS * 0.78 : WHEEL_RADIUS * 0.65
      const thumbDist = WHEEL_RADIUS * 0.52

      const textPos = polarToCartesian(CENTER, CENTER, textRadius, midDeg)
      const thumbPos = polarToCartesian(CENTER, CENTER, thumbDist, midDeg)

      return (
        <g key={prize.id}>
          <path
            d={describeSectorPath(
              CENTER,
              CENTER,
              WHEEL_RADIUS,
              startDeg,
              endDeg
            )}
            fill={color}
            opacity={isSoldOut ? 0.5 : 0.96}
            stroke='rgba(255,255,255,0.38)'
            strokeWidth='1.5'
          />
          <g
            transform={`translate(${textPos.x.toFixed(2)}, ${textPos.y.toFixed(2)}) rotate(${midDeg.toFixed(2)})`}
          >
            <text
              x='0'
              y='0'
              textAnchor='middle'
              dominantBaseline='middle'
              fill='#FFFFFF'
              fontSize={fontSize}
              fontWeight='600'
              style={{
                textShadow: '0 1px 4px rgba(15,23,42,0.45)',
              }}
            >
              {truncateSectorLabel(displayName, maxLabelChars)}
            </text>
          </g>
          {imageUrl && (
            <g
              transform={`translate(${thumbPos.x.toFixed(2)}, ${thumbPos.y.toFixed(2)}) rotate(${midDeg.toFixed(2)})`}
            >
              <circle
                cx='0'
                cy='0'
                r={thumbRadius + 2.5}
                fill='rgba(255,255,255,0.92)'
              />
              <image
                href={imageUrl}
                x={-thumbRadius}
                y={-thumbRadius}
                width={thumbRadius * 2}
                height={thumbRadius * 2}
                preserveAspectRatio='xMidYMid slice'
                clipPath={`url(#wheel-prize-clip-${prize.id})`}
              />
            </g>
          )}
        </g>
      )
    })
  }

  return (
    <div className='relative mx-auto flex w-full max-w-[420px] flex-col items-center select-none'>
      {/* Soft ambient teal glow behind the wheel */}
      <div
        aria-hidden='true'
        className='pointer-events-none absolute inset-6 rounded-full bg-teal-400/18 blur-3xl dark:bg-teal-400/14'
      />

      {/* Top fixed Next-UI pointer */}
      <div
        aria-hidden='true'
        className='pointer-events-none relative z-20 -mb-6 flex flex-col items-center drop-shadow-[0_8px_16px_rgba(15,23,42,0.28)]'
      >
        <svg width='44' height='52' viewBox='0 0 44 52'>
          <defs>
            <linearGradient
              id='wheel-pointer-next-grad'
              x1='0'
              y1='0'
              x2='0'
              y2='1'
            >
              <stop offset='0%' stopColor='#5EEAD4' />
              <stop offset='50%' stopColor='#15B597' />
              <stop offset='100%' stopColor='#0F766E' />
            </linearGradient>
          </defs>
          <path
            d='M22 50 L6 18 A16 16 0 1 1 38 18 Z'
            fill='url(#wheel-pointer-next-grad)'
            stroke='#FFFFFF'
            strokeWidth='2.5'
            strokeLinejoin='round'
          />
          <circle cx='22' cy='18' r='5.5' fill='#FFFFFF' />
        </svg>
      </div>

      {/* Wheel frame */}
      <div className='relative aspect-square w-full'>
        <svg
          viewBox={`0 0 ${VIEWBOX_SIZE} ${VIEWBOX_SIZE}`}
          className='size-full drop-shadow-[0_20px_44px_rgba(15,23,42,0.16)] dark:drop-shadow-[0_24px_56px_rgba(0,0,0,0.65)]'
          role='img'
          aria-label={t('Lucky Wheel')}
        >
          <defs>
            <linearGradient
              id='wheel-bezel-next-grad'
              x1='0%'
              y1='0%'
              x2='100%'
              y2='100%'
            >
              <stop offset='0%' stopColor='#334155' />
              <stop offset='50%' stopColor='#0F172A' />
              <stop offset='100%' stopColor='#1E293B' />
            </linearGradient>
            <radialGradient
              id='wheel-gloss-next-grad'
              cx='50%'
              cy='18%'
              r='72%'
            >
              <stop offset='0%' stopColor='rgba(255,255,255,0.22)' />
              <stop offset='55%' stopColor='rgba(255,255,255,0.02)' />
              <stop offset='100%' stopColor='rgba(15,23,42,0.16)' />
            </radialGradient>
            {props.prizes.map((prize) => (
              <clipPath
                key={`clip-${prize.id}`}
                id={`wheel-prize-clip-${prize.id}`}
              >
                <circle cx='0' cy='0' r={thumbRadius} />
              </clipPath>
            ))}
          </defs>

          {/* Outer sleek obsidian bezel with hairline border */}
          <circle
            cx={CENTER}
            cy={CENTER}
            r={OUTER_RIM_RADIUS}
            fill='url(#wheel-bezel-next-grad)'
            stroke='rgba(255,255,255,0.22)'
            strokeWidth='2'
          />
          <circle
            cx={CENTER}
            cy={CENTER}
            r={WHEEL_RADIUS + 4}
            fill='#0B1220'
            stroke='rgba(255,255,255,0.12)'
            strokeWidth='1'
          />

          {/* Decorative teal & pearl LED indicators */}
          {rimDots.map((dot) => (
            <circle
              key={dot.idx}
              cx={dot.x}
              cy={dot.y}
              r={dot.bright ? 3.8 : 2.8}
              fill={dot.bright ? '#5EEAD4' : '#E2E8F0'}
              opacity={props.spinning && !dot.bright ? 0.45 : 0.92}
            />
          ))}

          {/* Rotating wheel group */}
          <g
            data-slot='lucky-wheel-rotor'
            style={{
              transformOrigin: `${CENTER}px ${CENTER}px`,
              transform: `rotate(${props.rotation}deg)`,
              transition: props.spinning
                ? 'transform 4.4s cubic-bezier(0.14, 0.85, 0.16, 1)'
                : 'none',
            }}
          >
            {renderWheelSectors()}
            <circle
              cx={CENTER}
              cy={CENTER}
              r={WHEEL_RADIUS}
              fill='url(#wheel-gloss-next-grad)'
              pointerEvents='none'
            />
          </g>
        </svg>

        {/* Center interactive Next-UI hub button */}
        <button
          type='button'
          data-slot='lucky-wheel-spin-button'
          disabled={props.disabled || props.spinning}
          onClick={props.onSpin}
          aria-label={centerLabel}
          className={cn(
            'absolute top-1/2 left-1/2 z-10 flex size-24 -translate-x-1/2 -translate-y-1/2 flex-col items-center justify-center rounded-full border-[3.5px] border-white/95 text-center font-semibold tracking-tight transition-all duration-200 focus-visible:ring-4 focus-visible:ring-teal-400/50 focus-visible:outline-none sm:size-26',
            props.disabled || props.spinning
              ? 'cursor-not-allowed bg-slate-600/95 text-white/80 shadow-[0_8px_20px_rgba(15,23,42,0.3)] dark:bg-slate-700'
              : 'cursor-pointer bg-gradient-to-b from-[#1fc4a4] via-[#15b597] to-[#0f967d] text-white shadow-[0_12px_28px_-4px_rgba(21,181,151,0.55),0_4px_12px_rgba(15,23,42,0.28)] hover:scale-105 hover:brightness-105 active:scale-95'
          )}
        >
          <span className='px-2 text-sm leading-tight sm:text-[15px]'>
            {centerLabel}
          </span>
        </button>
      </div>
    </div>
  )
}
