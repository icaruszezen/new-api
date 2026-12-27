package model

import (
	"context"
	"math"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 渠道监控 beat 状态，与前端状态条配色一一对应。
const (
	ChannelMonitorStatusUp   = 1
	ChannelMonitorStatusSlow = 2
	ChannelMonitorStatusDown = 3

	// ChannelMonitorNormalRateThresholdPercent 是 5 分钟窗口判定为「正常」的最低成功率百分比（含）。
	ChannelMonitorNormalRateThresholdPercent = 98
)

// ResolveChannelMonitorBeatStatus 仅按窗口成功率判定 5 分钟格状态：
// 无有效样本返回 0；0% 为异常（down）；(0%, 98%) 为降级（slow）；>= 98% 为正常（up）。
// 慢响应计入可用成功数，不再单独触发降级。
func ResolveChannelMonitorBeatStatus(available int64, total int64) int {
	if total <= 0 {
		return 0
	}
	if available <= 0 {
		return ChannelMonitorStatusDown
	}
	if available >= total {
		return ChannelMonitorStatusUp
	}
	// 98/100 约简为 49/50，使用整数乘法避免浮点舍入误差；极大计数回退到浮点防止溢出。
	if total <= math.MaxInt64/50 {
		if available*50 >= total*49 {
			return ChannelMonitorStatusUp
		}
		return ChannelMonitorStatusSlow
	}
	if float64(available)/float64(total)*100 >= ChannelMonitorNormalRateThresholdPercent {
		return ChannelMonitorStatusUp
	}
	return ChannelMonitorStatusSlow
}

// beat 来源，用于区分真实用户流量与系统主动探测。
const (
	ChannelMonitorSourceUser  = 1
	ChannelMonitorSourceProbe = 2
)

// ChannelMonitorBeat 是状态条上的一格。BucketTs 已按采样窗口（5 分钟）对齐，
// 同一 (monitor_id, bucket_ts) 只保留一条记录。
// Status / TtftMs 是窗口代表样本；Request*、TtftSumMs 与 Cache* 累计该窗全部计入的请求。
type ChannelMonitorBeat struct {
	Id                    int64  `json:"id" gorm:"primaryKey"`
	MonitorId             string `json:"monitor_id" gorm:"size:64;uniqueIndex:idx_cm_beat_monitor_bucket,priority:1"`
	BucketTs              int64  `json:"bucket_ts" gorm:"uniqueIndex:idx_cm_beat_monitor_bucket,priority:2;index:idx_cm_beat_bucket_ts"`
	Status                int    `json:"status" gorm:"default:0"`
	TtftMs                int    `json:"ttft_ms" gorm:"default:0"`
	ChannelId             int    `json:"channel_id" gorm:"default:0"`
	Source                int    `json:"source" gorm:"default:0"`
	RequestTotal          int64  `json:"request_total" gorm:"default:0"`
	RequestUp             int64  `json:"request_up" gorm:"default:0"`
	RequestSlow           int64  `json:"request_slow" gorm:"default:0"`
	RequestDown           int64  `json:"request_down" gorm:"default:0"`
	TtftSumMs             int64  `json:"ttft_sum_ms" gorm:"default:0"`
	TtftCount             int64  `json:"ttft_count" gorm:"default:0"`
	CacheInputTokens      int64  `json:"cache_input_tokens" gorm:"default:0"`
	CacheHitTokens        int64  `json:"cache_hit_tokens" gorm:"default:0"`
	CachedOnlyInputTokens int64  `json:"cached_only_input_tokens" gorm:"default:0"`
	CachedOnlyHitTokens   int64  `json:"cached_only_hit_tokens" gorm:"default:0"`
}

func (ChannelMonitorBeat) TableName() string {
	return "channel_monitor_beats"
}

// ChannelMonitorStat 是按小时聚合的可用性与缓存率汇总，用于计算多天指标而无需保留全部 beat。
type ChannelMonitorStat struct {
	Id                    int64  `json:"id" gorm:"primaryKey"`
	MonitorId             string `json:"monitor_id" gorm:"size:64;uniqueIndex:idx_cm_stat_monitor_hour,priority:1"`
	HourTs                int64  `json:"hour_ts" gorm:"uniqueIndex:idx_cm_stat_monitor_hour,priority:2;index:idx_cm_stat_hour_ts"`
	Total                 int64  `json:"total" gorm:"default:0"`
	UpCount               int64  `json:"up_count" gorm:"default:0"`
	SlowCount             int64  `json:"slow_count" gorm:"default:0"`
	DownCount             int64  `json:"down_count" gorm:"default:0"`
	TtftSumMs             int64  `json:"ttft_sum_ms" gorm:"default:0"`
	TtftCount             int64  `json:"ttft_count" gorm:"default:0"`
	CacheInputTokens      int64  `json:"cache_input_tokens" gorm:"default:0"`
	CacheHitTokens        int64  `json:"cache_hit_tokens" gorm:"default:0"`
	CachedOnlyInputTokens int64  `json:"cached_only_input_tokens" gorm:"default:0"`
	CachedOnlyHitTokens   int64  `json:"cached_only_hit_tokens" gorm:"default:0"`
}

func (ChannelMonitorStat) TableName() string {
	return "channel_monitor_stats"
}

// ChannelMonitorState 每个监控项一行，保存最近一次 beat/探测时间、重置 tombstone 与回填标记。
// PingMs / PingUpdatedAt 为历史遗留列，保留以兼容 SQLite/MySQL/PostgreSQL 既有表结构。
// ResetAt 与 CacheResetAt 是跨实例 tombstone：其它节点不得把重置时间点之前的热桶数据再写回。
type ChannelMonitorState struct {
	MonitorId     string `json:"monitor_id" gorm:"primaryKey;size:64"`
	PingMs        int    `json:"ping_ms" gorm:"default:0"`
	PingUpdatedAt int64  `json:"ping_updated_at" gorm:"bigint;default:0"`
	LastBeatTs    int64  `json:"last_beat_ts" gorm:"bigint;default:0"`
	LastProbeTs   int64  `json:"last_probe_ts" gorm:"bigint;default:0"`
	ChannelId     int    `json:"channel_id" gorm:"default:0"`
	ResetAt       int64  `json:"reset_at" gorm:"bigint;default:0"`
	CacheResetAt  int64  `json:"cache_reset_at" gorm:"bigint;default:0"`
	BackfilledAt  int64  `json:"backfilled_at" gorm:"bigint;default:0"`
}

func (ChannelMonitorState) TableName() string {
	return "channel_monitor_state"
}

// InsertChannelMonitorBeats 批量写入 beat。多实例可能同时刷同一个采样桶，
// 先写入者获胜，冲突直接忽略。
func InsertChannelMonitorBeats(beats []ChannelMonitorBeat) error {
	if len(beats) == 0 {
		return nil
	}
	return DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "monitor_id"},
			{Name: "bucket_ts"},
		},
		DoNothing: true,
	}).Create(&beats).Error
}

