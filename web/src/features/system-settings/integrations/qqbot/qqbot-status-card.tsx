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
import dayjs from 'dayjs'
import {
  AlertCircle,
  Loader2,
  PlugZap,
  RefreshCw,
  Send,
  Wifi,
  WifiOff,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

import type { QQBotConnectionState, QQBotRuntimeStatus } from '../../types'

type QQBotStatusCardProps = {
  status: QQBotRuntimeStatus | undefined
  isLoading: boolean
  isDirty: boolean
  isReconnecting: boolean
  isTesting: boolean
  canReconnect: boolean
  canSendTest: boolean
  onRefresh: () => void
  onReconnect: () => void
  onSendTest: () => void
}

type StatusBadgeConfig = {
  labelKey: string
  variant: 'default' | 'secondary' | 'destructive' | 'warning' | 'outline'
  dotClassName: string
}

function getStatusBadgeConfig(state: QQBotConnectionState): StatusBadgeConfig {
  switch (state) {
    case 'connected':
      return {
        labelKey: 'Connected',
        variant: 'default',
        dotClassName: 'bg-emerald-500 dark:bg-emerald-400',
      }
    case 'connecting':
      return {
        labelKey: 'Connecting',
        variant: 'secondary',
        dotClassName: 'bg-sky-500 animate-pulse',
      }
    case 'reconnecting':
      return {
        labelKey: 'Reconnecting',
        variant: 'warning',
        dotClassName: 'bg-amber-500 animate-pulse',
      }
    case 'standby':
      return {
        labelKey: 'Standby',
        variant: 'outline',
        dotClassName: 'bg-muted-foreground',
      }
    case 'error':
      return {
        labelKey: 'Connection Error',
        variant: 'destructive',
        dotClassName: 'bg-destructive',
      }
    default:
      return {
        labelKey: 'Disabled',
        variant: 'secondary',
        dotClassName: 'bg-muted-foreground',
      }
  }
}

function formatUnixTime(ts: number | undefined): string {
  if (!ts || ts <= 0) return '-'
  return dayjs.unix(ts).format('YYYY-MM-DD HH:mm:ss')
}

export function QQBotStatusCard(props: QQBotStatusCardProps) {
  const { t } = useTranslation()
  const state: QQBotConnectionState = props.status?.state ?? 'disabled'
  const badgeConfig = getStatusBadgeConfig(state)
  const isConnected = Boolean(props.status?.connected)

  return (
    <div
      data-settings-form-span='full'
      className='bg-card border-border flex min-w-0 flex-col gap-4 rounded-xl border p-4'
    >
      <div className='flex flex-wrap items-start justify-between gap-3'>
        <div className='flex min-w-0 items-center gap-3'>
          <div className='bg-muted flex size-9 shrink-0 items-center justify-center rounded-lg'>
            {isConnected ? (
              <Wifi
                className='size-4 text-emerald-600 dark:text-emerald-400'
                aria-hidden='true'
              />
            ) : (
              <WifiOff
                className='text-muted-foreground size-4'
                aria-hidden='true'
              />
            )}
          </div>
          <div className='min-w-0 space-y-0.5'>
            <div className='flex flex-wrap items-center gap-2'>
              <span className='text-sm font-semibold'>
                {t('WebSocket Gateway Status')}
              </span>
              <Badge variant={badgeConfig.variant} className='gap-1.5'>
                <span
                  className={`size-1.5 rounded-full ${badgeConfig.dotClassName}`}
                  aria-hidden='true'
                />
                {t(badgeConfig.labelKey)}
              </Badge>
            </div>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Maintains an official QQ Open Platform v2 WebSocket session to discover OpenIDs and keep the bot online.'
              )}
            </p>
          </div>
        </div>

        <div className='flex flex-wrap items-center gap-2'>
          <Button
            type='button'
            size='sm'
            variant='outline'
            onClick={props.onRefresh}
            disabled={props.isLoading}
          >
            <RefreshCw
              className={props.isLoading ? 'size-3.5 animate-spin' : 'size-3.5'}
              aria-hidden='true'
            />
            <span>{t('Refresh Status')}</span>
          </Button>
          <Button
            type='button'
            size='sm'
            variant='outline'
            onClick={props.onReconnect}
            disabled={
              props.isReconnecting || !props.canReconnect || props.isDirty
            }
          >
            {props.isReconnecting ? (
              <Loader2 className='size-3.5 animate-spin' aria-hidden='true' />
            ) : (
              <PlugZap className='size-3.5' aria-hidden='true' />
            )}
            <span>{t('Reconnect Now')}</span>
          </Button>
          <Button
            type='button'
            size='sm'
            variant='secondary'
            onClick={props.onSendTest}
            disabled={props.isTesting || !props.canSendTest || props.isDirty}
          >
            {props.isTesting ? (
              <Loader2 className='size-3.5 animate-spin' aria-hidden='true' />
            ) : (
              <Send className='size-3.5' aria-hidden='true' />
            )}
            <span>{t('Send Test Notification')}</span>
          </Button>
        </div>
      </div>

      {props.isDirty ? (
        <p className='text-muted-foreground text-xs'>
          {t(
            'Save your changes before reconnecting or sending a test message.'
          )}
        </p>
      ) : null}

      <dl className='bg-muted/40 grid min-w-0 grid-cols-1 gap-3 rounded-lg p-3 text-xs sm:grid-cols-2 lg:grid-cols-4'>
        <div className='min-w-0 space-y-0.5'>
          <dt className='text-muted-foreground'>{t('Bot Identity')}</dt>
          <dd className='truncate font-medium'>
            {props.status?.bot_username
              ? `${props.status.bot_username}${props.status.bot_id ? ` (${props.status.bot_id})` : ''}`
              : '-'}
          </dd>
        </div>
        <div className='min-w-0 space-y-0.5'>
          <dt className='text-muted-foreground'>{t('Session ID')}</dt>
          <dd className='truncate font-mono text-[11px]'>
            {props.status?.session_id || '-'}
          </dd>
        </div>
        <div className='min-w-0 space-y-0.5'>
          <dt className='text-muted-foreground'>{t('Last Heartbeat')}</dt>
          <dd className='font-medium'>
            {formatUnixTime(props.status?.last_heartbeat_at)}
          </dd>
        </div>
        <div className='min-w-0 space-y-0.5'>
          <dt className='text-muted-foreground'>{t('Gateway Endpoint')}</dt>
          <dd className='truncate font-mono text-[11px]'>
            {props.status?.gateway_url || '-'}
          </dd>
        </div>
      </dl>

      {props.status?.last_error ? (
        <Alert variant='destructive'>
          <AlertCircle className='size-4' aria-hidden='true' />
          <AlertTitle>{t('Latest Gateway Error')}</AlertTitle>
          <AlertDescription className='space-y-1'>
            <p className='break-all'>{props.status.last_error}</p>
            {props.status.last_error_at ? (
              <p className='text-xs opacity-80'>
                {formatUnixTime(props.status.last_error_at)}
              </p>
            ) : null}
          </AlertDescription>
        </Alert>
      ) : null}
    </div>
  )
}
