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
import { useQuery } from '@tanstack/react-query'
import { ChevronDown } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { getApiKey, updateApiKey } from '@/features/keys/api'
import { ERROR_MESSAGES, SUCCESS_MESSAGES } from '@/features/keys/constants'
import type { ApiKey } from '@/features/keys/types'
import { getUserGroups } from '@/lib/api'
import { cn } from '@/lib/utils'

import { buildApiKeyGroupUpdatePayload } from '../lib/group-update'
import { GroupPickerDialog } from './group-picker-dialog'

type ConsoleKeyGroupCellProps = {
  apiKey: ApiKey
  ratio?: number | string | null
  onSwitched: () => void
  className?: string
}

export function ConsoleKeyGroupCell(props: ConsoleKeyGroupCellProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [pendingGroup, setPendingGroup] = useState<string | null>(null)
  const currentGroup = props.apiKey.group ?? ''
  const groupName = currentGroup.trim()
  const label = groupName === 'auto' ? t('Cross-group') : groupName || '-'

  const groupsQuery = useQuery({
    queryKey: ['user-groups'],
    queryFn: getUserGroups,
    enabled: open,
  })

  const groups = Object.entries(groupsQuery.data?.data ?? {}).map(
    ([value, info]) => ({
      value,
      label: value,
      desc: info.desc || value,
      ratio: info.ratio,
    })
  )

  const closePicker = () => {
    setOpen(false)
  }

  const handleOpenChange = (nextOpen: boolean) => {
    if (pendingGroup && !nextOpen) return
    if (nextOpen) {
      setOpen(true)
      return
    }
    closePicker()
  }

  const handleSelect = async (nextGroup: string) => {
    if (pendingGroup) return
    if (nextGroup === currentGroup) {
      closePicker()
      return
    }

    setPendingGroup(nextGroup)
    try {
      const latest = await getApiKey(props.apiKey.id)
      const source = latest.success && latest.data ? latest.data : props.apiKey
      const result = await updateApiKey(
        buildApiKeyGroupUpdatePayload(source, nextGroup)
      )
      if (result.success) {
        toast.success(t(SUCCESS_MESSAGES.API_KEY_UPDATED))
        props.onSwitched()
        closePicker()
      } else {
        toast.error(result.message || t(ERROR_MESSAGES.UPDATE_FAILED))
      }
    } catch {
      toast.error(t(ERROR_MESSAGES.UNEXPECTED))
    } finally {
      setPendingGroup(null)
    }
  }

  return (
    <>
      <button
        type='button'
        data-slot='console-key-group-cell'
        aria-haspopup='dialog'
        aria-expanded={open}
        aria-label={t('Switch group')}
        title={label}
        className={cn(
          'inline-flex h-[30px] max-w-full min-w-0 cursor-pointer items-center gap-1.5 rounded-[8px] border border-slate-200/90 bg-slate-50/85 px-2.5 text-start transition-colors hover:border-slate-300 hover:bg-slate-100/90 dark:border-white/[0.09] dark:bg-[#1a2436]/90 dark:hover:border-white/[0.16] dark:hover:bg-[#202c42]',
          open &&
            'border-teal-400/60 bg-slate-100/90 dark:border-teal-400/45 dark:bg-[#202c42]',
          props.className
        )}
        onClick={() => handleOpenChange(true)}
      >
        <span
          data-slot='console-key-group-name'
          className='min-w-0 truncate text-[12.5px] font-normal text-slate-700 dark:text-slate-200'
        >
          {label}
        </span>
        {typeof props.ratio === 'number' ? (
          <span
            data-slot='console-key-group-ratio'
            className='inline-flex shrink-0 items-center rounded-[4px] bg-slate-200/80 px-1.5 py-0.5 font-mono text-[11px] leading-none font-medium text-slate-600 tabular-nums dark:bg-white/[0.08] dark:text-slate-300'
          >
            {props.ratio}x
          </span>
        ) : null}
        <ChevronDown
          aria-hidden='true'
          data-slot='console-key-group-chevrons'
          className='size-3.5 shrink-0 text-slate-400'
        />
      </button>
      <GroupPickerDialog
        open={open}
        onOpenChange={handleOpenChange}
        options={groups}
        value={currentGroup}
        title={t('Switch group')}
        isOptionsLoading={groupsQuery.isLoading}
        pendingValue={pendingGroup}
        onSelect={(group) => {
          void handleSelect(group)
        }}
      />
    </>
  )
}
