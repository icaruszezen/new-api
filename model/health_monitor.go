package model

import (
	"context"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	HealthMonitorGranularity5m = 300
	HealthMonitorGranularity1h = 3600

	HealthMonitorStateKeyDefault = "default"

	HealthMonitorErrorKindAll   = "all"
	HealthMonitorErrorKindFinal = "final"
	HealthMonitorErrorKindRetry = "retry"
)

// HealthMonitorBucket stores aggregated health metrics per (granularity, bucket_ts, group_name, channel_id, model_name).
// 5-minute buckets are retained for 24 hours; 1-hour buckets are retained for 7 days.
type HealthMonitorBucket struct {
	Id          int64  `json:"id" gorm:"primaryKey"`
	Granularity int    `json:"granularity" gorm:"uniqueIndex:idx_hm_bucket_key,priority:1"`
	BucketTs    int64  `json:"bucket_ts" gorm:"bigint;uniqueIndex:idx_hm_bucket_key,priority:2"`
	GroupName   string `json:"group_name" gorm:"size:64;uniqueIndex:idx_hm_bucket_key,priority:3"`
	ChannelId   int    `json:"channel_id" gorm:"uniqueIndex:idx_hm_bucket_key,priority:4"`
	ModelName   string `json:"model_name" gorm:"size:128;uniqueIndex:idx_hm_bucket_key,priority:5"`

	SuccessCount           int64 `json:"success_count" gorm:"default:0"`
	FinalErrorCount        int64 `json:"final_error_count" gorm:"default:0"`
	FinalIgnoredErrorCount int64 `json:"final_ignored_error_count" gorm:"default:0"`
	RetryFailCount         int64 `json:"retry_fail_count" gorm:"default:0"`
	RetryIgnoredFailCount  int64 `json:"retry_ignored_fail_count" gorm:"default:0"`

	RetriedSuccessCount      int64 `json:"retried_success_count" gorm:"default:0"`
	RetriedFinalErrorCount   int64 `json:"retried_final_error_count" gorm:"default:0"`
	RetriedIgnoredErrorCount int64 `json:"retried_ignored_error_count" gorm:"default:0"`
	SameChannelRetryCount    int64 `json:"same_channel_retry_count" gorm:"default:0"`
	CrossChannelRetryCount   int64 `json:"cross_channel_retry_count" gorm:"default:0"`

	CacheInputTokens      int64 `json:"cache_input_tokens" gorm:"default:0"`
	CacheReadTokens       int64 `json:"cache_read_tokens" gorm:"default:0"`
	CacheWriteTokens      int64 `json:"cache_write_tokens" gorm:"default:0"`
	CachedOnlyInputTokens int64 `json:"cached_only_input_tokens" gorm:"default:0"`
	CachedOnlyReadTokens  int64 `json:"cached_only_read_tokens" gorm:"default:0"`
	CachedOnlyWriteTokens int64 `json:"cached_only_write_tokens" gorm:"default:0"`
	CacheSampleCount      int64 `json:"cache_sample_count" gorm:"default:0"`
	CachedRequestCount    int64 `json:"cached_request_count" gorm:"default:0"`

	UseTimeSumMs int64 `json:"use_time_sum_ms" gorm:"default:0"`
	UseTimeCount int64 `json:"use_time_count" gorm:"default:0"`
	TtftSumMs    int64 `json:"ttft_sum_ms" gorm:"default:0"`
	TtftCount    int64 `json:"ttft_count" gorm:"default:0"`
}

func (HealthMonitorBucket) TableName() string {
	return "health_monitor_buckets"
}

// HealthMonitorError stores normalized error fingerprints per time bucket, group, channel, and model.
// FingerprintHash uniquely encodes status_code, error_type, error_code, normalized_message,
// is_retry_error, is_ignored, and is_retry_exhausted.
type HealthMonitorError struct {
	Id                int64  `json:"id" gorm:"primaryKey"`
	Granularity       int    `json:"granularity" gorm:"uniqueIndex:idx_hm_err_key,priority:1"`
	BucketTs          int64  `json:"bucket_ts" gorm:"bigint;uniqueIndex:idx_hm_err_key,priority:2"`
	GroupName         string `json:"group_name" gorm:"size:64;uniqueIndex:idx_hm_err_key,priority:3"`
	ChannelId         int    `json:"channel_id" gorm:"uniqueIndex:idx_hm_err_key,priority:4"`
	ModelName         string `json:"model_name" gorm:"size:128;uniqueIndex:idx_hm_err_key,priority:5"`
	FingerprintHash   string `json:"fingerprint_hash" gorm:"size:40;uniqueIndex:idx_hm_err_key,priority:6"`
	StatusCode        int    `json:"status_code" gorm:"default:0"`
	ErrorType         string `json:"error_type" gorm:"size:64;default:''"`
	ErrorCode         string `json:"error_code" gorm:"size:64;default:''"`
	NormalizedMessage string `json:"normalized_message" gorm:"size:512;default:''"`
	SampleMessage     string `json:"sample_message" gorm:"type:text"`
	SampleRequestId   string `json:"sample_request_id" gorm:"size:64;default:''"`
	IsRetryError      bool   `json:"is_retry_error"`
	IsIgnored         bool   `json:"is_ignored"`
	IsRetryExhausted  bool   `json:"is_retry_exhausted"`
	Count             int64  `json:"count" gorm:"default:0"`
	LastSeenAt        int64  `json:"last_seen_at" gorm:"bigint;default:0"`
}

