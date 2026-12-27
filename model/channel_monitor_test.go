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
	require.NoError(t, PersistChannelMonitorSample(beat, stat, ChannelMonitorSampleMeta{
		FirstSampleTs:      1_700_000_120,
		LastSampleTs:       1_700_000_250,
		CacheFirstSampleTs: 1_700_000_120,
		CacheLastSampleTs:  1_700_000_250,
	}))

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

	// A stale bucket from another instance (cacheFirstSampleTs <= cache_reset_at) keeps its uptime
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
	require.NoError(t, PersistChannelMonitorSample(staleBeat, staleStat, ChannelMonitorSampleMeta{
		FirstSampleTs:      1_700_000_410,
		LastSampleTs:       1_700_000_450,
		CacheFirstSampleTs: 1_700_000_410,
		CacheLastSampleTs:  1_700_000_450,
	}))

	uptimes, err = GetChannelMonitorUptimes([]string{"m1"}, 0)
	require.NoError(t, err)
	require.Len(t, uptimes, 1)
	assert.Equal(t, int64(5), uptimes[0].Total)
	assert.Zero(t, uptimes[0].CacheInputTokens)
	assert.Zero(t, uptimes[0].CacheHitTokens)

	// A new post-reset cache sample inside the SAME 5-minute bucket (BucketTs <= CacheResetAt < CacheFirstSampleTs)
	// must NOT be zeroed out on flush.
	states, err := GetChannelMonitorStates([]string{"m1"})
	require.NoError(t, err)
	require.Len(t, states, 1)
	resetAt := states[0].CacheResetAt
	sameBucket := resetAt - (resetAt % 300)
	postResetTs := resetAt + 5
	require.NoError(t, PersistChannelMonitorSample(ChannelMonitorBeat{
		MonitorId:             "m1",
		BucketTs:              sameBucket,
		Status:                ChannelMonitorStatusUp,
		RequestTotal:          1,
		RequestUp:             1,
		Source:                ChannelMonitorSourceUser,
		CacheInputTokens:      600,
		CacheHitTokens:        450,
		CachedOnlyInputTokens: 600,
		CachedOnlyHitTokens:   450,
	}, &ChannelMonitorStat{
		MonitorId:             "m1",
		HourTs:                sameBucket - (sameBucket % 3600),
		Total:                 1,
		UpCount:               1,
		CacheInputTokens:      600,
		CacheHitTokens:        450,
		CachedOnlyInputTokens: 600,
		CachedOnlyHitTokens:   450,
	}, ChannelMonitorSampleMeta{
		FirstSampleTs:      postResetTs,
		LastSampleTs:       postResetTs,
		CacheFirstSampleTs: postResetTs,
		CacheLastSampleTs:  postResetTs,
	}))

	beatTotals, err := GetChannelMonitorBeatCacheTotals("m1", sameBucket)
	require.NoError(t, err)
	assert.Equal(t, int64(600), beatTotals.CacheInputTokens)
	assert.Equal(t, int64(450), beatTotals.CacheHitTokens)
}

