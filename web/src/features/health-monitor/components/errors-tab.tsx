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
import { ChevronDown, ChevronUp, ExternalLink, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

import { getHealthMonitorRecentErrors } from '../api'
import { ERROR_KIND_OPTIONS } from '../constants'
import {
  buildUsageLogsSearch,
  formatCompactNumber,
  formatTimestamp,
} from '../lib/format'
import type {
  ErrorSummaryItem,
  HealthErrorKind,
  HealthWindow,
  WindowSpec,
} from '../types'

function statusBadgeClass(statusCode: number): string {
  if (statusCode >= 500) {
    return 'border-rose-500/30 bg-rose-500/10 text-rose-700 dark:text-rose-400'
  }
  if (statusCode === 429) {
    return 'border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-400'
  }
  if (statusCode >= 400) {
    return 'border-orange-500/30 bg-orange-500/10 text-orange-700 dark:text-orange-400'
  }
  return 'border-border bg-muted text-muted-foreground'
}

export function ErrorsTab(props: {
  errors: ErrorSummaryItem[]
  totalErrorCount: number
  window: HealthWindow
  windowSpec?: WindowSpec
  group: string
  channelId?: number
  model: string
  errorKind: HealthErrorKind
  onErrorKindChange: (kind: HealthErrorKind) => void
  includeIgnored: boolean
  loading: boolean
}) {
  const { t } = useTranslation()
  const [subView, setSubView] = useState<'summary' | 'recent'>('summary')
  const [expandedKey, setExpandedKey] = useState<string | null>(null)

  const recentQuery = useQuery({
    queryKey: [
      'health-monitor-recent-errors',
      props.window,
      props.group,
      props.channelId ?? 0,
      props.model,
      props.errorKind,
      props.includeIgnored,
    ],
    queryFn: () =>
      getHealthMonitorRecentErrors({
        window: props.window,
        group: props.group || undefined,
        channelId: props.channelId,
        model: props.model || undefined,
        errorKind: props.errorKind,
        includeIgnored: props.includeIgnored,
        limit: 20,
      }),
    enabled: subView === 'recent',
    staleTime: 30 * 1000,
  })

  let content = null
  if (subView === 'summary') {
    if (props.loading && props.errors.length === 0) {
      content = (
        <div className='space-y-2'>
          {[1, 2, 3].map((idx) => (
            <Skeleton key={idx} className='h-16 w-full rounded-lg' />
          ))}
        </div>
      )
    } else if (props.errors.length === 0) {
      content = (
        <div className='text-muted-foreground rounded-lg border border-dashed py-10 text-center text-xs'>
          {t('No error patterns recorded in the selected time window')}
        </div>
      )
    } else {
      content = (
        <div className='space-y-2'>
          {props.errors.map((item) => {
            const rowKey = `${item.group_name}:${item.channel_id}:${item.model_name}:${item.fingerprint_hash}`
            const expanded = expandedKey === rowKey
            return (
              <div
                key={rowKey}
                className='bg-card rounded-lg border p-3 transition-colors'
              >
                <div className='flex flex-wrap items-start justify-between gap-2'>
                  <div className='min-w-0 flex-1 space-y-1.5'>
                    <div className='flex flex-wrap items-center gap-1.5'>
                      <Badge
                        variant='outline'
                        className={cn(
                          'font-mono text-[11px]',
                          statusBadgeClass(item.status_code)
                        )}
                      >
                        {item.status_code > 0
                          ? `HTTP ${item.status_code}`
                          : t('No HTTP status')}
                      </Badge>
                      <Badge
                        variant={
                          item.is_retry_error ? 'warning' : 'destructive'
                        }
                        className='text-[10px]'
                      >
                        {item.is_retry_error
                          ? t('Retry failure')
                          : t('Final failure')}
                      </Badge>
                      {item.is_retry_exhausted && (
                        <Badge
                          variant='outline'
                          className='border-rose-500/30 bg-rose-500/10 text-[10px] text-rose-700 dark:text-rose-400'
                        >
                          {t('Retry exhausted')}
                        </Badge>
                      )}
                      {item.is_group_level && (
                        <Badge variant='secondary' className='text-[10px]'>
                          {t('Group-level / No channel')}
                        </Badge>
                      )}
                      {item.is_ignored && (
                        <Badge variant='outline' className='text-[10px]'>
                          {t('Client ignored')}
                        </Badge>
                      )}
                      {item.error_code && (
                        <span className='text-muted-foreground font-mono text-[11px]'>
                          {item.error_code}
                        </span>
                      )}
                    </div>

                    <div className='text-foreground text-xs leading-relaxed break-words'>
                      {item.normalized_message}
                    </div>

                    <div className='text-muted-foreground flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px]'>
                      {!props.group && (
                        <span>
                          {t('Group')}: {item.group_name}
                        </span>
                      )}
                      {!item.is_group_level && item.channel_name && (
                        <span>
                          {t('Channel')}: #{item.channel_id} {item.channel_name}
                        </span>
                      )}
                      {item.model_name && (
                        <span className='font-mono'>{item.model_name}</span>
                      )}
                      <span>
                        {t('Last seen')}: {formatTimestamp(item.last_seen_at)}
                      </span>
                    </div>
                  </div>

                  <div className='flex shrink-0 flex-col items-end gap-1.5'>
                    <div className='text-right font-mono tabular-nums'>
                      <span className='text-sm font-semibold text-rose-600 dark:text-rose-400'>
                        {formatCompactNumber(item.count)}
                      </span>
                      <span className='text-muted-foreground ml-1.5 text-[11px]'>
                        ({item.share.toFixed(1)}%)
                      </span>
                    </div>

                    <div className='flex items-center gap-1'>
                      <Button
                        type='button'
                        variant='ghost'
                        size='sm'
                        className='h-6 px-2 text-[11px]'
                        aria-expanded={expanded}
                        onClick={() => setExpandedKey(expanded ? null : rowKey)}
                      >
                        {expanded ? (
                          <>
                            {t('Hide sample')}
                            <ChevronUp className='ml-1 size-3' />
                          </>
                        ) : (
                          <>
                            {t('Sample')}
                            <ChevronDown className='ml-1 size-3' />
                          </>
                        )}
                      </Button>
                      {item.sample_request_id && (
                        <Button
                          variant='ghost'
                          size='sm'
                          className='h-6 px-2 text-[11px]'
                          render={
                            <Link
                              to='/usage-logs/$section'
                              params={{ section: 'common' }}
                              search={buildUsageLogsSearch({
                                requestId: item.sample_request_id,
                              })}
                            />
                          }
                        >
                          {t('Trace log')}
                          <ExternalLink className='ml-1 size-3' />
                        </Button>
                      )}
                    </div>
                  </div>
                </div>

                {expanded && (
                  <div className='bg-muted/50 mt-2.5 space-y-1.5 rounded-md border p-2.5 text-xs'>
                    {item.sample_request_id && (
                      <div className='text-muted-foreground font-mono text-[11px]'>
                        request_id: {item.sample_request_id}
                      </div>
                    )}
                    <pre className='max-h-40 overflow-auto font-mono text-[11px] break-all whitespace-pre-wrap'>
                      {item.sample_message || item.normalized_message}
                    </pre>
                  </div>
                )}
              </div>
            )
          })}
        </div>
      )
    }
  } else if (recentQuery.isLoading) {
    content = (
      <div className='space-y-2'>
        {[1, 2, 3].map((idx) => (
          <Skeleton key={idx} className='h-20 w-full rounded-lg' />
        ))}
      </div>
    )
  } else if (recentQuery.isError) {
    content = (
      <Alert variant='destructive'>
        <AlertDescription className='text-xs'>
          {t('Failed to load recent error logs')}
        </AlertDescription>
      </Alert>
    )
  } else if (!recentQuery.data || recentQuery.data.items.length === 0) {
    content = (
      <div className='text-muted-foreground rounded-lg border border-dashed py-10 text-center text-xs'>
        {t('No recent raw error logs found in the selected time window')}
      </div>
    )
  } else {
    content = (
      <div className='space-y-2'>
        {recentQuery.data.items.map((log) => (
          <div
            key={`${log.id}-${log.request_id}-${log.created_at}`}
            className='bg-card space-y-1.5 rounded-lg border p-3 text-xs'
          >
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <div className='flex flex-wrap items-center gap-1.5'>
                <Badge
                  variant='outline'
                  className={cn(
                    'font-mono text-[11px]',
                    statusBadgeClass(log.status_code)
                  )}
                >
                  {log.status_code > 0
                    ? `HTTP ${log.status_code}`
                    : t('No HTTP status')}
                </Badge>
                <Badge
                  variant={log.is_retry_error ? 'warning' : 'destructive'}
                  className='text-[10px]'
                >
                  {log.is_retry_error ? t('Retry failure') : t('Final failure')}
                </Badge>
                {log.is_retry_exhausted && (
                  <Badge
                    variant='outline'
                    className='border-rose-500/30 bg-rose-500/10 text-[10px] text-rose-700 dark:text-rose-400'
                  >
                    {t('Retry exhausted')}
                  </Badge>
                )}
                {log.is_group_level && (
                  <Badge variant='secondary' className='text-[10px]'>
                    {t('Group-level / No channel')}
                  </Badge>
                )}
                {log.is_ignored && (
                  <Badge variant='outline' className='text-[10px]'>
                    {t('Client ignored')}
                  </Badge>
                )}
                {log.model_name && (
                  <span className='font-mono text-[11px] font-medium'>
                    {log.model_name}
                  </span>
                )}
              </div>

              <div className='flex items-center gap-2'>
                <span className='text-muted-foreground font-mono text-[11px]'>
                  {formatTimestamp(log.created_at)}
                </span>
                {log.request_id && (
                  <Button
                    variant='ghost'
                    size='sm'
                    className='h-6 px-2 text-[11px]'
                    render={
                      <Link
                        to='/usage-logs/$section'
                        params={{ section: 'common' }}
                        search={buildUsageLogsSearch({
                          requestId: log.request_id,
                        })}
                      />
                    }
                  >
                    {t('Trace log')}
                    <ExternalLink className='ml-1 size-3' />
                  </Button>
                )}
              </div>
            </div>

            <div className='text-muted-foreground flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[11px]'>
              <span>
                {t('Group')}: {log.group_name}
              </span>
              {!log.is_group_level && (
                <span>
                  {t('Channel')}: #{log.channel_id} {log.channel_name}
                </span>
              )}
              {log.use_channel && log.use_channel.length > 1 && (
                <span className='font-mono'>
                  {t('Retry chain')}: {log.use_channel.join(' -> ')}
                </span>
              )}
              {log.request_id && (
                <span className='font-mono'>req: {log.request_id}</span>
              )}
            </div>

            <pre className='bg-muted/50 max-h-32 overflow-auto rounded-md border p-2 font-mono text-[11px] break-all whitespace-pre-wrap'>
              {log.real_error || log.message}
            </pre>
          </div>
        ))}
      </div>
    )
  }

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='flex flex-wrap items-center gap-2'>
          <div
            role='group'
            aria-label={t('Error view mode')}
            className='bg-muted inline-flex rounded-lg p-0.5'
          >
            <button
              type='button'
              aria-pressed={subView === 'summary'}
              onClick={() => setSubView('summary')}
              className={cn(
                'rounded-md px-2.5 py-1 text-xs font-medium transition-colors',
                subView === 'summary'
                  ? 'bg-background text-foreground shadow-xs'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              {t('Top error patterns')} ({props.errors.length})
            </button>
            <button
              type='button'
              aria-pressed={subView === 'recent'}
              onClick={() => setSubView('recent')}
              className={cn(
                'rounded-md px-2.5 py-1 text-xs font-medium transition-colors',
                subView === 'recent'
                  ? 'bg-background text-foreground shadow-xs'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              {t('Recent raw error logs')}
            </button>
          </div>

          <div
            role='group'
            aria-label={t('Error failure stage')}
            className='bg-muted inline-flex rounded-lg p-0.5'
          >
            {ERROR_KIND_OPTIONS.map((opt) => {
              const active = props.errorKind === opt.value
              return (
                <button
                  key={opt.value}
                  type='button'
                  aria-pressed={active}
                  onClick={() => props.onErrorKindChange(opt.value)}
                  className={cn(
                    'rounded-md px-2 py-1 text-[11px] font-medium transition-colors',
                    active
                      ? 'bg-background text-foreground shadow-xs'
                      : 'text-muted-foreground hover:text-foreground'
                  )}
                >
                  {t(opt.labelKey)}
                </button>
              )
            })}
          </div>
        </div>

        <div className='flex items-center gap-2'>
          {subView === 'recent' && (
            <Button
              type='button'
              variant='outline'
              size='sm'
              className='h-7 text-xs'
              onClick={() => void recentQuery.refetch()}
              disabled={recentQuery.isFetching}
            >
              <RefreshCw
                className={cn(
                  'mr-1 size-3',
                  recentQuery.isFetching && 'animate-spin'
                )}
              />
              {t('Refresh')}
            </Button>
          )}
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
                  channelId: props.channelId,
                  model: props.model || undefined,
                  errorOnly: true,
                  startTs: props.windowSpec?.start_ts,
                  endTs: props.windowSpec?.end_ts,
                  granularity: props.windowSpec?.granularity,
                })}
              />
            }
          >
            <span>{t('Open in usage logs')}</span>
            <ExternalLink className='ml-1 size-3' />
          </Button>
        </div>
      </div>

      {props.totalErrorCount > 0 && subView === 'summary' && (
        <div className='text-muted-foreground text-[11px]'>
          {t(
            'Error events include both final failures and intermediate retry attempts unless filtered above.'
          )}
        </div>
      )}

      {content}
    </div>
  )
}