func (HealthMonitorError) TableName() string {
	return "health_monitor_errors"
}

// HealthMonitorState persists the incremental collector watermark and sync status.
type HealthMonitorState struct {
	StateKey            string `json:"state_key" gorm:"primaryKey;size:32"`
	LastLogCreatedAt    int64  `json:"last_log_created_at" gorm:"bigint;default:0"`
	LastLogId           int64  `json:"last_log_id" gorm:"bigint;default:0"`
	BackfillCompletedAt int64  `json:"backfill_completed_at" gorm:"bigint;default:0"`
	LastSyncAt          int64  `json:"last_sync_at" gorm:"bigint;default:0"`
	LastSyncError       string `json:"last_sync_error" gorm:"type:text"`
	LastProcessedRows   int64  `json:"last_processed_rows" gorm:"default:0"`
}

func (HealthMonitorState) TableName() string {
	return "health_monitor_state"
}

// HealthMonitorBucketAgg holds SQL-aggregated sums from health_monitor_buckets for any GROUP BY dimension.
type HealthMonitorBucketAgg struct {
	GroupName string `gorm:"column:group_name"`
	BucketTs  int64  `gorm:"column:bucket_ts"`
	ChannelId int    `gorm:"column:channel_id"`
	ModelName string `gorm:"column:model_name"`

	SuccessCount           int64 `gorm:"column:success_count"`
	FinalErrorCount        int64 `gorm:"column:final_error_count"`
	FinalIgnoredErrorCount int64 `gorm:"column:final_ignored_error_count"`
	RetryFailCount         int64 `gorm:"column:retry_fail_count"`
	RetryIgnoredFailCount  int64 `gorm:"column:retry_ignored_fail_count"`

	RetriedSuccessCount      int64 `gorm:"column:retried_success_count"`
	RetriedFinalErrorCount   int64 `gorm:"column:retried_final_error_count"`
	RetriedIgnoredErrorCount int64 `gorm:"column:retried_ignored_error_count"`
	SameChannelRetryCount    int64 `gorm:"column:same_channel_retry_count"`
	CrossChannelRetryCount   int64 `gorm:"column:cross_channel_retry_count"`

	CacheInputTokens      int64 `gorm:"column:cache_input_tokens"`
	CacheReadTokens       int64 `gorm:"column:cache_read_tokens"`
	CacheWriteTokens      int64 `gorm:"column:cache_write_tokens"`
	CachedOnlyInputTokens int64 `gorm:"column:cached_only_input_tokens"`
	CachedOnlyReadTokens  int64 `gorm:"column:cached_only_read_tokens"`
	CachedOnlyWriteTokens int64 `gorm:"column:cached_only_write_tokens"`
	CacheSampleCount      int64 `gorm:"column:cache_sample_count"`
	CachedRequestCount    int64 `gorm:"column:cached_request_count"`

	UseTimeSumMs int64 `gorm:"column:use_time_sum_ms"`
	UseTimeCount int64 `gorm:"column:use_time_count"`
	TtftSumMs    int64 `gorm:"column:ttft_sum_ms"`
	TtftCount    int64 `gorm:"column:ttft_count"`
}

// HealthMonitorErrorAgg holds SQL-aggregated error pattern rows with latest sample fields populated.
type HealthMonitorErrorAgg struct {
	GroupName         string `gorm:"column:group_name"`
	ChannelId         int    `gorm:"column:channel_id"`
	ModelName         string `gorm:"column:model_name"`
	FingerprintHash   string `gorm:"column:fingerprint_hash"`
	StatusCode        int    `gorm:"column:status_code"`
	ErrorType         string `gorm:"column:error_type"`
	ErrorCode         string `gorm:"column:error_code"`
	NormalizedMessage string `gorm:"column:normalized_message"`
	IsRetryError      bool   `gorm:"column:is_retry_error"`
	IsIgnored         bool   `gorm:"column:is_ignored"`
	IsRetryExhausted  bool   `gorm:"column:is_retry_exhausted"`
	TotalCount        int64  `gorm:"column:total_count"`
	MaxLastSeenAt     int64  `gorm:"column:max_last_seen_at"`
	SampleMessage     string `gorm:"-"`
	SampleRequestId   string `gorm:"-"`
}