func TestApplyChannelMonitorBackfillRunsOnceSkipsAfterResetAndProtectsLegacyHistory(t *testing.T) {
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

	// Legacy monitor m3 already has 7-day stats from before upgrade: backfill must protect existing history and mark initialized.
	legacyHour := int64(1_699_500_000 - (1_699_500_000 % 3600))
	require.NoError(t, UpsertChannelMonitorStat(&ChannelMonitorStat{
		MonitorId: "m3",
		HourTs:    legacyHour,
		Total:     120,
		UpCount:   118,
		DownCount: 2,
	}))
	appliedLegacy, err := ApplyChannelMonitorBackfill("m3", []ChannelMonitorBeat{{MonitorId: "m3", BucketTs: 1_700_000_100}}, []ChannelMonitorStat{{MonitorId: "m3", HourTs: 1_700_000_100 - (1_700_000_100 % 3600), Total: 1, UpCount: 1}}, 1_700_000_200, 1_700_000_400, 1_700_000_500)
	require.NoError(t, err)
	assert.False(t, appliedLegacy, "existing legacy monitor must not have its 7-day stats overwritten by backfill")

	uptimes, err := GetChannelMonitorUptimes([]string{"m3"}, 0)
	require.NoError(t, err)
	require.Len(t, uptimes, 1)
	assert.Equal(t, int64(120), uptimes[0].Total, "legacy 7-day stats must remain intact")
	states, err := GetChannelMonitorStates([]string{"m3"})
	require.NoError(t, err)
	require.Len(t, states, 1)
	assert.Equal(t, int64(1_700_000_500), states[0].BackfilledAt)

	// New monitor m4 whose current hour already received a flushed startBucket stat during scan:
	// backfill must add earlier-bucket stats instead of deleting the hour row.
	startBucket := int64(1_700_002_800) // aligned to 300s (mod 300 == 100? Let's use exact multiple: 1_700_002_800 % 300 == 200 -> use 1_700_002_700? 1_700_002_800 / 300 = 5666676.0!)
	startHour := startBucket - (startBucket % 3600)
	require.NoError(t, UpsertChannelMonitorStat(&ChannelMonitorStat{
		MonitorId: "m4",
		HourTs:    startHour,
		Total:     2,
		UpCount:   2,
	}))
	appliedNew, err := ApplyChannelMonitorBackfill("m4", []ChannelMonitorBeat{{
		MonitorId:    "m4",
		BucketTs:     startBucket - 300,
		Status:       ChannelMonitorStatusUp,
		RequestTotal: 3,
		RequestUp:    3,
	}}, []ChannelMonitorStat{{
		MonitorId: "m4",
		HourTs:    startHour,
		Total:     3,
		UpCount:   3,
	}}, startBucket-10, startBucket, startBucket+50)
	require.NoError(t, err)
	assert.True(t, appliedNew)
	m4Uptimes, err := GetChannelMonitorUptimes([]string{"m4"}, startHour)
	require.NoError(t, err)
	require.Len(t, m4Uptimes, 1)
	assert.Equal(t, int64(5), m4Uptimes[0].Total)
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

func TestPersistChannelMonitorSampleMergesMultiInstanceBucketsAdditively(t *testing.T) {
	truncateTables(t)

	bucketTs := int64(1_700_000_100)
	hourTs := bucketTs - (bucketTs % 3600)

	// Instance 1 flushes a synthetic probe first (0 cache tokens).
	require.NoError(t, PersistChannelMonitorSample(ChannelMonitorBeat{
		MonitorId:    "m1",
		BucketTs:     bucketTs,
		Status:       ChannelMonitorStatusUp,
		TtftMs:       200,
		ChannelId:    1,
		Source:       ChannelMonitorSourceProbe,
		RequestTotal: 1,
		RequestUp:    1,
		TtftSumMs:    200,
		TtftCount:    1,
	}, &ChannelMonitorStat{
		MonitorId: "m1",
		HourTs:    hourTs,
		Total:     1,
		UpCount:   1,
		TtftSumMs: 200,
		TtftCount: 1,
	}, ChannelMonitorSampleMeta{FirstSampleTs: bucketTs + 10, LastSampleTs: bucketTs + 10}))

	// Instance 2 flushes real user traffic with cache stats and one failure.
	require.NoError(t, PersistChannelMonitorSample(ChannelMonitorBeat{
		MonitorId:             "m1",
		BucketTs:              bucketTs,
		Status:                ChannelMonitorStatusSlow,
		TtftMs:                120,
		ChannelId:             2,
		Source:                ChannelMonitorSourceUser,
		RequestTotal:          4,
		RequestUp:             3,
		RequestDown:           1,
		TtftSumMs:             450,
		TtftCount:             3,
		CacheInputTokens:      2000,
		CacheHitTokens:        1500,
		CachedOnlyInputTokens: 1600,
		CachedOnlyHitTokens:   1500,
	}, &ChannelMonitorStat{
		MonitorId:             "m1",
		HourTs:                hourTs,
		Total:                 4,
		UpCount:               3,
		DownCount:             1,
		TtftSumMs:             450,
		TtftCount:             3,
		CacheInputTokens:      2000,
		CacheHitTokens:        1500,
		CachedOnlyInputTokens: 1600,
		CachedOnlyHitTokens:   1500,
	}, ChannelMonitorSampleMeta{
		FirstSampleTs:      bucketTs + 20,
		LastSampleTs:       bucketTs + 250,
		CacheFirstSampleTs: bucketTs + 20,
		CacheLastSampleTs:  bucketTs + 250,
	}))

	uptimes, err := GetChannelMonitorUptimes([]string{"m1"}, 0)
	require.NoError(t, err)
	require.Len(t, uptimes, 1)
	assert.Equal(t, int64(5), uptimes[0].Total)
	assert.Equal(t, int64(4), uptimes[0].UpCount)
	assert.Equal(t, int64(1), uptimes[0].DownCount)
	assert.Equal(t, int64(2000), uptimes[0].CacheInputTokens)
	assert.Equal(t, int64(1500), uptimes[0].CacheHitTokens)

	beats, err := GetChannelMonitorRecentBeats("m1", 10)
	require.NoError(t, err)
	require.Len(t, beats, 1)
	assert.Equal(t, ChannelMonitorSourceUser, beats[0].Source, "user traffic must win representative source over probe")
	assert.Equal(t, ChannelMonitorStatusSlow, beats[0].Status, "mixed up+down counts must resolve to degraded")
	assert.Equal(t, 120, beats[0].TtftMs)
	assert.Equal(t, int64(5), beats[0].RequestTotal)
	assert.Equal(t, int64(4), beats[0].RequestUp)
	assert.Equal(t, int64(1), beats[0].RequestDown)
	assert.Equal(t, int64(650), beats[0].TtftSumMs)
	assert.Equal(t, int64(4), beats[0].TtftCount)
	assert.Equal(t, int64(2000), beats[0].CacheInputTokens)
	assert.Equal(t, int64(1500), beats[0].CacheHitTokens)

	beatTotals, err := GetChannelMonitorBeatCacheTotals("m1", bucketTs)
	require.NoError(t, err)
	assert.Equal(t, int64(2000), beatTotals.CacheInputTokens)
	assert.Equal(t, int64(1500), beatTotals.CacheHitTokens)
}

func TestPersistChannelMonitorSampleDropsPreResetButKeepsSameBucketPostReset(t *testing.T) {
	truncateTables(t)

	beat := ChannelMonitorBeat{
		MonitorId:    "m1",
		BucketTs:     1_700_000_000,
		Status:       ChannelMonitorStatusUp,
		TtftMs:       90,
		RequestTotal: 1,
		RequestUp:    1,
		Source:       ChannelMonitorSourceUser,
	}
	stat := &ChannelMonitorStat{
		MonitorId: "m1",
		HourTs:    1_700_000_000 - (1_700_000_000 % 3600),
		Total:     1,
		UpCount:   1,
		TtftSumMs: 90,
		TtftCount: 1,
	}
	require.NoError(t, PersistChannelMonitorSample(beat, stat, ChannelMonitorSampleMeta{
		FirstSampleTs: 1_700_000_010,
		LastSampleTs:  1_700_000_050,
	}))
	require.NoError(t, DeleteChannelMonitorData("m1"))

	// Pre-reset sample must be dropped.
	require.NoError(t, PersistChannelMonitorSample(beat, stat, ChannelMonitorSampleMeta{
		FirstSampleTs: 1_700_000_010,
		LastSampleTs:  1_700_000_050,
	}))

	beats, err := GetChannelMonitorRecentBeats("m1", 10)
	require.NoError(t, err)
	assert.Empty(t, beats)

	states, err := GetChannelMonitorStates([]string{"m1"})
	require.NoError(t, err)
	require.Len(t, states, 1)
	resetAt := states[0].ResetAt
	assert.Greater(t, resetAt, int64(0))
	assert.Equal(t, int64(0), states[0].LastBeatTs)

	// New sample arriving seconds after reset inside the SAME 5-minute bucket must be persisted.
	sameBucket := resetAt - (resetAt % 300)
	postTs := resetAt + 3
	require.NoError(t, PersistChannelMonitorSample(ChannelMonitorBeat{
		MonitorId:    "m1",
		BucketTs:     sameBucket,
		Status:       ChannelMonitorStatusUp,
		TtftMs:       110,
		RequestTotal: 1,
		RequestUp:    1,
		Source:       ChannelMonitorSourceUser,
	}, &ChannelMonitorStat{
		MonitorId: "m1",
		HourTs:    sameBucket - (sameBucket % 3600),
		Total:     1,
		UpCount:   1,
		TtftSumMs: 110,
		TtftCount: 1,
	}, ChannelMonitorSampleMeta{
		FirstSampleTs: postTs,
		LastSampleTs:  postTs,
	}))

	beats, err = GetChannelMonitorRecentBeats("m1", 10)
	require.NoError(t, err)
	require.Len(t, beats, 1)
	assert.Equal(t, sameBucket, beats[0].BucketTs)
	assert.Equal(t, int64(1), beats[0].RequestUp)
}

func TestTouchChannelMonitorActivityAdvancesMonotonicallyAndRespectsResetAt(t *testing.T) {
	truncateTables(t)

	require.NoError(t, TouchChannelMonitorActivity("m1", 1_700_000_100, ChannelMonitorSourceUser))
	require.NoError(t, TouchChannelMonitorActivity("m1", 1_700_000_050, ChannelMonitorSourceUser))
	states, err := GetChannelMonitorStates([]string{"m1"})
	require.NoError(t, err)
	require.Len(t, states, 1)
	assert.Equal(t, int64(1_700_000_100), states[0].LastBeatTs)

	require.NoError(t, DeleteChannelMonitorData("m1"))
	require.NoError(t, TouchChannelMonitorActivity("m1", 1_700_000_200, ChannelMonitorSourceUser))
	states, err = GetChannelMonitorStates([]string{"m1"})
	require.NoError(t, err)
	require.Len(t, states, 1)
	assert.Equal(t, int64(0), states[0].LastBeatTs, "stale activity before reset_at must be ignored")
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

func TestResolveChannelMonitorBeatStatusBySuccessRate(t *testing.T) {
	cases := []struct {
		name      string
		available int64
		total     int64
		expect    int
	}{
		{name: "no samples", available: 0, total: 0, expect: 0},
		{name: "0 percent is abnormal (down)", available: 0, total: 10, expect: ChannelMonitorStatusDown},
		{name: "0.1 percent is degraded", available: 1, total: 1000, expect: ChannelMonitorStatusSlow},
		{name: "97.9 percent is degraded", available: 979, total: 1000, expect: ChannelMonitorStatusSlow},
		{name: "exact 98 percent (49/50) is normal", available: 49, total: 50, expect: ChannelMonitorStatusUp},
		{name: "exact 98 percent (98/100) is normal", available: 98, total: 100, expect: ChannelMonitorStatusUp},
		{name: "99 percent is normal", available: 99, total: 100, expect: ChannelMonitorStatusUp},
		{name: "100 percent is normal", available: 10, total: 10, expect: ChannelMonitorStatusUp},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expect, ResolveChannelMonitorBeatStatus(tc.available, tc.total))
		})
	}
}

