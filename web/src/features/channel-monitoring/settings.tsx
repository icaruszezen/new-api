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
import { useQuery } from '@tanstack/react-query'
import {
  ArrowDown,
  ArrowUp,
  DatabaseBackup,
  Pencil,
  Plus,
  RotateCcw,
  Trash2,
} from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { getGroups } from '@/features/users/api'
import { getLobeIcon } from '@/lib/lobe-icon'

import { getChannelMonitoringConfig } from './api'
import {
  MonitorDialog,
  type MonitorFormValues,
} from './components/monitor-dialog'
import {
  CACHE_RATE_SCOPE_PERIOD,
  DEFAULT_MAX_CACHE_RATE_PERIOD_HOURS,
  MAX_MONITORS,
  UPTIME_SCOPE_ALL,
  formatCacheRateOffset,
  normalizeCacheRatePeriodHours,
  normalizeCacheRateScope,
  normalizeUptimeScope,
  probeEndpointBadgeLabel,
} from './constants'
import { useResetMonitor } from './hooks/use-reset-monitor'
import { useSaveMonitors } from './hooks/use-save-monitors'
import type { AdminMonitor } from './types'

function MonitorRow(props: {
  monitor: AdminMonitor
  isFirst: boolean
  isLast: boolean
  maxCacheRatePeriodHours: number
  onEdit: () => void
  onRemove: () => void
  onMove: (direction: -1 | 1) => void
  onReset?: () => void
  onResetCacheRate?: () => void
  disabled?: boolean
}) {
  const { t } = useTranslation()
  const uptimeScopeLabel =
    normalizeUptimeScope(props.monitor.uptime_scope) === UPTIME_SCOPE_ALL
      ? t('All historical samples')
      : t('Last 4 hours')
  const cacheScope = normalizeCacheRateScope(props.monitor.cache_rate_scope)
  const cacheRateLabel =
    cacheScope === CACHE_RATE_SCOPE_PERIOD
      ? t('Cache rate: last {{hours}}h', {
          hours: normalizeCacheRatePeriodHours(
            props.monitor.cache_rate_period_hours,
            props.maxCacheRatePeriodHours
          ),
        })
      : t('Cache rate: all requests')
  const offsetText = formatCacheRateOffset(props.monitor.cache_rate_offset)
  const probeEndpointLabel = probeEndpointBadgeLabel(
    props.monitor.probe_endpoint_type
  )

  return (
    <li className='border-border/60 bg-card flex flex-wrap items-center gap-3 rounded-lg border px-3 py-2.5'>
      <span aria-hidden='true' className='flex shrink-0 items-center'>
        {getLobeIcon(props.monitor.resolved_icon, 20)}
      </span>

      <div className='min-w-0 flex-1'>
        <div className='flex flex-wrap items-center gap-2'>
          <span className='truncate text-sm font-medium'>
            {props.monitor.name}
          </span>
          {!props.monitor.enabled && (
            <Badge variant='secondary'>{t('Disabled')}</Badge>
          )}
          {probeEndpointLabel ? (
            <Badge variant='outline' className='font-mono text-[11px]'>
              {probeEndpointLabel}
            </Badge>
          ) : null}
          {offsetText ? (
            <Badge variant='outline' className='font-mono text-[11px]'>
              {t('Cache offset {{offset}}', { offset: offsetText })}
            </Badge>
          ) : null}
        </div>
        <div className='text-muted-foreground truncate text-xs'>
          {props.monitor.group} · {t('Probe model')}: {props.monitor.model} ·{' '}
          {uptimeScopeLabel} · {cacheRateLabel}
        </div>
      </div>

      <div className='flex shrink-0 items-center gap-1'>
        <Button
          type='button'
          variant='ghost'
          size='icon'
          aria-label={t('Move up')}
          disabled={props.disabled || props.isFirst}
          onClick={() => props.onMove(-1)}
        >
          <ArrowUp className='size-4' />
        </Button>
        <Button
          type='button'
          variant='ghost'
          size='icon'
          aria-label={t('Move down')}
          disabled={props.disabled || props.isLast}
          onClick={() => props.onMove(1)}
        >
          <ArrowDown className='size-4' />
        </Button>
        {props.onResetCacheRate && (
          <Button
            type='button'
            variant='ghost'
            size='icon'
            aria-label={t('Reset cache rate')}
            title={t('Reset cache rate')}
            disabled={props.disabled}
            onClick={props.onResetCacheRate}
          >
            <DatabaseBackup className='size-4' />
          </Button>
        )}
        {props.onReset && (
          <Button
            type='button'
            variant='ghost'
            size='icon'
            aria-label={t('Reset history')}
            title={t('Reset history')}
            disabled={props.disabled}
            onClick={props.onReset}
          >
            <RotateCcw className='size-4' />
          </Button>
        )}
        <Button
          type='button'
          variant='ghost'
          size='icon'
          aria-label={t('Edit')}
          disabled={props.disabled}
          onClick={props.onEdit}
        >
          <Pencil className='size-4' />
        </Button>
        <Button
          type='button'
          variant='ghost'
          size='icon'
          aria-label={t('Delete')}
          disabled={props.disabled}
          onClick={props.onRemove}
        >
          <Trash2 className='text-destructive size-4' />
        </Button>
      </div>
    </li>
  )
}

