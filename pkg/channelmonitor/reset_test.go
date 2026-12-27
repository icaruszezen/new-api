package channelmonitor

import (
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestResetMonitorDataClearsHotBeatsForThatMonitor(t *testing.T) {
	setupResetTestDB(t)
	enableChannelMonitoring(t)
	t.Cleanup(clearHotBeats)

	Record(Sample{MonitorId: "m1", Status: model.ChannelMonitorStatusUp, TtftMs: 120, HasTtft: true})
	Record(Sample{MonitorId: "m2", Status: model.ChannelMonitorStatusDown})
	require.Equal(t, 1, countFilledHotBeats("m1"))
	require.Equal(t, 1, countFilledHotBeats("m2"))

	require.NoError(t, ResetMonitorData("m1"))

	assert.Equal(t, 0, countFilledHotBeats("m1"))
	assert.Equal(t, 1, countFilledHotBeats("m2"), "reset must not drop another monitor's pending sample")
	assert.True(t, WasResetAfter("m1", 1), "timestamps before reset must be marked stale")
	assert.False(t, WasResetAfter("m2", 1), "unreset monitors must not be marked stale")
}

func TestResetMonitorCacheDataClearsOnlyCacheTokensInHotBeats(t *testing.T) {
	setupResetTestDB(t)
	enableChannelMonitoring(t)
	t.Cleanup(clearHotBeats)

	Record(Sample{
		MonitorId:             "m1",
		Status:                model.ChannelMonitorStatusUp,
		TtftMs:                250,
		HasTtft:               true,
		CacheInputTokens:      1000,
		CacheHitTokens:        800,
		CachedOnlyInputTokens: 1000,
		CachedOnlyHitTokens:   800,
	})
	Record(Sample{
		MonitorId:        "m2",
		Status:           model.ChannelMonitorStatusUp,
		TtftMs:           200,
		HasTtft:          true,
		CacheInputTokens: 500,
		CacheHitTokens:   400,
	})

	require.NoError(t, ResetMonitorCacheData("m1"))

	hot := collectHotBeats(1<<60, 300)
	require.Len(t, hot["m1"], 1)
	assert.Equal(t, int64(1), hot["m1"][0].RequestUp, "availability must remain intact after cache-only reset")
	assert.Equal(t, int64(250), hot["m1"][0].TtftSumMs)
	assert.Zero(t, hot["m1"][0].CacheInputTokens)
	assert.Zero(t, hot["m1"][0].CacheHitTokens)
	assert.Zero(t, hot["m1"][0].CachedOnlyInputTokens)
	assert.Zero(t, hot["m1"][0].CachedOnlyHitTokens)

	require.Len(t, hot["m2"], 1)
	assert.Equal(t, int64(500), hot["m2"][0].CacheInputTokens)
	assert.Equal(t, int64(400), hot["m2"][0].CacheHitTokens)
}

func setupResetTestDB(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.ChannelMonitorBeat{},
		&model.ChannelMonitorStat{},
		&model.ChannelMonitorState{},
	))
	prev := model.DB
	model.DB = db
	t.Cleanup(func() {
		model.DB = prev
	})
}

func enableChannelMonitoring(t *testing.T) {
	t.Helper()
	saved := config.GlobalConfig.ExportAllConfigs()
	t.Cleanup(func() {
		_ = config.GlobalConfig.LoadFromDB(saved)
	})
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"channel_monitoring_setting.enabled": "true",
	}))
}

func countFilledHotBeats(monitorId string) int {
	count := 0
	hotBeats.Range(func(key, value any) bool {
		if key.(beatKey).monitorId != monitorId {
			return true
		}
		beat := value.(*hotBeat)
		beat.mu.Lock()
		if beat.filled {
			count++
		}
		beat.mu.Unlock()
		return true
	})
	return count
}

func clearHotBeats() {
	hotBeats.Range(func(key, _ any) bool {
		hotBeats.Delete(key)
		return true
	})
}