// GetChannelMonitorRecentBeats 取某个监控最近的 limit 条 beat，按时间升序返回。
// 逐监控查询而不是用窗口函数，以兼容 MySQL 5.7。
func GetChannelMonitorRecentBeats(monitorId string, limit int) ([]ChannelMonitorBeat, error) {
	if monitorId == "" || limit <= 0 {
		return nil, nil
	}
	var beats []ChannelMonitorBeat
	err := DB.Model(&ChannelMonitorBeat{}).
		Where("monitor_id = ?", monitorId).
		Order("bucket_ts DESC").
		Limit(limit).
		Find(&beats).Error
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(beats)-1; i < j; i, j = i+1, j-1 {
		beats[i], beats[j] = beats[j], beats[i]
	}
	return beats, nil
}

// GetChannelMonitorBeatsSince 取某个监控在 sinceBucketTs 及之后的全部 beat，按时间升序返回。
func GetChannelMonitorBeatsSince(monitorId string, sinceBucketTs int64) ([]ChannelMonitorBeat, error) {
	if monitorId == "" {
		return nil, nil
	}
	var beats []ChannelMonitorBeat
	err := DB.Model(&ChannelMonitorBeat{}).
		Where("monitor_id = ? AND bucket_ts >= ?", monitorId, sinceBucketTs).
		Order("bucket_ts ASC").
		Find(&beats).Error
	if err != nil {
		return nil, err
	}
	return beats, nil
}

// UpsertChannelMonitorStat 累加小时汇总，冲突时在数据库侧做加法，避免读改写竞争。
func UpsertChannelMonitorStat(stat *ChannelMonitorStat) error {
	return upsertChannelMonitorStatTx(DB, stat)
}

