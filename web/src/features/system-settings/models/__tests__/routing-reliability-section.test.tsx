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
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState, type ReactNode } from 'react'
import { beforeEach, describe, expect, test, vi } from 'vitest'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { RoutingReliabilitySection } from '../routing-reliability-section'

const updateSystemOptionMock = vi.fn()
const getSystemGroupsMock = vi.fn()

vi.mock('../../api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api')>()
  return {
    ...actual,
    updateSystemOption: (...args: unknown[]) => updateSystemOptionMock(...args),
    getSystemGroups: (...args: unknown[]) => getSystemGroupsMock(...args),
  }
})

vi.mock('@/components/multi-select', () => ({
  MultiSelect: ({
    options,
    selected,
    onChange,
    placeholder,
  }: {
    options: Array<{ label: string; value: string }>
    selected: string[]
    onChange: (values: string[]) => void
    placeholder?: string
  }) => (
    <div data-testid='real-error-groups-multiselect'>
      <span>{placeholder}</span>
      {options.map((opt) => {
        const isSelected = selected.includes(opt.value)
        return (
          <button
            key={opt.value}
            type='button'
            aria-pressed={isSelected}
            onClick={() =>
              onChange(
                isSelected
                  ? selected.filter((v) => v !== opt.value)
                  : [...selected, opt.value]
              )
            }
          >
            {opt.label}
          </button>
        )
      })}
    </div>
  ),
}))

function TestWrapper({ children }: { children: ReactNode }) {
  const [actionsContainer, setActionsContainer] =
    useState<HTMLDivElement | null>(null)
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: { retry: false },
          mutations: { retry: false },
        },
      })
  )

  return (
    <QueryClientProvider client={queryClient}>
      <SettingsPageProvider actionsContainer={actionsContainer}>
        <div ref={setActionsContainer} />
        {children}
      </SettingsPageProvider>
    </QueryClientProvider>
  )
}

const baseDefaults = {
  RetryTimes: 2,
  ChannelDisableThreshold: '5',
  AutomaticDisableChannelEnabled: false,
  AutomaticEnableChannelEnabled: false,
  AutomaticDisableKeywords: '',
  AutomaticDisableStatusCodes: '401',
  AutomaticRetryStatusCodes:
    '100-199,300-399,401-407,409-499,500-503,505-523,525-599',
  'retry_setting.failure_status_code': 503,
  'retry_setting.failure_error_message':
    'Service temporarily unavailable, please try again later.',
  'retry_setting.real_error_groups': '[]',
  'monitor_setting.auto_test_channel_enabled': false,
  'monitor_setting.auto_test_channel_minutes': 10,
  'monitor_setting.channel_test_concurrency': 1,
  'monitor_setting.channel_test_mode': 'scheduled_all' as const,
}

describe('RoutingReliabilitySection retry failure settings', () => {
  beforeEach(() => {
    updateSystemOptionMock.mockReset()
    updateSystemOptionMock.mockResolvedValue({ success: true, message: '' })
    getSystemGroupsMock.mockReset()
    getSystemGroupsMock.mockResolvedValue(['default', 'vip', 'svip'])
  })

  test('renders default retry failure fields and submits updated status, message, and JSON-serialized groups', async () => {
    render(
      <TestWrapper>
        <RoutingReliabilitySection defaultValues={baseDefaults} />
      </TestWrapper>
    )

    const statusInput = screen.getByLabelText('Retry failure status code')
    const messageInput = screen.getByLabelText('Retry failure error message')

    expect(statusInput).toHaveValue(503)
    expect(messageInput).toHaveValue(
      'Service temporarily unavailable, please try again later.'
    )

    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'vip' })).toBeInTheDocument()
    })

    fireEvent.change(statusInput, { target: { value: '429' } })
    fireEvent.change(messageInput, {
      target: { value: 'Service overloaded, please retry later.' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'vip' }))
    fireEvent.click(screen.getByRole('button', { name: 'auto' }))

    const saveButton = screen.getByRole('button', { name: /save/i })
    fireEvent.click(saveButton)

    await waitFor(() => {
      expect(updateSystemOptionMock).toHaveBeenCalledTimes(3)
    })

    expect(updateSystemOptionMock).toHaveBeenCalledWith({
      key: 'retry_setting.failure_status_code',
      value: 429,
    })
    expect(updateSystemOptionMock).toHaveBeenCalledWith({
      key: 'retry_setting.failure_error_message',
      value: 'Service overloaded, please retry later.',
    })
    expect(updateSystemOptionMock).toHaveBeenCalledWith({
      key: 'retry_setting.real_error_groups',
      value: '["vip","auto"]',
    })
  })

  test('rejects out-of-range retry failure status codes', async () => {
    render(
      <TestWrapper>
        <RoutingReliabilitySection defaultValues={baseDefaults} />
      </TestWrapper>
    )

    const statusInput = screen.getByLabelText('Retry failure status code')
    fireEvent.change(statusInput, { target: { value: '200' } })

    const saveButton = screen.getByRole('button', { name: /save/i })
    fireEvent.click(saveButton)

    await waitFor(() => {
      expect(
        screen.getByText('Retry failure status code must be between 400 and 599')
      ).toBeInTheDocument()
    })
    expect(updateSystemOptionMock).not.toHaveBeenCalled()
  })
})
