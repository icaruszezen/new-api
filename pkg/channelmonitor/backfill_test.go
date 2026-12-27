package channelmonitor

import (
	"context"
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupBackfillTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.ChannelMonitorBeat{},
		&model.ChannelMonitorStat{},
		&model.ChannelMonitorState{},
		&model.Log{},
	))
	prevDB := model.DB
	prevLogDB := model.LOG_DB
	model.DB = db
	model.LOG_DB = db
	t.Cleanup(func() {
		model.DB = prevDB
		model.LOG_DB = prevLogDB
	})
	return db
}

func TestBackfillMonitorImportsLast24hGroupStreamLogs(t *testing.T) {
	db := setupBackfillTestDB(t)
	enableChannelMonitoring(t)
	t.Cleanup(clearHotBeats)
	clearHotBeats()

	now := int64(1_700_100_120) // aligned bucket = 1_700_100_000 (mod 300 == 0)
	currentBucket := bucketStart(now, 300)
	prevBucket := currentBucket - 300

	logs := []model.Log{
		// 1. Claude streaming request in previous 5m bucket: 100 fresh + 600 read + 300 write => 900/1000.
		{
			CreatedAt:    prevBucket + 30,
			Type:         model.LogTypeConsume,
			Group:        "pro",
			ModelName:    "claude-sonnet-4",
			IsStream:     true,
			PromptTokens: 100,
			Other:        `{"claude":true,"usage_semantic":"anthropic","frt":320,"cache_tokens":600,"cache_write_tokens":300}`,
		},
		// 2. OpenAI streaming request in previous 5m bucket (no cache): 0/500.
		{
			CreatedAt:    prevBucket + 60,
			Type:         model.LogTypeConsume,
			Group:        "pro",
			ModelName:    "gpt-5",
			IsStream:     true,
			PromptTokens: 500,
			Other:        `{"frt":480,"cache_tokens":0}`,
		},
		// 3. Upstream 502 error in previous 5m bucket: counts as failure.
		{
			CreatedAt: prevBucket + 90,
			Type:      model.LogTypeError,
			Group:     "pro",
			ModelName: "gpt-5",
			IsStream:  true,
			Content:   "bad gateway",
			Other:     `{"status_code":502,"error_code":"channel:bad_response_status_code"}`,
		},
		// 4. Upstream 400 error in previous 5m bucket: must be ignored.
		{
			CreatedAt: prevBucket + 95,
			Type:      model.LogTypeError,
			Group:     "pro",
			ModelName: "gpt-5",
			IsStream:  true,
			Content:   "invalid argument",
			Other:     `{"status_code":400,"error_code":"bad_response_status_code"}`,
		},
		// 5. Local-estimated streaming consume log: counts for uptime, excluded from cache rate.
		{
			CreatedAt:    prevBucket + 120,
			Type:         model.LogTypeConsume,
			Group:        "pro",
			ModelName:    "gpt-5",
			IsStream:     true,
			PromptTokens: 2000,
			Other:        `{"frt":100,"admin_info":{"local_count_tokens":true}}`,
		},
		// 6. Non-streaming log: must be excluded completely.
		{
			CreatedAt:    prevBucket + 130,
			Type:         model.LogTypeConsume,
			Group:        "pro",
			ModelName:    "gpt-5",
			IsStream:     false,
			PromptTokens: 5000,
			Other:        `{"cache_tokens":5000}`,
		},
		// 7. Other group: must be excluded.
		{
			CreatedAt:    prevBucket + 140,
			Type:         model.LogTypeConsume,
			Group:        "other",
			ModelName:    "gpt-5",
			IsStream:     true,
			PromptTokens: 1000,
			Other:        `{"cache_tokens":900}`,
		},
		// 8. Older than 24h: must be excluded.
		{
			CreatedAt:    now - 25*3600,
			Type:         model.LogTypeConsume,
			Group:        "pro",
			ModelName:    "gpt-5",
			IsStream:     true,
			PromptTokens: 1000,
			Other:        `{"cache_tokens":900}`,
		},
		// 9. Log inside current in-progress 5m bucket before live capture: seeds hotBeat.
		{
			CreatedAt:    currentBucket + 10,
			Type:         model.LogTypeConsume,
			Group:        "pro",
			ModelName:    "gemini-2.5-pro",
			IsStream:     true,
			TokenId:      1,
			PromptTokens: 1000,
			Other:        `{"frt":200,"cache_tokens":500}`,
		},
		// 10. Admin channel-test consume log: must be excluded (matches live IsChannelTest exclusion).
		{
			CreatedAt:    prevBucket + 150,
			Type:         model.LogTypeConsume,
			Group:        "pro",
			ModelName:    "gpt-5",
			IsStream:     true,
			TokenId:      0,
			TokenName:    "模型测试",
			Content:      "模型测试",
			PromptTokens: 20,
			Other:        `{"frt":50,"cache_tokens":0}`,
		},
	}
	require.NoError(t, db.Create(&logs).Error)

	// Simulate one live sample that arrived in currentBucket after created_at = currentBucket+10.
	Record(Sample{
		MonitorId:             "m-pro",
		Status:                model.ChannelMonitorStatusUp,
		TtftMs:                150,
		HasTtft:               true,
		CacheInputTokens:      1000,
		CacheHitTokens:        700,
		CachedOnlyInputTokens: 1000,
		CachedOnlyHitTokens:   700,
		Timestamp:             currentBucket + 50,
	})

	monitor := Monitor{Id: "m-pro", Name: "Pro", Group: "pro", Model: "gpt-5", Enabled: true}
	require.NoError(t, backfillMonitorAt(context.Background(), monitor, now))

	// Completed bucket check: 3 successes (Claude + OpenAI + local-estimated) + 1 failure (502) = 4 total; channel test excluded.
	beats, err := model.GetChannelMonitorBeatsSince("m-pro", prevBucket)
	require.NoError(t, err)
	require.Len(t, beats, 1)
	assert.Equal(t, prevBucket, beats[0].BucketTs)
	assert.Equal(t, model.ChannelMonitorStatusSlow, beats[0].Status)
	assert.Equal(t, int64(4), beats[0].RequestTotal)
	assert.Equal(t, int64(3), beats[0].RequestUp)
	assert.Equal(t, int64(1), beats[0].RequestDown)
	assert.Equal(t, int64(900), beats[0].TtftSumMs) // 320 + 480 + 100
	assert.Equal(t, int64(3), beats[0].TtftCount)
	// Cache: Claude 900/1000 + OpenAI 0/500 = 900/1500 (all), 900/1000 (cached-only); local-estimated excluded.
	assert.Equal(t, int64(1500), beats[0].CacheInputTokens)
	assert.Equal(t, int64(900), beats[0].CacheHitTokens)
	assert.Equal(t, int64(1000), beats[0].CachedOnlyInputTokens)
	assert.Equal(t, int64(900), beats[0].CachedOnlyHitTokens)

	// Current hot bucket merged log #9 (currentBucket+10 < liveCutoff currentBucket+50) + live sample.
	hot := collectHotBeats(now, 300)
	require.Len(t, hot["m-pro"], 1)
	assert.Equal(t, int64(2), hot["m-pro"][0].RequestUp)
	assert.Equal(t, int64(2000), hot["m-pro"][0].CacheInputTokens)
	assert.Equal(t, int64(1200), hot["m-pro"][0].CacheHitTokens)

	// State marked backfilled; running backfill again must not duplicate anything.
	states, err := model.GetChannelMonitorStates([]string{"m-pro"})
	require.NoError(t, err)
	require.Len(t, states, 1)
	assert.Equal(t, now, states[0].BackfilledAt)

	require.NoError(t, backfillMonitorAt(context.Background(), monitor, now+10))
	hot = collectHotBeats(now, 300)
	require.Len(t, hot["m-pro"], 1)
	assert.Equal(t, int64(2), hot["m-pro"][0].RequestUp)
}

