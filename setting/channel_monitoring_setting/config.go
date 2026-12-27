package channel_monitoring_setting

import "github.com/QuantumNous/new-api/setting/config"

// ChannelMonitoringSetting 控制对外渠道监控状态页的采集与展示行为。
// Monitors 为管理员配置的监控项 JSON 数组，其结构与校验在 pkg/channelmonitor 中定义。
type ChannelMonitoringSetting struct {
	Enabled                  bool   `json:"enabled"`
	ShowCacheRate            bool   `json:"show_cache_rate"`
	CacheRateExcludeUncached bool   `json:"cache_rate_exclude_uncached"`
	Monitors                 string `json:"monitors"`
	ProbeIntervalSeconds     int    `json:"probe_interval_seconds"`
	SampleWindowSeconds      int    `json:"sample_window_seconds"`
	SlowThresholdMs          int    `json:"slow_threshold_ms"`
	BeatLimit                int    `json:"beat_limit"`
	BeatRetentionHours       int    `json:"beat_retention_hours"`
	StatRetentionDays        int    `json:"stat_retention_days"`
}

const (
	EnabledOptionKey                  = "channel_monitoring_setting.enabled"
	ShowCacheRateOptionKey            = "channel_monitoring_setting.show_cache_rate"
	CacheRateExcludeUncachedOptionKey = "channel_monitoring_setting.cache_rate_exclude_uncached"
	MonitorsOptionKey                 = "channel_monitoring_setting.monitors"

	DefaultProbeIntervalSeconds = 300
	MinProbeIntervalSeconds     = 60
	MaxProbeIntervalSeconds     = 3600

	// ProbeCheckIntervalSeconds 控制定时任务的巡检粒度，确保 5 分钟空闲窗口被及时覆盖。
	ProbeCheckIntervalSeconds = 60
	// ProbeGraceSeconds 是每个 5 分钟窗口开启后的用户流量优先缓冲期：
	// 满 60 秒仍无真实流式请求时主动发最小 token 探活，兼顾活跃分组零探活、
	// 最新一格尽快填色以及留足约 3–4 分钟的重试与慢响应余量。
	ProbeGraceSeconds = 60

	// 趋势条固定展示最近 1 小时（12 格 × 5 分钟）。
	DefaultSampleWindowSeconds = 300
	DefaultBeatLimit           = 12

	DefaultSlowThresholdMs = 60000
	MinSlowThresholdMs     = 1000

	DefaultBeatRetentionHours = 24
	MinBeatRetentionHours     = 1

	DefaultStatRetentionDays = 7
	MinStatRetentionDays     = 1
)

var channelMonitoringSetting = ChannelMonitoringSetting{
	Enabled:                  false,
	ShowCacheRate:            false,
	CacheRateExcludeUncached: false,
	Monitors:                 "[]",
	ProbeIntervalSeconds:     DefaultProbeIntervalSeconds,
	SampleWindowSeconds:      DefaultSampleWindowSeconds,
	SlowThresholdMs:          DefaultSlowThresholdMs,
	BeatLimit:                DefaultBeatLimit,
	BeatRetentionHours:       DefaultBeatRetentionHours,
	StatRetentionDays:        DefaultStatRetentionDays,
}

func init() {
	config.GlobalConfig.Register("channel_monitoring_setting", &channelMonitoringSetting)
}

// GetSetting 返回一份已归一化的配置副本，调用方无需再做边界检查。
func GetSetting() ChannelMonitoringSetting {
	s := channelMonitoringSetting
	s.ProbeIntervalSeconds = clamp(s.ProbeIntervalSeconds, MinProbeIntervalSeconds, MaxProbeIntervalSeconds, DefaultProbeIntervalSeconds)
	s.SampleWindowSeconds = DefaultSampleWindowSeconds
	if s.SlowThresholdMs < MinSlowThresholdMs {
		s.SlowThresholdMs = DefaultSlowThresholdMs
	}
	s.BeatLimit = DefaultBeatLimit
	if s.BeatRetentionHours < MinBeatRetentionHours {
		s.BeatRetentionHours = DefaultBeatRetentionHours
	}
	if s.StatRetentionDays < MinStatRetentionDays {
		s.StatRetentionDays = DefaultStatRetentionDays
	}
	if s.Monitors == "" {
		s.Monitors = "[]"
	}
	return s
}

// IsEnabled 供公开接口与前端开关读取，避免调用方为了一个布尔值归一化整份配置。
func IsEnabled() bool {
	return channelMonitoringSetting.Enabled
}

// ShowCacheRate 控制公开状态页是否展示渠道缓存率。
func ShowCacheRate() bool {
	return channelMonitoringSetting.ShowCacheRate
}

// CacheRateExcludeUncached 控制缓存率计算时是否排除无缓存的请求记录。
func CacheRateExcludeUncached() bool {
	return channelMonitoringSetting.CacheRateExcludeUncached
}

// MaxCacheRatePeriodHours 返回单监控项「周期内缓存率」允许配置的最大小时数。
func MaxCacheRatePeriodHours() int {
	return GetSetting().StatRetentionDays * 24
}

// RawMonitors 返回未解析的监控项 JSON，供注册表判断配置是否变化。
func RawMonitors() string {
	if channelMonitoringSetting.Monitors == "" {
		return "[]"
	}
	return channelMonitoringSetting.Monitors
}

func clamp(value int, minValue int, maxValue int, fallback int) int {
	if value < minValue || value > maxValue {
		return fallback
	}
	return value
}
