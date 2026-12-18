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
import { Plus, Zap } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { ApiInfoItem } from '@/features/dashboard/types'
import { getApiKeys } from '@/features/keys/api'
import { ApiKeysDeleteDialog } from '@/features/keys/components/api-keys-delete-dialog'
import {
  ApiKeysProvider,
  useApiKeys,
} from '@/features/keys/components/api-keys-provider'
import { CCSwitchDialog } from '@/features/keys/components/dialogs/cc-switch-dialog'
import { cn } from '@/lib/utils'

import {
  CONSOLE_GLASS_CARD_CLASS,
  CONSOLE_PRIMARY_BUTTON_CLASS,
  CONSOLE_SECONDARY_BUTTON_CLASS,
} from '../lib/surface'
import { NextApiKeyDialog } from './api-key-dialog'
import { ConsoleKeyList } from './key-list'
import { TestConnectionDialog } from './test-connection-dialog'

type KeyManagementCardProps = {
  apiInfoItems: ApiInfoItem[]
  serverAddress?: string
}

function KeyManagementCard(props: KeyManagementCardProps) {
  const { t } = useTranslation()
  const { refreshTrigger, setOpen } = useApiKeys()
  const [testConnectionOpen, setTestConnectionOpen] = useState(false)

  const keysQuery = useQuery({
    queryKey: ['console', 'home', 'api-keys', refreshTrigger],
    queryFn: async () => {
      const result = await getApiKeys({ p: 1, size: 50 })
      return result.success ? (result.data?.items ?? []) : []
    },
    staleTime: 60 * 1000,
  })

  const keys = keysQuery.data ?? []

  return (
    <section
      data-slot='console-key-management'
      className={cn(CONSOLE_GLASS_CARD_CLASS, 'overflow-hidden')}
    >
      <div className='flex flex-col gap-4 px-5 py-5 sm:flex-row sm:items-center sm:justify-between'>
        <div className='min-w-0'>
          <h2 className='text-foreground text-[17px] font-semibold tracking-tight'>
            {t('Key Management')}
          </h2>
          <p className='text-muted-foreground mt-1 max-w-xl text-[13px] leading-relaxed'>
            {t(
              'Create multiple keys by usage scenario and bind a platform and billing group to each key.'
            )}
          </p>
        </div>
        <div className='flex shrink-0 flex-wrap items-center gap-2.5'>
          <button
            type='button'
            className={CONSOLE_SECONDARY_BUTTON_CLASS}
            onClick={() => setTestConnectionOpen(true)}
          >
            <Zap
              className='size-3.5 text-slate-500 dark:text-slate-400'
              aria-hidden='true'
            />
            {t('Test Connection')}
          </button>
          <button
            type='button'
            className={CONSOLE_PRIMARY_BUTTON_CLASS}
            onClick={() => setOpen('create')}
          >
            <Plus className='size-3.5 stroke-[2.25]' aria-hidden='true' />
            {t('New key')}
          </button>
        </div>
      </div>

      <ConsoleKeyList isLoading={keysQuery.isLoading} keys={keys} />

      <TestConnectionDialog
        open={testConnectionOpen}
        onOpenChange={setTestConnectionOpen}
        keys={keys}
        apiInfoItems={props.apiInfoItems}
        serverAddress={props.serverAddress}
      />
    </section>
  )
}

function NextKeyDialogs() {
  const { open, setOpen, resolvedKey } = useApiKeys()

  return (
    <>
      <NextApiKeyDialog />
      <ApiKeysDeleteDialog />
      <CCSwitchDialog
        open={open === 'cc-switch'}
        onOpenChange={(isOpen) => !isOpen && setOpen(null)}
        tokenKey={resolvedKey}
      />
    </>
  )
}

export function ConsoleKeyManagement(props: KeyManagementCardProps) {
  return (
    <ApiKeysProvider>
      <KeyManagementCard
        apiInfoItems={props.apiInfoItems}
        serverAddress={props.serverAddress}
      />
      <NextKeyDialogs />
    </ApiKeysProvider>
  )
}
