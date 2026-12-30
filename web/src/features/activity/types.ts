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
export type ActivityPhase = 'disabled' | 'upcoming' | 'active' | 'ended'

export type ActivityPrizeType = 'manual' | 'quota' | 'thanks'

export type ActivityClaimStatus = 0 | 1 | 2 | 3

export type ActivityConfig = {
  id?: number
  round_id: number
  visible: boolean
  phase?: ActivityPhase
  menu_title: string
  title: string
  rules_markdown: string
  start_time: number
  end_time: number
  server_time?: number
  daily_free_draws: number
  free_draw_require_email?: boolean
  free_draw_min_account_days?: number
  free_draw_min_topup_quota?: number
  invite_reward_draws: number
  invite_require_topup: boolean
  invite_topup_min_quota?: number
  invite_max_draws: number
  topup_threshold_quota: number
  topup_reward_draws: number
  topup_max_draws: number
  count_redemption_as_topup?: boolean
  fallback_prize_enabled?: boolean
  fallback_prize_name?: string
  fallback_prize_description?: string
  fallback_prize_min_quota?: number
  fallback_prize_max_quota?: number
  updated_time?: number
  updated_by?: number
}

export type ActivityPrize = {
  id: number
  name: string
  description: string
  type: ActivityPrizeType
  quota: number
  probability_bps: number
  probability: number
  total_stock: number
  remaining_stock: number
  unlimited_stock: boolean
  image_id: number
  color: string
  sort_order: number
  version?: number
}

export type ActivityUserDrawSummary = {
  round_id: number
  daily_free_total: number
  daily_free_used: number
  daily_free_remaining: number
  daily_free_eligible?: boolean
  daily_free_ineligible_reasons?: string[]
  bonus_draws: number
  total_available_draws: number
  invite_draws_awarded: number
  topup_cumulative_quota: number
  topup_pending_quota?: number
  topup_draws_awarded: number
  next_topup_remaining_quota: number
  total_draws_used: number
}

export type ActivityDrawRecord = {
  id: number
  round_id: number
  user_id: number
  prize_id: number
  original_prize_id: number
  prize_name: string
  prize_type: ActivityPrizeType
  prize_quota: number
  prize_image_id: number
  is_fallback?: boolean
  redeem_code: string | null
  claim_status: ActivityClaimStatus
  claimed_by: number
  claimed_time: number
  claim_remark: string
  revoked_by: number
  revoked_time: number
  revoke_remark: string
  chance_source: string
  created_time: number
  username?: string
  display_name?: string
  claimed_by_name?: string
  revoked_by_name?: string
}

export type ActivityOverviewResponse = {
  config: ActivityConfig & { phase: ActivityPhase; server_time: number }
  prizes: ActivityPrize[]
  draw_summary: ActivityUserDrawSummary
}

export type ActivityDrawResult = {
  record: ActivityDrawRecord
  prize: ActivityPrize
  degraded: boolean
  draw_summary: ActivityUserDrawSummary
}

export type ActivityAdminConfigResponse = {
  config: ActivityConfig
  phase: ActivityPhase
  server_time: number
  prizes: ActivityPrize[]
}

export type ActivityChanceLog = {
  id: number
  round_id: number
  user_id: number
  delta: number
  source: string
  remark: string
  operator_id: number
  created_time: number
  username?: string
  operator_name?: string
}

export type ActivityPaginatedResponse<T> = {
  page: number
  page_size: number
  total: number
  items: T[]
}

export type ActivityUploadedImage = {
  id: number
  mime_type: string
  size: number
  width: number
  height: number
}

export type ActivityConfigPayload = {
  visible: boolean
  menu_title: string
  title: string
  rules_markdown: string
  start_time: number
  end_time: number
  daily_free_draws: number
  free_draw_require_email: boolean
  free_draw_min_account_days: number
  free_draw_min_topup_quota: number
  invite_reward_draws: number
  invite_require_topup: boolean
  invite_topup_min_quota: number
  invite_max_draws: number
  topup_threshold_quota: number
  topup_reward_draws: number
  topup_max_draws: number
  count_redemption_as_topup: boolean
}

export type ActivityPrizePayload = {
  id: number
  name: string
  description: string
  type: ActivityPrizeType
  quota: number
  probability: number
  unlimited_stock: boolean
  total_stock: number
  remaining_stock: number
  image_id: number
  color: string
  expected_version?: number
  stock_delta?: number
  stock_edited?: boolean
}

export type ActivityFallbackPrizePayload = {
  enabled: boolean
  name: string
  description: string
  min_quota: number
  max_quota: number
}

export type ActivityAdminRecordsQuery = {
  p?: number
  page_size?: number
  keyword?: string
  redeem_code?: string
  prize_id?: number
  prize_type?: string
  claim_status?: number
  round_id?: number
  only_winners?: boolean
}

export type ActivityChanceLogsQuery = {
  p?: number
  page_size?: number
  keyword?: string
  round_id?: number
  source?: string
}
