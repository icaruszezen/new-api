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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { RotateCcw, Save } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { DateTimePicker } from '@/components/datetime-picker'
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
import { Markdown } from '@/components/ui/markdown'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import {
  extractActivityErrorMessage,
  resetAdminActivityRound,
  updateAdminActivityConfig,
} from '@/features/activity/api'
import { ACTIVITY_QUERY_KEYS } from '@/features/activity/constants'
import type { ActivityConfig, ActivityPhase } from '@/features/activity/types'
import { formatQuotaWithCurrency } from '@/lib/currency'

type ConfigSettingsTabProps = {
  config: ActivityConfig
  phase: ActivityPhase
}

export function ConfigSettingsTab(props: ConfigSettingsTabProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const [visible, setVisible] = useState(props.config.visible)
  const [title, setTitle] = useState(
    props.config.title.trim() || props.config.menu_title.trim()
  )
  const [rulesMarkdown, setRulesMarkdown] = useState(
    props.config.rules_markdown
  )
  const [startDate, setStartDate] = useState<Date | undefined>(
    props.config.start_time > 0
      ? new Date(props.config.start_time * 1000)
      : undefined
  )
  const [endDate, setEndDate] = useState<Date | undefined>(
    props.config.end_time > 0
      ? new Date(props.config.end_time * 1000)
      : undefined
  )
  const [dailyFreeDraws, setDailyFreeDraws] = useState(
    String(props.config.daily_free_draws)
  )
  const [freeDrawRequireEmail, setFreeDrawRequireEmail] = useState(
    Boolean(props.config.free_draw_require_email)
  )
  const [freeDrawMinAccountDays, setFreeDrawMinAccountDays] = useState(
    String(props.config.free_draw_min_account_days ?? 0)
  )
  const [freeDrawMinTopupQuota, setFreeDrawMinTopupQuota] = useState(
    String(props.config.free_draw_min_topup_quota ?? 0)
  )
  const [inviteRewardDraws, setInviteRewardDraws] = useState(
    String(props.config.invite_reward_draws)
  )
  const [inviteRequireTopup, setInviteRequireTopup] = useState(
    props.config.invite_require_topup
  )
  const [inviteTopupMinQuota, setInviteTopupMinQuota] = useState(
    String(props.config.invite_topup_min_quota ?? 0)
  )
  const [inviteMaxDraws, setInviteMaxDraws] = useState(
    String(props.config.invite_max_draws)
  )
  const [topupThresholdQuota, setTopupThresholdQuota] = useState(
    String(props.config.topup_threshold_quota)
  )
  const [topupRewardDraws, setTopupRewardDraws] = useState(
    String(props.config.topup_reward_draws)
  )
  const [topupMaxDraws, setTopupMaxDraws] = useState(
    String(props.config.topup_max_draws)
  )
  const [countRedemptionAsTopup, setCountRedemptionAsTopup] = useState(
    Boolean(props.config.count_redemption_as_topup)
  )
  const [resetDialogOpen, setResetDialogOpen] = useState(false)
  const [resetRestoreStock, setResetRestoreStock] = useState(false)

  useEffect(() => {
    setVisible(props.config.visible)
    setTitle(props.config.title.trim() || props.config.menu_title.trim())
    setRulesMarkdown(props.config.rules_markdown)
    setStartDate(
      props.config.start_time > 0
        ? new Date(props.config.start_time * 1000)
        : undefined
    )
    setEndDate(
      props.config.end_time > 0
        ? new Date(props.config.end_time * 1000)
        : undefined
    )
    setDailyFreeDraws(String(props.config.daily_free_draws))
    setFreeDrawRequireEmail(Boolean(props.config.free_draw_require_email))
    setFreeDrawMinAccountDays(
      String(props.config.free_draw_min_account_days ?? 0)
    )
    setFreeDrawMinTopupQuota(
      String(props.config.free_draw_min_topup_quota ?? 0)
    )
    setInviteRewardDraws(String(props.config.invite_reward_draws))
    setInviteRequireTopup(props.config.invite_require_topup)
    setInviteTopupMinQuota(String(props.config.invite_topup_min_quota ?? 0))
    setInviteMaxDraws(String(props.config.invite_max_draws))
    setTopupThresholdQuota(String(props.config.topup_threshold_quota))
    setTopupRewardDraws(String(props.config.topup_reward_draws))
    setTopupMaxDraws(String(props.config.topup_max_draws))
    setCountRedemptionAsTopup(Boolean(props.config.count_redemption_as_topup))
  }, [props.config])

  const saveMutation = useMutation({
    mutationFn: updateAdminActivityConfig,
    onSuccess: (saved) => {
      toast.success(t('Activity settings saved'))
      const syncedTitle = saved.title.trim() || saved.menu_title.trim()
      queryClient.setQueryData(
        ['status'],
        (prev: Record<string, unknown> | null | undefined) => {
          if (!prev) return prev
          const next = {
            ...prev,
            activity_visible: saved.visible,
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
      void queryClient.invalidateQueries({
        queryKey: ACTIVITY_QUERY_KEYS.adminConfig,
      })
      void queryClient.invalidateQueries({
        queryKey: ACTIVITY_QUERY_KEYS.overview,
      })
      void queryClient.invalidateQueries({ queryKey: ['status'] })
    },
    onError: (err) => {
      toast.error(
        extractActivityErrorMessage(err, t('Failed to save activity settings'))
      )
    },
  })

  const resetMutation = useMutation({
    mutationFn: (restoreStock: boolean) =>
      resetAdminActivityRound({ restore_stock: restoreStock }),
    onSuccess: (updated) => {
      toast.success(
        t('Started new activity round #{{round}}', { round: updated.round_id })
      )
      setResetDialogOpen(false)
      setResetRestoreStock(false)
      void queryClient.invalidateQueries({
        queryKey: ACTIVITY_QUERY_KEYS.adminConfig,
      })
      void queryClient.invalidateQueries({
        queryKey: ACTIVITY_QUERY_KEYS.overview,
      })
    },
    onError: (err) => {
      toast.error(extractActivityErrorMessage(err, t('Failed to reset round')))
    },
  })

  const parsedThreshold = Math.max(
    0,
    Math.floor(Number(topupThresholdQuota) || 0)
  )
  const parsedFreeMinTopup = Math.max(
    0,
    Math.floor(Number(freeDrawMinTopupQuota) || 0)
  )
  const parsedInviteMinTopup = Math.max(
    0,
    Math.floor(Number(inviteTopupMinQuota) || 0)
  )

  const handleSave = (e: React.FormEvent) => {
    e.preventDefault()
    const startTs = startDate ? Math.floor(startDate.getTime() / 1000) : 0
    const endTs = endDate ? Math.floor(endDate.getTime() / 1000) : 0
    if (startTs > 0 && endTs > 0 && endTs <= startTs) {
      toast.error(t('End time must be later than start time'))
      return
    }
    const syncedTitle = title.trim()
    saveMutation.mutate({
      visible,
      menu_title: syncedTitle,
      title: syncedTitle,
      rules_markdown: rulesMarkdown,
      start_time: startTs,
      end_time: endTs,
      daily_free_draws: Math.max(0, Math.floor(Number(dailyFreeDraws) || 0)),
      free_draw_require_email: freeDrawRequireEmail,
      free_draw_min_account_days: Math.max(
        0,
        Math.floor(Number(freeDrawMinAccountDays) || 0)
      ),
      free_draw_min_topup_quota: parsedFreeMinTopup,
      invite_reward_draws: Math.max(
        0,
        Math.floor(Number(inviteRewardDraws) || 0)
      ),
      invite_require_topup: inviteRequireTopup,
      invite_topup_min_quota: parsedInviteMinTopup,
      invite_max_draws: Math.max(0, Math.floor(Number(inviteMaxDraws) || 0)),
      topup_threshold_quota: parsedThreshold,
      topup_reward_draws: Math.max(
        0,
        Math.floor(Number(topupRewardDraws) || 0)
      ),
      topup_max_draws: Math.max(0, Math.floor(Number(topupMaxDraws) || 0)),
      count_redemption_as_topup: countRedemptionAsTopup,
    })
  }

  return (
    <form onSubmit={handleSave} className='space-y-6'>
      {/* Basic visibility, branding, and schedule */}
      <Card>
        <CardHeader>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <div>
              <CardTitle className='text-base'>
                {t('Basic Settings & Schedule')}
              </CardTitle>
              <CardDescription>
                {t(
                  'Configure top navigation entry visibility, activity title, schedule window, and rules.'
                )}
              </CardDescription>
            </div>
            <Badge variant='outline'>
              {t('Current Round: #{{round}}', { round: props.config.round_id })}
            </Badge>
          </div>
        </CardHeader>
        <CardContent className='space-y-5'>
          <div className='flex items-center justify-between rounded-xl border p-4'>
            <div className='space-y-0.5'>
              <Label htmlFor='activity-visible-switch' className='text-sm'>
                {t('Show Activity Entry in Top Navigation')}
              </Label>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'When enabled, the activity menu appears in the top bar (login required to access). Requires a valid 100% prize pool.'
                )}
              </p>
            </div>
            <Switch
              id='activity-visible-switch'
              checked={visible}
              onCheckedChange={setVisible}
            />
          </div>

          <div className='space-y-1.5'>
            <Label htmlFor='activity-page-title'>{t('Activity Title')}</Label>
            <Input
              id='activity-page-title'
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder={t('e.g. Spring Lucky Wheel')}
              maxLength={64}
            />
            <p className='text-muted-foreground text-xs'>
              {t(
                'Automatically synced with the top navigation menu bar. Leave empty to use the default title.'
              )}
            </p>
          </div>

          <div className='grid gap-4 sm:grid-cols-2'>
            <div className='space-y-1.5'>
              <Label>{t('Start Time')}</Label>
              <div className='flex items-center gap-2'>
                <DateTimePicker
                  value={startDate}
                  onChange={setStartDate}
                  placeholder={t('Select start time (optional)')}
                  className='flex-1'
                />
                {startDate && (
                  <Button
                    type='button'
                    size='sm'
                    variant='ghost'
                    onClick={() => setStartDate(undefined)}
                  >
                    {t('Clear')}
                  </Button>
                )}
              </div>
            </div>
            <div className='space-y-1.5'>
              <Label>{t('End Time')}</Label>
              <div className='flex items-center gap-2'>
                <DateTimePicker
                  value={endDate}
                  onChange={setEndDate}
                  placeholder={t('Select end time (optional)')}
                  className='flex-1'
                />
                {endDate && (
                  <Button
                    type='button'
                    size='sm'
                    variant='ghost'
                    onClick={() => setEndDate(undefined)}
                  >
                    {t('Clear')}
                  </Button>
                )}
              </div>
            </div>
          </div>

          <div className='space-y-2'>
            <Label htmlFor='activity-rules-md'>
              {t('Activity Rules (Markdown)')}
            </Label>
            <Tabs defaultValue='edit'>
              <TabsList>
                <TabsTrigger value='edit'>{t('Edit')}</TabsTrigger>
                <TabsTrigger value='preview'>{t('Preview')}</TabsTrigger>
              </TabsList>
              <TabsContent value='edit'>
                <Textarea
                  id='activity-rules-md'
                  rows={6}
                  value={rulesMarkdown}
                  onChange={(e) => setRulesMarkdown(e.target.value)}
                  placeholder={t(
                    'Write activity instructions, prize claiming details, and terms in Markdown...'
                  )}
                />
              </TabsContent>
              <TabsContent value='preview'>
                <div className='min-h-[140px] rounded-lg border p-4'>
                  {rulesMarkdown.trim() ? (
                    <Markdown>{rulesMarkdown}</Markdown>
                  ) : (
                    <p className='text-muted-foreground text-sm'>
                      {t('Nothing to preview.')}
                    </p>
                  )}
                </div>
              </TabsContent>
            </Tabs>
          </div>
        </CardContent>
      </Card>

      {/* Draw Chance Acquisition Rules */}
      <Card>
        <CardHeader>
          <CardTitle className='text-base'>{t('Draw Chance Rules')}</CardTitle>
          <CardDescription>
            {t(
              'Set how users earn spin chances during the active campaign window. Set 0 to disable a rule or remove a cap.'
            )}
          </CardDescription>
        </CardHeader>
        <CardContent className='space-y-6'>
          {/* Daily Free & Anti-Abuse Gates */}
          <div className='space-y-4 rounded-xl border p-4'>
            <div className='space-y-2'>
              <Label htmlFor='activity-daily-free'>
                {t('Daily Free Spins (non-cumulative)')}
              </Label>
              <Input
                id='activity-daily-free'
                type='number'
                min={0}
                max={1000}
                value={dailyFreeDraws}
                onChange={(e) => setDailyFreeDraws(e.target.value)}
                className='max-w-xs'
              />
            </div>

            <div className='grid gap-4 border-t pt-3 sm:grid-cols-2'>
              <div className='space-y-1.5'>
                <Label htmlFor='activity-free-min-days'>
                  {t('Min Account Age for Free Spins (Days, 0 = no limit)')}
                </Label>
                <Input
                  id='activity-free-min-days'
                  type='number'
                  min={0}
                  max={3650}
                  value={freeDrawMinAccountDays}
                  onChange={(e) => setFreeDrawMinAccountDays(e.target.value)}
                />
              </div>
              <div className='space-y-1.5'>
                <Label htmlFor='activity-free-min-topup'>
                  {t('Min Historical Recharge for Free Spins (Quota)')}
                </Label>
                <Input
                  id='activity-free-min-topup'
                  type='number'
                  min={0}
                  value={freeDrawMinTopupQuota}
                  onChange={(e) => setFreeDrawMinTopupQuota(e.target.value)}
                />
                <p className='text-muted-foreground text-xs'>
                  {parsedFreeMinTopup > 0
                    ? t('Equivalent: {{amount}}', {
                        amount: formatQuotaWithCurrency(parsedFreeMinTopup),
                      })
                    : t('No minimum recharge required when 0')}
                </p>
              </div>
            </div>

            <div className='flex items-center justify-between pt-1'>
              <div className='space-y-0.5'>
                <Label htmlFor='activity-free-require-email'>
                  {t('Require Bound Email for Daily Free Spins')}
                </Label>
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'Only users with a bound email address can claim daily free spins.'
                  )}
                </p>
              </div>
              <Switch
                id='activity-free-require-email'
                checked={freeDrawRequireEmail}
                onCheckedChange={setFreeDrawRequireEmail}
              />
            </div>
          </div>

          {/* Invite */}
          <div className='space-y-3 rounded-xl border p-4'>
            <p className='text-sm font-medium'>{t('Invite New Users')}</p>
            <div className='grid gap-4 sm:grid-cols-2'>
              <div className='space-y-1.5'>
                <Label htmlFor='activity-invite-draws'>
                  {t('Spins per Qualified Invitee')}
                </Label>
                <Input
                  id='activity-invite-draws'
                  type='number'
                  min={0}
                  max={1000}
                  value={inviteRewardDraws}
                  onChange={(e) => setInviteRewardDraws(e.target.value)}
                />
              </div>
              <div className='space-y-1.5'>
                <Label htmlFor='activity-invite-max'>
                  {t('Max Invite Spins per User (0 = unlimited)')}
                </Label>
                <Input
                  id='activity-invite-max'
                  type='number'
                  min={0}
                  max={100000}
                  value={inviteMaxDraws}
                  onChange={(e) => setInviteMaxDraws(e.target.value)}
                />
              </div>
            </div>
            <div className='flex items-center justify-between pt-1'>
              <div className='space-y-0.5'>
                <Label htmlFor='activity-invite-require-topup'>
                  {t('Require Invitee First Recharge')}
                </Label>
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'When enabled, invite spins are awarded only after the invited user reaches the qualifying recharge threshold.'
                  )}
                </p>
              </div>
              <Switch
                id='activity-invite-require-topup'
                checked={inviteRequireTopup}
                onCheckedChange={setInviteRequireTopup}
              />
            </div>
            {inviteRequireTopup && (
              <div className='space-y-1.5 border-t pt-3'>
                <Label htmlFor='activity-invite-min-topup'>
                  {t('Invitee Min Recharge Threshold (Quota, 0 = any amount)')}
                </Label>
                <Input
                  id='activity-invite-min-topup'
                  type='number'
                  min={0}
                  value={inviteTopupMinQuota}
                  onChange={(e) => setInviteTopupMinQuota(e.target.value)}
                  className='max-w-xs'
                />
                <p className='text-muted-foreground text-xs'>
                  {parsedInviteMinTopup > 0
                    ? t('Equivalent: {{amount}}', {
                        amount: formatQuotaWithCurrency(parsedInviteMinTopup),
                      })
                    : t('Any qualifying recharge triggers the invite reward')}
                </p>
              </div>
            )}
          </div>

          {/* Cumulative Recharge */}
          <div className='space-y-3 rounded-xl border p-4'>
            <div>
              <p className='text-sm font-medium'>
                {t('Cumulative Recharge Bonus')}
              </p>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Counts qualifying recharges during the active window using incremental progress so mid-round threshold updates never trigger retroactive spikes.'
                )}
              </p>
            </div>
            <div className='grid gap-4 sm:grid-cols-3'>
              <div className='space-y-1.5'>
                <Label htmlFor='activity-topup-threshold'>
                  {t('Recharge Threshold (Quota)')}
                </Label>
                <Input
                  id='activity-topup-threshold'
                  type='number'
                  min={0}
                  value={topupThresholdQuota}
                  onChange={(e) => setTopupThresholdQuota(e.target.value)}
                />
                <p className='text-muted-foreground text-xs'>
                  {parsedThreshold > 0
                    ? t('Equivalent: {{amount}}', {
                        amount: formatQuotaWithCurrency(parsedThreshold),
                      })
                    : t('Disabled when 0')}
                </p>
              </div>
              <div className='space-y-1.5'>
                <Label htmlFor='activity-topup-draws'>
                  {t('Spins per Threshold')}
                </Label>
                <Input
                  id='activity-topup-draws'
                  type='number'
                  min={0}
                  max={1000}
                  value={topupRewardDraws}
                  onChange={(e) => setTopupRewardDraws(e.target.value)}
                />
              </div>
              <div className='space-y-1.5'>
                <Label htmlFor='activity-topup-max'>
                  {t('Max Recharge Spins per User (0 = unlimited)')}
                </Label>
                <Input
                  id='activity-topup-max'
                  type='number'
                  min={0}
                  max={100000}
                  value={topupMaxDraws}
                  onChange={(e) => setTopupMaxDraws(e.target.value)}
                />
              </div>
            </div>
            <div className='flex items-center justify-between border-t pt-3'>
              <div className='space-y-0.5'>
                <Label htmlFor='activity-count-redemption'>
                  {t('Count Redemption Codes as Activity Recharge')}
                </Label>
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'Disabled by default to prevent promotional redemption codes from farming spins. Enable only if redemption codes represent paid recharges.'
                  )}
                </p>
              </div>
              <Switch
                id='activity-count-redemption'
                checked={countRedemptionAsTopup}
                onCheckedChange={setCountRedemptionAsTopup}
              />
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Actions & Round Reset */}
      <div className='flex flex-wrap items-center justify-between gap-3'>
        <Button
          type='button'
          variant='outline'
          className='text-destructive hover:text-destructive gap-1.5'
          onClick={() => setResetDialogOpen(true)}
        >
          <RotateCcw aria-hidden='true' className='size-4' />
          {t('Start New Round / Reset Stats')}
        </Button>

        <Button
          type='submit'
          disabled={saveMutation.isPending}
          className='gap-1.5'
        >
          <Save aria-hidden='true' className='size-4' />
          {t('Save Activity Settings')}
        </Button>
      </div>

      <ConfirmDialog
        open={resetDialogOpen}
        onOpenChange={(open) => {
          setResetDialogOpen(open)
          if (!open) {
            setResetRestoreStock(false)
          }
        }}
        destructive
        title={t('Start a New Activity Round?')}
        desc={t(
          'This increments the activity round to #{{nextRound}}, resetting all users’ cumulative recharge progress, invite spin caps, and unused bonus spins for the new round. Daily free spins remain limited once per calendar day, and historical winning records and redeem codes will be preserved.',
          { nextRound: props.config.round_id + 1 }
        )}
        confirmText={t('Start New Round')}
        isLoading={resetMutation.isPending}
        handleConfirm={() => resetMutation.mutate(resetRestoreStock)}
      >
        <div className='flex items-center justify-between gap-3 rounded-lg border p-3'>
          <div className='space-y-0.5'>
            <Label htmlFor='activity-reset-restore-stock' className='text-sm'>
              {t('Also restore limited-stock prizes to full stock')}
            </Label>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Off by default to prevent accidental restocking. Enable to reset remaining stock to total stock.'
              )}
            </p>
          </div>
          <Switch
            id='activity-reset-restore-stock'
            checked={resetRestoreStock}
            onCheckedChange={setResetRestoreStock}
          />
        </div>
      </ConfirmDialog>
    </form>
  )
}
