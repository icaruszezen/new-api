package healthmonitor

import (
	"math"

	"github.com/QuantumNous/new-api/model"
)

// Supported time window presets.
const (
	Window1h  = "1h"
	Window6h  = "6h"
	Window24h = "24h"
	Window7d  = "7d"
)

// Supported error kind filters.
const (
	ErrorKindAll   = model.HealthMonitorErrorKindAll
	ErrorKindFinal = model.HealthMonitorErrorKindFinal
	ErrorKindRetry = model.HealthMonitorErrorKindRetry
)

// Health status grades.
const (
	HealthStatusCritical = "critical"
	HealthStatusDegraded = "degraded"
	HealthStatusHealthy  = "healthy"
	HealthStatusIdle     = "idle"
)

// Built-in v1 health grading thresholds.
const (
	HealthySuccessRateThreshold  = 98.0
	DegradedSuccessRateThreshold = 90.0
	DegradedRetryRateThreshold   = 10.0
	LowSampleCountThreshold      = 5
)

// Retention and backfill windows.
const (
	Retention5mHours     = 24
	Retention1hDays      = 7
	InitialBackfillHours = 24
	DefaultRecentErrors  = 20
	MaxRecentErrors      = 50
	MaxErrorSummaryItems = 50
)

// WindowSpec defines the resolved bucket granularity and bounds for a query window.
type WindowSpec struct {
	Window      string `json:"window"`
	Granularity int    `json:"granularity"`
	StartTs     int64  `json:"start_ts"`
	EndTs       int64  `json:"end_ts"`
	BucketCount int    `json:"bucket_count"`
}

// ResolveWindow normalizes the window string and aligns [StartTs, EndTs] to the bucket grid.
func ResolveWindow(window string, nowTs int64) WindowSpec {
	var (
		granularity int
		bucketCount int
		canonical   string
	)
	switch window {
	case Window1h:
		canonical = Window1h
		granularity = model.HealthMonitorGranularity5m
		bucketCount = 12
	case Window6h:
		canonical = Window6h
		granularity = model.HealthMonitorGranularity5m
		bucketCount = 72
	case Window7d:
		canonical = Window7d
		granularity = model.HealthMonitorGranularity1h
		bucketCount = 168
	default:
		canonical = Window24h
		granularity = model.HealthMonitorGranularity5m
		bucketCount = 288
	}

	g := int64(granularity)
	endBucket := nowTs - (nowTs % g)
	startBucket := endBucket - int64(bucketCount-1)*g
	return WindowSpec{
		Window:      canonical,
		Granularity: granularity,
		StartTs:     startBucket,
		EndTs:       endBucket,
		BucketCount: bucketCount,
	}
}

// CollectorStatus reports log switch readiness and background collector progress.
type CollectorStatus struct {
	LogConsumeEnabled   bool   `json:"log_consume_enabled"`
	ErrorLogEnabled     bool   `json:"error_log_enabled"`
	BackfillCompleted   bool   `json:"backfill_completed"`
	BackfillCompletedAt int64  `json:"backfill_completed_at"`
	Syncing             bool   `json:"syncing"`
	LastSyncAt          int64  `json:"last_sync_at"`
	LastSyncError       string `json:"last_sync_error,omitempty"`
	LastProcessedRows   int64  `json:"last_processed_rows"`
}

// MetricSummary holds normalized metrics for an overview, group, channel, or model slice.
type MetricSummary struct {
	HealthStatus string `json:"health_status"`

	// Volume & Success Rate (group/global = request-level; channel = attempt-level)
	TotalCount         int64    `json:"total_count"`
	SuccessCount       int64    `json:"success_count"`
	ErrorCount         int64    `json:"error_count"`
	IgnoredErrors      int64    `json:"ignored_errors"`
	SuccessRate        *float64 `json:"success_rate"`
	RawSuccessRate     *float64 `json:"raw_success_rate"`
	AvgLatencyMs       int64    `json:"avg_latency_ms"`
	LatencySampleCount int64    `json:"latency_sample_count"`
	AvgTtftMs          int64    `json:"avg_ttft_ms"`
	TtftSampleCount    int64    `json:"ttft_sample_count"`

	// Cache metrics (read hit rate primary; write & total for hover/details)
	CacheHitRate       *float64 `json:"cache_hit_rate"`
	CacheWriteRate     *float64 `json:"cache_write_rate"`
	CacheTotalRate     *float64 `json:"cache_total_rate"`
	CacheInputTokens   int64    `json:"cache_input_tokens"`
	CacheReadTokens    int64    `json:"cache_read_tokens"`
	CacheWriteTokens   int64    `json:"cache_write_tokens"`
	CacheSampleCount   int64    `json:"cache_sample_count"`
	CachedRequestCount int64    `json:"cached_request_count"`

	// Retry metrics
	RetriedRequestCount int64    `json:"retried_request_count"`
	RetriedSuccessCount int64    `json:"retried_success_count"`
	RetryRate           *float64 `json:"retry_rate"`
	RetryRecoveryRate   *float64 `json:"retry_recovery_rate"`
	SameChannelRetries  int64    `json:"same_channel_retries"`
	CrossChannelRetries int64    `json:"cross_channel_retries"`
	RetrySwitchOutCount int64    `json:"retry_switch_out_count"`
}