func upsertChannelMonitorStatTx(tx *gorm.DB, stat *ChannelMonitorStat) error {
	if tx == nil || stat == nil || stat.Total == 0 {
		return nil
	}
	return tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "monitor_id"},
			{Name: "hour_ts"},
		},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"total":                    gorm.Expr("channel_monitor_stats.total + ?", stat.Total),
			"up_count":                 gorm.Expr("channel_monitor_stats.up_count + ?", stat.UpCount),
			"slow_count":               gorm.Expr("channel_monitor_stats.slow_count + ?", stat.SlowCount),
			"down_count":               gorm.Expr("channel_monitor_stats.down_count + ?", stat.DownCount),
			"ttft_sum_ms":              gorm.Expr("channel_monitor_stats.ttft_sum_ms + ?", stat.TtftSumMs),
			"ttft_count":               gorm.Expr("channel_monitor_stats.ttft_count + ?", stat.TtftCount),
			"cache_input_tokens":       gorm.Expr("channel_monitor_stats.cache_input_tokens + ?", stat.CacheInputTokens),
			"cache_hit_tokens":         gorm.Expr("channel_monitor_stats.cache_hit_tokens + ?", stat.CacheHitTokens),
			"cached_only_input_tokens": gorm.Expr("channel_monitor_stats.cached_only_input_tokens + ?", stat.CachedOnlyInputTokens),
			"cached_only_hit_tokens":   gorm.Expr("channel_monitor_stats.cached_only_hit_tokens + ?", stat.CachedOnlyHitTokens),
		}),
	}).Create(stat).Error
}

// ChannelMonitorSampleMeta 携带单桶刷盘时的样本级时间戳，
// 用于精准区分重置前后产生的样本（避免 5 分钟大窗口内误丢重置后新流量）。
type ChannelMonitorSampleMeta struct {
	FirstSampleTs      int64
	LastSampleTs       int64
	CacheFirstSampleTs int64
	CacheLastSampleTs  int64
}

// PersistChannelMonitorSample 把一个采样桶写入 beat 表并累加小时汇总。
// 多实例同时刷盘同一 5 分钟桶时，在 state 行锁保护下做同事务累加合并，避免丢失其它节点的流量与缓存统计。
// 重置拦截改按样本级时间戳（FirstSampleTs / CacheFirstSampleTs）与 ResetAt / CacheResetAt 比对：
// 重置前遗留的脏桶被拦截，重置后同 5 分钟窗内的新流量正常保留。
func PersistChannelMonitorSample(beat ChannelMonitorBeat, stat *ChannelMonitorStat, meta ChannelMonitorSampleMeta) error {
	if beat.MonitorId == "" {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := ensureChannelMonitorStateTx(tx, beat.MonitorId); err != nil {
			return err
		}
		var state ChannelMonitorState
		if err := lockForUpdate(tx).Where("monitor_id = ?", beat.MonitorId).First(&state).Error; err != nil {
			return err
		}

		sampleFirstTs := meta.FirstSampleTs
		if sampleFirstTs <= 0 {
			sampleFirstTs = meta.LastSampleTs
		}
		if sampleFirstTs <= 0 {
			sampleFirstTs = beat.BucketTs
		}
		if state.ResetAt > 0 && sampleFirstTs <= state.ResetAt {
			return nil
		}

		cacheFirstTs := meta.CacheFirstSampleTs
		if cacheFirstTs <= 0 {
			cacheFirstTs = meta.CacheLastSampleTs
		}
		if cacheFirstTs <= 0 {
			cacheFirstTs = sampleFirstTs
		}
		if state.CacheResetAt > 0 && cacheFirstTs <= state.CacheResetAt {
			beat.CacheInputTokens = 0
			beat.CacheHitTokens = 0
			beat.CachedOnlyInputTokens = 0
			beat.CachedOnlyHitTokens = 0
			if stat != nil {
				stat.CacheInputTokens = 0
				stat.CacheHitTokens = 0
				stat.CachedOnlyInputTokens = 0
				stat.CachedOnlyHitTokens = 0
			}
		}

		var existingBeats []ChannelMonitorBeat
		if err := tx.Where("monitor_id = ? AND bucket_ts = ?", beat.MonitorId, beat.BucketTs).Limit(1).Find(&existingBeats).Error; err != nil {
			return err
		}
		if len(existingBeats) == 0 {
			if beat.RequestTotal > 0 {
				beat.Status = ResolveChannelMonitorBeatStatus(beat.RequestUp+beat.RequestSlow, beat.RequestTotal)
			}
			if err := tx.Create(&beat).Error; err != nil {
				return err
			}
		} else {
			existingBeat := existingBeats[0]
			mergeChannelMonitorBeat(&existingBeat, beat)
			if err := tx.Model(&ChannelMonitorBeat{}).Where("id = ?", existingBeat.Id).Updates(map[string]interface{}{
				"status":                   existingBeat.Status,
				"ttft_ms":                  existingBeat.TtftMs,
				"channel_id":               existingBeat.ChannelId,
				"source":                   existingBeat.Source,
				"request_total":            existingBeat.RequestTotal,
				"request_up":               existingBeat.RequestUp,
				"request_slow":             existingBeat.RequestSlow,
				"request_down":             existingBeat.RequestDown,
				"ttft_sum_ms":              existingBeat.TtftSumMs,
				"ttft_count":               existingBeat.TtftCount,
				"cache_input_tokens":       existingBeat.CacheInputTokens,
				"cache_hit_tokens":         existingBeat.CacheHitTokens,
				"cached_only_input_tokens": existingBeat.CachedOnlyInputTokens,
				"cached_only_hit_tokens":   existingBeat.CachedOnlyHitTokens,
			}).Error; err != nil {
				return err
			}
		}
		if err := upsertChannelMonitorStatTx(tx, stat); err != nil {
			return err
		}

		effectiveTs := beat.BucketTs
		if meta.LastSampleTs > effectiveTs {
			effectiveTs = meta.LastSampleTs
		}
		updates := map[string]interface{}{}
		if effectiveTs > state.LastBeatTs {
			updates["last_beat_ts"] = effectiveTs
		}
		if beat.Source == ChannelMonitorSourceProbe && effectiveTs > state.LastProbeTs {
			updates["last_probe_ts"] = effectiveTs
		}
		if len(updates) == 0 {
			return nil
		}
		return tx.Model(&ChannelMonitorState{}).Where("monitor_id = ?", beat.MonitorId).Updates(updates).Error
	})
}

