package channelmonitor

import "github.com/QuantumNous/new-api/constant"

// Monitor 是管理员配置的一条监控项：监控一个分组下的全部模型请求；
// Model 仅用于该分组空闲无请求时发送最小 token 探活请求以及默认图标推导。
// Group、Model 与 ProbeEndpointType 属于内部信息，公开接口不会返回。
type Monitor struct {
	Id      string `json:"id"`
	Name    string `json:"name"`
	Group   string `json:"group"`
	Model   string `json:"model"`
	Icon    string `json:"icon,omitempty"`
	Enabled bool   `json:"enabled"`
	Sort    int    `json:"sort"`
	// ProbeEndpointType 可选，指定空闲主动探活使用的入口协议端点；空值表示按模型与渠道自动推导。
	ProbeEndpointType string `json:"probe_endpoint_type,omitempty"`
	// UptimeScope 决定公开卡片成功率的样本范围。空值按 recent（最近 4 小时）处理。
	UptimeScope string `json:"uptime_scope,omitempty"`
	// CacheRateScope 决定公开卡片缓存率的统计范围。空值按 all（保留期全部小时汇总）处理。
	CacheRateScope string `json:"cache_rate_scope,omitempty"`
	// CacheRatePeriodHours 仅在 CacheRateScope == period 时生效，按最近 N 小时滚动统计。
	CacheRatePeriodHours int `json:"cache_rate_period_hours,omitempty"`
	// CacheRateOffset 仅用于对外状态页的缓存率展示纠正（百分比加减偏移，-100 ~ 100）。
	CacheRateOffset float64 `json:"cache_rate_offset,omitempty"`
}

// CacheStats 是单次真实用户成功流式请求的归一化缓存 token 统计。
type CacheStats struct {
	InputTokens int64
	CacheTokens int64
}

// Sample 是一次被纳入监控的请求结果。TtftMs 只在流式首字已产生时有效。
type Sample struct {
	MonitorId             string
	Status                int
	TtftMs                int
	HasTtft               bool
	ChannelId             int
	Source                int
	CacheInputTokens      int64
	CacheHitTokens        int64
	CachedOnlyInputTokens int64
	CachedOnlyHitTokens   int64
	// Timestamp 可选，缺省按 time.Now().Unix() 处理。
	Timestamp int64
}

// BeatView 是状态条上的一格（5 分钟窗口），ts 为采样窗口起始秒。
// 公开 JSON 仅暴露时间、状态与成功率，不暴露原始请求数与单格延迟。
type BeatView struct {
	Ts                    int64    `json:"ts"`
	Status                int      `json:"status"`
	SuccessRate           *float64 `json:"success_rate,omitempty"`
	TtftMs                int      `json:"-"`
	RequestTotal          int64    `json:"-"`
	RequestUp             int64    `json:"-"`
	RequestSlow           int64    `json:"-"`
	RequestDown           int64    `json:"-"`
	TtftSumMs             int64    `json:"-"`
	TtftCount             int64    `json:"-"`
	CacheInputTokens      int64    `json:"-"`
	CacheHitTokens        int64    `json:"-"`
	CachedOnlyInputTokens int64    `json:"-"`
	CachedOnlyHitTokens   int64    `json:"-"`
	FirstSampleTs         int64    `json:"-"`
	LastSampleTs          int64    `json:"-"`
	CacheFirstSampleTs    int64    `json:"-"`
	CacheLastSampleTs     int64    `json:"-"`
}

// MonitorView 是公开状态页的单卡片数据。
// 刻意不含 group、channel、probe model 与缓存率偏移量，避免向访客暴露内部配置。
type MonitorView struct {
	Id     string `json:"id"`
	Name   string `json:"name"`
	Icon   string `json:"icon"`
	Status string `json:"status"`
	// AvgTtftMs 是最近 4 小时（48 格 × 5 分钟）内全部成功流式请求的 TTFT 均值。
	AvgTtftMs int `json:"avg_ttft_ms"`
	// Uptime 无样本时为 nil，前端显示 "--"；全失败时为 0。
	Uptime *float64 `json:"uptime"`
	// CacheRate 仅在全局 ShowCacheRate 开启且有样本时有值；无样本或开关关闭时为 nil。
	CacheRate *float64   `json:"cache_rate,omitempty"`
	Beats     []BeatView `json:"beats"`
}

// StatusView 是 GET /api/channel-monitoring/status 的响应体。
// 底部趋势条固定为最近 4 小时（BeatLimit=48 格 × SampleWindowSeconds=300 秒），
// WindowStartTs 为最左侧第 1 格的起始秒，供前端按服务端时钟精确对齐空槽。
type StatusView struct {
	Enabled             bool          `json:"enabled"`
	ShowCacheRate       bool          `json:"show_cache_rate"`
	SampleWindowSeconds int           `json:"sample_window_seconds"`
	BeatLimit           int           `json:"beat_limit"`
	WindowStartTs       int64         `json:"window_start_ts"`
	Monitors            []MonitorView `json:"monitors"`
}

// 卡片状态，取最近一格有数据 beat 的状态。
const (
	MonitorStatusUnknown  = "unknown"
	MonitorStatusUp       = "up"
	MonitorStatusDegraded = "degraded"
	MonitorStatusDown     = "down"
)

// 成功率统计口径：recent 用最近 4 小时（48 格 × 5 分钟）计入的全部请求，all 用保留期内的小时汇总。
const (
	UptimeScopeRecent = "recent"
	UptimeScopeAll    = "all"
)

// 缓存率统计口径：all 用保留期内的小时汇总（默认），period 用自定义最近 N 小时滚动窗口。
const (
	CacheRateScopeAll           = "all"
	CacheRateScopePeriod        = "period"
	DefaultCacheRatePeriodHours = 24
	MinCacheRatePeriodHours     = 1
	MinCacheRateOffset          = -100.0
	MaxCacheRateOffset          = 100.0
)

// 主动探活可选的协议端点类型（空值表示自动推导）。
const (
	ProbeEndpointAuto           = ""
	ProbeEndpointOpenAI         = string(constant.EndpointTypeOpenAI)
	ProbeEndpointOpenAIResponse = string(constant.EndpointTypeOpenAIResponse)
	ProbeEndpointAnthropic      = string(constant.EndpointTypeAnthropic)
	ProbeEndpointGemini         = string(constant.EndpointTypeGemini)
)
