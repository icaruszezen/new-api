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
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import type { ApiInfoItem } from '@/features/dashboard/types'
import { cn } from '@/lib/utils'

import { CONSOLE_GLASS_CARD_CLASS } from '../lib/surface'

type ConsoleEndpointChipsProps = {
  items: ApiInfoItem[]
}

export function ConsoleEndpointChips(props: ConsoleEndpointChipsProps) {
  const { t } = useTranslation()

  if (props.items.length === 0) return null

  return (
    <section
      data-slot='console-access-routes'
      aria-label={t('Access Routes')}
      className={cn(CONSOLE_GLASS_CARD_CLASS, 'px-5 py-4')}
    >
      <h2 className='text-foreground text-[15px] font-semibold tracking-tight'>
        {t('Access Routes')}
      </h2>
      <div
        data-slot='console-endpoint-chips'
        className='mt-3 flex min-w-0 flex-wrap items-center gap-2.5'
      >
        {props.items.map((item) => (
          <div
            key={item.url}
            data-slot='console-endpoint-chip'
            className='flex w-full max-w-full min-w-0 flex-col items-start gap-1 rounded-[8px] border border-slate-200/85 bg-slate-100/70 px-3 py-2 transition-colors hover:border-slate-300/90 hover:bg-slate-100 sm:inline-flex sm:h-[34px] sm:w-auto sm:flex-row sm:items-center sm:gap-2.5 sm:py-0 dark:border-white/[0.08] dark:bg-[#1a2436]/85 dark:hover:border-white/[0.14] dark:hover:bg-[#1f2b40]'
          >
            <span
              data-slot='console-endpoint-label'
              className='max-w-full shrink-0 truncate text-[12.5px] font-semibold whitespace-nowrap text-slate-700 dark:text-slate-200'
            >
              {item.description || item.route || t('Default')}
            </span>
            <div className='flex w-full min-w-0 items-center justify-between gap-1.5 sm:w-auto sm:justify-start'>
              <code className='min-w-0 truncate font-mono text-xs text-slate-500 dark:text-slate-400'>
                {item.url}
              </code>
              <CopyButton
                value={item.url}
                size='icon'
                className='size-6 shrink-0 rounded-[6px] text-slate-400 hover:bg-slate-200/60 hover:text-slate-700 dark:text-slate-500 dark:hover:bg-white/[0.06] dark:hover:text-slate-200 [&_svg]:size-3.5'
                aria-label={t('Copy')}
              />
            </div>
          </div>
        ))}
      </div>
    </section>
  )
}
