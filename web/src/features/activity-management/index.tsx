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
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getAdminActivityConfig } from '@/features/activity/api'
import { ACTIVITY_QUERY_KEYS } from '@/features/activity/constants'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { ChancesAdjustTab } from './components/chances-adjust-tab'
import { ConfigSettingsTab } from './components/config-settings-tab'
import { PrizePoolTab } from './components/prize-pool-tab'
import { RecordsVerificationTab } from './components/records-verification-tab'

export function ActivityManagement() {
  const { t } = useTranslation()
  const user = useAuthStore((s) => s.auth.user)
  const isRoot = (user?.role ?? 0) >= ROLE.SUPER_ADMIN

  const configQuery = useQuery({
    queryKey: ACTIVITY_QUERY_KEYS.adminConfig,
    queryFn: getAdminActivityConfig,
  })

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Activity Management')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Content>
        {configQuery.isLoading && (
          <div className='space-y-4'>
            <Skeleton className='h-10 w-80' />
            <Skeleton className='h-64 w-full' />
          </div>
        )}
        {!configQuery.isLoading &&
          (configQuery.isError || !configQuery.data) && (
            <Alert variant='destructive'>
              <AlertDescription>
                {t('Failed to load activity configuration.')}
              </AlertDescription>
            </Alert>
          )}
        {!configQuery.isLoading && !configQuery.isError && configQuery.data && (
          <Tabs defaultValue='records' className='space-y-4'>
            <TabsList className='flex-wrap gap-1 group-data-horizontal/tabs:h-auto'>
              <TabsTrigger value='records'>
                {t('Winning Records & Verification')}
              </TabsTrigger>
              {isRoot && (
                <>
                  <TabsTrigger value='config'>
                    {t('Activity Settings')}
                  </TabsTrigger>
                  <TabsTrigger value='prizes'>{t('Prize Pool')}</TabsTrigger>
                  <TabsTrigger value='chances'>
                    {t('Spin Chances & Logs')}
                  </TabsTrigger>
                </>
              )}
            </TabsList>

            <TabsContent value='records'>
              <RecordsVerificationTab
                prizes={configQuery.data.prizes}
                currentRoundId={configQuery.data.config.round_id}
              />
            </TabsContent>

            {isRoot && (
              <>
                <TabsContent value='config'>
                  <ConfigSettingsTab
                    config={configQuery.data.config}
                    phase={configQuery.data.phase}
                  />
                </TabsContent>
                <TabsContent value='prizes'>
                  <PrizePoolTab
                    prizes={configQuery.data.prizes}
                    config={configQuery.data.config}
                  />
                </TabsContent>
                <TabsContent value='chances'>
                  <ChancesAdjustTab
                    currentRoundId={configQuery.data.config.round_id}
                  />
                </TabsContent>
              </>
            )}
          </Tabs>
        )}
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
