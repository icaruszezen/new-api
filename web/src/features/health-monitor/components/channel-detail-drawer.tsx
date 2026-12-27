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
import { ExternalLink, FileText } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ScrollArea } from '@/components/ui/scroll-area'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

import { getHealthMonitorDetail } from '../api'
import {
  buildChannelsPageSearch,
  buildUsageLogsSearch,
  formatCompactNumber,
  formatLatencyMs,
  formatMs,
  formatPercent,
  getRateToneClass,
} from '../lib/format'
import type {
  ChannelHealthItem,
  HealthErrorKind,
  HealthWindow,
} from '../types'
import { ErrorsTab } from './errors-tab'
import { HealthStatusBadge } from './health-status-badge'
import { ModelsTab } from './models-tab'
import { HealthTrendChart } from './trend-chart'

export function ChannelDetailDrawer(props: {
  channel: ChannelHealthItem | null
  group: string
  window: HealthWindow
  model: string
  includeIgnored: boolean
  excludeUncached: boolean
  onClose: () => void
}) {
  const { t } = useTranslation()
  const [drawerTab, setDrawerTab] = useState<'models' | 'errors'>('errors')
  const [errorKind, setErrorKind] = useState<HealthErrorKind>('all')
  const open = props.channel != null
  const channelId = props.channel?.channel_id ?? 0

  const detailQuery = useQuery({
    queryKey: [
      'health-monitor-channel-detail',
      props.window,
      props.group,
      channelId,
      props.model,
      errorKind,
      props.includeIgnored,
      props.excludeUncached,
    ],
    queryFn: () =>
      getHealthMonitorDetail({
        window: props.window,
        group: props.group || undefined,
        channelId,
        model: props.model || undefined,
        errorKind,
        includeIgnored: props.includeIgnored,
        excludeUncached: props.excludeUncached,
      }),
    enabled: open && channelId > 0,
    staleTime: 30 * 1000,
  })

  const target = detailQuery.data?.target ?? props.channel ?? undefined
  let drawerTitle = t('Channel detail')
  if (props.channel) {
    drawerTitle =
      props.channel.channel_name === `#${props.channel.channel_id}`
        ? `#${props.channel.channel_id}`
        : `#${props.channel.channel_id} ${props.channel.channel_name}`
  }

  return (
    <Sheet
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) props.onClose()
      }}
    >
      <SheetContent side='right' className='w-full sm:max-w-3xl'>
        <SheetHeader className='border-b pb-3'>
          <div className='flex flex-wrap items-center gap-2 pr-8'>
            <SheetTitle className='truncate text-base'>
              {drawerTitle}
            </SheetTitle>
            {target && <HealthStatusBadge status={target.health_status} />}
            {props.channel?.deleted && (
              <Badge variant='secondary'>{t('Deleted channel')}</Badge>
            )}
          </div>
          <SheetDescription className='flex flex-wrap items-center justify-between gap-2 text-xs'>
            <span>
              {props.group
                ? `${t('Group')}: ${props.group}`
                : t('Scope: All groups')}
              {props.model ? ` · ${t('Model')}: ${props.model}` : ''}
            </span>
            {props.channel && (
              <span className='inline-flex items-center gap-1.5'>
                <Button
                  variant='outline'
                  size='sm'
                  className='h-7 text-xs'
                  render={
                    <Link
                      to='/usage-logs/$section'
                      params={{ section: 'common' }}
                      search={buildUsageLogsSearch({
                        group: props.group || undefined,
                        channelId: props.channel.channel_id,
                        model: props.model || undefined,
                        startTs: detailQuery.data?.window.start_ts,
                        endTs: detailQuery.data?.window.end_ts,
                        granularity: detailQuery.data?.window.granularity,
                      })}
                    />
                  }
                >
                  <FileText className='mr-1 size-3' />
                  {t('Usage logs')}
                </Button>
                {!props.channel.deleted && (
                  <Button
                    variant='outline'
                    size='sm'
                    className='h-7 text-xs'
                    render={
                      <Link
                        to='/channels'
                        search={buildChannelsPageSearch({
                          group: props.group || undefined,
                          channelName: props.channel.channel_name,
                        })}
                      />
                    }
                  >
                    <ExternalLink className='mr-1 size-3' />
                    {t('Channels')}
                  </Button>
                )}
              </span>
            )}
          </SheetDescription>
        </SheetHeader>

        <ScrollArea className='min-h-0 flex-1 px-4 pb-6'>
          <div className='space-y-4 pt-1'>
            {detailQuery.isLoading && !target ? (
              <div className='grid grid-cols-2 gap-2 sm:grid-cols-4'>
                {[1, 2, 3, 4].map((idx) => (
                  <Skeleton key={idx} className='h-16 rounded-lg' />
                ))}
              </div>
            ) : (
              target && (
                <div className='grid grid-cols-2 gap-2.5 sm:grid-cols-4'>
                  <div className='bg-muted/40 rounded-lg border p-2.5'>
                    <div className='text-muted-foreground text-[11px]'>
                      {t('Attempt success rate')}
                    </div>
                    <div
                      className={cn(
                        'mt-0.5 font-mono text-lg font-semibold tabular-nums',
                        getRateToneClass(target.success_rate, 'success')
                      )}
                    >
                      {formatPercent(target.success_rate)}
                    </div>
                    <div className='text-muted-foreground text-[10px] tabular-nums'>
                      {formatCompactNumber(target.success_count)} /{' '}
                      {formatCompactNumber(target.total_count)} {t('attempts')}
                    </div>
                  </div>

                  <div className='bg-muted/40 rounded-lg border p-2.5'>
                    <div className='text-muted-foreground text-[11px]'>
                      {t('Cache hit rate')}
                    </div>
                    <div
                      className={cn(
                        'mt-0.5 font-mono text-lg font-semibold tabular-nums',
                        getRateToneClass(target.cache_hit_rate, 'cache')
                      )}
                    >
                      {formatPercent(target.cache_hit_rate)}
                    </div>
                    <div className='text-muted-foreground text-[10px] tabular-nums'>
                      {t('Write')} {formatPercent(target.cache_write_rate)} ·{' '}
                      {t('Total')} {formatPercent(target.cache_total_rate)}
                    </div>
                  </div>

                  <div className='bg-muted/40 rounded-lg border p-2.5'>
                    <div className='text-muted-foreground text-[11px]'>
                      {t('Channel retries')}
                    </div>
                    <div
                      className={cn(
                        'mt-0.5 font-mono text-lg font-semibold tabular-nums',
                        getRateToneClass(target.retry_rate, 'retry')
                      )}
                    >
                      {formatPercent(target.retry_rate)}
                    </div>
                    <div className='text-muted-foreground text-[10px] tabular-nums'>
                      {t('Same')}{' '}
                      {formatCompactNumber(target.same_channel_retries)} ·{' '}
                      {t('Switch')}{' '}
                      {formatCompactNumber(target.retry_switch_out_count)}
                    </div>
                  </div>

                  <div className='bg-muted/40 rounded-lg border p-2.5'>
                    <div className='text-muted-foreground text-[11px]'>
                      {t('Latency / TTFT')}
                    </div>
                    <div className='mt-0.5 font-mono text-lg font-semibold tabular-nums'>
                      {formatLatencyMs(
                        target.avg_latency_ms,
                        target.latency_sample_count
                      )}
                    </div>
                    <div className='text-muted-foreground text-[10px] tabular-nums'>
                      TTFT {formatMs(target.avg_ttft_ms)}
                    </div>
                  </div>
                </div>
              )
            )}

            <HealthTrendChart
              trend={detailQuery.data?.trend ?? []}
              window={props.window}
              loading={detailQuery.isLoading}
              title={t('Channel trend')}
              compact
            />

            <Tabs
              value={drawerTab}
              onValueChange={(val) => {
                if (val === 'models' || val === 'errors') {
                  setDrawerTab(val)
                }
              }}
            >
              <TabsList>
                <TabsTrigger value='errors'>
                  {t('Error summary')} ({detailQuery.data?.total_error_count ?? 0})
                </TabsTrigger>
                <TabsTrigger value='models'>
                  {t('Models')} ({detailQuery.data?.models.length ?? 0})
                </TabsTrigger>
              </TabsList>

              <TabsContent value='errors' className='pt-2'>
                <ErrorsTab
                  errors={detailQuery.data?.errors ?? []}
                  totalErrorCount={detailQuery.data?.total_error_count ?? 0}
                  window={props.window}
                  windowSpec={detailQuery.data?.window}
                  group={props.group}
                  channelId={channelId > 0 ? channelId : undefined}
                  model={props.model}
                  errorKind={errorKind}
                  onErrorKindChange={setErrorKind}
                  includeIgnored={props.includeIgnored}
                  loading={detailQuery.isLoading}
                />
              </TabsContent>

              <TabsContent value='models' className='pt-2'>
                <ModelsTab
                  models={detailQuery.data?.models ?? []}
                  loading={detailQuery.isLoading}
                  isChannelScope
                />
              </TabsContent>
            </Tabs>
          </div>
        </ScrollArea>
      </SheetContent>
    </Sheet>
  )
}
