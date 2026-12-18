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
import { X } from 'lucide-react'
import { useEffect, useState } from 'react'
import type { SubmitErrorHandler } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { DateTimePicker } from '@/components/datetime-picker'
import { MultiSelect } from '@/components/multi-select'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { useApiKeys } from '@/features/keys/components/api-keys-provider'
import { AutoGroupOrderEditor } from '@/features/keys/components/auto-group-order-editor'
import { useApiKeyMutateForm } from '@/features/keys/hooks/use-api-key-mutate-form'
import type { ApiKeyFormValues } from '@/features/keys/lib'
import { cn } from '@/lib/utils'

import {
  CONSOLE_DIALOG_CLOSE_CLASS,
  CONSOLE_DIALOG_CONTENT_CLASS,
  CONSOLE_DIALOG_FOOTER_CLASS,
  CONSOLE_DIALOG_HINT_CLASS,
  CONSOLE_DIALOG_INPUT_CLASS,
  CONSOLE_DIALOG_LABEL_CLASS,
  CONSOLE_DIALOG_MULTISELECT_CLASS,
  CONSOLE_DIALOG_OVERLAY_CLASS,
  CONSOLE_DIALOG_PRIMARY_BUTTON_CLASS,
  CONSOLE_DIALOG_SECONDARY_BUTTON_CLASS,
  CONSOLE_DIALOG_SWITCH_CLASS,
  CONSOLE_DIALOG_TEXTAREA_CLASS,
} from '../lib/surface'
import { GroupPickerField } from './group-picker-field'

const BASIC_TAB = 'basic'
const QUOTA_TAB = 'quota'
const ADVANCED_TAB = 'advanced'

type ExpiryPreset = 'never' | '1m' | '1d' | '1h'

const TAB_TRIGGER_CLASS =
  'flex-none cursor-pointer rounded-[8px] px-3 py-1.5 text-[13.5px] font-medium text-slate-500 transition-colors hover:text-slate-800 dark:text-slate-400 dark:hover:text-slate-200 group-data-[variant=line]/tabs-list:data-active:bg-teal-500/12 group-data-[variant=line]/tabs-list:data-active:text-teal-700 dark:group-data-[variant=line]/tabs-list:data-active:bg-teal-400/15 dark:group-data-[variant=line]/tabs-list:data-active:text-teal-300 after:bg-[#15b597] dark:after:bg-[#18b899] group-data-horizontal/tabs:after:inset-x-0 group-data-horizontal/tabs:after:-bottom-[9px] group-data-horizontal/tabs:after:h-[2px] group-data-horizontal/tabs:after:rounded-full'

const EXPIRY_PILL_ACTIVE_CLASS =
  'inline-flex h-7 cursor-pointer items-center justify-center rounded-full border border-transparent bg-[#15b597] px-3.5 text-xs font-medium text-white shadow-[0_2px_8px_-2px_rgb(21_181_151/0.45)] transition-colors hover:bg-[#12a387] focus-visible:ring-2 focus-visible:ring-teal-500/40 focus-visible:outline-none dark:bg-[#18b899] dark:hover:bg-[#1fc4a4]'

const EXPIRY_PILL_IDLE_CLASS =
  'inline-flex h-7 cursor-pointer items-center justify-center rounded-full border border-slate-200/95 bg-white px-3.5 text-xs font-medium text-slate-600 transition-colors hover:border-slate-300 hover:bg-slate-50 hover:text-slate-900 focus-visible:ring-2 focus-visible:ring-teal-500/40 focus-visible:outline-none dark:border-white/[0.12] dark:bg-transparent dark:text-slate-300 dark:hover:border-white/[0.22] dark:hover:bg-white/[0.06] dark:hover:text-white'

