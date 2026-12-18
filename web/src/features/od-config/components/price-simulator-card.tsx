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
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { Calculator } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { Slider } from '@/components/ui/slider'
import { formatNumber } from '@/lib/format'

import { odConfigQueryKeys, simulateODPricing, type ODModelView } from '../api'

interface PriceSimulatorCardProps {
  model: ODModelView
  draftSitePricing: Record<string, number>
  availableGroups: string[]
  groupRatios: Record<string, number>
}

const DEFAULT_SPECS = [
  { spec_key: '480p', label: '480p', unit: 'second', payload: {} },
  { spec_key: '1080p', label: '1080p', unit: 'second', payload: {} },
]
const DEFAULT_GROUPS = ['default']

export function PriceSimulatorCard(props: PriceSimulatorCardProps) {
  const { t } = useTranslation()
  const specs = useMemo(
    () => props.model.probe_specs ?? DEFAULT_SPECS,
    [props.model.probe_specs]
  )
  const groupsList = useMemo(
    () =>
      props.availableGroups.length > 0 ? props.availableGroups : DEFAULT_GROUPS,
    [props.availableGroups]
  )

  const minDuration =
    typeof props.model.capabilities?.min_duration === 'number' &&
    props.model.capabilities.min_duration > 0
      ? Math.floor(props.model.capabilities.min_duration)
      : 3
  const maxDuration =
    typeof props.model.capabilities?.max_duration === 'number' &&
    props.model.capabilities.max_duration >= minDuration
      ? Math.floor(props.model.capabilities.max_duration)
      : 45

  const [resolution, setResolution] = useState(
    props.model.base_price_spec_key || specs[0]?.spec_key || '1080p'
  )
  const [duration, setDuration] = useState(() =>
    Math.min(Math.max(10, minDuration), maxDuration)
  )
  const [group, setGroup] = useState(groupsList[0] || 'default')

  useEffect(() => {
    setDuration((prev) => Math.min(Math.max(prev, minDuration), maxDuration))
  }, [minDuration, maxDuration])

  useEffect(() => {
    if (!specs.some((s) => s.spec_key === resolution)) {
      setResolution(
        props.model.base_price_spec_key || specs[0]?.spec_key || '1080p'
      )
    }
  }, [
    props.model.upstream_model,
    props.model.base_price_spec_key,
    resolution,
    specs,
  ])

  useEffect(() => {
    if (!groupsList.includes(group)) {
      setGroup(groupsList[0] || 'default')
    }
  }, [groupsList, group])

  const draftKey = JSON.stringify(props.draftSitePricing)
  const [debouncedParams, setDebouncedParams] = useState({
    upstreamModel: props.model.upstream_model,
    resolution,
    duration,
    group,
    draftKey,
    sitePricing: props.draftSitePricing,
  })

  useEffect(() => {
    const timer = setTimeout(() => {
      setDebouncedParams({
        upstreamModel: props.model.upstream_model,
        resolution,
        duration,
        group,
        draftKey,
        sitePricing: props.draftSitePricing,
      })
    }, 150)
    return () => clearTimeout(timer)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.model.upstream_model, resolution, duration, group, draftKey])

  const simulateQuery = useQuery({
    queryKey: [
      ...odConfigQueryKeys.all,
      'simulate',
      debouncedParams.upstreamModel,
      debouncedParams.resolution,
      debouncedParams.duration,
      debouncedParams.group,
      debouncedParams.draftKey,
    ],
    queryFn: async () => {
      const res = await simulateODPricing({
        upstream_model: debouncedParams.upstreamModel,
        resolution: debouncedParams.resolution,
        duration: debouncedParams.duration,
        group: debouncedParams.group,
        site_pricing: debouncedParams.sitePricing,
      })
      if (!res.success || !res.data) {
        return null
      }
      return res.data
    },
    placeholderData: keepPreviousData,
  })

  const result = simulateQuery.data ?? null

  return (
    <Card>
      <CardHeader className='pb-3'>
        <CardTitle className='flex items-center gap-2 text-base'>
          <Calculator className='h-4 w-4' />
          {t('Interactive Pricing Simulator')}
        </CardTitle>
        <CardDescription>
          {t(
            'Preview exact upstream cost, user quota charge, and profit margin using your draft site rates and group multipliers (local calculation, zero upstream cost).'
          )}
        </CardDescription>
      </CardHeader>
      <CardContent className='space-y-4'>
        <div className='grid gap-4 md:grid-cols-3'>
          <div className='space-y-2'>
            <Label>{t('Resolution')}</Label>
            <div className='flex flex-wrap gap-1.5'>
              {specs.map((spec) => (
                <Button
                  key={spec.spec_key}
                  type='button'
                  size='sm'
                  variant={resolution === spec.spec_key ? 'default' : 'outline'}
                  onClick={() => setResolution(spec.spec_key)}
                >
                  {spec.label}
                </Button>
              ))}
            </div>
          </div>

          <div className='space-y-2'>
            <div className='flex items-center justify-between'>
              <Label>{t('Duration')}</Label>
              <span className='font-mono text-xs font-medium'>{duration}s</span>
            </div>
            <Slider
              min={minDuration}
              max={maxDuration}
              step={1}
              value={[duration]}
              onValueChange={(val) => {
                const next = Array.isArray(val) ? val[0] : val
                if (typeof next === 'number') {
                  setDuration(next)
                }
              }}
            />
          </div>

          <div className='space-y-2'>
            <Label htmlFor='od-sim-group'>{t('Site Group')}</Label>
            <select
              id='od-sim-group'
              value={group}
              onChange={(e) => setGroup(e.target.value)}
              className='border-input bg-background flex h-9 w-full rounded-md border px-3 py-1 text-sm shadow-xs'
            >
              {groupsList.map((g) => (
                <option key={g} value={g}>
                  {g} ({props.groupRatios[g] ?? 1}x)
                </option>
              ))}
            </select>
          </div>
        </div>

        {result && (
          <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-4'>
            <div className='bg-muted/40 rounded-lg border p-3'>
              <div className='text-muted-foreground text-xs'>
                {t('Estimated OD Cost')}
              </div>
              <div className='mt-1 font-mono text-lg font-semibold'>
                ${result.upstream_cost_usd.toFixed(4)}
              </div>
              <div className='text-muted-foreground font-mono text-[11px]'>
                ${result.upstream_unit_usd.toFixed(4)} / s
              </div>
            </div>

            <div className='bg-muted/40 rounded-lg border p-3'>
              <div className='text-muted-foreground text-xs'>
                {t('User Charge (USD)')}
              </div>
              <div className='mt-1 font-mono text-lg font-semibold'>
                ${result.site_charge_usd.toFixed(4)}
              </div>
              <div className='text-muted-foreground font-mono text-[11px]'>
                {formatNumber(result.site_charge_quota)} {t('Quota')}
              </div>
            </div>

            <div className='bg-muted/40 rounded-lg border p-3'>
              <div className='text-muted-foreground text-xs'>
                {t('Estimated Profit')}
              </div>
              <div
                className={
                  result.profit_usd >= 0
                    ? 'mt-1 font-mono text-lg font-semibold text-emerald-600 dark:text-emerald-400'
                    : 'mt-1 font-mono text-lg font-semibold text-red-600 dark:text-red-400'
                }
              >
                {result.profit_usd >= 0 ? '+' : '-'}$
                {Math.abs(result.profit_usd).toFixed(4)}
              </div>
              <div className='text-muted-foreground font-mono text-[11px]'>
                {t('Group ratio')}: {result.group_ratio}x
              </div>
            </div>

            <div className='bg-muted/40 rounded-lg border p-3'>
              <div className='text-muted-foreground text-xs'>
                {t('Estimated Margin')}
              </div>
              <div
                className={
                  result.profit_margin_pct >= 0
                    ? 'mt-1 font-mono text-lg font-semibold text-emerald-600 dark:text-emerald-400'
                    : 'mt-1 font-mono text-lg font-semibold text-red-600 dark:text-red-400'
                }
              >
                {result.profit_margin_pct.toFixed(2)}%
              </div>
              <div className='text-muted-foreground font-mono text-[11px]'>
                {t('Res ratio')}: {result.resolution_ratio.toFixed(4)}
              </div>
            </div>
          </div>
        )}
      </CardContent>
    </Card>
  )
}
