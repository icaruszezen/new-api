package channelmonitor

import (
	"sort"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/channel_monitoring_setting"
)

// statusCacheTTL 保护公开接口：状态页会被未登录访客高频轮询，
// 而底层数据最快也只需几秒刷新一次。
const statusCacheTTL = 5 * time.Second

var statusCache struct {
	mu        sync.Mutex
	view      StatusView
	expiresAt time.Time
}

// Status 组装公开状态页数据。
func Status() (StatusView, error) {
	setting := channel_monitoring_setting.GetSetting()
	now := time.Now().Unix()
	windowStartTs := trendWindowStartTs(now, setting.SampleWindowSeconds, setting.BeatLimit)
	if !setting.Enabled {
		// The shape stays identical when disabled so clients never have to
		// special-case missing rendering parameters.
		return StatusView{
			Enabled:             false,
			ShowCacheRate:       setting.ShowCacheRate,
			SampleWindowSeconds: setting.SampleWindowSeconds,
			BeatLimit:           setting.BeatLimit,
			WindowStartTs:       windowStartTs,
			Monitors:            []MonitorView{},
		}, nil
	}

	statusCache.mu.Lock()
	defer statusCache.mu.Unlock()
	if time.Now().Before(statusCache.expiresAt) {
		return statusCache.view, nil
	}

	view, err := buildStatusView(setting, now)
	if err != nil {
		return StatusView{}, err
	}
	statusCache.view = view
	statusCache.expiresAt = time.Now().Add(statusCacheTTL)
	return view, nil
}

// InvalidateStatusCache 在监控配置变更或重置后立即让公开接口反映新配置。
func InvalidateStatusCache() {
	statusCache.mu.Lock()
	statusCache.expiresAt = time.Time{}
	statusCache.mu.Unlock()
}

func trendWindowStartTs(now int64, sampleWindowSeconds int, beatLimit int) int64 {
	windowSec := int64(sampleWindowSeconds)
	if windowSec <= 0 {
		windowSec = channel_monitoring_setting.DefaultSampleWindowSeconds
	}
	slots := int64(beatLimit)
	if slots <= 0 {
		slots = channel_monitoring_setting.DefaultBeatLimit
	}
	currentBucket := bucketStart(now, windowSec)
	return currentBucket - (slots-1)*windowSec
}

func buildStatusView(setting channel_monitoring_setting.ChannelMonitoringSetting, now int64) (StatusView, error) {
	monitors := EnabledMonitors()
	windowStartTs := trendWindowStartTs(now, setting.SampleWindowSeconds, setting.BeatLimit)
	view := StatusView{
		Enabled:             true,
		ShowCacheRate:       setting.ShowCacheRate,
		SampleWindowSeconds: setting.SampleWindowSeconds,
		BeatLimit:           setting.BeatLimit,
		WindowStartTs:       windowStartTs,
		Monitors:            make([]MonitorView, 0, len(monitors)),
	}
	if len(monitors) == 0 {
		return view, nil
	}

	monitorIds := make([]string, 0, len(monitors))
	for _, monitor := range monitors {
		monitorIds = append(monitorIds, monitor.Id)
	}

	// 与 flushCompletedBuckets（按桶取 persistMu.Lock）同步，防止热桶快照与查库之间发生本地刷盘双计。
	persistMu.RLock()
	defer persistMu.RUnlock()

	states, err := model.GetChannelMonitorStates(monitorIds)
	if err != nil {
		return StatusView{}, err
	}
	stateById := make(map[string]model.ChannelMonitorState, len(states))
	for _, state := range states {
		stateById[state.MonitorId] = state
	}

	hot := collectHotBeats(now, setting.SampleWindowSeconds)

	historyById, err := loadHistoryStats(monitors, setting, now)
	if err != nil {
		return StatusView{}, err
	}

	for _, monitor := range monitors {
		beats, err := loadBeats(monitor.Id, windowStartTs, setting.SampleWindowSeconds, setting.BeatLimit, hot[monitor.Id])
		if err != nil {
			return StatusView{}, err
		}

		var cacheRate *float64
		if setting.ShowCacheRate {
			cacheRate, err = resolveMonitorCacheRate(
				monitor,
				setting,
				now,
				stateById[monitor.Id],
				historyById[monitor.Id],
				hot[monitor.Id],
			)
			if err != nil {
				return StatusView{}, err
			}
		}

		view.Monitors = append(view.Monitors, MonitorView{
			Id:   monitor.Id,
			Name: monitor.Name,
			// Monitors saved without an explicit icon fall back to the provider
			// derived from the probe model name, so the card always shows a logo.
			Icon:      resolveIcon(monitor),
			Status:    latestStatus(beats),
			AvgTtftMs: averageTtft(beats, 0),
			Uptime: resolveMonitorUptime(
				monitor,
				beats,
				historyById[monitor.Id],
				hot[monitor.Id],
			),
			CacheRate: cacheRate,
			Beats:     beats,
		})
	}

	return view, nil
}

