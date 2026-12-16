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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronDown, ChevronRight } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { PasswordInput } from '@/components/password-input'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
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
import { Separator } from '@/components/ui/separator'
import { Switch } from '@/components/ui/switch'

import { FormDirtyIndicator } from '../../components/form-dirty-indicator'
import { FormNavigationGuard } from '../../components/form-navigation-guard'
import {
  SettingsForm,
  SettingsFormGrid,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../../components/settings-form-layout'
import { SettingsPageFormActions } from '../../components/settings-page-context'
import { SettingsSection } from '../../components/settings-section'
import { useResetForm } from '../../hooks/use-reset-form'
import type { QQBotTarget, SaveQQBotSettingsRequest } from '../../types'
import {
  clearQQBotRecentContacts,
  getQQBotStatus,
  QQBOT_STATUS_QUERY_KEY,
  reconnectQQBot,
  saveQQBotSettings,
  testQQBotNotify,
} from './qqbot-api'
import {
  createQQBotSettingsSchema,
  parseQQBotTargets,
  type QQBotSettingsFormValues,
} from './qqbot-schema'
import { QQBotStatusCard } from './qqbot-status-card'
import { QQBotTargetsEditor } from './qqbot-targets-editor'

export type QQBotSettingsDefaultValues = {
  'qqbot_setting.enabled': boolean
  'qqbot_setting.app_id': string
  'qqbot_setting.sandbox': boolean
  'qqbot_setting.api_base_url': string
  'qqbot_setting.ws_gateway_url': string
  'qqbot_setting.notify_new_ticket': boolean
  'qqbot_setting.notify_user_reply': boolean
  'qqbot_setting.include_ticket_url': boolean
  'qqbot_setting.targets': string
}

type QQBotSettingsSectionProps = {
  defaultValues: QQBotSettingsDefaultValues
}

function toFormValues(
  defaults: QQBotSettingsDefaultValues
): QQBotSettingsFormValues {
  return {
    enabled: Boolean(defaults['qqbot_setting.enabled']),
    appId: defaults['qqbot_setting.app_id'] ?? '',
    appSecret: '',
    sandbox: Boolean(defaults['qqbot_setting.sandbox']),
    apiBaseUrl: defaults['qqbot_setting.api_base_url'] ?? '',
    wsGatewayUrl: defaults['qqbot_setting.ws_gateway_url'] ?? '',
    notifyNewTicket: defaults['qqbot_setting.notify_new_ticket'] ?? true,
    notifyUserReply: Boolean(defaults['qqbot_setting.notify_user_reply']),
    includeTicketUrl: Boolean(defaults['qqbot_setting.include_ticket_url']),
    targets: parseQQBotTargets(defaults['qqbot_setting.targets']),
  }
}

export function QQBotSettingsSection(props: QQBotSettingsSectionProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [advancedOpen, setAdvancedOpen] = useState(
    Boolean(
      props.defaultValues['qqbot_setting.sandbox'] ||
      props.defaultValues['qqbot_setting.api_base_url'] ||
      props.defaultValues['qqbot_setting.ws_gateway_url']
    )
  )
  const [testingTargetKey, setTestingTargetKey] = useState<string | null>(null)

  const statusQuery = useQuery({
    queryKey: QQBOT_STATUS_QUERY_KEY,
    queryFn: getQQBotStatus,
    refetchInterval: 10000,
  })

  const hasStoredSecret = Boolean(statusQuery.data?.data?.has_app_secret)
  const runtimeStatus = statusQuery.data?.data?.status
  const recentContacts = statusQuery.data?.data?.recent_contacts ?? []

  const formDefaults = useMemo(
    () => toFormValues(props.defaultValues),
    [props.defaultValues]
  )

  const schema = useMemo(
    () => createQQBotSettingsSchema(t, hasStoredSecret),
    [t, hasStoredSecret]
  )

  const form = useForm<QQBotSettingsFormValues>({
    resolver: zodResolver(schema),
    defaultValues: formDefaults,
  })

  useResetForm(form, formDefaults)

  const targets =
    useWatch({
      control: form.control,
      name: 'targets',
    }) ?? formDefaults.targets
  const enabledTargetsCount = targets.filter((item) => item.enabled).length
  const hasSavedCredentials =
    Boolean(props.defaultValues['qqbot_setting.app_id']?.trim()) &&
    hasStoredSecret

  const saveMutation = useMutation({
    mutationFn: (request: SaveQQBotSettingsRequest) =>
      saveQQBotSettings(request),
    onSuccess: async (res, variables) => {
      if (!res.success) {
        toast.error(res.message || t('Failed to save QQ Bot settings'))
        return
      }
      toast.success(t('QQ Bot settings saved successfully'))
      form.reset({
        enabled: variables.enabled,
        appId: variables.app_id,
        appSecret: '',
        sandbox: variables.sandbox,
        apiBaseUrl: variables.api_base_url,
        wsGatewayUrl: variables.ws_gateway_url,
        notifyNewTicket: variables.notify_new_ticket,
        notifyUserReply: variables.notify_user_reply,
        includeTicketUrl: variables.include_ticket_url,
        targets: variables.targets,
      })
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['system-options'] }),
        queryClient.invalidateQueries({ queryKey: QQBOT_STATUS_QUERY_KEY }),
      ])
    },
    onError: (err) => {
      toast.error(
        err instanceof Error ? err.message : t('Failed to save QQ Bot settings')
      )
    },
  })

  const reconnectMutation = useMutation({
    mutationFn: () => reconnectQQBot(),
    onSuccess: async (res) => {
      if (!res.success) {
        toast.error(res.message || t('Failed to reconnect QQ Bot'))
        return
      }
      toast.success(t('QQ Bot WebSocket reconnection triggered'))
      await queryClient.invalidateQueries({ queryKey: QQBOT_STATUS_QUERY_KEY })
    },
    onError: (err) => {
      toast.error(
        err instanceof Error ? err.message : t('Failed to reconnect QQ Bot')
      )
    },
  })

  const testAllMutation = useMutation({
    mutationFn: () => testQQBotNotify(),
    onSuccess: (res) => {
      if (!res.success) {
        toast.error(res.message || t('Failed to send test notification'))
        return
      }
      toast.success(res.message || t('Test notification sent successfully'))
    },
    onError: (err) => {
      toast.error(
        err instanceof Error
          ? err.message
          : t('Failed to send test notification')
      )
    },
  })

  const clearRecentMutation = useMutation({
    mutationFn: () => clearQQBotRecentContacts(),
    onSuccess: async (res) => {
      if (!res.success) {
        toast.error(res.message || t('Failed to clear recent interactions'))
        return
      }
      toast.success(t('Recent interactions cleared'))
      await queryClient.invalidateQueries({ queryKey: QQBOT_STATUS_QUERY_KEY })
    },
    onError: (err) => {
      toast.error(
        err instanceof Error
          ? err.message
          : t('Failed to clear recent interactions')
      )
    },
  })

  const handleTestSingleTarget = async (target: QQBotTarget) => {
    const key = `${target.type}:${target.openid}`
    setTestingTargetKey(key)
    try {
      const res = await testQQBotNotify({
        type: target.type,
        openid: target.openid,
      })
      if (!res.success) {
        toast.error(res.message || t('Failed to send test notification'))
        return
      }
      toast.success(res.message || t('Test notification sent successfully'))
    } catch (err) {
      toast.error(
        err instanceof Error
          ? err.message
          : t('Failed to send test notification')
      )
    } finally {
      setTestingTargetKey(null)
    }
  }

  const onSubmit = async (values: QQBotSettingsFormValues) => {
    await saveMutation.mutateAsync({
      enabled: values.enabled,
      app_id: values.appId.trim(),
      app_secret: values.appSecret.trim(),
      sandbox: values.sandbox,
      api_base_url: values.apiBaseUrl.trim(),
      ws_gateway_url: values.wsGatewayUrl.trim(),
      notify_new_ticket: values.notifyNewTicket,
      notify_user_reply: values.notifyUserReply,
      include_ticket_url: values.includeTicketUrl,
      targets: values.targets.map((item) => ({
        type: item.type,
        openid: item.openid.trim(),
        remark: item.remark.trim(),
        enabled: item.enabled,
      })),
    })
  }

  const isDirty = form.formState.isDirty
  const isSaving = saveMutation.isPending || form.formState.isSubmitting

  return (
    <SettingsSection title={t('QQ Bot')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)} autoComplete='off'>
          <FormDirtyIndicator isDirty={isDirty} />
          <FormNavigationGuard when={isDirty} />
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            onReset={() => form.reset(formDefaults)}
            isSaving={isSaving}
            isSaveDisabled={!isDirty}
            isResetDisabled={!isDirty}
            saveLabel='Save QQ Bot Settings'
          />

          <QQBotStatusCard
            status={runtimeStatus}
            isLoading={statusQuery.isFetching}
            isDirty={isDirty}
            isReconnecting={reconnectMutation.isPending}
            isTesting={testAllMutation.isPending}
            canReconnect={
              Boolean(props.defaultValues['qqbot_setting.enabled']) &&
              hasSavedCredentials
            }
            canSendTest={hasSavedCredentials && enabledTargetsCount > 0}
            onRefresh={() => {
              void statusQuery.refetch()
            }}
            onReconnect={() => {
              reconnectMutation.mutate()
            }}
            onSendTest={() => {
              testAllMutation.mutate()
            }}
          />

          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Enable QQ Bot')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Connect to the official QQ Open Platform v2 WebSocket gateway and enable QQ Bot ticket notifications.'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    disabled={isSaving}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          <SettingsFormGrid>
            <FormField
              control={form.control}
              name='appId'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('QQ Bot AppID')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder={t('Enter QQ Bot AppID')}
                      autoComplete='off'
                      {...field}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('AppID from the QQ Open Platform developer console.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='appSecret'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('QQ Bot AppSecret')}</FormLabel>
                  <FormControl>
                    <PasswordInput
                      placeholder={
                        hasStoredSecret
                          ? t('Configured (leave blank to keep unchanged)')
                          : t('Enter QQ Bot AppSecret')
                      }
                      autoComplete='new-password'
                      {...field}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Stored securely on the server and never returned in plaintext.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </SettingsFormGrid>

          <Separator data-settings-form-span='full' />

          <div data-settings-form-span='full' className='space-y-1'>
            <h4 className='text-sm font-semibold'>
              {t('Ticket Notification Rules')}
            </h4>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Choose which ticket events trigger asynchronous plain-text QQ Bot notifications.'
              )}
            </p>
          </div>

          <FormField
            control={form.control}
            name='notifyNewTicket'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Notify on New Ticket')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Send a QQ Bot notification whenever a user creates a new support ticket.'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    disabled={isSaving}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          <FormField
            control={form.control}
            name='notifyUserReply'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Notify on User Ticket Reply')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Also send a QQ Bot notification when a user posts a follow-up reply to an open ticket.'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    disabled={isSaving}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          <FormField
            control={form.control}
            name='includeTicketUrl'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Include Admin Ticket Link')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Append the Ticket Management URL to notifications. Disabled by default because QQ Bot rejects non-whitelisted URLs.'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    disabled={isSaving}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          <Separator data-settings-form-span='full' />

          <QQBotTargetsEditor
            targets={targets}
            recentContacts={recentContacts}
            isDirty={isDirty}
            canSendTest={hasSavedCredentials}
            testingTargetKey={testingTargetKey}
            isClearingRecent={clearRecentMutation.isPending}
            isRefreshingRecent={statusQuery.isFetching}
            onChangeTargets={(next) => {
              form.setValue('targets', next, {
                shouldDirty: true,
                shouldValidate: true,
              })
            }}
            onTestTarget={(target) => {
              void handleTestSingleTarget(target)
            }}
            onRefreshRecent={() => {
              void statusQuery.refetch()
            }}
            onClearRecent={() => {
              clearRecentMutation.mutate()
            }}
          />

          <Separator data-settings-form-span='full' />

          <Collapsible
            open={advancedOpen}
            onOpenChange={setAdvancedOpen}
            data-settings-form-span='full'
            className='border-border rounded-xl border p-4'
          >
            <CollapsibleTrigger
              render={
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  className='h-auto w-full justify-between px-0 py-0 hover:bg-transparent'
                />
              }
            >
              <span className='text-sm font-semibold'>
                {t('Advanced Gateway Options')}
              </span>
              {advancedOpen ? (
                <ChevronDown className='size-4' aria-hidden='true' />
              ) : (
                <ChevronRight className='size-4' aria-hidden='true' />
              )}
            </CollapsibleTrigger>

            <CollapsibleContent className='pt-4'>
              <div className='flex flex-col gap-4'>
                <FormField
                  control={form.control}
                  name='sandbox'
                  render={({ field }) => (
                    <SettingsSwitchItem>
                      <SettingsSwitchContent>
                        <FormLabel>{t('Use Sandbox Environment')}</FormLabel>
                        <FormDescription>
                          {t(
                            'Route OpenAPI requests to https://sandbox.api.sgroup.qq.com when no custom API Base URL is configured.'
                          )}
                        </FormDescription>
                      </SettingsSwitchContent>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                          disabled={isSaving}
                        />
                      </FormControl>
                    </SettingsSwitchItem>
                  )}
                />

                <SettingsFormGrid>
                  <FormField
                    control={form.control}
                    name='apiBaseUrl'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Custom API Base URL')}</FormLabel>
                        <FormControl>
                          <Input
                            placeholder='https://api.bot.qq.com'
                            autoComplete='off'
                            {...field}
                          />
                        </FormControl>
                        <FormDescription>
                          {t(
                            'Optional override for QQ Bot OpenAPI base URL (leave blank to use the official endpoint).'
                          )}
                        </FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />

                  <FormField
                    control={form.control}
                    name='wsGatewayUrl'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>
                          {t('Custom WebSocket Gateway URL')}
                        </FormLabel>
                        <FormControl>
                          <Input
                            placeholder='wss://api.bot.qq.com/websocket/'
                            autoComplete='off'
                            {...field}
                          />
                        </FormControl>
                        <FormDescription>
                          {t(
                            'Optional explicit WSS gateway address (leave blank to fetch automatically via GET /gateway).'
                          )}
                        </FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                </SettingsFormGrid>
              </div>
            </CollapsibleContent>
          </Collapsible>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
