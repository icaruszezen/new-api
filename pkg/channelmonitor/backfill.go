package channelmonitor

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/channel_monitoring_setting"
)

const backfillLookbackHours = 24

var backfillInFlight sync.Map

type backfillLogOther struct {
	Frt                   float64 `json:"frt"`
	CacheTokens           int64   `json:"cache_tokens"`
	CacheWriteTokens      int64   `json:"cache_write_tokens"`
	CacheCreationTokens   int64   `json:"cache_creation_tokens"`
	CacheCreationTokens5m int64   `json:"cache_creation_tokens_5m"`
	CacheCreationTokens1h int64   `json:"cache_creation_tokens_1h"`
	InputTokensTotal      int64   `json:"input_tokens_total"`
	Claude                bool    `json:"claude"`
	UsageSemantic         string  `json:"usage_semantic"`
	StatusCode            int     `json:"status_code"`
	ErrorType             string  `json:"error_type"`
	ErrorCode             string  `json:"error_code"`
	AdminInfo             *struct {
		LocalCountTokens bool   `json:"local_count_tokens"`
		UsageBillingPath string `json:"usage_billing_path"`
	} `json:"admin_info"`
}

// TriggerBackfillAsync 异步为尚未初始化的启用监控项回填近 24 小时历史日志。
func TriggerBackfillAsync() {
	if model.DB == nil || !channel_monitoring_setting.IsEnabled() {
		return
	}
	monitors := EnabledMonitors()
	if len(monitors) == 0 {
		return
	}
	go func() {
		EnsureBackfilled(context.Background(), monitors)
	}()
}

// EnsureBackfilled 同步检查并回填未初始化的监控项，供定时任务和后台启动调用。
func EnsureBackfilled(ctx context.Context, monitors []Monitor) {
	if model.DB == nil || len(monitors) == 0 || !channel_monitoring_setting.IsEnabled() {
		return
	}
	monitorIds := make([]string, 0, len(monitors))
	for _, m := range monitors {
		if m.Id != "" {
			monitorIds = append(monitorIds, m.Id)
		}
	}
	if len(monitorIds) == 0 {
		return
	}
	states, err := model.GetChannelMonitorStates(monitorIds)
	if err != nil {
		common.SysError("failed to check channel monitor backfill state: " + err.Error())
		return
	}
	initialized := make(map[string]bool, len(states))
	for _, state := range states {
		if state.BackfilledAt > 0 || state.ResetAt > 0 || state.CacheResetAt > 0 {
			initialized[state.MonitorId] = true
		}
	}

	for _, monitor := range monitors {
		if ctx.Err() != nil {
			return
		}
		if monitor.Id == "" || initialized[monitor.Id] {
			continue
		}
		if err := BackfillMonitor(ctx, monitor); err != nil && ctx.Err() == nil {
			common.SysError("failed to backfill channel monitor " + monitor.Id + ": " + err.Error())
		}
	}
}

// BackfillMonitor 为单个尚未初始化的监控项从 LOG_DB 扫描近 24 小时流式日志并回填。
func BackfillMonitor(ctx context.Context, monitor Monitor) error {
	return backfillMonitorAt(ctx, monitor, time.Now().Unix())
}