// HealthMonitorLogRow is the minimal projection of logs needed by the incremental collector.
type HealthMonitorLogRow struct {
	Id           int64  `gorm:"column:id"`
	CreatedAt    int64  `gorm:"column:created_at"`
	Type         int    `gorm:"column:type"`
	ChannelId    int    `gorm:"column:channel_id"`
	Group        string `gorm:"column:group"`
	ModelName    string `gorm:"column:model_name"`
	TokenId      int    `gorm:"column:token_id"`
	TokenName    string `gorm:"column:token_name"`
	PromptTokens int    `gorm:"column:prompt_tokens"`
	UseTime      int    `gorm:"column:use_time"`
	IsStream     bool   `gorm:"column:is_stream"`
	RequestId    string `gorm:"column:request_id"`
	Content      string `gorm:"column:content"`
	Other        string `gorm:"column:other"`
}

// HealthMonitorRecentErrorRow is the projection of logs returned for on-demand raw error inspection.
type HealthMonitorRecentErrorRow struct {
	Id                int64  `gorm:"column:id"`
	CreatedAt         int64  `gorm:"column:created_at"`
	Type              int    `gorm:"column:type"`
	ChannelId         int    `gorm:"column:channel_id"`
	Group             string `gorm:"column:group"`
	ModelName         string `gorm:"column:model_name"`
	Username          string `gorm:"column:username"`
	TokenName         string `gorm:"column:token_name"`
	UseTime           int    `gorm:"column:use_time"`
	IsStream          bool   `gorm:"column:is_stream"`
	RequestId         string `gorm:"column:request_id"`
	UpstreamRequestId string `gorm:"column:upstream_request_id"`
	Content           string `gorm:"column:content"`
	Other             string `gorm:"column:other"`
}

const healthMonitorBucketSumSelect = "" +
	"COALESCE(SUM(success_count), 0) AS success_count, " +
	"COALESCE(SUM(final_error_count), 0) AS final_error_count, " +
	"COALESCE(SUM(final_ignored_error_count), 0) AS final_ignored_error_count, " +
	"COALESCE(SUM(retry_fail_count), 0) AS retry_fail_count, " +
	"COALESCE(SUM(retry_ignored_fail_count), 0) AS retry_ignored_fail_count, " +
	"COALESCE(SUM(retried_success_count), 0) AS retried_success_count, " +
	"COALESCE(SUM(retried_final_error_count), 0) AS retried_final_error_count, " +
	"COALESCE(SUM(retried_ignored_error_count), 0) AS retried_ignored_error_count, " +
	"COALESCE(SUM(same_channel_retry_count), 0) AS same_channel_retry_count, " +
	"COALESCE(SUM(cross_channel_retry_count), 0) AS cross_channel_retry_count, " +
	"COALESCE(SUM(cache_input_tokens), 0) AS cache_input_tokens, " +
	"COALESCE(SUM(cache_read_tokens), 0) AS cache_read_tokens, " +
	"COALESCE(SUM(cache_write_tokens), 0) AS cache_write_tokens, " +
	"COALESCE(SUM(cached_only_input_tokens), 0) AS cached_only_input_tokens, " +
	"COALESCE(SUM(cached_only_read_tokens), 0) AS cached_only_read_tokens, " +
	"COALESCE(SUM(cached_only_write_tokens), 0) AS cached_only_write_tokens, " +
	"COALESCE(SUM(cache_sample_count), 0) AS cache_sample_count, " +
	"COALESCE(SUM(cached_request_count), 0) AS cached_request_count, " +
	"COALESCE(SUM(use_time_sum_ms), 0) AS use_time_sum_ms, " +
	"COALESCE(SUM(use_time_count), 0) AS use_time_count, " +
	"COALESCE(SUM(ttft_sum_ms), 0) AS ttft_sum_ms, " +
	"COALESCE(SUM(ttft_count), 0) AS ttft_count"

func healthMonitorLogGroupCol() string {
	if logGroupCol != "" {
		return logGroupCol
	}
	if common.UsingLogDatabase(common.DatabaseTypePostgreSQL) {
		return `"group"`
	}
	return "`group`"
}

func healthMonitorMainGroupCol() string {
	if commonGroupCol != "" {
		return commonGroupCol
	}
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		return `"group"`
	}
	return "`group`"
}

func applyHealthMonitorModelFilter(query *gorm.DB, modelName string) *gorm.DB {
	if modelName == "" {
		return query
	}
	if modelName == "unknown" {
		return query.Where("(model_name = '' OR model_name = ?)", modelName)
	}
	return query.Where("model_name = ?", modelName)
}

// HealthMonitorChannelMeta is the minimal non-sensitive channel projection needed by the health monitor.
// Selecting only these columns avoids reading secrets (key) or large JSON blobs (channel_info, models).
type HealthMonitorChannelMeta struct {
	Id       int    `gorm:"column:id"`
	Name     string `gorm:"column:name"`
	Type     int    `gorm:"column:type"`
	Status   int    `gorm:"column:status"`
	Priority *int64 `gorm:"column:priority"`
	Weight   *uint  `gorm:"column:weight"`
	Group    string `gorm:"column:group"`
}

