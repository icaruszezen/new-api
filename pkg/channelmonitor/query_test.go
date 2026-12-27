package channelmonitor

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/channel_monitoring_setting"
	"github.com/QuantumNous/new-api/setting/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLatestStatusReflectsNewestBeat(t *testing.T) {
	rate98 := 98.0
	rate979 := 97.9
	rate0 := 0.0
	cases := []struct {
		name   string
		beats  []BeatView
		expect string
	}{
		{name: "no history", beats: nil, expect: MonitorStatusUnknown},
		{
			name: "newest beat wins over older failures",
			beats: []BeatView{
				{Ts: 1, Status: model.ChannelMonitorStatusDown},
				{Ts: 2, Status: model.ChannelMonitorStatusUp},
			},
			expect: MonitorStatusUp,
		},
		{
			name: "100% slow requests still map to normal (up)",
			beats: []BeatView{{
				Ts:           1,
				Status:       model.ChannelMonitorStatusSlow,
				RequestTotal: 5,
				RequestSlow:  5,
			}},
			expect: MonitorStatusUp,
		},
		{
			name:   "legacy slow beat without counts maps to normal (up)",
			beats:  []BeatView{{Ts: 1, Status: model.ChannelMonitorStatusSlow}},
			expect: MonitorStatusUp,
		},
		{
			name: "exact 98% success rate maps to normal (up)",
			beats: []BeatView{{
				Ts:           1,
				Status:       model.ChannelMonitorStatusSlow,
				RequestTotal: 100,
				RequestUp:    95,
				RequestSlow:  3,
				RequestDown:  2,
			}},
			expect: MonitorStatusUp,
		},
		{
			name: "97.9% success rate maps to degraded",
			beats: []BeatView{{
				Ts:           1,
				Status:       model.ChannelMonitorStatusUp,
				RequestTotal: 1000,
				RequestUp:    979,
				RequestDown:  21,
			}},
			expect: MonitorStatusDegraded,
		},
		{
			name: "partial failure beat (80%) maps to degraded",
			beats: []BeatView{{
				Ts:           1,
				Status:       model.ChannelMonitorStatusUp,
				RequestTotal: 10,
				RequestUp:    8,
				RequestDown:  2,
			}},
			expect: MonitorStatusDegraded,
		},
		{
			name: "0.1% success rate still maps to degraded",
			beats: []BeatView{{
				Ts:           1,
				Status:       model.ChannelMonitorStatusDown,
				RequestTotal: 1000,
				RequestUp:    1,
				RequestDown:  999,
			}},
			expect: MonitorStatusDegraded,
		},
		{
			name: "0% success rate maps to abnormal (down)",
			beats: []BeatView{{
				Ts:           1,
				Status:       model.ChannelMonitorStatusUp,
				RequestTotal: 5,
				RequestDown:  5,
			}},
			expect: MonitorStatusDown,
		},
		{
			name:   "failed legacy beat maps to down",
			beats:  []BeatView{{Ts: 1, Status: model.ChannelMonitorStatusDown}},
			expect: MonitorStatusDown,
		},
		{
			name:   "explicit success rate 98% without counts maps to up",
			beats:  []BeatView{{Ts: 1, SuccessRate: &rate98}},
			expect: MonitorStatusUp,
		},
		{
			name:   "explicit success rate 97.9% without counts maps to degraded",
			beats:  []BeatView{{Ts: 1, SuccessRate: &rate979}},
			expect: MonitorStatusDegraded,
		},
		{
			name:   "explicit success rate 0% without counts maps to down",
			beats:  []BeatView{{Ts: 1, SuccessRate: &rate0}},
			expect: MonitorStatusDown,
		},
		{
			name:   "empty status beat maps to unknown",
			beats:  []BeatView{{Ts: 1, Status: 0}},
			expect: MonitorStatusUnknown,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expect, latestStatus(testCase.beats))
		})
	}
}

