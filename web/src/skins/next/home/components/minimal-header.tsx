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
import { Link, useNavigate, useRouterState } from '@tanstack/react-router'
import { Menu } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { LanguageSwitcher } from '@/components/language-switcher'
// Imported from the concrete module instead of the `@/components/layout`
// barrel, which reaches the sidebar config and cycles back into features.
import { HeaderLogo } from '@/components/layout/components/header-logo'
import { NotificationPopover } from '@/components/notification-popover'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { ThemeSwitch } from '@/components/theme-switch'
import { Button } from '@/components/ui/button'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import { useNotifications } from '@/hooks/use-notifications'
import { useSystemConfig } from '@/hooks/use-system-config'
import { useTopNavLinks, type TopNavLink } from '@/hooks/use-top-nav-links'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { isNextConsoleHomePath } from '../../../console-home-path'
import { LANDING_MEASURE_CLASS, PUBLIC_MEASURE_CLASS } from '../layout'

const FLAT_NAV_LINK_CLASS =
  'text-muted-foreground hover:text-foreground relative rounded-none px-2.5 py-1.5 text-sm transition-colors'

const FLAT_ACTIVE_NAV_LINK_CLASS = 'text-foreground font-medium'

const FLOATING_NAV_LINK_CLASS =
  'text-muted-foreground hover:text-foreground relative rounded-full px-3 py-1 text-[13px] transition-colors'

const FLOATING_ACTIVE_NAV_LINK_CLASS =
  'bg-teal-500/12 text-teal-700 hover:text-teal-700 font-medium dark:bg-teal-400/15 dark:text-teal-300 dark:hover:text-teal-300'

type MinimalHeaderVariant = 'flat' | 'floating'

type HeaderNavLinksProps = {
  links: TopNavLink[]
  pathname: string
  onAuthLink: (href: string) => void
  onNavigate?: () => void
  variant?: 'bar' | 'sheet'
  headerVariant?: MinimalHeaderVariant
  className?: string
  linkClassName?: string
}

function HeaderNavLinks(props: HeaderNavLinksProps) {
  const isSheet = props.variant === 'sheet'
  const isFloating = props.headerVariant === 'floating'

  return (
    <div className={props.className}>
      {props.links.map((link) => {
        const isActive =
          props.pathname === link.href ||
          (isNextConsoleHomePath(link.href) &&
            isNextConsoleHomePath(props.pathname))
        const useFloatingBarStyle = isFloating && !isSheet
        const className = cn(
          useFloatingBarStyle ? FLOATING_NAV_LINK_CLASS : FLAT_NAV_LINK_CLASS,
          isSheet && 'inline-flex items-center gap-2',
          props.linkClassName,
          isActive &&
            (useFloatingBarStyle
              ? FLOATING_ACTIVE_NAV_LINK_CLASS
              : FLAT_ACTIVE_NAV_LINK_CLASS),
          link.disabled && 'pointer-events-none opacity-50'
        )
        const activeIndicator = isActive ? (
          <span
            aria-hidden='true'
            data-nav-indicator='active'
            className={cn(
              'rounded-full',
              isFloating ? 'bg-teal-500 dark:bg-teal-400' : 'bg-foreground',
              isSheet && 'size-1.5 shrink-0',
              !isSheet &&
                !isFloating &&
                'absolute bottom-0 left-1/2 size-1 -translate-x-1/2',
              !isSheet &&
                isFloating &&
                'absolute -bottom-[10px] left-1/2 h-[2px] w-6 -translate-x-1/2 dark:shadow-[0_0_8px_rgb(45_212_191/0.75)]'
            )}
          />
        ) : null

        if (link.external) {
          return (
            <a
              key={link.href}
              href={link.href}
              target='_blank'
              rel='noopener noreferrer'
              aria-current={isActive ? 'page' : undefined}
              aria-disabled={link.disabled}
              tabIndex={link.disabled ? -1 : undefined}
              className={className}
              onClick={props.onNavigate}
            >
              {isSheet && activeIndicator}
              {link.title}
              {!isSheet && activeIndicator}
            </a>
          )
        }

        return (
          <Link
            key={link.href}
            to={link.href}
            disabled={link.disabled}
            aria-current={isActive ? 'page' : undefined}
            onClick={(event) => {
              if (link.requiresAuth) {
                event.preventDefault()
                props.onAuthLink(link.href)
              }
              props.onNavigate?.()
            }}
            className={className}
          >
            {isSheet && activeIndicator}
            {link.title}
            {!isSheet && activeIndicator}
          </Link>
        )
      })}
    </div>
  )
}

type MinimalHeaderProps = {
  variant?: MinimalHeaderVariant
}

/**
 * Header for the next public and console-home chrome. Console pages use the
 * full-width flat variant; public pages use the floating frosted pill variant.
 * Logo sits left, configured nav links sit in the center on wide viewports,
 * and account controls stay on the right. Narrow viewports drop language/theme
 * from the bar, keep notifications and account, and open nav plus those
 * utilities in a sheet.
 */
