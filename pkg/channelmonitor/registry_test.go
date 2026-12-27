package channelmonitor

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/setting/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func allowAll(string) bool              { return true }
func allowAllPairs(string, string) bool { return true }
func denyGroup(string) bool             { return false }
func denyModel(string, string) bool     { return false }

func TestParseMonitorsSortsByConfiguredOrder(t *testing.T) {
	monitors, err := ParseMonitors(`[
		{"id":"b","name":"Second","group":"vip","model":"gpt-5","enabled":true,"sort":2},
		{"id":"a","name":"First","group":"default","model":"gpt-5","enabled":true,"sort":1}
	]`)
	require.NoError(t, err)
	require.Len(t, monitors, 2)
	assert.Equal(t, "a", monitors[0].Id)
	assert.Equal(t, "b", monitors[1].Id)
}

func TestParseMonitorsTreatsBlankConfigAsEmpty(t *testing.T) {
	for _, raw := range []string{"", "  ", "[]", "null"} {
		monitors, err := ParseMonitors(raw)
		require.NoError(t, err, "raw=%q", raw)
		assert.Empty(t, monitors, "raw=%q", raw)
	}
}

func TestParseMonitorsRejectsMalformedJSON(t *testing.T) {
	_, err := ParseMonitors(`[{"name":`)
	assert.Error(t, err)
}

func TestValidateMonitorsNormalizesAndAssignsIdentity(t *testing.T) {
	normalized, err := ValidateMonitors([]Monitor{
		{Name: "  Pro  ", Group: " vip ", Model: " gpt-5 ", Enabled: true, Sort: 99, CacheRateScope: CacheRateScopePeriod, CacheRateOffset: 2.5},
		{Id: "keep-me", Name: "Plus", Group: "default", Model: "gpt-5", Enabled: false, CacheRateScope: CacheRateScopeAll, CacheRatePeriodHours: 12, CacheRateOffset: -3},
	}, allowAll, allowAllPairs)
	require.NoError(t, err)
	require.Len(t, normalized, 2)

	assert.Equal(t, "Pro", normalized[0].Name)
	assert.Equal(t, "vip", normalized[0].Group)
	assert.Equal(t, "gpt-5", normalized[0].Model)
	assert.NotEmpty(t, normalized[0].Id, "a missing id must be generated so beats stay attributable")
	assert.Equal(t, 0, normalized[0].Sort)
	assert.Equal(t, CacheRateScopePeriod, normalized[0].CacheRateScope)
	assert.Equal(t, DefaultCacheRatePeriodHours, normalized[0].CacheRatePeriodHours)
	assert.InDelta(t, 2.5, normalized[0].CacheRateOffset, 0.0001)

	assert.Equal(t, "keep-me", normalized[1].Id, "an existing id must survive so historical beats stay linked")
	assert.Equal(t, 1, normalized[1].Sort)
	assert.Equal(t, UptimeScopeRecent, normalized[0].UptimeScope)
	assert.Equal(t, UptimeScopeRecent, normalized[1].UptimeScope)
	assert.Equal(t, CacheRateScopeAll, normalized[1].CacheRateScope)
	assert.Zero(t, normalized[1].CacheRatePeriodHours)
	assert.InDelta(t, -3.0, normalized[1].CacheRateOffset, 0.0001)
}

func TestParseMonitorsReadsScopesAndDefaultsMissing(t *testing.T) {
	monitors, err := ParseMonitors(`[
		{"id":"a","name":"Recent","group":"default","model":"gpt-5","enabled":true,"sort":1},
		{"id":"b","name":"All","group":"vip","model":"gpt-5","enabled":true,"sort":2,"uptime_scope":"all","cache_rate_scope":"period","cache_rate_period_hours":6,"cache_rate_offset":2}
	]`)
	require.NoError(t, err)
	require.Len(t, monitors, 2)
	assert.Empty(t, monitors[0].UptimeScope)
	assert.Equal(t, UptimeScopeRecent, uptimeScopeOf(monitors[0]))
	assert.Equal(t, CacheRateScopeAll, cacheRateScopeOf(monitors[0]))
	assert.Equal(t, UptimeScopeAll, monitors[1].UptimeScope)
	assert.Equal(t, CacheRateScopePeriod, cacheRateScopeOf(monitors[1]))
	assert.Equal(t, 6, monitors[1].CacheRatePeriodHours)
	assert.InDelta(t, 2.0, monitors[1].CacheRateOffset, 0.0001)
}

func TestValidateMonitorsRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		name         string
		monitors     []Monitor
		groupExists  func(string) bool
		modelInGroup func(string, string) bool
		wantMessage  string
	}{
		{
			name:         "empty name",
			monitors:     []Monitor{{Group: "default", Model: "gpt-5"}},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "display name is required",
		},
		{
			name:         "name too long",
			monitors:     []Monitor{{Name: strings.Repeat("x", MaxMonitorNameLength+1), Group: "default", Model: "gpt-5"}},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "display name must be at most",
		},
		{
			name:         "missing group",
			monitors:     []Monitor{{Name: "Pro", Model: "gpt-5"}},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "group is required",
		},
		{
			name:         "missing probe model",
			monitors:     []Monitor{{Name: "Pro", Group: "default"}},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "probe model is required",
		},
		{
			name:         "unknown group",
			monitors:     []Monitor{{Name: "Pro", Group: "ghost", Model: "gpt-5"}},
			groupExists:  denyGroup,
			modelInGroup: allowAllPairs,
			wantMessage:  "does not exist",
		},
		{
			name:         "model not routable in group",
			monitors:     []Monitor{{Name: "Pro", Group: "default", Model: "gpt-5"}},
			groupExists:  allowAll,
			modelInGroup: denyModel,
			wantMessage:  "is not available in group",
		},
		{
			name: "duplicated group even with different models",
			monitors: []Monitor{
				{Name: "Pro", Group: "default", Model: "gpt-5"},
				{Name: "Claude", Group: "default", Model: "claude-sonnet-4"},
			},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "duplicated monitor for group",
		},
		{
			name: "duplicated id",
			monitors: []Monitor{
				{Id: "same", Name: "Pro", Group: "default", Model: "gpt-5"},
				{Id: "same", Name: "Plus", Group: "vip", Model: "gpt-5"},
			},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "duplicated monitor id",
		},
		{
			name:         "invalid uptime scope",
			monitors:     []Monitor{{Name: "Pro", Group: "default", Model: "gpt-5", UptimeScope: "week"}},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "uptime scope must be",
		},
		{
			name:         "invalid cache rate scope",
			monitors:     []Monitor{{Name: "Pro", Group: "default", Model: "gpt-5", CacheRateScope: "recent"}},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "cache rate scope must be",
		},
		{
			name:         "negative cache rate period hours",
			monitors:     []Monitor{{Name: "Pro", Group: "default", Model: "gpt-5", CacheRateScope: CacheRateScopePeriod, CacheRatePeriodHours: -1}},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "cache rate period hours must be between",
		},
		{
			name:         "cache rate period hours above retention max",
			monitors:     []Monitor{{Name: "Pro", Group: "default", Model: "gpt-5", CacheRateScope: CacheRateScopePeriod, CacheRatePeriodHours: 999}},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "cache rate period hours must be between",
		},
		{
			name:         "cache rate offset above 100",
			monitors:     []Monitor{{Name: "Pro", Group: "default", Model: "gpt-5", CacheRateOffset: 100.5}},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "cache rate offset must be between",
		},
		{
			name:         "cache rate offset NaN",
			monitors:     []Monitor{{Name: "Pro", Group: "default", Model: "gpt-5", CacheRateOffset: math.NaN()}},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "cache rate offset must be between",
		},
		{
			name:         "unsupported embedding probe model",
			monitors:     []Monitor{{Name: "Embed", Group: "default", Model: "text-embedding-3-large"}},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "does not support streaming health probes",
		},
		{
			name:         "unsupported image probe model",
			monitors:     []Monitor{{Name: "Img", Group: "default", Model: "dall-e-3"}},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "does not support streaming health probes",
		},
		{
			name:         "invalid probe endpoint type",
			monitors:     []Monitor{{Name: "Pro", Group: "default", Model: "gpt-5", ProbeEndpointType: "invalid-proto"}},
			groupExists:  allowAll,
			modelInGroup: allowAllPairs,
			wantMessage:  "probe endpoint type must be one of",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := ValidateMonitors(testCase.monitors, testCase.groupExists, testCase.modelInGroup)
			require.Error(t, err)
			assert.Contains(t, err.Error(), testCase.wantMessage)
		})
	}
}

func TestValidateMonitorsEnforcesMaxCount(t *testing.T) {
	monitors := make([]Monitor, 0, MaxMonitors+1)
	for index := 0; index <= MaxMonitors; index++ {
		monitors = append(monitors, Monitor{
			Name:  "Monitor",
			Group: fmt.Sprintf("group-%d", index),
			Model: "gpt-5",
		})
	}

	_, err := ValidateMonitors(monitors, allowAll, allowAllPairs)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "at most")
}

func TestRegistryKeepsLastGoodSnapshotWhenParseFails(t *testing.T) {
	resetMonitorRegistry()
	t.Cleanup(resetMonitorRegistry)

	saved := config.GlobalConfig.ExportAllConfigs()
	t.Cleanup(func() {
		_ = config.GlobalConfig.LoadFromDB(saved)
	})

	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"channel_monitoring_setting.monitors": `[{"id":"keep","name":"Pro","group":"default","model":"gpt-5","enabled":true}]`,
	}))
	got := Monitors()
	require.Len(t, got, 1)
	assert.Equal(t, "keep", got[0].Id)

	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"channel_monitoring_setting.monitors": `[{"name":`,
	}))
	got = Monitors()
	require.Len(t, got, 1)
	assert.Equal(t, "keep", got[0].Id, "a malformed option must not wipe the last valid monitor list")
}

