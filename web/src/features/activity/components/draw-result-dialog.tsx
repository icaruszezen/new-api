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
import type { CSSProperties } from 'react'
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
  ACTIVITY_CRIMSON_BUTTON_CLASS,
  ACTIVITY_DIALOG_CONTENT_CLASS,
  ACTIVITY_DIALOG_FOOTER_CLASS,
} from '../lib/surface'
import type { ActivityDrawResult } from '../types'
import { PrizeImage } from './prize-image'

type DrawResultDialogProps = {
  open: boolean
  result: ActivityDrawResult | null
  onOpenChange: (open: boolean) => void
}

type ConfettiPiece = {
  id: number
  left: string
  delay: string
  dx: string
  rot: string
  color: string
  shape: 'ribbon' | 'dot'
}

const CONFETTI_PIECES: readonly ConfettiPiece[] = [
  {
    id: 1,
    left: '7%',
    delay: '0.02s',
    dx: '-10px',
    rot: '-210deg',
    color: '#FDE047',
    shape: 'ribbon',
  },
  {
    id: 2,
    left: '15%',
    delay: '0.16s',
    dx: '8px',
    rot: '185deg',
    color: '#FFF7D6',
    shape: 'dot',
  },
  {
    id: 3,
    left: '23%',
    delay: '0.08s',
    dx: '-8px',
    rot: '260deg',
    color: '#FB7185',
    shape: 'ribbon',
  },
  {
    id: 4,
    left: '31%',
    delay: '0.24s',
    dx: '-6px',
    rot: '-180deg',
    color: '#F59E0B',
    shape: 'dot',
  },
  {
    id: 5,
    left: '69%',
    delay: '0.05s',
    dx: '6px',
    rot: '220deg',
    color: '#FEF08A',
    shape: 'dot',
  },
  {
    id: 6,
    left: '77%',
    delay: '0.2s',
    dx: '10px',
    rot: '-240deg',
    color: '#FDA4AF',
    shape: 'ribbon',
  },
  {
    id: 7,
    left: '84%',
    delay: '0.1s',
    dx: '-8px',
    rot: '195deg',
    color: '#FBBF24',
    shape: 'dot',
  },
  {
    id: 8,
    left: '91%',
    delay: '0.28s',
    dx: '10px',
    rot: '-220deg',
    color: '#FFFBEB',
    shape: 'ribbon',
  },
]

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
        overlayClassName='bg-[#2A050A]/45 backdrop-blur-sm dark:bg-black/65'
        className={cn(
          ACTIVITY_DIALOG_CONTENT_CLASS,
          !isPlainThanks &&
            '[&>[data-slot=dialog-close]]:top-3 [&>[data-slot=dialog-close]]:right-3 [&>[data-slot=dialog-close]]:rounded-full [&>[data-slot=dialog-close]]:text-amber-100/90 [&>[data-slot=dialog-close]]:hover:bg-white/15 [&>[data-slot=dialog-close]]:hover:text-white'
        )}
      >
        {/* Festive celebratory header banner */}
        <div
          data-slot={
            isPlainThanks
              ? 'draw-result-header-calm'
              : 'draw-result-header-festive'
          }
          className={cn(
            'relative overflow-hidden px-6 pt-7 pb-6',
            isPlainThanks
              ? 'border-b border-red-200/45 bg-gradient-to-b from-[#FFF5F0] to-[#FFFDFB] dark:border-amber-200/10 dark:from-[#261116] dark:to-[#1E0C11]'
              : 'bg-gradient-to-br from-[#D92332] via-[#B91C2B] to-[#830D1B] text-amber-50'
          )}
        >
          {!isPlainThanks && (
            <>
              <div
                aria-hidden='true'
                className='pointer-events-none absolute -top-10 left-1/2 h-36 w-72 -translate-x-1/2 rounded-full bg-[radial-gradient(ellipse_at_center,rgba(253,230,138,0.34)_0%,transparent_70%)] blur-xl'
              />
              {/* Lightweight CSS celebration confetti */}
              <div
                aria-hidden='true'
                data-slot='draw-result-confetti'
                className='pointer-events-none absolute inset-0 overflow-hidden'
              >
                {CONFETTI_PIECES.map((piece) => {
                  const confettiStyle = {
                    left: piece.left,
                    top: '8px',
                    animationDelay: piece.delay,
                    backgroundColor: piece.color,
                    '--confetti-dx': piece.dx,
                    '--confetti-rot': piece.rot,
                  } as CSSProperties

                  return (
                    <span
                      key={piece.id}
                      style={confettiStyle}
                      className={cn(
                        'activity-confetti-piece absolute block',
                        piece.shape === 'ribbon'
                          ? 'h-3 w-1.5 rounded-[2px]'
                          : 'size-2 rounded-full'
                      )}
                    />
                  )
                })}
              </div>
            </>
          )}

          <DialogHeader className='relative z-10 items-center text-center'>
            <div
              className={cn(
                'mb-2.5 flex size-14 items-center justify-center rounded-full border-2 shadow-md',
                isPlainThanks
                  ? 'border-red-200/70 bg-white text-rose-400 dark:border-amber-200/15 dark:bg-[#17090D] dark:text-rose-300/80'
                  : 'border-[#FCE29A] bg-gradient-to-b from-[#FFF3C4] via-[#F7CA59] to-[#D99422] text-[#7A1018] shadow-[0_8px_22px_-4px_rgba(74,6,14,0.55)]'
              )}
            >
              {isPlainThanks ? (
                <Sparkles aria-hidden='true' className='size-6' />
              ) : (
                <Gift aria-hidden='true' className='size-7' />
              )}
            </div>
            <DialogTitle
              className={cn(
                'text-lg font-bold tracking-tight',
                isPlainThanks
                  ? 'text-foreground'
                  : 'text-[#FFFDF5] drop-shadow-[0_1px_4px_rgba(74,6,14,0.35)]'
              )}
            >
              {dialogTitle}
            </DialogTitle>
            <DialogDescription
              className={cn(
                'text-sm',
                isPlainThanks ? 'text-muted-foreground' : 'text-amber-100/90'
              )}
            >
              {dialogDescription}
            </DialogDescription>
          </DialogHeader>
        </div>

        <div className='flex flex-col items-center gap-4 px-6 py-6'>
          <div
            className={cn(
              'rounded-[18px] p-1',
              isPlainThanks
                ? 'bg-red-100/60 dark:bg-white/[0.06]'
                : 'bg-gradient-to-br from-[#FEF08A] via-[#F59E0B] to-[#C81E2B] shadow-[0_10px_26px_-10px_rgba(185,28,28,0.45)]'
            )}
          >
            <PrizeImage
              imageId={record.prize_image_id}
              name={record.prize_name}
              type={record.prize_type}
              isFallback={isFallback}
              className='size-20 rounded-[14px] border-0'
              iconClassName='size-9'
            />
          </div>

          <div className='text-center'>
            <div className='flex flex-wrap items-center justify-center gap-2'>
              <p className='text-foreground text-lg font-bold tracking-tight'>
                {record.prize_name || t('Guaranteed Prize')}
              </p>
              {isFallback && (
                <span className='inline-flex items-center rounded-full border border-amber-400/45 bg-amber-500/12 px-2.5 py-0.5 text-[11px] font-semibold text-amber-800 dark:border-amber-300/25 dark:bg-amber-400/15 dark:text-amber-200'>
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
            <div className='flex w-full items-center justify-center gap-2 rounded-[14px] border border-amber-400/45 bg-gradient-to-r from-amber-50 via-[#FFF8EB] to-red-50/70 px-4 py-3 text-sm font-semibold text-[#9A3412] dark:border-amber-300/25 dark:from-amber-500/12 dark:via-amber-500/8 dark:to-red-500/12 dark:text-amber-200'>
              <CheckCircle2
                aria-hidden='true'
                className='size-4 shrink-0 text-[#C81E2B] dark:text-amber-300'
              />
              <span>
                {t('Automatically credited to your account: {{amount}}', {
                  amount: formatQuotaWithCurrency(record.prize_quota),
                })}
              </span>
            </div>
          )}

          {isManual && record.redeem_code && (
            <div className='w-full space-y-2.5 rounded-[16px] border border-dashed border-amber-400/80 bg-gradient-to-b from-[#FFF9EC] to-[#FFF2EC] p-4 text-center shadow-inner dark:border-amber-300/35 dark:from-[#291015] dark:to-[#1B090D]'>
              <p className='text-[11px] font-semibold tracking-wider text-[#9A3412] uppercase dark:text-amber-300/90'>
                {t('Prize Redeem Code')}
              </p>
              <div className='flex items-center justify-center gap-2'>
                <code className='rounded-[9px] border border-amber-300/75 bg-white px-4 py-1.5 font-mono text-base font-bold tracking-wider text-[#881337] shadow-xs dark:border-amber-300/25 dark:bg-[#13060A] dark:text-amber-100'>
                  {record.redeem_code}
                </code>
                <CopyButton
                  value={record.redeem_code}
                  variant='outline'
                  className='rounded-[9px] border-amber-300/70 bg-white/90 text-[#9A3412] hover:bg-amber-50 dark:border-amber-300/25 dark:bg-[#1A090E] dark:text-amber-200'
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

        <DialogFooter
          className={cn(ACTIVITY_DIALOG_FOOTER_CLASS, 'sm:justify-center')}
        >
          <button
            type='button'
            className={cn(
              ACTIVITY_CRIMSON_BUTTON_CLASS,
              'w-full sm:w-auto sm:min-w-[164px]'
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
