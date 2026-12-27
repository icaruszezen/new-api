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
import { Link } from '@tanstack/react-router'
import { ExternalLink, FileText, Search } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { CHANNEL_STATUS, CHANNEL_TYPES } from '@/features/channels/constants'
import { cn } from '@/lib/utils'

import {
  buildChannelsPageSearch,
  buildUsageLogsSearch,
  formatCompactNumber,
  formatLatencyMs,
  formatMs,
  formatPercent,
  getRateToneClass,
} from '../lib/format'
import type { ChannelHealthItem, WindowSpec } from '../types'
import { HealthStatusBadge } from './health-status-badge'

function ChannelLifecycleBadge(props: { channel: ChannelHealthItem }) {
  const { t } = useTranslation()
  const ch = props.channel

  if (ch.deleted) {
    return (
      <Badge variant='secondary' className='text-[10px]'>
        {t('Deleted channel')}
      </Badge>
    )
  }
  if (ch.removed_from_group) {
    return (
      <Badge variant='outline' className='text-[10px]'>
        {t('Removed from group')}
      </Badge>
    )
  }
  if (ch.status === CHANNEL_STATUS.MANUAL_DISABLED) {
    return (
      <Badge variant='secondary' className='text-[10px]'>
        {t('Disabled')}
      </Badge>
    )
  }
  if (ch.status === CHANNEL_STATUS.AUTO_DISABLED) {
    return (
      <Badge variant='warning' className='text-[10px]'>
        {t('Auto Disabled')}
      </Badge>
    )
  }
  return null
}