// loadHistoryStats 批量加载需要保留期小时汇总的监控项（成功率 all 或缓存率 all）。
func loadHistoryStats(monitors []Monitor, setting channel_monitoring_setting.ChannelMonitoringSetting, now int64) (map[string]model.ChannelMonitorUptime, error) {
	historyIds := make([]string, 0, len(monitors))
	for _, monitor := range monitors {
		needsUptimeHistory := uptimeScopeOf(monitor) == UptimeScopeAll
		needsCacheHistory := setting.ShowCacheRate && cacheRateScopeOf(monitor) == CacheRateScopeAll
		if needsUptimeHistory || needsCacheHistory {
			historyIds = append(historyIds, monitor.Id)
		}
	}
	if len(historyIds) == 0 {
		return nil, nil
	}
	statRetentionDays := setting.StatRetentionDays
	if statRetentionDays < channel_monitoring_setting.MinStatRetentionDays {
		statRetentionDays = channel_monitoring_setting.DefaultStatRetentionDays
	}
	sinceHourTs := now - int64(statRetentionDays)*24*hourSeconds
	rows, err := model.GetChannelMonitorUptimes(historyIds, sinceHourTs)
	if err != nil {
		return nil, err
	}
	historyById := make(map[string]model.ChannelMonitorUptime, len(rows))
	for _, row := range rows {
		historyById[row.MonitorId] = row
	}
	return historyById, nil
}

func resolveMonitorCacheRate(
	monitor Monitor,
	setting channel_monitoring_setting.ChannelMonitoringSetting,
	now int64,
	state model.ChannelMonitorState,
	history model.ChannelMonitorUptime,
	hot []BeatView,
) (*float64, error) {
	var totals model.ChannelMonitorCacheTotals
	var hotSinceTs int64

	if cacheRateScopeOf(monitor) == CacheRateScopePeriod {
		maxHours := setting.StatRetentionDays * 24
		periodHours := cacheRatePeriodHoursOf(monitor, maxHours)
		sinceTs := now - int64(periodHours)*hourSeconds

		if periodHours <= setting.BeatRetentionHours {
			sinceBucket := bucketStart(sinceTs, int64(setting.SampleWindowSeconds))
			dbTotals, err := model.GetChannelMonitorBeatCacheTotals(monitor.Id, sinceBucket)
			if err != nil {
				return nil, err
			}
			totals = dbTotals
			hotSinceTs = sinceBucket
		} else {
			sinceHour := sinceTs - (sinceTs % hourSeconds)
			rows, err := model.GetChannelMonitorStatCacheTotals([]string{monitor.Id}, sinceHour)
			if err != nil {
				return nil, err
			}
			if len(rows) > 0 {
				totals = rows[0]
			}
			hotSinceTs = sinceHour
		}
	} else {
		totals = model.ChannelMonitorCacheTotals{
			MonitorId:             monitor.Id,
			CacheInputTokens:      history.CacheInputTokens,
			CacheHitTokens:        history.CacheHitTokens,
			CachedOnlyInputTokens: history.CachedOnlyInputTokens,
			CachedOnlyHitTokens:   history.CachedOnlyHitTokens,
		}
	}

	for _, beat := range hot {
		if hotSinceTs > 0 && beat.Ts < hotSinceTs {
			continue
		}
		hotCacheTs := beat.CacheFirstSampleTs
		if hotCacheTs <= 0 {
			hotCacheTs = beat.CacheLastSampleTs
		}
		if hotCacheTs <= 0 {
			hotCacheTs = beat.Ts
		}
		if state.CacheResetAt > 0 && hotCacheTs <= state.CacheResetAt {
			continue
		}
		totals.CacheInputTokens += beat.CacheInputTokens
		totals.CacheHitTokens += beat.CacheHitTokens
		totals.CachedOnlyInputTokens += beat.CachedOnlyInputTokens
		totals.CachedOnlyHitTokens += beat.CachedOnlyHitTokens
	}

	if setting.CacheRateExcludeUncached {
		return computeDisplayCacheRate(totals.CachedOnlyHitTokens, totals.CachedOnlyInputTokens, monitor.CacheRateOffset), nil
	}
	return computeDisplayCacheRate(totals.CacheHitTokens, totals.CacheInputTokens, monitor.CacheRateOffset), nil
}

