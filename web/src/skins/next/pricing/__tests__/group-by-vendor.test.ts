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
import { describe, expect, test } from 'vitest'

import type { PricingModel } from '@/features/pricing/types'

import {
  OTHER_VENDOR_GROUP_ID,
  groupModelsByVendor,
} from '../lib/group-by-vendor'

function model(name: string, overrides?: Partial<PricingModel>): PricingModel {
  return {
    id: 1,
    model_name: name,
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 1,
    enable_groups: ['default'],
    ...overrides,
  }
}

describe('groupModelsByVendor', () => {
  test('returns an empty list when there are no models', () => {
    expect(groupModelsByVendor([])).toEqual([])
  })

  test('puts models without a vendor name into Other at the end', () => {
    const groups = groupModelsByVendor([
      model('orphan-a'),
      model('orphan-b', { vendor_id: 9 }),
    ])

    expect(groups).toHaveLength(1)
    expect(groups[0]?.id).toBe(OTHER_VENDOR_GROUP_ID)
    expect(groups[0]?.name).toBe('')
    expect(groups[0]?.models.map((item) => item.model_name)).toEqual([
      'orphan-a',
      'orphan-b',
    ])
  })

  test('orders featured vendors first, remaining vendors by count descending, and Other last', () => {
    const groups = groupModelsByVendor([
      model('local-model'),
      model('kimi-1', { vendor_name: 'Moonshot', vendor_icon: 'Moonshot' }),
      model('mistral-1', { vendor_name: 'Mistral' }),
      model('mistral-2', { vendor_name: 'Mistral' }),
      model('grok-4', { vendor_name: 'Grok', vendor_icon: 'Grok' }),
      model('llama-4', { vendor_name: 'Meta', vendor_icon: 'Meta' }),
      model('qwen-3', { vendor_name: 'Qwen', vendor_icon: 'Qwen' }),
      model('deepseek-r1', {
        vendor_name: 'DeepSeek',
        vendor_icon: 'DeepSeek',
      }),
      model('gemini-3-pro', { vendor_name: 'Google', vendor_icon: 'Google' }),
      model('claude-sonnet-4', {
        vendor_name: 'Anthropic',
        vendor_icon: 'Claude',
      }),
      model('gpt-4o', { vendor_name: 'OpenAI', vendor_icon: 'OpenAI' }),
    ])

    expect(groups.map((group) => group.id)).toEqual([
      'OpenAI',
      'Anthropic',
      'Google',
      'DeepSeek',
      'Qwen',
      'Meta',
      'Grok',
      'Mistral',
      'Moonshot',
      OTHER_VENDOR_GROUP_ID,
    ])
  })

  test('keeps input order inside a vendor and fills a missing icon later', () => {
    const groups = groupModelsByVendor([
      model('gpt-4o-mini', { vendor_name: 'OpenAI' }),
      model('gpt-4o', { vendor_name: 'OpenAI', vendor_icon: 'OpenAI' }),
    ])

    expect(groups).toHaveLength(1)
    expect(groups[0]?.models.map((item) => item.model_name)).toEqual([
      'gpt-4o-mini',
      'gpt-4o',
    ])
    expect(groups[0]?.icon).toBe('OpenAI')
  })
})