// GroupHealthItem represents a single group row in the left rail of the master-detail view.
type GroupHealthItem struct {
	Group               string `json:"group"`
	EnabledChannelCount int    `json:"enabled_channel_count"`
	TotalChannelCount   int    `json:"total_channel_count"`
	MetricSummary
}

// ChannelHealthItem represents a channel row inside a group (or globally across all groups).
type ChannelHealthItem struct {
	ChannelId        int      `json:"channel_id"`
	ChannelName      string   `json:"channel_name"`
	ChannelType      int      `json:"channel_type"`
	Status           int      `json:"status"`
	Priority         int64    `json:"priority"`
	Weight           uint     `json:"weight"`
	Groups           []string `json:"groups"`
	MultiGroup       bool     `json:"multi_group"`
	Deleted          bool     `json:"deleted"`
	RemovedFromGroup bool     `json:"removed_from_group"`
	MetricSummary
}

// ModelHealthItem represents per-model health metrics for the selected scope.
type ModelHealthItem struct {
	ModelName string `json:"model_name"`
	MetricSummary
}

// TrendPoint represents one aligned time bucket on the trend chart.
type TrendPoint struct {
	Ts           int64    `json:"ts"`
	TotalCount   int64    `json:"total_count"`
	SuccessCount int64    `json:"success_count"`
	ErrorCount   int64    `json:"error_count"`
	RetryCount   int64    `json:"retry_count"`
	SuccessRate  *float64 `json:"success_rate"`
	CacheHitRate *float64 `json:"cache_hit_rate"`
	RetryRate    *float64 `json:"retry_rate"`
	AvgTtftMs    int64    `json:"avg_ttft_ms"`
}

// ErrorSummaryItem represents one normalized error pattern aggregated over the window.
type ErrorSummaryItem struct {
	FingerprintHash   string  `json:"fingerprint_hash"`
	StatusCode        int     `json:"status_code"`
	ErrorType         string  `json:"error_type"`
	ErrorCode         string  `json:"error_code"`
	NormalizedMessage string  `json:"normalized_message"`
	SampleMessage     string  `json:"sample_message"`
	SampleRequestId   string  `json:"sample_request_id"`
	IsRetryError      bool    `json:"is_retry_error"`
	IsIgnored         bool    `json:"is_ignored"`
	IsRetryExhausted  bool    `json:"is_retry_exhausted"`
	IsGroupLevel      bool    `json:"is_group_level"`
	GroupName         string  `json:"group_name"`
	ChannelId         int     `json:"channel_id"`
	ChannelName       string  `json:"channel_name"`
	ModelName         string  `json:"model_name"`
	Count             int64   `json:"count"`
	Share             float64 `json:"share"`
	LastSeenAt        int64   `json:"last_seen_at"`
}

// RecentErrorItem represents one raw error/retry log entry for on-demand drawer inspection.
type RecentErrorItem struct {
	Id                int64    `json:"id"`
	CreatedAt         int64    `json:"created_at"`
	LogType           int      `json:"log_type"`
	IsRetryError      bool     `json:"is_retry_error"`
	IsIgnored         bool     `json:"is_ignored"`
	IsRetryExhausted  bool     `json:"is_retry_exhausted"`
	IsGroupLevel      bool     `json:"is_group_level"`
	GroupName         string   `json:"group_name"`
	ChannelId         int      `json:"channel_id"`
	ChannelName       string   `json:"channel_name"`
	ModelName         string   `json:"model_name"`
	Username          string   `json:"username"`
	TokenName         string   `json:"token_name"`
	UseTime           int      `json:"use_time"`
	IsStream          bool     `json:"is_stream"`
	RequestId         string   `json:"request_id"`
	UpstreamRequestId string   `json:"upstream_request_id"`
	StatusCode        int      `json:"status_code"`
	ErrorType         string   `json:"error_type"`
	ErrorCode         string   `json:"error_code"`
	Message           string   `json:"message"`
	RealError         string   `json:"real_error,omitempty"`
	RetryReason       string   `json:"retry_exhausted_reason,omitempty"`
	UseChannel        []string `json:"use_channel,omitempty"`
}

