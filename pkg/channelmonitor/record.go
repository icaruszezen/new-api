package channelmonitor

import (
	"fmt"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/channel_monitoring_setting"

	"github.com/bytedance/gopkg/util/gopool"
)

// hotBeats 保存尚未落库的采样桶，key 为 beatKey。
var hotBeats sync.Map

type beatKey struct {
	monitorId string
	bucketTs  int64
}

// hotBeat 同时保存窗口代表样本、该窗计入的全部请求计数以及双轨缓存 token 累计。
//
// 代表样本规则：成功优先于失败，多个成功取首字最快的一次。
// 计数规则：每次计入的请求都累加，失败不会被同窗成功盖掉。
type hotBeat struct {
	mu                    sync.Mutex
	filled                bool
	sample                Sample
	upCount               int64
	slowCount             int64
	downCount             int64
	ttftSumMs             int64
	ttftCount             int64
	cacheInputTokens      int64
	cacheHitTokens        int64
	cachedOnlyInputTokens int64
	cachedOnlyHitTokens   int64
	firstSampleTs         int64
	lastSampleTs          int64
	cacheFirstSampleTs    int64
	cacheLastSampleTs     int64
}

// beatSnapshot 是 flush 取出的完整窗口状态，restore 时必须整份回写以免丢计数。
type beatSnapshot struct {
	sample                Sample
	upCount               int64
	slowCount             int64
	downCount             int64
	ttftSumMs             int64
	ttftCount             int64
	cacheInputTokens      int64
	cacheHitTokens        int64
	cachedOnlyInputTokens int64
	cachedOnlyHitTokens   int64
	firstSampleTs         int64
	lastSampleTs          int64
	cacheFirstSampleTs    int64
	cacheLastSampleTs     int64
}

func (s beatSnapshot) total() int64 {
	return s.upCount + s.slowCount + s.downCount
}

func (s beatSnapshot) view(bucketTs int64) BeatView {
	beat := BeatView{
		Ts:                    bucketTs,
		Status:                s.sample.Status,
		TtftMs:                s.sample.TtftMs,
		RequestTotal:          s.total(),
		RequestUp:             s.upCount,
		RequestSlow:           s.slowCount,
		RequestDown:           s.downCount,
		TtftSumMs:             s.ttftSumMs,
		TtftCount:             s.ttftCount,
		CacheInputTokens:      s.cacheInputTokens,
		CacheHitTokens:        s.cacheHitTokens,
		CachedOnlyInputTokens: s.cachedOnlyInputTokens,
		CachedOnlyHitTokens:   s.cachedOnlyHitTokens,
		FirstSampleTs:         s.firstSampleTs,
		LastSampleTs:          s.lastSampleTs,
		CacheFirstSampleTs:    s.cacheFirstSampleTs,
		CacheLastSampleTs:     s.cacheLastSampleTs,
	}
	beat.Status = resolveBeatStatus(beat)
	beat.SuccessRate = beatSuccessRatePtr(beat)
	return beat
}