func normalizeBeatCounts(beat *ChannelMonitorBeat) {
	if beat.RequestTotal > 0 {
		return
	}
	switch beat.Status {
	case ChannelMonitorStatusUp:
		beat.RequestTotal = 1
		beat.RequestUp = 1
	case ChannelMonitorStatusSlow:
		beat.RequestTotal = 1
		beat.RequestSlow = 1
	case ChannelMonitorStatusDown:
		beat.RequestTotal = 1
		beat.RequestDown = 1
	}
}

func preferBeatRepresentative(candidate ChannelMonitorBeat, current ChannelMonitorBeat) bool {
	// 真实用户流量优先于主动探活样本。
	candidateUser := candidate.Source == ChannelMonitorSourceUser
	currentUser := current.Source == ChannelMonitorSourceUser
	if candidateUser != currentUser {
		return candidateUser
	}
	candidateFailed := candidate.Status == ChannelMonitorStatusDown
	currentFailed := current.Status == ChannelMonitorStatusDown
	if candidateFailed != currentFailed {
		return currentFailed
	}
	if (candidate.TtftMs > 0) != (current.TtftMs > 0) {
		return candidate.TtftMs > 0
	}
	return candidate.TtftMs > 0 && candidate.TtftMs < current.TtftMs
}

func mergeChannelMonitorBeat(dst *ChannelMonitorBeat, src ChannelMonitorBeat) {
	normalizeBeatCounts(dst)
	normalizeBeatCounts(&src)

	if preferBeatRepresentative(src, *dst) {
		dst.TtftMs = src.TtftMs
		dst.ChannelId = src.ChannelId
		dst.Source = src.Source
	} else if dst.Source != ChannelMonitorSourceUser && src.Source == ChannelMonitorSourceUser {
		dst.Source = ChannelMonitorSourceUser
	}

	dst.RequestTotal += src.RequestTotal
	dst.RequestUp += src.RequestUp
	dst.RequestSlow += src.RequestSlow
	dst.RequestDown += src.RequestDown
	dst.TtftSumMs += src.TtftSumMs
	dst.TtftCount += src.TtftCount
	dst.CacheInputTokens += src.CacheInputTokens
	dst.CacheHitTokens += src.CacheHitTokens
	dst.CachedOnlyInputTokens += src.CachedOnlyInputTokens
	dst.CachedOnlyHitTokens += src.CachedOnlyHitTokens

	if dst.RequestTotal == 0 {
		if src.Status != 0 {
			dst.Status = src.Status
		}
	} else {
		dst.Status = ResolveChannelMonitorBeatStatus(dst.RequestUp+dst.RequestSlow, dst.RequestTotal)
	}
}

func ensureChannelMonitorStateTx(tx *gorm.DB, monitorId string) error {
	if tx == nil || monitorId == "" {
		return nil
	}
	state := ChannelMonitorState{MonitorId: monitorId}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "monitor_id"}},
		DoNothing: true,
	}).Create(&state).Error
}

// ChannelMonitorUptime 是某个监控在统计窗口内的可用性与缓存率汇总结果。
type ChannelMonitorUptime struct {
	MonitorId             string `json:"monitor_id"`
	Total                 int64  `json:"total"`
	UpCount               int64  `json:"up_count"`
	SlowCount             int64  `json:"slow_count"`
	DownCount             int64  `json:"down_count"`
	CacheInputTokens      int64  `json:"cache_input_tokens"`
	CacheHitTokens        int64  `json:"cache_hit_tokens"`
	CachedOnlyInputTokens int64  `json:"cached_only_input_tokens"`
	CachedOnlyHitTokens   int64  `json:"cached_only_hit_tokens"`
}