// computeDisplayCacheRate 计算对外展示的缓存率：
// 无样本返回 nil；有样本但原始 0% 不叠加正偏移；其余叠加偏移并截断在 [0, 100]。
func computeDisplayCacheRate(hitTokens int64, inputTokens int64, offset float64) *float64 {
	if inputTokens <= 0 {
		return nil
	}
	if hitTokens < 0 {
		hitTokens = 0
	}
	if hitTokens > inputTokens {
		hitTokens = inputTokens
	}
	raw := float64(hitTokens) / float64(inputTokens) * 100
	if raw == 0 {
		zero := 0.0
		return &zero
	}
	adjusted := raw + offset
	if adjusted < 0 {
		adjusted = 0
	}
	if adjusted > 100 {
		adjusted = 100
	}
	return &adjusted
}

// loadBeats 合并最近 4 小时时间窗内已落库的 beat 与内存热桶，按 5 分钟槽对齐并升序返回。
// 对升级前遗留的 20 秒粒度历史 beat 自动按 300 秒桶重聚合，确保升级后 4 小时趋势条立即可读。
func loadBeats(monitorId string, windowStartTs int64, sampleWindowSeconds int, limit int, pending []BeatView) ([]BeatView, error) {
	rows, err := model.GetChannelMonitorBeatsSince(monitorId, windowStartTs)
	if err != nil {
		return nil, err
	}

	windowSec := int64(sampleWindowSeconds)
	if windowSec <= 0 {
		windowSec = channel_monitoring_setting.DefaultSampleWindowSeconds
	}
	byBucket := make(map[int64]*BeatView, len(rows)+len(pending))
	addIntoBucket := func(beat BeatView) {
		slotTs := bucketStart(beat.Ts, windowSec)
		if slotTs < windowStartTs {
			return
		}
		beat.Ts = slotTs
		existing, ok := byBucket[slotTs]
		if !ok {
			copyBeat := beat
			copyBeat.Status = resolveBeatStatus(copyBeat)
			copyBeat.SuccessRate = beatSuccessRatePtr(copyBeat)
			byBucket[slotTs] = &copyBeat
			return
		}
		mergeBeatView(existing, beat)
	}

	for _, row := range rows {
		addIntoBucket(beatViewFromRow(row))
	}
	for _, beat := range pending {
		if beat.Ts >= windowStartTs {
			addIntoBucket(beat)
		}
	}

	beats := make([]BeatView, 0, len(byBucket))
	for _, beat := range byBucket {
		beats = append(beats, *beat)
	}
	sort.SliceStable(beats, func(i, j int) bool { return beats[i].Ts < beats[j].Ts })
	if len(beats) > limit {
		beats = beats[len(beats)-limit:]
	}
	return beats, nil
}

