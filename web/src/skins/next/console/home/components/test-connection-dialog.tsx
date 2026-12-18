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
import {
  AlertCircle,
  CheckCircle2,
  Copy,
  FileText,
  Play,
  X,
  Zap,
} from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Combobox } from '@/components/ui/combobox'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import type { ApiInfoItem } from '@/features/dashboard/types'
import type { ApiKey } from '@/features/keys/types'
import { cn } from '@/lib/utils'

import { useTestConnection } from '../hooks/use-test-connection'
import {
  CONSOLE_DIALOG_CLOSE_CLASS,
  CONSOLE_DIALOG_CONTENT_CLASS,
  CONSOLE_DIALOG_FOOTER_CLASS,
  CONSOLE_DIALOG_INPUT_CLASS,
  CONSOLE_DIALOG_OVERLAY_CLASS,
  CONSOLE_DIALOG_PRIMARY_BUTTON_CLASS,
  CONSOLE_DIALOG_SECONDARY_BUTTON_CLASS,
  CONSOLE_DIALOG_SELECT_CONTENT_CLASS,
  CONSOLE_DIALOG_SELECT_TRIGGER_CLASS,
} from '../lib/surface'
import { formatKeyOptionLabel, TEST_PROMPT } from '../lib/test-connection'

export function TestConnectionDialog(props: {
  open: boolean
  onOpenChange: (open: boolean) => void
  keys: ApiKey[]
  apiInfoItems: ApiInfoItem[]
  serverAddress?: string
}) {
  const { t } = useTranslation()
  const test = useTestConnection({
    open: props.open,
    keys: props.keys,
    apiInfoItems: props.apiInfoItems,
    serverAddress: props.serverAddress,
  })
  const hasKeys = props.keys.length > 0
  const canAct = hasKeys && test.canSubmit && !test.isModelsLoading

  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent
        showCloseButton={false}
        data-next-console-dialog=''
        overlayClassName={CONSOLE_DIALOG_OVERLAY_CLASS}
        className={CONSOLE_DIALOG_CONTENT_CLASS}
      >
        <div
          data-slot='next-test-connection-dialog'
          className='relative flex min-h-0 flex-1 flex-col'
        >
          <DialogHeader className='gap-1.5 pt-5 pr-14 pb-3.5 pl-5 sm:pt-6 sm:pr-14 sm:pl-6'>
            <p className='text-[11px] font-medium tracking-[0.14em] text-slate-500 uppercase dark:text-slate-400'>
              {t('API KEY TEST')}
            </p>
            <DialogTitle className='text-[19px] font-semibold tracking-tight text-slate-900 sm:text-[20px] dark:text-slate-50'>
              {t('Test request link')}
            </DialogTitle>
            <DialogDescription className='sr-only'>
              {t(
                'Send a streaming test request with a selected key, endpoint, and model.'
              )}
            </DialogDescription>
          </DialogHeader>

          <div className='flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-5 pb-5 sm:px-6'>
            <Field label={t('Test API key')}>
              <Select
                items={props.keys.map((key) => ({
                  value: String(key.id),
                  label: formatKeyOptionLabel(key),
                }))}
                value={
                  test.selectedKeyId != null ? String(test.selectedKeyId) : null
                }
                onValueChange={(value) => {
                  if (value) test.setSelectedKeyId(Number(value))
                }}
                disabled={!hasKeys}
              >
                <SelectTrigger
                  className={CONSOLE_DIALOG_SELECT_TRIGGER_CLASS}
                  aria-label={t('Test API key')}
                >
                  <SelectValue placeholder={t('Select an API key')} />
                </SelectTrigger>
                <SelectContent
                  alignItemWithTrigger={false}
                  className={CONSOLE_DIALOG_SELECT_CONTENT_CLASS}
                >
                  <SelectGroup>
                    {props.keys.map((key) => (
                      <SelectItem key={key.id} value={String(key.id)}>
                        {formatKeyOptionLabel(key)}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>

            <Field label={t('Request address')}>
              <Select
                items={test.endpoints.map((item) => ({
                  value: item.id,
                  label: item.label,
                }))}
                value={test.selectedEndpointId}
                onValueChange={(value) => {
                  if (value) test.setSelectedEndpointId(value)
                }}
              >
                <SelectTrigger
                  className={CONSOLE_DIALOG_SELECT_TRIGGER_CLASS}
                  aria-label={t('Request address')}
                >
                  <SelectValue placeholder={t('Select an endpoint')} />
                </SelectTrigger>
                <SelectContent
                  alignItemWithTrigger={false}
                  className={CONSOLE_DIALOG_SELECT_CONTENT_CLASS}
                >
                  <SelectGroup>
                    {test.endpoints.map((item) => (
                      <SelectItem key={item.id} value={item.id}>
                        {item.label}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>

            <div className='grid grid-cols-1 gap-4 sm:grid-cols-2'>
              <Field htmlFor='test-connection-model' label={t('Test Model')}>
                <Combobox
                  id='test-connection-model'
                  options={test.models.map((model) => ({
                    value: model,
                    label: model,
                  }))}
                  value={test.selectedModel}
                  onValueChange={(value) => {
                    if (value) test.setModelOverride(value)
                  }}
                  placeholder={t('Select a model')}
                  emptyText='No models available for this key.'
                  className={CONSOLE_DIALOG_INPUT_CLASS}
                />
              </Field>
              <Field label={t('Request format')}>
                <Select
                  items={test.formats.map((format) => ({
                    value: format,
                    label: format,
                  }))}
                  value={test.selectedFormat}
                  onValueChange={(value) => {
                    if (value) test.setFormatOverride(value)
                  }}
                >
                  <SelectTrigger
                    className={CONSOLE_DIALOG_SELECT_TRIGGER_CLASS}
                    aria-label={t('Request format')}
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent
                    alignItemWithTrigger={false}
                    className={CONSOLE_DIALOG_SELECT_CONTENT_CLASS}
                  >
                    <SelectGroup>
                      {test.formats.map((format) => (
                        <SelectItem key={format} value={format}>
                          {format}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </Field>
            </div>

            <ResultPanel
              errorMessage={test.errorMessage}
              hasKeys={hasKeys}
              phase={test.phase}
              responseText={test.responseText}
            />
          </div>

          <DialogFooter className={CONSOLE_DIALOG_FOOTER_CLASS}>
            <button
              type='button'
              className={CONSOLE_DIALOG_SECONDARY_BUTTON_CLASS}
              disabled={!canAct}
              onClick={() => {
                void test.copyTestLink()
              }}
            >
              <Copy className='size-3.5' aria-hidden='true' />
              {t('Copy test link')}
            </button>
            <button
              type='button'
              className={CONSOLE_DIALOG_PRIMARY_BUTTON_CLASS}
              disabled={!canAct}
              onClick={() => {
                void test.startTest()
              }}
            >
              <Zap className='size-3.5' aria-hidden='true' />
              {t('Start Test')}
            </button>
          </DialogFooter>

          <DialogClose
            aria-label={t('Close')}
            className={CONSOLE_DIALOG_CLOSE_CLASS}
          >
            <X aria-hidden='true' className='size-4' />
          </DialogClose>
        </div>
      </DialogContent>
    </Dialog>
  )
}

function Field(props: {
  label: string
  htmlFor?: string
  children: ReactNode
}) {
  return (
    <div className='flex flex-col gap-2'>
      <Label
        htmlFor={props.htmlFor}
        className='text-[12.5px] font-medium text-slate-500 dark:text-slate-400'
      >
        {props.label}
      </Label>
      {props.children}
    </div>
  )
}

function ResultPanel(props: {
  errorMessage: string
  hasKeys: boolean
  phase: 'idle' | 'running' | 'success' | 'error'
  responseText: string
}) {
  const { t } = useTranslation()
  const isReady = props.phase === 'idle'
  const showExchange = props.phase !== 'idle'

  let statusIcon = <Play className='size-3.5' aria-hidden='true' />
  let statusLabel = t('Ready to test')
  if (props.phase === 'success') {
    statusIcon = <CheckCircle2 className='size-3.5' aria-hidden='true' />
    statusLabel = t('Returned content')
  } else if (props.phase === 'error') {
    statusIcon = <AlertCircle className='size-3.5' aria-hidden='true' />
    statusLabel = t('Returned content')
  } else if (props.phase === 'running') {
    statusLabel = t('Testing in progress')
  }

  let resultBody = props.responseText
  if (props.phase === 'error') {
    resultBody = props.errorMessage
  } else if (props.phase === 'running' && !props.responseText) {
    resultBody = t('Testing in progress')
  }

  return (
    <div
      data-slot='test-connection-result'
      data-phase={props.phase}
      role='status'
      aria-live='polite'
      aria-busy={props.phase === 'running'}
      className={cn(
        'min-h-40 rounded-[12px] border px-4 py-3.5 text-sm transition-colors',
        props.phase === 'success' &&
          'border-emerald-500/35 bg-emerald-50/35 dark:border-emerald-400/30 dark:bg-[#0c161f]',
        props.phase === 'error' &&
          'border-rose-500/35 bg-rose-50/35 dark:border-rose-400/30 dark:bg-[#17111b]',
        props.phase === 'running' &&
          'border-teal-500/35 bg-slate-50/80 ring-1 ring-teal-500/15 dark:border-teal-400/30 dark:bg-[#0c1420] dark:ring-teal-400/15',
        isReady &&
          'border-slate-200/85 bg-slate-50/75 dark:border-white/[0.08] dark:bg-[#0c131e]'
      )}
    >
      {isReady ? (
        <div className='space-y-2.5'>
          <p className='flex items-center gap-1.5 text-[13.5px] font-medium text-slate-600 dark:text-slate-300'>
            {statusIcon}
            {statusLabel}
          </p>
          <p className='text-[13.5px] text-slate-500 dark:text-slate-400'>
            {props.hasKeys
              ? t('Click Start Test to begin...')
              : t('Create an API key before testing the connection.')}
          </p>
        </div>
      ) : null}

      {showExchange ? (
        <div className='space-y-3'>
          <div>
            <p className='mb-1 flex items-center gap-1.5 text-xs font-medium text-slate-500 dark:text-slate-400'>
              <FileText className='size-3.5' aria-hidden='true' />
              {t('Request content')}
            </p>
            <p className='font-mono text-[13px] text-slate-800 dark:text-slate-100'>
              {TEST_PROMPT}
            </p>
          </div>
          <div className='border-t border-dashed border-slate-200/85 dark:border-white/[0.08]' />
          <div>
            <p
              className={cn(
                'mb-1 flex items-center gap-1.5 text-xs font-medium',
                props.phase === 'success' &&
                  'text-emerald-700 dark:text-emerald-400',
                props.phase === 'error' && 'text-rose-600 dark:text-rose-400',
                props.phase === 'running' && 'text-teal-700 dark:text-teal-300'
              )}
            >
              {statusIcon}
              {statusLabel}
            </p>
            <p className='font-mono text-[13px] whitespace-pre-wrap text-slate-800 dark:text-slate-100'>
              {resultBody}
            </p>
          </div>
        </div>
      ) : null}
    </div>
  )
}
