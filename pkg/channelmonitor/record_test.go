package channelmonitor

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPreferSampleKeepsFastestSuccessInWindow(t *testing.T) {
	cases := []struct {
		name      string
		current   Sample
		candidate Sample
		expect    bool
	}{
		{
			name:      "faster success replaces slower success",
			current:   Sample{Status: model.ChannelMonitorStatusUp, TtftMs: 900, HasTtft: true},
			candidate: Sample{Status: model.ChannelMonitorStatusUp, TtftMs: 300, HasTtft: true},
			expect:    true,
		},
		{
			name:      "slower success does not replace faster success",
			current:   Sample{Status: model.ChannelMonitorStatusUp, TtftMs: 300, HasTtft: true},
			candidate: Sample{Status: model.ChannelMonitorStatusUp, TtftMs: 900, HasTtft: true},
			expect:    false,
		},
		{
			name:      "success replaces failure",
			current:   Sample{Status: model.ChannelMonitorStatusDown},
			candidate: Sample{Status: model.ChannelMonitorStatusUp, TtftMs: 4000, HasTtft: true},
			expect:    true,
		},
		{
			name:      "failure never replaces success",
			current:   Sample{Status: model.ChannelMonitorStatusUp, TtftMs: 4000, HasTtft: true},
			candidate: Sample{Status: model.ChannelMonitorStatusDown},
			expect:    false,
		},
		{
			name:      "slow success still wins over failure",
			current:   Sample{Status: model.ChannelMonitorStatusDown},
			candidate: Sample{Status: model.ChannelMonitorStatusSlow, TtftMs: 61000, HasTtft: true},
			expect:    true,
		},
		{
			name:      "sample with first token wins over one without",
			current:   Sample{Status: model.ChannelMonitorStatusUp},
			candidate: Sample{Status: model.ChannelMonitorStatusUp, TtftMs: 5000, HasTtft: true},
			expect:    true,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expect, preferSample(testCase.candidate, testCase.current))
		})
	}
}

func TestHotBeatOfferKeepsWinningSample(t *testing.T) {
	beat := &hotBeat{}

	beat.offer(Sample{MonitorId: "m1", Status: model.ChannelMonitorStatusDown})
	beat.offer(Sample{MonitorId: "m1", Status: model.ChannelMonitorStatusUp, TtftMs: 900, HasTtft: true})
	beat.offer(Sample{MonitorId: "m1", Status: model.ChannelMonitorStatusUp, TtftMs: 1500, HasTtft: true})

	sample, ok := beat.take()
	assert.True(t, ok)
	assert.Equal(t, model.ChannelMonitorStatusUp, sample.sample.Status)
	assert.Equal(t, 900, sample.sample.TtftMs)
	assert.Equal(t, int64(1), sample.downCount)
	assert.Equal(t, int64(2), sample.upCount)
	assert.Equal(t, int64(3), sample.total())
	assert.Equal(t, int64(2400), sample.ttftSumMs)
	assert.Equal(t, int64(2), sample.ttftCount)

	_, ok = beat.take()
	assert.False(t, ok, "a drained bucket must not emit the same beat twice")
}

func TestHasActivitySinceSeesUnflushedHotBeats(t *testing.T) {
	t.Cleanup(clearHotBeats)
	clearHotBeats()

	assert.False(t, HasActivitySince("m1", 0))

	beat := &hotBeat{}
	beat.offer(Sample{MonitorId: "m1", Status: model.ChannelMonitorStatusUp, TtftMs: 100, HasTtft: true, Timestamp: 1_500})
	hotBeats.Store(beatKey{monitorId: "m1", bucketTs: 1_200}, beat)

	assert.True(t, HasActivitySince("m1", 1_000))
	assert.False(t, HasActivitySince("m1", 2_000))
	assert.True(t, HasActivityInBucket("m1", 1_200))
	assert.False(t, HasActivityInBucket("m1", 1_500))
	assert.Equal(t, int64(1_500), LatestHotSampleTs("m1"))
	assert.False(t, HasActivitySince("m2", 0))
}

func TestHotBeatRestorePutsSampleBackForRetry(t *testing.T) {
	beat := &hotBeat{}
	beat.offer(Sample{MonitorId: "m1", Status: model.ChannelMonitorStatusUp, TtftMs: 120, HasTtft: true})

	sample, ok := beat.take()
	assert.True(t, ok)

	beat.restore(sample)

	restored, ok := beat.take()
	assert.True(t, ok, "a failed flush must leave the sample available for the next pass")
	assert.Equal(t, 120, restored.sample.TtftMs)
	assert.Equal(t, int64(1), restored.upCount)
}

