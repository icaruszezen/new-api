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
import { Link } from '@tanstack/react-router'
import {
  AlertTriangle,
  CheckCircle2,
  KeyRound,
  Loader2,
  PlugZap,
  RefreshCw,
  Save,
  ShieldCheck,
  XCircle,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { StatusBadge } from '@/components/status-badge'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import { handleServerError } from '@/lib/handle-server-error'

import {
  odConfigQueryKeys,
  syncODManagedChannel,
  testODConfig,
  updateODConfig,
  type ODConfigView,
  type ODSyncResult,
  type ODTestConfigResponse,
} from '../api'

interface ConnectionTabProps {
  config: ODConfigView
}

export function ConnectionTab(props: ConnectionTabProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const [enabled, setEnabled] = useState(props.config.enabled)
  const [baseUrl, setBaseUrl] = useState(
    props.config.base_url || 'https://amr-link.open-design.ai'
  )
  const [apiKeys, setApiKeys] = useState('')
  const [keyMode, setKeyMode] = useState<'replace' | 'append'>('replace')
  const [proxy, setProxy] = useState(props.config.proxy || '')
  const [priority, setPriority] = useState(
    String(props.config.channel_priority ?? 0)
  )
  const [weight, setWeight] = useState(String(props.config.channel_weight ?? 0))
  const [driftEnabled, setDriftEnabled] = useState(
    props.config.drift_check_enabled
  )
  const [driftInterval, setDriftInterval] = useState(
    String(props.config.drift_check_interval_min || 360)
  )
  const [driftThreshold, setDriftThreshold] = useState(
    String(props.config.drift_threshold_pct || 1.0)
  )
  const [testResult, setTestResult] = useState<ODTestConfigResponse | null>(
    null
  )
  const [lastSync, setLastSync] = useState<ODSyncResult | null>(null)

  const configSyncKey = [
    props.config.enabled,
    props.config.base_url,
    props.config.proxy,
    props.config.channel_priority,
    props.config.channel_weight,
    props.config.drift_check_enabled,
    props.config.drift_check_interval_min,
    props.config.drift_threshold_pct,
  ].join('|')
  useEffect(() => {
    setEnabled(props.config.enabled)
    setBaseUrl(props.config.base_url || 'https://amr-link.open-design.ai')
    setProxy(props.config.proxy || '')
    setPriority(String(props.config.channel_priority ?? 0))
    setWeight(String(props.config.channel_weight ?? 0))
    setDriftEnabled(props.config.drift_check_enabled)
    setDriftInterval(String(props.config.drift_check_interval_min || 360))
    setDriftThreshold(String(props.config.drift_threshold_pct || 1.0))
    // Sync draft fields only when persisted config actually updates so background
    // React Query refetches do not overwrite unsaved user edits.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [configSyncKey])

  const saveMutation = useMutation({
    mutationFn: (payload: Parameters<typeof updateODConfig>[0]) =>
      updateODConfig(payload),
    onSuccess: (res) => {
      if (!res.success || !res.data) {
        toast.error(res.message || t('Failed to save'))
        return
      }
      setApiKeys('')
      setLastSync(res.data.sync)
      toast.success(t('OD Hub configuration saved and synced'))
      void queryClient.invalidateQueries({ queryKey: odConfigQueryKeys.all })
    },
    onError: handleServerError,
  })

  const handleSave = () => {
    const trimmedInterval = driftInterval.trim()
    const parsedInterval =
      trimmedInterval === '' ? Number.NaN : Number(trimmedInterval)
    if (
      !Number.isInteger(parsedInterval) ||
      parsedInterval < 30 ||
      parsedInterval > 10080
    ) {
      toast.error(t('Check interval must be between 30 and 10080 minutes'))
      return
    }
    const trimmedThreshold = driftThreshold.trim()
    const parsedThreshold =
      trimmedThreshold === '' ? Number.NaN : Number(trimmedThreshold)
    if (
      !Number.isFinite(parsedThreshold) ||
      parsedThreshold <= 0 ||
      parsedThreshold > 1000
    ) {
      toast.error(
        t('Drift alert threshold must be greater than 0 and at most 1000%')
      )
      return
    }
    const trimmedPriority = priority.trim()
    const parsedPriority = trimmedPriority === '' ? 0 : Number(trimmedPriority)
    if (!Number.isSafeInteger(parsedPriority)) {
      toast.error(t('Priority must be an integer'))
      return
    }
    const trimmedWeight = weight.trim()
    const parsedWeight = trimmedWeight === '' ? 0 : Number(trimmedWeight)
    if (
      !Number.isInteger(parsedWeight) ||
      parsedWeight < 0 ||
      parsedWeight > 100000
    ) {
      toast.error(t('Channel weight must be an integer between 0 and 100000'))
      return
    }
    saveMutation.mutate({
      enabled,
      base_url: baseUrl.trim(),
      api_keys: apiKeys.trim() ? apiKeys : undefined,
      key_mode: keyMode,
      proxy: proxy.trim(),
      channel_priority: parsedPriority,
      channel_weight: parsedWeight,
      drift_check_enabled: driftEnabled,
      drift_check_interval_min: parsedInterval,
      drift_threshold_pct: parsedThreshold,
    })
  }

  const resetKeysMutation = useMutation({
    mutationFn: () => updateODConfig({ reset_key_status: true }),
    onSuccess: (res) => {
      if (!res.success || !res.data) {
        toast.error(res.message || t('Failed to reset key statuses'))
        return
      }
      setLastSync(res.data.sync)
      toast.success(t('All disabled pool keys have been re-enabled'))
      void queryClient.invalidateQueries({ queryKey: odConfigQueryKeys.all })
    },
    onError: handleServerError,
  })

  const testMutation = useMutation({
    mutationFn: () =>
      testODConfig({
        base_url: baseUrl.trim(),
        api_keys: apiKeys.trim() || undefined,
        proxy: proxy.trim(),
      }),
    onSuccess: (res) => {
      if (!res.success || !res.data) {
        toast.error(res.message || t('Connectivity test failed'))
        return
      }
      setTestResult(res.data)
      if (res.data.failed === 0) {
        toast.success(
          t('All {{count}} key(s) passed connectivity test', {
            count: res.data.ok,
          })
        )
      } else {
        toast.warning(
          t('{{ok}} key(s) passed, {{failed}} failed', {
            ok: res.data.ok,
            failed: res.data.failed,
          })
        )
      }
    },
    onError: handleServerError,
  })

  const syncMutation = useMutation({
    mutationFn: syncODManagedChannel,
    onSuccess: (res) => {
      if (!res.success || !res.data) {
        toast.error(res.message || t('Sync failed'))
        return
      }
      setLastSync(res.data)
      toast.success(t('Managed channel synchronized'))
      void queryClient.invalidateQueries({ queryKey: odConfigQueryKeys.all })
    },
    onError: handleServerError,
  })

  return (
    <div className='space-y-4'>
      <Card>
        <CardHeader>
          <div className='flex flex-wrap items-center justify-between gap-3'>
            <div>
              <CardTitle className='text-base'>
                {t('OpenDesign Upstream Connection')}
              </CardTitle>
              <CardDescription>
                {t(
                  'Configure your OpenDesign endpoint and API key pool. OD Hub automatically manages one locked OpenDesign channel for routing.'
                )}
              </CardDescription>
            </div>
            <div className='flex items-center gap-2'>
              <Label htmlFor='od-hub-enabled' className='text-sm font-medium'>
                {t('Enable OD Hub')}
              </Label>
              <Switch
                id='od-hub-enabled'
                checked={enabled}
                onCheckedChange={(checked) => setEnabled(Boolean(checked))}
              />
            </div>
          </div>
        </CardHeader>
        <CardContent className='space-y-4'>
          <div className='grid gap-4 md:grid-cols-2'>
            <div className='space-y-2'>
              <Label htmlFor='od-base-url'>{t('Upstream Base URL')}</Label>
              <Input
                id='od-base-url'
                value={baseUrl}
                onChange={(e) => setBaseUrl(e.target.value)}
                placeholder='https://amr-link.open-design.ai'
              />
            </div>
            <div className='space-y-2'>
              <Label htmlFor='od-proxy'>{t('Proxy URL (Optional)')}</Label>
              <Input
                id='od-proxy'
                value={proxy}
                onChange={(e) => setProxy(e.target.value)}
                placeholder='http://127.0.0.1:7890'
              />
            </div>
          </div>

          <div className='space-y-2'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <Label htmlFor='od-api-keys'>
                {t('OpenDesign API Key Pool (one key per line)')}
              </Label>
              <div className='flex items-center gap-1'>
                <Button
                  type='button'
                  size='sm'
                  variant={keyMode === 'replace' ? 'default' : 'outline'}
                  onClick={() => setKeyMode('replace')}
                >
                  {t('Replace Keys')}
                </Button>
                <Button
                  type='button'
                  size='sm'
                  variant={keyMode === 'append' ? 'default' : 'outline'}
                  onClick={() => setKeyMode('append')}
                >
                  {t('Append Keys')}
                </Button>
              </div>
            </div>
            <Textarea
              id='od-api-keys'
              rows={3}
              value={apiKeys}
              onChange={(e) => setApiKeys(e.target.value)}
              placeholder={t(
                'Leave blank to keep existing keys, or enter one sk-amr-... key per line'
              )}
              className='font-mono text-xs'
            />
            {props.config.masked_keys.length > 0 && (
              <div className='flex flex-wrap items-center gap-1.5 pt-1'>
                <span className='text-muted-foreground flex items-center gap-1 text-xs'>
                  <KeyRound className='h-3.5 w-3.5' />
                  {t('Saved keys ({{count}}):', {
                    count: props.config.key_count,
                  })}
                </span>
                {(() => {
                  const counts = new Map<string, number>()
                  return props.config.masked_keys.map((masked) => {
                    const occurrence = (counts.get(masked) ?? 0) + 1
                    counts.set(masked, occurrence)
                    return (
                      <Badge
                        key={`${masked}#${occurrence}`}
                        variant='secondary'
                        className='font-mono text-xs'
                      >
                        {masked}
                      </Badge>
                    )
                  })
                })()}
                {(props.config.disabled_key_count ?? 0) > 0 && (
                  <Button
                    type='button'
                    size='sm'
                    variant='outline'
                    disabled={resetKeysMutation.isPending}
                    onClick={() => resetKeysMutation.mutate()}
                    className='h-6 px-2 text-xs'
                  >
                    {t('Re-enable {{count}} disabled key(s)', {
                      count: props.config.disabled_key_count,
                    })}
                  </Button>
                )}
              </div>
            )}
          </div>

          <div className='grid gap-4 sm:grid-cols-2'>
            <div className='space-y-2'>
              <Label htmlFor='od-priority'>{t('Channel Priority')}</Label>
              <Input
                id='od-priority'
                type='number'
                value={priority}
                onChange={(e) => setPriority(e.target.value)}
              />
            </div>
            <div className='space-y-2'>
              <Label htmlFor='od-weight'>{t('Channel Weight')}</Label>
              <Input
                id='od-weight'
                type='number'
                min={0}
                max={100000}
                value={weight}
                onChange={(e) => setWeight(e.target.value)}
              />
            </div>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <div className='flex flex-wrap items-center justify-between gap-3'>
            <div>
              <CardTitle className='text-base'>
                {t('Scheduled Upstream Price Drift Inspection')}
              </CardTitle>
              <CardDescription>
                {t(
                  'Periodically probes live OpenDesign pricing and alerts you when upstream rates change. Site prices are never modified automatically.'
                )}
              </CardDescription>
            </div>
            <div className='flex items-center gap-2'>
              <Label htmlFor='od-drift-enabled' className='text-sm font-medium'>
                {t('Enable Drift Alerts')}
              </Label>
              <Switch
                id='od-drift-enabled'
                checked={driftEnabled}
                onCheckedChange={(checked) => setDriftEnabled(Boolean(checked))}
              />
            </div>
          </div>
        </CardHeader>
        <CardContent>
          <div className='grid gap-4 sm:grid-cols-2'>
            <div className='space-y-2'>
              <Label htmlFor='od-drift-interval'>
                {t('Check Interval (minutes)')}
              </Label>
              <Input
                id='od-drift-interval'
                type='number'
                min={30}
                max={10080}
                value={driftInterval}
                onChange={(e) => setDriftInterval(e.target.value)}
              />
            </div>
            <div className='space-y-2'>
              <Label htmlFor='od-drift-threshold'>
                {t('Drift Alert Threshold (%)')}
              </Label>
              <Input
                id='od-drift-threshold'
                type='number'
                step='0.1'
                min={0.1}
                max={1000}
                value={driftThreshold}
                onChange={(e) => setDriftThreshold(e.target.value)}
              />
            </div>
          </div>
        </CardContent>
      </Card>

      <div className='flex flex-wrap items-center gap-2'>
        <Button
          type='button'
          onClick={handleSave}
          disabled={saveMutation.isPending}
        >
          {saveMutation.isPending ? (
            <Loader2 className='mr-1.5 h-4 w-4 animate-spin' />
          ) : (
            <Save className='mr-1.5 h-4 w-4' />
          )}
          {t('Save & Sync Managed Channel')}
        </Button>

        <Button
          type='button'
          variant='outline'
          onClick={() => testMutation.mutate()}
          disabled={testMutation.isPending}
        >
          {testMutation.isPending ? (
            <Loader2 className='mr-1.5 h-4 w-4 animate-spin' />
          ) : (
            <PlugZap className='mr-1.5 h-4 w-4' />
          )}
          {t('Test Keys')}
        </Button>

        <Button
          type='button'
          variant='outline'
          onClick={() => syncMutation.mutate()}
          disabled={syncMutation.isPending}
        >
          {syncMutation.isPending ? (
            <Loader2 className='mr-1.5 h-4 w-4 animate-spin' />
          ) : (
            <RefreshCw className='mr-1.5 h-4 w-4' />
          )}
          {t('Force Resync')}
        </Button>
      </div>

      {lastSync && (
        <Alert>
          <ShieldCheck className='h-4 w-4' />
          <AlertDescription className='flex flex-wrap items-center gap-x-4 gap-y-1 text-xs'>
            <span>
              {t('Managed Channel ID: #{{id}}', {
                id: lastSync.managed_channel_id,
              })}
            </span>
            <span>
              {t('Enabled Models: {{count}}', {
                count: lastSync.enabled_model_count,
              })}
            </span>
            <span>
              {t('Abilities Written: {{count}}', {
                count: lastSync.ability_count,
              })}
            </span>
          </AlertDescription>
        </Alert>
      )}

      {testResult && (
        <Card>
          <CardHeader className='pb-2'>
            <CardTitle className='text-sm'>
              {t('Key Connectivity Test Results')}
            </CardTitle>
          </CardHeader>
          <CardContent className='space-y-3'>
            {testResult.video_proxy_warning && (
              <Alert className='border-amber-500/50 bg-amber-500/10'>
                <AlertTriangle className='h-4 w-4 text-amber-600 dark:text-amber-400' />
                <AlertDescription className='flex flex-wrap items-center justify-between gap-2 text-xs [&_a]:no-underline'>
                  <span className='min-w-0 break-words'>
                    {t(
                      'Video content proxy pre-flight check failed under current SSRF Protection settings ({{reason}}). Video playback and /v1/videos/:id/content downloads may return 403 until this upstream endpoint is allowed.',
                      { reason: testResult.video_proxy_warning }
                    )}
                  </span>
                  <Link
                    to='/system-settings/security/$section'
                    params={{ section: 'ssrf' }}
                    className={buttonVariants({
                      variant: 'outline',
                      size: 'sm',
                    })}
                  >
                    {t('Open SSRF Settings')}
                  </Link>
                </AlertDescription>
              </Alert>
            )}
            <div className='overflow-x-auto'>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>#</TableHead>
                    <TableHead>{t('API Key')}</TableHead>
                    <TableHead>{t('Status')}</TableHead>
                    <TableHead>{t('HTTP')}</TableHead>
                    <TableHead>{t('Latency')}</TableHead>
                    <TableHead>{t('Models')}</TableHead>
                    <TableHead>{t('Details')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {testResult.results.map((item) => (
                    <TableRow key={`${item.index}-${item.masked_key}`}>
                      <TableCell className='text-xs'>
                        {item.index + 1}
                      </TableCell>
                      <TableCell className='font-mono text-xs'>
                        {item.masked_key}
                      </TableCell>
                      <TableCell>
                        {item.ok ? (
                          <StatusBadge
                            label={t('Connected')}
                            variant='success'
                            size='sm'
                            copyable={false}
                          />
                        ) : (
                          <StatusBadge
                            label={t('Failed')}
                            variant='danger'
                            size='sm'
                            copyable={false}
                          />
                        )}
                      </TableCell>
                      <TableCell className='font-mono text-xs'>
                        {item.status_code || '-'}
                      </TableCell>
                      <TableCell className='font-mono text-xs'>
                        {item.latency_ms} ms
                      </TableCell>
                      <TableCell className='font-mono text-xs'>
                        {item.model_count}
                      </TableCell>
                      <TableCell className='max-w-xs truncate text-xs'>
                        {item.ok ? (
                          <span className='inline-flex items-center gap-1 text-emerald-600 dark:text-emerald-400'>
                            <CheckCircle2 className='h-3.5 w-3.5' />
                            {t('OK')}
                          </span>
                        ) : (
                          <span className='text-destructive inline-flex items-center gap-1'>
                            <XCircle className='h-3.5 w-3.5 shrink-0' />
                            {item.error}
                          </span>
                        )}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          </CardContent>
        </Card>
      )}
    </div>
  )
}