func (c *HealthMonitorChannelMeta) GetGroups() []string {
	if c == nil || c.Group == "" {
		return nil
	}
	ch := Channel{Group: c.Group}
	return ch.GetGroups()
}

// ListHealthMonitorChannels loads minimal channel metadata for the health monitor catalog.
func ListHealthMonitorChannels() ([]HealthMonitorChannelMeta, error) {
	if DB == nil {
		return nil, nil
	}
	groupCol := healthMonitorMainGroupCol()
	var rows []HealthMonitorChannelMeta
	err := DB.Table("channels").
		Select("id, name, type, status, priority, weight, " + groupCol + " AS " + groupCol).
		Order("id ASC").
		Find(&rows).Error
	return rows, err
}

// HasActiveHealthMonitorTask reports whether any instance currently has a pending or running
// health_monitor_collect system task without emitting record-not-found log noise.
func HasActiveHealthMonitorTask() (bool, error) {
	if DB == nil {
		return false, nil
	}
	var count int64
	err := DB.Model(&SystemTask{}).
		Where("type = ? AND status IN ?", SystemTaskTypeHealthMonitorCollect, activeSystemTaskStatuses()).
		Limit(1).
		Count(&count).Error
	return count > 0, err
}

// GetHealthMonitorState loads the collector checkpoint row, returning an empty zero-value state when absent.
func GetHealthMonitorState() (HealthMonitorState, error) {
	if DB == nil {
		return HealthMonitorState{StateKey: HealthMonitorStateKeyDefault}, nil
	}
	var rows []HealthMonitorState
	if err := DB.Where("state_key = ?", HealthMonitorStateKeyDefault).Limit(1).Find(&rows).Error; err != nil {
		return HealthMonitorState{}, err
	}
	if len(rows) == 0 {
		return HealthMonitorState{StateKey: HealthMonitorStateKeyDefault}, nil
	}
	return rows[0], nil
}

// SaveHealthMonitorSyncError updates only sync metadata without advancing log cursors.
func SaveHealthMonitorSyncError(syncAt int64, syncErr string) error {
	if DB == nil {
		return nil
	}
	state := HealthMonitorState{
		StateKey:      HealthMonitorStateKeyDefault,
		LastSyncAt:    syncAt,
		LastSyncError: syncErr,
	}
	return DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "state_key"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"last_sync_at":    syncAt,
			"last_sync_error": syncErr,
		}),
	}).Create(&state).Error
}

// ApplyHealthMonitorBatch atomically upserts metric buckets, error fingerprints, and the collector watermark.
func ApplyHealthMonitorBatch(buckets []HealthMonitorBucket, errRows []HealthMonitorError, state HealthMonitorState) error {
	if DB == nil {
		return nil
	}
	if state.StateKey == "" {
		state.StateKey = HealthMonitorStateKeyDefault
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		for index := range buckets {
			if err := upsertHealthMonitorBucketTx(tx, &buckets[index]); err != nil {
				return err
			}
		}
		for index := range errRows {
			if err := upsertHealthMonitorErrorTx(tx, &errRows[index]); err != nil {
				return err
			}
		}
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "state_key"}},
			DoUpdates: clause.Assignments(map[string]interface{}{
				"last_log_created_at":   state.LastLogCreatedAt,
				"last_log_id":           state.LastLogId,
				"backfill_completed_at": state.BackfillCompletedAt,
				"last_sync_at":          state.LastSyncAt,
				"last_sync_error":       state.LastSyncError,
				"last_processed_rows":   state.LastProcessedRows,
			}),
		}).Create(&state).Error
	})
}

