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
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, test, vi } from 'vitest'

import type { TopNavLink } from '@/hooks/use-top-nav-links'

import { MinimalHeader } from '../components/minimal-header'

const routerStateRef = vi.hoisted(() => ({ pathname: '/' }))
const authUserRef = vi.hoisted(() => ({
  current: null as { username: string } | null,
}))
const systemConfigLoadingRef = vi.hoisted(() => ({ current: false }))

const NAV_LINKS: TopNavLink[] = [
  { title: 'Home', href: '/' },
  { title: 'Console', href: '/dashboard' },
  { title: 'Model Square', href: '/pricing' },
  { title: 'Docs', href: '/docs' },
]

vi.mock('@tanstack/react-router', () => ({
  Link: (props: {
    to: string
    children: ReactNode
    className?: string
    'aria-current'?: 'page'
    onClick?: (event: { preventDefault: () => void }) => void
  }) => (
    <a
      href={props.to}
      className={props.className}
      aria-current={props['aria-current']}
      onClick={props.onClick}
    >
      {props.children}
    </a>
  ),
  useNavigate: () => vi.fn(),
  useRouterState: () => ({ location: { pathname: routerStateRef.pathname } }),
}))

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: () => ({ auth: { user: authUserRef.current } }),
}))

vi.mock('@/hooks/use-system-config', () => ({
  useSystemConfig: () => ({
    systemName: 'AIGC Pro',
    logo: '',
    loading: systemConfigLoadingRef.current,
    logoLoaded: true,
    footerHtml: undefined,
  }),
}))

vi.mock('@/hooks/use-top-nav-links', () => ({
  useTopNavLinks: () => NAV_LINKS,
}))

vi.mock('@/hooks/use-notifications', () => ({
  useNotifications: () => ({
    popoverOpen: false,
    setPopoverOpen: () => undefined,
    unreadCount: 0,
    activeTab: 'notice',
    setActiveTab: () => undefined,
    notice: '',
    announcements: [],
    loading: false,
  }),
}))

vi.mock('@/components/language-switcher', () => ({
  LanguageSwitcher: () => <button type='button'>Change language</button>,
}))

vi.mock('@/components/theme-switch', () => ({
  ThemeSwitch: () => <button type='button'>Toggle theme</button>,
}))

vi.mock('@/components/notification-popover', () => ({
  NotificationPopover: () => <button type='button'>Notifications</button>,
}))

vi.mock('@/components/profile-dropdown', () => ({
  ProfileDropdown: () => <button type='button'>Account</button>,
}))

