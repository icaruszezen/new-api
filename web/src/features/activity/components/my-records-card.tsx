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
import {
  CONSOLE_GLASS_CARD_CLASS,
  CONSOLE_SECONDARY_BUTTON_CLASS,
} from '@/skins/next/console/home/lib/surface'

import { getSelfActivityRecords } from '../api'
import { ACTIVITY_CLAIM_STATUS, ACTIVITY_QUERY_KEYS } from '../constants'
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
      <span className='inline-flex items-center gap-1.5 rounded-full bg-teal-500/12 px-2.5 py-0.5 text-[11.5px] font-medium text-teal-700 dark:bg-teal-400/15 dark:text-teal-300'>
        <span
          aria-hidden='true'
          className='size-1.5 rounded-full bg-teal-500 dark:bg-teal-400'
        />
        {t('Auto Issued')}
      </span>
    )
  }
  if (props.record.claim_status === ACTIVITY_CLAIM_STATUS.PENDING) {
    return (
      <span className='inline-flex items-center gap-1.5 rounded-full bg-amber-500/12 px-2.5 py-0.5 text-[11.5px] font-medium text-amber-700 dark:bg-amber-400/15 dark:text-amber-300'>
        <span
          aria-hidden='true'
          className='size-1.5 rounded-full bg-amber-500 dark:bg-amber-400'
        />
        {t('Pending Claim')}
      </span>
    )
  }
  return (
    <span className='inline-flex items-center rounded-full bg-slate-100/90 px-2.5 py-0.5 text-[11.5px] font-medium text-slate-600 dark:bg-white/[0.06] dark:text-slate-300'>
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
      className={cn(CONSOLE_GLASS_CARD_CLASS, 'overflow-hidden')}
    >
      <div className='flex flex-wrap items-start justify-between gap-3 px-5 py-5 sm:px-6'>
        <div className='min-w-0'>
          <h2 className='text-foreground text-base font-semibold tracking-tight'>
            {t('My Winning Records')}
          </h2>
          <p className='text-muted-foreground mt-1 text-xs sm:text-sm'>
            {t(
              'Copy your redeem code and contact an administrator to claim physical or manual gifts.'
            )}
          </p>
        </div>
        <div
          role='group'
          aria-label={t('My Winning Records')}
          className='flex shrink-0 gap-1 rounded-[10px] border border-slate-200/70 bg-slate-100/75 p-1 dark:border-white/[0.06] dark:bg-[#0c1320]/70'
        >
          <button
            type='button'
            aria-pressed={onlyWinners}
            onClick={() => {
              setOnlyWinners(true)
              setPage(1)
            }}
            className={cn(
              'cursor-pointer rounded-[7px] px-2.5 py-1 text-xs font-medium transition-colors',
              onlyWinners
                ? 'bg-white text-slate-900 shadow-xs dark:bg-[#1a2436] dark:text-white'
                : 'text-slate-500 hover:text-slate-900 dark:text-slate-400 dark:hover:text-slate-100'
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
              'cursor-pointer rounded-[7px] px-2.5 py-1 text-xs font-medium transition-colors',
              !onlyWinners
                ? 'bg-white text-slate-900 shadow-xs dark:bg-[#1a2436] dark:text-white'
                : 'text-slate-500 hover:text-slate-900 dark:text-slate-400 dark:hover:text-slate-100'
            )}
          >
            {t('All')}
          </button>
        </div>
      </div>

      <div className='border-t border-slate-200/70 dark:border-white/[0.07]'>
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
                  <tr className='text-muted-foreground border-b border-slate-200/60 bg-slate-50/55 text-xs dark:border-white/[0.06] dark:bg-white/[0.02]'>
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
                <tbody className='divide-y divide-slate-200/60 dark:divide-white/[0.06]'>
                  {items.map((record) => (
                    <tr
                      key={record.id}
                      className='transition-colors hover:bg-slate-50/60 dark:hover:bg-white/[0.025]'
                    >
                      <td className='px-5 py-3.5 sm:px-6'>
                        <div className='flex items-center gap-3'>
                          <PrizeImage
                            imageId={record.prize_image_id}
                            name={record.prize_name}
                            type={record.prize_type}
                            isFallback={Boolean(record.is_fallback)}
                            className='size-9 rounded-[8px]'
                            iconClassName='size-4'
                          />
                          <div className='min-w-0'>
                            <div className='flex flex-wrap items-center gap-1.5'>
                              <p className='text-foreground truncate font-medium'>
                                {record.prize_name || t('Guaranteed Prize')}
                              </p>
                              {record.is_fallback && (
                                <span className='inline-flex items-center rounded-full bg-teal-500/12 px-2 py-0.5 text-[10.5px] font-medium text-teal-700 dark:bg-teal-400/15 dark:text-teal-300'>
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
                            <code className='rounded-[6px] border border-slate-200/80 bg-slate-50/90 px-2 py-0.5 font-mono text-xs font-semibold text-slate-800 dark:border-white/[0.08] dark:bg-[#0c1320]/80 dark:text-slate-200'>
                              {record.redeem_code}
                            </code>
                            <CopyButton
                              value={record.redeem_code}
                              className='size-7 rounded-[6px]'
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
              <div className='flex items-center justify-between border-t border-slate-200/70 px-5 py-3 sm:px-6 dark:border-white/[0.07]'>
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
                    className={cn(
                      CONSOLE_SECONDARY_BUTTON_CLASS,
                      'h-8 px-3 text-xs'
                    )}
                  >
                    {t('Previous')}
                  </button>
                  <button
                    type='button'
                    disabled={page >= totalPages}
                    onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                    className={cn(
                      CONSOLE_SECONDARY_BUTTON_CLASS,
                      'h-8 px-3 text-xs'
                    )}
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
