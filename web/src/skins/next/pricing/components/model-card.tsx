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
import { ArrowRight, Check, Clock, Copy } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { PricingModel, TokenUnit } from '@/features/pricing/types'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { resolveCardPricing } from '../lib/pricing-display'

export type ModelCardProps = {
  model: PricingModel
  tokenUnit: TokenUnit
  showRechargePrice: boolean
  priceRate: number
  usdExchangeRate: number
  selectedGroup?: string
  now?: Date
  onSelect: (model: PricingModel) => void
}

function MetricTile(props: {
  label: string
  value: string
  unit: string
  className?: string
}) {
  return (
    <div
      className={cn(
        'min-w-0 rounded-[8px] border px-2.5 py-2.5',
        'border-slate-200/70 bg-slate-50/75',
        'dark:border-white/[0.05] dark:bg-[#0c1320]/70',
        props.className
      )}
    >
      <div className='text-muted-foreground truncate text-[11px] leading-tight'>
        {props.label}
      </div>
      <div className='text-foreground mt-1 truncate font-mono text-[13.5px] leading-snug font-semibold tabular-nums'>
        {props.value}
      </div>
      <div className='text-muted-foreground/75 mt-0.5 truncate text-[10px] leading-tight'>
        {props.unit}
      </div>
    </div>
  )
}

