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
import { AlertTriangle, ExternalLink, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Progress } from '@/components/ui/progress'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { formatNumber } from '@/lib/format'

import { getODOverview, odConfigQueryKeys } from '../api'

type RangePreset = 'today' | '7d' | '30d' | 'custom'

function toDateInputValue(date: Date): string {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

function computeRangeTimestamps(
  preset: RangePreset,
  customStartDate: string,
  customEndDate: string
): {
  start: number
  end: number
} {
  const nowSec = Math.floor(Date.now() / 1000)
  if (preset === 'custom') {
    const [startDateStr, endDateStr] =
      customStartDate && customEndDate && customStartDate > customEndDate
        ? [customEndDate, customStartDate]
        : [customStartDate, customEndDate]
    const parsedStart = startDateStr
      ? Math.floor(new Date(`${startDateStr}T00:00:00`).getTime() / 1000)
      : nowSec - 7 * 86400
    const parsedEnd = endDateStr
      ? Math.floor(new Date(`${endDateStr}T23:59:59`).getTime() / 1000)
      : nowSec
    const safeStart = Number.isFinite(parsedStart)
      ? parsedStart
      : nowSec - 7 * 86400
    const safeEnd = Number.isFinite(parsedEnd) ? parsedEnd : nowSec
    return {
      start: Math.min(safeStart, safeEnd),
      end: Math.max(safeStart, safeEnd),
    }
  }
  if (preset === 'today') {
    const startOfDay = new Date()
    startOfDay.setHours(0, 0, 0, 0)
    return { start: Math.floor(startOfDay.getTime() / 1000), end: nowSec }
  }
  const days = preset === '7d' ? 7 : 30
  return { start: nowSec - days * 86400, end: nowSec }
}

export function OverviewTab() {
  const { t } = useTranslation()
  const [rangePreset, setRangePreset] = useState<RangePreset>('7d')
  const [customStartDate, setCustomStartDate] = useState(() =>
    toDateInputValue(new Date(Date.now() - 7 * 86400 * 1000))
  )
  const [customEndDate, setCustomEndDate] = useState(() =>
    toDateInputValue(new Date())
  )

  const rangeKey =
    rangePreset === 'custom'
      ? `custom:${customStartDate}:${customEndDate}`
      : rangePreset

  const overviewQuery = useQuery({
    queryKey: odConfigQueryKeys.overview(rangeKey),
    // Compute timestamps inside queryFn so clicking Refresh always fetches up to "now".
    queryFn: () => {
      const { start, end } = computeRangeTimestamps(
        rangePreset,
        customStartDate,
        customEndDate
      )
      return getODOverview(start, end)
    },
  })

  const stats = overviewQuery.data
  const budgetPct = stats
    ? Math.min(
        100,
        (stats.month_estimated_cost_usd /
          Math.max(1, stats.monthly_budget_reference_usd)) *
          100
      )
    : 0

  const rangeOptions: { key: RangePreset; label: string }[] = [
    { key: 'today', label: t('Today') },
    { key: '7d', label: t('Last 7 Days') },
    { key: '30d', label: t('Last 30 Days') },
    { key: 'custom', label: t('Custom Range') },
  ]

  const renderOverviewBody = () => {
    if (overviewQuery.isError) {
      return (
        <Alert variant='destructive'>
          <AlertTriangle className='h-4 w-4' />
          <AlertDescription className='flex flex-wrap items-center justify-between gap-2 text-xs'>
            <span>
              {overviewQuery.error instanceof Error
                ? overviewQuery.error.message
                : t('Failed to load OD Hub overview')}
            </span>
            <Button
              type='button'
              size='sm'
              variant='outline'
              onClick={() => {
                void overviewQuery.refetch()
              }}
            >
              {t('Retry')}
            </Button>
          </AlertDescription>
        </Alert>
      )
    }

    if (overviewQuery.isLoading || !stats) {
      return (
        <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
          <Skeleton className='h-24 w-full' />
          <Skeleton className='h-24 w-full' />
          <Skeleton className='h-24 w-full' />
          <Skeleton className='h-24 w-full' />
        </div>
      )
    }

    return (
      <>
        <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
          <Card>
            <CardHeader className='pb-2'>
              <CardDescription>{t('OD Total Tasks')}</CardDescription>
              <CardTitle className='font-mono text-2xl'>
                {formatNumber(stats.total_tasks)}
              </CardTitle>
            </CardHeader>
            <CardContent className='text-muted-foreground text-xs'>
              {t('In progress: {{count}}', {
                count: stats.in_progress_tasks,
              })}
            </CardContent>
          </Card>

          <Card>
            <CardHeader className='pb-2'>
              <CardDescription>{t('Success Rate')}</CardDescription>
              <CardTitle className='font-mono text-2xl'>
                {stats.success_rate_pct.toFixed(1)}%
              </CardTitle>
            </CardHeader>
            <CardContent className='text-muted-foreground text-xs'>
              {t('{{ok}} succeeded · {{failed}} failed (auto-refunded)', {
                ok: stats.succeeded_tasks,
                failed: stats.failed_tasks,
              })}
            </CardContent>
          </Card>

          <Card>
            <CardHeader className='pb-2'>
              <CardDescription>{t('Site Revenue')}</CardDescription>
              <CardTitle className='font-mono text-2xl'>
                ${stats.total_revenue_usd.toFixed(4)}
              </CardTitle>
            </CardHeader>
            <CardContent className='text-muted-foreground font-mono text-xs'>
              {formatNumber(stats.total_revenue_quota)} {t('Quota')}
            </CardContent>
          </Card>

          <Card>
            <CardHeader className='pb-2'>
              <CardDescription>
                {t('Est. Upstream Cost & Profit')}
              </CardDescription>
              <CardTitle className='font-mono text-2xl'>
                ${stats.estimated_upstream_cost_usd.toFixed(4)}
              </CardTitle>
            </CardHeader>
            <CardContent className='text-xs'>
              <span
                className={
                  stats.estimated_profit_usd >= 0
                    ? 'font-mono text-emerald-600 dark:text-emerald-400'
                    : 'text-destructive font-mono'
                }
              >
                {t('Net')}: {stats.estimated_profit_usd >= 0 ? '+' : '-'}$
                {Math.abs(stats.estimated_profit_usd).toFixed(4)} (
                {stats.estimated_margin_pct.toFixed(1)}%)
              </span>
            </CardContent>
          </Card>
        </div>

        <Card>
          <CardHeader className='pb-2'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <CardTitle className='text-sm'>
                {t('Current Month Estimated Top Model Spend')}
              </CardTitle>
              <span className='font-mono text-xs'>
                ${stats.month_estimated_cost_usd.toFixed(2)} / $
                {stats.monthly_budget_reference_usd.toFixed(0)} (
                {budgetPct.toFixed(1)}%)
              </span>
            </div>
          </CardHeader>
          <CardContent>
            <Progress value={budgetPct} />
          </CardContent>
        </Card>

        <Card>
          <CardHeader className='pb-2'>
            <CardTitle className='text-base'>
              {t('Model × Resolution Breakdown')}
            </CardTitle>
          </CardHeader>
          <CardContent className='p-0'>
            <div className='overflow-x-auto'>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('Model')}</TableHead>
                    <TableHead>{t('Resolution')}</TableHead>
                    <TableHead>{t('Tasks')}</TableHead>
                    <TableHead>{t('Total Seconds')}</TableHead>
                    <TableHead>{t('Success Rate')}</TableHead>
                    <TableHead>{t('Avg Latency')}</TableHead>
                    <TableHead>{t('Revenue')}</TableHead>
                    <TableHead>{t('Est. Cost')}</TableHead>
                    <TableHead>{t('Est. Profit')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {stats.breakdown.length === 0 ? (
                    <TableRow>
                      <TableCell
                        colSpan={9}
                        className='text-muted-foreground py-8 text-center text-sm'
                      >
                        {t('No OD tasks recorded in this time window')}
                      </TableCell>
                    </TableRow>
                  ) : (
                    stats.breakdown.map((row) => (
                      <TableRow key={`${row.model}-${row.resolution}`}>
                        <TableCell className='font-mono text-xs font-medium'>
                          {row.model}
                        </TableCell>
                        <TableCell>
                          <Badge variant='outline' className='text-xs'>
                            {row.resolution}
                          </Badge>
                        </TableCell>
                        <TableCell className='font-mono text-xs'>
                          {row.task_count}
                        </TableCell>
                        <TableCell className='font-mono text-xs'>
                          {row.total_seconds}s
                        </TableCell>
                        <TableCell className='font-mono text-xs'>
                          {row.success_rate_pct.toFixed(1)}%
                        </TableCell>
                        <TableCell className='font-mono text-xs'>
                          {row.avg_latency_seconds > 0
                            ? `${row.avg_latency_seconds.toFixed(1)}s`
                            : '-'}
                        </TableCell>
                        <TableCell className='font-mono text-xs'>
                          ${row.revenue_usd.toFixed(4)}
                        </TableCell>
                        <TableCell className='font-mono text-xs'>
                          ${row.estimated_cost_usd.toFixed(4)}
                        </TableCell>
                        <TableCell className='font-mono text-xs'>
                          <span
                            className={
                              row.estimated_profit_usd >= 0
                                ? 'text-emerald-600 dark:text-emerald-400'
                                : 'text-destructive'
                            }
                          >
                            {row.estimated_profit_usd >= 0 ? '+' : '-'}$
                            {Math.abs(row.estimated_profit_usd).toFixed(4)}
                          </span>
                        </TableCell>
                      </TableRow>
                    ))
                  )}
                </TableBody>
              </Table>
            </div>
          </CardContent>
        </Card>
      </>
    )
  }

  return (
    <div className='space-y-4'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='flex flex-wrap items-center gap-1.5'>
          {rangeOptions.map((opt) => (
            <Button
              key={opt.key}
              type='button'
              size='sm'
              variant={rangePreset === opt.key ? 'default' : 'outline'}
              onClick={() => setRangePreset(opt.key)}
            >
              {opt.label}
            </Button>
          ))}
          {rangePreset === 'custom' && (
            <div className='flex flex-wrap items-center gap-1.5 pl-1'>
              <Input
                type='date'
                aria-label={t('Start Date')}
                value={customStartDate}
                onChange={(e) => setCustomStartDate(e.target.value)}
                className='h-8 w-36 text-xs'
              />
              <span className='text-muted-foreground text-xs'>—</span>
              <Input
                type='date'
                aria-label={t('End Date')}
                value={customEndDate}
                onChange={(e) => setCustomEndDate(e.target.value)}
                className='h-8 w-36 text-xs'
              />
            </div>
          )}
        </div>

        <div className='flex items-center gap-2'>
          <Button
            type='button'
            size='sm'
            variant='outline'
            onClick={() => void overviewQuery.refetch()}
            disabled={overviewQuery.isFetching}
          >
            <RefreshCw
              className={
                overviewQuery.isFetching
                  ? 'mr-1.5 h-3.5 w-3.5 animate-spin'
                  : 'mr-1.5 h-3.5 w-3.5'
              }
            />
            {t('Refresh')}
          </Button>
          <Link
            to='/usage-logs/$section'
            params={{ section: 'task' }}
            search={
              stats && stats.managed_channel_id > 0
                ? { channel: String(stats.managed_channel_id) }
                : undefined
            }
            className={buttonVariants({ variant: 'outline', size: 'sm' })}
          >
            <ExternalLink className='mr-1.5 h-3.5 w-3.5' />
            {t('View Task Logs')}
          </Link>
        </div>
      </div>

      {stats?.conflicting_models &&
        Object.keys(stats.conflicting_models).length > 0 && (
          <Alert>
            <AlertTriangle className='h-4 w-4' />
            <AlertDescription className='text-xs'>
              {t(
                'Model routing conflict detected: other enabled channels also advertise {{models}}. Review channel priorities or disable duplicates.',
                { models: Object.keys(stats.conflicting_models).join(', ') }
              )}
            </AlertDescription>
          </Alert>
        )}

      {renderOverviewBody()}
    </div>
  )
}
