package healthmonitor

import (
	"context"
	"fmt"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupHealthMonitorTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(t, db.AutoMigrate(
		&model.Channel{},
		&model.Log{},
		&model.HealthMonitorBucket{},
		&model.HealthMonitorError{},
		&model.HealthMonitorState{},
		&model.SystemTask{},
	))

	prevDB := model.DB
	prevLogDB := model.LOG_DB
	prevMainType := common.MainDatabaseType()
	prevLogType := common.LogDatabaseType()
	prevGroupRatio := ratio_setting.GetGroupRatioCopy()

	model.DB = db
	model.LOG_DB = db
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	common.SetLogDatabaseType(common.DatabaseTypeSQLite)

	t.Cleanup(func() {
		model.DB = prevDB
		model.LOG_DB = prevLogDB
		common.SetMainDatabaseType(prevMainType)
		common.SetLogDatabaseType(prevLogType)
		if payload, err := common.Marshal(prevGroupRatio); err == nil {
			_ = ratio_setting.UpdateGroupRatioByJSONString(string(payload))
		}
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	return db
}

func TestNormalizeErrorMessageCollapsesDynamicTokens(t *testing.T) {
	msgA := `upstream failed: 502 Bad Gateway for req_abc123456 at 2026-12-27T10:11:12Z host 10.20.30.40:8080 id 550e8400-e29b-41d4-a716-446655440000 (request id: 202612270001)`
	msgB := `upstream failed: 502 Bad Gateway for req_xyz987654 at 2026-12-27T10:15:30Z host 10.20.30.41:8080 id 11111111-2222-3333-4444-555555555555 (request id: 202612270099)`

	normA := NormalizeErrorMessage(msgA)
	normB := NormalizeErrorMessage(msgB)

	assert.Equal(t, normA, normB)
	assert.Contains(t, normA, "<id>")
	assert.Contains(t, normA, "<ts>")
	assert.Contains(t, normA, "<ip>")
	assert.Contains(t, normA, "<uuid>")
	assert.NotContains(t, normA, "202612270001")
}

func TestShouldIgnoreErrorLog(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		errorType  string
		errorCode  string
		content    string
		want       bool
	}{
		{name: "400 bad request ignored", statusCode: 400, content: "bad request", want: true},
		{name: "499 client disconnect ignored", statusCode: 499, content: "client closed", want: true},
		{name: "channel prefixed 400 not ignored", statusCode: 400, errorCode: "channel:param_override_invalid", content: "bad override", want: false},
		{name: "channel prefixed 500 not ignored", statusCode: 500, errorCode: "channel:upstream_500", content: "unauthorized upstream key", want: false},
		{name: "401 upstream invalid api key countable", statusCode: 401, errorType: "openai_error", errorCode: "invalid_api_key", content: "Incorrect API key provided", want: false},
		{name: "404 upstream model missing countable", statusCode: 404, errorType: "openai_error", content: "The model does not exist", want: false},
		{name: "522 origin timeout countable", statusCode: 522, content: "origin timed out", want: false},
		{name: "402 upstream balance exhausted countable", statusCode: 402, content: "run out of credits / insufficient balance", want: false},
		{name: "429 upstream quota exceeded countable", statusCode: 429, errorType: "rate_limit_error", content: "You exceeded your current quota", want: false},
		{name: "503 upstream overloaded countable", statusCode: 503, errorType: "server_error", content: "service unavailable", want: false},
		{name: "context canceled ignored", statusCode: 500, content: "context canceled by caller", want: true},
		{name: "local insufficient user quota ignored", statusCode: 403, errorCode: "insufficient_user_quota", content: "quota not enough", want: true},
		{name: "content policy ignored", statusCode: 403, content: "blocked by content policy", want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, ShouldIgnoreErrorLog(tc.statusCode, tc.errorType, tc.errorCode, tc.content))
		})
	}
}

