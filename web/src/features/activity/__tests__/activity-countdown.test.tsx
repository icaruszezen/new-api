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
import { describe, expect, test } from 'vitest'

import { ActivityCountdown } from '../components/activity-countdown'

describe('ActivityCountdown', () => {
  test('renders zero-padded segmented timer tiles and accessible label for active countdown', () => {
    render(
      <ActivityCountdown
        mode='active'
        parts={{ days: 2, hours: 5, minutes: 9, seconds: 4 }}
        accessibleLabel='Ends in 2d 5h 9m 4s'
      />
    )

    const timer = screen.getByRole('timer', { name: 'Ends in 2d 5h 9m 4s' })
    expect(timer).toBeInTheDocument()
    expect(screen.getByText('Ends in')).toBeInTheDocument()
    expect(screen.getByText('02')).toBeInTheDocument()
    expect(screen.getByText('05')).toBeInTheDocument()
    expect(screen.getByText('09')).toBeInTheDocument()
    expect(screen.getByText('04')).toBeInTheDocument()
  })

  test('renders upcoming prefix when mode is upcoming', () => {
    render(
      <ActivityCountdown
        mode='upcoming'
        parts={{ days: 0, hours: 12, minutes: 30, seconds: 0 }}
        accessibleLabel='Starts in 0d 12h 30m 0s'
      />
    )

    expect(screen.getByText('Starts in')).toBeInTheDocument()
    expect(screen.getByText('12')).toBeInTheDocument()
    expect(screen.getByText('30')).toBeInTheDocument()
  })
})