// RecordRelaySample 在请求结束时采集监控样本（按分组覆盖全部模型）。
// 只统计流式请求；系统探测走 RecordProbeResult，这里显式排除以避免重复计数。
func RecordRelaySample(info *relaycommon.RelayInfo, success bool, cacheStats *CacheStats) {
	if info == nil || !info.IsStream || info.IsChannelTest {
		return
	}
	if !channel_monitoring_setting.IsEnabled() {
		return
	}
	if !info.ClaimMonitorSampleRecord() {
		return
	}

	attempts := info.MonitorGroupAttempts()
	if success {
		// auto 令牌跨分组重试成功时，为此前已耗尽失败的前序被监控分组记一次失败。
		for _, attempt := range attempts {
			if attempt.Succeeded || attempt.Group == info.UsingGroup || !attempt.HasCountableFailure {
				continue
			}
			for _, failedMonitor := range LookupByGroup(attempt.Group) {
				Record(Sample{
					MonitorId: failedMonitor.Id,
					Status:    model.ChannelMonitorStatusDown,
					ChannelId: attempt.LastChannelId,
					Source:    model.ChannelMonitorSourceUser,
				})
			}
		}

		monitors := LookupByGroup(info.UsingGroup)
		if len(monitors) == 0 {
			return
		}
		ttftMs, hasTtft := info.AttemptTtftMs()
		status := resolveStatus(true, hasTtft, ttftMs)
		cacheInput, cacheHit, cachedOnlyInput, cachedOnlyHit := normalizeCacheTracks(cacheStats)
		for _, monitor := range monitors {
			Record(Sample{
				MonitorId:             monitor.Id,
				Status:                status,
				TtftMs:                ttftMs,
				HasTtft:               hasTtft,
				ChannelId:             info.GetChannelID(),
				Source:                model.ChannelMonitorSourceUser,
				CacheInputTokens:      cacheInput,
				CacheHitTokens:        cacheHit,
				CachedOnlyInputTokens: cachedOnlyInput,
				CachedOnlyHitTokens:   cachedOnlyHit,
			})
		}
		return
	}

	if len(attempts) > 0 {
		for _, attempt := range attempts {
			if attempt.Succeeded || !attempt.HasCountableFailure {
				continue
			}
			for _, monitor := range LookupByGroup(attempt.Group) {
				Record(Sample{
					MonitorId: monitor.Id,
					Status:    model.ChannelMonitorStatusDown,
					ChannelId: attempt.LastChannelId,
					Source:    model.ChannelMonitorSourceUser,
				})
			}
		}
		return
	}

	if shouldIgnoreMonitorError(info.LastError) {
		return
	}
	monitors := LookupByGroup(info.UsingGroup)
	if len(monitors) == 0 {
		return
	}

	ttftMs, hasTtft := info.AttemptTtftMs()
	status := resolveStatus(false, hasTtft, ttftMs)
	for _, monitor := range monitors {
		Record(Sample{
			MonitorId: monitor.Id,
			Status:    status,
			TtftMs:    ttftMs,
			HasTtft:   hasTtft,
			ChannelId: info.GetChannelID(),
			Source:    model.ChannelMonitorSourceUser,
		})
	}
}

// normalizeCacheTracks 把单次成功流式请求的归一化 token 拆成全量与仅有缓存两套轨道。
func normalizeCacheTracks(stats *CacheStats) (input int64, hit int64, cachedOnlyInput int64, cachedOnlyHit int64) {
	if stats == nil || stats.InputTokens <= 0 {
		return 0, 0, 0, 0
	}
	hit = stats.CacheTokens
	if hit < 0 {
		hit = 0
	}
	if hit > stats.InputTokens {
		hit = stats.InputTokens
	}
	input = stats.InputTokens
	if hit > 0 {
		cachedOnlyInput = input
		cachedOnlyHit = hit
	}
	return input, hit, cachedOnlyInput, cachedOnlyHit
}

// RecordProbeResult 记录一次系统主动探测的结果。系统探测不计入缓存率。
func RecordProbeResult(monitorId string, success bool, ttftMs int, channelId int) {
	RecordProbeResultAt(monitorId, success, ttftMs, channelId, 0)
}

// RecordProbeResultAt 按目标时间戳记录一次系统主动探测的结果。
// 传入发起探测时的时间戳可保证跨 5 分钟整点才完成的探测仍归入发起窗口，不会留下永久空白格。
func RecordProbeResultAt(monitorId string, success bool, ttftMs int, channelId int, sampleTs int64) {
	if monitorId == "" {
		return
	}
	hasTtft := success && ttftMs > 0
	if ttftMs < 0 {
		ttftMs = 0
	}
	Record(Sample{
		MonitorId: monitorId,
		Status:    resolveStatus(success, hasTtft, ttftMs),
		TtftMs:    ttftMs,
		HasTtft:   hasTtft,
		ChannelId: channelId,
		Source:    model.ChannelMonitorSourceProbe,
		Timestamp: sampleTs,
	})
}

// Record 把样本写入当前采样桶：累加计数，并按规则更新代表样本。
func Record(sample Sample) {
	if sample.MonitorId == "" {
		return
	}
	setting := channel_monitoring_setting.GetSetting()
	if !setting.Enabled {
		return
	}

	ts := sample.Timestamp
	if ts <= 0 {
		ts = time.Now().Unix()
		sample.Timestamp = ts
	}
	windowSec := int64(setting.SampleWindowSeconds)
	key := beatKey{
		monitorId: sample.MonitorId,
		bucketTs:  bucketStart(ts, windowSec),
	}
	actual, _ := hotBeats.LoadOrStore(key, &hotBeat{})
	if actual.(*hotBeat).offer(sample) {
		markClusterBucketActivityAsync(sample.MonitorId, key.bucketTs, ts, sample.Source, windowSec)
	}
}

