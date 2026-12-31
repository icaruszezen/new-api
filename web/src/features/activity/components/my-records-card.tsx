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
import { Skeleton } from '@/components/ui/skeleton'
import { formatQuotaWithCurrency } from '@/lib/currency'
import dayjs from '@/lib/dayjs'
import { cn } from '@/lib/utils'

import { getSelfActivityRecords } from '../api'
import { ACTIVITY_CLAIM_STATUS, ACTIVITY_QUERY_KEYS } from '../constants'
import {
  ACTIVITY_OUTLINE_BUTTON_CLASS,
  ACTIVITY_WARM_CARD_CLASS,
} from '../lib/surface'
import type { ActivityDrawRecord } from '../types'
import { PrizeImage } from './prize-image'

const PAGE_SIZE = 10

function RecordStatusPill(props: { record: ActivityDrawRecord }) {
  const { t } = useTranslation()
  if (props.record.claim_status === ACTIVITY_CLAIM_STATUS.CLAIMED) {
    return (
      <span className='inline-flex items-center gap-1.5 rounded-full bg-emerald-500/12 px-2.5 py-0.5 text-[11.5px] font-medium text-emerald-700 dark:bg-emerald-400/15 dark:text-emerald-300'>
        <span
          aria-hidden='true'
          className='size-1.5 rounded-full bg-emerald-500 dark:bg-emerald-400'
        />
        {t('Claimed')}
      </span>
    )
  }
  if (props.record.claim_status === ACTIVITY_CLAIM_STATUS.AUTO_ISSUED) {
    return (
      <span className='inline-flex items-center gap-1.5 rounded-full border border-red-300/45 bg-red-500/10 px-2.5 py-0.5 text-[11.5px] font-medium text-[#B91C1C] dark:border-red-400/25 dark:bg-red-500/18 dark:text-rose-200'>
        <span
          aria-hidden='true'
          className='size-1.5 rounded-full bg-[#DC2626] dark:bg-rose-400'
        />
        {t('Auto Issued')}
      </span>
    )
  }
  if (props.record.claim_status === ACTIVITY_CLAIM_STATUS.PENDING) {
    return (
      <span className='inline-flex items-center gap-1.5 rounded-full border border-amber-400/40 bg-amber-500/12 px-2.5 py-0.5 text-[11.5px] font-medium text-amber-800 dark:border-amber-300/25 dark:bg-amber-400/15 dark:text-amber-200'>
        <span
          aria-hidden='true'
          className='size-1.5 rounded-full bg-amber-500 dark:bg-amber-400'
        />
        {t('Pending Claim')}
      </span>
    )
  }
  return (
    <span className='inline-flex items-center rounded-full bg-rose-100/70 px-2.5 py-0.5 text-[11.5px] font-medium text-rose-900/70 dark:bg-white/[0.06] dark:text-rose-200/75'>
      {t('Thanks')}
    </span>
  )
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
    <section
      data-slot='next-activity-records'
      className={cn(ACTIVITY_WARM_CARD_CLASS, 'overflow-hidden')}
    >
      <div className='flex flex-wrap items-start justify-between gap-3 px-5 py-5 sm:px-6'>
        <div className='min-w-0'>
          <div className='flex items-center gap-2'>
            <span
              aria-hidden='true'
              className='h-4 w-1 rounded-full bg-gradient-to-b from-[#DC2626] to-[#F59E0B]'
            />
            <h2 className='text-foreground text-base font-semibold tracking-tight'>
              {t('My Winning Records')}
            </h2>
          </div>
          <p className='text-muted-foreground mt-1 text-xs sm:text-sm'>
            {t(
              'Copy your redeem code and contact an administrator to claim physical or manual gifts.'
            )}
          </p>
        </div>
        <div
          role='group'
          aria-label={t('My Winning Records')}
          className='flex shrink-0 gap-1 rounded-full border border-red-200/65 bg-[#FFF4EE] p-1 dark:border-amber-200/12 dark:bg-[#14070B]'
        >
          <button
            type='button'
            aria-pressed={onlyWinners}
            onClick={() => {
              setOnlyWinners(true)
              setPage(1)
            }}
            className={cn(
              'cursor-pointer rounded-full px-3 py-1 text-xs font-semibold transition-colors',
              onlyWinners
                ? 'bg-gradient-to-b from-[#DC2626] to-[#B91C1C] text-amber-50 shadow-xs'
                : 'text-rose-900/65 hover:text-[#991B1B] dark:text-amber-100/65 dark:hover:text-amber-100'
            )}
          >
            {t('Winners only')}
          </button>
          <button
            type='button'
            aria-pressed={!onlyWinners}
            onClick={() => {
              setOnlyWinners(false)
              setPage(1)
            }}
            className={cn(
              'cursor-pointer rounded-full px-3 py-1 text-xs font-semibold transition-colors',
              !onlyWinners
                ? 'bg-gradient-to-b from-[#DC2626] to-[#B91C1C] text-amber-50 shadow-xs'
                : 'text-rose-900/65 hover:text-[#991B1B] dark:text-amber-100/65 dark:hover:text-amber-100'
            )}
          >
            {t('All')}
          </button>
        </div>
      </div>

      <div className='border-t border-red-200/50 dark:border-amber-200/10'>
        {query.isLoading && (
          <div className='space-y-3 p-5 sm:p-6'>
            <Skeleton className='h-12 w-full rounded-[10px]' />
            <Skeleton className='h-12 w-full rounded-[10px]' />
          </div>
        )}
        {!query.isLoading && items.length === 0 && (
          <div className='text-muted-foreground px-5 py-12 text-center text-sm'>
            {onlyWinners
              ? t('No winning records yet. Try spinning the wheel!')
              : t('No draw history yet.')}
          </div>
        )}
        {!query.isLoading && items.length > 0 && (
          <>
            <div className='overflow-x-auto'>
              <table className='w-full min-w-[34rem] text-left text-sm'>
                <thead>
                  <tr className='text-muted-foreground border-b border-red-200/45 bg-[#FFF7F3]/85 text-xs dark:border-amber-200/8 dark:bg-white/[0.025]'>
                    <th className='px-5 py-2.5 font-medium sm:px-6'>
                      {t('Prize')}
                    </th>
                    <th className='px-4 py-2.5 font-medium'>
                      {t('Redeem Code')}
                    </th>
                    <th className='px-4 py-2.5 font-medium'>{t('Status')}</th>
                    <th className='px-5 py-2.5 text-right font-medium sm:px-6'>
                      {t('Time')}
                    </th>
                  </tr>
                </thead>
                <tbody className='divide-y divide-red-200/40 dark:divide-amber-200/8'>
                  {items.map((record) => (
                    <tr
                      key={record.id}
                      className='transition-colors hover:bg-[#FFF6F0]/75 dark:hover:bg-white/[0.03]'
                    >
                      <td className='px-5 py-3.5 sm:px-6'>
                        <div className='flex items-center gap-3'>
                          <PrizeImage
                            imageId={record.prize_image_id}
                            name={record.prize_name}
                            type={record.prize_type}
                            isFallback={Boolean(record.is_fallback)}
                            className='size-9 rounded-[9px]'
                            iconClassName='size-4'
                          />
                          <div className='min-w-0'>
                            <div className='flex flex-wrap items-center gap-1.5'>
                              <p className='text-foreground truncate font-medium'>
                                {record.prize_name || t('Guaranteed Prize')}
                              </p>
                              {record.is_fallback && (
                                <span className='inline-flex items-center rounded-full border border-amber-400/40 bg-amber-500/12 px-2 py-0.5 text-[10.5px] font-semibold text-amber-800 dark:border-amber-300/25 dark:bg-amber-400/15 dark:text-amber-200'>
                                  {t('Guaranteed')}
                                </span>
                              )}
                            </div>
                            {(record.prize_type === 'quota' ||
                              record.is_fallback) &&
                              record.prize_quota > 0 && (
                                <p className='text-muted-foreground font-mono text-xs tabular-nums'>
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
                      </td>
                      <td className='px-4 py-3.5'>
                        {record.redeem_code ? (
                          <div className='flex items-center gap-1.5'>
                            <code className='rounded-[7px] border border-amber-300/65 bg-amber-50/75 px-2.5 py-0.5 font-mono text-xs font-semibold whitespace-nowrap text-[#881337] dark:border-amber-300/25 dark:bg-[#14070B] dark:text-amber-100'>
                              {record.redeem_code}
                            </code>
                            <CopyButton
                              value={record.redeem_code}
                              className='size-7 rounded-[7px]'
                            />
                          </div>
                        ) : (
                          <span className='text-muted-foreground text-xs'>
                            -
                          </span>
                        )}
                      </td>
                      <td className='px-4 py-3.5'>
                        <RecordStatusPill record={record} />
                      </td>
                      <td className='text-muted-foreground px-5 py-3.5 text-right font-mono text-xs whitespace-nowrap tabular-nums sm:px-6'>
                        {dayjs
                          .unix(record.created_time)
                          .format('YYYY-MM-DD HH:mm')}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            {totalPages > 1 && (
              <div className='flex items-center justify-between border-t border-red-200/50 px-5 py-3 sm:px-6 dark:border-amber-200/10'>
                <span className='text-muted-foreground text-xs tabular-nums'>
                  {t('Page {{page}} of {{total}}', {
                    page,
                    total: totalPages,
                  })}
                </span>
                <div className='flex items-center gap-2'>
                  <button
                    type='button'
                    disabled={page <= 1}
                    onClick={() => setPage((p) => Math.max(1, p - 1))}
                    className={ACTIVITY_OUTLINE_BUTTON_CLASS}
                  >
                    {t('Previous')}
                  </button>
                  <button
                    type='button'
                    disabled={page >= totalPages}
                    onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                    className={ACTIVITY_OUTLINE_BUTTON_CLASS}
                  >
                    {t('Next')}
                  </button>
                </div>
              </div>
            )}
          </>
        )}
      </div>
    </section>
  )
}