// ChannelMonitorCacheTotals 是某个监控在窗口内的双轨缓存 token 汇总。
type ChannelMonitorCacheTotals struct {
	MonitorId             string `json:"monitor_id"`
	CacheInputTokens      int64  `json:"cache_input_tokens"`
	CacheHitTokens        int64  `json:"cache_hit_tokens"`
	CachedOnlyInputTokens int64  `json:"cached_only_input_tokens"`
	CachedOnlyHitTokens   int64  `json:"cached_only_hit_tokens"`
}

// GetChannelMonitorUptimes 汇总 sinceHourTs 之后的可用性与缓存率数据。
func GetChannelMonitorUptimes(monitorIds []string, sinceHourTs int64) ([]ChannelMonitorUptime, error) {
	if len(monitorIds) == 0 {
		return nil, nil
	}
	var uptimes []ChannelMonitorUptime
	err := DB.Model(&ChannelMonitorStat{}).
		Select(
			"monitor_id, SUM(total) as total, SUM(up_count) as up_count, SUM(slow_count) as slow_count, SUM(down_count) as down_count, " +
				"SUM(cache_input_tokens) as cache_input_tokens, SUM(cache_hit_tokens) as cache_hit_tokens, " +
				"SUM(cached_only_input_tokens) as cached_only_input_tokens, SUM(cached_only_hit_tokens) as cached_only_hit_tokens",
		).
		Where("monitor_id IN ? AND hour_ts >= ?", monitorIds, sinceHourTs).
		Group("monitor_id").
		Find(&uptimes).Error
	return uptimes, err
}

// GetChannelMonitorStatCacheTotals 从小时汇总表按 monitor_id 汇总 sinceHourTs 之后的缓存 token。
func GetChannelMonitorStatCacheTotals(monitorIds []string, sinceHourTs int64) ([]ChannelMonitorCacheTotals, error) {
	if len(monitorIds) == 0 {
		return nil, nil
	}
	var rows []ChannelMonitorCacheTotals
	err := DB.Model(&ChannelMonitorStat{}).
		Select(
			"monitor_id, SUM(cache_input_tokens) as cache_input_tokens, SUM(cache_hit_tokens) as cache_hit_tokens, " +
				"SUM(cached_only_input_tokens) as cached_only_input_tokens, SUM(cached_only_hit_tokens) as cached_only_hit_tokens",
		).
		Where("monitor_id IN ? AND hour_ts >= ?", monitorIds, sinceHourTs).
		Group("monitor_id").
		Find(&rows).Error
	return rows, err
}

// GetChannelMonitorBeatCacheTotals 从 5 分钟 beat 表汇总单个监控在 sinceBucketTs 之后的缓存 token。
func GetChannelMonitorBeatCacheTotals(monitorId string, sinceBucketTs int64) (ChannelMonitorCacheTotals, error) {
	if monitorId == "" {
		return ChannelMonitorCacheTotals{}, nil
	}
	var totals ChannelMonitorCacheTotals
	err := DB.Model(&ChannelMonitorBeat{}).
		Select(
			"COALESCE(SUM(cache_input_tokens), 0) as cache_input_tokens, COALESCE(SUM(cache_hit_tokens), 0) as cache_hit_tokens, " +
				"COALESCE(SUM(cached_only_input_tokens), 0) as cached_only_input_tokens, COALESCE(SUM(cached_only_hit_tokens), 0) as cached_only_hit_tokens",
		).
		Where("monitor_id = ? AND bucket_ts >= ?", monitorId, sinceBucketTs).
		Scan(&totals).Error
	totals.MonitorId = monitorId
	return totals, err
}

// GetChannelMonitorStates 读取指定监控的状态行。
func GetChannelMonitorStates(monitorIds []string) ([]ChannelMonitorState, error) {
	if len(monitorIds) == 0 {
		return nil, nil
	}
	var states []ChannelMonitorState
	err := DB.Model(&ChannelMonitorState{}).Where("monitor_id IN ?", monitorIds).Find(&states).Error
	return states, err
}

// TouchChannelMonitorBeatTs 记录该监控最近一次产生 beat 的时间，供空闲判定使用。
func TouchChannelMonitorBeatTs(monitorId string, beatTs int64, source int) error {
	return touchChannelMonitorBeatTsTx(DB, monitorId, beatTs, source)
}

