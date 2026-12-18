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
import { Link } from '@tanstack/react-router'
import {
  BookOpen,
  CreditCard,
  FileText,
  Gift,
  KeyRound,
  UserRound,
  Wallet,
  type LucideIcon,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'
import { USAGE_LOGS_DEFAULT_SECTION } from '@/features/usage-logs/section-registry'
import { cn } from '@/lib/utils'

import { CONSOLE_GLASS_CARD_CLASS } from '../lib/surface'

type ConsoleSidebarProps = {
  walletBalance: string
  runwayDescription: string
  loading: boolean
  docsLink?: string
}

const NAV_ITEM_BASE_CLASS =
  'flex min-w-0 items-center gap-2.5 rounded-[8px] px-3 py-2 text-[13.5px] transition-colors focus-visible:ring-2 focus-visible:ring-teal-500/50 focus-visible:outline-none'

const NAV_ITEM_ACTIVE_CLASS =
  'bg-teal-500/12 font-medium text-teal-700 dark:bg-teal-400/14 dark:text-teal-300'

const NAV_ITEM_IDLE_CLASS =
  'text-muted-foreground hover:bg-slate-900/[0.04] hover:text-foreground dark:hover:bg-white/[0.05] dark:hover:text-slate-100'

type SidebarRouteItemProps = {
  label: string
  icon: LucideIcon
  to:
    | '/dashboard/$section'
    | '/wallet'
    | '/profile'
    | '/usage-logs/$section'
    | '/invite'
  params?: { section: string }
  active?: boolean
}

function SidebarRouteItem(props: SidebarRouteItemProps) {
  const Icon = props.icon

  return (
    <Link
      to={props.to}
      params={props.params}
      aria-current={props.active ? 'page' : undefined}
      className={cn(
        NAV_ITEM_BASE_CLASS,
        props.active ? NAV_ITEM_ACTIVE_CLASS : NAV_ITEM_IDLE_CLASS
      )}
    >
      <Icon
        className={cn(
          'size-4 shrink-0',
          props.active
            ? 'text-teal-600 dark:text-teal-300'
            : 'text-muted-foreground/85'
        )}
        aria-hidden='true'
      />
      <span className='truncate'>{props.label}</span>
    </Link>
  )
}

export function ConsoleSidebar(props: ConsoleSidebarProps) {
  const { t } = useTranslation()

  return (
    <aside
      data-slot='console-sidebar'
      aria-label={t('Console navigation')}
      className={cn(CONSOLE_GLASS_CARD_CLASS, 'p-3.5 lg:h-full')}
    >
      <div className='flex flex-col gap-4 lg:sticky lg:top-20'>
        <Link
          to='/wallet'
          data-slot='console-wallet-card'
          className={cn(
            'group block rounded-[10px] border p-3.5 transition-colors focus-visible:ring-2 focus-visible:ring-teal-500/50 focus-visible:outline-none',
            'border-slate-200/80 bg-slate-50/75 hover:border-teal-400/55 hover:bg-white/95',
            'dark:border-white/[0.07] dark:bg-white/[0.03] dark:hover:border-teal-400/35 dark:hover:bg-white/[0.06]'
          )}
        >
          <div className='flex items-center justify-between gap-2'>
            <h2 className='text-muted-foreground text-xs font-medium'>
              {t('Wallet balance')}
            </h2>
            <Wallet
              className='text-muted-foreground/80 size-4 shrink-0 transition-colors group-hover:text-teal-600 dark:group-hover:text-teal-300'
              aria-hidden='true'
            />
          </div>
          {props.loading ? (
            <Skeleton className='mt-2.5 h-8 w-28' />
          ) : (
            <p className='text-foreground mt-2.5 text-[26px] leading-tight font-bold tracking-tight tabular-nums'>
              {props.walletBalance}
            </p>
          )}
          <p className='text-muted-foreground mt-1.5 truncate text-xs'>
            {props.runwayDescription}
          </p>
        </Link>

        <nav
          aria-label={t('Quick actions')}
          className='grid grid-cols-2 gap-1 sm:grid-cols-3 lg:flex lg:flex-col lg:gap-1'
        >
          <SidebarRouteItem
            label={t('Key Management')}
            icon={KeyRound}
            to='/dashboard/$section'
            params={{ section: 'overview' }}
            active
          />
          <SidebarRouteItem
            label={t('Recharge')}
            icon={CreditCard}
            to='/wallet'
          />
          <SidebarRouteItem
            label={t('Personal Center')}
            icon={UserRound}
            to='/profile'
          />
          <SidebarRouteItem
            label={t('Usage records')}
            icon={FileText}
            to='/usage-logs/$section'
            params={{ section: USAGE_LOGS_DEFAULT_SECTION }}
          />
          <SidebarRouteItem
            label={t('Referral Rebate')}
            icon={Gift}
            to='/invite'
          />
          <a
            href={props.docsLink || '/docs'}
            target={props.docsLink ? '_blank' : undefined}
            rel={props.docsLink ? 'noopener noreferrer' : undefined}
            className={cn(NAV_ITEM_BASE_CLASS, NAV_ITEM_IDLE_CLASS)}
          >
            <BookOpen
              className='text-muted-foreground/85 size-4 shrink-0'
              aria-hidden='true'
            />
            <span className='truncate'>{t('Usage docs')}</span>
          </a>
        </nav>
      </div>
    </aside>
  )
}