export function MinimalHeader(props: MinimalHeaderProps) {
  const headerVariant = props.variant ?? 'flat'
  const isFloating = headerVariant === 'floating'
  const { t } = useTranslation()
  const navigate = useNavigate()
  const routerState = useRouterState()
  const { auth } = useAuthStore()
  const { systemName, logo, loading, logoLoaded } = useSystemConfig()
  const links = useTopNavLinks()
  const notifications = useNotifications()
  const [menuOpen, setMenuOpen] = useState(false)

  const pathname = routerState.location.pathname
  const isAuthenticated = !!auth.user

  const handleAuthLink = (href: string) => {
    navigate({
      to: '/sign-in',
      search: { redirect: href },
    })
  }

  return (
    <header
      data-header-variant={headerVariant}
      className={cn(
        'sticky top-0 z-50',
        isFloating
          ? 'pointer-events-none px-4 pt-[calc(env(safe-area-inset-top)+0.75rem)] sm:px-6 sm:pt-[calc(env(safe-area-inset-top)+1rem)]'
          : 'border-border bg-background/80 border-b pt-[env(safe-area-inset-top)] backdrop-blur-md'
      )}
    >
      <nav
        className={cn(
          isFloating
            ? [
                PUBLIC_MEASURE_CLASS,
                'pointer-events-auto flex h-12 touch-manipulation items-center justify-between gap-3 rounded-full border border-white/90 bg-white/80 px-4 shadow-[0_10px_30px_-8px_rgb(15_23_42/0.09),0_2px_8px_-2px_rgb(15_23_42/0.04)] ring-1 ring-slate-900/[0.04] backdrop-blur-xl sm:grid sm:h-12 sm:grid-cols-[1fr_auto_1fr] sm:gap-4 sm:px-5 dark:border-white/[0.11] dark:bg-[#0f1724]/72 dark:shadow-[0_12px_36px_-10px_rgb(0_0_0/0.6),inset_0_1px_0_rgb(255_255_255/0.06)] dark:ring-white/[0.03]',
              ]
            : [
                LANDING_MEASURE_CLASS,
                'flex h-14 touch-manipulation items-center justify-between gap-3',
                'sm:grid sm:h-16 sm:grid-cols-[1fr_auto_1fr] sm:gap-4',
              ]
        )}
      >
        <Link
          to='/'
          className='group flex min-w-0 items-center gap-2 justify-self-start sm:gap-2.5'
        >
          <div className='flex size-6 shrink-0 items-center justify-center'>
            {loading ? (
              <Skeleton className='size-full rounded-md' />
            ) : (
              <HeaderLogo
                src={logo}
                loading={loading}
                logoLoaded={logoLoaded}
                className='size-full rounded-md object-contain'
              />
            )}
          </div>
          <span className='max-w-[40vw] min-w-0 truncate text-sm font-semibold tracking-tight sm:max-w-[16rem]'>
            {loading ? <Skeleton className='h-4 w-16' /> : systemName}
          </span>
        </Link>

        <HeaderNavLinks
          links={links}
          pathname={pathname}
          onAuthLink={handleAuthLink}
          headerVariant={headerVariant}
          className={cn(
            'hidden items-center justify-center sm:flex',
            isFloating ? 'gap-1' : 'gap-0.5'
          )}
        />

        <div className='flex shrink-0 items-center justify-end gap-2'>
          <div className='hidden items-center gap-2 sm:flex'>
            <LanguageSwitcher />
            <ThemeSwitch />
          </div>
          <NotificationPopover
            className='size-10 sm:size-9'
            open={notifications.popoverOpen}
            onOpenChange={notifications.setPopoverOpen}
            unreadCount={notifications.unreadCount}
            activeTab={notifications.activeTab}
            onTabChange={notifications.setActiveTab}
            notice={notifications.notice}
            announcements={notifications.announcements}
            loading={notifications.loading}
          />

          {loading && (
            <Skeleton className='size-10 rounded-md sm:h-8 sm:w-16' />
          )}
          {!loading && isAuthenticated && (
            <ProfileDropdown
              triggerClassName={cn(
                'size-10 sm:size-6',
                isFloating && 'rounded-full sm:size-7'
              )}
            />
          )}
          {!loading && !isAuthenticated && (
            <Link
              to='/sign-in'
              className='px-1.5 text-sm font-medium transition-opacity hover:opacity-70'
            >
              {t('Sign in')}
            </Link>
          )}
          <Button
            type='button'
            variant='ghost'
            size='icon'
            className='size-11 sm:hidden'
            aria-label={t('Open menu')}
            aria-expanded={menuOpen}
            onClick={() => setMenuOpen(true)}
          >
            <Menu className='size-5' aria-hidden='true' />
          </Button>
        </div>
      </nav>

      <Sheet open={menuOpen} onOpenChange={setMenuOpen}>
        <SheetContent side='right' className='sm:max-w-xs'>
          <SheetHeader>
            <SheetTitle>{systemName}</SheetTitle>
            <SheetDescription className='sr-only'>
              {t('Open menu')}
            </SheetDescription>
          </SheetHeader>
          <HeaderNavLinks
            links={links}
            pathname={pathname}
            onAuthLink={handleAuthLink}
            onNavigate={() => setMenuOpen(false)}
            variant='sheet'
            headerVariant={headerVariant}
            className='flex flex-1 flex-col items-stretch gap-1 px-4'
            linkClassName='px-1 py-2.5 text-base'
          />
          <SheetFooter className='border-border border-t'>
            <p className='text-muted-foreground text-xs'>{t('Preferences')}</p>
            <div className='flex items-center gap-2'>
              <LanguageSwitcher />
              <ThemeSwitch />
            </div>
          </SheetFooter>
        </SheetContent>
      </Sheet>
    </header>
  )
}