export function ChannelsTab(props: {
  channels: ChannelHealthItem[]
  group: string
  model: string
  window?: WindowSpec
  loading: boolean
  onSelectChannel: (channel: ChannelHealthItem) => void
}) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [hideIdle, setHideIdle] = useState(false)

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    return props.channels.filter((ch) => {
      if (hideIdle && ch.total_count <= 0) return false
      if (!q) return true
      return (
        ch.channel_name.toLowerCase().includes(q) ||
        String(ch.channel_id).includes(q)
      )
    })
  }, [props.channels, search, hideIdle])

  if (props.loading && props.channels.length === 0) {
    return (
      <div className='space-y-2 p-1'>
        {[1, 2, 3, 4].map((idx) => (
          <Skeleton key={idx} className='h-12 w-full rounded-lg' />
        ))}
      </div>
    )
  }

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='relative w-full max-w-xs'>
          <Search
            className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
            aria-hidden='true'
          />
          <Input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t('Filter channels by name or ID...')}
            aria-label={t('Filter channels by name or ID...')}
            className='h-8 pl-8 text-xs'
          />
        </div>

        <label className='text-muted-foreground flex cursor-pointer items-center gap-2 text-xs select-none'>
          <Switch
            size='sm'
            checked={hideIdle}
            onCheckedChange={(checked) => setHideIdle(checked)}
          />
          <span>{t('Hide channels without traffic')}</span>
        </label>
      </div>

      {filtered.length === 0 ? (
        <div className='text-muted-foreground rounded-lg border border-dashed py-10 text-center text-xs'>
          {t('No matching channels')}
        </div>
      ) : (
        <div className='overflow-x-auto rounded-lg border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('Channel')}</TableHead>
                <TableHead>{t('Status')}</TableHead>
                <TableHead className='text-right'>{t('Attempts')}</TableHead>
                <TableHead className='text-right'>
                  {t('Success rate')}
                </TableHead>
                <TableHead className='text-right'>
                  {t('Cache hit rate')}
                </TableHead>
                <TableHead className='text-right'>{t('Retries')}</TableHead>
                <TableHead className='text-right'>{t('Errors')}</TableHead>
                <TableHead className='text-right'>
                  {t('Latency / TTFT')}
                </TableHead>
                <TableHead className='text-right'>{t('Links')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.map((ch) => {
                const channelRetries =
                  ch.same_channel_retries + ch.retry_switch_out_count
                const typeLabel =
                  CHANNEL_TYPES[ch.channel_type as keyof typeof CHANNEL_TYPES]

                return (
                  <TableRow
                    key={ch.channel_id}
                    tabIndex={0}
                    role='button'
                    onClick={() => props.onSelectChannel(ch)}
                    onKeyDown={(e) => {
                      if (e.target !== e.currentTarget) return
                      if (e.key === 'Enter' || e.key === ' ') {
                        e.preventDefault()
                        props.onSelectChannel(ch)
                      }
                    }}
                    className={cn(
                      'cursor-pointer transition-colors',
                      ch.deleted && 'opacity-70'
                    )}
                  >
                    <TableCell className='max-w-[240px]'>
                      <div className='flex flex-col gap-0.5'>
                        <div className='flex flex-wrap items-center gap-1.5'>
                          <span className='text-muted-foreground font-mono text-[11px]'>
                            #{ch.channel_id}
                          </span>
                          {ch.channel_name !== `#${ch.channel_id}` && (
                            <span className='truncate font-medium'>
                              {ch.channel_name}
                            </span>
                          )}
                          <ChannelLifecycleBadge channel={ch} />
                          {ch.multi_group && (
                            <Tooltip>
                              <TooltipTrigger
                                render={
                                  <Badge
                                    variant='outline'
                                    className='text-[10px]'
                                  >
                                    {ch.groups.length} {t('groups')}
                                  </Badge>
                                }
                              />
                              <TooltipContent>
                                {ch.groups.join(', ')}
                              </TooltipContent>
                            </Tooltip>
                          )}
                        </div>
                        {typeLabel && (
                          <span className='text-muted-foreground text-[11px]'>
                            {t(typeLabel)}
                          </span>
                        )}
                      </div>
                    </TableCell>

                    <TableCell>
                      <HealthStatusBadge status={ch.health_status} />
                    </TableCell>

                    <TableCell className='text-right font-mono text-xs tabular-nums'>
                      {formatCompactNumber(ch.total_count)}
                    </TableCell>

                    <TableCell
                      className={cn(
                        'text-right font-mono text-xs font-semibold tabular-nums',
                        getRateToneClass(ch.success_rate, 'success')
                      )}
                    >
                      {formatPercent(ch.success_rate)}
                    </TableCell>

                    <TableCell className='text-right font-mono text-xs tabular-nums'>
                      <Tooltip>
                        <TooltipTrigger
                          render={
                            <span
                              className={cn(
                                'cursor-help underline decoration-dotted underline-offset-2',
                                getRateToneClass(ch.cache_hit_rate, 'cache')
                              )}
                            >
                              {formatPercent(ch.cache_hit_rate)}
                            </span>
                          }
                        />
                        <TooltipContent>
                          <div className='space-y-0.5 text-xs'>
                            <div>
                              {t('Cache read')}:{' '}
                              {formatPercent(ch.cache_hit_rate)}
                            </div>
                            <div>
                              {t('Cache write')}:{' '}
                              {formatPercent(ch.cache_write_rate)}
                            </div>
                            <div>
                              {t('Total cache')}:{' '}
                              {formatPercent(ch.cache_total_rate)}
                            </div>
                          </div>
                        </TooltipContent>
                      </Tooltip>
                    </TableCell>

                    <TableCell className='text-right font-mono text-xs tabular-nums'>
                      <Tooltip>
                        <TooltipTrigger
                          render={
                            <div className='inline-flex flex-col items-end'>
                              <span
                                className={getRateToneClass(
                                  ch.retry_rate,
                                  'retry'
                                )}
                              >
                                {formatPercent(ch.retry_rate)}
                              </span>
                              {channelRetries > 0 && (
                                <span className='text-muted-foreground text-[10px]'>
                                  {formatCompactNumber(channelRetries)}
                                </span>
                              )}
                            </div>
                          }
                        />
                        <TooltipContent>
                          <div className='space-y-0.5 text-xs'>
                            <div>
                              {t('Same-channel retries')}:{' '}
                              {formatCompactNumber(ch.same_channel_retries)}
                            </div>
                            <div>
                              {t('Switch-out failures')}:{' '}
                              {formatCompactNumber(ch.retry_switch_out_count)}
                            </div>
                          </div>
                        </TooltipContent>
                      </Tooltip>
                    </TableCell>

                    <TableCell
                      className={cn(
                        'text-right font-mono text-xs tabular-nums',
                        ch.error_count > 0
                          ? 'text-rose-600 dark:text-rose-400'
                          : 'text-muted-foreground'
                      )}
                    >
                      {formatCompactNumber(ch.error_count)}
                    </TableCell>

                    <TableCell className='text-muted-foreground text-right font-mono text-[11px] tabular-nums'>
                      <div>
                        {formatLatencyMs(
                          ch.avg_latency_ms,
                          ch.latency_sample_count
                        )}
                      </div>
                      <div className='text-[10px]'>
                        TTFT {formatMs(ch.avg_ttft_ms)}
                      </div>
                    </TableCell>

                    <TableCell
                      className='text-right'
                      onClick={(e) => e.stopPropagation()}
                      onKeyDown={(e) => e.stopPropagation()}
                    >
                      <div className='inline-flex items-center justify-end gap-1'>
                        <Tooltip>
                          <TooltipTrigger
                            render={
                              <Button
                                variant='ghost'
                                size='icon'
                                className='size-7'
                                aria-label={t('View usage logs')}
                                render={
                                  <Link
                                    to='/usage-logs/$section'
                                    params={{ section: 'common' }}
                                    search={buildUsageLogsSearch({
                                      group: props.group || undefined,
                                      channelId: ch.channel_id,
                                      model: props.model || undefined,
                                      startTs: props.window?.start_ts,
                                      endTs: props.window?.end_ts,
                                      granularity: props.window?.granularity,
                                    })}
                                  />
                                }
                              >
                                <FileText className='size-3.5' />
                              </Button>
                            }
                          />
                          <TooltipContent>
                            {t('View usage logs')}
                          </TooltipContent>
                        </Tooltip>

                        {!ch.deleted && (
                          <Tooltip>
                            <TooltipTrigger
                              render={
                                <Button
                                  variant='ghost'
                                  size='icon'
                                  className='size-7'
                                  aria-label={t('Open in channel management')}
                                  render={
                                    <Link
                                      to='/channels'
                                      search={buildChannelsPageSearch({
                                        group: props.group || undefined,
                                        channelName: ch.channel_name,
                                      })}
                                    />
                                  }
                                >
                                  <ExternalLink className='size-3.5' />
                                </Button>
                              }
                            />
                            <TooltipContent>
                              {t('Open in channel management')}
                            </TooltipContent>
                          </Tooltip>
                        )}
                      </div>
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        </div>
      )}
    </div>
  )
}
