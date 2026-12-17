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
/**
 * Decorative ambient wash shared with the next public pages: delicate mint and
 * lavender glow on light surfaces; deep midnight slate with teal/indigo mist
 * on dark surfaces.
 */
export function MonitoringAtmosphere() {
  return (
    <div
      aria-hidden='true'
      data-testid='monitoring-atmosphere'
      className='pricing-atmosphere pointer-events-none fixed inset-0 -z-10 select-none'
    />
  )
}