func TestHotBeatOfferCountsFailuresEvenWhenASuccessWins(t *testing.T) {
	beat := &hotBeat{}
	beat.offer(Sample{MonitorId: "m1", Status: model.ChannelMonitorStatusDown})
	beat.offer(Sample{MonitorId: "m1", Status: model.ChannelMonitorStatusDown})
	beat.offer(Sample{MonitorId: "m1", Status: model.ChannelMonitorStatusUp, TtftMs: 400, HasTtft: true})

	snap, ok := beat.take()
	assert.True(t, ok)
	assert.Equal(t, model.ChannelMonitorStatusUp, snap.sample.Status)
	assert.Equal(t, int64(1), snap.upCount)
	assert.Equal(t, int64(2), snap.downCount)
	assert.Equal(t, int64(3), snap.total())
}

func TestHotBeatRestoreMergesCountsWhenNewSamplesArrived(t *testing.T) {
	beat := &hotBeat{}
	beat.offer(Sample{MonitorId: "m1", Status: model.ChannelMonitorStatusDown})

	snap, ok := beat.take()
	assert.True(t, ok)

	beat.offer(Sample{MonitorId: "m1", Status: model.ChannelMonitorStatusUp, TtftMs: 80, HasTtft: true})
	beat.restore(snap)

	merged, ok := beat.take()
	assert.True(t, ok)
	assert.Equal(t, int64(1), merged.upCount)
	assert.Equal(t, int64(1), merged.downCount)
	assert.Equal(t, int64(2), merged.total())
	assert.Equal(t, int64(80), merged.ttftSumMs)
}

func TestRecordRelaySampleSkipsIgnoredUserErrors(t *testing.T) {
	cases := []struct {
		name string
		err  *types.NewAPIError
	}{
		{
			name: "insufficient quota",
			err:  types.NewError(errors.New("insufficient quota"), types.ErrorCodeInsufficientUserQuota),
		},
		{
			name: "upstream 400",
			err: types.NewErrorWithStatusCode(
				errors.New("invalid argument"),
				types.ErrorCodeBadResponseStatusCode,
				http.StatusBadRequest,
			),
		},
		{
			name: "upstream 522",
			err: types.NewErrorWithStatusCode(
				errors.New("connection timed out"),
				types.ErrorCodeBadResponseStatusCode,
				522,
			),
		},
		{
			name: "mapped upstream 522",
			err: types.NewErrorWithStatusCode(
				errors.New("connection timed out"),
				types.ErrorCodeBadResponseStatusCode,
				http.StatusServiceUnavailable,
				types.ErrOptionWithUpstreamStatusCode(522),
			),
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Cleanup(clearHotBeats)
			t.Cleanup(resetMonitorRegistry)
			clearHotBeats()
			resetMonitorRegistry()
			enableMonitoredRelay(t)

			info := &relaycommon.RelayInfo{
				IsStream:        true,
				UsingGroup:      "default",
				OriginModelName: "gpt-5",
				LastError:       testCase.err,
			}
			RecordRelaySample(info, false, nil)
			assert.Equal(t, 0, countFilledHotBeats("m1"))
		})
	}
}

func TestRecordRelaySampleRecordsAllModelsInGroupAndDualCacheTracks(t *testing.T) {
	t.Cleanup(clearHotBeats)
	t.Cleanup(resetMonitorRegistry)
	clearHotBeats()
	resetMonitorRegistry()
	enableMonitoredRelay(t)

	// Different model than configured probe model ("gpt-5") must still be recorded for group "default".
	cachedReq := &relaycommon.RelayInfo{
		IsStream:        true,
		UsingGroup:      "default",
		OriginModelName: "claude-sonnet-4",
	}
	RecordRelaySample(cachedReq, true, &CacheStats{InputTokens: 1000, CacheTokens: 800})

	uncachedReq := &relaycommon.RelayInfo{
		IsStream:        true,
		UsingGroup:      "default",
		OriginModelName: "gemini-2.5-pro",
	}
	RecordRelaySample(uncachedReq, true, &CacheStats{InputTokens: 1000, CacheTokens: 0})

	// Non-streaming requests must be ignored for both availability and cache rate.
	nonStreamReq := &relaycommon.RelayInfo{
		IsStream:        false,
		UsingGroup:      "default",
		OriginModelName: "gpt-5",
	}
	RecordRelaySample(nonStreamReq, true, &CacheStats{InputTokens: 5000, CacheTokens: 5000})

	// Synthetic probe records availability only, never cache tokens.
	RecordProbeResult("m1", true, 120, 1)

	hot := collectHotBeats(time.Now().Unix(), 300)
	require.Len(t, hot["m1"], 1)
	view := hot["m1"][0]
	assert.Equal(t, int64(3), view.RequestTotal)
	assert.Equal(t, int64(3), view.RequestUp)
	assert.Equal(t, int64(2000), view.CacheInputTokens)
	assert.Equal(t, int64(800), view.CacheHitTokens)
	assert.Equal(t, int64(1000), view.CachedOnlyInputTokens)
	assert.Equal(t, int64(800), view.CachedOnlyHitTokens)
}

