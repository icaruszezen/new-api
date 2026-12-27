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
import { Link } from '@tanstack/react-router'
import { AlertCircle, ExternalLink, FileText, RefreshCw, X } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

import { getHealthMonitorDetail, getHealthMonitorOverview } from './api'
import { ChannelDetailDrawer } from './components/channel-detail-drawer'
import { ChannelsTab } from './components/channels-tab'
import { ErrorsTab } from './components/errors-tab'
import { GroupListSidebar } from './components/group-list-sidebar'
import { HealthStatusBadge } from './components/health-status-badge'
import { KpiOverview } from './components/kpi-overview'
import { ModelsTab } from './components/models-tab'
import { CollectorStatusBanner } from './components/status-banner'
import { HealthTrendChart } from './components/trend-chart'
import { HEALTH_AUTO_REFRESH_MS, HEALTH_WINDOW_OPTIONS } from './constants'
import {
  buildChannelsPageSearch,
  buildUsageLogsSearch,
  formatCompactNumber,
  formatPercent,
  formatTimestamp,
} from './lib/format'
import type {
  ChannelHealthItem,
  GroupFilterMode,
  HealthDetailTab,
  HealthErrorKind,
  HealthWindow,
} from './types'

export interface HealthMonitorSearchState {
  window?: HealthWindow
  group?: string
  model?: string
  tab?: HealthDetailTab
}