func clusterActiveRedisKey(monitorId string, bucketTs int64) string {
	return fmt.Sprintf("channel_monitor:active:%s:%d", monitorId, bucketTs)
}

// markClusterBucketActivityAsync 在每个 5 分钟采样桶收到首个实时样本时轻触一次集群活跃标记，
// 使多实例部署下的其它节点能感知当前窗口已有真实流量并跳过冗余探活。
func markClusterBucketActivityAsync(monitorId string, bucketTs int64, sampleTs int64, source int, windowSec int64) {
	if monitorId == "" || sampleTs <= 0 {
		return
	}
	now := time.Now().Unix()
	if now-sampleTs > windowSec || sampleTs-now > windowSec {
		return
	}
	if common.RedisEnabled && common.RDB != nil {
		ttl := time.Duration(windowSec+60) * time.Second
		key := clusterActiveRedisKey(monitorId, bucketTs)
		gopool.Go(func() {
			_ = common.RedisSet(key, "1", ttl)
		})
		return
	}
	db := model.DB
	if db == nil {
		return
	}
	gopool.Go(func() {
		_ = model.TouchChannelMonitorActivityWithDB(db, monitorId, sampleTs, source)
	})
}

// HasClusterBucketActivity 报告集群内其它节点是否已在当前 5 分钟窗口内记录样本（Redis 路径）。
// 未启用 Redis 时，调用方通过 state.LastBeatTs >= currentBucket 完成同等的跨节点判定。
func HasClusterBucketActivity(monitorId string, bucketTs int64) bool {
	if monitorId == "" || !common.RedisEnabled || common.RDB == nil {
		return false
	}
	val, err := common.RedisGet(clusterActiveRedisKey(monitorId, bucketTs))
	return err == nil && val != ""
}

func clearClusterBucketActivity(monitorId string, bucketTs int64) {
	if monitorId == "" || !common.RedisEnabled || common.RDB == nil {
		return
	}
	_ = common.RedisDelKey(clusterActiveRedisKey(monitorId, bucketTs))
}

// HasActivityInBucket 报告指定监控在指定 5 分钟采样桶内是否已有未刷盘样本。
func HasActivityInBucket(monitorId string, bucketTs int64) bool {
	if monitorId == "" {
		return false
	}
	value, ok := hotBeats.Load(beatKey{monitorId: monitorId, bucketTs: bucketTs})
	if !ok {
		return false
	}
	beat := value.(*hotBeat)
	beat.mu.Lock()
	filled := beat.filled
	beat.mu.Unlock()
	return filled
}

// LatestHotSampleTs 返回该监控内存中所有未刷盘热桶里最近一次样本的时间戳。
func LatestHotSampleTs(monitorId string) int64 {
	if monitorId == "" {
		return 0
	}
	var latest int64
	hotBeats.Range(func(key, value any) bool {
		k := key.(beatKey)
		if k.monitorId != monitorId {
			return true
		}
		beat := value.(*hotBeat)
		beat.mu.Lock()
		if beat.filled {
			ts := beat.lastSampleTs
			if ts < k.bucketTs {
				ts = k.bucketTs
			}
			if ts > latest {
				latest = ts
			}
		}
		beat.mu.Unlock()
		return true
	})
	return latest
}

// HasActivitySince 报告该监控在 sinceTs 之后是否有未刷盘热桶活跃。
func HasActivitySince(monitorId string, sinceTs int64) bool {
	return LatestHotSampleTs(monitorId) >= sinceTs && LatestHotSampleTs(monitorId) > 0
}