export function ChannelMonitoringSettings() {
  const { t } = useTranslation()

  const configQuery = useQuery({
    queryKey: ['channel-monitoring-config'],
    queryFn: getChannelMonitoringConfig,
  })
  const groupsQuery = useQuery({
    queryKey: ['groups'],
    queryFn: getGroups,
  })
  const {
    saveMonitors,
    setEnabled,
    setShowCacheRate,
    setCacheRateExcludeUncached,
    isSaving,
  } = useSaveMonitors()
  const {
    resetMonitor,
    isResetting,
    resetMonitorCacheRate,
    isResettingCacheRate,
  } = useResetMonitor()

  const [monitors, setMonitors] = useState<AdminMonitor[]>([])
  const [enabled, setEnabledState] = useState(false)
  const [showCacheRate, setShowCacheRateState] = useState(false)
  const [excludeUncached, setExcludeUncachedState] = useState(false)
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editIndex, setEditIndex] = useState<number | null>(null)
  const [resetTarget, setResetTarget] = useState<AdminMonitor | null>(null)
  const [resetCacheTarget, setResetCacheTarget] = useState<AdminMonitor | null>(
    null
  )

  const maxCacheRatePeriodHours =
    configQuery.data?.max_cache_rate_period_hours ??
    DEFAULT_MAX_CACHE_RATE_PERIOD_HOURS

  useEffect(() => {
    if (!configQuery.data) return
    setMonitors(configQuery.data.monitors)
    setEnabledState(configQuery.data.enabled)
    setShowCacheRateState(Boolean(configQuery.data.show_cache_rate))
    setExcludeUncachedState(
      Boolean(configQuery.data.cache_rate_exclude_uncached)
    )
  }, [configQuery.data])

  const handleToggleEnabled = async (checked: boolean) => {
    setEnabledState(checked)
    const ok = await setEnabled(checked)
    if (!ok) setEnabledState(!checked)
  }

  const handleToggleShowCacheRate = async (checked: boolean) => {
    setShowCacheRateState(checked)
    const ok = await setShowCacheRate(checked)
    if (!ok) setShowCacheRateState(!checked)
  }

  const handleToggleExcludeUncached = async (checked: boolean) => {
    setExcludeUncachedState(checked)
    const ok = await setCacheRateExcludeUncached(checked)
    if (!ok) setExcludeUncachedState(!checked)
  }

  const persistInFlight = useRef(false)
  const persist = async (next: AdminMonitor[]) => {
    if (persistInFlight.current) return
    persistInFlight.current = true
    const previous = monitors
    setMonitors(next)
    // A rejected save must not leave the optimistic list on screen, otherwise
    // the admin sees a monitor that the server never accepted.
    try {
      if (!(await saveMonitors(next))) {
        setMonitors(previous)
      }
    } finally {
      persistInFlight.current = false
    }
  }

  const handleSave = (values: MonitorFormValues) => {
    const previous = editIndex === null ? undefined : monitors[editIndex]
    // Switching a monitor to another group starts a fresh monitor identity so
    // the previous group's history is not attached to the new group.
    const nextId =
      previous && previous.group === values.group ? previous.id : ''
    const base: AdminMonitor = {
      id: nextId,
      name: values.name,
      group: values.group,
      model: values.model,
      probe_endpoint_type: values.probe_endpoint_type,
      icon: values.icon,
      enabled: values.enabled,
      uptime_scope: values.uptime_scope,
      cache_rate_scope: values.cache_rate_scope,
      cache_rate_period_hours:
        values.cache_rate_scope === CACHE_RATE_SCOPE_PERIOD
          ? values.cache_rate_period_hours
          : 0,
      cache_rate_offset: values.cache_rate_offset,
      sort: editIndex === null ? monitors.length : monitors[editIndex].sort,
      resolved_icon: values.icon,
    }
    const next =
      editIndex === null
        ? [...monitors, base]
        : monitors.map((monitor, index) =>
            index === editIndex ? base : monitor
          )
    void persist(next)
  }

  const handleMove = (index: number, direction: -1 | 1) => {
    const target = index + direction
    if (target < 0 || target >= monitors.length) return
    const next = [...monitors]
    ;[next[index], next[target]] = [next[target], next[index]]
    void persist(next)
  }

  const openAddDialog = () => {
    if (monitors.length >= MAX_MONITORS) {
      toast.error(
        t('At most {{count}} monitors can be configured.', {
          count: MAX_MONITORS,
        })
      )
      return
    }
    setEditIndex(null)
    setDialogOpen(true)
  }

  // Editing a row must not clash with itself, so its own group is excluded.
  const takenGroups = monitors
    .filter((_, index) => index !== editIndex)
    .map((monitor) => monitor.group)

  const renderMonitorList = () => {
    if (configQuery.isLoading) {
      return (
        <div className='space-y-2'>
          <Skeleton className='h-14 rounded-lg' />
          <Skeleton className='h-14 rounded-lg' />
        </div>
      )
    }
    if (configQuery.isError) {
      return (
        <div className='space-y-3 text-center'>
          <p className='text-muted-foreground text-sm'>
            {t('Failed to load channel monitoring settings.')}
          </p>
          <Button
            type='button'
            variant='outline'
            onClick={() => void configQuery.refetch()}
          >
            {t('Retry')}
          </Button>
        </div>
      )
    }
    if (monitors.length === 0) {
      return (
        <p className='text-muted-foreground border-border/60 rounded-lg border border-dashed px-4 py-8 text-center text-sm'>
          {t('No monitors have been configured yet.')}
        </p>
      )
    }
    return (
      <ul className='space-y-2'>
        {monitors.map((monitor, index) => (
          <MonitorRow
            key={monitor.id || monitor.group}
            monitor={monitor}
            isFirst={index === 0}
            isLast={index === monitors.length - 1}
            maxCacheRatePeriodHours={maxCacheRatePeriodHours}
            onEdit={() => {
              setEditIndex(index)
              setDialogOpen(true)
            }}
            onRemove={() =>
              void persist(monitors.filter((_, i) => i !== index))
            }
            onMove={(direction) => handleMove(index, direction)}
            onReset={monitor.id ? () => setResetTarget(monitor) : undefined}
            onResetCacheRate={
              monitor.id ? () => setResetCacheTarget(monitor) : undefined
            }
            disabled={isSaving}
          />
        ))}
      </ul>
    )
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Channel Monitoring Settings')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button type='button' onClick={openAddDialog} disabled={isSaving}>
          <Plus className='size-4' />
          {t('Add monitor')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='mx-auto max-w-3xl space-y-6'>
          <div className='space-y-2.5'>
            <div className='border-border/60 flex items-center justify-between gap-4 rounded-lg border px-4 py-3'>
              <div className='min-w-0 flex-1 space-y-1'>
                <div className='text-sm font-medium'>
                  {t('Enable public status page')}
                </div>
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'Publishes /channel-monitoring and starts collecting samples from streaming requests.'
                  )}
                </p>
              </div>
              <Switch
                className='shrink-0'
                checked={enabled}
                onCheckedChange={(checked) => void handleToggleEnabled(checked)}
                disabled={isSaving || configQuery.isLoading}
                aria-label={t('Enable public status page')}
              />
            </div>

            <div className='border-border/60 flex items-center justify-between gap-4 rounded-lg border px-4 py-3'>
              <div className='min-w-0 flex-1 space-y-1'>
                <div className='text-sm font-medium'>
                  {t('Show cache rate')}
                </div>
                <p className='text-muted-foreground text-xs'>
                  {t(
                    "Displays each monitored group's streaming cache rate — (cache read + cache write) / total input tokens — beside first-token latency on the public status page. When disabled, cards only show first-token latency."
                  )}
                </p>
              </div>
              <Switch
                className='shrink-0'
                checked={showCacheRate}
                onCheckedChange={(checked) =>
                  void handleToggleShowCacheRate(checked)
                }
                disabled={isSaving || configQuery.isLoading}
                aria-label={t('Show cache rate')}
              />
            </div>

            <div className='border-border/60 flex items-center justify-between gap-4 rounded-lg border px-4 py-3'>
              <div className='min-w-0 flex-1 space-y-1'>
                <div className='text-sm font-medium'>
                  {t('Only count cached requests')}
                </div>
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'Automatically excludes streaming requests with zero cache read and write tokens when calculating cache rates. Takes effect immediately.'
                  )}
                </p>
              </div>
              <Switch
                className='shrink-0'
                checked={excludeUncached}
                onCheckedChange={(checked) =>
                  void handleToggleExcludeUncached(checked)
                }
                disabled={isSaving || configQuery.isLoading}
                aria-label={t('Only count cached requests')}
              />
            </div>
          </div>

          <section className='space-y-3'>
            <div className='space-y-1'>
              <h3 className='text-sm font-medium'>{t('Monitors')}</h3>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Each monitor watches all streaming requests in one group and renders as one card with a 4-hour (48 × 5 min) trend bar. New monitors automatically backfill the last 24 hours of streaming logs.'
                )}
              </p>
            </div>

            {renderMonitorList()}
          </section>
        </div>

        <MonitorDialog
          open={dialogOpen}
          onOpenChange={(open) => {
            setDialogOpen(open)
            if (!open) setEditIndex(null)
          }}
          editData={editIndex === null ? undefined : monitors[editIndex]}
          groups={groupsQuery.data?.data ?? []}
          takenGroups={takenGroups}
          maxCacheRatePeriodHours={maxCacheRatePeriodHours}
          onSave={handleSave}
        />

        <ConfirmDialog
          open={resetCacheTarget !== null}
          onOpenChange={(open) => {
            if (!open) setResetCacheTarget(null)
          }}
          title={t('Reset cache rate')}
          desc={t(
            'This will clear recorded cache rate history for {{name}} and restart sampling from now. Availability stats, first-token latency, and trend bars will be kept.',
            { name: resetCacheTarget?.name ?? '' }
          )}
          confirmText={t('Reset cache rate')}
          destructive
          isLoading={isResettingCacheRate}
          handleConfirm={() => {
            if (!resetCacheTarget?.id) return
            void (async () => {
              if (await resetMonitorCacheRate(resetCacheTarget.id)) {
                setResetCacheTarget(null)
              }
            })()
          }}
        />

        <ConfirmDialog
          open={resetTarget !== null}
          onOpenChange={(open) => {
            if (!open) setResetTarget(null)
          }}
          title={t('Reset history')}
          desc={t(
            'This will delete all recorded samples, uptime stats, and cache rate history for {{name}}. Monitoring will start over.',
            { name: resetTarget?.name ?? '' }
          )}
          confirmText={t('Reset history')}
          destructive
          isLoading={isResetting}
          handleConfirm={() => {
            if (!resetTarget?.id) return
            void (async () => {
              if (await resetMonitor(resetTarget.id)) {
                setResetTarget(null)
              }
            })()
          }}
        />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