export function HealthMonitor(props: {
  search?: HealthMonitorSearchState
  onSearchChange?: (patch: HealthMonitorSearchState) => void
}) {
  const { t } = useTranslation()

  const [localWindow, setLocalWindow] = useState<HealthWindow>('24h')
  const [localGroup, setLocalGroup] = useState('')
  const [localModel, setLocalModel] = useState('')
  const [localTab, setLocalTab] = useState<HealthDetailTab>('channels')

  const isControlled = props.onSearchChange !== undefined
  const windowValue: HealthWindow = isControlled
    ? (props.search?.window ?? '24h')
    : localWindow
  const selectedGroup = isControlled ? (props.search?.group ?? '') : localGroup
  const selectedModel = isControlled ? (props.search?.model ?? '') : localModel
  const activeTab: HealthDetailTab = isControlled
    ? (props.search?.tab ?? 'channels')
    : localTab

  const setWindowValue = (next: HealthWindow) => {
    if (props.onSearchChange) {
      props.onSearchChange({ window: next })
    } else {
      setLocalWindow(next)
    }
  }
  const setSelectedGroup = (next: string) => {
    if (props.onSearchChange) {
      props.onSearchChange({ group: next || undefined })
    } else {
      setLocalGroup(next)
    }
  }
  const setSelectedModel = (next: string) => {
    if (props.onSearchChange) {
      props.onSearchChange({ model: next || undefined })
    } else {
      setLocalModel(next)
    }
  }
  const setActiveTab = (next: HealthDetailTab) => {
    if (props.onSearchChange) {
      props.onSearchChange({ tab: next })
    } else {
      setLocalTab(next)
    }
  }

  const [includeIgnored, setIncludeIgnored] = useState(false)
  const [excludeUncached, setExcludeUncached] = useState(false)
  const [errorKind, setErrorKind] = useState<HealthErrorKind>('all')
  const [groupSearch, setGroupSearch] = useState('')
  const [groupFilterMode, setGroupFilterMode] = useState<GroupFilterMode>('all')
  const [drawerChannel, setDrawerChannel] = useState<ChannelHealthItem | null>(
    null
  )

  const overviewQuery = useQuery({
    queryKey: [
      'health-monitor-overview',
      windowValue,
      selectedModel,
      includeIgnored,
      excludeUncached,
    ],
    queryFn: () =>
      getHealthMonitorOverview({
        window: windowValue,
        model: selectedModel || undefined,
        includeIgnored,
        excludeUncached,
      }),
    refetchInterval: HEALTH_AUTO_REFRESH_MS,
    staleTime: 20 * 1000,
  })

  const detailQuery = useQuery({
    queryKey: [
      'health-monitor-detail',
      windowValue,
      selectedGroup,
      selectedModel,
      errorKind,
      includeIgnored,
      excludeUncached,
    ],
    queryFn: () =>
      getHealthMonitorDetail({
        window: windowValue,
        group: selectedGroup || undefined,
        model: selectedModel || undefined,
        errorKind,
        includeIgnored,
        excludeUncached,
      }),
    refetchInterval: HEALTH_AUTO_REFRESH_MS,
    staleTime: 20 * 1000,
  })

  const overview = overviewQuery.data
  const detail = detailQuery.data
  const availableModels = useMemo(() => {
    const list = overview?.available_models ?? []
    if (selectedModel && !list.includes(selectedModel)) {
      return [selectedModel, ...list]
    }
    return list
  }, [overview?.available_models, selectedModel])
  const isRefreshing = overviewQuery.isFetching || detailQuery.isFetching
  const hasQueryError = overviewQuery.isError || detailQuery.isError

  const handleRefresh = () => {
    void overviewQuery.refetch()
    void detailQuery.refetch()
  }

  const targetSummary = detail?.target ?? overview?.summary
  const scopeTitle = selectedGroup
    ? `${t('Group')}: ${selectedGroup}`
    : t('All groups overview')

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Health Monitor')}</SectionPageLayout.Title>

      <SectionPageLayout.Actions>
        {overview?.collector.last_sync_at ? (
          <span className='text-muted-foreground hidden text-xs sm:inline'>
            {t('Last synced')}:{' '}
            <span className='font-mono'>
              {formatTimestamp(overview.collector.last_sync_at)}
            </span>
          </span>
        ) : null}

        <div
          role='group'
          aria-label={t('Time window')}
          className='bg-muted inline-flex rounded-lg p-0.5'
        >
          {HEALTH_WINDOW_OPTIONS.map((option) => {
            const active = windowValue === option.value
            return (
              <button
                key={option.value}
                type='button'
                aria-pressed={active}
                onClick={() => setWindowValue(option.value)}
                className={cn(
                  'rounded-md px-2.5 py-1 text-xs font-medium transition-colors',
                  active
                    ? 'bg-background text-foreground shadow-xs'
                    : 'text-muted-foreground hover:text-foreground'
                )}
              >
                {t(option.labelKey)}
              </button>
            )
          })}
        </div>

        <Button
          type='button'
          variant='outline'
          size='sm'
          className='h-8 gap-1.5 text-xs'
          onClick={handleRefresh}
          disabled={isRefreshing}
        >
          <RefreshCw
            className={cn('size-3.5', isRefreshing && 'animate-spin')}
            aria-hidden='true'
          />
          <span>{t('Refresh')}</span>
        </Button>
      </SectionPageLayout.Actions>

      <SectionPageLayout.Content>
        <div className='space-y-4'>
          <CollectorStatusBanner collector={overview?.collector} />

          {hasQueryError && (
            <Alert variant='destructive'>
              <AlertCircle className='size-4' />
              <AlertDescription className='text-xs'>
                {t(
                  'Failed to load health monitor data. Please try refreshing.'
                )}
              </AlertDescription>
            </Alert>
          )}

          {/* Global Filter Toolbar */}
          <div className='bg-card flex flex-wrap items-center justify-between gap-3 rounded-xl border px-3.5 py-2.5 shadow-xs'>
            <div className='flex flex-wrap items-center gap-2.5'>
              <div className='flex items-center gap-2'>
                <span className='text-muted-foreground text-xs font-medium'>
                  {t('Model')}
                </span>
                <NativeSelect
                  size='sm'
                  aria-label={t('Filter by model')}
                  value={selectedModel}
                  onChange={(e) => setSelectedModel(e.target.value)}
                  className='min-w-[170px]'
                >
                  <NativeSelectOption value=''>
                    {t('All models')}
                  </NativeSelectOption>
                  {availableModels.map((modelName) => (
                    <NativeSelectOption key={modelName} value={modelName}>
                      {modelName}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
                {selectedModel && (
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon'
                    className='size-7'
                    aria-label={t('Clear model filter')}
                    onClick={() => setSelectedModel('')}
                  >
                    <X className='size-3.5' />
                  </Button>
                )}
              </div>
            </div>

            <div className='flex flex-wrap items-center gap-4'>
              <label className='flex cursor-pointer items-center gap-2 text-xs select-none'>
                <Switch
                  size='sm'
                  checked={!includeIgnored}
                  onCheckedChange={(checked) => setIncludeIgnored(!checked)}
                />
                <span>{t('Exclude client errors')}</span>
              </label>

              <label className='flex cursor-pointer items-center gap-2 text-xs select-none'>
                <Switch
                  size='sm'
                  checked={excludeUncached}
                  onCheckedChange={(checked) => setExcludeUncached(checked)}
                />
                <span>{t('Exclude uncached requests')}</span>
              </label>
            </div>
          </div>

          {/* Global KPI Overview */}
          <KpiOverview
            summary={overview?.summary}
            loading={overviewQuery.isLoading}
            includeIgnored={includeIgnored}
            excludeUncached={excludeUncached}
          />

          {/* Master-Detail Split Layout */}
          <div className='grid grid-cols-1 gap-4 lg:grid-cols-[290px_minmax(0,1fr)]'>
            <GroupListSidebar
              groups={overview?.groups ?? []}
              globalSummary={overview?.summary}
              selectedGroup={selectedGroup}
              search={groupSearch}
              filterMode={groupFilterMode}
              loading={overviewQuery.isLoading}
              onSelectGroup={(group) => {
                setSelectedGroup(group)
                setDrawerChannel(null)
              }}
              onSearchChange={setGroupSearch}
              onFilterModeChange={setGroupFilterMode}
            />

            <section
              aria-label={t('Health monitor details')}
              className='min-w-0 space-y-4'
            >
              {/* Selected Scope Header Card */}
              <div className='bg-card flex flex-wrap items-center justify-between gap-3 rounded-xl border px-4 py-3 shadow-xs'>
                <div className='min-w-0 space-y-1'>
                  <div className='flex flex-wrap items-center gap-2'>
                    <h3 className='truncate text-sm font-semibold sm:text-base'>
                      {scopeTitle}
                    </h3>
                    {targetSummary && (
                      <HealthStatusBadge status={targetSummary.health_status} />
                    )}
                    {selectedModel && (
                      <Badge
                        variant='outline'
                        className='font-mono text-[11px]'
                      >
                        {selectedModel}
                      </Badge>
                    )}
                  </div>

                  {targetSummary && (
                    <div className='text-muted-foreground flex flex-wrap items-center gap-x-3 gap-y-1 text-xs tabular-nums'>
                      <span>
                        {t('Requests')}:{' '}
                        <strong className='text-foreground font-mono'>
                          {formatCompactNumber(targetSummary.total_count)}
                        </strong>
                      </span>
                      <span>
                        {t('Success rate')}:{' '}
                        <strong className='text-foreground font-mono'>
                          {formatPercent(targetSummary.success_rate)}
                        </strong>
                      </span>
                      <span>
                        {t('Cache hit')}:{' '}
                        <strong className='text-foreground font-mono'>
                          {formatPercent(targetSummary.cache_hit_rate)}
                        </strong>
                      </span>
                      <span>
                        {t('Retry rate')}:{' '}
                        <strong className='text-foreground font-mono'>
                          {formatPercent(targetSummary.retry_rate)}
                        </strong>{' '}
                        ({t('Same')}{' '}
                        {formatCompactNumber(
                          targetSummary.same_channel_retries
                        )}{' '}
                        / {t('Cross')}{' '}
                        {formatCompactNumber(
                          targetSummary.cross_channel_retries
                        )}
                        )
                      </span>
                    </div>
                  )}
                </div>

                <div className='flex shrink-0 flex-wrap items-center gap-1.5'>
                  <Button
                    variant='outline'
                    size='sm'
                    className='h-7 text-xs'
                    render={
                      <Link
                        to='/usage-logs/$section'
                        params={{ section: 'common' }}
                        search={buildUsageLogsSearch({
                          group: selectedGroup || undefined,
                          model: selectedModel || undefined,
                          startTs: detail?.window.start_ts,
                          endTs: detail?.window.end_ts,
                          granularity: detail?.window.granularity,
                        })}
                      />
                    }
                  >
                    <FileText className='mr-1 size-3' />
                    {t('Usage logs')}
                  </Button>
                  <Button
                    variant='outline'
                    size='sm'
                    className='h-7 text-xs'
                    render={
                      <Link
                        to='/channels'
                        search={buildChannelsPageSearch({
                          group: selectedGroup || undefined,
                        })}
                      />
                    }
                  >
                    <ExternalLink className='mr-1 size-3' />
                    {t('Channels')}
                  </Button>
                </div>
              </div>

              {/* Trend Chart */}
              <HealthTrendChart
                trend={detail?.trend ?? []}
                window={windowValue}
                loading={detailQuery.isLoading}
              />

              {/* Detail Tabs: Channels / Models / Errors */}
              <div className='bg-card rounded-xl border p-4 shadow-xs'>
                <Tabs
                  value={activeTab}
                  onValueChange={(val) => {
                    if (
                      val === 'channels' ||
                      val === 'models' ||
                      val === 'errors'
                    ) {
                      setActiveTab(val)
                    }
                  }}
                >
                  <TabsList className='mb-3'>
                    <TabsTrigger value='channels'>
                      {t('Channels')} ({detail?.channels.length ?? 0})
                    </TabsTrigger>
                    <TabsTrigger value='models'>
                      {t('Models')} ({detail?.models.length ?? 0})
                    </TabsTrigger>
                    <TabsTrigger value='errors'>
                      {t('Error summary')} ({detail?.total_error_count ?? 0})
                    </TabsTrigger>
                  </TabsList>

                  <TabsContent value='channels'>
                    <ChannelsTab
                      channels={detail?.channels ?? []}
                      group={selectedGroup}
                      model={selectedModel}
                      window={detail?.window}
                      loading={detailQuery.isLoading}
                      onSelectChannel={(ch) => setDrawerChannel(ch)}
                    />
                  </TabsContent>

                  <TabsContent value='models'>
                    <ModelsTab
                      models={detail?.models ?? []}
                      selectedModel={selectedModel}
                      loading={detailQuery.isLoading}
                      onSelectModel={(modelName) => setSelectedModel(modelName)}
                    />
                  </TabsContent>

                  <TabsContent value='errors'>
                    <ErrorsTab
                      errors={detail?.errors ?? []}
                      totalErrorCount={detail?.total_error_count ?? 0}
                      window={windowValue}
                      windowSpec={detail?.window}
                      group={selectedGroup}
                      model={selectedModel}
                      errorKind={errorKind}
                      onErrorKindChange={setErrorKind}
                      includeIgnored={includeIgnored}
                      loading={detailQuery.isLoading}
                    />
                  </TabsContent>
                </Tabs>
              </div>
            </section>
          </div>
        </div>

        <ChannelDetailDrawer
          channel={drawerChannel}
          group={selectedGroup}
          window={windowValue}
          model={selectedModel}
          includeIgnored={includeIgnored}
          excludeUncached={excludeUncached}
          onClose={() => setDrawerChannel(null)}
        />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