// TouchChannelMonitorActivity 在未启用 Redis 的多实例场景下，仅在时间戳更新且晚于 ResetAt 时
// 单向推进 last_beat_ts（每桶首次样本轻触一次），避免其它节点在活跃 5 分钟窗口内误发合成探测。
func TouchChannelMonitorActivity(monitorId string, sampleTs int64, source int) error {
	return TouchChannelMonitorActivityWithDB(DB, monitorId, sampleTs, source)
}

func TouchChannelMonitorActivityWithDB(db *gorm.DB, monitorId string, sampleTs int64, source int) error {
	if db == nil || monitorId == "" || sampleTs <= 0 {
		return nil
	}
	if err := ensureChannelMonitorStateTx(db, monitorId); err != nil {
		return err
	}
	updates := map[string]interface{}{
		"last_beat_ts": sampleTs,
	}
	if source == ChannelMonitorSourceProbe {
		updates["last_probe_ts"] = sampleTs
	}
	return db.Model(&ChannelMonitorState{}).
		Where("monitor_id = ? AND last_beat_ts < ? AND reset_at < ?", monitorId, sampleTs, sampleTs).
		Updates(updates).Error
}

func touchChannelMonitorBeatTsTx(tx *gorm.DB, monitorId string, beatTs int64, source int) error {
	if tx == nil || monitorId == "" {
		return nil
	}
	state := ChannelMonitorState{
		MonitorId:  monitorId,
		LastBeatTs: beatTs,
	}
	updates := map[string]interface{}{"last_beat_ts": beatTs}
	if source == ChannelMonitorSourceProbe {
		state.LastProbeTs = beatTs
		updates["last_probe_ts"] = beatTs
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "monitor_id"}},
		DoUpdates: clause.Assignments(updates),
	}).Create(&state).Error
}

// DeleteChannelMonitorStatesExcept 清理已被管理员删除的监控项残留状态。
// 空列表视为解析失败或未提供白名单，禁止全表删除。
func DeleteChannelMonitorStatesExcept(monitorIds []string) error {
	if len(monitorIds) == 0 {
		return nil
	}
	return DB.Where("monitor_id NOT IN ?", monitorIds).Delete(&ChannelMonitorState{}).Error
}

// DeleteAllChannelMonitorStates 仅在监控配置被成功解析为空时清理残留 state。
func DeleteAllChannelMonitorStates() error {
	return DB.Where("1 = 1").Delete(&ChannelMonitorState{}).Error
}

// DeleteChannelMonitorBeatsBefore 按保留期清理原始 beat。
func DeleteChannelMonitorBeatsBefore(cutoffTs int64) error {
	if cutoffTs <= 0 {
		return nil
	}
	return DB.Where("bucket_ts < ?", cutoffTs).Delete(&ChannelMonitorBeat{}).Error
}

// DeleteChannelMonitorStatsBefore 按保留期清理小时汇总。
func DeleteChannelMonitorStatsBefore(cutoffTs int64) error {
	if cutoffTs <= 0 {
		return nil
	}
	return DB.Where("hour_ts < ?", cutoffTs).Delete(&ChannelMonitorStat{}).Error
}

// DeleteChannelMonitorData 清空单个监控项的全部历史采样和小时汇总（含缓存率），
// 并推进 ResetAt / CacheResetAt / BackfilledAt tombstone，防止旧热桶写回或重新回填历史日志。
func DeleteChannelMonitorData(monitorId string) error {
	if monitorId == "" {
		return nil
	}
	now := time.Now().Unix()
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := ensureChannelMonitorStateTx(tx, monitorId); err != nil {
			return err
		}
		var state ChannelMonitorState
		if err := lockForUpdate(tx).Where("monitor_id = ?", monitorId).First(&state).Error; err != nil {
			return err
		}
		if err := tx.Where("monitor_id = ?", monitorId).Delete(&ChannelMonitorBeat{}).Error; err != nil {
			return err
		}
		if err := tx.Where("monitor_id = ?", monitorId).Delete(&ChannelMonitorStat{}).Error; err != nil {
			return err
		}
		return tx.Model(&ChannelMonitorState{}).Where("monitor_id = ?", monitorId).Updates(map[string]interface{}{
			"reset_at":        now,
			"cache_reset_at":  now,
			"backfilled_at":   now,
			"ping_ms":         0,
			"ping_updated_at": 0,
			"last_beat_ts":    0,
			"last_probe_ts":   0,
			"channel_id":      0,
		}).Error
	})
}

