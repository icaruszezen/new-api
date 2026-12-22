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
import { Link } from '@tanstack/react-router'
import { AlertTriangle, Clapperboard, Radio } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { StatusBadge } from '@/components/status-badge'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button, buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { CHANNEL_STATUS } from '@/features/channels/constants'

import { getODConfig, listODModels, odConfigQueryKeys } from './api'
import { ConnectionTab } from './components/connection-tab'
import { ModelsTab } from './components/models-tab'
import { OverviewTab } from './components/overview-tab'
import { PricingTab } from './components/pricing-tab'

type ODTab = 'connection' | 'models' | 'pricing' | 'overview'

export function ODConfigPage() {
  const { t } = useTranslation()
  const [activeTab, setActiveTab] = useState<ODTab>('connection')

  const configQuery = useQuery({
    queryKey: odConfigQueryKeys.config(),
    queryFn: getODConfig,
  })

  const modelsQuery = useQuery({
    queryKey: odConfigQueryKeys.models(),
    queryFn: listODModels,
  })

  const config = configQuery.data
  const modelsData = modelsQuery.data

  const managedChannelBadge = () => {
    if (!config || config.managed_channel_id <= 0) {
      return (
        <StatusBadge
          label={t('Not Initialized')}
          variant='neutral'
          size='sm'
          copyable={false}
        />
      )
    }
    if (config.managed_channel_status === CHANNEL_STATUS.ENABLED) {
      return (
        <StatusBadge
          label={t('Channel #{{id}} Active', { id: config.managed_channel_id })}
          variant='success'
          size='sm'
          copyable={false}
        />
      )
    }
    return (
      <StatusBadge
        label={t('Channel #{{id}} Disabled', { id: config.managed_channel_id })}
        variant='warning'
        size='sm'
        copyable={false}
      />
    )
  }

  const renderStatusHeader = () => {
    if (configQuery.isError) {
      return (
        <Alert variant='destructive'>
          <AlertTriangle className='h-4 w-4' />
          <AlertDescription className='flex flex-wrap items-center justify-between gap-2 text-xs'>
            <span>
              {configQuery.error instanceof Error
                ? configQuery.error.message
                : t('Failed to load OD Hub configuration')}
            </span>
            <Button
              type='button'
              size='sm'
              variant='outline'
              onClick={() => {
                void configQuery.refetch()
                void modelsQuery.refetch()
              }}
            >
              {t('Retry')}
            </Button>
          </AlertDescription>
        </Alert>
      )
    }

    if (configQuery.isLoading || !config) {
      return <Skeleton className='h-14 w-full' />
    }

    return (
      <>
        <div className='bg-card flex flex-wrap items-center justify-between gap-3 rounded-lg border px-4 py-3'>
          <div className='flex flex-wrap items-center gap-2 text-xs'>
            <StatusBadge
              label={config.enabled ? t('Hub Enabled') : t('Hub Disabled')}
              variant={config.enabled ? 'success' : 'neutral'}
              size='sm'
              copyable={false}
            />
            {managedChannelBadge()}
            <Badge variant='secondary' className='gap-1 text-xs'>
              <Radio className='h-3 w-3' />
              {t('Enabled Models: {{count}}', {
                count: config.enabled_model_count,
              })}
            </Badge>
            <Badge variant='outline' className='text-xs'>
              {t('API Keys: {{count}}', { count: config.key_count })}
            </Badge>
          </div>
          <span className='text-muted-foreground font-mono text-xs'>
            {config.base_url}
          </span>
        </div>

        {config.drifted_model_count > 0 && (
          <Alert className='border-amber-500/50 bg-amber-500/10'>
            <AlertTriangle className='h-4 w-4 text-amber-600 dark:text-amber-400' />
            <AlertDescription className='flex flex-wrap items-center justify-between gap-2 text-xs'>
              <span>
                {t(
                  'Upstream OpenDesign pricing drift detected for {{models}}. Please review and confirm your site rates.',
                  { models: config.drifted_models.join(', ') }
                )}
              </span>
              <Button
                type='button'
                size='sm'
                variant='outline'
                onClick={() => setActiveTab('pricing')}
              >
                {t('Review Pricing')}
              </Button>
            </AlertDescription>
          </Alert>
        )}

        {config.video_proxy_warning && (
          <Alert className='border-amber-500/50 bg-amber-500/10'>
            <AlertTriangle className='h-4 w-4 text-amber-600 dark:text-amber-400' />
            <AlertDescription className='flex flex-wrap items-center justify-between gap-2 text-xs [&_a]:no-underline'>
              <span className='min-w-0 break-words'>
                {t(
                  'Video content proxy pre-flight check failed under current SSRF Protection settings ({{reason}}). Video playback and /v1/videos/:id/content downloads may return 403 until this upstream endpoint is allowed.',
                  { reason: config.video_proxy_warning }
                )}
              </span>
              <Link
                to='/system-settings/security/$section'
                params={{ section: 'ssrf' }}
                className={buttonVariants({
                  variant: 'outline',
                  size: 'sm',
                })}
              >
                {t('Open SSRF Settings')}
              </Link>
            </AlertDescription>
          </Alert>
        )}
      </>
    )
  }

  const renderConnectionTabContent = () => {
    if (configQuery.isError) {
      // Status header already renders the config error alert with Retry.
      return null
    }
    if (!config) {
      return <Skeleton className='h-64 w-full' />
    }
    return <ConnectionTab config={config} />
  }

  const renderModelsTabContent = () => {
    if (modelsQuery.isError) {
      return (
        <Alert variant='destructive'>
          <AlertTriangle className='h-4 w-4' />
          <AlertDescription className='flex flex-wrap items-center justify-between gap-2 text-xs'>
            <span>
              {modelsQuery.error instanceof Error
                ? modelsQuery.error.message
                : t('Failed to load OD Hub models')}
            </span>
            <Button
              type='button'
              size='sm'
              variant='outline'
              onClick={() => {
                void modelsQuery.refetch()
              }}
            >
              {t('Retry')}
            </Button>
          </AlertDescription>
        </Alert>
      )
    }
    if (configQuery.isError) {
      // Status header already renders the config error alert with Retry.
      return null
    }
    if (!config || !modelsData) {
      return <Skeleton className='h-64 w-full' />
    }
    return (
      <ModelsTab
        config={config}
        models={modelsData.models}
        availableGroups={modelsData.available_groups}
        groupRatios={modelsData.group_ratios}
      />
    )
  }

  const renderPricingTabContent = () => {
    if (modelsQuery.isError) {
      return (
        <Alert variant='destructive'>
          <AlertTriangle className='h-4 w-4' />
          <AlertDescription className='flex flex-wrap items-center justify-between gap-2 text-xs'>
            <span>
              {modelsQuery.error instanceof Error
                ? modelsQuery.error.message
                : t('Failed to load OD Hub models')}
            </span>
            <Button
              type='button'
              size='sm'
              variant='outline'
              onClick={() => {
                void modelsQuery.refetch()
              }}
            >
              {t('Retry')}
            </Button>
          </AlertDescription>
        </Alert>
      )
    }
    if (!modelsData) {
      return <Skeleton className='h-64 w-full' />
    }
    return (
      <PricingTab
        models={modelsData.models}
        availableGroups={modelsData.available_groups}
        groupRatios={modelsData.group_ratios}
      />
    )
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        <span className='inline-flex items-center gap-2'>
          <Clapperboard className='h-5 w-5' />
          {t('OD Config')}
        </span>
      </SectionPageLayout.Title>

      <SectionPageLayout.Content>
        <div className='space-y-4'>
          {renderStatusHeader()}

          <Tabs
            value={activeTab}
            onValueChange={(val) => setActiveTab(val as ODTab)}
          >
            <TabsList className='max-w-full flex-wrap justify-start rounded-xl group-data-horizontal/tabs:h-auto sm:rounded-full'>
              <TabsTrigger value='connection'>
                {t('Connection & Keys')}
              </TabsTrigger>
              <TabsTrigger value='models'>{t('Models & Groups')}</TabsTrigger>
              <TabsTrigger value='pricing'>
                {t('Live Pricing & Rates')}
              </TabsTrigger>
              <TabsTrigger value='overview'>{t('OD Overview')}</TabsTrigger>
            </TabsList>

            <TabsContent value='connection' className='pt-2'>
              {renderConnectionTabContent()}
            </TabsContent>

            <TabsContent value='models' className='pt-2'>
              {renderModelsTabContent()}
            </TabsContent>

            <TabsContent value='pricing' className='pt-2'>
              {renderPricingTabContent()}
            </TabsContent>

            <TabsContent value='overview' className='pt-2'>
              <OverviewTab />
            </TabsContent>
          </Tabs>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