export function ModelCard(props: ModelCardProps) {
  const { t } = useTranslation()
  const { copiedText, copyToClipboard } = useCopyToClipboard({ notify: false })
  const isCopied = copiedText === props.model.model_name
  const tokenUnitLabel = props.tokenUnit === 'K' ? '1K' : '1M'
  const perTokenUnit = `/ ${tokenUnitLabel} tokens`

  const pricing = resolveCardPricing(props.model, {
    tokenUnit: props.tokenUnit,
    showRechargePrice: props.showRechargePrice,
    priceRate: props.priceRate,
    usdExchangeRate: props.usdExchangeRate,
    selectedGroup: props.selectedGroup,
    now: props.now,
  })

  const showPeakOffPeak = pricing.timePricing.hasTimePricing
  const showTiered = pricing.kind === 'token' && pricing.isMultiTier
  const showHeaderTiered = showTiered && !showPeakOffPeak
  const showFooterTiered = showTiered && showPeakOffPeak

  return (
    <article
      className={cn(
        'content-auto group relative flex flex-col rounded-[14px] border p-4 transition-all duration-200',
        'border-slate-200/80 bg-white/88 shadow-[0_8px_24px_-10px_rgb(15_23_42/0.09),0_1px_3px_rgb(15_23_42/0.04)] backdrop-blur-md',
        'hover:-translate-y-0.5 hover:border-teal-400/55 hover:shadow-[0_14px_30px_-10px_rgb(15_23_42/0.14)]',
        'dark:border-white/[0.08] dark:bg-[#141d2e]/84 dark:shadow-[0_10px_28px_-12px_rgb(0_0_0/0.55),inset_0_1px_0_rgb(255_255_255/0.04)]',
        'dark:hover:border-teal-400/40 dark:hover:bg-[#182336]/94'
      )}
    >
      <button
        type='button'
        onClick={() => props.onSelect(props.model)}
        aria-label={t('View {{model}} group pricing', {
          model: props.model.model_name,
        })}
        className='absolute inset-0 z-0 cursor-pointer rounded-[14px] focus-visible:ring-2 focus-visible:ring-teal-500/60 focus-visible:outline-none'
      />

      <div className='pointer-events-none flex items-center justify-between gap-2'>
        <div className='flex min-w-0 flex-1 items-center gap-2'>
          <span
            aria-hidden='true'
            className='flex size-5 shrink-0 items-center justify-center'
          >
            {getLobeIcon(props.model.icon || props.model.vendor_icon, 18)}
          </span>
          <h2
            title={props.model.model_name}
            className='text-foreground min-w-0 truncate text-[14.5px] font-semibold tracking-[-0.01em]'
          >
            {props.model.model_name}
          </h2>
        </div>

        <div className='flex shrink-0 items-center gap-1'>
          {showPeakOffPeak ? (
            <span
              data-slot='peak-off-peak-badge'
              className='inline-flex items-center gap-0.5 rounded-[6px] border border-amber-500/25 bg-amber-500/12 px-1.5 py-[3px] text-[10.5px] leading-none font-medium text-amber-700 dark:border-amber-400/25 dark:bg-amber-400/15 dark:text-amber-300'
            >
              <Clock aria-hidden='true' className='size-2.5 shrink-0' />
              <span>{t('Peak/Off-peak')}</span>
            </span>
          ) : null}
          {showHeaderTiered ? (
            <span
              data-slot='tiered-badge'
              className='inline-flex items-center rounded-[6px] border border-sky-500/25 bg-sky-500/12 px-1.5 py-[3px] text-[10.5px] leading-none font-medium text-sky-700 dark:border-sky-400/25 dark:bg-sky-400/15 dark:text-sky-300'
            >
              {t('Tiered')}
            </span>
          ) : null}
          <span
            data-slot='model-ratio-pill'
            className='inline-flex shrink-0 items-center rounded-[6px] bg-teal-500/12 px-2 py-[3px] font-mono text-[11.5px] leading-tight font-semibold text-teal-700 tabular-nums dark:bg-teal-400/15 dark:text-teal-300'
          >
            {pricing.displayRatio}x
          </span>
        </div>
      </div>

      <div className='pointer-events-none mt-3.5'>
        {pricing.kind === 'token' ? (
          <div className='grid grid-cols-3 gap-2'>
            <MetricTile
              label={t('Input')}
              value={pricing.input}
              unit={perTokenUnit}
            />
            <MetricTile
              label={t('Output')}
              value={pricing.output}
              unit={perTokenUnit}
            />
            <MetricTile
              label={t('Cached input')}
              value={pricing.cache}
              unit={perTokenUnit}
            />
          </div>
        ) : null}

        {pricing.kind === 'request' ? (
          <MetricTile
            label={t('Per Request')}
            value={pricing.price}
            unit={t('/ request')}
          />
        ) : null}

        {pricing.kind === 'expression' ? (
          <MetricTile
            label={t('Dynamic Pricing')}
            value={t('Custom rules')}
            unit={t('View group breakdown')}
          />
        ) : null}
      </div>

      <div className='mt-3.5 flex items-center justify-between gap-2'>
        <div className='flex items-center gap-1.5'>
          <button
            type='button'
            onClick={() => {
              void copyToClipboard(props.model.model_name)
            }}
            aria-label={
              isCopied
                ? t('Copied')
                : t('Copy {{model}}', { model: props.model.model_name })
            }
            className={cn(
              'relative z-10 inline-flex h-7 items-center gap-1.5 rounded-[7px] border px-2.5 text-xs font-medium transition-colors',
              'border-slate-200/90 bg-white/80 text-slate-600 hover:border-slate-300 hover:bg-slate-50 hover:text-slate-900',
              'dark:border-white/[0.10] dark:bg-white/[0.04] dark:text-slate-300 dark:hover:border-white/[0.20] dark:hover:bg-white/[0.08] dark:hover:text-white'
            )}
          >
            {isCopied ? (
              <>
                <Check
                  aria-hidden='true'
                  className='size-3.5 text-teal-600 dark:text-teal-300'
                />
                <span>{t('Copied')}</span>
              </>
            ) : (
              <>
                <Copy aria-hidden='true' className='size-3.5' />
                <span>{t('Copy')}</span>
              </>
            )}
          </button>

          {showFooterTiered ? (
            <span
              data-slot='tiered-badge'
              className='pointer-events-none inline-flex items-center rounded-[6px] border border-sky-500/25 bg-sky-500/10 px-1.5 py-[3px] text-[10.5px] leading-none font-medium text-sky-700 dark:border-sky-400/25 dark:bg-sky-400/15 dark:text-sky-300'
            >
              {t('Tiered')}
            </span>
          ) : null}
        </div>

        <ArrowRight
          aria-hidden='true'
          className='text-muted-foreground/70 pointer-events-none size-4 transition-transform duration-200 group-hover:translate-x-0.5 group-hover:text-teal-600 dark:group-hover:text-teal-300'
        />
      </div>
    </article>
  )
}
