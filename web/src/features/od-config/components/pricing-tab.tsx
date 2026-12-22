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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ArrowDownRight,
  ArrowUpRight,
  ChevronDown,
  ChevronUp,
  History,
  Loader2,
  Radar,
  Save,
  Sparkles,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { StatusBadge } from '@/components/status-badge'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { formatNumber, formatTimestampToDate } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import {
  listODPriceSnapshots,
  odConfigQueryKeys,
  probeODPricing,
  updateODModel,
  type ODModelView,
} from '../api'
import { PriceSimulatorCard } from './price-simulator-card'

interface PricingTabProps {
  models: ODModelView[]
  availableGroups: string[]
  groupRatios: Record<string, number>
}

export function PricingTab(props: PricingTabProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const supportedModels = useMemo(
    () => props.models.filter((m) => m.adapter_supported),
    [props.models]
  )

  const [selectedUpstream, setSelectedUpstream] = useState(
    supportedModels[0]?.upstream_model || 'kling-4.5-preview'
  )

  const activeModel = useMemo(
    () =>
      supportedModels.find((m) => m.upstream_model === selectedUpstream) ??
      supportedModels[0] ??
      null,
    [supportedModels, selectedUpstream]
  )

  const [billingMode, setBillingMode] = useState<'markup' | 'manual'>('markup')
  const [markupMultiplier, setMarkupMultiplier] = useState('1.2')
  const [draftInputs, setDraftInputs] = useState<Record<string, string>>({})
  const [historyOpen, setHistoryOpen] = useState(false)

  const activeModelSyncKey = activeModel
    ? [
        activeModel.upstream_model,
        activeModel.billing_mode,
        activeModel.markup_multiplier,
        JSON.stringify(activeModel.site_pricing),
      ].join('|')
    : ''

  useEffect(() => {
    if (!activeModel) {
      return
    }
    setBillingMode(activeModel.billing_mode || 'markup')
    setMarkupMultiplier(String(activeModel.markup_multiplier || 1.2))
    const nextInputs: Record<string, string> = {}
    const specs = activeModel.probe_specs ?? []
    for (const spec of specs) {
      const val = activeModel.site_pricing[spec.spec_key]
      nextInputs[spec.spec_key] = val !== undefined ? String(val) : ''
    }
    for (const [k, v] of Object.entries(activeModel.site_pricing)) {
      if (!(k in nextInputs)) {
        nextInputs[k] = String(v)
      }
    }
    setDraftInputs(nextInputs)
    // Re-initialize form only when model selection or persisted version changes
    // so background refetches never discard unsaved pricing edits.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeModelSyncKey])

  const snapshotsQuery = useQuery({
    queryKey: odConfigQueryKeys.snapshots(activeModel?.upstream_model || ''),
    queryFn: () => listODPriceSnapshots(activeModel?.upstream_model || '', 20),
    enabled: Boolean(activeModel?.upstream_model),
  })

  const probeMutation = useMutation({
    mutationFn: () => probeODPricing(activeModel?.upstream_model),
    onSuccess: (res) => {
      if (!res.success || !res.data) {
        toast.error(res.message || t('Failed to fetch live OD pricing'))
        return
      }
      toast.success(t('Live OpenDesign pricing updated'))
      void queryClient.invalidateQueries({ queryKey: odConfigQueryKeys.all })
    },
    onError: handleServerError,
  })

  const savePricingMutation = useMutation({
    mutationFn: (vars: {
      upstreamModel: string
      billingMode: 'markup' | 'manual'
      markupMultiplier: number
      sitePricing: Record<string, number>
    }) =>
      updateODModel(vars.upstreamModel, {
        billing_mode: vars.billingMode,
        markup_multiplier: vars.markupMultiplier,
        site_pricing: vars.sitePricing,
        clear_price_drift: true,
      }),
    onSuccess: (res) => {
      if (!res.success) {
        toast.error(res.message || t('Failed to save pricing'))
        return
      }
      toast.success(t('Site pricing saved and synced to ModelPrice'))
      void queryClient.invalidateQueries({ queryKey: odConfigQueryKeys.all })
    },
    onError: handleServerError,
  })

  const handleSavePricing = () => {
    if (!activeModel) {
      toast.error(t('No model selected'))
      return
    }
    const parsedPrices: Record<string, number> = {}
    const requiredKeys = new Set<string>([
      ...(activeModel.probe_specs ?? []).map((s) => s.spec_key),
      ...Object.keys(draftInputs),
    ])
    for (const k of requiredKeys) {
      const raw = (draftInputs[k] ?? '').trim()
      const num = raw === '' ? Number.NaN : Number(raw)
      if (!Number.isFinite(num) || num <= 0) {
        toast.error(
          t('Spec "{{spec}}" price must be greater than 0', { spec: k })
        )
        return
      }
      if (num > 10000) {
        toast.error(
          t('Spec "{{spec}}" price must be at most 10000', { spec: k })
        )
        return
      }
      parsedPrices[k] = num
    }
    const trimmedMultiplier = markupMultiplier.trim()
    const parsedMultiplier =
      trimmedMultiplier === '' ? Number.NaN : Number(trimmedMultiplier)
    if (
      !Number.isFinite(parsedMultiplier) ||
      parsedMultiplier <= 0 ||
      parsedMultiplier > 1000
    ) {
      toast.error(
        t('Markup multiplier must be greater than 0 and at most 1000')
      )
      return
    }
    savePricingMutation.mutate({
      upstreamModel: activeModel.upstream_model,
      billingMode,
      markupMultiplier: parsedMultiplier,
      sitePricing: parsedPrices,
    })
  }

  const draftNumericPricing = useMemo(() => {
    const out: Record<string, number> = {}
    for (const [k, raw] of Object.entries(draftInputs)) {
      const trimmed = raw.trim()
      const n = trimmed === '' ? Number.NaN : Number(trimmed)
      if (Number.isFinite(n) && n > 0 && n <= 10000) {
        out[k] = n
      }
    }
    return out
  }, [draftInputs])

  if (!activeModel) {
    return (
      <Card>
        <CardContent className='text-muted-foreground py-8 text-center text-sm'>
          {t('No supported OpenDesign models available yet.')}
        </CardContent>
      </Card>
    )
  }

  const specs = activeModel.probe_specs ?? [
    { spec_key: '480p', label: '480p', unit: 'second', payload: {} },
    { spec_key: '1080p', label: '1080p', unit: 'second', payload: {} },
  ]

  const formatSpecUnit = (unit: string) => {
    if (unit === 'second') {
      return t('second')
    }
    if (unit === 'image') {
      return t('image')
    }
    return unit
  }

  const latestSnapshotDiff = snapshotsQuery.data?.[0]?.diff ?? {}

  const applyMarkupFromLiveCost = () => {
    const trimmed = markupMultiplier.trim()
    const mult = trimmed === '' ? Number.NaN : Number(trimmed)
    if (!Number.isFinite(mult) || mult <= 0 || mult > 1000) {
      toast.error(
        t('Markup multiplier must be greater than 0 and at most 1000')
      )
      return
    }
    const next: Record<string, string> = { ...draftInputs }
    let appliedCount = 0
    for (const spec of specs) {
      const liveUSD = activeModel.upstream_pricing[spec.spec_key]?.usd
      const baseCost =
        liveUSD && liveUSD > 0
          ? liveUSD
          : activeModel.site_pricing[spec.spec_key]
      if (baseCost && baseCost > 0) {
        next[spec.spec_key] = String(
          Math.round(baseCost * mult * 10000) / 10000
        )
        appliedCount++
      }
    }
    setDraftInputs(next)
    setBillingMode('markup')
    if (appliedCount > 0) {
      toast.success(t('Applied markup multiplier to all specs'))
    }
  }

  return (
    <div className='space-y-4'>
      {supportedModels.length > 1 && (
        <div className='flex flex-wrap items-center gap-2'>
          <Label className='text-xs'>{t('Model')}:</Label>
          {supportedModels.map((m) => (
            <Button
              key={m.upstream_model}
              type='button'
              size='sm'
              variant={
                m.upstream_model === activeModel.upstream_model
                  ? 'default'
                  : 'outline'
              }
              onClick={() => setSelectedUpstream(m.upstream_model)}
            >
              {m.upstream_model}
            </Button>
          ))}
        </div>
      )}

      <Card>
        <CardHeader>
          <div className='flex flex-wrap items-center justify-between gap-3'>
            <div>
              <CardTitle className='text-base'>
                {t('Live OpenDesign Upstream Pricing')}
              </CardTitle>
              <CardDescription>
                {t(
                  'Probe real-time OpenDesign pricing estimates for {{model}} and compare against your current site rates.',
                  { model: activeModel.upstream_model }
                )}
              </CardDescription>
            </div>
            <div className='flex flex-wrap items-center gap-2'>
              {activeModel.last_price_probe_at > 0 && (
                <span className='text-muted-foreground text-xs'>
                  {t('Last probed: {{time}}', {
                    time: formatTimestampToDate(
                      activeModel.last_price_probe_at
                    ),
                  })}
                </span>
              )}
              <Button
                type='button'
                size='sm'
                onClick={() => probeMutation.mutate()}
                disabled={probeMutation.isPending}
              >
                {probeMutation.isPending ? (
                  <Loader2 className='mr-1.5 h-4 w-4 animate-spin' />
                ) : (
                  <Radar className='mr-1.5 h-4 w-4' />
                )}
                {t('Fetch Live OD Pricing')}
              </Button>
            </div>
          </div>
        </CardHeader>
        <CardContent className='space-y-3'>
          <div className='overflow-x-auto'>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('Spec')}</TableHead>
                  <TableHead>{t('Live OD Rate (USD)')}</TableHead>
                  <TableHead>{t('Live OD Credits')}</TableHead>
                  <TableHead>{t('Plan Billing Status')}</TableHead>
                  <TableHead>{t('Change vs Previous')}</TableHead>
                  <TableHead>{t('Current Site Rate')}</TableHead>
                  <TableHead>{t('Projected Margin')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {specs.map((spec) => {
                  const upstream = activeModel.upstream_pricing[spec.spec_key]
                  const drift =
                    activeModel.price_drift[spec.spec_key] ??
                    latestSnapshotDiff[spec.spec_key]
                  const sitePrice =
                    draftNumericPricing[spec.spec_key] ??
                    activeModel.site_pricing[spec.spec_key] ??
                    0
                  const liveUSD = upstream?.usd ?? 0
                  const hasProbedRate = Boolean(
                    upstream && (liveUSD > 0 || upstream.waiver_applied)
                  )
                  const marginPct =
                    hasProbedRate && sitePrice > 0
                      ? ((sitePrice - liveUSD) / sitePrice) * 100
                      : null

                  let planStatusBadge = (
                    <span className='text-muted-foreground text-xs'>
                      {t('Not probed yet')}
                    </span>
                  )
                  if (upstream) {
                    planStatusBadge = upstream.waiver_applied ? (
                      <StatusBadge
                        label={t('Plan Waiver')}
                        variant='success'
                        size='sm'
                        copyable={false}
                      />
                    ) : (
                      <StatusBadge
                        label={t('Usage-billed · Top Model Credits')}
                        variant='warning'
                        size='sm'
                        copyable={false}
                      />
                    )
                  }

                  return (
                    <TableRow key={spec.spec_key}>
                      <TableCell className='font-medium'>
                        {spec.label} / {formatSpecUnit(spec.unit)}
                        {spec.spec_key === activeModel.base_price_spec_key && (
                          <Badge
                            variant='secondary'
                            className='ml-1.5 text-[10px]'
                          >
                            {t('Base')}
                          </Badge>
                        )}
                      </TableCell>
                      <TableCell className='font-mono text-xs'>
                        {hasProbedRate ? `$${liveUSD.toFixed(4)}` : '-'}
                      </TableCell>
                      <TableCell className='font-mono text-xs'>
                        {hasProbedRate
                          ? formatNumber(upstream?.credits ?? 0)
                          : '-'}
                      </TableCell>
                      <TableCell>{planStatusBadge}</TableCell>
                      <TableCell className='font-mono text-xs'>
                        {drift ? (
                          <span
                            className={
                              drift.pct > 0
                                ? 'text-destructive inline-flex items-center gap-0.5'
                                : 'inline-flex items-center gap-0.5 text-emerald-600 dark:text-emerald-400'
                            }
                          >
                            {drift.pct > 0 ? (
                              <ArrowUpRight className='h-3.5 w-3.5' />
                            ) : (
                              <ArrowDownRight className='h-3.5 w-3.5' />
                            )}
                            {drift.pct > 0 ? '+' : ''}
                            {drift.pct.toFixed(2)}%
                          </span>
                        ) : (
                          <span className='text-muted-foreground'>—</span>
                        )}
                      </TableCell>
                      <TableCell className='font-mono text-xs'>
                        ${sitePrice.toFixed(4)}
                      </TableCell>
                      <TableCell className='font-mono text-xs'>
                        {marginPct !== null ? (
                          <span
                            className={
                              marginPct >= 0
                                ? 'text-emerald-600 dark:text-emerald-400'
                                : 'text-destructive font-semibold'
                            }
                          >
                            {marginPct.toFixed(2)}%
                          </span>
                        ) : (
                          '-'
                        )}
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          </div>

          <div className='border-t pt-2'>
            <Button
              type='button'
              variant='ghost'
              size='sm'
              className='text-xs'
              onClick={() => setHistoryOpen((prev) => !prev)}
            >
              <History className='mr-1.5 h-3.5 w-3.5' />
              {t('Price Snapshot History')} ({snapshotsQuery.data?.length ?? 0})
              {historyOpen ? (
                <ChevronUp className='ml-1 h-3.5 w-3.5' />
              ) : (
                <ChevronDown className='ml-1 h-3.5 w-3.5' />
              )}
            </Button>

            {historyOpen && (
              <div className='mt-2 overflow-x-auto rounded-md border'>
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{t('Probed At')}</TableHead>
                      <TableHead>{t('Source')}</TableHead>
                      <TableHead>{t('Rates (USD)')}</TableHead>
                      <TableHead>{t('Drift')}</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {(snapshotsQuery.data ?? []).length === 0 ? (
                      <TableRow>
                        <TableCell
                          colSpan={4}
                          className='text-muted-foreground py-4 text-center text-xs'
                        >
                          {t('No price snapshots recorded yet')}
                        </TableCell>
                      </TableRow>
                    ) : (
                      (snapshotsQuery.data ?? []).map((snap) => (
                        <TableRow key={snap.id}>
                          <TableCell className='font-mono text-xs'>
                            {formatTimestampToDate(snap.probed_at)}
                          </TableCell>
                          <TableCell>
                            <Badge variant='outline' className='text-[11px]'>
                              {snap.source === 'scheduled'
                                ? t('Scheduled')
                                : t('Manual')}
                            </Badge>
                          </TableCell>
                          <TableCell className='font-mono text-xs'>
                            {Object.entries(snap.pricing)
                              .map(
                                ([k, v]) => `${k}: $${Number(v.usd).toFixed(4)}`
                              )
                              .join(' · ')}
                          </TableCell>
                          <TableCell>
                            {snap.has_drift ? (
                              <StatusBadge
                                label={t('Drift Detected')}
                                variant='warning'
                                size='sm'
                                copyable={false}
                              />
                            ) : (
                              <span className='text-muted-foreground text-xs'>
                                {t('Normal')}
                              </span>
                            )}
                          </TableCell>
                        </TableRow>
                      ))
                    )}
                  </TableBody>
                </Table>
              </div>
            )}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className='text-base'>
            {t('Site Billing Standard')}
          </CardTitle>
          <CardDescription>
            {t(
              'Choose markup multiplier quick-fill or manually configure independent USD per-second rates for each resolution.'
            )}
          </CardDescription>
        </CardHeader>
        <CardContent className='space-y-4'>
          <div className='flex flex-wrap items-end gap-3'>
            <div className='flex items-center gap-1'>
              <Button
                type='button'
                size='sm'
                variant={billingMode === 'markup' ? 'default' : 'outline'}
                onClick={() => setBillingMode('markup')}
              >
                {t('Markup Multiplier')}
              </Button>
              <Button
                type='button'
                size='sm'
                variant={billingMode === 'manual' ? 'default' : 'outline'}
                onClick={() => setBillingMode('manual')}
              >
                {t('Manual Spec Pricing')}
              </Button>
            </div>

            <div className='flex items-end gap-2'>
              <div className='space-y-1'>
                <Label htmlFor='od-markup-mult' className='text-xs'>
                  {t('Multiplier (x)')}
                </Label>
                <Input
                  id='od-markup-mult'
                  type='number'
                  step='0.05'
                  min='0.1'
                  max='1000'
                  value={markupMultiplier}
                  onChange={(e) => setMarkupMultiplier(e.target.value)}
                  className='h-8 w-28 font-mono text-xs'
                />
              </div>
              <Button
                type='button'
                size='sm'
                variant='secondary'
                onClick={applyMarkupFromLiveCost}
              >
                <Sparkles className='mr-1.5 h-3.5 w-3.5' />
                {t('Apply from Live Cost')}
              </Button>
            </div>
          </div>

          <div className='grid gap-4 sm:grid-cols-2'>
            {specs.map((spec) => (
              <div key={spec.spec_key} className='space-y-1.5'>
                <Label htmlFor={`od-rate-${spec.spec_key}`}>
                  {t('{{spec}} Site Rate (USD / {{unit}})', {
                    spec: spec.label,
                    unit: formatSpecUnit(spec.unit),
                  })}
                </Label>
                <Input
                  id={`od-rate-${spec.spec_key}`}
                  type='number'
                  step='0.0001'
                  min='0.0001'
                  value={draftInputs[spec.spec_key] ?? ''}
                  onChange={(e) => {
                    setBillingMode('manual')
                    setDraftInputs((prev) => ({
                      ...prev,
                      [spec.spec_key]: e.target.value,
                    }))
                  }}
                  className='font-mono'
                />
              </div>
            ))}
          </div>

          <Alert>
            <AlertDescription className='text-xs'>
              {t(
                'Saving syncs the base spec ({{baseSpec}}) rate into new-api ModelPrice for "{{publicModel}}". User group ratios are applied automatically during checkout.',
                {
                  baseSpec: activeModel.base_price_spec_key || '1080p',
                  publicModel: activeModel.public_model,
                }
              )}
            </AlertDescription>
          </Alert>

          <Button
            type='button'
            onClick={handleSavePricing}
            disabled={savePricingMutation.isPending}
          >
            {savePricingMutation.isPending ? (
              <Loader2 className='mr-1.5 h-4 w-4 animate-spin' />
            ) : (
              <Save className='mr-1.5 h-4 w-4' />
            )}
            {t('Save Site Pricing & Sync')}
          </Button>
        </CardContent>
      </Card>

      <PriceSimulatorCard
        model={activeModel}
        draftSitePricing={draftNumericPricing}
        availableGroups={props.availableGroups}
        groupRatios={props.groupRatios}
      />
    </div>
  )
}
