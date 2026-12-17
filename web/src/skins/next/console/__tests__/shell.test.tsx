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
import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, test, vi } from 'vitest'

const pathnameRef = { current: '/dashboard/overview' }

vi.mock('@tanstack/react-router', () => ({
  Outlet: () => <div data-testid='console-outlet' />,
  useRouterState: (options?: {
    select?: (state: { location: { pathname: string } }) => unknown
  }) => {
    const state = { location: { pathname: pathnameRef.current } }
    return options?.select ? options.select(state) : state
  },
}))

vi.mock('../../home/components/minimal-header', () => ({
  MinimalHeader: () => (
    <header data-testid='next-header'>console header</header>
  ),
}))

const { NextConsoleShell } = await import('../shell')

describe('next console shell', () => {
  afterEach(() => {
    pathnameRef.current = '/dashboard/overview'
    document.body.removeAttribute('data-next-console')
  })

  test('marks the page with next tokens and offsets a preview banner', () => {
    const view = render(<NextConsoleShell previewOffset />)

    expect(document.body.hasAttribute('data-next-console')).toBe(true)
    expect(screen.getByTestId('pricing-atmosphere')).toHaveAttribute(
      'aria-hidden',
      'true'
    )
    expect(screen.getByTestId('pricing-atmosphere')).toHaveClass(
      'pricing-atmosphere'
    )
    expect(screen.getByTestId('next-header')).toBeInTheDocument()
    expect(screen.getByRole('main')).toHaveAttribute('id', 'content')
    expect(screen.getByRole('main')).toHaveClass('max-w-7xl')
    expect(screen.getByRole('main')).toHaveClass('flex')
    expect(screen.getByRole('main')).toHaveClass('flex-col')
    expect(screen.getByRole('main')).toHaveClass('min-h-0')
    expect(view.container.firstElementChild).toHaveAttribute(
      'data-skin',
      'next'
    )
    expect(view.container.firstElementChild).toHaveClass('pt-9')
    expect(view.container.firstElementChild).toHaveClass('[&_header]:top-9')

    view.unmount()
    expect(document.body.hasAttribute('data-next-console')).toBe(false)
  })

  test('fills the viewport on first-token-errors without the landing side gutters', () => {
    pathnameRef.current = '/first-token-errors'
    render(<NextConsoleShell />)

    const main = screen.getByRole('main')
    expect(main).toHaveClass('w-full')
    expect(main).toHaveClass('px-0')
    expect(main).toHaveClass('py-0')
    expect(main).not.toHaveClass('max-w-7xl')
    expect(main).not.toHaveClass('px-6')
  })

  test('fills the viewport on usage-logs without the landing side gutters', () => {
    pathnameRef.current = '/usage-logs/common'
    render(<NextConsoleShell />)

    const main = screen.getByRole('main')
    expect(main).toHaveClass('w-full')
    expect(main).toHaveClass('px-0')
    expect(main).toHaveClass('py-0')
    expect(main).not.toHaveClass('max-w-7xl')
    expect(main).not.toHaveClass('px-6')
  })
})
