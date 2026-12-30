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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  ArrowRight,
  CalendarClock,
  Coins,
  Gift,
  Sparkles,
  Ticket,
  UserPlus,
  Wallet,
} from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Markdown } from '@/components/ui/markdown'
import { Progress } from '@/components/ui/progress'
import { Skeleton } from '@/components/ui/skeleton'
import { getSelf } from '@/lib/api'
import { formatQuotaWithCurrency } from '@/lib/currency'
import dayjs from '@/lib/dayjs'
import { cn } from '@/lib/utils'
import { UiSkinProvider } from '@/skins/context'
import {
  CONSOLE_DIALOG_PRIMARY_BUTTON_CLASS,
  CONSOLE_GLASS_CARD_CLASS,
  CONSOLE_SECONDARY_BUTTON_CLASS,
} from '@/skins/next/console/home/lib/surface'
import { PricingAtmosphere } from '@/skins/next/pricing/components/pricing-atmosphere'
import { NextPublicShell } from '@/skins/next/public-shell'
import { useAuthStore } from '@/stores/auth-store'

import {
  drawActivityWheel,
  extractActivityErrorMessage,
  getActivityOverview,
} from './api'
import { DrawResultDialog } from './components/draw-result-dialog'
import { LuckyWheel } from './components/lucky-wheel'
import { MyRecordsCard } from './components/my-records-card'
import { PrizeImage } from './components/prize-image'
import { ACTIVITY_QUERY_KEYS } from './constants'
import { computeSpinTargetAngle, formatCountdownParts } from './lib/wheel-math'
import type { ActivityDrawResult, ActivityPhase, ActivityPrize } from './types'

const SPIN_DURATION_MS = 4500

const RECESSED_TILE_CLASS =
  'rounded-[10px] border border-slate-200/70 bg-slate-50/75 dark:border-white/[0.06] dark:bg-[#0c1320]/70'

function PhaseStatusPill(props: { phase: ActivityPhase }) {
  const { t } = useTranslation()
  if (props.phase === 'active') {
    return (
      <span className='inline-flex items-center gap-1.5 rounded-full bg-emerald-500/12 px-2.5 py-0.5 text-xs font-medium text-emerald-700 dark:bg-emerald-400/15 dark:text-emerald-300'>
        <span
          aria-hidden='true'
          className='size-1.5 rounded-full bg-emerald-500 dark:bg-emerald-400'
        />
        {t('In Progress')}
      </span>
    )
  }
  if (props.phase === 'upcoming') {
    return (
      <span className='inline-flex items-center gap-1.5 rounded-full bg-amber-500/12 px-2.5 py-0.5 text-xs font-medium text-amber-700 dark:bg-amber-400/15 dark:text-amber-300'>
        <span
          aria-hidden='true'
          className='size-1.5 rounded-full bg-amber-500 dark:bg-amber-400'
        />
        {t('Upcoming')}
      </span>
    )
  }
  if (props.phase === 'ended') {
    return (
      <span className='inline-flex items-center rounded-full bg-slate-100/90 px-2.5 py-0.5 text-xs font-medium text-slate-600 dark:bg-white/[0.08] dark:text-slate-300'>
        {t('Ended')}
      </span>
    )
  }
  return (
    <span className='inline-flex items-center rounded-full bg-slate-100/90 px-2.5 py-0.5 text-xs font-medium text-slate-600 dark:bg-white/[0.08] dark:text-slate-300'>
      {t('Unavailable')}
    </span>
  )
}

function formatFallbackQuotaText(minQuota: number, maxQuota: number): string {
  if (maxQuota > minQuota) {
    return `${formatQuotaWithCurrency(minQuota)} ~ ${formatQuotaWithCurrency(maxQuota)}`
  }
  return formatQuotaWithCurrency(minQuota)
}

