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
import { beforeEach, describe, expect, test } from 'vitest'

import { formatDynamicUnitPrice } from '@/features/pricing/lib/dynamic-price'
import type { PricingModel } from '@/features/pricing/types'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import {
  MISSING_PRICE,
  getGroupRatioRange,
  getPricingUnitCaption,
  getSortedModelGroups,
  resolveCardPricing,
} from '../lib/pricing-display'

function tokenModel(overrides?: Partial<PricingModel>): PricingModel {
  return {
    id: 1,
    model_name: 'gpt-4o',
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 4,
    cache_ratio: 0.5,
    enable_groups: ['default', 'vip', 'promo'],
    group_ratio: { default: 1, vip: 0.8, promo: 0.25 },
    ...overrides,
  }
}

describe('pricing display helpers', () => {
  beforeEach(() => {
    useSystemConfigStore.setState((state) => ({
      ...state,
      config: {
        ...state.config,
        currency: { ...DEFAULT_CURRENCY_CONFIG, quotaDisplayType: 'USD' },
      },
    }))
  })

  test('resolves token card pricing with selected group ratio and missing cache placeholder', () => {
    const model = tokenModel({ cache_ratio: null })
    const resolved = resolveCardPricing(model, {
      tokenUnit: 'M',
      showRechargePrice: false,
      priceRate: 1,
      usdExchangeRate: 1,
      selectedGroup: 'vip',
    })

    expect(resolved.kind).toBe('token')
    if (resolved.kind !== 'token') return
    expect(resolved.displayRatio).toBe(0.8)
    expect(resolved.cache).toBe(MISSING_PRICE)
  })

  test('resolves per-request models into a single request price entry', () => {
    const model = tokenModel({ quota_type: 1, model_price: 0.2 })
    const resolved = resolveCardPricing(model, {
      tokenUnit: 'M',
      showRechargePrice: false,
      priceRate: 1,
      usdExchangeRate: 1,
    })

    expect(resolved.kind).toBe('request')
    if (resolved.kind !== 'request') return
    expect(resolved.displayRatio).toBe(0.25)
    expect(resolved.price).toBe('$0.05')
  })

  test('applies active peak/off-peak time multiplier to dynamic card prices', () => {
    const model = tokenModel({
      billing_mode: 'tiered_expr',
      billing_expr:
        '(tier("base", p * 4 + c * 16 + cr * 0.4)) * (hour("UTC") >= 21 || hour("UTC") < 6 ? 0.5 : 1)',
      enable_groups: ['default'],
      group_ratio: { default: 1 },
    })

    const offPeak = resolveCardPricing(model, {
      tokenUnit: 'M',
      showRechargePrice: false,
      priceRate: 1,
      usdExchangeRate: 1,
      now: new Date('2026-06-15T22:00:00Z'),
    })

    expect(offPeak.kind).toBe('token')
    if (offPeak.kind !== 'token') return
    expect(offPeak.timePricing.hasTimePricing).toBe(true)
    expect(offPeak.timePricing.activeMultiplier).toBe(0.5)
    expect(offPeak.input).toBe(
      formatDynamicUnitPrice(4, {
        tokenUnit: 'M',
        showRechargePrice: false,
        priceRate: 1,
        usdExchangeRate: 1,
        groupRatioMultiplier: 0.5,
      })
    )
  })

  test('sorts available groups by multiplier ascending and computes ratio range', () => {
    const model = tokenModel({
      enable_groups: ['default', 'vip', 'promo', 'alpha'],
      group_ratio: { default: 1, vip: 0.8, promo: 0.25, alpha: 0.25 },
    })
    const usableGroup = {
      default: { desc: 'Default', ratio: 1 },
      vip: { desc: 'VIP', ratio: 0.8 },
      promo: { desc: 'Promo', ratio: 0.25 },
      alpha: { desc: 'Alpha', ratio: 0.25 },
    }

    const sorted = getSortedModelGroups(
      model,
      usableGroup,
      model.group_ratio || {}
    )
    expect(sorted.map((item) => item.group)).toEqual([
      'alpha',
      'promo',
      'vip',
      'default',
    ])

    expect(getGroupRatioRange(sorted, 1)).toEqual({
      minRatio: 0.25,
      hasMultipleRatios: true,
    })

    expect(getGroupRatioRange([{ group: 'default', ratio: 1 }], 1)).toEqual({
      minRatio: 1,
      hasMultipleRatios: false,
    })
  })

  test('builds unit caption from the configured display currency', () => {
    const t = (key: string, opts?: Record<string, unknown>) => {
      if (key === 'Unit: {{currency}} / {{unit}}') {
        return `Unit: ${opts?.currency} / ${opts?.unit}`
      }
      if (key === 'Unit: {{currency}} / request') {
        return `Unit: ${opts?.currency} / request`
      }
      return key
    }

    expect(getPricingUnitCaption('M', true, t)).toBe('Unit: USD / 1M tokens')
    expect(getPricingUnitCaption('M', false, t)).toBe('Unit: USD / request')

    useSystemConfigStore.setState((state) => ({
      ...state,
      config: {
        ...state.config,
        currency: { ...DEFAULT_CURRENCY_CONFIG, quotaDisplayType: 'CNY' },
      },
    }))
    expect(getPricingUnitCaption('M', true, t)).toBe('Unit: Yuan / 1M tokens')
  })
})
