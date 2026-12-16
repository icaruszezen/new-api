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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { beforeEach, describe, expect, test, vi } from 'vitest'

import { SettingsPageProvider } from '../../../components/settings-page-context'
import type { QQBotStatusResponse } from '../../../types'
import {
  QQBotSettingsSection,
  type QQBotSettingsDefaultValues,
} from '../qqbot-settings-section'

const mockGetQQBotStatus = vi.fn()
const mockSaveQQBotSettings = vi.fn()
const mockReconnectQQBot = vi.fn()
const mockTestQQBotNotify = vi.fn()
const mockClearQQBotRecentContacts = vi.fn()

vi.mock('../qqbot-api', () => ({
  QQBOT_STATUS_QUERY_KEY: ['qqbot-status'] as const,
  getQQBotStatus: (...args: unknown[]) => mockGetQQBotStatus(...args),
  saveQQBotSettings: (...args: unknown[]) => mockSaveQQBotSettings(...args),
  reconnectQQBot: (...args: unknown[]) => mockReconnectQQBot(...args),
  testQQBotNotify: (...args: unknown[]) => mockTestQQBotNotify(...args),
  clearQQBotRecentContacts: (...args: unknown[]) =>
    mockClearQQBotRecentContacts(...args),
}))

vi.mock('@tanstack/react-router', () => ({
  useBlocker: () => ({ status: 'idle', proceed: vi.fn(), reset: vi.fn() }),
}))

vi.mock('sonner', () => ({
  toast: {
    success: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
  },
}))

const baseDefaults: QQBotSettingsDefaultValues = {
  'qqbot_setting.enabled': false,
  'qqbot_setting.app_id': '',
  'qqbot_setting.sandbox': false,
  'qqbot_setting.api_base_url': '',
  'qqbot_setting.ws_gateway_url': '',
  'qqbot_setting.notify_new_ticket': true,
  'qqbot_setting.notify_user_reply': false,
  'qqbot_setting.include_ticket_url': false,
  'qqbot_setting.targets': '[]',
}

function renderQQBotSection(
  defaults: Partial<QQBotSettingsDefaultValues> = {}
) {
  const client = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  })

  function Wrapper() {
    const [actionsEl, setActionsEl] = useState<HTMLDivElement | null>(null)
    return (
      <QueryClientProvider client={client}>
        <div ref={setActionsEl} data-testid='actions-slot' />
        <SettingsPageProvider
          actionsContainer={actionsEl}
          suppressSectionHeader={false}
        >
          <QQBotSettingsSection
            defaultValues={{ ...baseDefaults, ...defaults }}
          />
        </SettingsPageProvider>
      </QueryClientProvider>
    )
  }

  return render(<Wrapper />)
}