func resetMonitorRegistry() {
	monitorRegistry.mu.Lock()
	monitorRegistry.raw = ""
	monitorRegistry.monitors = nil
	monitorRegistry.byGroup = nil
	monitorRegistry.mu.Unlock()
}

func TestValidateMonitorsAllowsSameProbeModelAcrossGroups(t *testing.T) {
	normalized, err := ValidateMonitors([]Monitor{
		{Name: "Default", Group: "default", Model: "gpt-5"},
		{Name: "VIP", Group: "vip", Model: "gpt-5"},
	}, allowAll, allowAllPairs)
	require.NoError(t, err)
	assert.Len(t, normalized, 2)
}

func TestValidateMonitorsWithExistingAllowsLegacyDuplicateCleanupAndRegeneratesIdOnGroupChange(t *testing.T) {
	legacy := []Monitor{
		{Id: "m1", Name: "Legacy 1", Group: "default", Model: "gpt-5", Enabled: true},
		{Id: "m2", Name: "Legacy 2", Group: "default", Model: "claude-sonnet-4", Enabled: true},
		{Id: "m3", Name: "Legacy 3", Group: "default", Model: "gemini-2.5-pro", Enabled: true},
		{Id: "m4", Name: "VIP", Group: "vip", Model: "gpt-5", Enabled: true},
	}

	// Deleting one of 3 legacy duplicate rows (leaving 2 existing rows in "default") must succeed.
	reduced, err := ValidateMonitorsWithExisting([]Monitor{
		legacy[0],
		legacy[1],
		legacy[3],
	}, legacy, allowAll, allowAllPairs)
	require.NoError(t, err)
	require.Len(t, reduced, 3)
	assert.Equal(t, "m1", reduced[0].Id)
	assert.Equal(t, "m2", reduced[1].Id)

	// Adding a brand-new duplicate for "default" must still be rejected.
	_, err = ValidateMonitorsWithExisting([]Monitor{
		legacy[0],
		{Name: "New Dup", Group: "default", Model: "gpt-5", Enabled: true},
	}, legacy, allowAll, allowAllPairs)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicated monitor for group")

	// Editing an existing monitor to switch its group must regenerate its ID so old history does not bleed across groups.
	switched, err := ValidateMonitorsWithExisting([]Monitor{
		{Id: "m4", Name: "Switched", Group: "pro", Model: "gpt-5", Enabled: true},
	}, legacy, allowAll, allowAllPairs)
	require.NoError(t, err)
	require.Len(t, switched, 1)
	assert.NotEqual(t, "m4", switched[0].Id)
	assert.NotEmpty(t, switched[0].Id)

	// Switching m4 into an already occupied group "default" must be rejected.
	_, err = ValidateMonitorsWithExisting([]Monitor{
		legacy[0],
		{Id: "m4", Name: "Moved Into Default", Group: "default", Model: "gpt-5", Enabled: true},
	}, legacy, allowAll, allowAllPairs)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicated monitor for group")
}

func TestValidateMonitorsWithProbePolicyHandlesEndpointsAndLegacyUnsupportedModels(t *testing.T) {
	legacy := []Monitor{
		{Id: "m-legacy-embed", Name: "Legacy Embed", Group: "embed", Model: "text-embedding-3-small", Enabled: true},
		{Id: "m-chat", Name: "Chat", Group: "default", Model: "gpt-5", Enabled: true},
	}

	// Keeping an existing legacy monitor with an unchanged unsupported model must not deadlock edits to other monitors.
	normalized, err := ValidateMonitorsWithProbePolicy(
		[]Monitor{
			{Id: "m-legacy-embed", Name: "Legacy Embed Renamed", Group: "embed", Model: "text-embedding-3-small", Enabled: true},
			{Id: "m-chat", Name: "Chat", Group: "default", Model: "gpt-5", ProbeEndpointType: "auto", Enabled: true},
			{Name: "Claude", Group: "vip", Model: "claude-sonnet-4", ProbeEndpointType: ProbeEndpointAnthropic, Enabled: true},
		},
		legacy,
		allowAll,
		allowAllPairs,
		func(_ string, modelName string) bool { return modelName != "kling-v1" },
	)
	require.NoError(t, err)
	require.Len(t, normalized, 3)
	assert.Equal(t, ProbeEndpointAuto, normalized[1].ProbeEndpointType)
	assert.Equal(t, ProbeEndpointAnthropic, normalized[2].ProbeEndpointType)

	// Changing a monitor to a channel-unsupported model must be rejected.
	_, err = ValidateMonitorsWithProbePolicy(
		[]Monitor{
			{Id: "m-chat", Name: "Chat", Group: "default", Model: "kling-v1", Enabled: true},
		},
		legacy,
		allowAll,
		allowAllPairs,
		func(_ string, modelName string) bool { return modelName != "kling-v1" },
	)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not support streaming health probes")
}