func upsertHealthMonitorBucketTx(tx *gorm.DB, bucket *HealthMonitorBucket) error {
	if tx == nil || bucket == nil {
		return nil
	}
	return tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "granularity"},
			{Name: "bucket_ts"},
			{Name: "group_name"},
			{Name: "channel_id"},
			{Name: "model_name"},
		},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"success_count":               gorm.Expr("health_monitor_buckets.success_count + ?", bucket.SuccessCount),
			"final_error_count":           gorm.Expr("health_monitor_buckets.final_error_count + ?", bucket.FinalErrorCount),
			"final_ignored_error_count":   gorm.Expr("health_monitor_buckets.final_ignored_error_count + ?", bucket.FinalIgnoredErrorCount),
			"retry_fail_count":            gorm.Expr("health_monitor_buckets.retry_fail_count + ?", bucket.RetryFailCount),
			"retry_ignored_fail_count":    gorm.Expr("health_monitor_buckets.retry_ignored_fail_count + ?", bucket.RetryIgnoredFailCount),
			"retried_success_count":       gorm.Expr("health_monitor_buckets.retried_success_count + ?", bucket.RetriedSuccessCount),
			"retried_final_error_count":   gorm.Expr("health_monitor_buckets.retried_final_error_count + ?", bucket.RetriedFinalErrorCount),
			"retried_ignored_error_count": gorm.Expr("health_monitor_buckets.retried_ignored_error_count + ?", bucket.RetriedIgnoredErrorCount),
			"same_channel_retry_count":    gorm.Expr("health_monitor_buckets.same_channel_retry_count + ?", bucket.SameChannelRetryCount),
			"cross_channel_retry_count":   gorm.Expr("health_monitor_buckets.cross_channel_retry_count + ?", bucket.CrossChannelRetryCount),
			"cache_input_tokens":          gorm.Expr("health_monitor_buckets.cache_input_tokens + ?", bucket.CacheInputTokens),
			"cache_read_tokens":           gorm.Expr("health_monitor_buckets.cache_read_tokens + ?", bucket.CacheReadTokens),
			"cache_write_tokens":          gorm.Expr("health_monitor_buckets.cache_write_tokens + ?", bucket.CacheWriteTokens),
			"cached_only_input_tokens":    gorm.Expr("health_monitor_buckets.cached_only_input_tokens + ?", bucket.CachedOnlyInputTokens),
			"cached_only_read_tokens":     gorm.Expr("health_monitor_buckets.cached_only_read_tokens + ?", bucket.CachedOnlyReadTokens),
			"cached_only_write_tokens":    gorm.Expr("health_monitor_buckets.cached_only_write_tokens + ?", bucket.CachedOnlyWriteTokens),
			"cache_sample_count":          gorm.Expr("health_monitor_buckets.cache_sample_count + ?", bucket.CacheSampleCount),
			"cached_request_count":        gorm.Expr("health_monitor_buckets.cached_request_count + ?", bucket.CachedRequestCount),
			"use_time_sum_ms":             gorm.Expr("health_monitor_buckets.use_time_sum_ms + ?", bucket.UseTimeSumMs),
			"use_time_count":              gorm.Expr("health_monitor_buckets.use_time_count + ?", bucket.UseTimeCount),
			"ttft_sum_ms":                 gorm.Expr("health_monitor_buckets.ttft_sum_ms + ?", bucket.TtftSumMs),
			"ttft_count":                  gorm.Expr("health_monitor_buckets.ttft_count + ?", bucket.TtftCount),
		}),
	}).Create(bucket).Error
}

func upsertHealthMonitorErrorTx(tx *gorm.DB, row *HealthMonitorError) error {
	if tx == nil || row == nil || row.Count <= 0 {
		return nil
	}
	return tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "granularity"},
			{Name: "bucket_ts"},
			{Name: "group_name"},
			{Name: "channel_id"},
			{Name: "model_name"},
			{Name: "fingerprint_hash"},
		},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"count":             gorm.Expr("health_monitor_errors.count + ?", row.Count),
			"sample_message":    gorm.Expr("CASE WHEN ? >= health_monitor_errors.last_seen_at THEN ? ELSE health_monitor_errors.sample_message END", row.LastSeenAt, row.SampleMessage),
			"sample_request_id": gorm.Expr("CASE WHEN ? >= health_monitor_errors.last_seen_at THEN ? ELSE health_monitor_errors.sample_request_id END", row.LastSeenAt, row.SampleRequestId),
			"last_seen_at":      gorm.Expr("CASE WHEN ? > health_monitor_errors.last_seen_at THEN ? ELSE health_monitor_errors.last_seen_at END", row.LastSeenAt, row.LastSeenAt),
		}),
	}).Create(row).Error
}

// DeleteHealthMonitorDataBefore prunes expired buckets and error fingerprints for a granularity.
func DeleteHealthMonitorDataBefore(granularity int, cutoffTs int64) error {
	if DB == nil || cutoffTs <= 0 {
		return nil
	}
	if err := DB.Where("granularity = ? AND bucket_ts < ?", granularity, cutoffTs).Delete(&HealthMonitorBucket{}).Error; err != nil {
		return err
	}
	return DB.Where("granularity = ? AND bucket_ts < ?", granularity, cutoffTs).Delete(&HealthMonitorError{}).Error
}

// GetMaxLogIdUpTo returns the maximum log ID up to upperCreatedAt for relational log databases.
func GetMaxLogIdUpTo(ctx context.Context, upperCreatedAt int64) (int64, error) {
	if LOG_DB == nil || common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		return 0, nil
	}
	var maxId int64
	err := LOG_DB.WithContext(ctx).
		Table("logs").
		Select("COALESCE(MAX(id), 0)").
		Where("created_at <= ?", upperCreatedAt).
		Scan(&maxId).Error
	return maxId, err
}