func backfillMonitorAt(ctx context.Context, monitor Monitor, now int64) error {
	if model.DB == nil || monitor.Id == "" || monitor.Group == "" {
		return nil
	}
	if _, loaded := backfillInFlight.LoadOrStore(monitor.Id, struct{}{}); loaded {
		return nil
	}
	defer backfillInFlight.Delete(monitor.Id)

	states, err := model.GetChannelMonitorStates([]string{monitor.Id})
	if err != nil {
		return err
	}
	if len(states) > 0 && (states[0].BackfilledAt > 0 || states[0].ResetAt > 0 || states[0].CacheResetAt > 0) {
		return nil
	}

	setting := channel_monitoring_setting.GetSetting()
	windowSec := int64(setting.SampleWindowSeconds)
	currentBucket := bucketStart(now, windowSec)
	sinceTs := now - backfillLookbackHours*hourSeconds
	beatKeepSince := now - int64(setting.BeatRetentionHours)*hourSeconds

	type bucketAgg struct {
		beat         model.ChannelMonitorBeat
		hasRep       bool
		repSample    Sample
		lastSampleTs int64
	}
	completedBuckets := make(map[int64]*bucketAgg)
	completedHours := make(map[int64]*model.ChannelMonitorStat)
	var currentBucketSamples []Sample
	var lastCompletedSampleTs int64

	err = model.ScanGroupStreamLogsForMonitorBackfill(ctx, monitor.Group, sinceTs, now, func(entry model.ChannelMonitorBackfillLog) error {
		sample, ok := sampleFromBackfillLog(monitor.Id, entry)
		if !ok {
			return nil
		}
		bTs := bucketStart(entry.CreatedAt, windowSec)
		if bTs >= currentBucket {
			currentBucketSamples = append(currentBucketSamples, sample)
			return nil
		}

		if entry.CreatedAt > lastCompletedSampleTs {
			lastCompletedSampleTs = entry.CreatedAt
		}

		if bTs >= beatKeepSince {
			agg, exists := completedBuckets[bTs]
			if !exists {
				agg = &bucketAgg{
					beat: model.ChannelMonitorBeat{
						MonitorId: monitor.Id,
						BucketTs:  bTs,
						Source:    model.ChannelMonitorSourceUser,
					},
				}
				completedBuckets[bTs] = agg
			}
			agg.beat.RequestTotal++
			switch sample.Status {
			case model.ChannelMonitorStatusUp:
				agg.beat.RequestUp++
			case model.ChannelMonitorStatusSlow:
				agg.beat.RequestSlow++
			case model.ChannelMonitorStatusDown:
				agg.beat.RequestDown++
			}
			if sample.HasTtft && sample.TtftMs > 0 {
				agg.beat.TtftSumMs += int64(sample.TtftMs)
				agg.beat.TtftCount++
			}
			agg.beat.CacheInputTokens += sample.CacheInputTokens
			agg.beat.CacheHitTokens += sample.CacheHitTokens
			agg.beat.CachedOnlyInputTokens += sample.CachedOnlyInputTokens
			agg.beat.CachedOnlyHitTokens += sample.CachedOnlyHitTokens
			if !agg.hasRep || preferSample(sample, agg.repSample) {
				agg.repSample = sample
				agg.hasRep = true
				agg.beat.Status = sample.Status
				agg.beat.TtftMs = sample.TtftMs
				agg.beat.ChannelId = sample.ChannelId
			}
			if entry.CreatedAt > agg.lastSampleTs {
				agg.lastSampleTs = entry.CreatedAt
			}
		}

		hTs := bTs - (bTs % hourSeconds)
		stat, exists := completedHours[hTs]
		if !exists {
			stat = &model.ChannelMonitorStat{
				MonitorId: monitor.Id,
				HourTs:    hTs,
			}
			completedHours[hTs] = stat
		}
		stat.Total++
		switch sample.Status {
		case model.ChannelMonitorStatusUp:
			stat.UpCount++
		case model.ChannelMonitorStatusSlow:
			stat.SlowCount++
		case model.ChannelMonitorStatusDown:
			stat.DownCount++
		}
		if sample.HasTtft && sample.TtftMs > 0 {
			stat.TtftSumMs += int64(sample.TtftMs)
			stat.TtftCount++
		}
		stat.CacheInputTokens += sample.CacheInputTokens
		stat.CacheHitTokens += sample.CacheHitTokens
		stat.CachedOnlyInputTokens += sample.CachedOnlyInputTokens
		stat.CachedOnlyHitTokens += sample.CachedOnlyHitTokens
		return nil
	})
	if err != nil {
		return err
	}

	beats := make([]model.ChannelMonitorBeat, 0, len(completedBuckets))
	for _, agg := range completedBuckets {
		beats = append(beats, agg.beat)
	}
	sort.Slice(beats, func(i, j int) bool { return beats[i].BucketTs < beats[j].BucketTs })

	stats := make([]model.ChannelMonitorStat, 0, len(completedHours))
	for _, stat := range completedHours {
		stats = append(stats, *stat)
	}
	sort.Slice(stats, func(i, j int) bool { return stats[i].HourTs < stats[j].HourTs })

	persistMu.Lock()
	defer persistMu.Unlock()

	applied, err := model.ApplyChannelMonitorBackfill(monitor.Id, beats, stats, lastCompletedSampleTs, currentBucket, now)
	if err != nil {
		return err
	}
	if !applied {
		return nil
	}

	if len(currentBucketSamples) > 0 {
		key := beatKey{monitorId: monitor.Id, bucketTs: currentBucket}
		actual, _ := hotBeats.LoadOrStore(key, &hotBeat{})
		beat := actual.(*hotBeat)

		beat.mu.Lock()
		liveCutoff := beat.firstSampleTs
		beat.mu.Unlock()

		for _, sample := range currentBucketSamples {
			if liveCutoff > 0 && sample.Timestamp >= liveCutoff {
				continue
			}
			beat.offer(sample)
		}
	}

	InvalidateStatusCache()
	return nil
}