// clearHotCacheStats 仅清空内存中指定监控的缓存率计数，保留可用性与首字统计。
func clearHotCacheStats(monitorId string) {
	if monitorId == "" {
		return
	}
	hotBeats.Range(func(key, value any) bool {
		if key.(beatKey).monitorId != monitorId {
			return true
		}
		beat := value.(*hotBeat)
		beat.mu.Lock()
		beat.cacheInputTokens = 0
		beat.cacheHitTokens = 0
		beat.cachedOnlyInputTokens = 0
		beat.cachedOnlyHitTokens = 0
		beat.cacheFirstSampleTs = 0
		beat.cacheLastSampleTs = 0
		beat.mu.Unlock()
		return true
	})
}

func (b *hotBeat) offer(sample Sample) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	firstInBucket := !b.filled
	switch sample.Status {
	case model.ChannelMonitorStatusUp:
		b.upCount++
	case model.ChannelMonitorStatusSlow:
		b.slowCount++
	case model.ChannelMonitorStatusDown:
		b.downCount++
	}
	if sample.HasTtft && sample.TtftMs > 0 {
		b.ttftSumMs += int64(sample.TtftMs)
		b.ttftCount++
	}
	hasCacheSample := sample.CacheInputTokens > 0 || sample.CachedOnlyInputTokens > 0
	if sample.CacheInputTokens > 0 {
		b.cacheInputTokens += sample.CacheInputTokens
		b.cacheHitTokens += sample.CacheHitTokens
	}
	if sample.CachedOnlyInputTokens > 0 {
		b.cachedOnlyInputTokens += sample.CachedOnlyInputTokens
		b.cachedOnlyHitTokens += sample.CachedOnlyHitTokens
	}
	if sample.Timestamp > 0 {
		if b.firstSampleTs == 0 || sample.Timestamp < b.firstSampleTs {
			b.firstSampleTs = sample.Timestamp
		}
		if sample.Timestamp > b.lastSampleTs {
			b.lastSampleTs = sample.Timestamp
		}
		if hasCacheSample {
			if b.cacheFirstSampleTs == 0 || sample.Timestamp < b.cacheFirstSampleTs {
				b.cacheFirstSampleTs = sample.Timestamp
			}
			if sample.Timestamp > b.cacheLastSampleTs {
				b.cacheLastSampleTs = sample.Timestamp
			}
		}
	}
	if !b.filled || preferSample(sample, b.sample) {
		b.sample = sample
		b.filled = true
	}
	return firstInBucket
}

func (b *hotBeat) take() (beatSnapshot, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.filled {
		return beatSnapshot{}, false
	}
	snap := beatSnapshot{
		sample:                b.sample,
		upCount:               b.upCount,
		slowCount:             b.slowCount,
		downCount:             b.downCount,
		ttftSumMs:             b.ttftSumMs,
		ttftCount:             b.ttftCount,
		cacheInputTokens:      b.cacheInputTokens,
		cacheHitTokens:        b.cacheHitTokens,
		cachedOnlyInputTokens: b.cachedOnlyInputTokens,
		cachedOnlyHitTokens:   b.cachedOnlyHitTokens,
		firstSampleTs:         b.firstSampleTs,
		lastSampleTs:          b.lastSampleTs,
		cacheFirstSampleTs:    b.cacheFirstSampleTs,
		cacheLastSampleTs:     b.cacheLastSampleTs,
	}
	b.filled = false
	b.sample = Sample{}
	b.upCount = 0
	b.slowCount = 0
	b.downCount = 0
	b.ttftSumMs = 0
	b.ttftCount = 0
	b.cacheInputTokens = 0
	b.cacheHitTokens = 0
	b.cachedOnlyInputTokens = 0
	b.cachedOnlyHitTokens = 0
	b.firstSampleTs = 0
	b.lastSampleTs = 0
	b.cacheFirstSampleTs = 0
	b.cacheLastSampleTs = 0
	return snap, true
}