func TestExtractBackfillCacheStatsHandlesLegacyClaudeDerivedSplitCacheWrite(t *testing.T) {
	stats := extractBackfillCacheStats(200, backfillLogOther{
		CacheTokens:           500,
		CacheCreationTokens5m: 300,
	})
	require.NotNil(t, stats)
	assert.Equal(t, int64(1000), stats.InputTokens)
	assert.Equal(t, int64(800), stats.CacheTokens)
}

func TestBackfillMonitorPreservesFlushedStartBucketAcrossRollover(t *testing.T) {
	db := setupBackfillTestDB(t)
	enableChannelMonitoring(t)
	t.Cleanup(clearHotBeats)
	clearHotBeats()

	startNow := int64(1_700_100_295) // inside 1_700_100_000..1_700_100_300
	startBucket := bucketStart(startNow, 300)
	prevBucket := startBucket - 300
	startHour := startBucket - (startBucket % 3600)

	require.NoError(t, db.Create(&[]model.Log{
		{
			CreatedAt:    prevBucket + 30,
			Type:         model.LogTypeConsume,
			Group:        "rollover",
			ModelName:    "gpt-5",
			IsStream:     true,
			TokenId:      1,
			PromptTokens: 1000,
			Other:        `{"frt":200,"cache_tokens":500}`,
		},
		{
			CreatedAt:    startBucket + 20,
			Type:         model.LogTypeConsume,
			Group:        "rollover",
			ModelName:    "gpt-5",
			IsStream:     true,
			TokenId:      1,
			PromptTokens: 1000,
			Other:        `{"frt":150,"cache_tokens":800}`,
		},
	}).Error)

	// Simulate that startBucket had 1 live sample flushed to DB before backfill finished across the 5m boundary.
	require.NoError(t, model.PersistChannelMonitorSample(model.ChannelMonitorBeat{
		MonitorId:        "m-roll",
		BucketTs:         startBucket,
		Status:           model.ChannelMonitorStatusUp,
		RequestTotal:     1,
		RequestUp:        1,
		Source:           model.ChannelMonitorSourceUser,
		CacheInputTokens: 500,
		CacheHitTokens:   200,
	}, &model.ChannelMonitorStat{
		MonitorId:        "m-roll",
		HourTs:           startHour,
		Total:            1,
		UpCount:          1,
		CacheInputTokens: 500,
		CacheHitTokens:   200,
	}, model.ChannelMonitorSampleMeta{
		FirstSampleTs:      startNow + 2,
		LastSampleTs:       startNow + 2,
		CacheFirstSampleTs: startNow + 2,
		CacheLastSampleTs:  startNow + 2,
	}))

	monitor := Monitor{Id: "m-roll", Name: "Rollover", Group: "rollover", Model: "gpt-5", Enabled: true}
	require.NoError(t, backfillMonitorWithFinish(context.Background(), monitor, startNow, func() int64 {
		return startBucket + 310 // rolled into next 5-minute bucket
	}))

	// Both prevBucket (1 req) and startBucket (1 pre-live backfilled + 1 flushed live = 2 reqs) must exist in beats and stats.
	beats, err := model.GetChannelMonitorBeatsSince("m-roll", prevBucket)
	require.NoError(t, err)
	require.Len(t, beats, 2)
	assert.Equal(t, int64(1), beats[0].RequestUp)
	assert.Equal(t, int64(2), beats[1].RequestUp)
	assert.Equal(t, int64(1500), beats[1].CacheInputTokens)
	assert.Equal(t, int64(1000), beats[1].CacheHitTokens)

	uptimes, err := model.GetChannelMonitorUptimes([]string{"m-roll"}, startHour-3600)
	require.NoError(t, err)
	require.Len(t, uptimes, 1)
	assert.Equal(t, int64(3), uptimes[0].Total)
	assert.Equal(t, int64(2500), uptimes[0].CacheInputTokens)
	assert.Equal(t, int64(1500), uptimes[0].CacheHitTokens)
}
