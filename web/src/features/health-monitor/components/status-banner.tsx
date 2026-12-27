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
import { AlertTriangle, Info, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'

import type { CollectorStatus } from '../types'

export function CollectorStatusBanner(props: { collector?: CollectorStatus }) {
  const { t } = useTranslation()
  const collector = props.collector

  if (!collector) return null

  const warnings: string[] = []
  if (!collector.log_consume_enabled) {
    warnings.push(
      t(
        'Consumption logging (LogConsumeEnabled) is disabled. Successful request volume, cache rate, and latency metrics cannot be collected.'
      )
    )
  }
  if (!collector.error_log_enabled) {
    warnings.push(
      t(
        'Error logging (ERROR_LOG_ENABLED) is disabled. Upstream failures, cross-channel retry logs, and error fingerprints will be incomplete.'
      )
    )
  }

  return (
    <div className='space-y-2'>
      {warnings.length > 0 && (
        <Alert className='border-amber-500/40 bg-amber-500/5 text-amber-900 dark:text-amber-200'>
          <AlertTriangle className='text-amber-600 dark:text-amber-400' />
          <AlertTitle>
            {t('Log collection prerequisites incomplete')}
          </AlertTitle>
          <AlertDescription className='text-amber-800/90 dark:text-amber-200/80'>
            <ul className='list-disc space-y-0.5 pl-4'>
              {warnings.map((msg) => (
                <li key={msg}>{msg}</li>
              ))}
            </ul>
          </AlertDescription>
        </Alert>
      )}

      {!collector.backfill_completed && (
        <Alert className='border-sky-500/30 bg-sky-500/5'>
          <RefreshCw
            className={
              collector.syncing
                ? 'animate-spin text-sky-600 dark:text-sky-400'
                : 'text-sky-600 dark:text-sky-400'
            }
          />
          <AlertTitle>
            {collector.syncing
              ? t('Initial 24-hour log backfill in progress')
              : t('Waiting for initial 24-hour log backfill')}
          </AlertTitle>
          <AlertDescription>
            {t(
              'The background collector automatically aggregates consumption, retry, and error logs every minute. Metrics will populate shortly.'
            )}
          </AlertDescription>
        </Alert>
      )}

      {collector.last_sync_error && (
        <Alert variant='destructive'>
          <Info />
          <AlertTitle>
            {t('Latest collector sync reported an error')}
          </AlertTitle>
          <AlertDescription className='font-mono text-xs break-all'>
            {collector.last_sync_error}
          </AlertDescription>
        </Alert>
      )}
    </div>
  )
}
