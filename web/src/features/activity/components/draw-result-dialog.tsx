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
import { CheckCircle2, Gift, Sparkles } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { cn } from '@/lib/utils'
import {
  CONSOLE_DIALOG_CONTENT_CLASS,
  CONSOLE_DIALOG_FOOTER_CLASS,
  CONSOLE_DIALOG_PRIMARY_BUTTON_CLASS,
} from '@/skins/next/console/home/lib/surface'

import type { ActivityDrawResult } from '../types'
import { PrizeImage } from './prize-image'

type DrawResultDialogProps = {
  open: boolean
  result: ActivityDrawResult | null
  onOpenChange: (open: boolean) => void
}

export function DrawResultDialog(props: DrawResultDialogProps) {
  const { t } = useTranslation()
  const record = props.result?.record
  const prize = props.result?.prize

  if (!record || !prize) {
    return null
  }

  const isFallback = Boolean(record.is_fallback)
  const isPlainThanks = record.prize_type === 'thanks' && !isFallback
  const isManual = record.prize_type === 'manual'
  const isQuotaCredited =
    (record.prize_type === 'quota' || isFallback) && record.prize_quota > 0

  let dialogTitle = t('Congratulations! You won a prize')
  let dialogDescription = t('Your winning record has been saved below.')
  if (isPlainThanks) {
    dialogTitle = t('Thank you for participating')
    dialogDescription = t('Better luck on your next spin!')
  } else if (isFallback) {
    dialogTitle = t('Guaranteed Prize Awarded!')
    dialogDescription = t(
      'You received a guaranteed consolation reward automatically.'
    )
  }

  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent
        className={cn(CONSOLE_DIALOG_CONTENT_CLASS, 'sm:max-w-[440px]')}
      >
        <div className='space-y-5 px-6 pt-7 pb-6'>
          <DialogHeader className='items-center text-center'>
            <div
              className={cn(
                'mb-2 flex size-14 items-center justify-center rounded-2xl border',
                isPlainThanks
                  ? 'border-slate-200/80 bg-slate-100/80 text-slate-500 dark:border-white/[0.08] dark:bg-white/[0.06] dark:text-slate-300'
                  : 'border-teal-400/35 bg-teal-500/12 text-teal-600 dark:border-teal-400/30 dark:bg-teal-400/15 dark:text-teal-300'
              )}
            >
              {isPlainThanks ? (
                <Sparkles aria-hidden='true' className='size-7' />
              ) : (
                <Gift aria-hidden='true' className='size-7' />
              )}
            </div>
            <DialogTitle className='text-lg font-semibold tracking-tight'>
              {dialogTitle}
            </DialogTitle>
            <DialogDescription className='text-sm'>
              {dialogDescription}
            </DialogDescription>
          </DialogHeader>

          <div className='flex flex-col items-center gap-4'>
            <PrizeImage
              imageId={record.prize_image_id}
              name={record.prize_name}
              type={record.prize_type}
              isFallback={isFallback}
              className='size-20 rounded-2xl shadow-sm'
              iconClassName='size-9'
            />
            <div className='text-center'>
              <div className='flex flex-wrap items-center justify-center gap-2'>
                <p className='text-foreground text-lg font-semibold tracking-tight'>
                  {record.prize_name || t('Guaranteed Prize')}
                </p>
                {isFallback && (
                  <span className='inline-flex items-center rounded-full bg-teal-500/12 px-2 py-0.5 text-[11px] font-medium text-teal-700 dark:bg-teal-400/15 dark:text-teal-300'>
                    {t('Guaranteed')}
                  </span>
                )}
              </div>
              {prize.description && (
                <p className='text-muted-foreground mt-1 text-sm'>
                  {prize.description}
                </p>
              )}
            </div>

            {isQuotaCredited && (
              <div className='flex w-full items-center justify-center gap-2 rounded-[12px] border border-emerald-500/30 bg-emerald-500/10 px-4 py-3 text-sm font-medium text-emerald-700 dark:border-emerald-400/25 dark:bg-emerald-400/12 dark:text-emerald-300'>
                <CheckCircle2 aria-hidden='true' className='size-4 shrink-0' />
                <span>
                  {t('Automatically credited to your account: {{amount}}', {
                    amount: formatQuotaWithCurrency(record.prize_quota),
                  })}
                </span>
              </div>
            )}

            {isManual && record.redeem_code && (
              <div className='w-full space-y-2.5 rounded-[14px] border border-teal-500/25 bg-slate-50/85 p-4 text-center dark:border-teal-400/25 dark:bg-[#0c1320]/80'>
                <p className='text-muted-foreground text-[11px] font-medium tracking-wider uppercase'>
                  {t('Prize Redeem Code')}
                </p>
                <div className='flex items-center justify-center gap-2'>
                  <code className='text-foreground rounded-[8px] border border-slate-200/80 bg-white px-3.5 py-1.5 font-mono text-base font-bold tracking-wider dark:border-white/[0.1] dark:bg-[#141d2e]'>
                    {record.redeem_code}
                  </code>
                  <CopyButton
                    value={record.redeem_code}
                    variant='outline'
                    className='rounded-[8px]'
                  />
                </div>
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'Please send this redeem code to an administrator to claim your gift.'
                  )}
                </p>
              </div>
            )}
          </div>
        </div>

        <DialogFooter
          className={cn(CONSOLE_DIALOG_FOOTER_CLASS, 'sm:justify-center')}
        >
          <button
            type='button'
            className={cn(
              CONSOLE_DIALOG_PRIMARY_BUTTON_CLASS,
              'w-full sm:w-auto sm:min-w-[140px]'
            )}
            onClick={() => props.onOpenChange(false)}
          >
            {t('Got it')}
          </button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
