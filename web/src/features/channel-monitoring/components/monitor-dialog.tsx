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
import { zodResolver } from '@hookform/resolvers/zod'
import { useQuery } from '@tanstack/react-query'
import { useEffect, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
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
import { getLobeIcon } from '@/lib/lobe-icon'

import { getGroupModels } from '../api'
import {
  CACHE_RATE_PERIOD_PRESETS,
  CACHE_RATE_SCOPE_ALL,
  CACHE_RATE_SCOPE_PERIOD,
  DEFAULT_CACHE_RATE_PERIOD_HOURS,
  DEFAULT_MAX_CACHE_RATE_PERIOD_HOURS,
  MAX_CACHE_RATE_OFFSET,
  MAX_MONITOR_NAME_LENGTH,
  MIN_CACHE_RATE_OFFSET,
  MIN_CACHE_RATE_PERIOD_HOURS,
  PROBE_ENDPOINT_ANTHROPIC,
  PROBE_ENDPOINT_AUTO,
  PROBE_ENDPOINT_GEMINI,
  PROBE_ENDPOINT_OPENAI,
  PROBE_ENDPOINT_OPENAI_RESPONSE,
  UPTIME_SCOPE_ALL,
  UPTIME_SCOPE_RECENT,
  isUnsupportedProbeModelName,
  normalizeCacheRatePeriodHours,
  normalizeCacheRateScope,
  normalizeProbeEndpointType,
  normalizeUptimeScope,
  type ProbeEndpointType,
} from '../constants'
import type { ChannelMonitor } from '../types'

const MONITOR_FORM_ID = 'channel-monitor-form'

function createMonitorFormSchema(maxPeriodHours: number) {
  return z
    .object({
      name: z.string().trim().min(1).max(MAX_MONITOR_NAME_LENGTH),
      group: z.string().trim().min(1),
      model: z.string().trim().min(1),
      probe_endpoint_type: z.enum([
        PROBE_ENDPOINT_AUTO,
        PROBE_ENDPOINT_OPENAI,
        PROBE_ENDPOINT_OPENAI_RESPONSE,
        PROBE_ENDPOINT_ANTHROPIC,
        PROBE_ENDPOINT_GEMINI,
      ]),
      icon: z.string().trim().max(128),
      enabled: z.boolean(),
      uptime_scope: z.enum([UPTIME_SCOPE_RECENT, UPTIME_SCOPE_ALL]),
      cache_rate_scope: z.enum([CACHE_RATE_SCOPE_ALL, CACHE_RATE_SCOPE_PERIOD]),
      cache_rate_period_hours: z.union([z.number(), z.literal('')]),
      cache_rate_offset: z.union([z.number(), z.literal('')]),
    })
    .superRefine((values, ctx) => {
      if (values.cache_rate_scope === CACHE_RATE_SCOPE_PERIOD) {
        const hours = values.cache_rate_period_hours
        if (
          typeof hours !== 'number' ||
          !Number.isFinite(hours) ||
          !Number.isInteger(hours) ||
          hours < MIN_CACHE_RATE_PERIOD_HOURS ||
          hours > maxPeriodHours
        ) {
          ctx.addIssue({
            code: 'custom',
            path: ['cache_rate_period_hours'],
            message: `Must be an integer between ${MIN_CACHE_RATE_PERIOD_HOURS} and ${maxPeriodHours}`,
          })
        }
      }
      const offset = values.cache_rate_offset
      if (
        typeof offset === 'number' &&
        (!Number.isFinite(offset) ||
          offset < MIN_CACHE_RATE_OFFSET ||
          offset > MAX_CACHE_RATE_OFFSET)
      ) {
        ctx.addIssue({
          code: 'custom',
          path: ['cache_rate_offset'],
          message: `Must be between ${MIN_CACHE_RATE_OFFSET} and ${MAX_CACHE_RATE_OFFSET}`,
        })
      }
    })
}

type MonitorFormInput = z.infer<ReturnType<typeof createMonitorFormSchema>>

export type MonitorFormValues = Omit<
  MonitorFormInput,
  'cache_rate_period_hours' | 'cache_rate_offset'
> & {
  cache_rate_period_hours: number
  cache_rate_offset: number
}

type MonitorDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Monitor being edited, or undefined when adding a new one. */
  editData?: ChannelMonitor
  groups: string[]
  /** Groups already monitored by other rows. */
  takenGroups: string[]
  /** Maximum rolling period hours allowed by StatRetentionDays. */
  maxCacheRatePeriodHours?: number
  onSave: (values: MonitorFormValues) => void
}