func TestRecordRelaySampleRecordsUpstreamFailures(t *testing.T) {
	t.Cleanup(clearHotBeats)
	t.Cleanup(resetMonitorRegistry)
	clearHotBeats()
	resetMonitorRegistry()
	enableMonitoredRelay(t)

	info := &relaycommon.RelayInfo{
		IsStream:        true,
		UsingGroup:      "default",
		OriginModelName: "any-other-model",
		LastError: types.NewErrorWithStatusCode(
			errors.New("bad gateway"),
			types.ErrorCodeBadResponseStatusCode,
			http.StatusBadGateway,
		),
	}
	RecordRelaySample(info, false, nil)
	assert.Equal(t, 1, countFilledHotBeats("m1"))
}

func TestRecordRelaySampleMixedAttemptFailures(t *testing.T) {
	t.Run("records down when any attempt had a countable failure before ignored final error", func(t *testing.T) {
		t.Cleanup(clearHotBeats)
		t.Cleanup(resetMonitorRegistry)
		clearHotBeats()
		resetMonitorRegistry()
		enableMonitoredRelay(t)

		info := &relaycommon.RelayInfo{
			IsStream:        true,
			UsingGroup:      "default",
			OriginModelName: "gpt-5",
			LastError: types.NewErrorWithStatusCode(
				errors.New("origin timed out"),
				types.ErrorCodeBadResponseStatusCode,
				522,
			),
		}
		info.RecordMonitorGroupFailure("default", 11, true)
		info.RecordMonitorGroupFailure("default", 12, false)

		RecordRelaySample(info, false, nil)
		beats := collectHotBeats(time.Now().Unix(), 300)["m1"]
		require.Len(t, beats, 1)
		assert.Equal(t, model.ChannelMonitorStatusDown, beats[0].Status)
		assert.Equal(t, int64(1), beats[0].RequestDown)
	})

	t.Run("ignores request when every attempt failed with an ignored error", func(t *testing.T) {
		t.Cleanup(clearHotBeats)
		t.Cleanup(resetMonitorRegistry)
		clearHotBeats()
		resetMonitorRegistry()
		enableMonitoredRelay(t)

		info := &relaycommon.RelayInfo{
			IsStream:        true,
			UsingGroup:      "default",
			OriginModelName: "gpt-5",
		}
		info.RecordMonitorGroupFailure("default", 11, false)
		info.RecordMonitorGroupFailure("default", 12, false)

		RecordRelaySample(info, false, nil)
		assert.Equal(t, 0, countFilledHotBeats("m1"))
	})
}

