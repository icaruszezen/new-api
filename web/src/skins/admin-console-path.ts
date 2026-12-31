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
const ADMIN_CONSOLE_PATHS = [
  '/first-token-errors',
  '/health-monitor',
  '/channels',
  '/channel-monitoring-settings',
  '/iq-check-settings',
  '/error-message-overrides',
  '/billing-corrections',
  '/ticket-management',
  '/models',
  '/users',
  '/redemption-codes',
  '/activity-management',
  '/subscriptions',
  '/system-info',
  '/system-settings',
] as const

/**
 * Dedicated admin-console routes that should drop a user-console preview.
 * Shared pages such as `/dashboard` and `/usage-logs` are intentionally
 * excluded so preview does not fake `useIsAdmin()` on those screens.
 */
export function isAdminConsolePath(pathname: string): boolean {
  return ADMIN_CONSOLE_PATHS.some(
    (prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`)
  )
}

/**
 * One-shot `?preview=1` deep link. The flag is never the source of truth;
 * callers persist it to the session store and then replace the URL.
 */
export function consumePreviewSearchParam(searchStr: string): {
  wantsPreview: boolean
  nextSearchStr: string
} {
  const raw = searchStr.startsWith('?') ? searchStr.slice(1) : searchStr
  const params = new URLSearchParams(raw)
  const wantsPreview = params.get('preview') === '1'
  if (!wantsPreview) {
    return { wantsPreview: false, nextSearchStr: searchStr }
  }

  params.delete('preview')
  const remaining = params.toString()
  return {
    wantsPreview: true,
    nextSearchStr: remaining ? `?${remaining}` : '',
  }
}
