package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetChannelMonitorRecentBeatsReturnsNewestWindowInAscendingOrder(t *testing.T) {
	truncateTables(t)

	beats := make([]ChannelMonitorBeat, 0, 5)
	for index := 0; index < 5; index++ {
		beats = append(beats, ChannelMonitorBeat{
			MonitorId: "m1",
			BucketTs:  int64(1_700_000_000 + index*20),
			Status:    ChannelMonitorStatusUp,
			TtftMs:    100 + index,
		})
	}
	beats = append(beats, ChannelMonitorBeat{
		MonitorId: "other",
		BucketTs:  1_700_000_100,
		Status:    ChannelMonitorStatusDown,
	})
	require.NoError(t, InsertChannelMonitorBeats(beats))

	// The status bar renders past-to-now, so the newest slice must come back
	// oldest-first even though the query selects the newest rows.
	got, err := GetChannelMonitorRecentBeats("m1", 3)
	require.NoError(t, err)
	require.Len(t, got, 3)
	assert.Equal(t, int64(1_700_000_040), got[0].BucketTs)
	assert.Equal(t, int64(1_700_000_060), got[1].BucketTs)
	assert.Equal(t, int64(1_700_000_080), got[2].BucketTs)
}

func TestInsertChannelMonitorBeatsIgnoresDuplicateSampleWindow(t *testing.T) {
	truncateTables(t)

	require.NoError(t, InsertChannelMonitorBeats([]ChannelMonitorBeat{{
		MonitorId: "m1",
		BucketTs:  1_700_000_000,
		Status:    ChannelMonitorStatusUp,
		TtftMs:    120,
	}}))

	// Two instances can flush the same window; the first write must win instead
	// of erroring out or duplicating the slot.
	require.NoError(t, InsertChannelMonitorBeats([]ChannelMonitorBeat{{
		MonitorId: "m1",
		BucketTs:  1_700_000_000,
		Status:    ChannelMonitorStatusDown,
		TtftMs:    0,
	}}))

	got, err := GetChannelMonitorRecentBeats("m1", 10)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, ChannelMonitorStatusUp, got[0].Status)
	assert.Equal(t, 120, got[0].TtftMs)
}

func TestUpsertChannelMonitorStatAccumulatesWithinTheSameHour(t *testing.T) {
	truncateTables(t)

	require.NoError(t, UpsertChannelMonitorStat(&ChannelMonitorStat{
		MonitorId: "m1",
		HourTs:    1_700_000_000,
		Total:     1,
		UpCount:   1,
		TtftSumMs: 200,
		TtftCount: 1,
	}))
	require.NoError(t, UpsertChannelMonitorStat(&ChannelMonitorStat{
		MonitorId: "m1",
		HourTs:    1_700_000_000,
		Total:     1,
		DownCount: 1,
	}))
	require.NoError(t, UpsertChannelMonitorStat(&ChannelMonitorStat{
		MonitorId: "m1",
		HourTs:    1_700_003_600,
		Total:     1,
		SlowCount: 1,
		TtftSumMs: 90_000,
		TtftCount: 1,
	}))

	uptimes, err := GetChannelMonitorUptimes([]string{"m1"}, 1_700_000_000)
	require.NoError(t, err)
	require.Len(t, uptimes, 1)
	assert.Equal(t, int64(3), uptimes[0].Total)
	assert.Equal(t, int64(1), uptimes[0].UpCount)
	assert.Equal(t, int64(1), uptimes[0].SlowCount)
	assert.Equal(t, int64(1), uptimes[0].DownCount)
}

func TestGetChannelMonitorUptimesExcludesHoursOutsideTheWindow(t *testing.T) {
	truncateTables(t)

	require.NoError(t, UpsertChannelMonitorStat(&ChannelMonitorStat{
		MonitorId: "m1", HourTs: 1_700_000_000, Total: 5, UpCount: 5,
	}))
	require.NoError(t, UpsertChannelMonitorStat(&ChannelMonitorStat{
		MonitorId: "m1", HourTs: 1_699_000_000, Total: 100, DownCount: 100,
	}))

	uptimes, err := GetChannelMonitorUptimes([]string{"m1"}, 1_700_000_000)
	require.NoError(t, err)
	require.Len(t, uptimes, 1)
	assert.Equal(t, int64(5), uptimes[0].Total)
	assert.Equal(t, int64(0), uptimes[0].DownCount)
}

