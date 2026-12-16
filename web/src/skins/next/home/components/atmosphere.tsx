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
import heroInkDark from '../assets/hero-ink-dark.webp'
import heroInkLight from '../assets/hero-ink-light.webp'

/**
 * Decorative backdrop for the next landing page: a faint theme-aware radial
 * wash layered underneath the ink-and-network illustration (dark ink on light
 * canvas, pale ice-cyan ink on dark canvas). Never intercepts pointer events
 * or assistive technology.
 */
export function LandingAtmosphere() {
  return (
    <div
      aria-hidden='true'
      data-testid='landing-atmosphere'
      className='landing-atmosphere pointer-events-none absolute inset-0 -z-10 overflow-hidden select-none'
    >
      <div className='landing-ink-mask absolute top-14 -right-6 w-[84vw] max-w-[360px] opacity-40 sm:top-16 sm:right-0 sm:w-[70vw] sm:max-w-[540px] sm:opacity-55 md:w-[66vw] md:max-w-[920px] md:opacity-95 lg:w-[62vw] lg:max-w-[1160px] lg:opacity-100 dark:opacity-50 sm:dark:opacity-65 md:dark:opacity-95 lg:dark:opacity-100'>
        <div className='landing-ink-enter'>
          <img
            src={heroInkLight}
            alt=''
            width={640}
            height={432}
            decoding='async'
            fetchPriority='high'
            className='block h-auto w-full dark:hidden'
          />
          <img
            src={heroInkDark}
            alt=''
            width={640}
            height={432}
            decoding='async'
            fetchPriority='high'
            className='hidden h-auto w-full dark:block'
          />
        </div>
      </div>
    </div>
  )
}
