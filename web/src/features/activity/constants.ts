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
import type { ActivityClaimStatus, ActivityPrizeType } from './types'

export const ACTIVITY_CLAIM_STATUS = {
  NONE: 0 as ActivityClaimStatus,
  PENDING: 1 as ActivityClaimStatus,
  CLAIMED: 2 as ActivityClaimStatus,
  AUTO_ISSUED: 3 as ActivityClaimStatus,
} as const

export const ACTIVITY_PRIZE_TYPES: readonly ActivityPrizeType[] = [
  'manual',
  'quota',
  'thanks',
]

export const ACTIVITY_THANKS_SECTOR_COLOR = '#F3DFC8'

export const ACTIVITY_WHEEL_PALETTE = [
  '#C81E2B',
  '#FFF5E1',
  '#E03131',
  '#FDE6B8',
  '#9E1422',
  '#FFEBD2',
  '#C2410C',
  '#FBE3A4',
  '#B91C1C',
  '#FFF1E6',
  '#B45309',
  '#FDE2CC',
] as const

export const ACTIVITY_ACCEPTED_IMAGE_TYPES = [
  'image/png',
  'image/jpeg',
  'image/gif',
  'image/webp',
]

export const ACTIVITY_ALLOWED_SERVED_IMAGE_TYPES = ['image/png', 'image/jpeg']

export const ACTIVITY_QUERY_KEYS = {
  overview: ['activity', 'overview'] as const,
  selfRecords: ['activity', 'records', 'self'] as const,
  prizeImage: (imageId: number) => ['activity', 'image', imageId] as const,
  adminConfig: ['activity', 'admin', 'config'] as const,
  adminRecords: ['activity', 'admin', 'records'] as const,
  adminChanceLogs: ['activity', 'admin', 'chance-logs'] as const,
} as const
