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
import { AlertCircle } from 'lucide-react'
import type { UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Switch } from '@/components/ui/switch'

import { RESPONSES_STREAM_PRE_OUTPUT_RETRY_CHANNEL_TYPES } from '../constants'
import type { ChannelFormValues } from '../lib'
import { ResponsesStreamRetryKeywordsInput } from './responses-stream-retry-keywords-input'

type ResponsesStreamPreOutputRetryCardProps = {
  form: UseFormReturn<ChannelFormValues>
  currentType: number
}

export function ResponsesStreamPreOutputRetryCard(
  props: ResponsesStreamPreOutputRetryCardProps
) {
  const { t } = useTranslation()
  const enabled =
    props.form.watch('responses_stream_pre_output_retry_enabled') === true
  const supported = RESPONSES_STREAM_PRE_OUTPUT_RETRY_CHANNEL_TYPES.has(
    props.currentType
  )

  if (!supported && !enabled) {
    return null
  }

  return (
    <div className='divide-y rounded-lg border'>
      <FormField
        control={props.form.control}
        name='responses_stream_pre_output_retry_enabled'
        render={({ field }) => (
          <FormItem className='flex items-center justify-between gap-4 px-4 py-3'>
            <div className='space-y-0.5'>
              <FormLabel>
                {t('Responses Stream Pre-Output Error Retry')}
              </FormLabel>
              <FormDescription>
                {t(
                  'For native /v1/responses streams on this channel, buffer pre-output events before sending SSE headers. Automatically retries abnormal empty-stream EOFs and in-stream errors matching any keyword below using same-channel and cross-channel retry settings.'
                )}
              </FormDescription>
            </div>
            <FormControl>
              <Switch
                checked={field.value === true}
                onCheckedChange={field.onChange}
              />
            </FormControl>
          </FormItem>
        )}
      />

      {enabled && (
        <>
          <FormField
            control={props.form.control}
            name='responses_stream_pre_output_retry_ignore_blank_enabled'
            render={({ field }) => (
              <FormItem className='flex items-center justify-between gap-4 px-4 py-3'>
                <div className='space-y-0.5'>
                  <FormLabel>
                    {t('Ignore Leading Blank & Placeholder Output')}
                  </FormLabel>
                  <FormDescription>
                    {t(
                      'Keep buffering when the upstream first sends whitespace, empty or zero-width characters, or placeholder events before real content arrives, so delayed in-stream errors can still retry.'
                    )}
                  </FormDescription>
                </div>
                <FormControl>
                  <Switch
                    checked={field.value === true}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />

          <div className='space-y-3 px-4 py-3'>
            {!supported && (
              <Alert>
                <AlertCircle className='size-4' aria-hidden='true' />
                <AlertDescription>
                  {t(
                    'This channel type does not support native /v1/responses pre-output buffering, so this setting will have no effect.'
                  )}
                </AlertDescription>
              </Alert>
            )}
            <FormField
              control={props.form.control}
              name='responses_stream_pre_output_retry_keywords'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Error Match Keywords')}</FormLabel>
                  <FormControl>
                    <ResponsesStreamRetryKeywordsInput
                      value={field.value ?? []}
                      onChange={field.onChange}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Press Enter or click Add to add a substring, or paste multiple lines at once. Matches structured error message, code, type, or incomplete reason case-insensitively while preserving commas inside phrases.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>
        </>
      )}
    </div>
  )
}
