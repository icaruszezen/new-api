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
import type { MonitorView } from '@/features/channel-monitoring/types'

export type OnlineSummaryTone = 'healthy' | 'degraded' | 'down' | 'empty'

export type SuccessRateSummaryTone =
  | 'stable'
  | 'fluctuating'
  | 'abnormal'
  | 'empty'

export type ChannelMonitoringStats = {
  total: number
  online: number
  abnormal: number
  avgSuccessRate: number | null
  avgFirstTokenMs: number | null
  onlineTone: OnlineSummaryTone
  successRateTone: SuccessRateSummaryTone
}

export function isAbnormalMonitor(monitor: MonitorView): boolean {
  return monitor.status === 'degraded' || monitor.status === 'down'
}

function resolveOnlineTone(
  total: number,
  online: number,
  abnormal: number
): OnlineSummaryTone {
  if (total === 0 || (online === 0 && abnormal === 0)) {
    return 'empty'
  }
  if (abnormal === 0) {
    return 'healthy'
  }
  if (online === 0) {
    return 'down'
  }
  return 'degraded'
}

function resolveSuccessRateTone(
  avgSuccessRate: number | null
): SuccessRateSummaryTone {
  if (avgSuccessRate === null) {
    return 'empty'
  }
  if (avgSuccessRate >= 95) {
    return 'stable'
  }
  if (avgSuccessRate >= 85) {
    return 'fluctuating'
  }
  return 'abnormal'
}

/**
 * Aggregates global channel monitoring KPIs across all configured monitors.
 * Online counts `up` monitors; abnormal counts `degraded` + `down` monitors;
 * `unknown` monitors remain in the total denominator only.
 */
export function computeChannelMonitoringStats(
  monitors: readonly MonitorView[]
): ChannelMonitoringStats {
  let online = 0
  let abnormal = 0
  let uptimeSum = 0
  let uptimeCount = 0
  let ttftSum = 0
  let ttftCount = 0

  for (const monitor of monitors) {
    if (monitor.status === 'up') {
      online += 1
    } else if (isAbnormalMonitor(monitor)) {
      abnormal += 1
    }

    if (monitor.uptime !== null && !Number.isNaN(monitor.uptime)) {
      uptimeSum += monitor.uptime
      uptimeCount += 1
    }

    if (monitor.avg_ttft_ms > 0) {
      ttftSum += monitor.avg_ttft_ms
      ttftCount += 1
    }
  }

  const total = monitors.length
  const avgSuccessRate = uptimeCount > 0 ? uptimeSum / uptimeCount : null
  const avgFirstTokenMs = ttftCount > 0 ? Math.round(ttftSum / ttftCount) : null

  return {
    total,
    online,
    abnormal,
    avgSuccessRate,
    avgFirstTokenMs,
    onlineTone: resolveOnlineTone(total, online, abnormal),
    successRateTone: resolveSuccessRateTone(avgSuccessRate),
  }
}