// GetMinLogIdSince finds the earliest log ID at or after sinceCreatedAt via an O(1) index seek
// on idx_created_at_id to locate the first active timestamp, followed by a bounded 60-second MIN(id)
// window to tolerate out-of-order created_at commits near the backfill boundary.
func GetMinLogIdSince(ctx context.Context, sinceCreatedAt int64, upperCreatedAt int64) (int64, error) {
	if LOG_DB == nil || common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		return 0, nil
	}
	var first []struct {
		Id        int64 `gorm:"column:id"`
		CreatedAt int64 `gorm:"column:created_at"`
	}
	err := LOG_DB.WithContext(ctx).
		Table("logs").
		Select("id, created_at").
		Where("created_at >= ? AND created_at <= ?", sinceCreatedAt, upperCreatedAt).
		Order("created_at ASC, id ASC").
		Limit(1).
		Find(&first).Error
	if err != nil || len(first) == 0 {
		return 0, err
	}
	windowEnd := min(first[0].CreatedAt+60, upperCreatedAt)
	var minId int64
	err = LOG_DB.WithContext(ctx).
		Table("logs").
		Select("COALESCE(MIN(id), 0)").
		Where("created_at >= ? AND created_at <= ?", first[0].CreatedAt, windowEnd).
		Scan(&minId).Error
	if err != nil {
		return 0, err
	}
	if minId == 0 || first[0].Id < minId {
		return first[0].Id, nil
	}
	return minId, nil
}

