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
  Check,
  Loader2,
  MessageSquare,
  Plus,
  RefreshCw,
  Send,
  Trash2,
  Users,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'

import type {
  QQBotRecentContact,
  QQBotTarget,
  QQBotTargetType,
} from '../../types'
import { isValidQQBotOpenID, QQBOT_MAX_TARGETS } from './qqbot-schema'

type QQBotTargetsEditorProps = {
  targets: QQBotTarget[]
  recentContacts: QQBotRecentContact[]
  isDirty: boolean
  canSendTest: boolean
  testingTargetKey: string | null
  isClearingRecent: boolean
  isRefreshingRecent: boolean
  onChangeTargets: (next: QQBotTarget[]) => void
  onTestTarget: (target: QQBotTarget) => void
  onRefreshRecent: () => void
  onClearRecent: () => void
}

function targetKey(type: QQBotTargetType, openid: string): string {
  return `${type}:${openid.trim()}`
}

export function QQBotTargetsEditor(props: QQBotTargetsEditorProps) {
  const { t } = useTranslation()
  const [draftType, setDraftType] = useState<QQBotTargetType>('c2c')
  const [draftOpenId, setDraftOpenId] = useState('')
  const [draftRemark, setDraftRemark] = useState('')
  const [draftError, setDraftError] = useState('')

  const existingKeys = new Set(
    props.targets.map((item) => targetKey(item.type, item.openid))
  )

  const handleAddManualTarget = () => {
    const trimmedOpenId = draftOpenId.trim()
    if (!trimmedOpenId) {
      setDraftError(t('OpenID is required'))
      return
    }
    if (!isValidQQBotOpenID(trimmedOpenId)) {
      setDraftError(t('OpenID contains unsupported characters'))
      return
    }
    if (props.targets.length >= QQBOT_MAX_TARGETS) {
      setDraftError(t('At most 50 notification targets are allowed'))
      return
    }
    if (existingKeys.has(targetKey(draftType, trimmedOpenId))) {
      setDraftError(t('This target is already in the list'))
      return
    }

    setDraftError('')
    props.onChangeTargets([
      ...props.targets,
      {
        type: draftType,
        openid: trimmedOpenId,
        remark: draftRemark.trim(),
        enabled: true,
      },
    ])
    setDraftOpenId('')
    setDraftRemark('')
  }

  const handleAddRecentContact = (contact: QQBotRecentContact) => {
    if (existingKeys.has(targetKey(contact.type, contact.openid))) return
    if (props.targets.length >= QQBOT_MAX_TARGETS) {
      setDraftError(t('At most 50 notification targets are allowed'))
      return
    }
    setDraftError('')
    props.onChangeTargets([
      ...props.targets,
      {
        type: contact.type,
        openid: contact.openid,
        remark:
          contact.type === 'group' ? t('QQ Group') : t('Direct Message (C2C)'),
        enabled: true,
      },
    ])
  }

  const handleToggleTarget = (index: number, enabled: boolean) => {
    const next = props.targets.map((item, idx) =>
      idx === index ? { ...item, enabled } : item
    )
    props.onChangeTargets(next)
  }

  const handleUpdateRemark = (index: number, remark: string) => {
    const next = props.targets.map((item, idx) =>
      idx === index ? { ...item, remark } : item
    )
    props.onChangeTargets(next)
  }

  const handleRemoveTarget = (index: number) => {
    props.onChangeTargets(props.targets.filter((_, idx) => idx !== index))
  }

  return (
    <div data-settings-form-span='full' className='flex min-w-0 flex-col gap-5'>
      {/* Configured targets */}
      <div className='flex min-w-0 flex-col gap-3'>
        <div className='space-y-0.5'>
          <Label className='text-sm font-semibold'>
            {t('Notification Targets')}
          </Label>
          <p className='text-muted-foreground text-xs'>
            {t(
              'Configure QQ direct-chat user_openid or QQ group_openid recipients for ticket notifications.'
            )}
          </p>
        </div>

        {/* Manual add bar */}
        <div className='bg-muted/30 border-border flex min-w-0 flex-col gap-2 rounded-lg border p-3 sm:flex-row sm:items-end'>
          <div className='space-y-1 sm:w-40'>
            <Label htmlFor='qqbot-new-target-type' className='text-xs'>
              {t('Target Type')}
            </Label>
            <NativeSelect
              id='qqbot-new-target-type'
              value={draftType}
              onChange={(event) => {
                setDraftType(event.target.value as QQBotTargetType)
                setDraftError('')
              }}
              className='w-full'
            >
              <NativeSelectOption value='c2c'>
                {t('Direct Message (C2C)')}
              </NativeSelectOption>
              <NativeSelectOption value='group'>
                {t('QQ Group')}
              </NativeSelectOption>
            </NativeSelect>
          </div>

          <div className='min-w-0 flex-1 space-y-1'>
            <Label htmlFor='qqbot-new-target-openid' className='text-xs'>
              {draftType === 'group' ? 'group_openid' : 'user_openid'}
            </Label>
            <Input
              id='qqbot-new-target-openid'
              value={draftOpenId}
              onChange={(event) => {
                setDraftOpenId(event.target.value)
                setDraftError('')
              }}
              placeholder={
                draftType === 'group'
                  ? t('Enter QQ group_openid')
                  : t('Enter QQ user_openid')
              }
              autoComplete='off'
            />
          </div>

          <div className='min-w-0 space-y-1 sm:w-44'>
            <Label htmlFor='qqbot-new-target-remark' className='text-xs'>
              {t('Remark (Optional)')}
            </Label>
            <Input
              id='qqbot-new-target-remark'
              value={draftRemark}
              onChange={(event) => setDraftRemark(event.target.value)}
              placeholder={t('e.g. On-call Admin')}
              autoComplete='off'
            />
          </div>

          <Button
            type='button'
            size='sm'
            variant='secondary'
            onClick={handleAddManualTarget}
            className='shrink-0'
          >
            <Plus className='size-3.5' aria-hidden='true' />
            <span>{t('Add Target')}</span>
          </Button>
        </div>

        {draftError ? (
          <p className='text-destructive text-xs' role='alert'>
            {draftError}
          </p>
        ) : null}

        {props.targets.length === 0 ? (
          <div className='border-border text-muted-foreground rounded-lg border border-dashed p-4 text-center text-xs'>
            {t(
              'No notification targets configured yet. Add an OpenID manually or pick one from recent WebSocket interactions below.'
            )}
          </div>
        ) : (
          <div className='flex min-w-0 flex-col gap-2'>
            {props.targets.map((target, index) => {
              const key = targetKey(target.type, target.openid)
              const isTestingRow = props.testingTargetKey === key
              return (
                <div
                  key={key}
                  className='bg-card border-border flex min-w-0 flex-col gap-3 rounded-lg border p-3 sm:flex-row sm:items-center sm:justify-between'
                >
                  <div className='flex min-w-0 flex-1 flex-col gap-1.5'>
                    <div className='flex flex-wrap items-center gap-2'>
                      <Badge variant='outline' className='gap-1'>
                        {target.type === 'group' ? (
                          <Users className='size-3' aria-hidden='true' />
                        ) : (
                          <MessageSquare
                            className='size-3'
                            aria-hidden='true'
                          />
                        )}
                        {target.type === 'group'
                          ? t('QQ Group')
                          : t('Direct Message (C2C)')}
                      </Badge>
                      <code className='bg-muted max-w-full rounded px-1.5 py-0.5 font-mono text-xs break-all'>
                        {target.openid}
                      </code>
                    </div>
                    <Input
                      value={target.remark}
                      onChange={(event) =>
                        handleUpdateRemark(index, event.target.value)
                      }
                      placeholder={t('Add remark...')}
                      aria-label={t('Target remark')}
                      className='h-7 max-w-xs text-xs'
                    />
                  </div>

                  <div className='flex shrink-0 flex-wrap items-center gap-2'>
                    <Switch
                      checked={target.enabled}
                      onCheckedChange={(checked) =>
                        handleToggleTarget(index, checked)
                      }
                      aria-label={t('Enable target {{openid}}', {
                        openid: target.openid,
                      })}
                    />
                    <Button
                      type='button'
                      size='sm'
                      variant='outline'
                      disabled={
                        !props.canSendTest || props.isDirty || isTestingRow
                      }
                      onClick={() => props.onTestTarget(target)}
                    >
                      {isTestingRow ? (
                        <Loader2
                          className='size-3.5 animate-spin'
                          aria-hidden='true'
                        />
                      ) : (
                        <Send className='size-3.5' aria-hidden='true' />
                      )}
                      <span>{t('Test')}</span>
                    </Button>
                    <Button
                      type='button'
                      size='sm'
                      variant='ghost'
                      onClick={() => handleRemoveTarget(index)}
                      aria-label={t('Remove target {{openid}}', {
                        openid: target.openid,
                      })}
                    >
                      <Trash2
                        className='text-destructive size-3.5'
                        aria-hidden='true'
                      />
                    </Button>
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </div>

      {/* Recent WebSocket interactions discovery */}
      <div className='bg-muted/20 border-border flex min-w-0 flex-col gap-3 rounded-xl border p-4'>
        <div className='flex flex-wrap items-start justify-between gap-2'>
          <div className='min-w-0 space-y-0.5'>
            <Label className='text-sm font-semibold'>
              {t('Recent WebSocket Interactions')}
            </Label>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Message the bot directly or @mention it in a QQ group (for example, send /id or /ping) to capture its OpenID here automatically.'
              )}
            </p>
          </div>
          <div className='flex shrink-0 items-center gap-2'>
            <Button
              type='button'
              size='sm'
              variant='outline'
              onClick={props.onRefreshRecent}
              disabled={props.isRefreshingRecent}
            >
              <RefreshCw
                className={
                  props.isRefreshingRecent
                    ? 'size-3.5 animate-spin'
                    : 'size-3.5'
                }
                aria-hidden='true'
              />
              <span>{t('Refresh')}</span>
            </Button>
            {props.recentContacts.length > 0 ? (
              <Button
                type='button'
                size='sm'
                variant='ghost'
                onClick={props.onClearRecent}
                disabled={props.isClearingRecent}
              >
                <Trash2 className='size-3.5' aria-hidden='true' />
                <span>{t('Clear')}</span>
              </Button>
            ) : null}
          </div>
        </div>

        {props.recentContacts.length === 0 ? (
          <p className='text-muted-foreground py-2 text-xs'>
            {t(
              'No recent conversations captured yet. Once connected, new C2C or group events will appear here for one-click selection.'
            )}
          </p>
        ) : (
          <div className='flex min-w-0 flex-col gap-2'>
            {props.recentContacts.map((contact) => {
              const key = targetKey(contact.type, contact.openid)
              const alreadyAdded = existingKeys.has(key)
              return (
                <div
                  key={key}
                  className='bg-card border-border flex min-w-0 flex-col gap-2 rounded-lg border p-3 sm:flex-row sm:items-center sm:justify-between'
                >
                  <div className='min-w-0 flex-1 space-y-1'>
                    <div className='flex flex-wrap items-center gap-2'>
                      <Badge variant='secondary'>
                        {contact.type === 'group'
                          ? t('QQ Group')
                          : t('Direct Message (C2C)')}
                      </Badge>
                      <code className='font-mono text-xs break-all'>
                        {contact.openid}
                      </code>
                      <CopyButton value={contact.openid} size='sm' />
                    </div>
                    <div className='text-muted-foreground flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs'>
                      <span>{contact.event_type}</span>
                      {contact.preview ? (
                        <span className='max-w-xs truncate'>
                          {contact.preview}
                        </span>
                      ) : null}
                      {contact.last_seen_at ? (
                        <span>
                          {dayjs
                            .unix(contact.last_seen_at)
                            .format('YYYY-MM-DD HH:mm:ss')}
                        </span>
                      ) : null}
                    </div>
                  </div>

                  <Button
                    type='button'
                    size='sm'
                    variant={alreadyAdded ? 'outline' : 'secondary'}
                    disabled={alreadyAdded}
                    onClick={() => handleAddRecentContact(contact)}
                    className='shrink-0'
                  >
                    {alreadyAdded ? (
                      <>
                        <Check className='size-3.5' aria-hidden='true' />
                        <span>{t('Added')}</span>
                      </>
                    ) : (
                      <>
                        <Plus className='size-3.5' aria-hidden='true' />
                        <span>{t('Add as Target')}</span>
                      </>
                    )}
                  </Button>
                </div>
              )
            })}
          </div>
        )}
      </div>
    </div>
  )
}
