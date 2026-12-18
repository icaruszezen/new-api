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
import { Braces, Database, Send, type LucideIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

import type { ConsoleOverviewStats } from '../hooks/use-console-overview-stats'
import { CONSOLE_GLASS_CARD_CLASS } from '../lib/surface'

type StatCardProps = {
  title: string
  value: string
  description: string
  icon: LucideIcon
  loading: boolean
}

function StatCard(props: StatCardProps) {
  const Icon = props.icon

  return (
    <article
      data-slot='console-stat-cell'
      className={cn(
        CONSOLE_GLASS_CARD_CLASS,
        'flex min-w-0 flex-col justify-between px-5 py-4.5'
      )}
    >
      <div className='flex items-start justify-between gap-3'>
        <h2 className='text-muted-foreground text-[13px] font-medium'>
          {props.title}
        </h2>
        <span className='flex size-8 shrink-0 items-center justify-center rounded-[8px] border border-slate-200/75 bg-slate-100/80 text-slate-500 dark:border-white/[0.07] dark:bg-white/[0.05] dark:text-slate-400'>
          <Icon className='size-4' aria-hidden='true' />
        </span>
      </div>
      {props.loading ? (
        <Skeleton className='mt-3 h-8 w-24' />
      ) : (
        <p className='text-foreground mt-3 text-[28px] leading-tight font-bold tracking-tight tabular-nums'>
          {props.value}
        </p>
      )}
      <p className='text-muted-foreground mt-2 truncate text-xs'>
        {props.description}
      </p>
    </article>
  )
}

type ConsoleStatsRowProps = {
  stats: ConsoleOverviewStats
}

export function ConsoleStatsRow(props: ConsoleStatsRowProps) {
  const { t } = useTranslation()

  return (
    <section
      aria-label={t("Today's usage")}
      data-slot='console-stat-panel'
      className='grid grid-cols-1 gap-4 sm:grid-cols-3'
    >
      <StatCard
        title={t("Today's calls")}
        value={props.stats.todayCalls}
        description={props.stats.historicalRequestsDescription}
        icon={Send}
        loading={props.stats.todayLoading}
      />
      <StatCard
        title={t("Today's tokens")}
        value={props.stats.todayTokens}
        description={props.stats.todayCacheDescription}
        icon={Braces}
        loading={props.stats.todayLoading}
      />
      <StatCard
        title={t('Lifetime tokens')}
        value={props.stats.lifetimeTokens}
        description={props.stats.lifetimeCacheDescription}
        icon={Database}
        loading={props.stats.lifetimeLoading}
      />
    </section>
  )
}
