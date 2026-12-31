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
import { PUBLIC_MEASURE_CLASS } from '@/skins/next/home/layout'
import { NextPublicShell } from '@/skins/next/public-shell'
import { useAuthStore } from '@/stores/auth-store'

import {
  drawActivityWheel,
  extractActivityErrorMessage,
  getActivityOverview,
} from './api'
import { ActivityAtmosphere } from './components/activity-atmosphere'
import { ActivityCountdown } from './components/activity-countdown'
import { DrawResultDialog } from './components/draw-result-dialog'
import { LuckyWheel } from './components/lucky-wheel'
import { MyRecordsCard } from './components/my-records-card'
import { PrizeImage } from './components/prize-image'
import { ACTIVITY_QUERY_KEYS } from './constants'
import {
  ACTIVITY_GOLD_SPIN_BUTTON_CLASS,
  ACTIVITY_HERO_GLASS_PANEL_CLASS,
  ACTIVITY_HERO_KPI_CARD_CLASS,
  ACTIVITY_HERO_LIGHT_CARD_CLASS,
  ACTIVITY_OUTLINE_BUTTON_CLASS,
  ACTIVITY_RECESSED_TILE_CLASS,
  ACTIVITY_WARM_CARD_CLASS,
} from './lib/surface'
import { computeSpinTargetAngle, formatCountdownParts } from './lib/wheel-math'
import type { ActivityDrawResult, ActivityPhase, ActivityPrize } from './types'

const SPIN_DURATION_MS = 4500

