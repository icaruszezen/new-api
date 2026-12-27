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
import { RefreshCw, RotateCcw } from 'lucide-react'
import { useCallback, useMemo, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  DEFAULT_BEAT_SLOTS,
  DEFAULT_SAMPLE_WINDOW_SECONDS,
} from '@/features/channel-monitoring/constants'
import {
  MONITORING_REFRESH_MS,
  useMonitoringStatus,
  useRefreshCountdown,
} from '@/features/channel-monitoring/hooks/use-monitoring-status'
import { cn } from '@/lib/utils'

import { NextPublicShell } from '../public-shell'
import { FilterToolbar, type RefreshMode } from './components/filter-toolbar'
import { NextChannelMonitoringSkeleton } from './components/loading-skeleton'
import { MonitoringAtmosphere } from './components/monitoring-atmosphere'
import { NextMonitorCard } from './components/next-monitor-card'
import { StatsOverview } from './components/stats-overview'
import { computeChannelMonitoringStats } from './lib/metrics'
import {
  extractVendorChips,
  filterMonitors,
  type MonitorVendorInfo,
  type VendorChip,
} from './lib/vendors'

const REFRESH_30S_MS = 30_000

const EMPTY_CARD_CLASS = cn(
  'mx-auto max-w-md rounded-[16px] border px-6 py-8 text-center',
  'border-slate-200/80 bg-white/86 shadow-[0_8px_24px_-10px_rgb(15_23_42/0.09)] backdrop-blur-md',
  'dark:border-white/[0.08] dark:bg-[#141d2e]/82 dark:shadow-[0_10px_28px_-12px_rgb(0_0_0/0.55)]'
)

function refreshIntervalFromMode(mode: RefreshMode): number | false {
  if (mode === '30s') return REFRESH_30S_MS
  if (mode === '60s') return MONITORING_REFRESH_MS
  return false
}

function PageHeader() {
  const { t } = useTranslation()

  return (
    <header className='mx-auto mb-8 text-center'>
      <h1 className='text-foreground text-[clamp(2rem,4.5vw,2.75rem)] leading-tight font-bold tracking-tight'>
        {t('Channel Monitoring')}
      </h1>
      <p className='text-muted-foreground mt-2 text-sm'>
        {t(
          'Real-time tracking of model channel availability and response latency'
        )}
      </p>
    </header>
  )
}

function StateSection(props: { children: ReactNode }) {
  return (
    <div className='pt-12 pb-20 sm:pt-14'>
      <PageHeader />
      {props.children}
    </div>
  )
}