// restore 在落库失败时把窗口状态放回桶里。若 take 之后已有新样本入桶，把计数合并进去。
func (b *hotBeat) restore(snap beatSnapshot) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.filled {
		b.sample = snap.sample
		b.filled = true
		b.upCount = snap.upCount
		b.slowCount = snap.slowCount
		b.downCount = snap.downCount
		b.ttftSumMs = snap.ttftSumMs
		b.ttftCount = snap.ttftCount
		b.cacheInputTokens = snap.cacheInputTokens
		b.cacheHitTokens = snap.cacheHitTokens
		b.cachedOnlyInputTokens = snap.cachedOnlyInputTokens
		b.cachedOnlyHitTokens = snap.cachedOnlyHitTokens
		b.firstSampleTs = snap.firstSampleTs
		b.lastSampleTs = snap.lastSampleTs
		b.cacheFirstSampleTs = snap.cacheFirstSampleTs
		b.cacheLastSampleTs = snap.cacheLastSampleTs
		return
	}
	b.upCount += snap.upCount
	b.slowCount += snap.slowCount
	b.downCount += snap.downCount
	b.ttftSumMs += snap.ttftSumMs
	b.ttftCount += snap.ttftCount
	b.cacheInputTokens += snap.cacheInputTokens
	b.cacheHitTokens += snap.cacheHitTokens
	b.cachedOnlyInputTokens += snap.cachedOnlyInputTokens
	b.cachedOnlyHitTokens += snap.cachedOnlyHitTokens
	if snap.firstSampleTs > 0 && (b.firstSampleTs == 0 || snap.firstSampleTs < b.firstSampleTs) {
		b.firstSampleTs = snap.firstSampleTs
	}
	if snap.lastSampleTs > b.lastSampleTs {
		b.lastSampleTs = snap.lastSampleTs
	}
	if snap.cacheFirstSampleTs > 0 && (b.cacheFirstSampleTs == 0 || snap.cacheFirstSampleTs < b.cacheFirstSampleTs) {
		b.cacheFirstSampleTs = snap.cacheFirstSampleTs
	}
	if snap.cacheLastSampleTs > b.cacheLastSampleTs {
		b.cacheLastSampleTs = snap.cacheLastSampleTs
	}
	if preferSample(snap.sample, b.sample) {
		b.sample = snap.sample
	}
}

func (b *hotBeat) view(bucketTs int64) (BeatView, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.filled {
		return BeatView{}, false
	}
	return beatSnapshot{
		sample:                b.sample,
		upCount:               b.upCount,
		slowCount:             b.slowCount,
		downCount:             b.downCount,
		ttftSumMs:             b.ttftSumMs,
		ttftCount:             b.ttftCount,
		cacheInputTokens:      b.cacheInputTokens,
		cacheHitTokens:        b.cacheHitTokens,
		cachedOnlyInputTokens: b.cachedOnlyInputTokens,
		cachedOnlyHitTokens:   b.cachedOnlyHitTokens,
		firstSampleTs:         b.firstSampleTs,
		lastSampleTs:          b.lastSampleTs,
		cacheFirstSampleTs:    b.cacheFirstSampleTs,
		cacheLastSampleTs:     b.cacheLastSampleTs,
	}.view(bucketTs), true
}

// preferSample 判定 candidate 是否应该取代 current：真实用户流量优先于主动探活，其次成功优先、首字更快者优先。
func preferSample(candidate Sample, current Sample) bool {
	candidateUser := candidate.Source == model.ChannelMonitorSourceUser
	currentUser := current.Source == model.ChannelMonitorSourceUser
	if candidateUser != currentUser {
		return candidateUser
	}
	candidateFailed := candidate.Status == model.ChannelMonitorStatusDown
	currentFailed := current.Status == model.ChannelMonitorStatusDown
	if candidateFailed != currentFailed {
		return currentFailed
	}
	if candidate.HasTtft != current.HasTtft {
		return candidate.HasTtft
	}
	if !candidate.HasTtft {
		return false
	}
	return candidate.TtftMs < current.TtftMs
}

// resolveStatus 把单次请求结果映射为状态：失败为 down，首字超过慢阈值为 slow，其余为 up。
func resolveStatus(success bool, hasTtft bool, ttftMs int) int {
	if !success {
		return model.ChannelMonitorStatusDown
	}
	if hasTtft && ttftMs > channel_monitoring_setting.GetSetting().SlowThresholdMs {
		return model.ChannelMonitorStatusSlow
	}
	return model.ChannelMonitorStatusUp
}

func bucketStart(ts int64, windowSeconds int64) int64 {
	if windowSeconds <= 0 {
		windowSeconds = channel_monitoring_setting.DefaultSampleWindowSeconds
	}
	return ts - (ts % windowSeconds)
}
