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
import { Filter, Search } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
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
import { cn } from '@/lib/utils'

import {
  formatCompactNumber,
  formatLatencyMs,
  formatMs,
  formatPercent,
  getRateToneClass,
} from '../lib/format'
import type { ModelHealthItem } from '../types'
import { HealthStatusBadge } from './health-status-badge'

export function ModelsTab(props: {
  models: ModelHealthItem[]
  selectedModel?: string
  loading: boolean
  isChannelScope?: boolean
  onSelectModel?: (model: string) => void
}) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    if (!q) return props.models
    return props.models.filter((item) =>
      item.model_name.toLowerCase().includes(q)
    )
  }, [props.models, search])

  if (props.loading && props.models.length === 0) {
    return (
      <div className='space-y-2 p-1'>
        {[1, 2, 3].map((idx) => (
          <Skeleton key={idx} className='h-11 w-full rounded-lg' />
        ))}
      </div>
    )
  }

  return (
    <div className='space-y-3'>
      <div className='relative w-full max-w-xs'>
        <Search
          className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
          aria-hidden='true'
        />
        <Input
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder={t('Filter models...')}
          aria-label={t('Filter models...')}
          className='h-8 pl-8 text-xs'
        />
      </div>

      {filtered.length === 0 ? (
        <div className='text-muted-foreground rounded-lg border border-dashed py-10 text-center text-xs'>
          {t('No model traffic in the selected time window')}
        </div>
      ) : (
        <div className='overflow-x-auto rounded-lg border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('Model')}</TableHead>
                <TableHead>{t('Status')}</TableHead>
                <TableHead className='text-right'>
                  {props.isChannelScope ? t('Attempts') : t('Requests')}
                </TableHead>
                <TableHead className='text-right'>
                  {t('Success rate')}
                </TableHead>
                <TableHead className='text-right'>
                  {t('Cache hit rate')}
                </TableHead>
                <TableHead className='text-right'>{t('Retry rate')}</TableHead>
                <TableHead className='text-right'>{t('Errors')}</TableHead>
                <TableHead className='text-right'>
                  {t('Latency / TTFT')}
                </TableHead>
                {props.onSelectModel && (
                  <TableHead className='text-right'>{t('Filter')}</TableHead>
                )}
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.map((item) => {
                const isSelected = props.selectedModel === item.model_name
                const retryCount = props.isChannelScope
                  ? item.same_channel_retries + item.retry_switch_out_count
                  : item.retried_request_count

                return (
                  <TableRow key={item.model_name}>
                    <TableCell className='max-w-[220px] font-mono text-xs font-medium'>
                      <span className='block truncate' title={item.model_name}>
                        {item.model_name}
                      </span>
                    </TableCell>
                    <TableCell>
                      <HealthStatusBadge status={item.health_status} />
                    </TableCell>
                    <TableCell className='text-right font-mono text-xs tabular-nums'>
                      {formatCompactNumber(item.total_count)}
                    </TableCell>
                    <TableCell
                      className={cn(
                        'text-right font-mono text-xs font-semibold tabular-nums',
                        getRateToneClass(item.success_rate, 'success')
                      )}
                    >
                      {formatPercent(item.success_rate)}
                    </TableCell>
                    <TableCell className='text-right font-mono text-xs tabular-nums'>
                      <Tooltip>
                        <TooltipTrigger
                          render={
                            <span
                              className={cn(
                                'cursor-help underline decoration-dotted underline-offset-2',
                                getRateToneClass(item.cache_hit_rate, 'cache')
                              )}
                            >
                              {formatPercent(item.cache_hit_rate)}
                            </span>
                          }
                        />
                        <TooltipContent>
                          <div className='space-y-0.5 text-xs'>
                            <div>
                              {t('Cache read')}:{' '}
                              {formatPercent(item.cache_hit_rate)}
                            </div>
                            <div>
                              {t('Cache write')}:{' '}
                              {formatPercent(item.cache_write_rate)}
                            </div>
                            <div>
                              {t('Total cache')}:{' '}
                              {formatPercent(item.cache_total_rate)}
                            </div>
                          </div>
                        </TooltipContent>
                      </Tooltip>
                    </TableCell>
                    <TableCell className='text-right font-mono text-xs tabular-nums'>
                      <div className='inline-flex flex-col items-end'>
                        <span
                          className={getRateToneClass(item.retry_rate, 'retry')}
                        >
                          {formatPercent(item.retry_rate)}
                        </span>
                        {retryCount > 0 && (
                          <span className='text-muted-foreground text-[10px]'>
                            {formatCompactNumber(retryCount)}
                          </span>
                        )}
                      </div>
                    </TableCell>
                    <TableCell
                      className={cn(
                        'text-right font-mono text-xs tabular-nums',
                        item.error_count > 0
                          ? 'text-rose-600 dark:text-rose-400'
                          : 'text-muted-foreground'
                      )}
                    >
                      {formatCompactNumber(item.error_count)}
                    </TableCell>
                    <TableCell className='text-muted-foreground text-right font-mono text-[11px] tabular-nums'>
                      <div>
                        {formatLatencyMs(
                          item.avg_latency_ms,
                          item.latency_sample_count
                        )}
                      </div>
                      <div className='text-[10px]'>
                        TTFT {formatMs(item.avg_ttft_ms)}
                      </div>
                    </TableCell>
                    {props.onSelectModel && (
                      <TableCell className='text-right'>
                        <Button
                          type='button'
                          variant={isSelected ? 'secondary' : 'ghost'}
                          size='sm'
                          className='h-7 px-2 text-xs'
                          onClick={() =>
                            props.onSelectModel?.(
                              isSelected ? '' : item.model_name
                            )
                          }
                        >
                          <Filter className='mr-1 size-3' />
                          {isSelected ? t('Clear') : t('Filter')}
                        </Button>
                      </TableCell>
                    )}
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
