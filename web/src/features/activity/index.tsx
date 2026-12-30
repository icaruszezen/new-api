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
  CalendarClock,
  Coins,
  Gift,
  Sparkles,
  Ticket,
  UserPlus,
  Wallet,
} from 'lucide-react'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { PublicLayout } from '@/components/layout'
import { PageTransition } from '@/components/page-transition'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Markdown } from '@/components/ui/markdown'
import { Progress } from '@/components/ui/progress'
import { Skeleton } from '@/components/ui/skeleton'
import { formatQuotaWithCurrency } from '@/lib/currency'
import dayjs from '@/lib/dayjs'
import { UiSkinProvider, useUiSkin } from '@/skins/context'
import { NextPublicShell } from '@/skins/next/public-shell'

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

function ActivitySkinShell(props: { children: ReactNode }) {
  const skin = useUiSkin()
  if (skin === 'next') {
    return (
      <NextPublicShell>
        <div className='pt-10 pb-16 sm:pt-12'>{props.children}</div>
      </NextPublicShell>
    )
  }
  return (
    <PublicLayout showMainContainer={false}>
      <PageTransition className='mx-auto w-full max-w-[1200px] px-4 pt-20 pb-14 sm:px-6'>
        {props.children}
      </PageTransition>
    </PublicLayout>
  )
}

function PhaseBadge(props: { phase: ActivityPhase }) {
  const { t } = useTranslation()
  if (props.phase === 'active') {
    return (
      <Badge className='bg-emerald-500/15 text-emerald-700 hover:bg-emerald-500/20 dark:text-emerald-300'>
        {t('In Progress')}
      </Badge>
    )
  }
  if (props.phase === 'upcoming') {
    return (
      <Badge className='bg-amber-500/15 text-amber-700 hover:bg-amber-500/20 dark:text-amber-300'>
        {t('Upcoming')}
      </Badge>
    )
  }
  if (props.phase === 'ended') {
    return <Badge variant='secondary'>{t('Ended')}</Badge>
  }
  return <Badge variant='outline'>{t('Unavailable')}</Badge>
}

function PrizeTypeBadge(props: { prize: ActivityPrize }) {
  const { t } = useTranslation()
  if (props.prize.type === 'manual') {
    return (
      <Badge
        variant='secondary'
        className='bg-amber-500/15 text-amber-700 dark:text-amber-300'
      >
        {t('Gift Redeem Code')}
      </Badge>
    )
  }
  if (props.prize.type === 'quota') {
    return (
      <Badge
        variant='secondary'
        className='bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
      >
        {formatQuotaWithCurrency(props.prize.quota)}
      </Badge>
    )
  }
  return <Badge variant='outline'>{t('Thanks')}</Badge>
}