// ResetChannelMonitorCacheData 仅清空单个监控项的缓存率历史，保留可用性、首字和趋势格数据。
func ResetChannelMonitorCacheData(monitorId string) error {
	if monitorId == "" {
		return nil
	}
	now := time.Now().Unix()
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := ensureChannelMonitorStateTx(tx, monitorId); err != nil {
			return err
		}
		var state ChannelMonitorState
		if err := lockForUpdate(tx).Where("monitor_id = ?", monitorId).First(&state).Error; err != nil {
			return err
		}
		zeroCache := map[string]interface{}{
			"cache_input_tokens":       0,
			"cache_hit_tokens":         0,
			"cached_only_input_tokens": 0,
			"cached_only_hit_tokens":   0,
		}
		if err := tx.Model(&ChannelMonitorBeat{}).Where("monitor_id = ?", monitorId).Updates(zeroCache).Error; err != nil {
			return err
		}
		if err := tx.Model(&ChannelMonitorStat{}).Where("monitor_id = ?", monitorId).Updates(zeroCache).Error; err != nil {
			return err
		}
		backfilledAt := state.BackfilledAt
		if backfilledAt == 0 {
			backfilledAt = now
		}
		return tx.Model(&ChannelMonitorState{}).Where("monitor_id = ?", monitorId).Updates(map[string]interface{}{
			"cache_reset_at": now,
			"backfilled_at":  backfilledAt,
		}).Error
	})
}

// ApplyChannelMonitorBackfill 原子写入单个全新监控项的首次 24 小时历史回填数据。
// 若该监控已回填过、被管理员手动重置过、或升级前已存在历史数据，则保护既有数据直接标记已初始化并返回 applied=false。
// 对全新监控项，按小时汇总采用累加 upsert 而非清表删除，避免扫描跨过 5 分钟整点时丢失新刷盘桶的统计。
func ApplyChannelMonitorBackfill(monitorId string, beats []ChannelMonitorBeat, stats []ChannelMonitorStat, lastSampleTs int64, startBucketTs int64, now int64) (bool, error) {
	if monitorId == "" {
		return false, nil
	}
	applied := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := ensureChannelMonitorStateTx(tx, monitorId); err != nil {
			return err
		}
		var state ChannelMonitorState
		if err := lockForUpdate(tx).Where("monitor_id = ?", monitorId).First(&state).Error; err != nil {
			return err
		}
		if state.BackfilledAt > 0 || state.ResetAt > 0 || state.CacheResetAt > 0 {
			return nil
		}

		hasLegacy, err := hasLegacyMonitorHistoryTx(tx, monitorId, state, startBucketTs)
		if err != nil {
			return err
		}
		if hasLegacy {
			return tx.Model(&ChannelMonitorState{}).
				Where("monitor_id = ?", monitorId).
				Update("backfilled_at", now).Error
		}

		if len(beats) > 0 {
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "monitor_id"}, {Name: "bucket_ts"}},
				DoNothing: true,
			}).CreateInBatches(&beats, 200).Error; err != nil {
				return err
			}
		}
		for index := range stats {
			stat := stats[index]
			if err := upsertChannelMonitorStatTx(tx, &stat); err != nil {
				return err
			}
		}

		updates := map[string]interface{}{
			"backfilled_at": now,
		}
		if lastSampleTs > state.LastBeatTs {
			updates["last_beat_ts"] = lastSampleTs
		}
		if err := tx.Model(&ChannelMonitorState{}).Where("monitor_id = ?", monitorId).Updates(updates).Error; err != nil {
			return err
		}
		applied = true
		return nil
	})
	return applied, err
}

// HasLegacyChannelMonitorHistory 检查指定监控项在 startBucketTs 之前是否已有历史记录（用于升级保护）。
func HasLegacyChannelMonitorHistory(monitorId string, startBucketTs int64) (bool, error) {
	if DB == nil || monitorId == "" {
		return false, nil
	}
	var states []ChannelMonitorState
	if err := DB.Where("monitor_id = ?", monitorId).Limit(1).Find(&states).Error; err != nil {
		return false, err
	}
	var state ChannelMonitorState
	if len(states) > 0 {
		state = states[0]
	}
	return hasLegacyMonitorHistoryTx(DB, monitorId, state, startBucketTs)
}