func normalizeBeatViewCounts(beat *BeatView) {
	if beat.RequestTotal > 0 {
		return
	}
	switch beat.Status {
	case model.ChannelMonitorStatusUp:
		beat.RequestTotal = 1
		beat.RequestUp = 1
	case model.ChannelMonitorStatusSlow:
		beat.RequestTotal = 1
		beat.RequestSlow = 1
	case model.ChannelMonitorStatusDown:
		beat.RequestTotal = 1
		beat.RequestDown = 1
	}
}

func mergeBeatView(dst *BeatView, src BeatView) {
	normalizeBeatViewCounts(dst)
	normalizeBeatViewCounts(&src)
	if dst.TtftCount == 0 && dst.TtftMs > 0 {
		dst.TtftSumMs = int64(dst.TtftMs)
		dst.TtftCount = 1
	}
	if src.TtftCount == 0 && src.TtftMs > 0 {
		src.TtftSumMs = int64(src.TtftMs)
		src.TtftCount = 1
	}

	dst.RequestTotal += src.RequestTotal
	dst.RequestUp += src.RequestUp
	dst.RequestSlow += src.RequestSlow
	dst.RequestDown += src.RequestDown
	dst.TtftSumMs += src.TtftSumMs
	dst.TtftCount += src.TtftCount
	dst.CacheInputTokens += src.CacheInputTokens
	dst.CacheHitTokens += src.CacheHitTokens
	dst.CachedOnlyInputTokens += src.CachedOnlyInputTokens
	dst.CachedOnlyHitTokens += src.CachedOnlyHitTokens
	if src.TtftMs > 0 && (dst.TtftMs <= 0 || src.TtftMs < dst.TtftMs) {
		dst.TtftMs = src.TtftMs
	}
	dst.Status = resolveBeatStatus(*dst)
	dst.SuccessRate = beatSuccessRatePtr(*dst)
}

// collectHotBeats 快照内存中的采样桶，让状态页无需等到下一次刷盘就能看到最新一格。
func collectHotBeats(now int64, sampleWindowSeconds int) map[string][]BeatView {
	currentBucket := bucketStart(now, int64(sampleWindowSeconds))
	pending := make(map[string][]BeatView)
	hotBeats.Range(func(key, value any) bool {
		k := key.(beatKey)
		beat := value.(*hotBeat)
		view, ok := beat.view(k.bucketTs)
		if !ok {
			return true
		}
		// 当前进行中的桶也纳入展示，它的统计值随后续请求实时更新，属于预期行为。
		if k.bucketTs > currentBucket {
			return true
		}
		pending[k.monitorId] = append(pending[k.monitorId], view)
		return true
	})
	return pending
}

func resolveIcon(monitor Monitor) string {
	if monitor.Icon != "" {
		return monitor.Icon
	}
	return model.ResolveModelIconKey(monitor.Model)
}

func latestStatus(beats []BeatView) string {
	if len(beats) == 0 {
		return MonitorStatusUnknown
	}
	switch resolveBeatStatus(beats[len(beats)-1]) {
	case model.ChannelMonitorStatusUp:
		return MonitorStatusUp
	case model.ChannelMonitorStatusSlow:
		return MonitorStatusDegraded
	case model.ChannelMonitorStatusDown:
		return MonitorStatusDown
	default:
		return MonitorStatusUnknown
	}
}

// resolveBeatStatus 仅按窗口成功率判定该格状态，保证颜色、成功率与状态文案一致：
// >= 98% 为 up（正常）；(0%, 98%) 为 slow（降级）；0% 为 down（异常）；无样本为 0。
// 慢响应计入可用成功数，不再单独触发降级。
func resolveBeatStatus(beat BeatView) int {
	if beat.RequestTotal > 0 {
		return model.ResolveChannelMonitorBeatStatus(beat.RequestUp+beat.RequestSlow, beat.RequestTotal)
	}
	if beat.SuccessRate != nil {
		rate := *beat.SuccessRate
		switch {
		case rate <= 0:
			return model.ChannelMonitorStatusDown
		case rate >= model.ChannelMonitorNormalRateThresholdPercent:
			return model.ChannelMonitorStatusUp
		default:
			return model.ChannelMonitorStatusSlow
		}
	}
	switch beat.Status {
	case model.ChannelMonitorStatusUp, model.ChannelMonitorStatusSlow:
		return model.ChannelMonitorStatusUp
	case model.ChannelMonitorStatusDown:
		return model.ChannelMonitorStatusDown
	default:
		return 0
	}
}