func TestComputeDisplayCacheRateRespectsOffsetAndBounds(t *testing.T) {
	cases := []struct {
		name        string
		hitTokens   int64
		inputTokens int64
		offset      float64
		wantNil     bool
		wantPct     float64
	}{
		{name: "no samples stays nil even with positive offset", hitTokens: 0, inputTokens: 0, offset: 5, wantNil: true},
		{name: "raw 0% ignores positive offset", hitTokens: 0, inputTokens: 1000, offset: 2, wantPct: 0},
		{name: "positive offset adds to raw percentage", hitTokens: 810, inputTokens: 1000, offset: 2, wantPct: 83},
		{name: "negative offset subtracts from raw percentage", hitTokens: 810, inputTokens: 1000, offset: -5.5, wantPct: 75.5},
		{name: "clamps upper bound at 100%", hitTokens: 990, inputTokens: 1000, offset: 5, wantPct: 100},
		{name: "clamps lower bound at 0%", hitTokens: 20, inputTokens: 1000, offset: -5, wantPct: 0},
		{name: "clamps over-reported hit tokens at 100%", hitTokens: 1200, inputTokens: 1000, offset: 0, wantPct: 100},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := computeDisplayCacheRate(tc.hitTokens, tc.inputTokens, tc.offset)
			if tc.wantNil {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.InDelta(t, tc.wantPct, *got, 0.0001)
		})
	}
}

func TestAverageTtftPrefersWindowTotalsOverRepresentativeSample(t *testing.T) {
	beats := []BeatView{
		{Ts: 1, Status: model.ChannelMonitorStatusUp, TtftMs: 100, TtftSumMs: 900, TtftCount: 3},
		{Ts: 2, Status: model.ChannelMonitorStatusUp, TtftMs: 400},
	}

	assert.Equal(t, 325, averageTtft(beats, 0))
}

func TestAverageTtftIgnoresBeatsWithoutFirstToken(t *testing.T) {
	beats := []BeatView{
		{Ts: 1, Status: model.ChannelMonitorStatusUp, TtftMs: 200},
		{Ts: 2, Status: model.ChannelMonitorStatusDown, TtftMs: 0},
		{Ts: 3, Status: model.ChannelMonitorStatusUp, TtftMs: 400},
	}

	assert.Equal(t, 300, averageTtft(beats, 0))
	assert.Equal(t, 0, averageTtft([]BeatView{{Ts: 1, TtftMs: 0}}, 0))
	assert.Equal(t, 0, averageTtft(nil, 0))
}

func TestAverageTtftIgnoresBeatsBeforeWindow(t *testing.T) {
	now := int64(1_700_000_000)
	sinceTs := now - 300
	beats := []BeatView{
		{Ts: now - 600, Status: model.ChannelMonitorStatusUp, TtftMs: 35434, TtftSumMs: 35434, TtftCount: 1},
		{Ts: now - 10, Status: model.ChannelMonitorStatusUp, TtftMs: 1606, TtftSumMs: 4818, TtftCount: 3},
	}

	assert.Equal(t, 1606, averageTtft(beats, sinceTs))
	assert.Equal(t, 0, averageTtft(beats[:1], sinceTs))
}

