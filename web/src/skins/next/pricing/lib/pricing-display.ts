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
import {
  getDynamicDisplayGroupRatio,
  getDynamicPricingSummary,
  isDynamicPricingModel,
} from '@/features/pricing/lib/dynamic-price'
import {
  getAvailableGroups,
  getConfiguredGroupRatio,
  getDisplayGroupRatio,
  isTokenBasedModel,
} from '@/features/pricing/lib/model-helpers'
import { formatPrice, formatRequestPrice } from '@/features/pricing/lib/price'
import type { PricingModel, TokenUnit } from '@/features/pricing/types'
import { getCurrencyDisplay } from '@/lib/currency'

import { getTimePricingInfo, type TimePricingInfo } from './time-pricing'

export const MISSING_PRICE = '—'

export type SortedModelGroup = {
  group: string
  ratio: number
}

export type CardPricingOptions = {
  tokenUnit: TokenUnit
  showRechargePrice: boolean
  priceRate: number
  usdExchangeRate: number
  selectedGroup?: string
  now?: Date
}

export type ResolvedCardPricing =
  | {
      kind: 'token'
      input: string
      output: string
      cache: string
      displayRatio: number
      isDynamic: boolean
      isMultiTier: boolean
      timePricing: TimePricingInfo
    }
  | {
      kind: 'request'
      price: string
      displayRatio: number
      timePricing: TimePricingInfo
    }
  | {
      kind: 'expression'
      displayRatio: number
      timePricing: TimePricingInfo
    }

export function resolveCardPricing(
  model: PricingModel,
  options: CardPricingOptions
): ResolvedCardPricing {
  const isTokenBased = isTokenBasedModel(model)
  const isDynamic = isDynamicPricingModel(model)
  const displayRatio = getDisplayGroupRatio(model, options.selectedGroup)
  const timePricing = getTimePricingInfo(model, options.now)

  if (isDynamic) {
    const effectiveRatio =
      getDynamicDisplayGroupRatio(model, options.selectedGroup) *
      timePricing.activeMultiplier
    const summary = getDynamicPricingSummary(model, {
      tokenUnit: options.tokenUnit,
      showRechargePrice: options.showRechargePrice,
      priceRate: options.priceRate,
      usdExchangeRate: options.usdExchangeRate,
      groupRatioMultiplier: effectiveRatio,
    })

    if (!summary || summary.isSpecialExpression) {
      return {
        kind: 'expression',
        displayRatio,
        timePricing,
      }
    }

    const inputEntry = summary.primaryEntries.find(
      (entry) => entry.field === 'inputPrice'
    )
    const outputEntry = summary.primaryEntries.find(
      (entry) => entry.field === 'outputPrice'
    )
    const cacheEntry = summary.entries.find(
      (entry) => entry.field === 'cacheReadPrice'
    )

    return {
      kind: 'token',
      input: inputEntry?.formatted ?? MISSING_PRICE,
      output: outputEntry?.formatted ?? MISSING_PRICE,
      cache: cacheEntry?.formatted ?? MISSING_PRICE,
      displayRatio,
      isDynamic: true,
      isMultiTier: summary.tierCount > 1,
      timePricing,
    }
  }

  if (isTokenBased) {
    const hasCache = model.cache_ratio != null
    return {
      kind: 'token',
      input: formatPrice(
        model,
        'input',
        options.tokenUnit,
        options.showRechargePrice,
        options.priceRate,
        options.usdExchangeRate,
        options.selectedGroup
      ),
      output: formatPrice(
        model,
        'output',
        options.tokenUnit,
        options.showRechargePrice,
        options.priceRate,
        options.usdExchangeRate,
        options.selectedGroup
      ),
      cache: hasCache
        ? formatPrice(
            model,
            'cache',
            options.tokenUnit,
            options.showRechargePrice,
            options.priceRate,
            options.usdExchangeRate,
            options.selectedGroup
          )
        : MISSING_PRICE,
      displayRatio,
      isDynamic: false,
      isMultiTier: false,
      timePricing,
    }
  }

  return {
    kind: 'request',
    price: formatRequestPrice(
      model,
      options.showRechargePrice,
      options.priceRate,
      options.usdExchangeRate,
      options.selectedGroup
    ),
    displayRatio,
    timePricing,
  }
}

export function getSortedModelGroups(
  model: PricingModel,
  usableGroup: Record<string, { desc: string; ratio: number }>,
  groupRatio: Record<string, number>
): SortedModelGroup[] {
  const groups = getAvailableGroups(model, usableGroup)
  return groups
    .map((group) => ({
      group,
      ratio: getConfiguredGroupRatio(groupRatio, group),
    }))
    .sort((a, b) => {
      if (a.ratio !== b.ratio) return a.ratio - b.ratio
      return a.group.localeCompare(b.group)
    })
}

export function getGroupRatioRange(
  sortedGroups: SortedModelGroup[],
  fallbackRatio: number
): { minRatio: number; hasMultipleRatios: boolean } {
  if (sortedGroups.length === 0) {
    return { minRatio: fallbackRatio, hasMultipleRatios: false }
  }
  const minRatio = sortedGroups[0].ratio
  const maxRatio = sortedGroups.at(-1)?.ratio ?? minRatio
  return {
    minRatio,
    hasMultipleRatios: sortedGroups.length > 1 && maxRatio !== minRatio,
  }
}

export function getPricingUnitCaption(
  tokenUnit: TokenUnit,
  isTokenBased: boolean,
  t: (key: string, options?: Record<string, unknown>) => string
): string {
  const { config, meta } = getCurrencyDisplay()
  let currencyUnit = 'USD'
  if (config.quotaDisplayType === 'CNY') {
    currencyUnit = t('Yuan')
  } else if (config.quotaDisplayType === 'CUSTOM' && meta.kind === 'custom') {
    currencyUnit = meta.symbol
  }

  if (!isTokenBased) {
    return t('Unit: {{currency}} / request', { currency: currencyUnit })
  }

  const unitLabel = tokenUnit === 'K' ? t('1K tokens') : t('1M tokens')
  return t('Unit: {{currency}} / {{unit}}', {
    currency: currencyUnit,
    unit: unitLabel,
  })
}
