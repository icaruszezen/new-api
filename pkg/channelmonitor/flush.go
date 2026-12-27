package channelmonitor

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/channel_monitoring_setting"
)

// persistMu 让重置与刷盘互斥：避免 flush 已取出样本、reset 已删库、flush 再落库。
var persistMu sync.RWMutex

const (
	flushInterval   = 10 * time.Second
	cleanupInterval = time.Hour
	hourSeconds     = 3600
)

// Init 启动后台刷盘循环，并异步检查未回填的启用监控项。
func Init() {
	go flushLoop()
	TriggerBackfillAsync()
}

func flushLoop() {
	lastCleanup := time.Now()
	for {
		time.Sleep(flushInterval)
		setting := channel_monitoring_setting.GetSetting()
		flushCompletedBuckets(setting.SampleWindowSeconds)
		if !setting.Enabled {
			discardHotBeats()
		}
		if time.Since(lastCleanup) >= cleanupInterval {
			cleanupExpiredData(setting.BeatRetentionHours, setting.StatRetentionDays)
			lastCleanup = time.Now()
		}
	}
}

// flushCompletedBuckets 把已结束的采样桶写入 beat 表并累加小时汇总。
// 仍在进行中的桶保留在内存里，等窗口结束后再落库。
func flushCompletedBuckets(sampleWindowSeconds int) {
	persistMu.RLock()
	defer persistMu.RUnlock()

	currentBucket := bucketStart(time.Now().Unix(), int64(sampleWindowSeconds))
	staleBefore := time.Now().Add(-time.Hour).Unix()

	hotBeats.Range(func(key, value any) bool {
		k := key.(beatKey)
		beat := value.(*hotBeat)

		if k.bucketTs >= currentBucket {
			return true
		}

		snap, ok := beat.take()
		if !ok {
			if k.bucketTs < staleBefore {
				hotBeats.Delete(key)
			}
			return true
		}

		if err := persistBeat(k, snap); err != nil {
			beat.restore(snap)
			common.SysError(fmt.Sprintf("failed to flush channel monitor beat monitor=%s bucket=%d: %s", k.monitorId, k.bucketTs, err.Error()))
			return true
		}

		hotBeats.Delete(key)
		return true
	})
}

func persistBeat(key beatKey, snap beatSnapshot) error {
	total := snap.total()
	if total <= 0 {
		return nil
	}
	stat := &model.ChannelMonitorStat{
		MonitorId:             key.monitorId,
		HourTs:                key.bucketTs - (key.bucketTs % hourSeconds),
		Total:                 total,
		UpCount:               snap.upCount,
		SlowCount:             snap.slowCount,
		DownCount:             snap.downCount,
		TtftSumMs:             snap.ttftSumMs,
		TtftCount:             snap.ttftCount,
		CacheInputTokens:      snap.cacheInputTokens,
		CacheHitTokens:        snap.cacheHitTokens,
		CachedOnlyInputTokens: snap.cachedOnlyInputTokens,
		CachedOnlyHitTokens:   snap.cachedOnlyHitTokens,
	}
	return model.PersistChannelMonitorSample(model.ChannelMonitorBeat{
		MonitorId:             key.monitorId,
		BucketTs:              key.bucketTs,
		Status:                snap.sample.Status,
		TtftMs:                snap.sample.TtftMs,
		ChannelId:             snap.sample.ChannelId,
		Source:                snap.sample.Source,
		RequestTotal:          total,
		RequestUp:             snap.upCount,
		RequestSlow:           snap.slowCount,
		RequestDown:           snap.downCount,
		TtftSumMs:             snap.ttftSumMs,
		TtftCount:             snap.ttftCount,
		CacheInputTokens:      snap.cacheInputTokens,
		CacheHitTokens:        snap.cacheHitTokens,
		CachedOnlyInputTokens: snap.cachedOnlyInputTokens,
		CachedOnlyHitTokens:   snap.cachedOnlyHitTokens,
	}, stat, snap.lastSampleTs)
}

func cleanupExpiredData(beatRetentionHours int, statRetentionDays int) {
	beatCutoff := time.Now().Add(-time.Duration(beatRetentionHours) * time.Hour).Unix()
	if err := model.DeleteChannelMonitorBeatsBefore(beatCutoff); err != nil {
		common.SysError("failed to cleanup expired channel monitor beats: " + err.Error())
	}

	statCutoff := time.Now().Add(-time.Duration(statRetentionDays) * 24 * time.Hour).Unix()
	if err := model.DeleteChannelMonitorStatsBefore(statCutoff); err != nil {
		common.SysError("failed to cleanup expired channel monitor stats: " + err.Error())
	}

	monitorIds := make([]string, 0, len(Monitors()))
	for _, monitor := range Monitors() {
		monitorIds = append(monitorIds, monitor.Id)
	}
	if len(monitorIds) == 0 {
		if !isExplicitlyEmptyMonitorsConfig() {
			return
		}
		if err := model.DeleteAllChannelMonitorStates(); err != nil {
			common.SysError("failed to cleanup stale channel monitor states: " + err.Error())
		}
		return
	}
	if err := model.DeleteChannelMonitorStatesExcept(monitorIds); err != nil {
		common.SysError("failed to cleanup stale channel monitor states: " + err.Error())
	}
}

func isExplicitlyEmptyMonitorsConfig() bool {
	raw := strings.TrimSpace(channel_monitoring_setting.RawMonitors())
	return raw == "" || raw == "[]" || raw == "null"
}

func discardHotBeats() {
	hotBeats.Range(func(key, _ any) bool {
		hotBeats.Delete(key)
		return true
	})
}