func TestStatusCacheRateModesAndPrivacy(t *testing.T) {
	setupResetTestDB(t)
	t.Cleanup(clearHotBeats)
	t.Cleanup(resetMonitorRegistry)
	clearHotBeats()
	resetMonitorRegistry()

	saved := config.GlobalConfig.ExportAllConfigs()
	t.Cleanup(func() {
		_ = config.GlobalConfig.LoadFromDB(saved)
		InvalidateStatusCache()
	})

	now := time.Now().Unix()
	hourAgo := now - 2*3600
	currentBucket := bucketStart(now, 300)

	// Persist older hour stat (80% cache with 1000/1000 cached, plus 1000 uncached => 40% all, 80% cached-only).
	require.NoError(t, model.UpsertChannelMonitorStat(&model.ChannelMonitorStat{
		MonitorId:             "m-all",
		HourTs:                hourAgo - (hourAgo % 3600),
		Total:                 2,
		UpCount:               2,
		CacheInputTokens:      2000,
		CacheHitTokens:        800,
		CachedOnlyInputTokens: 1000,
		CachedOnlyHitTokens:   800,
	}))
	// Persist a recent beat 10 minutes ago for m-period (1h scope): 90% cache.
	require.NoError(t, model.InsertChannelMonitorBeats([]model.ChannelMonitorBeat{{
		MonitorId:             "m-period",
		BucketTs:              currentBucket - 600,
		Status:                model.ChannelMonitorStatusUp,
		RequestTotal:          2,
		RequestUp:             2,
		TtftSumMs:             400,
		TtftCount:             2,
		CacheInputTokens:      1000,
		CacheHitTokens:        900,
		CachedOnlyInputTokens: 1000,
		CachedOnlyHitTokens:   900,
	}}))
	// Older beat 3 hours ago outside 1h period must be excluded for m-period.
	require.NoError(t, model.InsertChannelMonitorBeats([]model.ChannelMonitorBeat{{
		MonitorId:             "m-period",
		BucketTs:              currentBucket - 3*3600,
		Status:                model.ChannelMonitorStatusUp,
		RequestTotal:          1,
		RequestUp:             1,
		CacheInputTokens:      10000,
		CacheHitTokens:        0,
		CachedOnlyInputTokens: 0,
		CachedOnlyHitTokens:   0,
	}}))

	monitorsJSON := `[
		{"id":"m-all","name":"AllScope","group":"g1","model":"claude-sonnet-4","enabled":true,"cache_rate_scope":"all","cache_rate_offset":2},
		{"id":"m-period","name":"PeriodScope","group":"g2","model":"gpt-5","enabled":true,"cache_rate_scope":"period","cache_rate_period_hours":1,"cache_rate_offset":-5}
	]`

	// 1. ShowCacheRate = false: cache_rate must be omitted.
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"channel_monitoring_setting.enabled":                     "true",
		"channel_monitoring_setting.show_cache_rate":             "false",
		"channel_monitoring_setting.cache_rate_exclude_uncached": "false",
		"channel_monitoring_setting.monitors":                    monitorsJSON,
	}))
	InvalidateStatusCache()
	status, err := Status()
	require.NoError(t, err)
	assert.False(t, status.ShowCacheRate)
	assert.Equal(t, 300, status.SampleWindowSeconds)
	assert.Equal(t, 48, status.BeatLimit)
	assert.Equal(t, currentBucket-47*300, status.WindowStartTs)
	require.Len(t, status.Monitors, 2)
	assert.Nil(t, status.Monitors[0].CacheRate)
	assert.Nil(t, status.Monitors[1].CacheRate)

	// Public JSON must not leak internal probe model, ping_ms, or raw request counts.
	rawJSON, err := common.Marshal(status)
	require.NoError(t, err)
	assert.NotContains(t, string(rawJSON), `"model"`)
	assert.NotContains(t, string(rawJSON), `"ping_ms"`)
	assert.NotContains(t, string(rawJSON), `"request_total"`)

	// 2. ShowCacheRate = true, exclude_uncached = false.
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"channel_monitoring_setting.enabled":                     "true",
		"channel_monitoring_setting.show_cache_rate":             "true",
		"channel_monitoring_setting.cache_rate_exclude_uncached": "false",
		"channel_monitoring_setting.monitors":                    monitorsJSON,
	}))
	InvalidateStatusCache()
	status, err = Status()
	require.NoError(t, err)
	assert.True(t, status.ShowCacheRate)
	require.NotNil(t, status.Monitors[0].CacheRate)
	assert.InDelta(t, 42.0, *status.Monitors[0].CacheRate, 0.0001) // 40% + 2%
	require.NotNil(t, status.Monitors[1].CacheRate)
	assert.InDelta(t, 85.0, *status.Monitors[1].CacheRate, 0.0001) // 90% - 5%

	// 3. Toggle exclude_uncached = true: immediately switches to cached-only track.
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"channel_monitoring_setting.enabled":                     "true",
		"channel_monitoring_setting.show_cache_rate":             "true",
		"channel_monitoring_setting.cache_rate_exclude_uncached": "true",
		"channel_monitoring_setting.monitors":                    monitorsJSON,
	}))
	InvalidateStatusCache()
	status, err = Status()
	require.NoError(t, err)
	require.NotNil(t, status.Monitors[0].CacheRate)
	assert.InDelta(t, 82.0, *status.Monitors[0].CacheRate, 0.0001) // 80% + 2%
}