const DATE_TIME_PICKER_CLASS =
  'min-w-0 gap-2.5 [&>button:first-of-type]:h-10 [&>button:first-of-type]:rounded-[10px] [&>button:first-of-type]:border-slate-200/95 [&>button:first-of-type]:bg-white [&>button:first-of-type]:px-3.5 [&>button:first-of-type]:text-[14px] [&>button:first-of-type]:text-slate-800 [&>button:first-of-type]:shadow-none [&>button:first-of-type]:hover:border-slate-300 [&>button:first-of-type]:hover:bg-white dark:[&>button:first-of-type]:border-white/[0.11] dark:[&>button:first-of-type]:bg-[#0e1623] dark:[&>button:first-of-type]:text-slate-100 dark:[&>button:first-of-type]:hover:border-white/[0.18] dark:[&>button:first-of-type]:hover:bg-[#111b2a] [&_input[type=time]]:h-10 [&_input[type=time]]:w-[7.25rem] [&_input[type=time]]:shrink-0 [&_input[type=time]]:rounded-[10px] [&_input[type=time]]:border-slate-200/95 [&_input[type=time]]:bg-white [&_input[type=time]]:px-2.5 [&_input[type=time]]:text-[14px] [&_input[type=time]]:tabular-nums [&_input[type=time]]:shadow-none [&_input[type=time]]:disabled:bg-slate-100/85 [&_input[type=time]]:disabled:text-slate-400 [&_input[type=time]]:disabled:opacity-100 sm:[&_input[type=time]]:w-32 sm:[&_input[type=time]]:px-3 dark:[&_input[type=time]]:border-white/[0.11] dark:[&_input[type=time]]:bg-[#0e1623] dark:[&_input[type=time]]:text-slate-100 dark:[&_input[type=time]]:disabled:bg-[#131d2c]/85 dark:[&_input[type=time]]:disabled:text-slate-500 [&>button[aria-label=Clear]]:size-10 [&>button[aria-label=Clear]]:rounded-[10px] [&>button[aria-label=Clear]]:border-slate-200/95 [&>button[aria-label=Clear]]:bg-white [&>button[aria-label=Clear]]:text-slate-500 [&>button[aria-label=Clear]]:shadow-none dark:[&>button[aria-label=Clear]]:border-white/[0.11] dark:[&>button[aria-label=Clear]]:bg-[#0e1623] dark:[&>button[aria-label=Clear]]:text-slate-400'

