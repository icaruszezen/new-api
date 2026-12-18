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
import { fireEvent, render, screen } from '@testing-library/react'
import { useForm } from 'react-hook-form'
import { describe, expect, test, vi } from 'vitest'

import { Form } from '@/components/ui/form'

import {
  CHANNEL_FORM_DEFAULT_VALUES,
  buildSettingJSON,
  type ChannelFormValues,
} from '../../lib/channel-form'
import { ResponsesStreamPreOutputRetryCard } from '../responses-stream-pre-output-retry-card'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string) => key,
  }),
}))

function TestHarness(props: {
  currentType: number
  initial?: Partial<ChannelFormValues>
  onReadSetting?: (settingJson: string) => void
}) {
  const form = useForm<ChannelFormValues>({
    defaultValues: {
      ...CHANNEL_FORM_DEFAULT_VALUES,
      ...props.initial,
    },
  })

  return (
    <Form {...form}>
      <form>
        <ResponsesStreamPreOutputRetryCard
          form={form}
          currentType={props.currentType}
        />
        <button
          type='button'
          onClick={() => props.onReadSetting?.(buildSettingJSON(form.getValues()))}
        >
          Read Setting
        </button>
      </form>
    </Form>
  )
}

describe('ResponsesStreamPreOutputRetryCard', () => {
  test('hides ignore-blank sub-switch and keywords when master switch is off on supported channel', () => {
    render(<TestHarness currentType={1} />)

    const masterSwitch = screen.getByRole('switch', {
      name: 'Responses Stream Pre-Output Error Retry',
    })
    expect(masterSwitch).toHaveAttribute('aria-checked', 'false')
    expect(
      screen.queryByRole('switch', {
        name: 'Ignore Leading Blank & Placeholder Output',
      })
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Error Match Keywords')).not.toBeInTheDocument()
  })

  test('enabling master switch reveals ignore-blank sub-switch off by default and toggling updates serialized setting JSON', () => {
    let serialized = ''
    render(
      <TestHarness
        currentType={1}
        onReadSetting={(json) => {
          serialized = json
        }}
      />
    )

    fireEvent.click(
      screen.getByRole('switch', {
        name: 'Responses Stream Pre-Output Error Retry',
      })
    )

    const ignoreBlankSwitch = screen.getByRole('switch', {
      name: 'Ignore Leading Blank & Placeholder Output',
    })
    expect(ignoreBlankSwitch).toHaveAttribute('aria-checked', 'false')
    expect(screen.getByText('Error Match Keywords')).toBeInTheDocument()

    fireEvent.click(ignoreBlankSwitch)
    expect(ignoreBlankSwitch).toHaveAttribute('aria-checked', 'true')

    fireEvent.click(screen.getByRole('button', { name: 'Read Setting' }))
    const parsed = JSON.parse(serialized) as Record<string, unknown>
    expect(parsed.responses_stream_pre_output_retry_enabled).toBe(true)
    expect(
      parsed.responses_stream_pre_output_retry_ignore_blank_enabled
    ).toBe(true)
  })

  test('unsupported channel type hides card when off and displays warning alert when previously enabled', () => {
    const { unmount } = render(<TestHarness currentType={14} />)
    expect(
      screen.queryByRole('switch', {
        name: 'Responses Stream Pre-Output Error Retry',
      })
    ).not.toBeInTheDocument()
    unmount()

    render(
      <TestHarness
        currentType={14}
        initial={{ responses_stream_pre_output_retry_enabled: true }}
      />
    )
    expect(
      screen.getByText(
        'This channel type does not support native /v1/responses pre-output buffering, so this setting will have no effect.'
      )
    ).toBeInTheDocument()
    expect(
      screen.getByRole('switch', {
        name: 'Ignore Leading Blank & Placeholder Output',
      })
    ).toHaveAttribute('aria-checked', 'false')
  })
})