const EMPTY_VALUES: MonitorFormValues = {
  name: '',
  group: '',
  model: '',
  probe_endpoint_type: PROBE_ENDPOINT_AUTO,
  icon: '',
  enabled: true,
  uptime_scope: UPTIME_SCOPE_RECENT,
  cache_rate_scope: CACHE_RATE_SCOPE_ALL,
  cache_rate_period_hours: DEFAULT_CACHE_RATE_PERIOD_HOURS,
  cache_rate_offset: 0,
}

export function MonitorDialog(props: MonitorDialogProps) {
  const { t } = useTranslation()
  const isEditMode = Boolean(props.editData)
  const maxPeriodHours = Math.max(
    MIN_CACHE_RATE_PERIOD_HOURS,
    props.maxCacheRatePeriodHours ?? DEFAULT_MAX_CACHE_RATE_PERIOD_HOURS
  )

  const formSchema = useMemo(
    () => createMonitorFormSchema(maxPeriodHours),
    [maxPeriodHours]
  )

  const form = useForm<MonitorFormInput>({
    resolver: zodResolver(formSchema),
    defaultValues: EMPTY_VALUES,
  })

  const { reset } = form
  const selectedGroup = form.watch('group')
  const selectedCacheScope = form.watch('cache_rate_scope')
  const selectedPeriodHours = form.watch('cache_rate_period_hours')

  useEffect(() => {
    if (!props.open) return
    if (props.editData) {
      reset({
        name: props.editData.name,
        group: props.editData.group,
        model: props.editData.model,
        probe_endpoint_type: normalizeProbeEndpointType(
          props.editData.probe_endpoint_type
        ),
        icon: props.editData.icon ?? '',
        enabled: props.editData.enabled,
        uptime_scope: normalizeUptimeScope(props.editData.uptime_scope),
        cache_rate_scope: normalizeCacheRateScope(
          props.editData.cache_rate_scope
        ),
        cache_rate_period_hours: normalizeCacheRatePeriodHours(
          props.editData.cache_rate_period_hours,
          maxPeriodHours
        ),
        cache_rate_offset:
          typeof props.editData.cache_rate_offset === 'number' &&
          Number.isFinite(props.editData.cache_rate_offset)
            ? props.editData.cache_rate_offset
            : 0,
      })
      return
    }
    reset({
      ...EMPTY_VALUES,
      cache_rate_period_hours: Math.min(
        DEFAULT_CACHE_RATE_PERIOD_HOURS,
        maxPeriodHours
      ),
    })
  }, [props.editData, props.open, reset, maxPeriodHours])

  const groupModelsQuery = useQuery({
    queryKey: ['group-models', selectedGroup, 'probe-only'],
    queryFn: () => getGroupModels(selectedGroup, { probeOnly: true }),
    enabled: props.open && selectedGroup !== '',
    staleTime: 60_000,
  })

  const groupOptions = useMemo(
    () => props.groups.map((group) => ({ value: group, label: group })),
    [props.groups]
  )

  const modelOptions = useMemo(
    () =>
      (groupModelsQuery.data ?? [])
        .filter((modelName) => !isUnsupportedProbeModelName(modelName))
        .map((modelName) => ({
          value: modelName,
          label: modelName,
        })),
    [groupModelsQuery.data]
  )

  const probeEndpointOptions = useMemo(
    () => [
      {
        value: PROBE_ENDPOINT_AUTO,
        label: t('Auto (detect from model & channel)'),
      },
      {
        value: PROBE_ENDPOINT_OPENAI,
        label: t('OpenAI Chat (/v1/chat/completions)'),
      },
      {
        value: PROBE_ENDPOINT_OPENAI_RESPONSE,
        label: t('OpenAI Responses (/v1/responses)'),
      },
      {
        value: PROBE_ENDPOINT_ANTHROPIC,
        label: t('Anthropic Messages (/v1/messages)'),
      },
      {
        value: PROBE_ENDPOINT_GEMINI,
        label: t('Gemini (/v1beta/models)'),
      },
    ],
    [t]
  )

  const uptimeScopeOptions = useMemo(
    () => [
      { value: UPTIME_SCOPE_RECENT, label: t('Last 4 hours') },
      { value: UPTIME_SCOPE_ALL, label: t('All historical samples') },
    ],
    [t]
  )

  const cacheRateScopeOptions = useMemo(
    () => [
      {
        value: CACHE_RATE_SCOPE_ALL,
        label: t('All requests (retained history)'),
      },
      { value: CACHE_RATE_SCOPE_PERIOD, label: t('Custom rolling period') },
    ],
    [t]
  )

  const availablePresets = useMemo(
    () =>
      CACHE_RATE_PERIOD_PRESETS.filter((hours) => hours <= maxPeriodHours),
    [maxPeriodHours]
  )

  const handleSubmit = (values: MonitorFormInput) => {
    const isGroupChanged =
      !props.editData || values.group !== props.editData.group
    if (isGroupChanged && props.takenGroups.includes(values.group)) {
      form.setError('group', {
        message: t('This group is already monitored.'),
      })
      return
    }
    const unchangedLegacyProbeModel =
      Boolean(props.editData) &&
      props.editData?.group === values.group &&
      props.editData?.model === values.model
    if (!unchangedLegacyProbeModel && isUnsupportedProbeModelName(values.model)) {
      form.setError('model', {
        message: t('This model does not support streaming health probes.'),
      })
      return
    }
    const periodHoursValue =
      typeof values.cache_rate_period_hours === 'number'
        ? values.cache_rate_period_hours
        : undefined
    const normalizedPeriodHours =
      values.cache_rate_scope === CACHE_RATE_SCOPE_PERIOD &&
      periodHoursValue !== undefined
        ? periodHoursValue
        : normalizeCacheRatePeriodHours(periodHoursValue, maxPeriodHours)
    const normalizedOffset =
      typeof values.cache_rate_offset === 'number' &&
      Number.isFinite(values.cache_rate_offset)
        ? values.cache_rate_offset
        : 0
    props.onSave({
      ...values,
      cache_rate_period_hours: normalizedPeriodHours,
      cache_rate_offset: normalizedOffset,
    })
    props.onOpenChange(false)
  }

  const iconPreview = form.watch('icon')

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={isEditMode ? t('Edit monitor') : t('Add monitor')}
      description={t(
        'Monitor all streaming requests in one group and control how it appears on the public status page.'
      )}
      contentClassName='sm:max-w-[540px]'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            onClick={() => props.onOpenChange(false)}
          >
            {t('Cancel')}
          </Button>
          <Button type='submit' form={MONITOR_FORM_ID}>
            {isEditMode ? t('Update') : t('Add')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <form
          id={MONITOR_FORM_ID}
          onSubmit={form.handleSubmit(handleSubmit)}
          className='space-y-4'
        >
          <FormField
            control={form.control}
            name='name'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Display name')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder={t('Name shown on the status page')}
                    maxLength={MAX_MONITOR_NAME_LENGTH}
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Visitors only see this name; the underlying group stays private.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='group'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Group')}</FormLabel>
                <FormControl>
                  <Combobox
                    options={groupOptions}
                    value={field.value}
                    onValueChange={(value) => {
                      if (value === null) return
                      field.onChange(value)
                      // The model list is scoped to the group, so any previous
                      // probe model selection may no longer be routable.
                      form.setValue('model', '', { shouldDirty: true })
                    }}
                    placeholder={t('Select a group')}
                    searchPlaceholder={t('Search groups...')}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Monitors all streaming requests routed to this group across every model. Each group can have at most one monitor.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='model'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Probe model')}</FormLabel>
                <FormControl>
                  <Combobox
                    options={modelOptions}
                    value={field.value}
                    onValueChange={(value) => {
                      if (value === null) return
                      field.onChange(value)
                    }}
                    searchPlaceholder={
                      selectedGroup === ''
                        ? t('Select a group first')
                        : t('Search models...')
                    }
                    emptyText={t(
                      'No probe-compatible streaming models available in this group'
                    )}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Used only to send a minimal-token streaming probe when a 5-minute window has no real requests (and for default icon detection). Only streaming chat models are allowed. Hidden on the public page.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='probe_endpoint_type'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Probe endpoint')}</FormLabel>
                <FormControl>
                  <Combobox
                    options={probeEndpointOptions}
                    value={field.value}
                    onValueChange={(value: string | null) => {
                      if (value === null) return
                      const normalized: ProbeEndpointType =
                        normalizeProbeEndpointType(value)
                      field.onChange(normalized)
                    }}
                    placeholder={t('Select a probe endpoint')}
                    searchPlaceholder={t('Search...')}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Defaults to automatic protocol detection. Override this for pass-through channels (such as NewAPI or Sub2API) whose upstream group only accepts a specific endpoint.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='icon'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Icon override')}</FormLabel>
                <div className='flex items-center gap-2'>
                  <span
                    aria-hidden='true'
                    className='flex shrink-0 items-center'
                  >
                    {getLobeIcon(iconPreview, 20)}
                  </span>
                  <FormControl>
                    <Input
                      placeholder={t('Auto-detected from probe model')}
                      {...field}
                    />
                  </FormControl>
                </div>
                <FormDescription>
                  {t(
                    'Leave empty to derive the provider icon from the probe model name.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='uptime_scope'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Success rate window')}</FormLabel>
                <FormControl>
                  <Combobox
                    options={uptimeScopeOptions}
                    value={field.value}
                    onValueChange={(value: string | null) => {
                      if (
                        value !== UPTIME_SCOPE_ALL &&
                        value !== UPTIME_SCOPE_RECENT
                      ) {
                        return
                      }
                      field.onChange(value)
                    }}
                    placeholder={t('Select a success rate window')}
                    searchPlaceholder={t('Search...')}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Last 4 hours counts scored streaming requests across the 48 five-minute trend slots. All historical samples use the retained hourly totals.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='cache_rate_scope'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Cache rate window')}</FormLabel>
                <FormControl>
                  <Combobox
                    options={cacheRateScopeOptions}
                    value={field.value}
                    onValueChange={(value: string | null) => {
                      if (
                        value !== CACHE_RATE_SCOPE_ALL &&
                        value !== CACHE_RATE_SCOPE_PERIOD
                      ) {
                        return
                      }
                      field.onChange(value)
                      if (value === CACHE_RATE_SCOPE_ALL) {
                        form.clearErrors('cache_rate_period_hours')
                      }
                    }}
                    placeholder={t('Select a cache rate window')}
                    searchPlaceholder={t('Search...')}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Defaults to all retained requests for this group. Switch to custom rolling period to calculate cache rate over the recent N hours.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          {selectedCacheScope === CACHE_RATE_SCOPE_PERIOD ? (
            <FormField
              control={form.control}
              name='cache_rate_period_hours'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Cache rate period (hours)')}</FormLabel>
                  <div className='flex flex-wrap items-center gap-1.5'>
                    {availablePresets.map((hours) => (
                      <Button
                        key={hours}
                        type='button'
                        size='sm'
                        variant={
                          selectedPeriodHours === hours ? 'default' : 'outline'
                        }
                        onClick={() =>
                          form.setValue('cache_rate_period_hours', hours, {
                            shouldDirty: true,
                            shouldValidate: true,
                          })
                        }
                      >
                        {t('{{hours}}h', { hours })}
                      </Button>
                    ))}
                  </div>
                  <FormControl>
                    <Input
                      type='number'
                      min={MIN_CACHE_RATE_PERIOD_HOURS}
                      max={maxPeriodHours}
                      step={1}
                      value={field.value}
                      onChange={(event) => {
                        const raw = event.target.value
                        field.onChange(raw === '' ? '' : Number(raw))
                      }}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Enter an integer between 1 and {{max}} hours.', {
                      max: maxPeriodHours,
                    })}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          ) : null}

          <FormField
            control={form.control}
            name='cache_rate_offset'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Cache rate display offset (%)')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    min={MIN_CACHE_RATE_OFFSET}
                    max={MAX_CACHE_RATE_OFFSET}
                    step='any'
                    placeholder='0'
                    value={field.value}
                    onChange={(event) => {
                      const raw = event.target.value
                      field.onChange(raw === '' ? '' : Number(raw))
                    }}
                    onBlur={field.onBlur}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Optional percentage-point adjustment applied only to public display (e.g. +2 turns 81% into 83%). Never affects billing and clamps to 0%–100%.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <FormItem className='flex flex-row items-center justify-between gap-4'>
                <div className='space-y-1'>
                  <FormLabel>{t('Enabled')}</FormLabel>
                  <FormDescription>
                    {t('Disabled monitors are hidden and stop being probed.')}
                  </FormDescription>
                </div>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />
        </form>
      </Form>
    </Dialog>
  )
}
