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
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { PlusCircle } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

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
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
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
  adjustAdminActivityUserDraws,
  extractActivityErrorMessage,
  getAdminActivityChanceLogs,
} from '@/features/activity/api'
import { ACTIVITY_QUERY_KEYS } from '@/features/activity/constants'
import dayjs from '@/lib/dayjs'

type ChancesAdjustTabProps = {
  currentRoundId: number
}

const PAGE_SIZE = 15

export function ChancesAdjustTab(props: ChancesAdjustTabProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  // Adjustment form
  const [targetType, setTargetType] = useState<'username' | 'user_id'>(
    'username'
  )
  const [targetIdentifier, setTargetIdentifier] = useState('')
  const [deltaInput, setDeltaInput] = useState('1')
  const [remark, setRemark] = useState('')

  // Log filters
  const [page, setPage] = useState(1)
  const [keywordInput, setKeywordInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const [sourceFilter, setSourceFilter] = useState('all')

  const logsQuery = useQuery({
    queryKey: [
      ...ACTIVITY_QUERY_KEYS.adminChanceLogs,
      { page, keyword, sourceFilter },
    ],
    queryFn: () =>
      getAdminActivityChanceLogs({
        p: page,
        page_size: PAGE_SIZE,
        keyword: keyword || undefined,
        source: sourceFilter === 'all' ? undefined : sourceFilter,
      }),
    placeholderData: keepPreviousData,
  })

  const adjustMutation = useMutation({
    mutationFn: adjustAdminActivityUserDraws,
    onSuccess: (res) => {
      toast.success(
        t('Adjusted successfully. User now has {{count}} bonus spin(s).', {
          count: res.bonus_draws,
        })
      )
      setTargetIdentifier('')
      setDeltaInput('1')
      setRemark('')
      void queryClient.invalidateQueries({
        queryKey: ACTIVITY_QUERY_KEYS.adminChanceLogs,
      })
    },
    onError: (err) => {
      toast.error(
        extractActivityErrorMessage(
          err,
          t('Failed to adjust user spin chances')
        )
      )
    },
  })

  const handleAdjust = (e: React.FormEvent) => {
    e.preventDefault()
    const target = targetIdentifier.trim()
    if (!target) {
      toast.error(
        targetType === 'user_id'
          ? t('Please enter a user ID')
          : t('Please enter a username')
      )
      return
    }
    const delta = Math.trunc(Number(deltaInput))
    if (!Number.isFinite(delta) || delta === 0) {
      toast.error(t('Adjustment must be a non-zero integer'))
      return
    }
    if (targetType === 'user_id') {
      if (!/^\d+$/.test(target) || Number(target) <= 0) {
        toast.error(t('User ID must be a positive integer'))
        return
      }
      adjustMutation.mutate({
        user_id: Number(target),
        delta,
        remark: remark.trim(),
      })
      return
    }
    adjustMutation.mutate({
      username: target,
      delta,
      remark: remark.trim(),
    })
  }

  const sourceLabels: Record<string, string> = {
    all: t('All Sources'),
    admin_adjust: t('Admin Adjust'),
    invite: t('Invite Reward'),
    topup: t('Online Recharge'),
    redemption: t('Redemption Recharge'),
    draw_daily_free: t('Daily Free Spin'),
    draw_bonus: t('Bonus Spin Used'),
  }

  const items = logsQuery.data?.items ?? []
  const total = logsQuery.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  return (
    <div className='space-y-6'>
      {/* Adjust user chances card */}
      <Card>
        <CardHeader>
          <CardTitle className='text-base'>
            {t('Adjust User Bonus Spins')}
          </CardTitle>
          <CardDescription>
            {t(
              'Grant or deduct bonus spins for a specific user in current round #{{round}}. Use a positive number to add and a negative number to deduct.',
              { round: props.currentRoundId }
            )}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form
            onSubmit={handleAdjust}
            className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'
          >
            <div className='space-y-1.5'>
              <Label htmlFor='activity-adjust-target'>
                {targetType === 'user_id' ? t('User ID') : t('Username')}
              </Label>
              <div className='flex items-center gap-2'>
                <Select
                  value={targetType}
                  onValueChange={(value) => {
                    if (value === 'username' || value === 'user_id') {
                      setTargetType(value)
                    }
                  }}
                >
                  <SelectTrigger
                    aria-label={t('Target lookup mode')}
                    className='w-28 shrink-0'
                  >
                    <SelectValue>
                      {targetType === 'user_id' ? t('User ID') : t('Username')}
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value='username'>{t('Username')}</SelectItem>
                    <SelectItem value='user_id'>{t('User ID')}</SelectItem>
                  </SelectContent>
                </Select>
                <Input
                  id='activity-adjust-target'
                  value={targetIdentifier}
                  onChange={(e) => setTargetIdentifier(e.target.value)}
                  placeholder={
                    targetType === 'user_id' ? t('e.g. 42') : t('e.g. alice')
                  }
                />
              </div>
            </div>
            <div className='space-y-1.5'>
              <Label htmlFor='activity-adjust-delta'>
                {t('Delta (+add / -deduct)')}
              </Label>
              <Input
                id='activity-adjust-delta'
                type='number'
                value={deltaInput}
                onChange={(e) => setDeltaInput(e.target.value)}
              />
            </div>
            <div className='space-y-1.5'>
              <Label htmlFor='activity-adjust-remark'>{t('Remark')}</Label>
              <Input
                id='activity-adjust-remark'
                value={remark}
                onChange={(e) => setRemark(e.target.value)}
                placeholder={t('Reason for adjustment')}
                maxLength={255}
              />
            </div>
            <div className='flex items-end'>
              <Button
                type='submit'
                disabled={adjustMutation.isPending}
                className='w-full gap-1.5'
              >
                <PlusCircle aria-hidden='true' className='size-4' />
                {t('Apply Adjustment')}
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>

      {/* Chance logs card */}
      <Card>
        <CardHeader>
          <CardTitle className='text-base'>
            {t('Spin Chance Audit Logs')}
          </CardTitle>
        </CardHeader>
        <CardContent className='space-y-4'>
          <div className='flex flex-wrap items-center gap-2'>
            <form
              className='flex items-center gap-2'
              onSubmit={(e) => {
                e.preventDefault()
                setKeyword(keywordInput.trim())
                setPage(1)
              }}
            >
              <Input
                value={keywordInput}
                onChange={(e) => setKeywordInput(e.target.value)}
                placeholder={t('Search username or remark')}
                className='w-56'
              />
              <Button type='submit' size='sm' variant='outline'>
                {t('Search')}
              </Button>
            </form>

            <Select
              value={sourceFilter}
              onValueChange={(value) => {
                if (value !== null) {
                  setSourceFilter(value)
                  setPage(1)
                }
              }}
            >
              <SelectTrigger className='w-44'>
                <SelectValue>
                  {sourceLabels[sourceFilter] ?? t('All Sources')}
                </SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='all'>{t('All Sources')}</SelectItem>
                <SelectItem value='admin_adjust'>
                  {t('Admin Adjust')}
                </SelectItem>
                <SelectItem value='invite'>{t('Invite Reward')}</SelectItem>
                <SelectItem value='topup'>{t('Online Recharge')}</SelectItem>
                <SelectItem value='redemption'>
                  {t('Redemption Recharge')}
                </SelectItem>
                <SelectItem value='draw_daily_free'>
                  {t('Daily Free Spin')}
                </SelectItem>
                <SelectItem value='draw_bonus'>
                  {t('Bonus Spin Used')}
                </SelectItem>
              </SelectContent>
            </Select>
          </div>

          {logsQuery.isLoading && (
            <div className='space-y-2'>
              <Skeleton className='h-10 w-full' />
              <Skeleton className='h-10 w-full' />
            </div>
          )}
          {!logsQuery.isLoading && items.length === 0 && (
            <div className='text-muted-foreground rounded-lg border border-dashed py-10 text-center text-sm'>
              {t('No chance logs yet.')}
            </div>
          )}
          {!logsQuery.isLoading && items.length > 0 && (
            <div className='space-y-4'>
              <div className='overflow-x-auto'>
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{t('User')}</TableHead>
                      <TableHead>{t('Delta')}</TableHead>
                      <TableHead>{t('Source')}</TableHead>
                      <TableHead>{t('Remark')}</TableHead>
                      <TableHead>{t('Operator')}</TableHead>
                      <TableHead>{t('Round')}</TableHead>
                      <TableHead>{t('Time')}</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {items.map((log) => (
                      <TableRow key={log.id}>
                        <TableCell className='font-medium'>
                          {log.username || `#${log.user_id}`}
                        </TableCell>
                        <TableCell>
                          <Badge
                            variant='secondary'
                            className={
                              log.delta > 0
                                ? 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
                                : 'bg-slate-500/15 text-slate-700 dark:text-slate-300'
                            }
                          >
                            {log.delta > 0 ? `+${log.delta}` : log.delta}
                          </Badge>
                        </TableCell>
                        <TableCell className='text-xs'>
                          {sourceLabels[log.source] ?? log.source}
                        </TableCell>
                        <TableCell className='text-muted-foreground max-w-[220px] truncate text-xs'>
                          {log.remark || '-'}
                        </TableCell>
                        <TableCell className='text-muted-foreground text-xs'>
                          {log.operator_name ||
                            (log.operator_id > 0 ? `#${log.operator_id}` : '-')}
                        </TableCell>
                        <TableCell className='text-muted-foreground text-xs tabular-nums'>
                          #{log.round_id}
                        </TableCell>
                        <TableCell className='text-muted-foreground text-xs whitespace-nowrap'>
                          {dayjs
                            .unix(log.created_time)
                            .format('YYYY-MM-DD HH:mm')}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>

              {totalPages > 1 && (
                <div className='flex items-center justify-between pt-2'>
                  <span className='text-muted-foreground text-xs'>
                    {t('Page {{page}} of {{total}}', {
                      page,
                      total: totalPages,
                    })}
                  </span>
                  <div className='flex items-center gap-2'>
                    <Button
                      type='button'
                      size='sm'
                      variant='outline'
                      disabled={page <= 1}
                      onClick={() => setPage((p) => Math.max(1, p - 1))}
                    >
                      {t('Previous')}
                    </Button>
                    <Button
                      type='button'
                      size='sm'
                      variant='outline'
                      disabled={page >= totalPages}
                      onClick={() =>
                        setPage((p) => Math.min(totalPages, p + 1))
                      }
                    >
                      {t('Next')}
                    </Button>
                  </div>
                </div>
              )}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
