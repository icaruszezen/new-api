package channelmonitor

import (
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/channel_monitoring_setting"
)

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