func beatSuccessRatePtr(beat BeatView) *float64 {
	available, total := beatRequestCounts(beat)
	return uptimePercent(available, total)
}

// averageTtft 是「首字」指标：sinceTs 之后全部成功请求的 TTFT 均值。
// sinceTs <= 0 时不过滤。优先用窗口累计；旧 beat 没有累计时回退到代表样本的 ttft_ms。
func averageTtft(beats []BeatView, sinceTs int64) int {
	sum := int64(0)
	count := int64(0)
	for _, beat := range beats {
		if sinceTs > 0 && beat.Ts < sinceTs {
			continue
		}
		if beat.TtftCount > 0 {
			sum += beat.TtftSumMs
			count += beat.TtftCount
			continue
		}
		if beat.TtftMs > 0 {
			sum += int64(beat.TtftMs)
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return int(sum / count)
}

// resolveMonitorUptime 按监控项口径选择成功率样本：recent 用最近 4 小时（48 格 × 5 分钟）计入的请求，
// all 用保留期内小时汇总加上尚未刷盘的热桶。
func resolveMonitorUptime(monitor Monitor, recentBeats []BeatView, history model.ChannelMonitorUptime, hot []BeatView) *float64 {
	if uptimeScopeOf(monitor) == UptimeScopeAll {
		return uptimeFromHistory(history, hot)
	}
	return uptimeFromBeats(recentBeats)
}

func uptimeFromHistory(history model.ChannelMonitorUptime, hot []BeatView) *float64 {
	available := history.UpCount + history.SlowCount
	total := history.Total
	for _, beat := range hot {
		beatAvailable, beatTotal := beatRequestCounts(beat)
		available += beatAvailable
		total += beatTotal
	}
	return uptimePercent(available, total)
}

// uptimeFromBeats 用趋势窗内计入的全部请求算成功率。慢响应仍算成功。
// 无请求计数的旧 beat 按该格 status 视为 1 次请求。
func uptimeFromBeats(beats []BeatView) *float64 {
	total := int64(0)
	available := int64(0)
	for _, beat := range beats {
		beatAvailable, beatTotal := beatRequestCounts(beat)
		available += beatAvailable
		total += beatTotal
	}
	return uptimePercent(available, total)
}

func beatViewFromRow(row model.ChannelMonitorBeat) BeatView {
	beat := BeatView{
		Ts:                    row.BucketTs,
		Status:                row.Status,
		TtftMs:                row.TtftMs,
		RequestTotal:          row.RequestTotal,
		RequestUp:             row.RequestUp,
		RequestSlow:           row.RequestSlow,
		RequestDown:           row.RequestDown,
		TtftSumMs:             row.TtftSumMs,
		TtftCount:             row.TtftCount,
		CacheInputTokens:      row.CacheInputTokens,
		CacheHitTokens:        row.CacheHitTokens,
		CachedOnlyInputTokens: row.CachedOnlyInputTokens,
		CachedOnlyHitTokens:   row.CachedOnlyHitTokens,
	}
	beat.Status = resolveBeatStatus(beat)
	beat.SuccessRate = beatSuccessRatePtr(beat)
	return beat
}

func beatRequestCounts(beat BeatView) (available int64, total int64) {
	if beat.RequestTotal > 0 {
		return beat.RequestUp + beat.RequestSlow, beat.RequestTotal
	}
	switch beat.Status {
	case model.ChannelMonitorStatusUp, model.ChannelMonitorStatusSlow:
		return 1, 1
	case model.ChannelMonitorStatusDown:
		return 0, 1
	default:
		return 0, 0
	}
}

func uptimePercent(available int64, total int64) *float64 {
	if total == 0 {
		return nil
	}
	value := float64(available) / float64(total) * 100
	return &value
}