func TestTouchChannelMonitorBeatTsRecordsProbeTimeOnlyForProbes(t *testing.T) {
	truncateTables(t)

	require.NoError(t, TouchChannelMonitorBeatTs("m1", 1_700_000_000, ChannelMonitorSourceProbe))
	require.NoError(t, TouchChannelMonitorBeatTs("m1", 1_700_000_100, ChannelMonitorSourceUser))

	states, err := GetChannelMonitorStates([]string{"m1"})
	require.NoError(t, err)
	require.Len(t, states, 1)
	assert.Equal(t, int64(1_700_000_100), states[0].LastBeatTs)
	assert.Equal(t, int64(1_700_000_000), states[0].LastProbeTs)
}

func TestDeleteChannelMonitorStatesExceptDropsRemovedMonitors(t *testing.T) {
	truncateTables(t)

	require.NoError(t, TouchChannelMonitorBeatTs("keep", 1, ChannelMonitorSourceUser))
	require.NoError(t, TouchChannelMonitorBeatTs("gone", 1, ChannelMonitorSourceUser))

	require.NoError(t, DeleteChannelMonitorStatesExcept([]string{"keep"}))

	states, err := GetChannelMonitorStates([]string{"keep", "gone"})
	require.NoError(t, err)
	require.Len(t, states, 1)
	assert.Equal(t, "keep", states[0].MonitorId)
}

func TestDeleteChannelMonitorDataRemovesOnlyTheRequestedMonitor(t *testing.T) {
	truncateTables(t)

	require.NoError(t, InsertChannelMonitorBeats([]ChannelMonitorBeat{
		{MonitorId: "m1", BucketTs: 100, Status: ChannelMonitorStatusUp},
		{MonitorId: "m2", BucketTs: 100, Status: ChannelMonitorStatusDown},
	}))
	require.NoError(t, UpsertChannelMonitorStat(&ChannelMonitorStat{
		MonitorId: "m1", HourTs: 100, Total: 1, UpCount: 1,
	}))
	require.NoError(t, UpsertChannelMonitorStat(&ChannelMonitorStat{
		MonitorId: "m2", HourTs: 100, Total: 1, DownCount: 1,
	}))
	require.NoError(t, TouchChannelMonitorBeatTs("m1", 100, ChannelMonitorSourceUser))
	require.NoError(t, TouchChannelMonitorBeatTs("m2", 100, ChannelMonitorSourceUser))

	require.NoError(t, DeleteChannelMonitorData("m1"))
	require.NoError(t, DeleteChannelMonitorData(""))

	beats, err := GetChannelMonitorRecentBeats("m1", 10)
	require.NoError(t, err)
	assert.Empty(t, beats)

	beats, err = GetChannelMonitorRecentBeats("m2", 10)
	require.NoError(t, err)
	require.Len(t, beats, 1)
	assert.Equal(t, ChannelMonitorStatusDown, beats[0].Status)

	uptimes, err := GetChannelMonitorUptimes([]string{"m1", "m2"}, 0)
	require.NoError(t, err)
	require.Len(t, uptimes, 1)
	assert.Equal(t, "m2", uptimes[0].MonitorId)

	states, err := GetChannelMonitorStates([]string{"m1", "m2"})
	require.NoError(t, err)
	require.Len(t, states, 2)
	stateById := make(map[string]ChannelMonitorState, 2)
	for _, state := range states {
		stateById[state.MonitorId] = state
	}
	assert.Greater(t, stateById["m1"].ResetAt, int64(0), "reset must leave a tombstone so other instances cannot flush old hot beats")
	assert.Greater(t, stateById["m1"].CacheResetAt, int64(0))
	assert.Greater(t, stateById["m1"].BackfilledAt, int64(0), "manual reset must mark monitor initialized so old logs are not re-backfilled")
	assert.Equal(t, int64(0), stateById["m1"].LastBeatTs)
	assert.Equal(t, 0, stateById["m1"].PingMs)
	assert.Equal(t, int64(100), stateById["m2"].LastBeatTs)
	assert.Equal(t, int64(0), stateById["m2"].ResetAt)
}