function PrizeTypePill(props: {
  prize: ActivityPrize
  fallbackQuotaText?: string
}) {
  const { t } = useTranslation()
  if (props.prize.type === 'manual') {
    return (
      <span className='inline-flex items-center rounded-full bg-amber-500/12 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:bg-amber-400/15 dark:text-amber-300'>
        {t('Gift Redeem Code')}
      </span>
    )
  }
  if (props.prize.type === 'quota') {
    return (
      <span className='inline-flex items-center rounded-full bg-teal-500/12 px-2 py-0.5 font-mono text-[11px] font-medium text-teal-700 tabular-nums dark:bg-teal-400/15 dark:text-teal-300'>
        {formatQuotaWithCurrency(props.prize.quota)}
      </span>
    )
  }
  if (props.fallbackQuotaText) {
    return (
      <div className='flex flex-wrap items-center gap-1.5'>
        <span className='inline-flex items-center rounded-full bg-teal-500/12 px-2 py-0.5 font-mono text-[11px] font-medium text-teal-700 tabular-nums dark:bg-teal-400/15 dark:text-teal-300'>
          {props.fallbackQuotaText}
        </span>
        <span className='inline-flex items-center rounded-full bg-emerald-500/12 px-2 py-0.5 text-[11px] font-medium text-emerald-700 dark:bg-emerald-400/15 dark:text-emerald-300'>
          {t('Guaranteed')}
        </span>
      </div>
    )
  }
  return (
    <span className='inline-flex items-center rounded-full bg-slate-100/90 px-2 py-0.5 text-[11px] font-medium text-slate-600 dark:bg-white/[0.06] dark:text-slate-300'>
      {t('Thanks')}
    </span>
  )
}

function PrizeStockValue(props: { prize: ActivityPrize }) {
  const { t } = useTranslation()
  if (props.prize.unlimited_stock) {
    return (
      <span className='text-foreground font-mono text-[13px] font-semibold'>
        {t('Unlimited Stock')}
      </span>
    )
  }
  if (props.prize.remaining_stock <= 0) {
    return (
      <span className='text-xs font-semibold text-red-600 dark:text-red-400'>
        {t('Out of Stock')}
      </span>
    )
  }
  return (
    <span className='text-foreground font-mono text-[13px] font-semibold tabular-nums'>
      {props.prize.remaining_stock} / {props.prize.total_stock}
    </span>
  )
}