func TestPersistChannelMonitorSampleResolves98PercentBucketAsNormal(t *testing.T) {
	truncateTables(t)

	bucketTs := int64(1_700_000_400)
	hourTs := bucketTs - (bucketTs % 3600)

	// Instance 1 flushes 49 successes (including slow responses); instance 2 flushes 1 failure => 49/50 = 98% (normal).
	require.NoError(t, PersistChannelMonitorSample(ChannelMonitorBeat{
		MonitorId:    "m98",
		BucketTs:     bucketTs,
		Status:       ChannelMonitorStatusSlow,
		RequestTotal: 49,
		RequestUp:    40,
		RequestSlow:  9,
		Source:       ChannelMonitorSourceUser,
	}, &ChannelMonitorStat{
		MonitorId: "m98",
		HourTs:    hourTs,
		Total:     49,
		UpCount:   40,
		SlowCount: 9,
	}, ChannelMonitorSampleMeta{FirstSampleTs: bucketTs + 1, LastSampleTs: bucketTs + 10}))

	require.NoError(t, PersistChannelMonitorSample(ChannelMonitorBeat{
		MonitorId:    "m98",
		BucketTs:     bucketTs,
		Status:       ChannelMonitorStatusDown,
		RequestTotal: 1,
		RequestDown:  1,
		Source:       ChannelMonitorSourceUser,
	}, &ChannelMonitorStat{
		MonitorId: "m98",
		HourTs:    hourTs,
		Total:     1,
		DownCount: 1,
	}, ChannelMonitorSampleMeta{FirstSampleTs: bucketTs + 20, LastSampleTs: bucketTs + 20}))

	beats, err := GetChannelMonitorRecentBeats("m98", 10)
	require.NoError(t, err)
	require.Len(t, beats, 1)
	assert.Equal(t, ChannelMonitorStatusUp, beats[0].Status, "98% merged success rate must persist as normal")
}