func TestResetChannelMonitorCacheDataKeepsUptimeAndBlocksStaleCacheFlush(t *testing.T) {
	truncateTables(t)

	beat := ChannelMonitorBeat{
		MonitorId:             "m1",
		BucketTs:              1_700_000_100,
		Status:                ChannelMonitorStatusUp,
		TtftMs:                120,
		RequestTotal:          3,
		RequestUp:             3,
		Source:                ChannelMonitorSourceUser,
		CacheInputTokens:      1000,
		CacheHitTokens:        800,
		CachedOnlyInputTokens: 900,
		CachedOnlyHitTokens:   800,
	}
	stat := &ChannelMonitorStat{
		MonitorId:             "m1",
		HourTs:                1_700_000_100 - (1_700_000_100 % 3600),
		Total:                 3,
		UpCount:               3,
		CacheInputTokens:      1000,
		CacheHitTokens:        800,
		CachedOnlyInputTokens: 900,
		CachedOnlyHitTokens:   800,
	}
	require.NoError(t, PersistChannelMonitorSample(beat, stat, 1_700_000_250))

	require.NoError(t, ResetChannelMonitorCacheData("m1"))

	beats, err := GetChannelMonitorBeatsSince("m1", 0)
	require.NoError(t, err)
	require.Len(t, beats, 1)
	assert.Equal(t, int64(3), beats[0].RequestUp, "uptime counts must survive cache-only reset")
	assert.Zero(t, beats[0].CacheInputTokens)
	assert.Zero(t, beats[0].CacheHitTokens)
	assert.Zero(t, beats[0].CachedOnlyInputTokens)
	assert.Zero(t, beats[0].CachedOnlyHitTokens)

	uptimes, err := GetChannelMonitorUptimes([]string{"m1"}, 0)
	require.NoError(t, err)
	require.Len(t, uptimes, 1)
	assert.Equal(t, int64(3), uptimes[0].Total)
	assert.Zero(t, uptimes[0].CacheInputTokens)
	assert.Zero(t, uptimes[0].CacheHitTokens)

	// A stale bucket from another instance (bucket_ts <= cache_reset_at) keeps its uptime
	// but must drop its pre-reset cache tokens.
	staleBeat := ChannelMonitorBeat{
		MonitorId:        "m1",
		BucketTs:         1_700_000_400,
		Status:           ChannelMonitorStatusUp,
		RequestTotal:     2,
		RequestUp:        2,
		Source:           ChannelMonitorSourceUser,
		CacheInputTokens: 500,
		CacheHitTokens:   400,
	}
	staleStat := &ChannelMonitorStat{
		MonitorId:        "m1",
		HourTs:           1_700_000_400 - (1_700_000_400 % 3600),
		Total:            2,
		UpCount:          2,
		CacheInputTokens: 500,
		CacheHitTokens:   400,
	}
	require.NoError(t, PersistChannelMonitorSample(staleBeat, staleStat, 1_700_000_450))

	uptimes, err = GetChannelMonitorUptimes([]string{"m1"}, 0)
	require.NoError(t, err)
	require.Len(t, uptimes, 1)
	assert.Equal(t, int64(5), uptimes[0].Total)
	assert.Zero(t, uptimes[0].CacheInputTokens)
	assert.Zero(t, uptimes[0].CacheHitTokens)
}

func TestApplyChannelMonitorBackfillRunsOnceAndSkipsAfterReset(t *testing.T) {
	truncateTables(t)

	beats := []ChannelMonitorBeat{{
		MonitorId:        "m1",
		BucketTs:         1_700_000_100,
		Status:           ChannelMonitorStatusUp,
		RequestTotal:     4,
		RequestUp:        4,
		CacheInputTokens: 2000,
		CacheHitTokens:   1600,
	}}
	stats := []ChannelMonitorStat{{
		MonitorId:        "m1",
		HourTs:           1_700_000_100 - (1_700_000_100 % 3600),
		Total:            4,
		UpCount:          4,
		CacheInputTokens: 2000,
		CacheHitTokens:   1600,
	}}

	applied, err := ApplyChannelMonitorBackfill("m1", beats, stats, 1_700_000_290, 1_700_000_400, 1_700_000_500)
	require.NoError(t, err)
	assert.True(t, applied)

	// Second backfill call must be a no-op.
	appliedAgain, err := ApplyChannelMonitorBackfill("m1", beats, stats, 1_700_000_290, 1_700_000_400, 1_700_000_600)
	require.NoError(t, err)
	assert.False(t, appliedAgain)

	// After manual reset on m2, backfill must not run.
	require.NoError(t, DeleteChannelMonitorData("m2"))
	appliedAfterReset, err := ApplyChannelMonitorBackfill("m2", []ChannelMonitorBeat{{MonitorId: "m2", BucketTs: 1_700_000_100}}, nil, 1_700_000_200, 1_700_000_400, 1_700_000_500)
	require.NoError(t, err)
	assert.False(t, appliedAfterReset)
}