func sampleFromBackfillLog(monitorId string, entry model.ChannelMonitorBackfillLog) (Sample, bool) {
	var other backfillLogOther
	if strings.TrimSpace(entry.Other) != "" {
		_ = common.UnmarshalJsonStr(entry.Other, &other)
	}

	if entry.Type == model.LogTypeError {
		if ShouldIgnoreErrorLog(other.StatusCode, other.ErrorType, other.ErrorCode, entry.Content) {
			return Sample{}, false
		}
		return Sample{
			MonitorId: monitorId,
			Status:    model.ChannelMonitorStatusDown,
			ChannelId: entry.ChannelId,
			Source:    model.ChannelMonitorSourceUser,
			Timestamp: entry.CreatedAt,
		}, true
	}

	if entry.Type != model.LogTypeConsume {
		return Sample{}, false
	}

	ttftMs := int(other.Frt)
	hasTtft := ttftMs > 0
	if ttftMs < 0 {
		ttftMs = 0
	}

	var cacheStats *CacheStats
	if !isEstimatedBackfillLog(entry.Content, other) {
		cacheStats = extractBackfillCacheStats(entry.PromptTokens, other)
	}
	cacheInput, cacheHit, cachedOnlyInput, cachedOnlyHit := normalizeCacheTracks(cacheStats)

	return Sample{
		MonitorId:             monitorId,
		Status:                resolveStatus(true, hasTtft, ttftMs),
		TtftMs:                ttftMs,
		HasTtft:               hasTtft,
		ChannelId:             entry.ChannelId,
		Source:                model.ChannelMonitorSourceUser,
		CacheInputTokens:      cacheInput,
		CacheHitTokens:        cacheHit,
		CachedOnlyInputTokens: cachedOnlyInput,
		CachedOnlyHitTokens:   cachedOnlyHit,
		Timestamp:             entry.CreatedAt,
	}, true
}

func isEstimatedBackfillLog(content string, other backfillLogOther) bool {
	if other.AdminInfo != nil {
		if other.AdminInfo.LocalCountTokens {
			return true
		}
		path := strings.ToLower(strings.TrimSpace(other.AdminInfo.UsageBillingPath))
		if path == "local" || strings.HasSuffix(path, "-estimated") {
			return true
		}
	}
	if strings.Contains(content, "上游无计费信息") || strings.Contains(content, "上游没有返回计费信息") {
		return true
	}
	return false
}

func extractBackfillCacheStats(promptTokens int, other backfillLogOther) *CacheStats {
	cacheRead := max(other.CacheTokens, int64(0))
	cacheWrite := other.CacheWriteTokens
	if cacheWrite <= 0 {
		split := max(other.CacheCreationTokens5m, int64(0)) + max(other.CacheCreationTokens1h, int64(0))
		cacheWrite = max(other.CacheCreationTokens, split)
	}
	if cacheWrite < 0 {
		cacheWrite = 0
	}
	cacheTotal := cacheRead + cacheWrite

	isClaude := other.Claude || strings.EqualFold(other.UsageSemantic, "anthropic")
	var totalInput int64
	if other.InputTokensTotal > 0 {
		totalInput = max(other.InputTokensTotal, cacheTotal)
	} else if isClaude {
		totalInput = max(int64(promptTokens), int64(0)) + cacheTotal
	} else {
		totalInput = max(int64(promptTokens), cacheTotal)
	}

	if totalInput <= 0 {
		return nil
	}
	if cacheTotal > totalInput {
		cacheTotal = totalInput
	}
	return &CacheStats{
		InputTokens: totalInput,
		CacheTokens: cacheTotal,
	}
}
