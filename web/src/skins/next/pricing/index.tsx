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
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/features/pricing/components/empty-state'
import {
  DEFAULT_TOKEN_UNIT,
  ENDPOINT_TYPES,
  EXCLUDED_GROUPS,
  FILTER_ALL,
  QUOTA_TYPES,
  SORT_OPTIONS,
} from '@/features/pricing/constants'
import { useFilters } from '@/features/pricing/hooks/use-filters'
import { usePricingData } from '@/features/pricing/hooks/use-pricing-data'
import {
  filterByEndpointType,
  filterByGroup,
  filterByQuotaType,
  filterBySearch,
  filterByTag,
  sortModels,
} from '@/features/pricing/lib/filters'
import { groupModelsByName } from '@/features/pricing/lib/group-models'
import type { PricingModel } from '@/features/pricing/types'
import { useDebounce } from '@/hooks/use-debounce'

import { NextPublicShell } from '../public-shell'
import { GroupPricingDialog } from './components/group-pricing-dialog'
import { NextPricingSkeleton } from './components/loading-skeleton'
import { ModelCardGrid } from './components/model-card-grid'
import { PricingAtmosphere } from './components/pricing-atmosphere'
import { SearchFilterBar } from './components/search-filter-bar'
import { VendorTabs, type VendorTabItem } from './components/vendor-tabs'
import { getVendorGroupKey, groupModelsByVendor } from './lib/group-by-vendor'
import { getTimePricingInfo } from './lib/time-pricing'

const TIME_PRICING_REFRESH_MS = 60_000