func TestDeleteChannelMonitorStatesExceptEmptyListDoesNotWipe(t *testing.T) {
	truncateTables(t)

	require.NoError(t, TouchChannelMonitorBeatTs("keep", 1, ChannelMonitorSourceUser))
	require.NoError(t, DeleteChannelMonitorStatesExcept(nil))
	require.NoError(t, DeleteChannelMonitorStatesExcept([]string{}))

	states, err := GetChannelMonitorStates([]string{"keep"})
	require.NoError(t, err)
	require.Len(t, states, 1)
	assert.Equal(t, "keep", states[0].MonitorId)
}

func TestPersistChannelMonitorSampleDoesNotDoubleCountTheSameBucket(t *testing.T) {
	truncateTables(t)

	beat := ChannelMonitorBeat{
		MonitorId:        "m1",
		BucketTs:         1_700_000_000,
		Status:           ChannelMonitorStatusUp,
		TtftMs:           120,
		Source:           ChannelMonitorSourceUser,
		CacheInputTokens: 1000,
		CacheHitTokens:   750,
	}
	stat := &ChannelMonitorStat{
		MonitorId:        "m1",
		HourTs:           1_700_000_000 - (1_700_000_000 % 3600),
		Total:            1,
		UpCount:          1,
		TtftSumMs:        120,
		TtftCount:        1,
		CacheInputTokens: 1000,
		CacheHitTokens:   750,
	}

	require.NoError(t, PersistChannelMonitorSample(beat, stat, 1_700_000_050))
	require.NoError(t, PersistChannelMonitorSample(beat, stat, 1_700_000_050))

	uptimes, err := GetChannelMonitorUptimes([]string{"m1"}, 0)
	require.NoError(t, err)
	require.Len(t, uptimes, 1)
	assert.Equal(t, int64(1), uptimes[0].Total)
	assert.Equal(t, int64(1), uptimes[0].UpCount)
	assert.Equal(t, int64(1000), uptimes[0].CacheInputTokens)
	assert.Equal(t, int64(750), uptimes[0].CacheHitTokens)

	beats, err := GetChannelMonitorRecentBeats("m1", 10)
	require.NoError(t, err)
	require.Len(t, beats, 1)

	beatTotals, err := GetChannelMonitorBeatCacheTotals("m1", 1_700_000_000)
	require.NoError(t, err)
	assert.Equal(t, int64(1000), beatTotals.CacheInputTokens)
	assert.Equal(t, int64(750), beatTotals.CacheHitTokens)
}

func TestPersistChannelMonitorSampleSkipsStatWhenBeatAlreadyExists(t *testing.T) {
	truncateTables(t)

	require.NoError(t, InsertChannelMonitorBeats([]ChannelMonitorBeat{{
		MonitorId: "m1",
		BucketTs:  1_700_000_000,
		Status:    ChannelMonitorStatusUp,
		TtftMs:    80,
		Source:    ChannelMonitorSourceUser,
	}}))

	require.NoError(t, PersistChannelMonitorSample(ChannelMonitorBeat{
		MonitorId: "m1",
		BucketTs:  1_700_000_000,
		Status:    ChannelMonitorStatusDown,
		Source:    ChannelMonitorSourceUser,
	}, &ChannelMonitorStat{
		MonitorId: "m1",
		HourTs:    1_700_000_000 - (1_700_000_000 % 3600),
		Total:     1,
		DownCount: 1,
	}, 1_700_000_050))

	uptimes, err := GetChannelMonitorUptimes([]string{"m1"}, 0)
	require.NoError(t, err)
	assert.Empty(t, uptimes, "a retry after the beat row already exists must not invent a stat increment")

	beats, err := GetChannelMonitorRecentBeats("m1", 10)
	require.NoError(t, err)
	require.Len(t, beats, 1)
	assert.Equal(t, ChannelMonitorStatusUp, beats[0].Status)
}

