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
import { Link } from '@tanstack/react-router'
import { ArrowRight, Check, ChevronRight, Clock, Copy, X } from 'lucide-react'
import { Fragment, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@/components/ui/dialog'
import { FILTER_ALL } from '@/features/pricing/constants'
import {
  getDynamicPriceEntries,
  getDynamicPricingTiers,
  isDynamicPricingModel,
} from '@/features/pricing/lib/dynamic-price'
import {
  getDisplayGroupRatio,
  isTokenBasedModel,
} from '@/features/pricing/lib/model-helpers'
import {
  formatFixedPrice,
  formatGroupPrice,
} from '@/features/pricing/lib/price'
import type { PricingModel, TokenUnit } from '@/features/pricing/types'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import {
  MISSING_PRICE,
  getGroupRatioRange,
  getPricingUnitCaption,
  getSortedModelGroups,
  type SortedModelGroup,
} from '../lib/pricing-display'
import {
  formatTimeRuleSummary,
  getTimePricingInfo,
  type TimePricingInfo,
} from '../lib/time-pricing'

export type GroupPricingDialogProps = {
  model: PricingModel | null
  usableGroup: Record<string, { desc: string; ratio: number }>
  groupRatio: Record<string, number>
  tokenUnit: TokenUnit
  showRechargePrice: boolean
  priceRate: number
  usdExchangeRate: number
  selectedGroup?: string
  now?: Date
  onClose: () => void
}

const TH_CLASS =
  'text-muted-foreground px-3 py-2.5 text-xs font-medium whitespace-nowrap sm:px-4'

function RatioPill(props: { children: string; className?: string }) {
  return (
    <span
      className={cn(
        'inline-flex shrink-0 items-center rounded-[6px] bg-teal-500/12 px-2 py-[3px] font-mono text-xs leading-tight font-semibold text-teal-700 tabular-nums dark:bg-teal-400/15 dark:text-teal-300',
        props.className
      )}
    >
      {props.children}
    </span>
  )
}

function TimePricingSection(props: { timePricing: TimePricingInfo }) {
  const { t } = useTranslation()

  if (!props.timePricing.hasTimePricing) {
    return null
  }

  return (
    <div
      data-slot='time-pricing-section'
      className='mb-4 rounded-[10px] border border-amber-500/20 bg-amber-500/[0.06] px-3.5 py-3 sm:px-4 dark:border-amber-400/20 dark:bg-amber-400/[0.07]'
    >
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='flex items-center gap-1.5 text-xs font-semibold text-amber-800 dark:text-amber-200'>
          <Clock aria-hidden='true' className='size-3.5 shrink-0' />
          <span>{t('Peak/Off-peak pricing')}</span>
        </div>
        {props.timePricing.hasActiveRule ? (
          <span className='inline-flex items-center rounded-full bg-teal-500/15 px-2 py-0.5 font-mono text-[11px] font-medium text-teal-700 tabular-nums dark:bg-teal-400/18 dark:text-teal-200'>
            {t('Current multiplier {{ratio}}x', {
              ratio: props.timePricing.activeMultiplier,
            })}
          </span>
        ) : null}
      </div>

      {props.timePricing.rules.length > 0 ? (
        <ul className='mt-2 space-y-1.5'>
          {props.timePricing.rules.map((rule) => (
            <li
              key={rule.id}
              data-active={rule.active ? 'true' : 'false'}
              className={cn(
                'flex flex-wrap items-center justify-between gap-2 rounded-[8px] px-2.5 py-1.5 text-xs',
                rule.active
                  ? 'border border-teal-500/25 bg-teal-500/10 text-foreground dark:border-teal-400/25 dark:bg-teal-400/14'
                  : 'bg-background/55 text-muted-foreground dark:bg-white/[0.03]'
              )}
            >
              <span className='min-w-0 font-mono text-[11.5px]'>
                {formatTimeRuleSummary(rule, t)}
              </span>
              <span className='flex shrink-0 items-center gap-1.5'>
                <span className='font-mono font-semibold text-amber-700 tabular-nums dark:text-amber-300'>
                  {rule.multiplier}x
                </span>
                {rule.active ? (
                  <span className='rounded-full bg-teal-600/15 px-1.5 py-0.5 text-[10px] font-medium text-teal-700 dark:bg-teal-400/20 dark:text-teal-200'>
                    {t('Active now')}
                  </span>
                ) : null}
              </span>
            </li>
          ))}
        </ul>
      ) : (
        <p className='text-muted-foreground mt-1.5 text-xs'>
          {t('Multiplier varies by time window. See model details for rules.')}
        </p>
      )}
    </div>
  )
}

function StandardGroupTable(props: {
  model: PricingModel
  groups: SortedModelGroup[]
  groupRatio: Record<string, number>
  tokenUnit: TokenUnit
  showRechargePrice: boolean
  priceRate: number
  usdExchangeRate: number
  highlightedGroup?: string
}) {
  const { t } = useTranslation()
  const isTokenBased = isTokenBasedModel(props.model)
  const hasCache = isTokenBased && props.model.cache_ratio != null

  return (
    <table className='w-full border-collapse text-sm'>
      <caption className='sr-only'>
        {t('Pricing by Group')} {props.model.model_name}
      </caption>
      <thead>
        <tr className='border-border/70 border-b bg-slate-50/90 dark:bg-white/[0.035]'>
          <th scope='col' className={cn(TH_CLASS, 'text-left')}>
            {t('Group')}
          </th>
          <th scope='col' className={cn(TH_CLASS, 'text-center')}>
            {t('Multiplier')}
          </th>
          {isTokenBased ? (
            <>
              <th scope='col' className={cn(TH_CLASS, 'text-right')}>
                {t('Input')}
              </th>
              <th scope='col' className={cn(TH_CLASS, 'text-right')}>
                {t('Output')}
              </th>
              <th scope='col' className={cn(TH_CLASS, 'text-right')}>
                {t('Cached input')}
              </th>
            </>
          ) : (
            <th scope='col' className={cn(TH_CLASS, 'text-right')}>
              {t('Price')}
            </th>
          )}
        </tr>
      </thead>
      <tbody>
        {props.groups.map((item) => {
          const isHighlighted = item.group === props.highlightedGroup
          return (
            <tr
              key={item.group}
              data-highlighted={isHighlighted ? 'true' : 'false'}
              className={cn(
                'border-border/55 border-b transition-colors last:border-b-0',
                isHighlighted
                  ? 'bg-teal-500/[0.09] dark:bg-teal-400/[0.12]'
                  : 'hover:bg-teal-500/[0.05] dark:hover:bg-teal-400/[0.06]'
              )}
            >
              <th
                scope='row'
                className='text-foreground px-3 py-2.5 text-left text-[13px] font-medium whitespace-nowrap sm:px-4'
              >
                {item.group}
              </th>
              <td className='px-3 py-2.5 text-center sm:px-4'>
                <RatioPill>{`${item.ratio}x`}</RatioPill>
              </td>
              {isTokenBased ? (
                <>
                  <td className='text-foreground px-3 py-2.5 text-right font-mono text-[13px] whitespace-nowrap tabular-nums sm:px-4'>
                    {formatGroupPrice(
                      props.model,
                      item.group,
                      'input',
                      props.tokenUnit,
                      props.showRechargePrice,
                      props.priceRate,
                      props.usdExchangeRate,
                      props.groupRatio
                    )}
                  </td>
                  <td className='text-foreground px-3 py-2.5 text-right font-mono text-[13px] whitespace-nowrap tabular-nums sm:px-4'>
                    {formatGroupPrice(
                      props.model,
                      item.group,
                      'output',
                      props.tokenUnit,
                      props.showRechargePrice,
                      props.priceRate,
                      props.usdExchangeRate,
                      props.groupRatio
                    )}
                  </td>
                  <td className='text-foreground px-3 py-2.5 text-right font-mono text-[13px] whitespace-nowrap tabular-nums sm:px-4'>
                    {hasCache
                      ? formatGroupPrice(
                          props.model,
                          item.group,
                          'cache',
                          props.tokenUnit,
                          props.showRechargePrice,
                          props.priceRate,
                          props.usdExchangeRate,
                          props.groupRatio
                        )
                      : MISSING_PRICE}
                  </td>
                </>
              ) : (
                <td className='text-foreground px-3 py-2.5 text-right font-mono text-[13px] whitespace-nowrap tabular-nums sm:px-4'>
                  {formatFixedPrice(
                    props.model,
                    item.group,
                    props.showRechargePrice,
                    props.priceRate,
                    props.usdExchangeRate,
                    props.groupRatio
                  )}
                </td>
              )}
            </tr>
          )
        })}
      </tbody>
    </table>
  )
}

function DynamicGroupTable(props: {
  model: PricingModel
  groups: SortedModelGroup[]
  tokenUnit: TokenUnit
  showRechargePrice: boolean
  priceRate: number
  usdExchangeRate: number
  timeMultiplier: number
  highlightedGroup?: string
}) {
  const { t } = useTranslation()
  const [expandedGroup, setExpandedGroup] = useState<string | null>(null)
  const tiers = getDynamicPricingTiers(props.model)

  if (tiers.length === 0) {
    return (
      <div className='text-muted-foreground space-y-2 p-4 text-sm'>
        <p>{t('Special billing expression')}</p>
        <code className='bg-background/80 block max-h-24 overflow-auto rounded-md border px-2.5 py-2 font-mono text-xs break-all'>
          {props.model.billing_expr}
        </code>
      </div>
    )
  }

  const firstTier = tiers[0]
  const fields = getDynamicPriceEntries(firstTier, {
    tokenUnit: props.tokenUnit,
    showRechargePrice: props.showRechargePrice,
    priceRate: props.priceRate,
    usdExchangeRate: props.usdExchangeRate,
    groupRatioMultiplier: 1,
  }).slice(0, 3)
  const hasMultipleTiers = tiers.length > 1

  return (
    <table className='w-full border-collapse text-sm'>
      <caption className='sr-only'>
        {t('Pricing by Group')} {props.model.model_name}
      </caption>
      <thead>
        <tr className='border-border/70 border-b bg-slate-50/90 dark:bg-white/[0.035]'>
          <th scope='col' className={cn(TH_CLASS, 'text-left')}>
            {t('Group')}
          </th>
          <th scope='col' className={cn(TH_CLASS, 'text-center')}>
            {t('Multiplier')}
          </th>
          {fields.map((field) => (
            <th
              key={field.field}
              scope='col'
              className={cn(TH_CLASS, 'text-right')}
            >
              {t(field.shortLabel)}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {props.groups.map((item) => {
          const isHighlighted = item.group === props.highlightedGroup
          const isExpanded = hasMultipleTiers && expandedGroup === item.group
          const effectiveRatio = item.ratio * props.timeMultiplier
          const lowestEntries = getDynamicPriceEntries(firstTier, {
            tokenUnit: props.tokenUnit,
            showRechargePrice: props.showRechargePrice,
            priceRate: props.priceRate,
            usdExchangeRate: props.usdExchangeRate,
            groupRatioMultiplier: effectiveRatio,
          })
          const lowestByField = new Map(
            lowestEntries.map((entry) => [entry.field, entry.formatted])
          )

          return (
            <Fragment key={item.group}>
              <tr
                data-highlighted={isHighlighted ? 'true' : 'false'}
                className={cn(
                  'border-border/55 border-b transition-colors last:border-b-0',
                  isHighlighted
                    ? 'bg-teal-500/[0.09] dark:bg-teal-400/[0.12]'
                    : 'hover:bg-teal-500/[0.05] dark:hover:bg-teal-400/[0.06]'
                )}
              >
                <th
                  scope='row'
                  className='text-foreground px-3 py-2.5 text-left text-[13px] font-medium whitespace-nowrap sm:px-4'
                >
                  {hasMultipleTiers ? (
                    <button
                      type='button'
                      aria-expanded={isExpanded}
                      aria-label={t('Expand {{group}} tier prices', {
                        group: item.group,
                      })}
                      onClick={() =>
                        setExpandedGroup(isExpanded ? null : item.group)
                      }
                      className='inline-flex items-center gap-1.5 text-left transition-colors hover:text-teal-700 dark:hover:text-teal-300'
                    >
                      <ChevronRight
                        aria-hidden='true'
                        className={cn(
                          'text-muted-foreground size-3.5 shrink-0 transition-transform',
                          isExpanded && 'rotate-90'
                        )}
                      />
                      <span>{item.group}</span>
                    </button>
                  ) : (
                    item.group
                  )}
                </th>
                <td className='px-3 py-2.5 text-center sm:px-4'>
                  <RatioPill>{`${item.ratio}x`}</RatioPill>
                </td>
                {fields.map((field) => (
                  <td
                    key={field.field}
                    className='text-foreground px-3 py-2.5 text-right font-mono text-[13px] whitespace-nowrap tabular-nums sm:px-4'
                  >
                    {lowestByField.get(field.field) ?? MISSING_PRICE}
                  </td>
                ))}
              </tr>

              {isExpanded
                ? tiers.map((tier, tierIndex) => {
                    const tierEntries = getDynamicPriceEntries(tier, {
                      tokenUnit: props.tokenUnit,
                      showRechargePrice: props.showRechargePrice,
                      priceRate: props.priceRate,
                      usdExchangeRate: props.usdExchangeRate,
                      groupRatioMultiplier: effectiveRatio,
                    })
                    const byField = new Map(
                      tierEntries.map((entry) => [entry.field, entry.formatted])
                    )
                    return (
                      <tr
                        key={`${item.group}-${tier.label || tierIndex}`}
                        className='border-border/40 bg-muted/25 border-b text-xs last:border-b-0 dark:bg-white/[0.02]'
                      >
                        <th
                          scope='row'
                          colSpan={2}
                          className='text-muted-foreground py-2 pr-4 pl-9 text-left font-normal'
                        >
                          {tier.label || t('Default')}
                        </th>
                        {fields.map((field) => (
                          <td
                            key={field.field}
                            className='text-muted-foreground px-4 py-2 text-right font-mono whitespace-nowrap tabular-nums'
                          >
                            {byField.get(field.field) ?? MISSING_PRICE}
                          </td>
                        ))}
                      </tr>
                    )
                  })
                : null}
            </Fragment>
          )
        })}
      </tbody>
    </table>
  )
}

export function GroupPricingDialog(props: GroupPricingDialogProps) {
  const { t } = useTranslation()
  const { copiedText, copyToClipboard } = useCopyToClipboard({ notify: false })

  const model = props.model
  const sortedGroups = useMemo(() => {
    if (!model) return []
    return getSortedModelGroups(model, props.usableGroup, props.groupRatio)
  }, [model, props.usableGroup, props.groupRatio])

  const timePricing = useMemo(() => {
    if (!model) {
      return {
        hasTimePricing: false,
        rules: [],
        activeMultiplier: 1,
        hasActiveRule: false,
      }
    }
    return getTimePricingInfo(model, props.now)
  }, [model, props.now])

  const isCopied = Boolean(model && copiedText === model.model_name)
  const isDynamic = model ? isDynamicPricingModel(model) : false
  const isTokenBased = model ? isTokenBasedModel(model) || isDynamic : true

  const ratioRange = model
    ? getGroupRatioRange(sortedGroups, getDisplayGroupRatio(model))
    : { minRatio: 1, hasMultipleRatios: false }

  const activeGroupFilter =
    props.selectedGroup && props.selectedGroup !== FILTER_ALL
      ? props.selectedGroup
      : undefined

  let highlightedGroup: string | undefined
  if (
    activeGroupFilter &&
    sortedGroups.some((item) => item.group === activeGroupFilter)
  ) {
    highlightedGroup = activeGroupFilter
  } else if (sortedGroups.length > 0) {
    highlightedGroup = sortedGroups[0].group
  }

  const unitCaption = getPricingUnitCaption(props.tokenUnit, isTokenBased, t)

  return (
    <Dialog
      open={model !== null}
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <DialogContent
        showCloseButton={false}
        overlayClassName='bg-slate-950/30 backdrop-blur-md dark:bg-black/60'
        className={cn(
          'flex flex-col gap-0 overflow-hidden rounded-[16px] border p-0 sm:max-w-[680px]',
          'border-white/90 bg-white/95 shadow-[0_24px_64px_-16px_rgb(15_23_42/0.22)] backdrop-blur-2xl',
          'dark:border-white/[0.10] dark:bg-[#162032]/95 dark:shadow-[0_28px_72px_-16px_rgb(0_0_0/0.75),inset_0_1px_0_rgb(255_255_255/0.06)]'
        )}
      >
        {model ? (
          <>
            <div className='border-border/70 flex min-w-0 items-center justify-between gap-2.5 border-b px-4 py-3.5 sm:gap-3 sm:px-6 sm:py-4'>
              <div className='flex min-w-0 flex-1 items-center gap-2 sm:gap-2.5'>
                <span
                  aria-hidden='true'
                  className='flex size-6 shrink-0 items-center justify-center sm:size-7'
                >
                  {getLobeIcon(model.icon || model.vendor_icon, 24)}
                </span>
                <DialogTitle className='text-foreground min-w-0 truncate text-base font-semibold tracking-tight sm:text-lg'>
                  {model.model_name}
                </DialogTitle>
                <RatioPill>
                  {ratioRange.hasMultipleRatios
                    ? t('from {{ratio}}x', { ratio: ratioRange.minRatio })
                    : `${ratioRange.minRatio}x`}
                </RatioPill>
              </div>

              <DialogDescription className='sr-only'>
                {t('Pricing by Group')} {model.model_name}
              </DialogDescription>

              <div className='flex shrink-0 items-center gap-1.5 sm:gap-2'>
                <button
                  type='button'
                  onClick={() => {
                    void copyToClipboard(model.model_name)
                  }}
                  className={cn(
                    'inline-flex h-8 items-center gap-1.5 rounded-[8px] border px-2.5 text-xs font-medium transition-colors sm:px-3',
                    'border-slate-200/90 bg-white/80 text-slate-700 hover:border-slate-300 hover:bg-slate-50 hover:text-slate-950',
                    'dark:border-white/[0.12] dark:bg-white/[0.04] dark:text-slate-200 dark:hover:border-white/[0.22] dark:hover:bg-white/[0.09] dark:hover:text-white'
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
                      <span className='hidden sm:inline'>
                        {t('Copy model name')}
                      </span>
                      <span className='sm:hidden'>{t('Copy')}</span>
                    </>
                  )}
                </button>

                <DialogClose
                  aria-label={t('Close')}
                  className={cn(
                    'inline-flex size-8 items-center justify-center rounded-full border transition-colors',
                    'border-slate-200/90 bg-white/80 text-slate-500 hover:border-slate-300 hover:bg-slate-50 hover:text-slate-900',
                    'dark:border-white/[0.12] dark:bg-white/[0.04] dark:text-slate-400 dark:hover:border-white/[0.22] dark:hover:bg-white/[0.09] dark:hover:text-white'
                  )}
                >
                  <X aria-hidden='true' className='size-4' />
                </DialogClose>
              </div>
            </div>

            <div className='min-w-0 px-4 py-4 sm:px-6 sm:py-5'>
              <TimePricingSection timePricing={timePricing} />

              <div className='mb-3 flex flex-wrap items-center justify-between gap-2'>
                <h3 className='text-foreground text-sm font-semibold'>
                  {t('Pricing by Group')}
                </h3>
                <span className='text-muted-foreground text-xs'>
                  {unitCaption}
                </span>
              </div>

              {sortedGroups.length === 0 ? (
                <p className='text-muted-foreground rounded-[10px] border border-dashed px-4 py-6 text-center text-sm'>
                  {t(
                    'This model is not available in any group, or no group pricing information is configured.'
                  )}
                </p>
              ) : (
                <div className='border-border/80 min-w-0 overflow-hidden rounded-[10px] border'>
                  <div className='max-h-[46vh] overflow-auto'>
                    {isDynamic ? (
                      <DynamicGroupTable
                        model={model}
                        groups={sortedGroups}
                        tokenUnit={props.tokenUnit}
                        showRechargePrice={props.showRechargePrice}
                        priceRate={props.priceRate}
                        usdExchangeRate={props.usdExchangeRate}
                        timeMultiplier={timePricing.activeMultiplier}
                        highlightedGroup={highlightedGroup}
                      />
                    ) : (
                      <StandardGroupTable
                        model={model}
                        groups={sortedGroups}
                        groupRatio={props.groupRatio}
                        tokenUnit={props.tokenUnit}
                        showRechargePrice={props.showRechargePrice}
                        priceRate={props.priceRate}
                        usdExchangeRate={props.usdExchangeRate}
                        highlightedGroup={highlightedGroup}
                      />
                    )}
                  </div>
                </div>
              )}
            </div>

            <div className='border-border/70 flex min-w-0 items-center justify-between gap-3 border-t px-4 py-3.5 sm:px-6'>
              <span className='text-muted-foreground text-xs tabular-nums'>
                {t('{{count}} available groups', {
                  count: sortedGroups.length,
                })}
              </span>

              <Link
                to='/pricing/$modelId'
                params={{ modelId: model.model_name }}
                className={cn(
                  'inline-flex h-9 shrink-0 items-center gap-1.5 rounded-[8px] bg-linear-to-b from-[#39bdb1] to-[#2fae9f] px-4 text-xs font-medium text-white',
                  'shadow-[0_6px_16px_-4px_rgb(47_174_159/0.38),0_2px_5px_-1px_rgb(15_23_42/0.06)] transition-[filter,box-shadow,transform] duration-200',
                  'hover:shadow-[0_8px_20px_-4px_rgb(47_174_159/0.5)] hover:brightness-[1.03] active:scale-[0.98]',
                  'dark:from-[#28baa9] dark:to-[#1ea699] dark:shadow-[0_6px_18px_-3px_rgb(38_182_168/0.46),0_0_14px_-2px_rgb(45_212_191/0.3)]'
                )}
              >
                <span>{t('View model details')}</span>
                <ArrowRight aria-hidden='true' className='size-3.5' />
              </Link>
            </div>
          </>
        ) : null}
      </DialogContent>
    </Dialog>
  )
}