export function NextPricing() {
  const { t } = useTranslation()
  const {
    models,
    vendors,
    groupRatio,
    usableGroup,
    isLoading,
    priceRate,
    usdExchangeRate,
  } = usePricingData()

  const [selectedModel, setSelectedModel] = useState<PricingModel | null>(null)
  const [now, setNow] = useState<Date>(() => new Date())

  const uniqueModels = useMemo(() => groupModelsByName(models || []), [models])

  const hasAnyTimePricing = useMemo(
    () =>
      uniqueModels.some((model) => getTimePricingInfo(model).hasTimePricing),
    [uniqueModels]
  )

  useEffect(() => {
    if (!hasAnyTimePricing) return
    const timer = window.setInterval(() => {
      setNow(new Date())
    }, TIME_PRICING_REFRESH_MS)
    return () => window.clearInterval(timer)
  }, [hasAnyTimePricing])

  const {
    searchInput,
    vendorFilter,
    groupFilter,
    quotaTypeFilter,
    endpointTypeFilter,
    tagFilter,
    setSearchInput,
    setVendorFilter,
    setGroupFilter,
    setQuotaTypeFilter,
    setEndpointTypeFilter,
    setTagFilter,
    hasActiveFilters,
    availableTags,
    clearFilters,
    clearSearch,
  } = useFilters(uniqueModels)

  const debouncedSearchInput = useDebounce(searchInput, 200)

  const modelsMatchingSearchAndDrawer = useMemo(() => {
    let result = filterBySearch(uniqueModels, debouncedSearchInput)
    result = filterByGroup(result, groupFilter)
    result = filterByQuotaType(result, quotaTypeFilter)
    result = filterByEndpointType(result, endpointTypeFilter)
    result = filterByTag(result, tagFilter)
    return sortModels(result, SORT_OPTIONS.NAME)
  }, [
    uniqueModels,
    debouncedSearchInput,
    groupFilter,
    quotaTypeFilter,
    endpointTypeFilter,
    tagFilter,
  ])

  const allVendorGroups = useMemo(
    () => groupModelsByVendor(uniqueModels),
    [uniqueModels]
  )

  const filteredVendorGroups = useMemo(
    () => groupModelsByVendor(modelsMatchingSearchAndDrawer),
    [modelsMatchingSearchAndDrawer]
  )

  const vendorTabs = useMemo<VendorTabItem[]>(() => {
    const items: VendorTabItem[] = filteredVendorGroups.map((group) => ({
      id: group.id,
      name: group.name,
      icon: group.icon,
      count: group.models.length,
    }))

    if (
      vendorFilter !== FILTER_ALL &&
      !items.some((item) => item.id === vendorFilter)
    ) {
      const fallbackGroup = allVendorGroups.find(
        (group) => group.id === vendorFilter
      )
      if (fallbackGroup) {
        items.push({
          id: fallbackGroup.id,
          name: fallbackGroup.name,
          icon: fallbackGroup.icon,
          count: 0,
        })
      }
    }

    return items
  }, [filteredVendorGroups, allVendorGroups, vendorFilter])

  const displayModels = useMemo(() => {
    if (vendorFilter === FILTER_ALL) {
      return filteredVendorGroups.flatMap((group) => group.models)
    }
    return modelsMatchingSearchAndDrawer.filter(
      (model) => getVendorGroupKey(model) === vendorFilter
    )
  }, [filteredVendorGroups, modelsMatchingSearchAndDrawer, vendorFilter])

  const availableGroups = useMemo(
    () =>
      Object.keys(usableGroup || {}).filter(
        (group) => !EXCLUDED_GROUPS.includes(group)
      ),
    [usableGroup]
  )

  const handleClearDrawerFilters = useCallback(() => {
    setGroupFilter(FILTER_ALL)
    setQuotaTypeFilter(QUOTA_TYPES.ALL)
    setEndpointTypeFilter(ENDPOINT_TYPES.ALL)
    setTagFilter(FILTER_ALL)
  }, [setGroupFilter, setQuotaTypeFilter, setEndpointTypeFilter, setTagFilter])

  const handleClearAll = useCallback(() => {
    clearFilters()
    clearSearch()
  }, [clearFilters, clearSearch])

  const handleCloseDialog = useCallback(() => {
    setSelectedModel(null)
  }, [])

  if (isLoading) {
    return (
      <NextPublicShell atmosphere={<PricingAtmosphere />}>
        <NextPricingSkeleton />
      </NextPublicShell>
    )
  }

  return (
    <NextPublicShell atmosphere={<PricingAtmosphere />}>
      <div className='pt-12 pb-20 sm:pt-14'>
        <header className='mx-auto mb-10 text-center'>
          <h1 className='text-foreground text-[clamp(2rem,4.5vw,2.75rem)] font-bold tracking-tight'>
            {t('Model Square')}
          </h1>

          <div className='mt-6'>
            <SearchFilterBar
              searchInput={searchInput}
              onSearchChange={setSearchInput}
              onSearchClear={clearSearch}
              totalCount={uniqueModels.length}
              quotaTypeFilter={quotaTypeFilter}
              endpointTypeFilter={endpointTypeFilter}
              vendorFilter={vendorFilter}
              groupFilter={groupFilter}
              tagFilter={tagFilter}
              onQuotaTypeChange={setQuotaTypeFilter}
              onEndpointTypeChange={setEndpointTypeFilter}
              onVendorChange={setVendorFilter}
              onGroupChange={setGroupFilter}
              onTagChange={setTagFilter}
              vendors={vendors || []}
              groups={availableGroups}
              groupRatios={groupRatio}
              tags={availableTags}
              models={uniqueModels}
              onClearDrawerFilters={handleClearDrawerFilters}
            />
          </div>
        </header>

        <div className='space-y-6'>
          <VendorTabs
            tabs={vendorTabs}
            totalCount={modelsMatchingSearchAndDrawer.length}
            selectedVendor={vendorFilter}
            onSelectVendor={setVendorFilter}
          />

          {displayModels.length === 0 ? (
            <EmptyState
              searchQuery={searchInput}
              hasActiveFilters={hasActiveFilters}
              onClearFilters={handleClearAll}
            />
          ) : (
            <ModelCardGrid
              models={displayModels}
              tokenUnit={DEFAULT_TOKEN_UNIT}
              showRechargePrice
              priceRate={priceRate ?? 1}
              usdExchangeRate={usdExchangeRate ?? 1}
              selectedGroup={groupFilter}
              now={now}
              onSelectModel={setSelectedModel}
            />
          )}
        </div>

        <GroupPricingDialog
          model={selectedModel}
          usableGroup={usableGroup || {}}
          groupRatio={groupRatio || {}}
          tokenUnit={DEFAULT_TOKEN_UNIT}
          showRechargePrice
          priceRate={priceRate ?? 1}
          usdExchangeRate={usdExchangeRate ?? 1}
          selectedGroup={groupFilter}
          now={now}
          onClose={handleCloseDialog}
        />
      </div>
    </NextPublicShell>
  )
}