func TestPersistChannelMonitorSampleDropsBucketsAtOrBeforeReset(t *testing.T) {
	truncateTables(t)

	beat := ChannelMonitorBeat{
		MonitorId: "m1",
		BucketTs:  1_700_000_000,
		Status:    ChannelMonitorStatusUp,
		TtftMs:    90,
		Source:    ChannelMonitorSourceUser,
	}
	stat := &ChannelMonitorStat{
		MonitorId: "m1",
		HourTs:    1_700_000_000 - (1_700_000_000 % 3600),
		Total:     1,
		UpCount:   1,
		TtftSumMs: 90,
		TtftCount: 1,
	}
	require.NoError(t, PersistChannelMonitorSample(beat, stat, 1_700_000_050))
	require.NoError(t, DeleteChannelMonitorData("m1"))

	require.NoError(t, PersistChannelMonitorSample(beat, stat, 1_700_000_050))

	beats, err := GetChannelMonitorRecentBeats("m1", 10)
	require.NoError(t, err)
	assert.Empty(t, beats)

	uptimes, err := GetChannelMonitorUptimes([]string{"m1"}, 0)
	require.NoError(t, err)
	assert.Empty(t, uptimes)

	states, err := GetChannelMonitorStates([]string{"m1"})
	require.NoError(t, err)
	require.Len(t, states, 1)
	assert.Greater(t, states[0].ResetAt, int64(0))
	assert.Equal(t, int64(0), states[0].LastBeatTs)
}

func TestDeleteChannelMonitorBeatsBeforeRespectsRetentionCutoff(t *testing.T) {
	truncateTables(t)

	require.NoError(t, InsertChannelMonitorBeats([]ChannelMonitorBeat{
		{MonitorId: "m1", BucketTs: 100, Status: ChannelMonitorStatusUp},
		{MonitorId: "m1", BucketTs: 200, Status: ChannelMonitorStatusUp},
	}))

	require.NoError(t, DeleteChannelMonitorBeatsBefore(200))

	got, err := GetChannelMonitorRecentBeats("m1", 10)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, int64(200), got[0].BucketTs)

	// A non-positive cutoff must be a no-op rather than wiping the table.
	require.NoError(t, DeleteChannelMonitorBeatsBefore(0))
	got, err = GetChannelMonitorRecentBeats("m1", 10)
	require.NoError(t, err)
	assert.Len(t, got, 1)
}

func TestResolveModelIconKeyFollowsFallbackChain(t *testing.T) {
	truncateTables(t)

	vendor := Vendor{Name: "Test Vendor", Icon: "Vendor.Color", Status: 1}
	require.NoError(t, vendor.Insert())

	require.NoError(t, DB.Create(&Model{
		ModelName: "model-with-own-icon",
		Icon:      "Explicit.Color",
		VendorID:  vendor.Id,
		Status:    1,
	}).Error)
	require.NoError(t, DB.Create(&Model{
		ModelName: "model-with-vendor-icon",
		VendorID:  vendor.Id,
		Status:    1,
	}).Error)
	require.NoError(t, DB.Create(&Model{
		ModelName: "model-without-any-icon",
		Status:    1,
	}).Error)

	cases := []struct {
		name      string
		modelName string
		expect    string
	}{
		{name: "model icon wins", modelName: "model-with-own-icon", expect: "Explicit.Color"},
		{name: "falls back to vendor icon", modelName: "model-with-vendor-icon", expect: "Vendor.Color"},
		{name: "unknown model falls back to name rules", modelName: "gpt-5-mini", expect: "OpenAI"},
		{name: "known name rule wins for unregistered model", modelName: "claude-opus-4", expect: "Claude.Color"},
		{name: "unrecognizable model yields no icon", modelName: "model-without-any-icon", expect: ""},
		{name: "blank input yields no icon", modelName: "   ", expect: ""},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expect, ResolveModelIconKey(testCase.modelName))
		})
	}
}