func TestRecordRelaySampleAutoCrossGroupSpillover(t *testing.T) {
	enableTwoGroupMonitors := func(t *testing.T) {
		t.Helper()
		saved := config.GlobalConfig.ExportAllConfigs()
		t.Cleanup(func() {
			_ = config.GlobalConfig.LoadFromDB(saved)
		})
		require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
			"channel_monitoring_setting.enabled": "true",
			"channel_monitoring_setting.monitors": `[` +
				`{"id":"m-vip","name":"VIP","group":"vip","model":"gpt-5","enabled":true},` +
				`{"id":"m-default","name":"Default","group":"default","model":"gpt-5","enabled":true}` +
				`]`,
		}))
	}

	t.Run("records failed prior group and winning group with winning attempt ttft", func(t *testing.T) {
		t.Cleanup(clearHotBeats)
		t.Cleanup(resetMonitorRegistry)
		clearHotBeats()
		resetMonitorRegistry()
		enableTwoGroupMonitors(t)

		now := time.Now()
		info := &relaycommon.RelayInfo{
			IsStream:          true,
			UsingGroup:        "default",
			OriginModelName:   "claude-sonnet-4",
			StartTime:         now.Add(-5 * time.Second),
			FirstResponseTime: now.Add(-6 * time.Second),
			ChannelMeta:       &relaycommon.ChannelMeta{ChannelId: 22},
		}
		info.RecordMonitorGroupFailure("vip", 11, true)
		info.MarkAttemptStart(now.Add(-150 * time.Millisecond))
		info.SetFirstResponseTime()
		info.RecordMonitorGroupSuccess("default", 22)

		RecordRelaySample(info, true, &CacheStats{InputTokens: 500, CacheTokens: 400})
		// Calling RecordRelaySample a second time on the same RelayInfo must be a no-op.
		RecordRelaySample(info, true, &CacheStats{InputTokens: 500, CacheTokens: 400})

		hot := collectHotBeats(time.Now().Unix(), 300)
		vipBeats := hot["m-vip"]
		require.Len(t, vipBeats, 1)
		assert.Equal(t, model.ChannelMonitorStatusDown, vipBeats[0].Status)
		assert.Equal(t, int64(1), vipBeats[0].RequestDown)

		defaultBeats := hot["m-default"]
		require.Len(t, defaultBeats, 1)
		assert.Equal(t, model.ChannelMonitorStatusUp, defaultBeats[0].Status)
		assert.Equal(t, int64(1), defaultBeats[0].RequestUp)
		assert.Equal(t, int64(500), defaultBeats[0].CacheInputTokens)
		assert.Equal(t, int64(400), defaultBeats[0].CacheHitTokens)
		assert.GreaterOrEqual(t, defaultBeats[0].TtftMs, 100)
		assert.Less(t, defaultBeats[0].TtftMs, 1500)
	})

	t.Run("skips prior spillover group whose failures were all ignored", func(t *testing.T) {
		t.Cleanup(clearHotBeats)
		t.Cleanup(resetMonitorRegistry)
		clearHotBeats()
		resetMonitorRegistry()
		enableTwoGroupMonitors(t)

		now := time.Now()
		info := &relaycommon.RelayInfo{
			IsStream:          true,
			UsingGroup:        "default",
			OriginModelName:   "gpt-5",
			StartTime:         now.Add(-1 * time.Second),
			FirstResponseTime: now.Add(-2 * time.Second),
			ChannelMeta:       &relaycommon.ChannelMeta{ChannelId: 22},
		}
		info.RecordMonitorGroupFailure("vip", 11, false)
		info.MarkAttemptStart(now.Add(-100 * time.Millisecond))
		info.SetFirstResponseTime()
		info.RecordMonitorGroupSuccess("default", 22)

		RecordRelaySample(info, true, nil)

		hot := collectHotBeats(time.Now().Unix(), 300)
		assert.Empty(t, hot["m-vip"])
		require.Len(t, hot["m-default"], 1)
		assert.Equal(t, model.ChannelMonitorStatusUp, hot["m-default"][0].Status)
	})
}

func enableMonitoredRelay(t *testing.T) {
	t.Helper()
	saved := config.GlobalConfig.ExportAllConfigs()
	t.Cleanup(func() {
		_ = config.GlobalConfig.LoadFromDB(saved)
	})
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"channel_monitoring_setting.enabled":  "true",
		"channel_monitoring_setting.monitors": `[{"id":"m1","name":"Pro","group":"default","model":"gpt-5","enabled":true}]`,
	}))
}

func TestBucketStartAlignsToSampleWindow(t *testing.T) {
	assert.Equal(t, int64(1_700_000_100), bucketStart(1_700_000_107, 300))
	assert.Equal(t, int64(1_700_000_100), bucketStart(1_700_000_399, 300))
	assert.Equal(t, int64(1_700_000_400), bucketStart(1_700_000_400, 300))
	// A misconfigured window must not divide by zero or collapse every sample
	// into a single bucket.
	assert.Equal(t, int64(1_700_000_100), bucketStart(1_700_000_107, 0))
}

func TestRecordProbeResultAtAttributesToTargetBucket(t *testing.T) {
	t.Cleanup(clearHotBeats)
	t.Cleanup(resetMonitorRegistry)
	clearHotBeats()
	resetMonitorRegistry()
	enableMonitoredRelay(t)

	now := time.Now().Unix()
	currentBucket := bucketStart(now, 300)
	prevBucket := currentBucket - 300

	RecordProbeResultAt("m1", true, 240, 12, prevBucket+295)

	hot := collectHotBeats(now, 300)["m1"]
	require.Len(t, hot, 1)
	assert.Equal(t, prevBucket, hot[0].Ts, "probe must land in the bucket where it was initiated")
	assert.Equal(t, model.ChannelMonitorStatusUp, hot[0].Status)
	assert.Equal(t, int64(1), hot[0].RequestUp)
}