function PrizeStockLabel(props: { prize: ActivityPrize }) {
  const { t } = useTranslation()
  if (props.prize.unlimited_stock) {
    return (
      <span className='text-muted-foreground text-xs'>
        {t('Stock: Unlimited')}
      </span>
    )
  }
  if (props.prize.remaining_stock <= 0) {
    return (
      <Badge variant='destructive' className='text-xs'>
        {t('Out of Stock')}
      </Badge>
    )
  }
  return (
    <span className='text-muted-foreground text-xs tabular-nums'>
      {t('Remaining: {{remaining}} / {{total}}', {
        remaining: props.prize.remaining_stock,
        total: props.prize.total_stock,
      })}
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
  const spinTimerRef = useRef<number | null>(null)

  useEffect(() => {
    const serverTime = overviewQuery.data?.config.server_time
    if (serverTime) {
      setNowSeconds(serverTime)
    }
  }, [overviewQuery.data?.config.server_time])

  useEffect(() => {
    const id = window.setInterval(() => {
      setNowSeconds((prev) => prev + 1)
    }, 1000)
    return () => window.clearInterval(id)
  }, [])

  useEffect(() => {
    return () => {
      if (spinTimerRef.current !== null) {
        window.clearTimeout(spinTimerRef.current)
      }
    }
  }, [])

  const drawMutation = useMutation({
    mutationFn: drawActivityWheel,
    onSuccess: (result) => {
      const prizes = overviewQuery.data?.prizes ?? []
      const targetIndex = prizes.findIndex((p) => p.id === result.prize.id)
      const jitter = (Math.random() - 0.5) * 0.4
      const nextAngle = computeSpinTargetAngle(
        rotation,
        targetIndex >= 0 ? targetIndex : 0,
        Math.max(1, prizes.length),
        { extraTurns: 5, jitterRatio: jitter }
      )
      setSpinning(true)
      setRotation(nextAngle)
      setPendingResult(result)

      if (spinTimerRef.current !== null) {
        window.clearTimeout(spinTimerRef.current)
      }
      spinTimerRef.current = window.setTimeout(() => {
        setSpinning(false)
        setResultDialogOpen(true)
        void queryClient.invalidateQueries({
          queryKey: ACTIVITY_QUERY_KEYS.overview,
        })
        void queryClient.invalidateQueries({
          queryKey: ACTIVITY_QUERY_KEYS.selfRecords,
        })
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
      <div className='space-y-6'>
        <Skeleton className='h-24 w-full rounded-xl' />
        <div className='grid gap-6 lg:grid-cols-12'>
          <Skeleton className='h-[460px] rounded-xl lg:col-span-7' />
          <Skeleton className='h-[460px] rounded-xl lg:col-span-5' />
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
      <Card className='mx-auto max-w-lg'>
        <CardHeader className='text-center'>
          <CardTitle>{t('Activity Unavailable')}</CardTitle>
          <CardDescription>{errorMsg}</CardDescription>
        </CardHeader>
        <CardContent className='flex justify-center'>
          <Button render={<Link to='/' />} variant='outline'>
            {t('Back to Home')}
          </Button>
        </CardContent>
      </Card>
    )
  }

  const { config, prizes, draw_summary: summary } = overviewQuery.data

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
  const topupProgressPercent =
    topupEnabled && config.topup_threshold_quota > 0
      ? Math.min(
          100,
          Math.round(
            ((summary.topup_cumulative_quota % config.topup_threshold_quota) /
              config.topup_threshold_quota) *
              100
          )
        )
      : 0

  const topupCapped =
    config.topup_max_draws > 0 &&
    summary.topup_draws_awarded >= config.topup_max_draws

  return (
    <div className='space-y-8'>
      {/* Header banner */}
      <div className='via-background relative overflow-hidden rounded-2xl border bg-gradient-to-br from-amber-500/10 to-orange-500/10 p-6 sm:p-8'>
        <div className='flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between'>
          <div className='space-y-2'>
            <div className='flex flex-wrap items-center gap-2'>
              <PhaseBadge phase={livePhase} />
              <Badge variant='outline'>
                {t('Round {{round}}', { round: config.round_id })}
              </Badge>
              {countdownText && (
                <span className='text-muted-foreground inline-flex items-center gap-1.5 text-xs font-medium'>
                  <CalendarClock aria-hidden='true' className='size-3.5' />
                  {countdownText}
                </span>
              )}
            </div>
            <h1 className='text-foreground text-2xl font-bold tracking-tight sm:text-3xl'>
              {config.title || t('Lucky Wheel Activity')}
            </h1>
            {(config.start_time > 0 || config.end_time > 0) && (
              <p className='text-muted-foreground text-sm'>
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
          </div>
          <div className='bg-background/80 flex shrink-0 items-center gap-3 rounded-xl border px-5 py-3 shadow-xs backdrop-blur-xs'>
            <div className='flex size-10 items-center justify-center rounded-lg bg-amber-500/15 text-amber-600 dark:text-amber-400'>
              <Ticket aria-hidden='true' className='size-5' />
            </div>
            <div>
              <p className='text-muted-foreground text-xs'>
                {t('Available Spins')}
              </p>
              <p className='text-foreground text-2xl font-bold tabular-nums'>
                {summary.total_available_draws}
              </p>
            </div>
          </div>
        </div>
      </div>

      {livePhase !== 'active' && (
        <Alert>
          <AlertDescription>
            {livePhase === 'upcoming'
              ? t(
                  'This activity has not started yet. You can preview the prizes and rules below.'
                )
              : t(
                  'This activity has ended. You can still view your winning records and redeem codes below.'
                )}
          </AlertDescription>
        </Alert>
      )}

      {/* Main Wheel + Draw Chances / Earn Tasks */}
      <div className='grid items-start gap-6 lg:grid-cols-12'>
        <Card className='lg:col-span-7'>
          <CardContent className='flex flex-col items-center gap-5 pt-6 pb-8'>
            <LuckyWheel
              prizes={prizes}
              rotation={rotation}
              spinning={spinning}
              disabled={!canSpin}
              disabledLabel={spinDisabledLabel}
              onSpin={() => {
                if (!canSpin || spinning) return
                drawMutation.mutate()
              }}
            />
            <div className='flex flex-wrap items-center justify-center gap-3'>
              <Button
                type='button'
                size='lg'
                disabled={!canSpin || spinning}
                onClick={() => {
                  if (!canSpin || spinning) return
                  drawMutation.mutate()
                }}
                className='min-w-[180px] gap-2'
              >
                <Sparkles aria-hidden='true' className='size-4' />
                {spinning ? t('Spinning...') : t('Spin Now')}
              </Button>
              <span className='text-muted-foreground text-sm'>
                {t('Today Free: {{free}} · Bonus: {{bonus}}', {
                  free: summary.daily_free_remaining,
                  bonus: summary.bonus_draws,
                })}
              </span>
            </div>
          </CardContent>
        </Card>

        <div className='space-y-6 lg:col-span-5'>
          {/* Draw chances breakdown */}
          <Card>
            <CardHeader>
              <CardTitle className='text-base'>
                {t('My Draw Chances')}
              </CardTitle>
              <CardDescription>
                {t(
                  'Daily free spins are used first and refresh daily without rollover.'
                )}
              </CardDescription>
            </CardHeader>
            <CardContent className='grid grid-cols-2 gap-3'>
              <div className='bg-muted/30 rounded-xl border p-3.5'>
                <p className='text-muted-foreground text-xs'>
                  {t('Today Free Remaining')}
                </p>
                <p className='text-foreground mt-1 text-xl font-bold tabular-nums'>
                  {summary.daily_free_remaining}
                  <span className='text-muted-foreground ml-1 text-xs font-normal'>
                    / {summary.daily_free_total}
                  </span>
                </p>
              </div>
              <div className='bg-muted/30 rounded-xl border p-3.5'>
                <p className='text-muted-foreground text-xs'>
                  {t('Bonus Spins')}
                </p>
                <p className='text-foreground mt-1 text-xl font-bold tabular-nums'>
                  {summary.bonus_draws}
                </p>
              </div>
            </CardContent>
          </Card>

          {/* How to earn more spins */}
          <Card>
            <CardHeader>
              <CardTitle className='text-base'>
                {t('How to Earn Spins')}
              </CardTitle>
            </CardHeader>
            <CardContent className='space-y-4'>
              {config.daily_free_draws > 0 && (
                <div className='flex items-start gap-3 rounded-xl border p-3.5'>
                  <div className='flex size-9 shrink-0 items-center justify-center rounded-lg bg-amber-500/15 text-amber-600 dark:text-amber-400'>
                    <Gift aria-hidden='true' className='size-4' />
                  </div>
                  <div className='min-w-0 flex-1'>
                    <p className='text-sm font-medium'>
                      {t('Daily Free Spins')}
                    </p>
                    <p className='text-muted-foreground mt-0.5 text-xs'>
                      {t(
                        'Get {{count}} free spin(s) every day during the activity (valid today only).',
                        { count: config.daily_free_draws }
                      )}
                    </p>
                  </div>
                </div>
              )}

              {config.invite_reward_draws > 0 && (
                <div className='flex items-start gap-3 rounded-xl border p-3.5'>
                  <div className='flex size-9 shrink-0 items-center justify-center rounded-lg bg-blue-500/15 text-blue-600 dark:text-blue-400'>
                    <UserPlus aria-hidden='true' className='size-4' />
                  </div>
                  <div className='min-w-0 flex-1 space-y-2'>
                    <div>
                      <p className='text-sm font-medium'>
                        {t('Invite New Users')}
                      </p>
                      <p className='text-muted-foreground mt-0.5 text-xs'>
                        {config.invite_require_topup
                          ? t(
                              'Earn {{count}} spin(s) for each invited friend who registers and completes their first recharge.',
                              { count: config.invite_reward_draws }
                            )
                          : t(
                              'Earn {{count}} spin(s) for each new friend who registers with your invite link.',
                              { count: config.invite_reward_draws }
                            )}
                      </p>
                    </div>
                    <div className='flex items-center justify-between gap-2'>
                      <span className='text-muted-foreground text-xs'>
                        {config.invite_max_draws > 0
                          ? t('Earned {{earned}} / {{max}}', {
                              earned: summary.invite_draws_awarded,
                              max: config.invite_max_draws,
                            })
                          : t('Earned {{earned}}', {
                              earned: summary.invite_draws_awarded,
                            })}
                      </span>
                      <Button
                        render={<Link to='/invite' />}
                        size='sm'
                        variant='outline'
                      >
                        {t('Invite Now')}
                      </Button>
                    </div>
                  </div>
                </div>
              )}

              {topupEnabled && (
                <div className='flex items-start gap-3 rounded-xl border p-3.5'>
                  <div className='flex size-9 shrink-0 items-center justify-center rounded-lg bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'>
                    <Wallet aria-hidden='true' className='size-4' />
                  </div>
                  <div className='min-w-0 flex-1 space-y-2'>
                    <div>
                      <p className='text-sm font-medium'>
                        {t('Cumulative Recharge Bonus')}
                      </p>
                      <p className='text-muted-foreground mt-0.5 text-xs'>
                        {t(
                          'Earn {{count}} spin(s) for every {{amount}} recharged via online payment or redemption codes.',
                          {
                            count: config.topup_reward_draws,
                            amount: formatQuotaWithCurrency(
                              config.topup_threshold_quota
                            ),
                          }
                        )}
                      </p>
                    </div>
                    {!topupCapped && (
                      <div className='space-y-1'>
                        <Progress
                          value={topupProgressPercent}
                          className='h-1.5'
                        />
                        <p className='text-muted-foreground text-xs'>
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
                      <span className='text-muted-foreground text-xs'>
                        {config.topup_max_draws > 0
                          ? t('Earned {{earned}} / {{max}}', {
                              earned: summary.topup_draws_awarded,
                              max: config.topup_max_draws,
                            })
                          : t('Earned {{earned}}', {
                              earned: summary.topup_draws_awarded,
                            })}
                      </span>
                      <Button
                        render={<Link to='/wallet' />}
                        size='sm'
                        variant='outline'
                      >
                        {t('Recharge')}
                      </Button>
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
            </CardContent>
          </Card>
        </div>
      </div>

      {/* Prize Pool Showcase with Remaining Stock */}
      <Card>
        <CardHeader>
          <CardTitle className='flex items-center gap-2'>
            <Coins aria-hidden='true' className='size-5 text-amber-500' />
            {t('Prize Pool')}
          </CardTitle>
          <CardDescription>
            {t(
              'All prizes, drop rates, and real-time remaining stock for the current activity.'
            )}
          </CardDescription>
        </CardHeader>
        <CardContent>
          {prizes.length === 0 ? (
            <p className='text-muted-foreground py-6 text-center text-sm'>
              {t('No prizes configured yet.')}
            </p>
          ) : (
            <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-3'>
              {prizes.map((prize) => (
                <div
                  key={prize.id}
                  className='bg-card flex items-start gap-3.5 rounded-xl border p-4 transition-shadow hover:shadow-xs'
                >
                  <PrizeImage
                    imageId={prize.image_id}
                    name={prize.name}
                    type={prize.type}
                    className='size-14 rounded-xl'
                  />
                  <div className='min-w-0 flex-1 space-y-1.5'>
                    <div className='flex items-start justify-between gap-2'>
                      <p className='truncate font-semibold'>{prize.name}</p>
                      <span className='text-muted-foreground shrink-0 text-xs font-medium tabular-nums'>
                        {prize.probability.toFixed(2)}%
                      </span>
                    </div>
                    {prize.description && (
                      <p className='text-muted-foreground line-clamp-2 text-xs'>
                        {prize.description}
                      </p>
                    )}
                    <div className='flex flex-wrap items-center gap-2 pt-0.5'>
                      <PrizeTypeBadge prize={prize} />
                      <PrizeStockLabel prize={prize} />
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      {/* Activity Rules Markdown */}
      {config.rules_markdown.trim() !== '' && (
        <Card>
          <CardHeader>
            <CardTitle>{t('Activity Rules')}</CardTitle>
          </CardHeader>
          <CardContent>
            <Markdown>{config.rules_markdown}</Markdown>
          </CardContent>
        </Card>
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
      <ActivitySkinShell>
        <ActivityPageContent />
      </ActivitySkinShell>
    </UiSkinProvider>
  )
}
