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
import { ChevronsUpDown } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { RatioTag } from '@/skins/next/pricing/components/ratio-tag'

import type { GroupPickerOption } from '../lib/group-picker'
import { GroupPickerDialog } from './group-picker-dialog'

export type GroupPickerFieldProps = {
  options: GroupPickerOption[]
  value?: string
  onValueChange: (value: string) => void
  placeholder?: string
  disabled?: boolean
}

export function GroupPickerField(props: GroupPickerFieldProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const selected = props.options.find((option) => option.value === props.value)
  const isAuto = selected?.value === 'auto'
  const placeholder = props.placeholder || t('Select a group')
  const selectedLabel = isAuto
    ? t('Cross-group')
    : selected?.label || placeholder

  return (
    <div className='w-full'>
      <Button
        type='button'
        variant='outline'
        aria-haspopup='dialog'
        aria-expanded={open}
        aria-label={placeholder}
        disabled={props.disabled}
        data-slot='next-group-picker-trigger'
        onClick={() => setOpen(true)}
        className={cn(
          'h-auto min-h-16 w-full justify-between gap-2 rounded-[12px] border border-slate-200/95 bg-white px-4 py-3 text-start font-normal shadow-none transition-colors hover:border-slate-300 hover:bg-slate-50/75 hover:text-slate-900 focus-visible:border-teal-500/75 focus-visible:ring-[3px] focus-visible:ring-teal-500/18 sm:min-h-20 sm:gap-3 dark:border-white/[0.11] dark:bg-[#0e1623] dark:hover:border-white/[0.18] dark:hover:bg-[#111b2a] dark:hover:text-slate-100 dark:focus-visible:border-teal-400/75 dark:focus-visible:ring-teal-400/20',
          selected
            ? 'text-slate-900 dark:text-slate-100'
            : 'text-slate-600 dark:text-slate-300'
        )}
      >
        <span className='flex min-w-0 flex-1 items-center justify-between gap-2 sm:gap-3'>
          <span className='min-w-0'>
            <span
              className={cn(
                'block truncate text-[15px]',
                selected ? 'font-medium' : 'font-normal'
              )}
            >
              {selectedLabel}
            </span>
            {selected?.desc ? (
              <span className='mt-0.5 block truncate text-xs text-slate-500 dark:text-slate-400'>
                {selected.desc}
              </span>
            ) : null}
          </span>
          {typeof selected?.ratio === 'number' ? (
            <span className='hidden sm:block'>
              <RatioTag ratio={selected.ratio} />
            </span>
          ) : null}
        </span>
        <ChevronsUpDown
          aria-hidden='true'
          className='size-4 shrink-0 text-slate-400 dark:text-slate-500'
        />
      </Button>
      <GroupPickerDialog
        open={open}
        onOpenChange={setOpen}
        options={props.options}
        value={props.value}
        title={placeholder}
        onSelect={(group) => {
          props.onValueChange(group)
          setOpen(false)
        }}
      />
    </div>
  )
}