// 成功率按计入的请求计；无计数的旧 beat 回退为每格 1 次。
func TestUptimeFromBeatsCountsSlowSamplesAsAvailable(t *testing.T) {
	cases := []struct {
		name   string
		beats  []BeatView
		expect float64
	}{
		{name: "no samples", beats: nil, expect: 0},
		{
			name: "all successful",
			beats: []BeatView{
				{Ts: 1, Status: model.ChannelMonitorStatusUp},
				{Ts: 2, Status: model.ChannelMonitorStatusUp},
			},
			expect: 100,
		},
		{
			name: "slow counts as available",
			beats: []BeatView{
				{Ts: 1, Status: model.ChannelMonitorStatusUp},
				{Ts: 2, Status: model.ChannelMonitorStatusSlow},
			},
			expect: 100,
		},
		{
			name: "failures reduce availability",
			beats: []BeatView{
				{Ts: 1, Status: model.ChannelMonitorStatusUp},
				{Ts: 2, Status: model.ChannelMonitorStatusSlow},
				{Ts: 3, Status: model.ChannelMonitorStatusUp},
				{Ts: 4, Status: model.ChannelMonitorStatusDown},
			},
			expect: 75,
		},
		{
			name: "unknown status is not a sample",
			beats: []BeatView{
				{Ts: 1, Status: 0},
				{Ts: 2, Status: model.ChannelMonitorStatusUp},
			},
			expect: 100,
		},
		{
			name: "request counts beat the representative status",
			beats: []BeatView{
				{
					Ts:           1,
					Status:       model.ChannelMonitorStatusUp,
					RequestTotal: 10,
					RequestUp:    1,
					RequestDown:  9,
				},
			},
			expect: 10,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := uptimeFromBeats(testCase.beats)
			if testCase.beats == nil || testCase.name == "no samples" {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.InDelta(t, testCase.expect, *got, 0.0001)
		})
	}
}

func TestResolveMonitorUptimeUsesConfiguredSampleWindow(t *testing.T) {
	recentBeats := []BeatView{
		{Ts: 1, Status: model.ChannelMonitorStatusUp},
		{Ts: 2, Status: model.ChannelMonitorStatusUp},
	}
	history := model.ChannelMonitorUptime{
		Total:     4,
		UpCount:   1,
		SlowCount: 1,
		DownCount: 2,
	}
	hot := []BeatView{{Ts: 9, Status: model.ChannelMonitorStatusDown}}

	recent := resolveMonitorUptime(Monitor{UptimeScope: UptimeScopeRecent}, recentBeats, history, hot)
	legacy := resolveMonitorUptime(Monitor{}, recentBeats, history, hot)
	all := resolveMonitorUptime(Monitor{UptimeScope: UptimeScopeAll}, recentBeats, history, hot)

	require.NotNil(t, recent)
	require.NotNil(t, legacy)
	require.NotNil(t, all)
	assert.InDelta(t, 100, *recent, 0.0001)
	assert.InDelta(t, 100, *legacy, 0.0001)
	assert.InDelta(t, 40, *all, 0.0001)
}

func TestUptimeFromHistoryMergesUnflushedHotBeats(t *testing.T) {
	history := model.ChannelMonitorUptime{Total: 3, UpCount: 2, DownCount: 1}

	got := uptimeFromHistory(history, nil)
	require.NotNil(t, got)
	assert.InDelta(t, 100.0/3.0*2, *got, 0.0001)
	got = uptimeFromHistory(history, []BeatView{
		{Status: model.ChannelMonitorStatusSlow},
	})
	require.NotNil(t, got)
	assert.InDelta(t, 75, *got, 0.0001)
	got = uptimeFromHistory(history, []BeatView{
		{RequestTotal: 4, RequestUp: 1, RequestDown: 3},
	})
	require.NotNil(t, got)
	assert.InDelta(t, 300.0/7.0, *got, 0.0001)
	assert.Nil(t, uptimeFromHistory(model.ChannelMonitorUptime{}, nil))
}

