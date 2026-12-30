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
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Label } from '@/components/ui/label'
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
import { formatQuotaWithCurrency } from '@/lib/currency'
import dayjs from '@/lib/dayjs'

import { getSelfActivityRecords } from '../api'
import { ACTIVITY_CLAIM_STATUS, ACTIVITY_QUERY_KEYS } from '../constants'
import type { ActivityDrawRecord } from '../types'
import { PrizeImage } from './prize-image'

const PAGE_SIZE = 10

function renderClaimStatusBadge(
  record: ActivityDrawRecord,
  t: (key: string) => string
) {
  if (record.claim_status === ACTIVITY_CLAIM_STATUS.CLAIMED) {
    return (
      <Badge
        variant='secondary'
        className='bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
      >
        {t('Claimed')}
      </Badge>
    )
  }
  if (record.claim_status === ACTIVITY_CLAIM_STATUS.AUTO_ISSUED) {
    return (
      <Badge
        variant='secondary'
        className='bg-sky-500/15 text-sky-700 dark:text-sky-300'
      >
        {t('Auto Issued')}
      </Badge>
    )
  }
  if (record.claim_status === ACTIVITY_CLAIM_STATUS.PENDING) {
    return (
      <Badge
        variant='secondary'
        className='bg-amber-500/15 text-amber-700 dark:text-amber-300'
      >
        {t('Pending Claim')}
      </Badge>
    )
  }
  return <Badge variant='outline'>{t('Thanks')}</Badge>
}

export function MyRecordsCard() {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const [onlyWinners, setOnlyWinners] = useState(true)

  const query = useQuery({
    queryKey: [...ACTIVITY_QUERY_KEYS.selfRecords, { page, onlyWinners }],
    queryFn: () =>
      getSelfActivityRecords({
        p: page,
        page_size: PAGE_SIZE,
        only_winners: onlyWinners,
      }),
    placeholderData: keepPreviousData,
  })

  const items = query.data?.items ?? []
  const total = query.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  return (
    <Card>
      <CardHeader className='flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between'>
        <div>
          <CardTitle>{t('My Winning Records')}</CardTitle>
          <CardDescription>
            {t(
              'Copy your redeem code and contact an administrator to claim physical or manual gifts.'
            )}
          </CardDescription>
        </div>
        <div className='flex items-center gap-2'>
          <Switch
            id='activity-only-winners'
            checked={onlyWinners}
            onCheckedChange={(checked) => {
              setOnlyWinners(checked)
              setPage(1)
            }}
          />
          <Label htmlFor='activity-only-winners' className='text-sm'>
            {t('Winners only')}
          </Label>
        </div>
      </CardHeader>
      <CardContent>
        {query.isLoading && (
          <div className='space-y-3'>
            <Skeleton className='h-12 w-full' />
            <Skeleton className='h-12 w-full' />
          </div>
        )}
        {!query.isLoading && items.length === 0 && (
          <div className='text-muted-foreground rounded-lg border border-dashed py-10 text-center text-sm'>
            {onlyWinners
              ? t('No winning records yet. Try spinning the wheel!')
              : t('No draw history yet.')}
          </div>
        )}
        {!query.isLoading && items.length > 0 && (
          <div className='space-y-4'>
            <div className='overflow-x-auto'>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('Prize')}</TableHead>
                    <TableHead>{t('Redeem Code')}</TableHead>
                    <TableHead>{t('Status')}</TableHead>
                    <TableHead>{t('Time')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((record) => (
                    <TableRow key={record.id}>
                      <TableCell>
                        <div className='flex items-center gap-3'>
                          <PrizeImage
                            imageId={record.prize_image_id}
                            name={record.prize_name}
                            type={record.prize_type}
                            className='size-9 rounded-md'
                            iconClassName='size-4'
                          />
                          <div className='min-w-0'>
                            <p className='truncate font-medium'>
                              {record.prize_name}
                            </p>
                            {record.prize_type === 'quota' &&
                              record.prize_quota > 0 && (
                                <p className='text-muted-foreground text-xs'>
                                  {formatQuotaWithCurrency(record.prize_quota)}
                                </p>
                              )}
                            {record.claim_remark &&
                              record.claim_status ===
                                ACTIVITY_CLAIM_STATUS.CLAIMED && (
                                <p className='text-muted-foreground truncate text-xs'>
                                  {record.claim_remark}
                                </p>
                              )}
                          </div>
                        </div>
                      </TableCell>
                      <TableCell>
                        {record.redeem_code ? (
                          <div className='flex items-center gap-1.5'>
                            <code className='bg-muted rounded px-2 py-0.5 font-mono text-xs font-semibold'>
                              {record.redeem_code}
                            </code>
                            <CopyButton value={record.redeem_code} />
                          </div>
                        ) : (
                          <span className='text-muted-foreground text-xs'>
                            -
                          </span>
                        )}
                      </TableCell>
                      <TableCell>{renderClaimStatusBadge(record, t)}</TableCell>
                      <TableCell className='text-muted-foreground text-xs whitespace-nowrap'>
                        {dayjs
                          .unix(record.created_time)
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
                    onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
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
  )
}