export function NextApiKeyDialog() {
  const { t } = useTranslation()
  const { open, setOpen, currentRow } = useApiKeys()
  const isOpen = open === 'create' || open === 'update'
  const [tab, setTab] = useState(BASIC_TAB)
  const [expiryPreset, setExpiryPreset] = useState<ExpiryPreset | null>(null)
  const mutate = useApiKeyMutateForm({
    open: isOpen,
    onOpenChange: (nextOpen) => {
      if (!nextOpen) setOpen(null)
    },
    currentRow: open === 'update' ? currentRow || undefined : undefined,
  })
  const expiredTime = mutate.form.watch('expired_time')
  const activeExpiryPreset: ExpiryPreset | null = !expiredTime
    ? 'never'
    : expiryPreset

  useEffect(() => {
    if (isOpen) {
      setTab(BASIC_TAB)
      setExpiryPreset(null)
    }
  }, [isOpen])

  const onInvalid: SubmitErrorHandler<ApiKeyFormValues> = (errors) => {
    if (
      errors.remain_quota_dollars ||
      errors.expired_time ||
      errors.tokenCount
    ) {
      setTab(QUOTA_TAB)
    } else if (errors.model_limits || errors.allow_ips) {
      setTab(ADVANCED_TAB)
    } else {
      setTab(BASIC_TAB)
    }
    mutate.onInvalid(errors)
  }

  const handleOpenChange = (nextOpen: boolean) => {
    mutate.handleOpenChange(nextOpen)
    if (!nextOpen) {
      setTab(BASIC_TAB)
      setExpiryPreset(null)
    }
  }

  const handleSelectExpiryPreset = (
    preset: ExpiryPreset,
    months: number,
    days: number,
    hours: number
  ) => {
    setExpiryPreset(preset)
    mutate.handleSetExpiry(months, days, hours)
  }

  let submitLabel = t('Create key')
  if (mutate.isSubmitting) {
    submitLabel = t('Saving...')
  } else if (mutate.isUpdate) {
    submitLabel = t('Save changes')
  }

  const expiryPresets: ReadonlyArray<{
    id: ExpiryPreset
    label: string
    months: number
    days: number
    hours: number
  }> = [
    { id: 'never', label: t('Never'), months: 0, days: 0, hours: 0 },
    { id: '1m', label: t('1 Month'), months: 1, days: 0, hours: 0 },
    { id: '1d', label: t('1 Day'), months: 0, days: 1, hours: 0 },
    { id: '1h', label: t('1 Hour'), months: 0, days: 0, hours: 1 },
  ]

  return (
    <Dialog open={isOpen} onOpenChange={handleOpenChange}>
      <DialogContent
        showCloseButton={false}
        data-next-console-dialog=''
        overlayClassName={CONSOLE_DIALOG_OVERLAY_CLASS}
        className={CONSOLE_DIALOG_CONTENT_CLASS}
      >
        <div
          data-slot='next-api-key-dialog'
          className='relative flex min-h-0 flex-1 flex-col'
        >
          <DialogHeader className='gap-1.5 pt-5 pr-14 pb-3 pl-5 sm:pt-6 sm:pr-14 sm:pl-6'>
            <DialogTitle className='text-[19px] font-semibold tracking-tight text-slate-900 sm:text-[20px] dark:text-slate-50'>
              {mutate.isUpdate ? t('Update API Key') : t('Create API Key')}
            </DialogTitle>
            <DialogDescription className='text-[13.5px] text-slate-500 dark:text-slate-400'>
              {mutate.isUpdate
                ? t(
                    'Update the quota, expiration, and access limits for this key.'
                  )
                : t('Set name, quota, and access limits step by step.')}
            </DialogDescription>
          </DialogHeader>

          <Form {...mutate.form}>
            <form
              id='next-api-key-form'
              onSubmit={mutate.form.handleSubmit(mutate.onSubmit, onInvalid)}
              aria-busy={!mutate.isFormInitialized}
              inert={
                !mutate.isFormInitialized || mutate.isSubmitting
                  ? true
                  : undefined
              }
              className='flex min-h-0 flex-1 flex-col'
            >
              <Tabs
                value={tab}
                onValueChange={setTab}
                className='flex min-h-0 flex-1 flex-col gap-0'
              >
                <div className='shrink-0 px-5 sm:px-6'>
                  <TabsList
                    variant='line'
                    className='w-full justify-start gap-1.5 rounded-none border-b border-slate-200/80 px-0 pb-2 group-data-horizontal/tabs:h-auto dark:border-white/[0.08]'
                  >
                    <TabsTrigger
                      value={BASIC_TAB}
                      className={TAB_TRIGGER_CLASS}
                    >
                      {t('Basic Information')}
                    </TabsTrigger>
                    <TabsTrigger
                      value={QUOTA_TAB}
                      className={TAB_TRIGGER_CLASS}
                    >
                      {t('Quota Settings')}
                    </TabsTrigger>
                    <TabsTrigger
                      value={ADVANCED_TAB}
                      className={TAB_TRIGGER_CLASS}
                    >
                      {t('Advanced Settings')}
                    </TabsTrigger>
                  </TabsList>
                </div>

                <div
                  data-slot='next-api-key-dialog-body'
                  className='min-h-[336px] flex-1 overflow-x-hidden overflow-y-auto px-5 py-5 sm:px-6'
                >
                  <TabsContent value={BASIC_TAB} className='mt-0 space-y-5'>
                    <FormField
                      control={mutate.form.control}
                      name='name'
                      render={({ field }) => (
                        <FormItem className='gap-2'>
                          <FormLabel className={CONSOLE_DIALOG_LABEL_CLASS}>
                            {t('Name')}
                          </FormLabel>
                          <FormControl>
                            <Input
                              {...field}
                              placeholder={t('Enter a name')}
                              className={CONSOLE_DIALOG_INPUT_CLASS}
                            />
                          </FormControl>
                          <FormMessage />
                        </FormItem>
                      )}
                    />

                    <FormField
                      control={mutate.form.control}
                      name='group'
                      render={({ field }) => (
                        <FormItem className='gap-2'>
                          <FormLabel className={CONSOLE_DIALOG_LABEL_CLASS}>
                            {t('Group')}
                          </FormLabel>
                          <FormControl>
                            <GroupPickerField
                              options={mutate.groups}
                              value={field.value}
                              onValueChange={(group) => {
                                field.onChange(group)
                                if (group === 'auto') {
                                  mutate.form.setValue(
                                    'cross_group_retry',
                                    true,
                                    { shouldDirty: true }
                                  )
                                  return
                                }
                                mutate.form.setValue(
                                  'cross_group_retry',
                                  false,
                                  { shouldDirty: true }
                                )
                              }}
                              placeholder={t('Select a group')}
                            />
                          </FormControl>
                          <FormMessage />
                        </FormItem>
                      )}
                    />

                    {mutate.selectedGroup === 'auto' ? (
                      <FormField
                        control={mutate.form.control}
                        name='auto_groups'
                        render={({ field }) => (
                          <FormItem className='gap-2'>
                            <FormLabel className={CONSOLE_DIALOG_LABEL_CLASS}>
                              {t('Auto group order')}
                            </FormLabel>
                            <FormDescription
                              className={CONSOLE_DIALOG_HINT_CLASS}
                            >
                              {t(
                                'Choose and order the groups this API key will try.'
                              )}
                            </FormDescription>
                            <FormControl>
                              <AutoGroupOrderEditor
                                value={field.value}
                                mode={mutate.autoGroupsMode}
                                options={mutate.groups}
                                globalOptions={mutate.globalAutoGroupOptions}
                                maxCount={mutate.maxAutoGroups}
                                onChange={(value) => {
                                  mutate.form.setValue(
                                    'auto_groups_mode',
                                    value.mode,
                                    {
                                      shouldDirty: true,
                                      shouldValidate: false,
                                    }
                                  )
                                  mutate.form.setValue(
                                    'auto_groups',
                                    value.groups.slice(0, mutate.maxAutoGroups),
                                    {
                                      shouldDirty: true,
                                      shouldValidate: true,
                                    }
                                  )
                                }}
                              />
                            </FormControl>
                            <FormMessage />
                          </FormItem>
                        )}
                      />
                    ) : null}

                    {mutate.selectedGroup === 'auto' ? (
                      <FormField
                        control={mutate.form.control}
                        name='cross_group_retry'
                        render={({ field }) => (
                          <FormItem className='flex items-center justify-between gap-4'>
                            <div className='flex flex-col gap-0.5'>
                              <FormLabel className={CONSOLE_DIALOG_LABEL_CLASS}>
                                {t('Cross-group retry')}
                              </FormLabel>
                              <FormDescription
                                className={CONSOLE_DIALOG_HINT_CLASS}
                              >
                                {t(
                                  'When enabled, if channels in the current group fail, it will try channels in the next group in order.'
                                )}
                              </FormDescription>
                            </div>
                            <FormControl>
                              <Switch
                                checked={!!field.value}
                                onCheckedChange={field.onChange}
                                className={CONSOLE_DIALOG_SWITCH_CLASS}
                              />
                            </FormControl>
                          </FormItem>
                        )}
                      />
                    ) : null}
                  </TabsContent>

                  <TabsContent value={QUOTA_TAB} className='mt-0 space-y-5'>
                    <FormField
                      control={mutate.form.control}
                      name='expired_time'
                      render={({ field }) => (
                        <FormItem className='gap-2.5'>
                          <FormLabel className={CONSOLE_DIALOG_LABEL_CLASS}>
                            {t('Expiration Time')}
                          </FormLabel>
                          <FormControl>
                            <DateTimePicker
                              value={field.value ?? undefined}
                              onChange={(date) => {
                                setExpiryPreset(date ? null : 'never')
                                field.onChange(date ?? null)
                              }}
                              placeholder={t('Never expires')}
                              className={DATE_TIME_PICKER_CLASS}
                            />
                          </FormControl>
                          <div className='flex flex-wrap gap-2 pt-0.5'>
                            {expiryPresets.map((preset) => {
                              const isActive = activeExpiryPreset === preset.id
                              return (
                                <button
                                  key={preset.id}
                                  type='button'
                                  aria-pressed={isActive}
                                  data-slot='expiry-preset-pill'
                                  data-active={isActive ? 'true' : 'false'}
                                  className={cn(
                                    isActive
                                      ? EXPIRY_PILL_ACTIVE_CLASS
                                      : EXPIRY_PILL_IDLE_CLASS
                                  )}
                                  onClick={() =>
                                    handleSelectExpiryPreset(
                                      preset.id,
                                      preset.months,
                                      preset.days,
                                      preset.hours
                                    )
                                  }
                                >
                                  {preset.label}
                                </button>
                              )
                            })}
                          </div>
                          <FormMessage />
                        </FormItem>
                      )}
                    />

                    {mutate.isUpdate ? null : (
                      <FormField
                        control={mutate.form.control}
                        name='tokenCount'
                        render={({ field }) => (
                          <FormItem className='gap-2'>
                            <FormLabel className={CONSOLE_DIALOG_LABEL_CLASS}>
                              {t('Quantity')}
                            </FormLabel>
                            <FormControl>
                              <Input
                                {...field}
                                type='number'
                                min='1'
                                placeholder={t('Number of keys to create')}
                                className={CONSOLE_DIALOG_INPUT_CLASS}
                                onChange={(event) =>
                                  field.onChange(
                                    Number.parseInt(event.target.value, 10) || 1
                                  )
                                }
                              />
                            </FormControl>
                            <FormDescription
                              className={CONSOLE_DIALOG_HINT_CLASS}
                            >
                              {t(
                                'Create multiple API keys at once (random suffix will be added to names)'
                              )}
                            </FormDescription>
                            <FormMessage />
                          </FormItem>
                        )}
                      />
                    )}

                    <FormField
                      control={mutate.form.control}
                      name='unlimited_quota'
                      render={({ field }) => (
                        <FormItem className='flex items-center justify-between gap-4 pt-1'>
                          <div className='flex flex-col gap-0.5'>
                            <FormLabel className={CONSOLE_DIALOG_LABEL_CLASS}>
                              {t('Unlimited Quota')}
                            </FormLabel>
                            <FormDescription
                              className={CONSOLE_DIALOG_HINT_CLASS}
                            >
                              {t('Enable unlimited quota for this API key')}
                            </FormDescription>
                          </div>
                          <FormControl>
                            <Switch
                              checked={field.value}
                              onCheckedChange={field.onChange}
                              className={CONSOLE_DIALOG_SWITCH_CLASS}
                            />
                          </FormControl>
                        </FormItem>
                      )}
                    />

                    {mutate.unlimitedQuota ? null : (
                      <FormField
                        control={mutate.form.control}
                        name='remain_quota_dollars'
                        render={({ field }) => (
                          <FormItem className='gap-2'>
                            <FormLabel className={CONSOLE_DIALOG_LABEL_CLASS}>
                              {mutate.quotaLabel}
                            </FormLabel>
                            <FormControl>
                              <Input
                                {...field}
                                type='number'
                                step={mutate.tokensOnly ? 1 : 0.01}
                                placeholder={mutate.quotaPlaceholder}
                                className={CONSOLE_DIALOG_INPUT_CLASS}
                                onChange={(event) =>
                                  field.onChange(
                                    Number.parseFloat(event.target.value) || 0
                                  )
                                }
                              />
                            </FormControl>
                            <FormDescription
                              className={CONSOLE_DIALOG_HINT_CLASS}
                            >
                              {mutate.tokensOnly
                                ? t('Enter the quota amount in tokens')
                                : t('Enter the quota amount in {{currency}}', {
                                    currency: mutate.currencyLabel,
                                  })}
                            </FormDescription>
                            <FormMessage />
                          </FormItem>
                        )}
                      />
                    )}
                  </TabsContent>

                  <TabsContent value={ADVANCED_TAB} className='mt-0 space-y-5'>
                    <FormField
                      control={mutate.form.control}
                      name='model_limits'
                      render={({ field }) => (
                        <FormItem className='gap-2'>
                          <FormLabel className={CONSOLE_DIALOG_LABEL_CLASS}>
                            {t('Model Limits')}
                          </FormLabel>
                          <FormControl>
                            <MultiSelect
                              options={mutate.models.map((model) => ({
                                label: model,
                                value: model,
                              }))}
                              selected={field.value}
                              onChange={field.onChange}
                              placeholder={t(
                                'Select models (empty for allow all)'
                              )}
                              className={CONSOLE_DIALOG_MULTISELECT_CLASS}
                            />
                          </FormControl>
                          <FormDescription
                            className={CONSOLE_DIALOG_HINT_CLASS}
                          >
                            {t('Limit which models can be used with this key')}
                          </FormDescription>
                          <FormMessage />
                        </FormItem>
                      )}
                    />

                    <FormField
                      control={mutate.form.control}
                      name='allow_ips'
                      render={({ field }) => (
                        <FormItem className='gap-2'>
                          <FormLabel className={CONSOLE_DIALOG_LABEL_CLASS}>
                            {t('IP Whitelist (supports CIDR)')}
                          </FormLabel>
                          <FormControl>
                            <Textarea
                              {...field}
                              className={CONSOLE_DIALOG_TEXTAREA_CLASS}
                              placeholder={t(
                                'One IP per line (empty for no restriction)'
                              )}
                              rows={3}
                            />
                          </FormControl>
                          <FormDescription
                            className={CONSOLE_DIALOG_HINT_CLASS}
                          >
                            {t(
                              'Do not over-trust this feature. IP may be spoofed. Please use with nginx, CDN and other gateways.'
                            )}
                          </FormDescription>
                          <FormMessage />
                        </FormItem>
                      )}
                    />
                  </TabsContent>
                </div>
              </Tabs>
            </form>
          </Form>

          <DialogFooter className={CONSOLE_DIALOG_FOOTER_CLASS}>
            <button
              type='button'
              className={CONSOLE_DIALOG_SECONDARY_BUTTON_CLASS}
              onClick={() => handleOpenChange(false)}
            >
              {t('Cancel')}
            </button>
            <button
              type='button'
              className={CONSOLE_DIALOG_PRIMARY_BUTTON_CLASS}
              onClick={mutate.form.handleSubmit(mutate.onSubmit, onInvalid)}
              disabled={!mutate.isFormInitialized || mutate.isSubmitting}
            >
              {submitLabel}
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