describe('next public header', () => {
  beforeEach(() => {
    routerStateRef.pathname = '/'
    authUserRef.current = null
    systemConfigLoadingRef.current = false
  })

  test('places the logo on the left, nav links in the center, and sign-in on the right', () => {
    render(<MinimalHeader />)

    const nav = screen.getByRole('navigation')
    expect(nav).toHaveClass('flex')
    expect(nav).toHaveClass('justify-between')
    expect(nav).toHaveClass('sm:grid')
    expect(nav).toHaveClass('sm:grid-cols-[1fr_auto_1fr]')

    const columns = [...nav.children]
    expect(columns).toHaveLength(3)
    expect(columns[0]).toHaveTextContent('AIGC Pro')
    expect(columns[0]).toHaveClass('justify-self-start')
    expect(columns[1]).toHaveTextContent('Home')
    expect(columns[1]).toHaveTextContent('Model Square')
    expect(columns[1]).toHaveTextContent('Docs')
    expect(columns[2]).toHaveTextContent('Sign in')
    expect(columns[2]).toHaveClass('justify-end')
    expect(columns[2]).toHaveClass('gap-2')

    const brandName = within(columns[0] as HTMLElement).getByText('AIGC Pro')
    expect(brandName).toHaveClass('truncate')
    expect(brandName).toHaveClass('max-w-[40vw]')
  })

  test('keeps notifications and sign-in on the bar and puts the menu last on narrow viewports', () => {
    render(<MinimalHeader />)

    const actions = screen.getByRole('navigation').lastElementChild
    expect(actions).not.toBeNull()

    expect(
      within(actions as HTMLElement).getByRole('button', {
        name: 'Notifications',
      })
    ).toBeInTheDocument()
    expect(
      within(actions as HTMLElement).getByRole('link', { name: 'Sign in' })
    ).toBeInTheDocument()

    const menu = within(actions as HTMLElement).getByRole('button', {
      name: 'Open menu',
    })
    expect(actions?.lastElementChild).toBe(menu)
    expect(menu).toHaveClass('size-11')
    expect(menu).toHaveClass('sm:hidden')
    expect(menu).toHaveAttribute('aria-expanded', 'false')
  })

  test('hides language and theme from the bar on narrow viewports and keeps them in the menu', async () => {
    const user = userEvent.setup()
    render(<MinimalHeader />)

    const nav = screen.getByRole('navigation')
    const languageInBar = within(nav).getByRole('button', {
      name: 'Change language',
    })
    const themeInBar = within(nav).getByRole('button', {
      name: 'Toggle theme',
    })

    expect(languageInBar.parentElement).toHaveClass('hidden')
    expect(languageInBar.parentElement).toHaveClass('sm:flex')
    expect(themeInBar.parentElement).toBe(languageInBar.parentElement)

    await user.click(screen.getByRole('button', { name: 'Open menu' }))

    const dialog = await screen.findByRole('dialog')
    expect(
      within(dialog).getByRole('button', { name: 'Change language' })
    ).toBeInTheDocument()
    expect(
      within(dialog).getByRole('button', { name: 'Toggle theme' })
    ).toBeInTheDocument()
    expect(within(dialog).getByText('Preferences')).toBeInTheDocument()
  })

  test('keeps the signed-in account control on the bar instead of moving it into the menu', () => {
    authUserRef.current = { username: 'z' }
    render(<MinimalHeader />)

    const actions = screen.getByRole('navigation').lastElementChild
    expect(
      within(actions as HTMLElement).getByRole('button', { name: 'Account' })
    ).toBeInTheDocument()
    expect(
      within(actions as HTMLElement).queryByRole('link', { name: 'Sign in' })
    ).toBeNull()
  })

  test('marks the current public route with aria-current and a teal active indicator', () => {
    routerStateRef.pathname = '/pricing'
    render(<MinimalHeader />)

    const modelSquare = screen.getByRole('link', { name: 'Model Square' })
    expect(modelSquare).toHaveAttribute('aria-current', 'page')
    expect(modelSquare).toHaveClass('rounded-full', 'font-medium')
    expect(modelSquare).not.toHaveClass('underline')
    const indicator = modelSquare.querySelector('[data-nav-indicator="active"]')
    expect(indicator).not.toBeNull()
    expect(indicator).toHaveAttribute('aria-hidden', 'true')
    expect(indicator).toHaveClass('rounded-full')

    const home = screen.getByRole('link', { name: 'Home' })
    expect(home).not.toHaveAttribute('aria-current')
    expect(home.querySelector('[data-nav-indicator="active"]')).toBeNull()

    const consoleLink = screen.getByRole('link', { name: 'Console' })
    expect(consoleLink).not.toHaveAttribute('aria-current')
    expect(
      consoleLink.querySelector('[data-nav-indicator="active"]')
    ).toBeNull()
  })

  test('marks Console active in floating bar and mobile sheet after /dashboard redirects to overview', async () => {
    const user = userEvent.setup()
    routerStateRef.pathname = '/dashboard/overview'
    render(<MinimalHeader />)

    expect(screen.getByRole('banner')).toHaveAttribute(
      'data-header-variant',
      'floating'
    )
    expect(screen.getByRole('navigation')).toHaveClass(
      'rounded-full',
      'backdrop-blur-xl',
      'max-w-5xl'
    )

    const consoleLink = screen.getByRole('link', { name: 'Console' })
    expect(consoleLink).toHaveAttribute('aria-current', 'page')
    expect(consoleLink).toHaveClass('rounded-full', 'font-medium')
    expect(consoleLink).not.toHaveClass('underline')
    expect(
      consoleLink.querySelector('[data-nav-indicator="active"]')
    ).toBeInTheDocument()

    expect(screen.getByRole('link', { name: 'Home' })).not.toHaveAttribute(
      'aria-current'
    )
    expect(
      screen.getByRole('link', { name: 'Model Square' })
    ).not.toHaveAttribute('aria-current')

    await user.click(screen.getByRole('button', { name: 'Open menu' }))

    const dialog = await screen.findByRole('dialog')
    const mobileConsole = within(dialog).getByRole('link', { name: 'Console' })
    expect(mobileConsole).toHaveAttribute('aria-current', 'page')
    expect(mobileConsole).toHaveClass('text-foreground', 'font-medium')
    expect(
      mobileConsole.querySelector('[data-nav-indicator="active"]')
    ).toBeInTheDocument()
    expect(
      within(dialog)
        .getByRole('link', { name: 'Home' })
        .querySelector('[data-nav-indicator="active"]')
    ).toBeNull()
  })

  test('does not mark Console active on other dashboard analytics sections', () => {
    routerStateRef.pathname = '/dashboard/models'
    render(<MinimalHeader />)

    const consoleLink = screen.getByRole('link', { name: 'Console' })
    expect(consoleLink).not.toHaveAttribute('aria-current')
    expect(
      consoleLink.querySelector('[data-nav-indicator="active"]')
    ).toBeNull()
  })

  test('opens the same nav links from the mobile menu', async () => {
    const user = userEvent.setup()
    render(<MinimalHeader />)

    await user.click(screen.getByRole('button', { name: 'Open menu' }))

    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByRole('link', { name: 'Home' })).toHaveAttribute(
      'href',
      '/'
    )
    expect(
      within(dialog).getByRole('link', { name: 'Model Square' })
    ).toHaveAttribute('href', '/pricing')
    expect(within(dialog).getByRole('link', { name: 'Docs' })).toHaveAttribute(
      'href',
      '/docs'
    )
  })

  test('renders a floating frosted pill navigation bar with teal active state by default', async () => {
    const user = userEvent.setup()
    routerStateRef.pathname = '/'
    render(<MinimalHeader />)

    const header = screen.getByRole('banner')
    expect(header).toHaveAttribute('data-header-variant', 'floating')
    expect(header).toHaveClass('sticky', 'top-0')

    const nav = screen.getByRole('navigation')
    expect(nav).toHaveClass('rounded-full', 'backdrop-blur-xl', 'max-w-5xl')

    const home = screen.getByRole('link', { name: 'Home' })
    expect(home).toHaveAttribute('aria-current', 'page')
    expect(home).toHaveClass('rounded-full', 'font-medium')
    const indicator = home.querySelector('[data-nav-indicator="active"]')
    expect(indicator).toBeInTheDocument()
    expect(indicator).toHaveAttribute('aria-hidden', 'true')

    await user.click(screen.getByRole('button', { name: 'Open menu' }))
    const dialog = await screen.findByRole('dialog')
    const mobileHome = within(dialog).getByRole('link', { name: 'Home' })
    expect(mobileHome).toHaveAttribute('aria-current', 'page')
    expect(
      mobileHome.querySelector('[data-nav-indicator="active"]')
    ).toBeInTheDocument()
  })

  test('renders the auth control immediately while system config is still loading so right-side header actions do not shift', () => {
    systemConfigLoadingRef.current = true
    const { rerender } = render(<MinimalHeader />)

    const actions = screen.getByRole('navigation').lastElementChild
    expect(
      within(actions as HTMLElement).getByRole('link', { name: 'Sign in' })
    ).toBeInTheDocument()

    authUserRef.current = { username: 'z' }
    rerender(<MinimalHeader />)

    expect(
      within(actions as HTMLElement).getByRole('button', { name: 'Account' })
    ).toBeInTheDocument()
    expect(
      within(actions as HTMLElement).queryByRole('link', { name: 'Sign in' })
    ).toBeNull()
  })
})