export function NextChannelMonitoring() {
  const { t } = useTranslation()
  const [refreshMode, setRefreshMode] = useState<RefreshMode>('60s')
  const [onlyAbnormal, setOnlyAbnormal] = useState(false)
  const [selectedVendor, setSelectedVendor] = useState<string | null>(null)
  const [searchQuery, setSearchQuery] = useState('')

  const refreshIntervalMs = refreshIntervalFromMode(refreshMode)
  const {
    data,
    isLoading,
    isFetching,
    isError,
    refetch,
    dataUpdatedAt,
    backoffSeconds,
  } = useMonitoringStatus({ refreshIntervalMs })

  const countdown = useRefreshCountdown(dataUpdatedAt, refreshIntervalMs)
  const monitors = useMemo(() => data?.monitors ?? [], [data?.monitors])

  const stats = useMemo(
    () => computeChannelMonitoringStats(monitors),
    [monitors]
  )

  const vendorChips = useMemo<VendorChip[]>(() => {
    const derived = extractVendorChips(monitors)
    if (
      selectedVendor !== null &&
      !derived.some((chip) => chip.id === selectedVendor)
    ) {
      return [
        ...derived,
        { id: selectedVendor, label: selectedVendor, count: 0 },
      ]
    }
    return derived
  }, [monitors, selectedVendor])

  const translateVendorLabel = useCallback(
    (info: MonitorVendorInfo) =>
      info.translatable ? t(info.label) : info.label,
    [t]
  )

  const filteredMonitors = useMemo(
    () =>
      filterMonitors(
        monitors,
        {
          onlyAbnormal,
          vendorId: selectedVendor,
          query: searchQuery,
        },
        translateVendorLabel
      ),
    [monitors, onlyAbnormal, selectedVendor, searchQuery, translateVendorLabel]
  )

  const handleSelectAll = useCallback(() => {
    setOnlyAbnormal(false)
    setSelectedVendor(null)
  }, [])

  const handleToggleAbnormal = useCallback(() => {
    setOnlyAbnormal((prev) => !prev)
  }, [])

  const handleToggleVendor = useCallback((vendorId: string) => {
    setSelectedVendor((prev) => (prev === vendorId ? null : vendorId))
  }, [])

  const handleResetFilters = useCallback(() => {
    setOnlyAbnormal(false)
    setSelectedVendor(null)
    setSearchQuery('')
  }, [])

  const handleRefreshNow = useCallback(() => {
    void refetch()
  }, [refetch])

  if (isLoading) {
    return (
      <NextPublicShell atmosphere={<MonitoringAtmosphere />}>
        <NextChannelMonitoringSkeleton />
      </NextPublicShell>
    )
  }

  if (isError && !data) {
    const retrying = backoffSeconds > 0
    return (
      <NextPublicShell atmosphere={<MonitoringAtmosphere />}>
        <StateSection>
          <div className={EMPTY_CARD_CLASS}>
            <p className='text-muted-foreground text-sm'>
              {t('Failed to load channel monitoring data.')}
            </p>
            <Button
              variant='outline'
              disabled={retrying}
              onClick={handleRefreshNow}
              className='mt-4'
            >
              <RefreshCw className='size-4' />
              {retrying
                ? t('Retry in {{seconds}}s', { seconds: backoffSeconds })
                : t('Retry')}
            </Button>
          </div>
        </StateSection>
      </NextPublicShell>
    )
  }

  if (!data?.enabled) {
    return (
      <NextPublicShell atmosphere={<MonitoringAtmosphere />}>
        <StateSection>
          <div className={EMPTY_CARD_CLASS}>
            <p className='text-muted-foreground text-sm'>
              {t('Channel monitoring is not enabled.')}
            </p>
          </div>
        </StateSection>
      </NextPublicShell>
    )
  }

  if (monitors.length === 0) {
    return (
      <NextPublicShell atmosphere={<MonitoringAtmosphere />}>
        <StateSection>
          <div className={EMPTY_CARD_CLASS}>
            <p className='text-muted-foreground text-sm'>
              {t('No monitors have been configured yet.')}
            </p>
          </div>
        </StateSection>
      </NextPublicShell>
    )
  }

  const cardCountdown = refreshMode === 'paused' ? undefined : countdown
  const slots = data.beat_limit || DEFAULT_BEAT_SLOTS
  const windowSeconds =
    data.sample_window_seconds || DEFAULT_SAMPLE_WINDOW_SECONDS

  return (
    <NextPublicShell atmosphere={<MonitoringAtmosphere />}>
      <div className='pt-12 pb-20 sm:pt-14'>
        <PageHeader />

        <div className='space-y-5'>
          <StatsOverview stats={stats} />

          <FilterToolbar
            onlyAbnormal={onlyAbnormal}
            selectedVendor={selectedVendor}
            vendors={vendorChips}
            searchQuery={searchQuery}
            refreshMode={refreshMode}
            isFetching={isFetching}
            backoffSeconds={backoffSeconds}
            onSelectAll={handleSelectAll}
            onToggleAbnormal={handleToggleAbnormal}
            onToggleVendor={handleToggleVendor}
            onSearchChange={setSearchQuery}
            onRefreshModeChange={setRefreshMode}
            onRefreshNow={handleRefreshNow}
          />

          {filteredMonitors.length === 0 ? (
            <div className={cn(EMPTY_CARD_CLASS, 'mt-4')}>
              <p className='text-foreground text-sm font-medium'>
                {t('No matching channels found.')}
              </p>
              <p className='text-muted-foreground mt-1.5 text-xs'>
                {t(
                  'Try adjusting your status filter, vendor selection, or search keyword.'
                )}
              </p>
              <Button
                type='button'
                variant='outline'
                size='sm'
                onClick={handleResetFilters}
                className='mt-4 gap-1.5'
              >
                <RotateCcw aria-hidden='true' className='size-3.5' />
                {t('Reset filters')}
              </Button>
            </div>
          ) : (
            <div
              data-slot='monitoring-card-grid'
              className='grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3'
            >
              {filteredMonitors.map((monitor) => (
                <NextMonitorCard
                  key={monitor.id}
                  monitor={monitor}
                  slots={slots}
                  showCacheRate={data.show_cache_rate}
                  windowStartTs={data.window_start_ts}
                  windowSeconds={windowSeconds}
                  countdown={cardCountdown}
                />
              ))}
            </div>
          )}
        </div>
      </div>
    </NextPublicShell>
  )
}