// OverviewResponse is returned by GET /api/health-monitor/overview.
type OverviewResponse struct {
	Collector       CollectorStatus   `json:"collector"`
	Window          WindowSpec        `json:"window"`
	Summary         MetricSummary     `json:"summary"`
	Groups          []GroupHealthItem `json:"groups"`
	AvailableModels []string          `json:"available_models"`
}

// DetailResponse is returned by GET /api/health-monitor/detail.
type DetailResponse struct {
	Window          WindowSpec          `json:"window"`
	Scope           string              `json:"scope"` // "global", "group", or "channel"
	Group           string              `json:"group"`
	ChannelId       int                 `json:"channel_id,omitempty"`
	ChannelName     string              `json:"channel_name,omitempty"`
	ChannelDeleted  bool                `json:"channel_deleted,omitempty"`
	Target          MetricSummary       `json:"target"`
	Trend           []TrendPoint        `json:"trend"`
	Channels        []ChannelHealthItem `json:"channels"`
	Models          []ModelHealthItem   `json:"models"`
	Errors          []ErrorSummaryItem  `json:"errors"`
	TotalErrorCount int64               `json:"total_error_count"`
}

// RecentErrorsResponse is returned by GET /api/health-monitor/recent-errors.
type RecentErrorsResponse struct {
	Window WindowSpec        `json:"window"`
	Items  []RecentErrorItem `json:"items"`
}

// QueryParams configures overview and detail queries.
type QueryParams struct {
	Window          string
	Group           string
	ChannelId       *int
	Model           string
	ErrorKind       string
	IncludeIgnored  bool
	ExcludeUncached bool
	NowTs           int64
}

// RecentErrorsParams configures on-demand raw error log queries.
type RecentErrorsParams struct {
	Window         string
	Group          string
	ChannelId      *int
	Model          string
	ErrorKind      string
	IncludeIgnored bool
	Limit          int
	NowTs          int64
}

// SyncSummary captures metrics from one collector execution pass.
type SyncSummary struct {
	Mode          string `json:"mode"`
	ProcessedRows int64  `json:"processed_rows"`
	BucketUpserts int    `json:"bucket_upserts"`
	ErrorUpserts  int    `json:"error_upserts"`
	Pruned        bool   `json:"pruned"`
}

// EvaluateHealthStatus grades a slice using v1 built-in thresholds with small-sample protection.
func EvaluateHealthStatus(totalCount int64, successCount int64, errorCount int64, successRate *float64, retryRate *float64) string {
	if totalCount <= 0 {
		return HealthStatusIdle
	}
	if totalCount < LowSampleCountThreshold {
		if errorCount == 0 {
			if retryRate != nil && *retryRate >= DegradedRetryRateThreshold {
				return HealthStatusDegraded
			}
			return HealthStatusHealthy
		}
		if successCount == 0 && errorCount >= 2 {
			return HealthStatusCritical
		}
		return HealthStatusDegraded
	}
	if successRate != nil && *successRate < DegradedSuccessRateThreshold {
		return HealthStatusCritical
	}
	if (successRate != nil && *successRate < HealthySuccessRateThreshold) ||
		(retryRate != nil && *retryRate >= DegradedRetryRateThreshold) {
		return HealthStatusDegraded
	}
	return HealthStatusHealthy
}

func healthStatusSortRank(status string) int {
	switch status {
	case HealthStatusCritical:
		return 0
	case HealthStatusDegraded:
		return 1
	case HealthStatusHealthy:
		return 2
	default:
		return 3
	}
}

func percentPtr(numerator int64, denominator int64) *float64 {
	if denominator <= 0 {
		return nil
	}
	val := float64(numerator) / float64(denominator) * 100
	if val < 0 {
		val = 0
	}
	if val > 100 {
		val = 100
	}
	rounded := math.Round(val*100) / 100
	return &rounded
}

func roundTwoDecimals(v float64) float64 {
	return math.Round(v*100) / 100
}