function HeroPhaseStatusPill(props: { phase: ActivityPhase }) {
  const { t } = useTranslation()
  if (props.phase === 'active') {
    return (
      <span className='inline-flex items-center gap-1.5 rounded-full border border-amber-200/45 bg-amber-300/18 px-3 py-0.5 text-xs font-semibold text-amber-100 backdrop-blur-xs'>
        <span
          aria-hidden='true'
          className='size-1.5 rounded-full bg-amber-300 shadow-[0_0_8px_rgb(253_224_71/0.9)]'
        />
        {t('In Progress')}
      </span>
    )
  }
  if (props.phase === 'upcoming') {
    return (
      <span className='inline-flex items-center gap-1.5 rounded-full border border-amber-200/40 bg-[#4E0710]/55 px-3 py-0.5 text-xs font-semibold text-amber-200 backdrop-blur-xs'>
        <span
          aria-hidden='true'
          className='size-1.5 rounded-full bg-amber-400'
        />
        {t('Upcoming')}
      </span>
    )
  }
  if (props.phase === 'ended') {
    return (
      <span className='inline-flex items-center rounded-full border border-white/20 bg-black/25 px-3 py-0.5 text-xs font-medium text-rose-100/85'>
        {t('Ended')}
      </span>
    )
  }
  return (
    <span className='inline-flex items-center rounded-full border border-white/20 bg-black/25 px-3 py-0.5 text-xs font-medium text-rose-100/85'>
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
      <span className='inline-flex items-center rounded-full border border-amber-400/40 bg-amber-500/12 px-2.5 py-0.5 text-[11px] font-semibold text-amber-800 dark:border-amber-300/25 dark:bg-amber-400/15 dark:text-amber-200'>
        {t('Gift Redeem Code')}
      </span>
    )
  }
  if (props.prize.type === 'quota') {
    return (
      <span className='inline-flex items-center rounded-full border border-red-300/45 bg-red-500/10 px-2.5 py-0.5 font-mono text-[11px] font-semibold text-[#B91C1C] tabular-nums dark:border-red-400/25 dark:bg-red-500/18 dark:text-rose-200'>
        {formatQuotaWithCurrency(props.prize.quota)}
      </span>
    )
  }
  if (props.fallbackQuotaText) {
    return (
      <div className='flex flex-wrap items-center gap-1.5'>
        <span className='inline-flex items-center rounded-full border border-red-300/45 bg-red-500/10 px-2.5 py-0.5 font-mono text-[11px] font-semibold text-[#B91C1C] tabular-nums dark:border-red-400/25 dark:bg-red-500/18 dark:text-rose-200'>
          {props.fallbackQuotaText}
        </span>
        <span className='inline-flex items-center rounded-full border border-amber-400/40 bg-amber-500/12 px-2 py-0.5 text-[11px] font-semibold text-amber-800 dark:border-amber-300/25 dark:bg-amber-400/15 dark:text-amber-200'>
          {t('Guaranteed')}
        </span>
      </div>
    )
  }
  return (
    <span className='inline-flex items-center rounded-full bg-rose-100/75 px-2.5 py-0.5 text-[11px] font-medium text-rose-900/70 dark:bg-white/[0.06] dark:text-rose-200/75'>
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
      <span className='text-xs font-semibold text-red-600 dark:text-rose-400'>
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
    const cfg = overviewQuery.data?.config
    if (!cfg) return
    const syncedTitle = cfg.title.trim() || cfg.menu_title.trim()
    queryClient.setQueryData(
      ['status'],
      (prev: Record<string, unknown> | null | undefined) => {
        if (!prev) return prev
        if (
          prev.activity_menu_title === syncedTitle &&
          prev.activity_visible === cfg.visible
        ) {
          return prev
        }
        const next = {
          ...prev,
          activity_visible: cfg.visible,
          activity_menu_title: syncedTitle,
        }
        try {
          window.localStorage.setItem('status', JSON.stringify(next))
        } catch {
          /* empty */
        }
        return next
      }
    )
  }, [
    overviewQuery.data?.config,
    overviewQuery.data?.config.menu_title,
    overviewQuery.data?.config.title,
    overviewQuery.data?.config.visible,
    queryClient,
  ])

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
      <div className='pb-20'>
        <div className='activity-hero-stage relative -mt-16 pt-24 pb-16 sm:-mt-[68px] sm:pt-28 sm:pb-20'>
          <div className={cn(PUBLIC_MEASURE_CLASS, 'space-y-6')}>
            <div className='mx-auto flex max-w-md flex-col items-center gap-3'>
              <Skeleton className='h-6 w-36 rounded-full bg-white/15' />
              <Skeleton className='h-11 w-72 rounded-xl bg-white/18' />
              <Skeleton className='h-12 w-64 rounded-2xl bg-white/12' />
            </div>
            <div className='grid grid-cols-1 gap-3 sm:grid-cols-3'>
              <Skeleton className='h-24 rounded-[16px] bg-white/12' />
              <Skeleton className='h-24 rounded-[16px] bg-white/12' />
              <Skeleton className='h-24 rounded-[16px] bg-white/12' />
            </div>
            <div className='grid gap-5 lg:grid-cols-12'>
              <Skeleton className='h-[500px] rounded-[22px] bg-white/12 lg:col-span-7' />
              <Skeleton className='h-[500px] rounded-[22px] bg-white/16 lg:col-span-5' />
            </div>
          </div>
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
      <div className={cn(PUBLIC_MEASURE_CLASS, 'pt-16 pb-24')}>
        <div
          className={cn(
            ACTIVITY_WARM_CARD_CLASS,
            'mx-auto max-w-md px-6 py-10 text-center'
          )}
        >
          <h1 className='text-foreground text-lg font-semibold'>
            {t('Activity Unavailable')}
          </h1>
          <p className='text-muted-foreground mt-2 text-sm'>{errorMsg}</p>
          <div className='mt-5 flex justify-center'>
            <Link to='/' className={ACTIVITY_OUTLINE_BUTTON_CLASS}>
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

  let countdownMode: 'upcoming' | 'active' | null = null
  let countdownParts: ReturnType<typeof formatCountdownParts> | null = null
  let countdownAccessibleLabel = ''
  if (livePhase === 'upcoming' && config.start_time > nowSeconds) {
    countdownMode = 'upcoming'
    countdownParts = formatCountdownParts(config.start_time - nowSeconds)
    countdownAccessibleLabel = t(
      'Starts in {{days}}d {{hours}}h {{minutes}}m {{seconds}}s',
      countdownParts
    )
  } else if (livePhase === 'active' && config.end_time > nowSeconds) {
    countdownMode = 'active'
    countdownParts = formatCountdownParts(config.end_time - nowSeconds)
    countdownAccessibleLabel = t(
      'Ends in {{days}}d {{hours}}h {{minutes}}m {{seconds}}s',
      countdownParts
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
    <div data-slot='next-activity-page' className='pb-20'>
      {/* Full-bleed festive Chinese-red & champagne-gold hero stage */}
      <section className='activity-hero-stage relative -mt-16 overflow-x-clip pt-20 pb-14 sm:-mt-[68px] sm:pt-24 sm:pb-16'>
        {/* Subtle luxury radial light accents & fine gold diamond filigree */}
        <div
          aria-hidden='true'
          className='pointer-events-none absolute inset-0 overflow-hidden select-none'
        >
          <div className='absolute -top-24 left-1/2 h-[340px] w-[720px] -translate-x-1/2 rounded-full bg-[radial-gradient(ellipse_at_center,rgba(253,230,138,0.22)_0%,transparent_70%)] blur-2xl' />
          <svg
            className='absolute top-14 left-6 hidden size-28 text-amber-200/18 lg:block'
            viewBox='0 0 120 120'
            fill='none'
          >
            <path
              d='M60 10 L70 50 L110 60 L70 70 L60 110 L50 70 L10 60 L50 50 Z'
              stroke='currentColor'
              strokeWidth='1'
            />
            <circle
              cx='60'
              cy='60'
              r='22'
              stroke='currentColor'
              strokeWidth='0.8'
            />
          </svg>
          <svg
            className='absolute top-20 right-8 hidden size-24 text-amber-200/16 lg:block'
            viewBox='0 0 120 120'
            fill='none'
          >
            <path
              d='M60 16 L68 52 L104 60 L68 68 L60 104 L52 68 L16 60 L52 52 Z'
              stroke='currentColor'
              strokeWidth='1'
            />
            <circle cx='28' cy='28' r='2.5' fill='currentColor' />
            <circle cx='94' cy='92' r='2' fill='currentColor' />
          </svg>
        </div>

        <div className={cn(PUBLIC_MEASURE_CLASS, 'relative z-10 space-y-5')}>
          {/* Festive editorial header */}
          <header className='mx-auto text-center'>
            <div className='mb-2 flex flex-wrap items-center justify-center gap-2'>
              <HeroPhaseStatusPill phase={livePhase} />
              <span className='inline-flex items-center rounded-full border border-amber-200/35 bg-[#4D0710]/45 px-3 py-0.5 text-xs font-medium text-amber-100/95 backdrop-blur-xs'>
                {t('Round {{round}}', { round: config.round_id })}
              </span>
            </div>

            <h1 className='bg-gradient-to-b from-[#FFFDF7] via-[#FFF4D6] to-[#FBD37C] bg-clip-text text-[clamp(2rem,4.6vw,2.9rem)] leading-tight font-bold tracking-tight text-transparent drop-shadow-[0_2px_14px_rgba(74,6,14,0.38)]'>
              {config.title.trim() ||
                config.menu_title.trim() ||
                t('Lucky Wheel Activity')}
            </h1>

            {(config.start_time > 0 || config.end_time > 0) && (
              <p className='mt-2 font-mono text-xs text-amber-100/85 tabular-nums sm:text-sm'>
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

            {countdownMode && countdownParts && (
              <ActivityCountdown
                mode={countdownMode}
                parts={countdownParts}
                accessibleLabel={countdownAccessibleLabel}
              />
            )}
          </header>

          {/* Non-active phase notice */}
          {livePhase !== 'active' && (
            <div
              role='status'
              className='rounded-2xl border border-amber-300/45 bg-[#5E0A14]/55 px-4 py-3 text-center text-sm text-amber-100 shadow-[0_10px_28px_-12px_rgba(40,4,8,0.5)] backdrop-blur-md dark:border-amber-300/30 dark:bg-[#23080E]/75'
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

          {/* 3-Column Ruby-Gold KPI Strip */}
          <section
            aria-label={t('My Draw Chances')}
            className='grid grid-cols-1 gap-3 sm:grid-cols-3 sm:gap-3.5'
          >
            <div className={ACTIVITY_HERO_KPI_CARD_CLASS}>
              <div className='flex items-center justify-between gap-2'>
                <div className='flex min-w-0 items-center gap-2'>
                  <span
                    aria-hidden='true'
                    className='flex size-7 shrink-0 items-center justify-center rounded-[9px] border border-amber-200/35 bg-amber-300/18 text-amber-200'
                  >
                    <Ticket className='size-3.5' strokeWidth={2.25} />
                  </span>
                  <span className='truncate text-xs font-medium text-amber-100/85'>
                    {t('Available Spins')}
                  </span>
                </div>
              </div>
              <div className='mt-2.5 flex items-baseline gap-1.5 tabular-nums'>
                <span className='text-[28px] leading-none font-bold tracking-tight text-[#FFF3C4]'>
                  {summary.total_available_draws}
                </span>
              </div>
            </div>

            <div className={ACTIVITY_HERO_KPI_CARD_CLASS}>
              <div className='flex items-center justify-between gap-2'>
                <div className='flex min-w-0 items-center gap-2'>
                  <span
                    aria-hidden='true'
                    className='flex size-7 shrink-0 items-center justify-center rounded-[9px] border border-amber-200/30 bg-rose-400/20 text-amber-100'
                  >
                    <Gift className='size-3.5' strokeWidth={2.25} />
                  </span>
                  <span className='truncate text-xs font-medium text-amber-100/85'>
                    {t('Today Free Remaining')}
                  </span>
                </div>
              </div>
              <div className='mt-2.5 flex items-baseline gap-1 tabular-nums'>
                <span className='text-[28px] leading-none font-bold tracking-tight text-[#FFFDF7]'>
                  {summary.daily_free_remaining}
                </span>
                <span
                  aria-hidden='true'
                  className='text-[18px] leading-none font-medium text-amber-100/45'
                >
                  /
                </span>
                <span className='text-[18px] leading-none font-semibold text-amber-100/75'>
                  {summary.daily_free_total}
                </span>
              </div>
            </div>

            <div className={ACTIVITY_HERO_KPI_CARD_CLASS}>
              <div className='flex items-center justify-between gap-2'>
                <div className='flex min-w-0 items-center gap-2'>
                  <span
                    aria-hidden='true'
                    className='flex size-7 shrink-0 items-center justify-center rounded-[9px] border border-amber-200/30 bg-amber-400/20 text-amber-200'
                  >
                    <Sparkles className='size-3.5' strokeWidth={2.25} />
                  </span>
                  <span className='truncate text-xs font-medium text-amber-100/85'>
                    {t('Bonus Spins')}
                  </span>
                </div>
              </div>
              <div className='mt-2.5 flex items-baseline gap-1.5 tabular-nums'>
                <span className='text-[28px] leading-none font-bold tracking-tight text-[#FFFDF7]'>
                  {summary.bonus_draws}
                </span>
              </div>
            </div>
          </section>

          {/* Dual-Column Main Stage: Left Wheel Showcase + Right How to Earn Spins */}
          <div className='grid items-start gap-5 lg:grid-cols-12'>
            {/* Left: Ruby-Gold Spotlight Wheel Stage */}
            <section
              className={cn(
                ACTIVITY_HERO_GLASS_PANEL_CLASS,
                'flex flex-col items-center gap-4 px-5 py-5 sm:px-7 sm:py-6 lg:col-span-7'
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

              <div className='flex flex-col items-center gap-3 pt-1'>
                <button
                  type='button'
                  disabled={!canSpin || spinning}
                  onClick={() => {
                    if (!canSpin || spinning) return
                    drawMutation.mutate()
                  }}
                  className={cn(
                    ACTIVITY_GOLD_SPIN_BUTTON_CLASS,
                    canSpin && !spinning && 'activity-gold-shimmer'
                  )}
                >
                  <Sparkles aria-hidden='true' className='size-4 shrink-0' />
                  <span>{spinning ? t('Spinning...') : t('Spin Now')}</span>
                </button>

                <p className='rounded-full border border-amber-200/25 bg-[#4A060E]/45 px-4 py-1 text-xs font-medium text-amber-100/90 tabular-nums'>
                  {t('Today Free: {{free}} · Bonus: {{bonus}}', {
                    free: summary.daily_free_remaining,
                    bonus: summary.bonus_draws,
                  })}
                </p>
              </div>
            </section>

            {/* Right: Warm Pearl-Ivory Task Card for crisp readability */}
            <section
              className={cn(
                ACTIVITY_HERO_LIGHT_CARD_CLASS,
                'space-y-4 p-5 sm:p-6 lg:col-span-5'
              )}
            >
              <div>
                <div className='flex items-center gap-2'>
                  <span
                    aria-hidden='true'
                    className='h-4 w-1 rounded-full bg-gradient-to-b from-[#DC2626] to-[#F59E0B]'
                  />
                  <h2 className='text-foreground text-base font-semibold tracking-tight'>
                    {t('How to Earn Spins')}
                  </h2>
                </div>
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
                      ACTIVITY_RECESSED_TILE_CLASS,
                      'flex items-start gap-3 p-3.5'
                    )}
                  >
                    <span
                      aria-hidden='true'
                      className='flex size-8 shrink-0 items-center justify-center rounded-[9px] border border-red-200/60 bg-gradient-to-br from-red-500/12 to-amber-500/12 text-[#C81E2B] dark:border-amber-300/20 dark:from-red-500/20 dark:to-amber-500/15 dark:text-amber-300'
                    >
                      <Gift className='size-4' />
                    </span>
                    <div className='min-w-0 flex-1'>
                      <p className='text-foreground text-[13.5px] font-semibold'>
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
                      ACTIVITY_RECESSED_TILE_CLASS,
                      'flex items-start gap-3 p-3.5'
                    )}
                  >
                    <span
                      aria-hidden='true'
                      className='flex size-8 shrink-0 items-center justify-center rounded-[9px] border border-amber-300/60 bg-amber-500/12 text-[#B45309] dark:border-amber-300/20 dark:bg-amber-400/15 dark:text-amber-300'
                    >
                      <UserPlus className='size-4' />
                    </span>
                    <div className='min-w-0 flex-1 space-y-2.5'>
                      <div>
                        <p className='text-foreground text-[13.5px] font-semibold'>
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
                            ACTIVITY_OUTLINE_BUTTON_CLASS,
                            'h-7 px-3 text-xs'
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
                      ACTIVITY_RECESSED_TILE_CLASS,
                      'flex items-start gap-3 p-3.5'
                    )}
                  >
                    <span
                      aria-hidden='true'
                      className='flex size-8 shrink-0 items-center justify-center rounded-[9px] border border-red-200/65 bg-red-500/10 text-[#C81E2B] dark:border-red-400/25 dark:bg-red-500/18 dark:text-rose-300'
                    >
                      <Wallet className='size-4' />
                    </span>
                    <div className='min-w-0 flex-1 space-y-2.5'>
                      <div>
                        <p className='text-foreground text-[13.5px] font-semibold'>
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
                            className='[&_[data-slot=progress-indicator]]:bg-gradient-to-r [&_[data-slot=progress-indicator]]:from-[#C81E2B] [&_[data-slot=progress-indicator]]:to-[#F59E0B] [&_[data-slot=progress-track]]:h-1.5 [&_[data-slot=progress-track]]:bg-red-200/60 dark:[&_[data-slot=progress-track]]:bg-white/[0.08]'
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
                            ACTIVITY_OUTLINE_BUTTON_CLASS,
                            'h-7 px-3 text-xs'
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
        </div>

        {/* Smooth curved transition from crimson hero stage into warm lower canvas */}
        <div
          aria-hidden='true'
          className='pointer-events-none absolute inset-x-0 bottom-0 overflow-hidden leading-none'
        >
          <svg
            viewBox='0 0 1440 44'
            preserveAspectRatio='none'
            className='block h-7 w-full sm:h-10'
          >
            <path
              d='M0 44 L0 18 Q720 -8 1440 18 L1440 44 Z'
              className='fill-[#fffaf5] dark:fill-[#12080b]'
            />
            <path
              d='M0 18 Q720 -8 1440 18'
              fill='none'
              stroke='rgba(253, 230, 138, 0.55)'
              strokeWidth='1.5'
            />
          </svg>
        </div>
      </section>

      {/* Warm ivory-porcelain / deep wine lower sections */}
      <div className={cn(PUBLIC_MEASURE_CLASS, 'space-y-8 pt-6')}>
        {/* Prize Pool Grid */}
        <section className='space-y-4'>
          <div className='flex flex-wrap items-end justify-between gap-2 px-1'>
            <div>
              <h2 className='text-foreground flex items-center gap-2 text-base font-semibold tracking-tight'>
                <span
                  aria-hidden='true'
                  className='flex size-6 items-center justify-center rounded-[7px] bg-gradient-to-br from-[#C81E2B] to-[#E03131] text-amber-100 shadow-xs'
                >
                  <Coins className='size-3.5' />
                </span>
                {t('Prize Pool')}
              </h2>
              <p className='text-muted-foreground mt-1 text-xs'>
                {t(
                  'All prizes, drop rates, and real-time remaining stock for the current activity.'
                )}
              </p>
            </div>
            {fallbackEnabled && (
              <span className='inline-flex items-center gap-1.5 rounded-full border border-amber-400/50 bg-gradient-to-r from-amber-50 to-red-50 px-3 py-1 text-xs font-semibold text-[#9A3412] dark:border-amber-300/30 dark:from-amber-500/15 dark:to-red-500/15 dark:text-amber-200'>
                <Sparkles aria-hidden='true' className='size-3.5' />
                {t('100% Guaranteed Win')}
              </span>
            )}
          </div>

          {prizes.length === 0 ? (
            <div
              className={cn(
                ACTIVITY_WARM_CARD_CLASS,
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
                const isFeaturedGift = prize.type === 'manual'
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
                      ACTIVITY_WARM_CARD_CLASS,
                      'flex flex-col justify-between gap-3.5 p-4 transition-all duration-200',
                      'hover:-translate-y-0.5 hover:border-red-400/60 hover:shadow-[0_16px_36px_-12px_rgb(185_28_28/0.18)]',
                      'dark:hover:border-amber-300/35 dark:hover:bg-[#241016]/95',
                      isFeaturedGift &&
                        'border-t-2 border-t-[#D97706]/80 dark:border-t-amber-400/55'
                    )}
                  >
                    <div className='flex items-start gap-3'>
                      <PrizeImage
                        imageId={prize.image_id}
                        name={cardTitle}
                        type={prize.type}
                        isFallback={isGuaranteedSector}
                        className='size-12 rounded-[12px]'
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

                    {/* Recessed 2-column metric tiles */}
                    <div className='grid grid-cols-2 gap-2'>
                      <div
                        className={cn(
                          ACTIVITY_RECESSED_TILE_CLASS,
                          'px-2.5 py-2'
                        )}
                      >
                        <div className='text-muted-foreground text-[10.5px]'>
                          {t('Drop Rate (%)')}
                        </div>
                        <div className='text-foreground mt-0.5 font-mono text-[13px] font-semibold tabular-nums'>
                          {prize.probability.toFixed(2)}%
                        </div>
                      </div>
                      <div
                        className={cn(
                          ACTIVITY_RECESSED_TILE_CLASS,
                          'px-2.5 py-2'
                        )}
                      >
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
          <section className={cn(ACTIVITY_WARM_CARD_CLASS, 'p-5 sm:p-6')}>
            <div className='mb-3 flex items-center gap-2'>
              <span
                aria-hidden='true'
                className='h-4 w-1 rounded-full bg-gradient-to-b from-[#DC2626] to-[#F59E0B]'
              />
              <h2 className='text-foreground text-base font-semibold tracking-tight'>
                {t('Activity Rules')}
              </h2>
            </div>
            <Markdown>{config.rules_markdown}</Markdown>
          </section>
        )}

        {/* Personal winning records */}
        <MyRecordsCard />
      </div>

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
      <NextPublicShell atmosphere={<ActivityAtmosphere />} fullBleed>
        <ActivityPageContent />
      </NextPublicShell>
    </UiSkinProvider>
  )
}