func TestLoadBeatsAggregatesLegacy20sBeatsInto300sSlotsAndMergesHot(t *testing.T) {
	setupResetTestDB(t)

	slotStart := int64(1_700_000_100) // multiple of 300
	require.NoError(t, model.InsertChannelMonitorBeats([]model.ChannelMonitorBeat{
		{
			MonitorId:    "m-legacy",
			BucketTs:     slotStart + 20,
			Status:       model.ChannelMonitorStatusUp,
			TtftMs:       200,
			RequestTotal: 2,
			RequestUp:    2,
			TtftSumMs:    400,
			TtftCount:    2,
		},
		{
			MonitorId:    "m-legacy",
			BucketTs:     slotStart + 60,
			Status:       model.ChannelMonitorStatusDown,
			RequestTotal: 1,
			RequestDown:  1,
		},
	}))

	// Pending hot beat from another instance/current slot merges additively into the same 300s slot.
	beats, err := loadBeats("m-legacy", slotStart, 300, 48, []BeatView{
		{
			Ts:           slotStart,
			Status:       model.ChannelMonitorStatusUp,
			TtftMs:       100,
			RequestTotal: 1,
			RequestUp:    1,
			TtftSumMs:    100,
			TtftCount:    1,
		},
	})
	require.NoError(t, err)
	require.Len(t, beats, 1)
	assert.Equal(t, slotStart, beats[0].Ts)
	assert.Equal(t, model.ChannelMonitorStatusSlow, beats[0].Status)
	assert.Equal(t, int64(4), beats[0].RequestTotal)
	assert.Equal(t, int64(3), beats[0].RequestUp)
	assert.Equal(t, int64(1), beats[0].RequestDown)
	require.NotNil(t, beats[0].SuccessRate)
	assert.InDelta(t, 75.0, *beats[0].SuccessRate, 0.0001)
}

func TestResolveMonitorCacheRateShowsPostResetTrafficInsideSameBucketImmediately(t *testing.T) {
	setupResetTestDB(t)
	enableChannelMonitoring(t)
	t.Cleanup(clearHotBeats)
	clearHotBeats()

	monitorsJSON := `[{"id":"m-reset","name":"ResetTest","group":"default","model":"gpt-5","enabled":true,"cache_rate_scope":"period","cache_rate_period_hours":6}]`
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"channel_monitoring_setting.enabled":         "true",
		"channel_monitoring_setting.show_cache_rate": "true",
		"channel_monitoring_setting.monitors":        monitorsJSON,
	}))

	now := time.Now().Unix()
	Record(Sample{
		MonitorId:             "m-reset",
		Status:                model.ChannelMonitorStatusUp,
		CacheInputTokens:      1000,
		CacheHitTokens:        200,
		CachedOnlyInputTokens: 1000,
		CachedOnlyHitTokens:   200,
		Timestamp:             now,
	})
	require.NoError(t, ResetMonitorCacheData("m-reset"))

	states, err := model.GetChannelMonitorStates([]string{"m-reset"})
	require.NoError(t, err)
	require.Len(t, states, 1)
	postResetTs := states[0].CacheResetAt + 1

	// New cached request arriving 1s after cache reset inside the same 5m bucket must immediately reflect.
	Record(Sample{
		MonitorId:             "m-reset",
		Status:                model.ChannelMonitorStatusUp,
		CacheInputTokens:      1000,
		CacheHitTokens:        900,
		CachedOnlyInputTokens: 1000,
		CachedOnlyHitTokens:   900,
		Timestamp:             postResetTs,
	})

	InvalidateStatusCache()
	view, err := buildStatusView(channel_monitoring_setting.GetSetting(), postResetTs)
	require.NoError(t, err)
	require.Len(t, view.Monitors, 1)
	require.NotNil(t, view.Monitors[0].CacheRate, "post-reset traffic in the same 5m bucket must be visible immediately")
	assert.InDelta(t, 90.0, *view.Monitors[0].CacheRate, 0.0001)
}
