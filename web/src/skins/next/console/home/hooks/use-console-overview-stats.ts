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
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import {
  getUserQuotaDates,
  getUserQuotaSummary,
} from '@/features/dashboard/api'
import { toIntlLocale } from '@/i18n/languages'
import { formatCompactNumber, formatPercent, formatQuota } from '@/lib/format'
import { useAuthStore } from '@/stores/auth-store'

import {
  formatCacheReadRate,
  formatKnownMetric,
  getCalendarDayRange,
  getRunwayEstimate,
  sumCacheSampledCalls,
  sumQuotaField,
} from '../lib/stats'

export type ConsoleOverviewStats = {
  todayCalls: string
  historicalRequestsDescription: string
  todayTokens: string
  todayCacheDescription: string
  lifetimeTokens: string
  lifetimeCacheDescription: string
  walletBalance: string
  runwayDescription: string
  todayLoading: boolean
  lifetimeLoading: boolean
}

export function useConsoleOverviewStats(): ConsoleOverviewStats {
  const { t, i18n } = useTranslation()
  const requestCount = useAuthStore((state) =>
    Number(state.auth.user?.request_count ?? 0)
  )
  const remainQuota = useAuthStore((state) =>
    Number(state.auth.user?.quota ?? 0)
  )
  const canLoadStats = useAuthStore((state) => Boolean(state.auth.accessToken))
  const todayRange = useMemo(() => getCalendarDayRange(), [])
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  const todayQuery = useQuery({
    queryKey: [
      'console',
      'home',
      'today-stats',
      todayRange.start_timestamp,
      todayRange.end_timestamp,
    ],
    queryFn: () =>
      getUserQuotaDates({
        start_timestamp: todayRange.start_timestamp,
        end_timestamp: todayRange.end_timestamp,
        default_time: 'hour',
      }),
    enabled: canLoadStats,
    staleTime: 60 * 1000,
  })

  const lifetimeQuery = useQuery({
    queryKey: ['console', 'home', 'lifetime-stats'],
    queryFn: getUserQuotaSummary,
    enabled: canLoadStats,
    staleTime: 60 * 1000,
  })

  const todayItems = todayQuery.data?.data ?? []
  const todayCalls = sumQuotaField(todayItems, 'count')
  const todayTokens = sumQuotaField(todayItems, 'token_used')
  const todayQuota = sumQuotaField(todayItems, 'quota')
  const todayCacheRate = formatCacheReadRate(
    sumQuotaField(todayItems, 'cache_tokens'),
    sumQuotaField(todayItems, 'prompt_tokens'),
    sumCacheSampledCalls(todayItems),
    formatPercent
  )

  const lifetime = lifetimeQuery.data?.data
  const lifetimeTokens = Number(lifetime?.token_used ?? 0)
  const lifetimeCacheRate = formatCacheReadRate(
    Number(lifetime?.cache_tokens ?? 0),
    Number(lifetime?.prompt_tokens ?? 0),
    Number(lifetime?.cache_sampled_count ?? 0),
    formatPercent
  )

  let todayCacheDescription = t('Cache read rate pending')
  if (todayCacheRate !== null) {
    todayCacheDescription = t('Cache read rate {{rate}}', {
      rate: todayCacheRate,
    })
  }

  let lifetimeCacheDescription = t('Cache read rate pending')
  if (lifetimeCacheRate !== null) {
    lifetimeCacheDescription = t('Cache read rate {{rate}}', {
      rate: lifetimeCacheRate,
    })
  }

  const formatNumber = (value: number) => formatCompactNumber(value, locale)
  const runway = getRunwayEstimate(remainQuota, todayQuota)
  let runwayDescription = t('No recent usage')
  if (runway.kind === 'days') {
    runwayDescription = t('About {{count}} days left', { count: runway.days })
  } else if (runway.kind === 'less-than-one-day') {
    runwayDescription = t('Less than 1 day left')
  } else if (runway.kind === 'depleted') {
    runwayDescription = t('Balance depleted')
  }

  return {
    todayCalls: formatKnownMetric(todayCalls, formatNumber),
    historicalRequestsDescription: t('Historical requests {{count}}', {
      count: formatNumber(requestCount),
    }),
    todayTokens: formatKnownMetric(todayTokens, formatNumber),
    todayCacheDescription,
    lifetimeTokens: formatKnownMetric(lifetimeTokens, formatNumber),
    lifetimeCacheDescription,
    walletBalance: formatQuota(remainQuota),
    runwayDescription,
    todayLoading: todayQuery.isLoading,
    lifetimeLoading: lifetimeQuery.isLoading,
  }
}