function ActivityPageContent() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const overviewQuery = useQuery({
    queryKey: ACTIVITY_QUERY_KEYS.overview,
    queryFn: getActivityOverview,
  })

  const [rotation, setRotation] = useState(0)
  const [spinning, setSpinning] = useState(false)
  const [pendingResult, setPendingResult] = useState<ActivityDrawResult | null>(
    null
  )
  const [resultDialogOpen, setResultDialogOpen] = useState(false)
  const [nowSeconds, setNowSeconds] = useState(() =>
    Math.floor(Date.now() / 1000)
  )
  const serverOffsetMsRef = useRef(0)
  const spinTimerRef = useRef<number | null>(null)

  useEffect(() => {
    const serverTime = overviewQuery.data?.config.server_time
    if (serverTime) {
      serverOffsetMsRef.current = serverTime * 1000 - Date.now()
      setNowSeconds(serverTime)
    }
  }, [overviewQuery.data?.config.server_time])

  useEffect(() => {
    const syncClock = () => {
      setNowSeconds(Math.floor((Date.now() + serverOffsetMsRef.current) / 1000))
    }
    const id = window.setInterval(syncClock, 1000)
    const onVisibilityChange = () => {
      if (document.visibilityState === 'visible') {
        syncClock()
      }
    }
    document.addEventListener('visibilitychange', onVisibilityChange)
    return () => {
      window.clearInterval(id)
      document.removeEventListener('visibilitychange', onVisibilityChange)
    }
  }, [])

  useEffect(() => {
    return () => {
      if (spinTimerRef.current !== null) {
        window.clearTimeout(spinTimerRef.current)
      }
    }
  }, [])

  const finishDrawReveal = (result: ActivityDrawResult) => {
    setSpinning(false)
    setResultDialogOpen(true)
    void queryClient.invalidateQueries({
      queryKey: ACTIVITY_QUERY_KEYS.overview,
    })
    void queryClient.invalidateQueries({
      queryKey: ACTIVITY_QUERY_KEYS.selfRecords,
    })
    if (
      (result.record.prize_type === 'quota' || result.record.is_fallback) &&
      result.record.prize_quota > 0
    ) {
      void getSelf()
        .then((res) => {
          if (res?.success && res?.data) {
            useAuthStore.getState().auth.setUser(res.data)
          }
        })
        .catch(() => {
          // Best-effort header balance sync; server balance is already credited.
        })
    }
  }

  const drawMutation = useMutation({
    mutationFn: drawActivityWheel,
    onSuccess: (result) => {
      const prizes = overviewQuery.data?.prizes ?? []
      const targetIndex = prizes.findIndex((p) => p.id === result.prize.id)
      setPendingResult(result)

      if (spinTimerRef.current !== null) {
        window.clearTimeout(spinTimerRef.current)
      }

      // If the prize pool changed concurrently so the winning sector is absent
      // from the cached wheel, reveal the result immediately and sync the pool
      // instead of landing on an unrelated sector.
      if (targetIndex < 0) {
        finishDrawReveal(result)
        return
      }

      const jitter = (Math.random() - 0.5) * 0.4
      const nextAngle = computeSpinTargetAngle(
        rotation,
        targetIndex,
        Math.max(1, prizes.length),
        { extraTurns: 5, jitterRatio: jitter }
      )
      setSpinning(true)
      setRotation(nextAngle)

      spinTimerRef.current = window.setTimeout(() => {
        finishDrawReveal(result)
      }, SPIN_DURATION_MS)
    },
    onError: (err) => {
      toast.error(
        extractActivityErrorMessage(err, t('Failed to spin the wheel'))
      )
    },
  })

  if (overviewQuery.isLoading) {
    return (
      <div className='space-y-6 pt-12 pb-20 sm:pt-14'>
        <div className='mx-auto flex max-w-md flex-col items-center gap-3'>
          <Skeleton className='h-6 w-32 rounded-full' />
          <Skeleton className='h-10 w-64 rounded-xl' />
          <Skeleton className='h-4 w-48 rounded-lg' />
        </div>
        <div className='grid grid-cols-1 gap-3 sm:grid-cols-3'>
          <Skeleton className='h-24 rounded-[14px]' />
          <Skeleton className='h-24 rounded-[14px]' />
          <Skeleton className='h-24 rounded-[14px]' />
        </div>
        <div className='grid gap-5 lg:grid-cols-12'>
          <Skeleton className='h-[480px] rounded-[14px] lg:col-span-7' />
          <Skeleton className='h-[480px] rounded-[14px] lg:col-span-5' />
        </div>
      </div>
    )
  }

  if (overviewQuery.isError || !overviewQuery.data) {
    const errorMsg = extractActivityErrorMessage(
      overviewQuery.error,
      t('Activity is currently unavailable.')
    )
    return (
      <div className='pt-16 pb-24'>
        <div
          className={cn(
            CONSOLE_GLASS_CARD_CLASS,
            'mx-auto max-w-md px-6 py-10 text-center'
          )}
        >
          <h1 className='text-foreground text-lg font-semibold'>
            {t('Activity Unavailable')}
          </h1>
          <p className='text-muted-foreground mt-2 text-sm'>{errorMsg}</p>
          <div className='mt-5 flex justify-center'>
            <Link to='/' className={CONSOLE_SECONDARY_BUTTON_CLASS}>
              {t('Back to Home')}
            </Link>
          </div>
        </div>
      </div>
    )
  }

  const { config, prizes, draw_summary: summary } = overviewQuery.data

  const fallbackMinQuota = config.fallback_prize_min_quota ?? 0
  const fallbackMaxQuota = config.fallback_prize_max_quota ?? 0
  const fallbackEnabled =
    Boolean(config.fallback_prize_enabled) &&
    fallbackMinQuota > 0 &&
    fallbackMaxQuota >= fallbackMinQuota
  const fallbackDisplayName =
    config.fallback_prize_name?.trim() || t('Guaranteed Prize')
  const fallbackDescription = config.fallback_prize_description?.trim() || ''
  const fallbackQuotaText = fallbackEnabled
    ? formatFallbackQuotaText(fallbackMinQuota, fallbackMaxQuota)
    : ''

  let livePhase: ActivityPhase = config.phase
  if (config.visible) {
    if (config.start_time > 0 && nowSeconds < config.start_time) {
      livePhase = 'upcoming'
    } else if (config.end_time > 0 && nowSeconds > config.end_time) {
      livePhase = 'ended'
    } else {
      livePhase = 'active'
    }
  }

  const canSpin =
    livePhase === 'active' &&
    summary.total_available_draws > 0 &&
    prizes.length > 0 &&
    !drawMutation.isPending

  let spinDisabledLabel = t('Spin')
  if (livePhase === 'upcoming') {
    spinDisabledLabel = t('Not Started')
  } else if (livePhase === 'ended') {
    spinDisabledLabel = t('Ended')
  } else if (summary.total_available_draws <= 0) {
    spinDisabledLabel = t('No Chances')
  }

  let countdownText: string | null = null
  if (livePhase === 'upcoming' && config.start_time > nowSeconds) {
    const parts = formatCountdownParts(config.start_time - nowSeconds)
    countdownText = t(
      'Starts in {{days}}d {{hours}}h {{minutes}}m {{seconds}}s',
      parts
    )
  } else if (livePhase === 'active' && config.end_time > nowSeconds) {
    const parts = formatCountdownParts(config.end_time - nowSeconds)
    countdownText = t(
      'Ends in {{days}}d {{hours}}h {{minutes}}m {{seconds}}s',
      parts
    )
  }

  const topupEnabled =
    config.topup_threshold_quota > 0 && config.topup_reward_draws > 0
  const topupPending = summary.topup_pending_quota ?? 0
  const topupProgressPercent =
    topupEnabled && config.topup_threshold_quota > 0
      ? Math.min(
          100,
          Math.round((topupPending / config.topup_threshold_quota) * 100)
        )
      : 0

  const topupCapped =
    config.topup_max_draws > 0 &&
    summary.topup_draws_awarded >= config.topup_max_draws

  const dailyFreeEligible = summary.daily_free_eligible !== false
  const dailyFreeIneligibleReasons = summary.daily_free_ineligible_reasons ?? []
  const freeDrawRequirementLabels: string[] = []
  if (dailyFreeIneligibleReasons.includes('email_required')) {
    freeDrawRequirementLabels.push(t('Bind an email address'))
  }
  if (
    dailyFreeIneligibleReasons.includes('account_age') &&
    (config.free_draw_min_account_days ?? 0) > 0
  ) {
    freeDrawRequirementLabels.push(
      t('Account registered for at least {{days}} day(s)', {
        days: config.free_draw_min_account_days,
      })
    )
  }
  if (
    dailyFreeIneligibleReasons.includes('topup_required') &&
    (config.free_draw_min_topup_quota ?? 0) > 0
  ) {
    freeDrawRequirementLabels.push(
      t('Historical recharge at least {{amount}}', {
        amount: formatQuotaWithCurrency(config.free_draw_min_topup_quota ?? 0),
      })
    )
  }

  let inviteRuleDescription = t(
    'Earn {{count}} spin(s) for each new friend who registers with your invite link.',
    { count: config.invite_reward_draws }
  )
  if (config.invite_require_topup) {
    if ((config.invite_topup_min_quota ?? 0) > 0) {
      inviteRuleDescription = t(
        'Earn {{count}} spin(s) for each invited friend who registers and recharges at least {{amount}}.',
        {
          count: config.invite_reward_draws,
          amount: formatQuotaWithCurrency(config.invite_topup_min_quota ?? 0),
        }
      )
    } else {
      inviteRuleDescription = t(
        'Earn {{count}} spin(s) for each invited friend who registers and completes their first recharge.',
        { count: config.invite_reward_draws }
      )
    }
  }

  const topupRuleDescription = config.count_redemption_as_topup
    ? t(
        'Earn {{count}} spin(s) for every {{amount}} recharged via online payment or redemption codes.',
        {
          count: config.topup_reward_draws,
          amount: formatQuotaWithCurrency(config.topup_threshold_quota),
        }
      )
    : t(
        'Earn {{count}} spin(s) for every {{amount}} recharged via online payment.',
        {
          count: config.topup_reward_draws,
          amount: formatQuotaWithCurrency(config.topup_threshold_quota),
        }
      )

  return (
    <div
      data-slot='next-activity-page'
      className='space-y-6 pt-12 pb-20 sm:pt-14'
    >
      {/* Centered Next UI editorial header */}
      <header className='mx-auto text-center'>
        <div className='mb-3 flex flex-wrap items-center justify-center gap-2'>
          <PhaseStatusPill phase={livePhase} />
          <span className='inline-flex items-center rounded-full border border-slate-200/80 bg-white/75 px-2.5 py-0.5 text-xs font-medium text-slate-600 backdrop-blur-xs dark:border-white/[0.1] dark:bg-white/[0.05] dark:text-slate-300'>
            {t('Round {{round}}', { round: config.round_id })}
          </span>
          {countdownText && (
            <span className='inline-flex items-center gap-1.5 rounded-full border border-teal-500/20 bg-teal-500/8 px-2.5 py-0.5 font-mono text-xs font-medium text-teal-700 tabular-nums dark:border-teal-400/20 dark:bg-teal-400/12 dark:text-teal-300'>
              <CalendarClock aria-hidden='true' className='size-3.5' />
              {countdownText}
            </span>
          )}
        </div>
        <h1 className='text-foreground text-[clamp(2rem,4.5vw,2.75rem)] leading-tight font-bold tracking-tight'>
          {config.title || t('Lucky Wheel Activity')}
        </h1>
        {(config.start_time > 0 || config.end_time > 0) && (
          <p className='text-muted-foreground mt-2 font-mono text-xs tabular-nums sm:text-sm'>
            {t('Activity Period')}:{' '}
            {config.start_time > 0
              ? dayjs.unix(config.start_time).format('YYYY-MM-DD HH:mm')
              : t('Now')}{' '}
            ~{' '}
            {config.end_time > 0
              ? dayjs.unix(config.end_time).format('YYYY-MM-DD HH:mm')
              : t('Ongoing')}
          </p>
        )}
      </header>

      {/* Non-active phase notice */}
      {livePhase !== 'active' && (
        <div
          role='status'
          className={cn(
            CONSOLE_GLASS_CARD_CLASS,
            'border-amber-400/35 px-4 py-3 text-center text-sm text-amber-800 dark:border-amber-400/25 dark:text-amber-300'
          )}
        >
          {livePhase === 'upcoming'
            ? t(
                'This activity has not started yet. You can preview the prizes and rules below.'
              )
            : t(
                'This activity has ended. You can still view your winning records and redeem codes below.'
              )}
        </div>
      )}

      {/* Next UI 3-column KPI strip */}
      <section
        aria-label={t('My Draw Chances')}
        className='grid grid-cols-1 gap-3 sm:grid-cols-3 sm:gap-3.5'
      >
        <div className={cn(CONSOLE_GLASS_CARD_CLASS, 'px-4 py-3.5')}>
          <div className='flex items-center justify-between gap-2'>
            <div className='flex min-w-0 items-center gap-2'>
              <span
                aria-hidden='true'
                className='flex size-6 shrink-0 items-center justify-center rounded-[7px] bg-teal-500/12 text-teal-600 dark:bg-teal-400/15 dark:text-teal-400'
              >
                <Ticket className='size-3.5' strokeWidth={2.25} />
              </span>
              <span className='text-muted-foreground truncate text-xs font-medium'>
                {t('Available Spins')}
              </span>
            </div>
            <PhaseStatusPill phase={livePhase} />
          </div>
          <div className='mt-3 flex items-baseline gap-1.5 tabular-nums'>
            <span className='text-foreground text-[28px] leading-none font-bold tracking-tight'>
              {summary.total_available_draws}
            </span>
          </div>
        </div>

        <div className={cn(CONSOLE_GLASS_CARD_CLASS, 'px-4 py-3.5')}>
          <div className='flex items-center justify-between gap-2'>
            <div className='flex min-w-0 items-center gap-2'>
              <span
                aria-hidden='true'
                className='flex size-6 shrink-0 items-center justify-center rounded-[7px] bg-emerald-500/12 text-emerald-600 dark:bg-emerald-400/15 dark:text-emerald-400'
              >
                <Gift className='size-3.5' strokeWidth={2.25} />
              </span>
              <span className='text-muted-foreground truncate text-xs font-medium'>
                {t('Today Free Remaining')}
              </span>
            </div>
          </div>
          <div className='mt-3 flex items-baseline gap-1 tabular-nums'>
            <span className='text-foreground text-[28px] leading-none font-bold tracking-tight'>
              {summary.daily_free_remaining}
            </span>
            <span
              aria-hidden='true'
              className='text-muted-foreground/55 text-[19px] leading-none font-medium'
            >
              /
            </span>
            <span className='text-muted-foreground/80 text-[19px] leading-none font-semibold'>
              {summary.daily_free_total}
            </span>
          </div>
        </div>

        <div className={cn(CONSOLE_GLASS_CARD_CLASS, 'px-4 py-3.5')}>
          <div className='flex items-center justify-between gap-2'>
            <div className='flex min-w-0 items-center gap-2'>
              <span
                aria-hidden='true'
                className='flex size-6 shrink-0 items-center justify-center rounded-[7px] bg-indigo-500/12 text-indigo-600 dark:bg-indigo-400/15 dark:text-indigo-400'
              >
                <Sparkles className='size-3.5' strokeWidth={2.25} />
              </span>
              <span className='text-muted-foreground truncate text-xs font-medium'>
                {t('Bonus Spins')}
              </span>
            </div>
          </div>
          <div className='mt-3 flex items-baseline gap-1.5 tabular-nums'>
            <span className='text-foreground text-[28px] leading-none font-bold tracking-tight'>
              {summary.bonus_draws}
            </span>
          </div>
        </div>
      </section>

      {/* Wheel Stage + How to Earn Spins */}
      <div className='grid items-start gap-5 lg:grid-cols-12'>
        {/* Left: Frosted Wheel Stage */}
        <section
          className={cn(
            CONSOLE_GLASS_CARD_CLASS,
            'flex flex-col items-center gap-5 px-5 py-7 sm:px-8 sm:py-8 lg:col-span-7'
          )}
        >
          <LuckyWheel
            prizes={prizes}
            rotation={rotation}
            spinning={spinning}
            disabled={!canSpin}
            disabledLabel={spinDisabledLabel}
            fallbackPrizeEnabled={fallbackEnabled}
            fallbackPrizeName={fallbackDisplayName}
            onSpin={() => {
              if (!canSpin || spinning) return
              drawMutation.mutate()
            }}
          />

          <div className='flex flex-col items-center gap-2.5 pt-1'>
            <button
              type='button'
              disabled={!canSpin || spinning}
              onClick={() => {
                if (!canSpin || spinning) return
                drawMutation.mutate()
              }}
              className={cn(
                CONSOLE_DIALOG_PRIMARY_BUTTON_CLASS,
                'h-11 min-w-[200px] px-7 text-sm font-semibold'
              )}
            >
              <Sparkles aria-hidden='true' className='size-4' />
              {spinning ? t('Spinning...') : t('Spin Now')}
            </button>
            <p className='text-muted-foreground text-xs tabular-nums'>
              {t('Today Free: {{free}} · Bonus: {{bonus}}', {
                free: summary.daily_free_remaining,
                bonus: summary.bonus_draws,
              })}
            </p>
          </div>
        </section>

        {/* Right: How to Earn Spins */}
        <section
          className={cn(
            CONSOLE_GLASS_CARD_CLASS,
            'space-y-4 p-5 sm:p-6 lg:col-span-5'
          )}
        >
          <div>
            <h2 className='text-foreground text-base font-semibold tracking-tight'>
              {t('How to Earn Spins')}
            </h2>
            <p className='text-muted-foreground mt-1 text-xs'>
              {t(
                'Daily free spins are used first and refresh daily without rollover.'
              )}
            </p>
          </div>

          <div className='space-y-3'>
            {config.daily_free_draws > 0 && (
              <div
                className={cn(
                  RECESSED_TILE_CLASS,
                  'flex items-start gap-3 p-3.5'
                )}
              >
                <span
                  aria-hidden='true'
                  className='flex size-8 shrink-0 items-center justify-center rounded-[8px] bg-teal-500/12 text-teal-600 dark:bg-teal-400/15 dark:text-teal-400'
                >
                  <Gift className='size-4' />
                </span>
                <div className='min-w-0 flex-1'>
                  <p className='text-foreground text-[13.5px] font-medium'>
                    {t('Daily Free Spins')}
                  </p>
                  <p className='text-muted-foreground mt-0.5 text-xs leading-relaxed'>
                    {t(
                      'Get {{count}} free spin(s) every day during the activity (valid today only).',
                      { count: config.daily_free_draws }
                    )}
                  </p>
                  {!dailyFreeEligible &&
                    freeDrawRequirementLabels.length > 0 && (
                      <p className='mt-1.5 text-xs font-medium text-amber-700 dark:text-amber-300'>
                        {t('Requirements not yet met: {{items}}', {
                          items: freeDrawRequirementLabels.join(' · '),
                        })}
                      </p>
                    )}
                </div>
              </div>
            )}

            {config.invite_reward_draws > 0 && (
              <div
                className={cn(
                  RECESSED_TILE_CLASS,
                  'flex items-start gap-3 p-3.5'
                )}
              >
                <span
                  aria-hidden='true'
                  className='flex size-8 shrink-0 items-center justify-center rounded-[8px] bg-indigo-500/12 text-indigo-600 dark:bg-indigo-400/15 dark:text-indigo-400'
                >
                  <UserPlus className='size-4' />
                </span>
                <div className='min-w-0 flex-1 space-y-2.5'>
                  <div>
                    <p className='text-foreground text-[13.5px] font-medium'>
                      {t('Invite New Users')}
                    </p>
                    <p className='text-muted-foreground mt-0.5 text-xs leading-relaxed'>
                      {inviteRuleDescription}
                    </p>
                  </div>
                  <div className='flex items-center justify-between gap-2'>
                    <span className='text-muted-foreground font-mono text-xs tabular-nums'>
                      {config.invite_max_draws > 0
                        ? t('Earned {{earned}} / {{max}}', {
                            earned: summary.invite_draws_awarded,
                            max: config.invite_max_draws,
                          })
                        : t('Earned {{earned}}', {
                            earned: summary.invite_draws_awarded,
                          })}
                    </span>
                    <Link
                      to='/invite'
                      className={cn(
                        CONSOLE_SECONDARY_BUTTON_CLASS,
                        'h-7 px-2.5 text-xs'
                      )}
                    >
                      {t('Invite Now')}
                      <ArrowRight aria-hidden='true' className='size-3' />
                    </Link>
                  </div>
                </div>
              </div>
            )}

            {topupEnabled && (
              <div
                className={cn(
                  RECESSED_TILE_CLASS,
                  'flex items-start gap-3 p-3.5'
                )}
              >
                <span
                  aria-hidden='true'
                  className='flex size-8 shrink-0 items-center justify-center rounded-[8px] bg-emerald-500/12 text-emerald-600 dark:bg-emerald-400/15 dark:text-emerald-400'
                >
                  <Wallet className='size-4' />
                </span>
                <div className='min-w-0 flex-1 space-y-2.5'>
                  <div>
                    <p className='text-foreground text-[13.5px] font-medium'>
                      {t('Cumulative Recharge Bonus')}
                    </p>
                    <p className='text-muted-foreground mt-0.5 text-xs leading-relaxed'>
                      {topupRuleDescription}
                    </p>
                  </div>
                  {!topupCapped && (
                    <div className='space-y-1.5'>
                      <Progress
                        value={topupProgressPercent}
                        className='h-1.5 bg-slate-200/80 dark:bg-white/[0.08] [&>[data-slot=progress-indicator]]:bg-[#15b597]'
                      />
                      <p className='text-muted-foreground font-mono text-[11px] tabular-nums'>
                        {t(
                          'Recharged {{current}} · {{remaining}} more for next reward',
                          {
                            current: formatQuotaWithCurrency(
                              summary.topup_cumulative_quota
                            ),
                            remaining: formatQuotaWithCurrency(
                              summary.next_topup_remaining_quota
                            ),
                          }
                        )}
                      </p>
                    </div>
                  )}
                  <div className='flex items-center justify-between gap-2'>
                    <span className='text-muted-foreground font-mono text-xs tabular-nums'>
                      {config.topup_max_draws > 0
                        ? t('Earned {{earned}} / {{max}}', {
                            earned: summary.topup_draws_awarded,
                            max: config.topup_max_draws,
                          })
                        : t('Earned {{earned}}', {
                            earned: summary.topup_draws_awarded,
                          })}
                    </span>
                    <Link
                      to='/wallet'
                      className={cn(
                        CONSOLE_SECONDARY_BUTTON_CLASS,
                        'h-7 px-2.5 text-xs'
                      )}
                    >
                      {t('Recharge')}
                      <ArrowRight aria-hidden='true' className='size-3' />
                    </Link>
                  </div>
                </div>
              </div>
            )}

            {config.daily_free_draws <= 0 &&
              config.invite_reward_draws <= 0 &&
              !topupEnabled && (
                <p className='text-muted-foreground text-sm'>
                  {t(
                    'Check the activity rules below for details on earning spin chances.'
                  )}
                </p>
              )}
          </div>
        </section>
      </div>

      {/* Prize Pool Grid — Next UI ModelCard aesthetic */}
      <section className='space-y-3.5'>
        <div className='flex flex-wrap items-end justify-between gap-2 px-1'>
          <div>
            <h2 className='text-foreground flex items-center gap-2 text-base font-semibold tracking-tight'>
              <Coins aria-hidden='true' className='size-4 text-teal-500' />
              {t('Prize Pool')}
            </h2>
            <p className='text-muted-foreground mt-0.5 text-xs'>
              {t(
                'All prizes, drop rates, and real-time remaining stock for the current activity.'
              )}
            </p>
          </div>
          {fallbackEnabled && (
            <span className='inline-flex items-center gap-1.5 rounded-full border border-emerald-500/25 bg-emerald-500/10 px-2.5 py-1 text-xs font-medium text-emerald-700 dark:border-emerald-400/25 dark:bg-emerald-400/15 dark:text-emerald-300'>
              <Sparkles aria-hidden='true' className='size-3.5' />
              {t('100% Guaranteed Win')}
            </span>
          )}
        </div>

        {prizes.length === 0 ? (
          <div
            className={cn(
              CONSOLE_GLASS_CARD_CLASS,
              'text-muted-foreground py-10 text-center text-sm'
            )}
          >
            {t('No prizes configured yet.')}
          </div>
        ) : (
          <div className='grid gap-3.5 sm:grid-cols-2 lg:grid-cols-3'>
            {prizes.map((prize) => {
              const isGuaranteedSector =
                fallbackEnabled && prize.type === 'thanks'
              const cardTitle = isGuaranteedSector
                ? fallbackDisplayName
                : prize.name
              const cardDescription = isGuaranteedSector
                ? fallbackDescription || prize.description
                : prize.description

              return (
                <article
                  key={prize.id}
                  className={cn(
                    CONSOLE_GLASS_CARD_CLASS,
                    'flex flex-col justify-between gap-3.5 p-4 transition-all duration-200',
                    'hover:-translate-y-0.5 hover:border-teal-400/55 hover:shadow-[0_14px_30px_-10px_rgb(15_23_42/0.14)]',
                    'dark:hover:border-teal-400/40 dark:hover:bg-[#182336]/94'
                  )}
                >
                  <div className='flex items-start gap-3'>
                    <PrizeImage
                      imageId={prize.image_id}
                      name={cardTitle}
                      type={prize.type}
                      isFallback={isGuaranteedSector}
                      className='size-12 rounded-[10px]'
                    />
                    <div className='min-w-0 flex-1'>
                      <div className='flex items-start justify-between gap-2'>
                        <h3 className='text-foreground truncate text-[14.5px] font-semibold tracking-[-0.01em]'>
                          {cardTitle}
                        </h3>
                      </div>
                      <div className='mt-1'>
                        <PrizeTypePill
                          prize={prize}
                          fallbackQuotaText={
                            isGuaranteedSector ? fallbackQuotaText : undefined
                          }
                        />
                      </div>
                      {cardDescription && (
                        <p className='text-muted-foreground mt-1.5 line-clamp-2 text-xs leading-relaxed'>
                          {cardDescription}
                        </p>
                      )}
                    </div>
                  </div>

                  {/* Recessed 2-column metric tiles matching Next UI ModelCard */}
                  <div className='grid grid-cols-2 gap-2'>
                    <div className={cn(RECESSED_TILE_CLASS, 'px-2.5 py-2')}>
                      <div className='text-muted-foreground text-[10.5px]'>
                        {t('Drop Rate (%)')}
                      </div>
                      <div className='text-foreground mt-0.5 font-mono text-[13px] font-semibold tabular-nums'>
                        {prize.probability.toFixed(2)}%
                      </div>
                    </div>
                    <div className={cn(RECESSED_TILE_CLASS, 'px-2.5 py-2')}>
                      <div className='text-muted-foreground text-[10.5px]'>
                        {t('Remaining Stock')}
                      </div>
                      <div className='mt-0.5'>
                        <PrizeStockValue prize={prize} />
                      </div>
                    </div>
                  </div>
                </article>
              )
            })}
          </div>
        )}
      </section>

      {/* Activity Rules Markdown */}
      {config.rules_markdown.trim() !== '' && (
        <section className={cn(CONSOLE_GLASS_CARD_CLASS, 'p-5 sm:p-6')}>
          <h2 className='text-foreground mb-3 text-base font-semibold tracking-tight'>
            {t('Activity Rules')}
          </h2>
          <Markdown>{config.rules_markdown}</Markdown>
        </section>
      )}

      {/* Personal winning records */}
      <MyRecordsCard />

      <DrawResultDialog
        open={resultDialogOpen}
        result={pendingResult}
        onOpenChange={setResultDialogOpen}
      />
    </div>
  )
}

export function ActivityPage() {
  return (
    <UiSkinProvider>
      <NextPublicShell atmosphere={<PricingAtmosphere />}>
        <ActivityPageContent />
      </NextPublicShell>
    </UiSkinProvider>
  )
}
