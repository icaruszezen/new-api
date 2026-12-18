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
        className='mt-3 flex min-w-0 flex-wrap items-center gap-2'
      >
        {props.items.map((item) => (
          <div
            key={item.url}
            data-slot='console-endpoint-chip'
            className='flex w-full max-w-full min-w-0 flex-col items-start gap-1.5 rounded-[8px] border border-slate-200/80 bg-slate-50/75 px-2.5 py-2 transition-colors hover:border-slate-300/90 sm:w-auto sm:flex-row sm:items-center sm:gap-2 sm:p-1 sm:pr-1.5 dark:border-white/[0.08] dark:bg-white/[0.03] dark:hover:border-white/[0.14]'
          >
            <span
              data-slot='console-endpoint-label'
              className='max-w-full shrink-0 truncate rounded-[6px] bg-slate-200/75 px-2 py-1 text-xs font-medium whitespace-nowrap text-slate-700 dark:bg-white/[0.07] dark:text-slate-200'
            >
              {item.description || item.route || t('Default')}
            </span>
            <div className='flex w-full min-w-0 items-center justify-between gap-2 sm:w-auto sm:justify-start'>
              <code className='text-muted-foreground min-w-0 truncate font-mono text-xs'>
                {item.url}
              </code>
              <CopyButton
                value={item.url}
                size='icon'
                className='text-muted-foreground hover:text-foreground size-7 shrink-0 rounded-[6px]'
                aria-label={t('Copy')}
              />
            </div>
          </div>
        ))}
      </div>
    </section>
  )
}
