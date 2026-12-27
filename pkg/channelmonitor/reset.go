package channelmonitor

import (
	"sync"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/channel_monitoring_setting"
)

// localResetNano 记录本实例每次 ResetMonitorData 的纳秒级时刻，
// 用于拦截重置前就已发起、重置后才完成的在途探活写回热桶。
var localResetNano sync.Map

// WasResetAfter 报告指定监控项在 startNano 之后是否执行过本地重置。
func WasResetAfter(monitorId string, startNano int64) bool {
	if monitorId == "" || startNano <= 0 {
		return false
	}
	v, ok := localResetNano.Load(monitorId)
	if !ok {
		return false
	}
	return v.(int64) > startNano
}

// ResetMonitorData 清空单个监控项的全部历史数据（含缓存率），配置本身保留。
// 先清内存采样桶再删库，避免公开状态页仍画出未落库的旧格；释放 persistMu 后再刷新 statusCache 以维持单向锁顺序。
func ResetMonitorData(monitorId string) error {
	if monitorId == "" {
		return nil
	}

	err := func() error {
		persistMu.Lock()
		defer persistMu.Unlock()

		hotBeats.Range(func(key, _ any) bool {
			if key.(beatKey).monitorId == monitorId {
				hotBeats.Delete(key)
			}
			return true
		})

		if err := model.DeleteChannelMonitorData(monitorId); err != nil {
			return err
		}
		localResetNano.Store(monitorId, time.Now().UnixNano())
		currentBucket := bucketStart(time.Now().Unix(), int64(channel_monitoring_setting.GetSetting().SampleWindowSeconds))
		clearClusterBucketActivity(monitorId, currentBucket)
		return nil
	}()
	if err != nil {
		return err
	}
	InvalidateStatusCache()
	return nil
}

// ResetMonitorCacheData 仅清空单个监控项的缓存率历史数据，保留可用性、首字与趋势条。
func ResetMonitorCacheData(monitorId string) error {
	if monitorId == "" {
		return nil
	}

	err := func() error {
		persistMu.Lock()
		defer persistMu.Unlock()

		clearHotCacheStats(monitorId)
		return model.ResetChannelMonitorCacheData(monitorId)
	}()
	if err != nil {
		return err
	}
	InvalidateStatusCache()
	return nil
}