describe('QQBotSettingsSection', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockGetQQBotStatus.mockResolvedValue({
      success: true,
      message: '',
      data: {
        has_app_secret: false,
        status: {
          state: 'disabled',
          connected: false,
          bot_id: '',
          bot_username: '',
          session_id: '',
          gateway_url: '',
          connected_at: 0,
          last_heartbeat_at: 0,
          last_error: '',
          last_error_at: 0,
          updated_at: 0,
        },
        recent_contacts: [],
      },
    } satisfies QQBotStatusResponse)
    mockSaveQQBotSettings.mockResolvedValue({
      success: true,
      message: '',
      data: {
        has_app_secret: true,
        status: {
          state: 'connecting',
          connected: false,
          bot_id: '',
          bot_username: '',
          session_id: '',
          gateway_url: '',
          connected_at: 0,
          last_heartbeat_at: 0,
          last_error: '',
          last_error_at: 0,
          updated_at: 0,
        },
      },
    })
    mockReconnectQQBot.mockResolvedValue({ success: true, message: '' })
    mockTestQQBotNotify.mockResolvedValue({
      success: true,
      message: 'sent',
      data: { sent_count: 1 },
    })
    mockClearQQBotRecentContacts.mockResolvedValue({
      success: true,
      message: '',
    })
  })

  test('renders connected gateway status and configured secret placeholder', async () => {
    mockGetQQBotStatus.mockResolvedValue({
      success: true,
      message: '',
      data: {
        has_app_secret: true,
        status: {
          state: 'connected',
          connected: true,
          bot_id: 'bot-1',
          bot_username: 'TicketHelper',
          session_id: 'sess-xyz',
          gateway_url: 'wss://api.bot.qq.com/websocket/',
          connected_at: 1700000000,
          last_heartbeat_at: 1700000045,
          last_error: '',
          last_error_at: 0,
          updated_at: 1700000045,
        },
        recent_contacts: [],
      },
    })

    renderQQBotSection({
      'qqbot_setting.enabled': true,
      'qqbot_setting.app_id': '102030',
      'qqbot_setting.targets': JSON.stringify([
        { type: 'c2c', openid: 'user_1', remark: 'Admin', enabled: true },
      ]),
    })

    expect(await screen.findByText('Connected')).toBeInTheDocument()
    expect(screen.getByText('TicketHelper (bot-1)')).toBeInTheDocument()
    expect(
      screen.getByPlaceholderText('Configured (leave blank to keep unchanged)')
    ).toBeInTheDocument()
  })

  test('blocks enabling QQ Bot without AppID and AppSecret', async () => {
    const user = userEvent.setup()
    renderQQBotSection()

    await user.click(screen.getByRole('switch', { name: 'Enable QQ Bot' }))
    await user.click(
      screen.getByRole('button', { name: 'Save QQ Bot Settings' })
    )

    expect(
      await screen.findByText('AppID is required when QQ Bot is enabled')
    ).toBeInTheDocument()
    expect(
      screen.getByText('AppSecret is required when QQ Bot is enabled')
    ).toBeInTheDocument()
    expect(mockSaveQQBotSettings).not.toHaveBeenCalled()
  })

  test('adds recent interaction as target and submits full settings payload', async () => {
    const user = userEvent.setup()
    mockGetQQBotStatus.mockResolvedValue({
      success: true,
      message: '',
      data: {
        has_app_secret: false,
        status: {
          state: 'connected',
          connected: true,
          bot_id: 'bot-2',
          bot_username: 'OpsBot',
          session_id: 'sess-2',
          gateway_url: 'wss://api.bot.qq.com/websocket/',
          connected_at: 1700000000,
          last_heartbeat_at: 1700000045,
          last_error: '',
          last_error_at: 0,
          updated_at: 1700000045,
        },
        recent_contacts: [
          {
            type: 'group',
            openid: 'group_openid_99',
            event_type: 'GROUP_AT_MESSAGE_CREATE',
            preview: '/id',
            last_seen_at: 1700000020,
          },
        ],
      },
    })

    renderQQBotSection()

    await screen.findByText('group_openid_99')
    await user.click(screen.getByRole('button', { name: 'Add as Target' }))
    expect(screen.getByRole('button', { name: 'Added' })).toBeDisabled()

    await user.click(screen.getByRole('switch', { name: 'Enable QQ Bot' }))
    await user.type(screen.getByLabelText('QQ Bot AppID'), '10001')
    await user.type(screen.getByLabelText('QQ Bot AppSecret'), 'secret-xyz')
    await user.click(
      screen.getByRole('switch', { name: 'Notify on User Ticket Reply' })
    )
    await user.click(
      screen.getByRole('button', { name: 'Save QQ Bot Settings' })
    )

    await waitFor(
      () => {
        expect(mockSaveQQBotSettings).toHaveBeenCalledWith({
          enabled: true,
          app_id: '10001',
          app_secret: 'secret-xyz',
          sandbox: false,
          api_base_url: '',
          ws_gateway_url: '',
          notify_new_ticket: true,
          notify_user_reply: true,
          include_ticket_url: false,
          targets: [
            {
              type: 'group',
              openid: 'group_openid_99',
              remark: 'QQ Group',
              enabled: true,
            },
          ],
        })
      },
      { timeout: 2000 }
    )
  })

  test('triggers reconnect and test notification actions when saved', async () => {
    const user = userEvent.setup()
    mockGetQQBotStatus.mockResolvedValue({
      success: true,
      message: '',
      data: {
        has_app_secret: true,
        status: {
          state: 'connected',
          connected: true,
          bot_id: 'bot-3',
          bot_username: 'OpsBot',
          session_id: 'sess-3',
          gateway_url: 'wss://api.bot.qq.com/websocket/',
          connected_at: 1700000000,
          last_heartbeat_at: 1700000045,
          last_error: '',
          last_error_at: 0,
          updated_at: 1700000045,
        },
        recent_contacts: [],
      },
    })

    renderQQBotSection({
      'qqbot_setting.enabled': true,
      'qqbot_setting.app_id': '10001',
      'qqbot_setting.targets': JSON.stringify([
        { type: 'c2c', openid: 'u_999', remark: 'Owner', enabled: true },
      ]),
    })

    const reconnectBtn = await screen.findByRole('button', {
      name: 'Reconnect Now',
    })
    await waitFor(() => expect(reconnectBtn).toBeEnabled(), { timeout: 2000 })
    await user.click(reconnectBtn)
    await waitFor(() => expect(mockReconnectQQBot).toHaveBeenCalledTimes(1), {
      timeout: 2000,
    })

    await user.click(
      screen.getByRole('button', { name: 'Send Test Notification' })
    )
    await waitFor(() => expect(mockTestQQBotNotify).toHaveBeenCalledWith(), {
      timeout: 2000,
    })
  })
})
