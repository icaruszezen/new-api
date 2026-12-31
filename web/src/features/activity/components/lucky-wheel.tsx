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
  getSectorTextColor,
  isLightHexColor,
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

const VIEWBOX_SIZE = 460
const CENTER = VIEWBOX_SIZE / 2
const OUTER_GOLD_RADIUS = 222
const LACQUER_RIM_RADIUS = 215
const BULB_RING_RADIUS = 205.5
const INNER_GOLD_RADIUS = 196
const WHEEL_RADIUS = 191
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
      const pt = polarToCartesian(CENTER, CENTER, BULB_RING_RADIUS, deg)
      return { idx, x: pt.x, y: pt.y, bright: idx % 2 === 0 }
    })
  }, [])

  let maxLabelChars = 5
  let fontSize = 10.5
  let thumbRadius = 13
  if (count <= 6) {
    maxLabelChars = 10
    fontSize = 13.5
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
      return (
        <circle
          cx={CENTER}
          cy={CENTER}
          r={WHEEL_RADIUS}
          fill='#7F1D1D'
          stroke='#F6D28B'
          strokeWidth='1.5'
        />
      )
    }
    if (count === 1) {
      const singlePrize = props.prizes[0]
      const singleColor = getPrizeSectorColor(singlePrize, 0)
      const singleTextColor = getSectorTextColor(singleColor)
      return (
        <g>
          <circle cx={CENTER} cy={CENTER} r={WHEEL_RADIUS} fill={singleColor} />
          <text
            x={CENTER}
            y={CENTER - 84}
            textAnchor='middle'
            fill={singleTextColor}
            fontSize='16'
            fontWeight='700'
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
      const textColor = getSectorTextColor(color)
      const lightSector = isLightHexColor(color)
      const imageUrl =
        prize.image_id > 0 ? imageUrls[prize.image_id] : undefined
      const isSoldOut = !prize.unlimited_stock && prize.remaining_stock <= 0
      const displayName = getSectorDisplayName(prize)

      const textRadius = imageUrl ? WHEEL_RADIUS * 0.78 : WHEEL_RADIUS * 0.65
      const thumbDist = WHEEL_RADIUS * 0.51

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
            opacity={isSoldOut ? 0.5 : 1}
            stroke='#F5D07E'
            strokeWidth='1.75'
          />
          <g
            transform={`translate(${textPos.x.toFixed(2)}, ${textPos.y.toFixed(2)}) rotate(${midDeg.toFixed(2)})`}
          >
            <text
              x='0'
              y='0'
              textAnchor='middle'
              dominantBaseline='middle'
              fill={textColor}
              fontSize={fontSize}
              fontWeight='700'
              letterSpacing='0.01em'
              style={{
                textShadow: lightSector
                  ? '0 1px 0 rgba(255,255,255,0.65)'
                  : '0 1px 3px rgba(74,8,16,0.52)',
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
                r={thumbRadius + 3.4}
                fill='url(#wheel-gold-rim-grad)'
              />
              <circle cx='0' cy='0' r={thumbRadius + 1.4} fill='#FFFDF7' />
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

  const isInteractive = !props.disabled && !props.spinning

  return (
    <div className='relative mx-auto flex w-full max-w-[384px] flex-col items-center select-none'>
      {/* Warm gold & ruby ambient spotlight behind wheel */}
      <div
        aria-hidden='true'
        className={cn(
          'pointer-events-none absolute inset-4 rounded-full bg-[radial-gradient(circle,rgba(253,224,139,0.34)_0%,rgba(239,68,68,0.22)_46%,transparent_72%)] blur-2xl transition-opacity duration-500',
          props.spinning ? 'opacity-100' : 'opacity-80'
        )}
      />

      {/* Sculpted 12 o'clock red-gold jewel pointer */}
      <div
        aria-hidden='true'
        className={cn(
          'pointer-events-none relative z-20 -mb-8 flex flex-col items-center drop-shadow-[0_10px_18px_rgba(58,4,10,0.48)]',
          props.spinning && 'activity-pointer-tick'
        )}
      >
        <svg width='52' height='62' viewBox='0 0 52 62'>
          <defs>
            <linearGradient
              id='wheel-pointer-gold-grad'
              x1='0'
              y1='0'
              x2='1'
              y2='1'
            >
              <stop offset='0%' stopColor='#FFF7D6' />
              <stop offset='42%' stopColor='#F5C451' />
              <stop offset='100%' stopColor='#A86812' />
            </linearGradient>
            <linearGradient
              id='wheel-pointer-ruby-grad'
              x1='0'
              y1='0'
              x2='0'
              y2='1'
            >
              <stop offset='0%' stopColor='#FB7185' />
              <stop offset='45%' stopColor='#DC2626' />
              <stop offset='100%' stopColor='#7F1D1D' />
            </linearGradient>
          </defs>
          <path
            d='M26 59 L8 22 A19 19 0 1 1 44 22 Z'
            fill='url(#wheel-pointer-gold-grad)'
            stroke='#FFFBEB'
            strokeWidth='1.75'
            strokeLinejoin='round'
          />
          <path
            d='M26 48 L15 23 A11.5 11.5 0 1 1 37 23 Z'
            fill='url(#wheel-pointer-ruby-grad)'
          />
          <circle
            cx='26'
            cy='21'
            r='6'
            fill='url(#wheel-pointer-gold-grad)'
            stroke='#7F1D1D'
            strokeWidth='1'
          />
          <circle cx='26' cy='21' r='3.1' fill='#FFFDF7' />
        </svg>
      </div>

      {/* Wheel frame */}
      <div className='relative z-10 aspect-square w-full'>
        <svg
          viewBox={`0 0 ${VIEWBOX_SIZE} ${VIEWBOX_SIZE}`}
          className='size-full drop-shadow-[0_22px_46px_rgba(64,6,12,0.48)] dark:drop-shadow-[0_26px_58px_rgba(0,0,0,0.72)]'
          role='img'
          aria-label={t('Lucky Wheel')}
        >
          <defs>
            <linearGradient
              id='wheel-gold-rim-grad'
              x1='0%'
              y1='0%'
              x2='100%'
              y2='100%'
            >
              <stop offset='0%' stopColor='#FFF6CC' />
              <stop offset='26%' stopColor='#F3C14B' />
              <stop offset='54%' stopColor='#B97719' />
              <stop offset='78%' stopColor='#FCE39B' />
              <stop offset='100%' stopColor='#9A5D12' />
            </linearGradient>
            <linearGradient
              id='wheel-lacquer-rim-grad'
              x1='0%'
              y1='0%'
              x2='0%'
              y2='100%'
            >
              <stop offset='0%' stopColor='#B91C2B' />
              <stop offset='50%' stopColor='#880D1B' />
              <stop offset='100%' stopColor='#620812' />
            </linearGradient>
            <radialGradient id='wheel-bulb-bright' cx='35%' cy='30%' r='70%'>
              <stop offset='0%' stopColor='#FFFFFF' />
              <stop offset='55%' stopColor='#FEF08A' />
              <stop offset='100%' stopColor='#F59E0B' />
            </radialGradient>
            <radialGradient id='wheel-bulb-warm' cx='35%' cy='30%' r='70%'>
              <stop offset='0%' stopColor='#FFF7ED' />
              <stop offset='60%' stopColor='#FDBA74' />
              <stop offset='100%' stopColor='#D97706' />
            </radialGradient>
            <radialGradient id='wheel-gloss-festive' cx='50%' cy='16%' r='76%'>
              <stop offset='0%' stopColor='rgba(255,250,235,0.24)' />
              <stop offset='48%' stopColor='rgba(255,255,255,0.03)' />
              <stop offset='100%' stopColor='rgba(74,8,16,0.16)' />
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

          {/* Outer brushed champagne-gold metallic bezel */}
          <circle
            cx={CENTER}
            cy={CENTER}
            r={OUTER_GOLD_RADIUS}
            fill='url(#wheel-gold-rim-grad)'
            stroke='rgba(255,251,235,0.75)'
            strokeWidth='1.5'
          />

          {/* Middle crimson lacquer bulb channel */}
          <circle
            cx={CENTER}
            cy={CENTER}
            r={LACQUER_RIM_RADIUS}
            fill='url(#wheel-lacquer-rim-grad)'
            stroke='rgba(92,8,17,0.7)'
            strokeWidth='1.5'
          />

          {/* Inner polished gold fillet ring */}
          <circle
            cx={CENTER}
            cy={CENTER}
            r={INNER_GOLD_RADIUS}
            fill='url(#wheel-gold-rim-grad)'
          />
          <circle
            cx={CENTER}
            cy={CENTER}
            r={WHEEL_RADIUS + 1.5}
            fill='#6B0B15'
          />

          {/* 24 animated marquee bulbs */}
          {rimDots.map((dot) => {
            let bulbClass = 'activity-bulb-odd'
            if (props.spinning) {
              bulbClass = 'activity-bulb-chase'
            } else if (dot.bright) {
              bulbClass = 'activity-bulb-even'
            }

            return (
              <g
                key={dot.idx}
                data-slot='lucky-wheel-bulb'
                className={bulbClass}
                style={
                  props.spinning
                    ? {
                        animationDelay: `${((dot.idx % 6) * 0.08).toFixed(2)}s`,
                      }
                    : undefined
                }
              >
                <circle
                  cx={dot.x}
                  cy={dot.y}
                  r={dot.bright ? 5.6 : 4.8}
                  fill='rgba(254, 240, 138, 0.24)'
                />
                <circle
                  cx={dot.x}
                  cy={dot.y}
                  r={dot.bright ? 4 : 3.2}
                  fill={
                    dot.bright
                      ? 'url(#wheel-bulb-bright)'
                      : 'url(#wheel-bulb-warm)'
                  }
                />
              </g>
            )
          })}

          {/* Rotating wheel disc */}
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
            {/* Fine watchmaking inner gold dotted trim */}
            <circle
              cx={CENTER}
              cy={CENTER}
              r={WHEEL_RADIUS - 6}
              fill='none'
              stroke='rgba(253, 230, 138, 0.45)'
              strokeWidth='1'
              strokeDasharray='2 5'
              pointerEvents='none'
            />
            <circle
              cx={CENTER}
              cy={CENTER}
              r={WHEEL_RADIUS}
              fill='url(#wheel-gloss-festive)'
              pointerEvents='none'
            />
            {/* Subtle hub shadow collar */}
            <circle
              cx={CENTER}
              cy={CENTER}
              r='53'
              fill='none'
              stroke='rgba(92, 8, 17, 0.26)'
              strokeWidth='8'
              pointerEvents='none'
            />
          </g>
        </svg>

        {/* Center tactile ruby-gold medallion spin button */}
        <button
          type='button'
          data-slot='lucky-wheel-spin-button'
          disabled={props.disabled || props.spinning}
          onClick={props.onSpin}
          aria-label={centerLabel}
          className={cn(
            'absolute top-1/2 left-1/2 z-10 flex size-24 -translate-x-1/2 -translate-y-1/2 flex-col items-center justify-center overflow-hidden rounded-full border-[4px] text-center font-bold tracking-tight transition-all duration-200 focus-visible:ring-4 focus-visible:ring-amber-200/75 focus-visible:outline-none sm:size-[104px]',
            isInteractive
              ? 'activity-hub-pulse cursor-pointer border-[#FCE29A] bg-[radial-gradient(circle_at_35%_24%,#FB7185_0%,#DC2626_38%,#A61221_78%,#6E0B15_100%)] text-[#FFFDF5] ring-2 ring-[#9E5F0B]/75 hover:scale-105 hover:brightness-105 active:scale-95'
              : 'cursor-not-allowed border-amber-200/45 bg-[radial-gradient(circle_at_35%_24%,#8F565A_0%,#663136_68%,#451C20_100%)] text-amber-100/80 shadow-[0_8px_20px_rgba(48,4,10,0.4)]'
          )}
        >
          {/* Specular dome sheen */}
          <span
            aria-hidden='true'
            className='pointer-events-none absolute inset-x-3 top-1.5 h-6 rounded-full bg-gradient-to-b from-white/35 to-transparent'
          />
          <span className='relative z-10 px-2 text-sm leading-tight drop-shadow-[0_1px_2px_rgba(74,8,16,0.55)] sm:text-[15.5px]'>
            {centerLabel}
          </span>
        </button>
      </div>

      {/* Sculpted red-gold pedestal cradle */}
      <div
        aria-hidden='true'
        className='pointer-events-none relative z-0 -mt-7 flex w-full justify-center'
      >
        <svg
          width='228'
          height='44'
          viewBox='0 0 228 44'
          className='w-[54%] max-w-[228px]'
        >
          <defs>
            <linearGradient
              id='wheel-pedestal-body'
              x1='0'
              y1='0'
              x2='0'
              y2='1'
            >
              <stop offset='0%' stopColor='#7C0B17' />
              <stop offset='100%' stopColor='#4A060E' />
            </linearGradient>
            <linearGradient
              id='wheel-pedestal-gold'
              x1='0'
              y1='0'
              x2='1'
              y2='0'
            >
              <stop offset='0%' stopColor='#A16207' />
              <stop offset='28%' stopColor='#FDE68A' />
              <stop offset='50%' stopColor='#FFF7D6' />
              <stop offset='72%' stopColor='#F5C451' />
              <stop offset='100%' stopColor='#9A5D12' />
            </linearGradient>
          </defs>
          <ellipse cx='114' cy='38' rx='98' ry='5.5' fill='rgba(40,4,8,0.45)' />
          <path
            d='M42 6 L186 6 L202 33 Q204 37 198 37 L30 37 Q24 37 26 33 Z'
            fill='url(#wheel-pedestal-body)'
            stroke='url(#wheel-pedestal-gold)'
            strokeWidth='1.75'
          />
          <rect
            x='22'
            y='33'
            width='184'
            height='5.5'
            rx='2.75'
            fill='url(#wheel-pedestal-gold)'
          />
        </svg>
      </div>
    </div>
  )
}