func hasLegacyMonitorHistoryTx(tx *gorm.DB, monitorId string, state ChannelMonitorState, startBucketTs int64) (bool, error) {
	if state.PingUpdatedAt > 0 {
		return true, nil
	}
	if startBucketTs > 0 {
		if (state.LastBeatTs > 0 && state.LastBeatTs < startBucketTs) ||
			(state.LastProbeTs > 0 && state.LastProbeTs < startBucketTs) {
			return true, nil
		}
		var legacyBeats int64
		if err := tx.Model(&ChannelMonitorBeat{}).
			Where("monitor_id = ? AND bucket_ts < ?", monitorId, startBucketTs).
			Count(&legacyBeats).Error; err != nil {
			return false, err
		}
		if legacyBeats > 0 {
			return true, nil
		}
		// 兼容升级瞬间当前 5 分钟格内残留的旧版 20 秒 beat（bucket_ts 非 300 的整数倍）。
		var currentBeats []int64
		if err := tx.Model(&ChannelMonitorBeat{}).
			Where("monitor_id = ? AND bucket_ts >= ?", monitorId, startBucketTs).
			Pluck("bucket_ts", &currentBeats).Error; err != nil {
			return false, err
		}
		for _, ts := range currentBeats {
			if ts%300 != 0 {
				return true, nil
			}
		}
		startHourTs := startBucketTs - (startBucketTs % 3600)
		var legacyStats int64
		if err := tx.Model(&ChannelMonitorStat{}).
			Where("monitor_id = ? AND hour_ts < ?", monitorId, startHourTs).
			Count(&legacyStats).Error; err != nil {
			return false, err
		}
		if legacyStats > 0 {
			return true, nil
		}
		return false, nil
	}

	var anyBeats int64
	if err := tx.Model(&ChannelMonitorBeat{}).Where("monitor_id = ?", monitorId).Count(&anyBeats).Error; err != nil {
		return false, err
	}
	if anyBeats > 0 {
		return true, nil
	}
	var anyStats int64
	if err := tx.Model(&ChannelMonitorStat{}).Where("monitor_id = ?", monitorId).Count(&anyStats).Error; err != nil {
		return false, err
	}
	return anyStats > 0, nil
}

// ChannelMonitorBackfillLog 是回填扫描所需的最小日志行投影。
type ChannelMonitorBackfillLog struct {
	CreatedAt    int64  `gorm:"column:created_at"`
	Type         int    `gorm:"column:type"`
	ChannelId    int    `gorm:"column:channel_id"`
	TokenId      int    `gorm:"column:token_id"`
	TokenName    string `gorm:"column:token_name"`
	PromptTokens int    `gorm:"column:prompt_tokens"`
	Content      string `gorm:"column:content"`
	Other        string `gorm:"column:other"`
}

func resolvedLogGroupCol() string {
	if logGroupCol != "" {
		return logGroupCol
	}
	if common.UsingLogDatabase(common.DatabaseTypePostgreSQL) {
		return `"group"`
	}
	return "`group`"
}

func logStreamTrueValue() any {
	if common.UsingLogDatabase(common.DatabaseTypePostgreSQL) {
		return true
	}
	return 1
}

// ScanGroupStreamLogsForMonitorBackfill 按 1 小时分片流式扫描指定分组的流式消费与错误日志，
// 兼容 SQLite、MySQL、PostgreSQL 与 ClickHouse，避免大表一次性加载导致内存飙升。
func ScanGroupStreamLogsForMonitorBackfill(
	ctx context.Context,
	group string,
	sinceTs int64,
	untilTs int64,
	fn func(ChannelMonitorBackfillLog) error,
) error {
	if LOG_DB == nil || group == "" || sinceTs > untilTs || fn == nil {
		return nil
	}
	groupCol := resolvedLogGroupCol()
	streamTrue := logStreamTrueValue()
	const sliceSeconds int64 = 3600

	for sliceStart := sinceTs; sliceStart <= untilTs; sliceStart += sliceSeconds {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		sliceEnd := sliceStart + sliceSeconds - 1
		if sliceEnd > untilTs {
			sliceEnd = untilTs
		}

		rows, err := LOG_DB.WithContext(ctx).
			Table("logs").
			Select("created_at, type, channel_id, token_id, token_name, prompt_tokens, content, other").
			Where(groupCol+" = ? AND is_stream = ? AND type IN ? AND created_at >= ? AND created_at <= ?",
				group, streamTrue, []int{LogTypeConsume, LogTypeError}, sliceStart, sliceEnd).
			Order("created_at ASC").
			Rows()
		if err != nil {
			return err
		}

		var scanErr error
		for rows.Next() {
			var entry ChannelMonitorBackfillLog
			if err := LOG_DB.ScanRows(rows, &entry); err != nil {
				scanErr = err
				break
			}
			if err := fn(entry); err != nil {
				scanErr = err
				break
			}
		}
		if closeErr := rows.Close(); scanErr == nil && closeErr != nil {
			scanErr = closeErr
		}
		if rowsErr := rows.Err(); scanErr == nil && rowsErr != nil {
			scanErr = rowsErr
		}
		if scanErr != nil {
			return scanErr
		}
	}
	return nil
}