// FetchHealthMonitorLogsRelational reads a bounded batch of Consume/Error/Retry logs within (afterId, maxId].
// Scanning a lag-bounded PK range (without a created_at filter hole) avoids skipping rows whose created_at
// or MVCC commit order differs slightly from their auto-increment ID.
func FetchHealthMonitorLogsRelational(
	ctx context.Context,
	afterId int64,
	maxId int64,
	limit int,
) ([]HealthMonitorLogRow, error) {
	if LOG_DB == nil || limit <= 0 || afterId >= maxId {
		return nil, nil
	}
	groupCol := healthMonitorLogGroupCol()
	var rows []HealthMonitorLogRow
	err := LOG_DB.WithContext(ctx).
		Table("logs").
		Select("id, created_at, type, channel_id, "+groupCol+" AS "+groupCol+", model_name, token_id, token_name, prompt_tokens, use_time, is_stream, request_id, content, other").
		Where("id > ? AND id <= ? AND type IN ?", afterId, maxId, []int{LogTypeConsume, LogTypeError, LogTypeRetry}).
		Order("id ASC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// ScanHealthMonitorLogsClickHouse streams Consume/Error/Retry logs within (afterCreatedAt, upperCreatedAt]
// so ClickHouse collection never splits a second boundary across batches.
func ScanHealthMonitorLogsClickHouse(
	ctx context.Context,
	afterCreatedAt int64,
	upperCreatedAt int64,
	fn func(HealthMonitorLogRow) error,
) error {
	if LOG_DB == nil || afterCreatedAt >= upperCreatedAt || fn == nil {
		return nil
	}
	groupCol := healthMonitorLogGroupCol()
	rows, err := LOG_DB.WithContext(ctx).
		Table("logs").
		Select("id, created_at, type, channel_id, "+groupCol+" AS "+groupCol+", model_name, token_id, token_name, prompt_tokens, use_time, is_stream, request_id, content, other").
		Where("type IN ? AND created_at > ? AND created_at <= ?", []int{LogTypeConsume, LogTypeError, LogTypeRetry}, afterCreatedAt, upperCreatedAt).
		Order("created_at ASC, request_id ASC").
		Rows()
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var entry HealthMonitorLogRow
		if err := LOG_DB.ScanRows(rows, &entry); err != nil {
			return err
		}
		if err := fn(entry); err != nil {
			return err
		}
	}
	return rows.Err()
}

func baseHealthMonitorBucketQuery(
	granularity int,
	startTs int64,
	endTs int64,
	groupName string,
	channelId *int,
	modelName string,
) *gorm.DB {
	query := DB.Model(&HealthMonitorBucket{}).
		Where("granularity = ? AND bucket_ts >= ? AND bucket_ts <= ?", granularity, startTs, endTs)
	if groupName != "" {
		query = query.Where("group_name = ?", groupName)
	}
	if channelId != nil {
		query = query.Where("channel_id = ?", *channelId)
	}
	return applyHealthMonitorModelFilter(query, modelName)
}

// QueryHealthMonitorGroupAggs aggregates bucket metrics per group in SQL.
func QueryHealthMonitorGroupAggs(
	granularity int,
	startTs int64,
	endTs int64,
	modelName string,
) ([]HealthMonitorBucketAgg, error) {
	if DB == nil {
		return nil, nil
	}
	var rows []HealthMonitorBucketAgg
	err := baseHealthMonitorBucketQuery(granularity, startTs, endTs, "", nil, modelName).
		Select("group_name, " + healthMonitorBucketSumSelect).
		Group("group_name").
		Find(&rows).Error
	return rows, err
}

// QueryHealthMonitorTrendAggs aggregates bucket metrics per bucket_ts in SQL.
func QueryHealthMonitorTrendAggs(
	granularity int,
	startTs int64,
	endTs int64,
	groupName string,
	channelId *int,
	modelName string,
) ([]HealthMonitorBucketAgg, error) {
	if DB == nil {
		return nil, nil
	}
	var rows []HealthMonitorBucketAgg
	err := baseHealthMonitorBucketQuery(granularity, startTs, endTs, groupName, channelId, modelName).
		Select("bucket_ts, " + healthMonitorBucketSumSelect).
		Group("bucket_ts").
		Order("bucket_ts ASC").
		Find(&rows).Error
	return rows, err
}

// QueryHealthMonitorChannelAggs aggregates bucket metrics per positive channel_id in SQL.
func QueryHealthMonitorChannelAggs(
	granularity int,
	startTs int64,
	endTs int64,
	groupName string,
	modelName string,
) ([]HealthMonitorBucketAgg, error) {
	if DB == nil {
		return nil, nil
	}
	var rows []HealthMonitorBucketAgg
	err := baseHealthMonitorBucketQuery(granularity, startTs, endTs, groupName, nil, modelName).
		Where("channel_id > 0").
		Select("channel_id, " + healthMonitorBucketSumSelect).
		Group("channel_id").
		Find(&rows).Error
	return rows, err
}

// QueryHealthMonitorModelAggs aggregates bucket metrics per model_name in SQL.
func QueryHealthMonitorModelAggs(
	granularity int,
	startTs int64,
	endTs int64,
	groupName string,
	channelId *int,
	modelName string,
) ([]HealthMonitorBucketAgg, error) {
	if DB == nil {
		return nil, nil
	}
	var rows []HealthMonitorBucketAgg
	err := baseHealthMonitorBucketQuery(granularity, startTs, endTs, groupName, channelId, modelName).
		Select("model_name, " + healthMonitorBucketSumSelect).
		Group("model_name").
		Find(&rows).Error
	return rows, err
}

func baseHealthMonitorErrorQuery(
	granularity int,
	startTs int64,
	endTs int64,
	groupName string,
	channelId *int,
	modelName string,
	includeIgnored bool,
	errorKind string,
) *gorm.DB {
	query := DB.Model(&HealthMonitorError{}).
		Where("granularity = ? AND bucket_ts >= ? AND bucket_ts <= ?", granularity, startTs, endTs)
	if groupName != "" {
		query = query.Where("group_name = ?", groupName)
	}
	if channelId != nil {
		query = query.Where("channel_id = ?", *channelId)
	}
	query = applyHealthMonitorModelFilter(query, modelName)
	if !includeIgnored {
		query = query.Where("is_ignored = ?", false)
	}
	switch errorKind {
	case HealthMonitorErrorKindFinal:
		query = query.Where("is_retry_error = ?", false)
	case HealthMonitorErrorKindRetry:
		query = query.Where("is_retry_error = ?", true)
	}
	return query
}

// QueryHealthMonitorErrorAggs aggregates top error patterns in SQL (ONLY_FULL_GROUP_BY safe across
// SQLite, MySQL >= 5.7.8, and PostgreSQL >= 9.6) and attaches the latest sample fields for the returned rows.
func QueryHealthMonitorErrorAggs(
	granularity int,
	startTs int64,
	endTs int64,
	groupName string,
	channelId *int,
	modelName string,
	includeIgnored bool,
	errorKind string,
	limit int,
) ([]HealthMonitorErrorAgg, int64, error) {
	if DB == nil || limit <= 0 {
		return nil, 0, nil
	}

	var totalCount int64
	if err := baseHealthMonitorErrorQuery(granularity, startTs, endTs, groupName, channelId, modelName, includeIgnored, errorKind).
		Select("COALESCE(SUM(count), 0)").
		Scan(&totalCount).Error; err != nil {
		return nil, 0, err
	}
	if totalCount == 0 {
		return []HealthMonitorErrorAgg{}, 0, nil
	}

	var aggs []HealthMonitorErrorAgg
	err := baseHealthMonitorErrorQuery(granularity, startTs, endTs, groupName, channelId, modelName, includeIgnored, errorKind).
		Select("group_name, channel_id, model_name, fingerprint_hash, status_code, error_type, error_code, normalized_message, is_retry_error, is_ignored, is_retry_exhausted, COALESCE(SUM(count), 0) AS total_count, COALESCE(MAX(last_seen_at), 0) AS max_last_seen_at").
		Group("group_name, channel_id, model_name, fingerprint_hash, status_code, error_type, error_code, normalized_message, is_retry_error, is_ignored, is_retry_exhausted").
		Order("total_count DESC, max_last_seen_at DESC, fingerprint_hash ASC").
		Limit(limit).
		Find(&aggs).Error
	if err != nil || len(aggs) == 0 {
		return aggs, totalCount, err
	}

	fpSet := make(map[string]struct{}, len(aggs))
	tsSet := make(map[int64]struct{}, len(aggs))
	fingerprints := make([]string, 0, len(aggs))
	timestamps := make([]int64, 0, len(aggs))
	for _, agg := range aggs {
		if _, ok := fpSet[agg.FingerprintHash]; !ok {
			fpSet[agg.FingerprintHash] = struct{}{}
			fingerprints = append(fingerprints, agg.FingerprintHash)
		}
		if _, ok := tsSet[agg.MaxLastSeenAt]; !ok {
			tsSet[agg.MaxLastSeenAt] = struct{}{}
			timestamps = append(timestamps, agg.MaxLastSeenAt)
		}
	}

	type errorSampleRow struct {
		GroupName       string `gorm:"column:group_name"`
		ChannelId       int    `gorm:"column:channel_id"`
		ModelName       string `gorm:"column:model_name"`
		FingerprintHash string `gorm:"column:fingerprint_hash"`
		LastSeenAt      int64  `gorm:"column:last_seen_at"`
		SampleMessage   string `gorm:"column:sample_message"`
		SampleRequestId string `gorm:"column:sample_request_id"`
	}
	var samples []errorSampleRow
	if err := baseHealthMonitorErrorQuery(granularity, startTs, endTs, groupName, channelId, modelName, includeIgnored, errorKind).
		Select("group_name, channel_id, model_name, fingerprint_hash, last_seen_at, sample_message, sample_request_id").
		Where("fingerprint_hash IN ? AND last_seen_at IN ?", fingerprints, timestamps).
		Find(&samples).Error; err != nil {
		return nil, 0, err
	}

	type sampleKey struct {
		groupName       string
		channelId       int
		modelName       string
		fingerprintHash string
	}
	sampleByKey := make(map[sampleKey]errorSampleRow, len(samples))
	for _, s := range samples {
		k := sampleKey{
			groupName:       s.GroupName,
			channelId:       s.ChannelId,
			modelName:       s.ModelName,
			fingerprintHash: s.FingerprintHash,
		}
		prev, ok := sampleByKey[k]
		if !ok || s.LastSeenAt >= prev.LastSeenAt {
			sampleByKey[k] = s
		}
	}
	for i := range aggs {
		k := sampleKey{
			groupName:       aggs[i].GroupName,
			channelId:       aggs[i].ChannelId,
			modelName:       aggs[i].ModelName,
			fingerprintHash: aggs[i].FingerprintHash,
		}
		if s, ok := sampleByKey[k]; ok {
			aggs[i].SampleMessage = s.SampleMessage
			aggs[i].SampleRequestId = s.SampleRequestId
		}
	}

	return aggs, totalCount, nil
}

// QueryHealthMonitorDistinctModels returns distinct non-empty model names present in the window.
func QueryHealthMonitorDistinctModels(
	granularity int,
	startTs int64,
	endTs int64,
	groupName string,
) ([]string, error) {
	if DB == nil {
		return nil, nil
	}
	query := DB.Model(&HealthMonitorBucket{}).
		Distinct("model_name").
		Where("granularity = ? AND bucket_ts >= ? AND bucket_ts <= ? AND model_name <> ''", granularity, startTs, endTs)
	if groupName != "" {
		query = query.Where("group_name = ?", groupName)
	}
	var models []string
	err := query.Order("model_name ASC").Pluck("model_name", &models).Error
	return models, err
}

// QueryHealthMonitorRecentErrorLogs fetches a page of raw error/retry rows directly from LOG_DB for drawer drill-down.
func QueryHealthMonitorRecentErrorLogs(
	startTs int64,
	endTs int64,
	groupName string,
	channelId *int,
	modelName string,
	errorKind string,
	limit int,
	offset int,
) ([]HealthMonitorRecentErrorRow, error) {
	if LOG_DB == nil || limit <= 0 {
		return nil, nil
	}
	types := []int{LogTypeError, LogTypeRetry}
	switch errorKind {
	case HealthMonitorErrorKindFinal:
		types = []int{LogTypeError}
	case HealthMonitorErrorKindRetry:
		types = []int{LogTypeRetry}
	}

	groupCol := healthMonitorLogGroupCol()
	query := LOG_DB.Table("logs").
		Select("id, created_at, type, channel_id, "+groupCol+" AS "+groupCol+", model_name, username, token_name, use_time, is_stream, request_id, upstream_request_id, content, other").
		Where("type IN ? AND created_at >= ? AND created_at <= ?", types, startTs, endTs)

	if groupName != "" {
		if groupName == "unknown" {
			query = query.Where("("+groupCol+" = '' OR "+groupCol+" = ?)", groupName)
		} else {
			query = query.Where(groupCol+" = ?", groupName)
		}
	}
	if channelId != nil {
		query = query.Where("channel_id = ?", *channelId)
	}
	query = applyHealthMonitorModelFilter(query, modelName)

	order := "created_at desc, id desc"
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		order = clickHouseLogOrder("")
	}
	var rows []HealthMonitorRecentErrorRow
	query = query.Order(order).Limit(limit)
	if offset > 0 {
		query = query.Offset(offset)
	}
	err := query.Find(&rows).Error
	return rows, err
}