func TestEvaluateHealthStatus(t *testing.T) {
	ptr := func(v float64) *float64 { return &v }

	assert.Equal(t, HealthStatusIdle, EvaluateHealthStatus(0, 0, 0, nil, nil))
	assert.Equal(t, HealthStatusHealthy, EvaluateHealthStatus(3, 3, 0, ptr(100), ptr(0)))
	assert.Equal(t, HealthStatusDegraded, EvaluateHealthStatus(2, 1, 1, ptr(50), ptr(0)))
	assert.Equal(t, HealthStatusCritical, EvaluateHealthStatus(2, 0, 2, ptr(0), ptr(0)))
	assert.Equal(t, HealthStatusHealthy, EvaluateHealthStatus(100, 99, 1, ptr(99), ptr(5)))
	assert.Equal(t, HealthStatusDegraded, EvaluateHealthStatus(100, 99, 1, ptr(99), ptr(12)))
	assert.Equal(t, HealthStatusDegraded, EvaluateHealthStatus(100, 95, 5, ptr(95), ptr(2)))
	assert.Equal(t, HealthStatusCritical, EvaluateHealthStatus(100, 88, 12, ptr(88), ptr(2)))
}

func TestCollectorAndQueryEndToEndMetrics(t *testing.T) {
	db := setupHealthMonitorTestDB(t)
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":2,"idle-group":1}`))

	priorityHigh := int64(10)
	weight10 := uint(10)
	require.NoError(t, db.Create(&model.Channel{
		Id:       101,
		Name:     "OpenAI Primary",
		Type:     1,
		Key:      "sk-test-1",
		Status:   common.ChannelStatusEnabled,
		Group:    "default,vip",
		Priority: &priorityHigh,
		Weight:   &weight10,
	}).Error)
	require.NoError(t, db.Create(&model.Channel{
		Id:     102,
		Name:   "OpenAI Backup",
		Type:   1,
		Key:    "sk-test-2",
		Status: common.ChannelStatusEnabled,
		Group:  "default",
	}).Error)
	require.NoError(t, db.Create(&model.Channel{
		Id:     103,
		Name:   "Disabled Channel",
		Type:   1,
		Key:    "sk-test-3",
		Status: common.ChannelStatusManuallyDisabled,
		Group:  "default",
	}).Error)

	nowTs := int64(1766800200) // aligned cleanly inside a 5m bucket
	recentTs := nowTs - 120

	logs := []model.Log{
		// 1. Direct success on ch 101 with Claude cache read + write (total input = 200 + 600 + 200 = 1000)
		{
			CreatedAt:    recentTs,
			Type:         model.LogTypeConsume,
			ChannelId:    101,
			Group:        "default",
			ModelName:    "claude-sonnet-4",
			TokenId:      1,
			TokenName:    "app",
			PromptTokens: 200,
			UseTime:      2,
			IsStream:     true,
			RequestId:    "req-1",
			Other:        `{"frt":400,"cache_tokens":600,"cache_write_tokens":200,"claude":true,"admin_info":{"use_channel":["101"]}}`,
		},
		// 2. Same-channel retry on ch 101 followed by cross-channel failover to ch 102 (success, no cache)
		{
			CreatedAt: recentTs + 1,
			Type:      model.LogTypeRetry,
			ChannelId: 101,
			Group:     "default",
			ModelName: "gpt-4o",
			TokenId:   1,
			RequestId: "req-2",
			Content:   "upstream 502 bad gateway req_aaaa1111",
			Other:     `{"status_code":502,"error_type":"server_error","error_code":"upstream_502","admin_info":{"use_channel":["101","101"]}}`,
		},
		{
			CreatedAt:    recentTs + 2,
			Type:         model.LogTypeConsume,
			ChannelId:    102,
			Group:        "default",
			ModelName:    "gpt-4o",
			TokenId:      1,
			PromptTokens: 500,
			UseTime:      4,
			IsStream:     true,
			RequestId:    "req-2",
			Other:        `{"frt":800,"admin_info":{"use_channel":["101","101","102"]}}`,
		},
		// 3. Masked retry exhaustion: ch 101 retry fail + ch 102 retry fail + final masked 503 with channel_id=0
		{
			CreatedAt: recentTs + 3,
			Type:      model.LogTypeRetry,
			ChannelId: 101,
			Group:     "default",
			ModelName: "gpt-4o",
			TokenId:   1,
			RequestId: "req-3",
			Content:   "upstream 502 bad gateway req_bbbb2222",
			Other:     `{"status_code":502,"error_type":"server_error","error_code":"upstream_502","admin_info":{"use_channel":["101"]}}`,
		},
		{
			CreatedAt: recentTs + 4,
			Type:      model.LogTypeRetry,
			ChannelId: 102,
			Group:     "default",
			ModelName: "gpt-4o",
			TokenId:   1,
			RequestId: "req-3",
			Content:   "upstream 429 rate limit exceeded",
			Other:     `{"status_code":429,"error_type":"rate_limit_error","error_code":"rate_limit","admin_info":{"use_channel":["101","102"]}}`,
		},
		{
			CreatedAt: recentTs + 5,
			Type:      model.LogTypeError,
			ChannelId: 0,
			Group:     "default",
			ModelName: "gpt-4o",
			TokenId:   1,
			RequestId: "req-3",
			Content:   "当前分组上游负载已饱和，请稍后再试",
			Other:     `{"status_code":503,"error_type":"service_unavailable","error_code":"service_unavailable","admin_info":{"use_channel":["101","102"],"retry_exhausted_reason":"retry_times_exhausted","last_channel_id":102,"real_status_code":429,"real_error":"upstream 429 rate limit exceeded"}}`,
		},
		// 4. Client-ignored 400 error on ch 102
		{
			CreatedAt: recentTs + 6,
			Type:      model.LogTypeError,
			ChannelId: 102,
			Group:     "default",
			ModelName: "gpt-4o",
			TokenId:   1,
			RequestId: "req-4",
			Content:   "invalid parameter messages",
			Other:     `{"status_code":400,"error_type":"invalid_request_error","error_code":"bad_request","admin_info":{"use_channel":["102"]}}`,
		},
		// 5. Channel test log (must be excluded)
		{
			CreatedAt:    recentTs + 7,
			Type:         model.LogTypeConsume,
			ChannelId:    101,
			Group:        "default",
			ModelName:    "gpt-4o",
			TokenId:      0,
			TokenName:    "模型测试",
			PromptTokens: 10,
			Content:      "模型测试",
			RequestId:    "req-test",
		},
		// 6. Deleted channel 999 traffic in vip group (with locally estimated usage excluded from cache)
		{
			CreatedAt:    recentTs + 8,
			Type:         model.LogTypeConsume,
			ChannelId:    999,
			Group:        "vip",
			ModelName:    "gpt-4o",
			TokenId:      2,
			PromptTokens: 1000,
			UseTime:      1,
			IsStream:     false,
			RequestId:    "req-vip-1",
			Other:        `{"cache_tokens":900,"admin_info":{"local_count_tokens":true,"use_channel":["999"]}}`,
		},
	}
	for i := range logs {
		require.NoError(t, db.Create(&logs[i]).Error)
	}

	// First sync runs initial 24h backfill.
	sync1, err := syncOnceAt(context.Background(), nowTs, nil)
	require.NoError(t, err)
	assert.Equal(t, "backfill", sync1.Mode)
	assert.Equal(t, int64(len(logs)), sync1.ProcessedRows)

	// Re-running sync with no new logs must be strictly idempotent (zero double counting).
	sync2, err := syncOnceAt(context.Background(), nowTs+30, nil)
	require.NoError(t, err)
	assert.Equal(t, "incremental", sync2.Mode)
	assert.Equal(t, int64(0), sync2.ProcessedRows)

	// Query overview (default: exclude client-ignored errors, include uncached requests).
	overview, err := QueryOverview(QueryParams{Window: Window1h, NowTs: nowTs})
	require.NoError(t, err)
	assert.True(t, overview.Collector.BackfillCompleted)
	assert.Equal(t, []string{"claude-sonnet-4", "gpt-4o"}, overview.AvailableModels)

	// Find default group summary:
	// Effective requests = 2 consume (req-1, req-2) + 1 countable final error (req-3) = 3
	// Ignored final errors = 1 (req-4)
	// Retried requests (effective) = 2 (req-2 succeeded, req-3 failed) => retry rate = 66.67%, recovery = 50%
	// Same-channel retries = 1 (101->101 in req-2); cross-channel transitions = 2 (101->102 in req-2, 101->102 in req-3)
	// Cache (all): totalInput = 1000 (req-1) + 500 (req-2) = 1500, read = 600 => 40%, write = 200 => 13.33%, total = 800 => 53.33%
	var defaultGroup, vipGroup, idleGroup *GroupHealthItem
	for i := range overview.Groups {
		switch overview.Groups[i].Group {
		case "default":
			defaultGroup = &overview.Groups[i]
		case "vip":
			vipGroup = &overview.Groups[i]
		case "idle-group":
			idleGroup = &overview.Groups[i]
		}
	}
	require.NotNil(t, defaultGroup)
	require.NotNil(t, vipGroup)
	require.NotNil(t, idleGroup)

	assert.Equal(t, int64(3), defaultGroup.TotalCount)
	assert.Equal(t, int64(2), defaultGroup.SuccessCount)
	assert.Equal(t, int64(1), defaultGroup.ErrorCount)
	assert.Equal(t, int64(1), defaultGroup.IgnoredErrors)
	require.NotNil(t, defaultGroup.SuccessRate)
	assert.InDelta(t, 66.67, *defaultGroup.SuccessRate, 0.01)
	require.NotNil(t, defaultGroup.RawSuccessRate)
	assert.InDelta(t, 50.0, *defaultGroup.RawSuccessRate, 0.01)
	require.NotNil(t, defaultGroup.CacheHitRate)
	assert.InDelta(t, 40.0, *defaultGroup.CacheHitRate, 0.01)
	require.NotNil(t, defaultGroup.CacheWriteRate)
	assert.InDelta(t, 13.33, *defaultGroup.CacheWriteRate, 0.01)
	require.NotNil(t, defaultGroup.CacheTotalRate)
	assert.InDelta(t, 53.33, *defaultGroup.CacheTotalRate, 0.01)
	assert.Equal(t, int64(2), defaultGroup.RetriedRequestCount)
	assert.Equal(t, int64(1), defaultGroup.RetriedSuccessCount)
	require.NotNil(t, defaultGroup.RetryRate)
	assert.InDelta(t, 66.67, *defaultGroup.RetryRate, 0.01)
	require.NotNil(t, defaultGroup.RetryRecoveryRate)
	assert.InDelta(t, 50.0, *defaultGroup.RetryRecoveryRate, 0.01)
	assert.Equal(t, int64(1), defaultGroup.SameChannelRetries)
	assert.Equal(t, int64(2), defaultGroup.CrossChannelRetries)
	assert.Equal(t, 2, defaultGroup.EnabledChannelCount)
	assert.Equal(t, 3, defaultGroup.TotalChannelCount)

	// VIP group should have 1 success from deleted channel 999, with nil cache rate because local_count_tokens=true.
	assert.Equal(t, int64(1), vipGroup.TotalCount)
	assert.Nil(t, vipGroup.CacheHitRate)
	assert.Equal(t, HealthStatusHealthy, vipGroup.HealthStatus)

	// Idle group has zero traffic.
	assert.Equal(t, HealthStatusIdle, idleGroup.HealthStatus)
	// Anomaly-first sorting puts degraded default group ahead of healthy vip and idle-group.
	assert.Equal(t, "default", overview.Groups[0].Group)

	// Toggle exclude_uncached=true on default group: only req-1 (read 600 / input 1000 = 60%, write 200 = 20%, total = 80%).
	detailUncachedExcluded, err := QueryDetail(QueryParams{
		Window:          Window1h,
		Group:           "default",
		ExcludeUncached: true,
		NowTs:           nowTs,
	})
	require.NoError(t, err)
	require.NotNil(t, detailUncachedExcluded.Target.CacheHitRate)
	assert.InDelta(t, 60.0, *detailUncachedExcluded.Target.CacheHitRate, 0.01)
	require.NotNil(t, detailUncachedExcluded.Target.CacheTotalRate)
	assert.InDelta(t, 80.0, *detailUncachedExcluded.Target.CacheTotalRate, 0.01)
	assert.Len(t, detailUncachedExcluded.Trend, 12)

	// Channel attempt-level stats under default group:
	// Ch 101: 1 success (req-1) + 2 retry-outs (req-2, req-3) + 1 same-channel retry (req-2) = 4 attempts, 1 success => 25%
	// Ch 102: 1 success (req-2) + 1 retry-out (req-3) = 2 effective attempts => 50% (raw adds ignored 400 => 3 attempts => 33.33%)
	// Ch 103: configured disabled, 0 attempts => idle
	byCh := make(map[int]ChannelHealthItem)
	for _, ch := range detailUncachedExcluded.Channels {
		byCh[ch.ChannelId] = ch
	}
	require.Contains(t, byCh, 101)
	require.Contains(t, byCh, 102)
	require.Contains(t, byCh, 103)

	assert.Equal(t, int64(4), byCh[101].TotalCount)
	assert.Equal(t, int64(1), byCh[101].SuccessCount)
	assert.Equal(t, int64(1), byCh[101].SameChannelRetries)
	assert.Equal(t, int64(2), byCh[101].RetrySwitchOutCount)
	require.NotNil(t, byCh[101].SuccessRate)
	assert.InDelta(t, 25.0, *byCh[101].SuccessRate, 0.01)
	assert.True(t, byCh[101].MultiGroup)

	assert.Equal(t, int64(2), byCh[102].TotalCount)
	assert.Equal(t, int64(1), byCh[102].IgnoredErrors)
	require.NotNil(t, byCh[102].SuccessRate)
	assert.InDelta(t, 50.0, *byCh[102].SuccessRate, 0.01)
	require.NotNil(t, byCh[102].RawSuccessRate)
	assert.InDelta(t, 33.33, *byCh[102].RawSuccessRate, 0.01)

	assert.Equal(t, HealthStatusIdle, byCh[103].HealthStatus)

	// Verify normalized error aggregation collapsed req_aaaa1111 and req_bbbb2222 into 1 fingerprint of count 2,
	// and surfaced channel_id=0 masked 503 as a group-level error while excluding client-ignored 400 by default.
	var foundCollapsed502, foundGroupLevel bool
	for _, e := range detailUncachedExcluded.Errors {
		assert.False(t, e.IsIgnored)
		if e.ChannelId == 101 && e.StatusCode == 502 && e.IsRetryError {
			foundCollapsed502 = true
			assert.Equal(t, int64(2), e.Count)
		}
		if e.IsGroupLevel && e.ChannelId == 0 {
			foundGroupLevel = true
			assert.Equal(t, 429, e.StatusCode)
			assert.True(t, e.IsRetryExhausted)
			assert.Contains(t, e.SampleMessage, "rate limit")
		}
	}
	assert.True(t, foundCollapsed502)
	assert.True(t, foundGroupLevel)

	// ErrorKind filtering separates final failures from retry failures cleanly.
	finalErrorsOnly, err := QueryDetail(QueryParams{
		Window:    Window1h,
		Group:     "default",
		ErrorKind: ErrorKindFinal,
		NowTs:     nowTs,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), finalErrorsOnly.TotalErrorCount)
	require.Len(t, finalErrorsOnly.Errors, 1)
	assert.False(t, finalErrorsOnly.Errors[0].IsRetryError)
	assert.True(t, finalErrorsOnly.Errors[0].IsRetryExhausted)

	retryErrorsOnly, err := QueryDetail(QueryParams{
		Window:    Window1h,
		Group:     "default",
		ErrorKind: ErrorKindRetry,
		NowTs:     nowTs,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(3), retryErrorsOnly.TotalErrorCount)
	for _, e := range retryErrorsOnly.Errors {
		assert.True(t, e.IsRetryError)
	}

	// Model filtering: filter default group by claude-sonnet-4 => 100% success, 1 request.
	claudeDetail, err := QueryDetail(QueryParams{
		Window: Window1h,
		Group:  "default",
		Model:  "claude-sonnet-4",
		NowTs:  nowTs,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), claudeDetail.Target.TotalCount)
	require.NotNil(t, claudeDetail.Target.SuccessRate)
	assert.InDelta(t, 100.0, *claudeDetail.Target.SuccessRate, 0.01)

	// Deleted channel visibility under vip group.
	vipDetail, err := QueryDetail(QueryParams{Window: Window1h, Group: "vip", NowTs: nowTs})
	require.NoError(t, err)
	var deletedCh *ChannelHealthItem
	for i := range vipDetail.Channels {
		if vipDetail.Channels[i].ChannelId == 999 {
			deletedCh = &vipDetail.Channels[i]
		}
	}
	require.NotNil(t, deletedCh)
	assert.True(t, deletedCh.Deleted)
	assert.Equal(t, "#999", deletedCh.ChannelName)

	// Recent raw errors: default excludes ignored 400 (returns 4 rows: 3 retries + 1 final error);
	// include_ignored=true includes the 400 (returns 5 rows).
	recentEffective, err := QueryRecentErrors(RecentErrorsParams{
		Window:         Window1h,
		Group:          "default",
		IncludeIgnored: false,
		Limit:          20,
		NowTs:          nowTs,
	})
	require.NoError(t, err)
	assert.Len(t, recentEffective.Items, 4)

	recentRaw, err := QueryRecentErrors(RecentErrorsParams{
		Window:         Window1h,
		Group:          "default",
		IncludeIgnored: true,
		Limit:          20,
		NowTs:          nowTs,
	})
	require.NoError(t, err)
	assert.Len(t, recentRaw.Items, 5)
}

func TestCollectorIncrementalSyncAndRetentionPrune(t *testing.T) {
	db := setupHealthMonitorTestDB(t)
	nowTs := int64(1766900000)

	// Insert an old log (3 days ago) plus a recent log (10 minutes ago) before backfill.
	require.NoError(t, db.Create(&model.Log{
		CreatedAt:    nowTs - 3*86400,
		Type:         model.LogTypeConsume,
		ChannelId:    1,
		Group:        "default",
		ModelName:    "gpt-4o",
		TokenId:      1,
		PromptTokens: 100,
		RequestId:    "old-req",
	}).Error)
	require.NoError(t, db.Create(&model.Log{
		CreatedAt:    nowTs - 600,
		Type:         model.LogTypeConsume,
		ChannelId:    1,
		Group:        "default",
		ModelName:    "gpt-4o",
		TokenId:      1,
		PromptTokens: 100,
		RequestId:    "recent-req-1",
	}).Error)

	// Initial 24h backfill should pick up only the recent log, not the 3-day-old one.
	summary1, err := syncOnceAt(context.Background(), nowTs, nil)
	require.NoError(t, err)
	assert.Equal(t, int64(1), summary1.ProcessedRows)

	// Append a new log and run incremental sync.
	require.NoError(t, db.Create(&model.Log{
		CreatedAt:    nowTs + 30,
		Type:         model.LogTypeError,
		ChannelId:    1,
		Group:        "default",
		ModelName:    "gpt-4o",
		TokenId:      1,
		RequestId:    "recent-req-2",
		Content:      "upstream 500 internal error",
		Other:        `{"status_code":500,"error_type":"server_error"}`,
	}).Error)

	summary2, err := syncOnceAt(context.Background(), nowTs+60, nil)
	require.NoError(t, err)
	assert.Equal(t, "incremental", summary2.Mode)
	assert.Equal(t, int64(1), summary2.ProcessedRows)

	// Seed an expired 5m bucket (30h old) and an expired 1h bucket (9d old) and verify pruning.
	require.NoError(t, db.Create(&model.HealthMonitorBucket{
		Granularity:  model.HealthMonitorGranularity5m,
		BucketTs:     alignBucket(nowTs-30*3600, model.HealthMonitorGranularity5m),
		GroupName:    "default",
		ChannelId:    1,
		ModelName:    "gpt-4o",
		SuccessCount: 5,
	}).Error)
	require.NoError(t, db.Create(&model.HealthMonitorBucket{
		Granularity:  model.HealthMonitorGranularity1h,
		BucketTs:     alignBucket(nowTs-9*86400, model.HealthMonitorGranularity1h),
		GroupName:    "default",
		ChannelId:    1,
		ModelName:    "gpt-4o",
		SuccessCount: 5,
	}).Error)

	_, err = syncOnceAt(context.Background(), nowTs+120, nil)
	require.NoError(t, err)

	var expired5m, expired1h int64
	require.NoError(t, db.Model(&model.HealthMonitorBucket{}).
		Where("granularity = ? AND bucket_ts < ?", model.HealthMonitorGranularity5m, alignBucket(nowTs+120-24*3600, model.HealthMonitorGranularity5m)).
		Count(&expired5m).Error)
	require.NoError(t, db.Model(&model.HealthMonitorBucket{}).
		Where("granularity = ? AND bucket_ts < ?", model.HealthMonitorGranularity1h, alignBucket(nowTs+120-7*86400, model.HealthMonitorGranularity1h)).
		Count(&expired1h).Error)
	assert.Equal(t, int64(0), expired5m)
	assert.Equal(t, int64(0), expired1h)
}

func TestCollectorRegressionSafeguards(t *testing.T) {
	db := setupHealthMonitorTestDB(t)
	nowTs := int64(1767000000)

	// 1. Out-of-order created_at across adjacent IDs must never drop the earlier ID.
	// Row A gets lower ID (id=1) with created_at = nowTs - 10 (after upperTs = nowTs - 11);
	// Row B gets higher ID (id=2) with created_at = nowTs - 12 (within upperTs).
	// Anchor Row 0 exists earlier so backfill starts cleanly from id=1.
	require.NoError(t, db.Create(&model.Log{
		CreatedAt:    nowTs - 10,
		Type:         model.LogTypeConsume,
		ChannelId:    201,
		Group:        "default",
		ModelName:    "claude-sonnet-4",
		TokenId:      1,
		PromptTokens: 200,
		UseTime:      0, // <1s fast request with frt=350ms
		IsStream:     true,
		RequestId:    "req-fast-claude",
		// Claude stream interrupted after message_start: local_count_tokens=true for output estimation,
		// but usage_billing_path proves upstream input/cache tokens are real.
		Other: `{"frt":350,"cache_tokens":800,"claude":true,"admin_info":{"local_count_tokens":true,"usage_billing_path":"billing-usage-anthropic"}}`,
	}).Error)
	require.NoError(t, db.Create(&model.Log{
		CreatedAt:    nowTs - 12,
		Type:         model.LogTypeConsume,
		ChannelId:    201,
		Group:        "default",
		ModelName:    "claude-sonnet-4",
		TokenId:      1,
		PromptTokens: 0,
		UseTime:      0, // <1s non-stream request without frt
		IsStream:     false,
		RequestId:    "req-fast-nonstream",
		Other:        `{}`,
	}).Error)
	// 2. Violation fee consume log must NOT be counted as a successful request.
	require.NoError(t, db.Create(&model.Log{
		CreatedAt: nowTs - 12,
		Type:      model.LogTypeConsume,
		ChannelId: 201,
		Group:     "default",
		ModelName: "claude-sonnet-4",
		TokenId:   1,
		Content:   "Violation fee charged",
		RequestId: "req-violation",
		Other:     `{"violation_fee":true,"violation_fee_code":"violation_fee.grok_csam"}`,
	}).Error)
	// 3. Empty model name error row must be filterable via model="unknown".
	require.NoError(t, db.Create(&model.Log{
		CreatedAt: nowTs - 12,
		Type:      model.LogTypeError,
		ChannelId: 201,
		Group:     "default",
		ModelName: "",
		TokenId:   1,
		Content:   "upstream 401 unauthorized key",
		RequestId: "req-empty-model",
		Other:     `{"status_code":401,"error_type":"openai_error","error_code":"invalid_api_key"}`,
	}).Error)

	// Sync at nowTs - 6 so upperTs = nowTs - 11: maxSafeId = 4, and minId in [nowTs-12, nowTs-11] is 2.
	// Wait: test incremental sync with afterId = 0 (already backfilled) to directly verify
	// that Row A (id=1, created_at=nowTs-10 > upperTs) is NOT skipped when maxSafeId=4!
	require.NoError(t, model.ApplyHealthMonitorBatch(nil, nil, model.HealthMonitorState{
		StateKey:            model.HealthMonitorStateKeyDefault,
		LastLogId:           0,
		BackfillCompletedAt: nowTs - 100,
	}))
	summary, err := syncOnceAt(context.Background(), nowTs-6, nil)
	require.NoError(t, err)
	assert.Equal(t, int64(4), summary.ProcessedRows)

	detail, err := QueryDetail(QueryParams{Window: Window1h, Group: "default", NowTs: nowTs})
	require.NoError(t, err)
	// 2 valid consumes + 1 countable 401 error (violation_fee excluded!)
	assert.Equal(t, int64(3), detail.Target.TotalCount)
	assert.Equal(t, int64(2), detail.Target.SuccessCount)
	assert.Equal(t, int64(1), detail.Target.ErrorCount)
	// Both fast requests are in LatencySampleCount: (350 + 0) / 2 = 175ms
	assert.Equal(t, int64(2), detail.Target.LatencySampleCount)
	assert.Equal(t, int64(175), detail.Target.AvgLatencyMs)
	// Claude upstream cache sample was preserved despite local_count_tokens=true: 800 / (200+800) = 80%
	require.NotNil(t, detail.Target.CacheHitRate)
	assert.InDelta(t, 80.0, *detail.Target.CacheHitRate, 0.01)

	// Filtering by model="unknown" matches rows stored with empty model_name.
	unknownModelDetail, err := QueryDetail(QueryParams{Window: Window1h, Group: "default", Model: "unknown", NowTs: nowTs})
	require.NoError(t, err)
	assert.Equal(t, int64(1), unknownModelDetail.Target.TotalCount)
	assert.Equal(t, int64(1), unknownModelDetail.Target.ErrorCount)

	// Pagination safeguard in QueryRecentErrors: 120 ignored 400s after a real 502 must not hide the 502.
	require.NoError(t, db.Create(&model.Log{
		CreatedAt: nowTs - 300,
		Type:      model.LogTypeError,
		ChannelId: 201,
		Group:     "default",
		ModelName: "gpt-4o",
		TokenId:   1,
		Content:   "upstream 502 behind burst",
		RequestId: "req-502-behind-burst",
		Other:     `{"status_code":502,"error_type":"server_error"}`,
	}).Error)
	burst := make([]model.Log, 120)
	for i := range burst {
		burst[i] = model.Log{
			CreatedAt: nowTs - 200 + int64(i),
			Type:      model.LogTypeError,
			ChannelId: 201,
			Group:     "default",
			ModelName: "gpt-4o",
			TokenId:   1,
			Content:   "invalid parameter",
			RequestId: fmt.Sprintf("req-400-%d", i),
			Other:     `{"status_code":400,"error_type":"invalid_request_error"}`,
		}
	}
	require.NoError(t, db.Create(&burst).Error)

	recent, err := QueryRecentErrors(RecentErrorsParams{
		Window:         Window1h,
		Group:          "default",
		Model:          "gpt-4o",
		IncludeIgnored: false,
		Limit:          10,
		NowTs:          nowTs,
	})
	require.NoError(t, err)
	require.Len(t, recent.Items, 1)
	assert.Equal(t, "req-502-behind-burst", recent.Items[0].RequestId)

	// Cross-instance Syncing detection via active SystemTask row in DB.
	ovBefore, err := QueryOverview(QueryParams{Window: Window1h, NowTs: nowTs})
	require.NoError(t, err)
	assert.False(t, ovBefore.Collector.Syncing)

	activeKey := model.SystemTaskTypeHealthMonitorCollect
	require.NoError(t, db.Create(&model.SystemTask{
		TaskID:    "task-hm-syncing-1",
		Type:      model.SystemTaskTypeHealthMonitorCollect,
		Status:    model.SystemTaskStatusRunning,
		ActiveKey: &activeKey,
	}).Error)

	ovDuring, err := QueryOverview(QueryParams{Window: Window1h, NowTs: nowTs})
	require.NoError(t, err)
	assert.True(t, ovDuring.Collector.Syncing)
}
