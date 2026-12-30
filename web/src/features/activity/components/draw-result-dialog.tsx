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
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { formatQuotaWithCurrency } from '@/lib/currency'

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

  const isThanks = record.prize_type === 'thanks'
  const isManual = record.prize_type === 'manual'
  const isQuota = record.prize_type === 'quota'

  let dialogTitle = t('Congratulations! You won a prize')
  if (isThanks) {
    dialogTitle = t('Thank you for participating')
  }

  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader className='items-center text-center'>
          <div className='mb-2 flex size-14 items-center justify-center rounded-full bg-amber-500/15 text-amber-600 dark:text-amber-400'>
            {isThanks ? (
              <Sparkles aria-hidden='true' className='size-7' />
            ) : (
              <Gift aria-hidden='true' className='size-7' />
            )}
          </div>
          <DialogTitle>{dialogTitle}</DialogTitle>
          <DialogDescription>
            {isThanks
              ? t('Better luck on your next spin!')
              : t('Your winning record has been saved below.')}
          </DialogDescription>
        </DialogHeader>

        <div className='flex flex-col items-center gap-4 py-2'>
          <PrizeImage
            imageId={record.prize_image_id}
            name={record.prize_name}
            type={record.prize_type}
            className='size-20 rounded-xl'
            iconClassName='size-9'
          />
          <div className='text-center'>
            <p className='text-foreground text-lg font-semibold'>
              {record.prize_name}
            </p>
            {prize.description && (
              <p className='text-muted-foreground mt-1 text-sm'>
                {prize.description}
              </p>
            )}
          </div>

          {isQuota && (
            <div className='flex w-full items-center justify-center gap-2 rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-4 py-3 text-sm font-medium text-emerald-700 dark:text-emerald-300'>
              <CheckCircle2 aria-hidden='true' className='size-4 shrink-0' />
              <span>
                {t('Automatically credited to your account: {{amount}}', {
                  amount: formatQuotaWithCurrency(record.prize_quota),
                })}
              </span>
            </div>
          )}

          {isManual && record.redeem_code && (
            <div className='w-full space-y-2 rounded-xl border border-amber-500/30 bg-amber-500/10 p-4 text-center'>
              <p className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
                {t('Prize Redeem Code')}
              </p>
              <div className='flex items-center justify-center gap-2'>
                <code className='text-foreground bg-background/80 rounded-md px-3 py-1.5 font-mono text-base font-bold tracking-wider'>
                  {record.redeem_code}
                </code>
                <CopyButton value={record.redeem_code} />
              </div>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Please send this redeem code to an administrator to claim your gift.'
                )}
              </p>
            </div>
          )}
        </div>

        <DialogFooter className='sm:justify-center'>
          <Button
            type='button'
            className='w-full sm:w-auto'
            onClick={() => props.onOpenChange(false)}
          >
            {t('Got it')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
