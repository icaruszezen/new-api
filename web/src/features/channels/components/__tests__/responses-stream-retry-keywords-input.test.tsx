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
import { useState } from 'react'
import { describe, expect, test, vi } from 'vitest'

import { ResponsesStreamRetryKeywordsInput } from '../responses-stream-retry-keywords-input'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params
        ? key.replaceAll(/\{\{(\w+)\}\}/g, (_, k) => String(params[k] ?? ''))
        : key,
  }),
}))

function ControlledKeywordsInput(props: { initial?: string[] }) {
  const [keywords, setKeywords] = useState<string[]>(props.initial ?? [])
  return (
    <ResponsesStreamRetryKeywordsInput
      value={keywords}
      onChange={setKeywords}
    />
  )
}

describe('ResponsesStreamRetryKeywordsInput', () => {
  test('Enter adds a chip preserving commas without submitting enclosing form', () => {
    const onSubmit = vi.fn()
    render(
      <form onSubmit={onSubmit}>
        <ControlledKeywordsInput />
      </form>
    )

    const input = screen.getByRole('textbox')
    fireEvent.change(input, {
      target: { value: '  Upstream rate limit exceeded, please retry later  ' },
    })
    fireEvent.keyDown(input, { key: 'Enter' })

    expect(onSubmit).not.toHaveBeenCalled()
    expect(
      screen.getByText('Upstream rate limit exceeded, please retry later')
    ).toBeInTheDocument()
    expect(input).toHaveValue('')
  })

  test('pasting multiple lines splits into deduplicated chips while preserving commas', () => {
    render(<ControlledKeywordsInput initial={['rate_limit_exceeded']} />)

    const input = screen.getByRole('textbox')
    fireEvent.paste(input, {
      clipboardData: {
        getData: () =>
          'Upstream rate limit exceeded, please retry later\nrate_limit_exceeded\n  overloaded  \n\n',
      },
    })

    const items = screen.getAllByRole('listitem')
    expect(items).toHaveLength(3)
    expect(
      screen.getByText('Upstream rate limit exceeded, please retry later')
    ).toBeInTheDocument()
    expect(screen.getByText('rate_limit_exceeded')).toBeInTheDocument()
    expect(screen.getByText('overloaded')).toBeInTheDocument()
  })

  test('remove button and Backspace on empty input delete chips', () => {
    render(
      <ControlledKeywordsInput
        initial={['first error', 'second error', 'third error']}
      />
    )

    fireEvent.click(
      screen.getByRole('button', { name: 'Remove keyword: second error' })
    )
    expect(screen.queryByText('second error')).not.toBeInTheDocument()
    expect(screen.getAllByRole('listitem')).toHaveLength(2)

    const input = screen.getByRole('textbox')
    fireEvent.keyDown(input, { key: 'Backspace' })
    expect(screen.queryByText('third error')).not.toBeInTheDocument()
    expect(screen.getAllByRole('listitem')).toHaveLength(1)
    expect(screen.getByText('first error')).toBeInTheDocument()
  })

  test('blur commits uncommitted draft text so submitting directly does not lose keywords', () => {
    render(<ControlledKeywordsInput />)

    const input = screen.getByRole('textbox')
    fireEvent.change(input, {
      target: { value: 'Upstream rate limit exceeded, please retry later' },
    })
    fireEvent.blur(input)

    expect(
      screen.getByText('Upstream rate limit exceeded, please retry later')
    ).toBeInTheDocument()
    expect(input).toHaveValue('')
  })

  test('Enter during IME composition does not prematurely commit draft', () => {
    render(<ControlledKeywordsInput />)

    const input = screen.getByRole('textbox')
    fireEvent.change(input, { target: { value: 'shangyou' } })
    fireEvent.keyDown(input, { key: 'Enter', isComposing: true, keyCode: 229 })

    expect(screen.queryAllByRole('listitem')).toHaveLength(0)
    expect(input).toHaveValue('shangyou')
  })

  test('deduplicates keywords case-insensitively while preserving first casing', () => {
    render(<ControlledKeywordsInput initial={['Rate Limit']} />)

    const input = screen.getByRole('textbox')
    fireEvent.change(input, { target: { value: 'rate limit' } })
    fireEvent.keyDown(input, { key: 'Enter' })

    expect(screen.getAllByRole('listitem')).toHaveLength(1)
    expect(screen.getByText('Rate Limit')).toBeInTheDocument()
    expect(input).toHaveValue('')
  })
})
