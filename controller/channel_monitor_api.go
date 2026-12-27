package controller

import (
	"net/http"
	"sort"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/channelmonitor"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/channel_monitoring_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
)

// GetChannelMonitoringStatus 是对外公开的状态页数据接口，无需登录。
// 响应刻意不包含分组名与渠道信息，避免向访客暴露内部路由拓扑。
func GetChannelMonitoringStatus(c *gin.Context) {
	status, err := channelmonitor.Status()
	if err != nil {
		common.ApiErrorMsg(c, "failed to load channel monitoring status")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    status,
	})
}

// adminMonitorView 是管理端的监控项视图，额外带上解析后的图标供表单预览。
type adminMonitorView struct {
	channelmonitor.Monitor
	ResolvedIcon string `json:"resolved_icon"`
}

// GetChannelMonitoringConfig 返回管理端渠道监控配置。
func GetChannelMonitoringConfig(c *gin.Context) {
	monitors := channelmonitor.Monitors()
	views := make([]adminMonitorView, 0, len(monitors))
	for _, monitor := range monitors {
		views = append(views, adminMonitorView{
			Monitor:      monitor,
			ResolvedIcon: resolveMonitorIcon(monitor),
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"enabled":                     channel_monitoring_setting.IsEnabled(),
			"show_cache_rate":             channel_monitoring_setting.ShowCacheRate(),
			"cache_rate_exclude_uncached": channel_monitoring_setting.CacheRateExcludeUncached(),
			"max_cache_rate_period_hours": channel_monitoring_setting.MaxCacheRatePeriodHours(),
			"monitors":                    views,
		},
	})
}

// updateChannelMonitoringConfigRequest 用指针区分「未提交」与「提交了零值」，
// 让各开关与监控项各自独立更新。
type updateChannelMonitoringConfigRequest struct {
	Enabled                  *bool                     `json:"enabled"`
	ShowCacheRate            *bool                     `json:"show_cache_rate"`
	CacheRateExcludeUncached *bool                     `json:"cache_rate_exclude_uncached"`
	Monitors                 *[]channelmonitor.Monitor `json:"monitors"`
}

// UpdateChannelMonitoringConfig 校验并保存管理端提交的渠道监控配置。
// 走独立的管理端接口而不是 root-only 的 /api/option/，
// 以便拥有渠道写权限的管理员就能维护监控配置。
func UpdateChannelMonitoringConfig(c *gin.Context) {
	var request updateChannelMonitoringConfigRequest
	if err := common.UnmarshalBodyReusable(c, &request); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "invalid request body",
		})
		return
	}

	updates := map[string]string{}
	auditParams := map[string]interface{}{}

	if request.Monitors != nil {
		normalized, err := normalizeSubmittedMonitors(*request.Monitors)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
		payload, err := common.Marshal(normalized)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		updates[channel_monitoring_setting.MonitorsOptionKey] = string(payload)
		auditParams["monitor_count"] = len(normalized)
	}

	if request.Enabled != nil {
		updates[channel_monitoring_setting.EnabledOptionKey] = common.Interface2String(*request.Enabled)
		auditParams["enabled"] = *request.Enabled
	}

	if request.ShowCacheRate != nil {
		updates[channel_monitoring_setting.ShowCacheRateOptionKey] = common.Interface2String(*request.ShowCacheRate)
		auditParams["show_cache_rate"] = *request.ShowCacheRate
	}

	if request.CacheRateExcludeUncached != nil {
		updates[channel_monitoring_setting.CacheRateExcludeUncachedOptionKey] = common.Interface2String(*request.CacheRateExcludeUncached)
		auditParams["cache_rate_exclude_uncached"] = *request.CacheRateExcludeUncached
	}

	// 一次事务写入，避免开关已生效但监控项未保存的中间状态。
	if err := model.UpdateOptionsBulk(updates); err != nil {
		common.ApiError(c, err)
		return
	}
	channelmonitor.InvalidateStatusCache()
	if request.Monitors != nil || (request.Enabled != nil && *request.Enabled) {
		channelmonitor.TriggerBackfillAsync()
	}
	recordManageAudit(c, "channel_monitoring.update", auditParams)

	GetChannelMonitoringConfig(c)
}

// ResetChannelMonitor 清空单个监控项的全部历史数据（含缓存率），配置本身保留。
func ResetChannelMonitor(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "monitor id is required",
		})
		return
	}

	found := false
	for _, monitor := range channelmonitor.Monitors() {
		if monitor.Id == id {
			found = true
			break
		}
	}
	if !found {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "monitor not found",
		})
		return
	}

	if err := channelmonitor.ResetMonitorData(id); err != nil {
		common.ApiError(c, err)
		return
	}
	gopool.Go(triggerChannelMonitorProbeTask)
	recordManageAudit(c, "channel_monitoring.reset", map[string]interface{}{
		"monitor_id": id,
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

// ResetChannelMonitorCacheRate 仅清空单个监控项的缓存率历史，保留可用性、首字与趋势条。
func ResetChannelMonitorCacheRate(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "monitor id is required",
		})
		return
	}

	found := false
	for _, monitor := range channelmonitor.Monitors() {
		if monitor.Id == id {
			found = true
			break
		}
	}
	if !found {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "monitor not found",
		})
		return
	}

	if err := channelmonitor.ResetMonitorCacheData(id); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "channel_monitoring.reset_cache_rate", map[string]interface{}{
		"monitor_id": id,
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

// triggerChannelMonitorProbeTask 通过系统任务队列立即入队一次渠道监控探活，
// 使新建、启用或重置后的监控项不必干等下一次 60 秒定时巡检即可尽快填充当前 5 分钟格。
func triggerChannelMonitorProbeTask() {
	if model.DB == nil || !channel_monitoring_setting.IsEnabled() || len(channelmonitor.EnabledMonitors()) == 0 {
		return
	}
	if !model.DB.Migrator().HasTable(&model.SystemTask{}) {
		return
	}
	_, _, _ = service.EnqueueSystemTask(model.SystemTaskTypeChannelMonitorProbe, nil)
}

// normalizeSubmittedMonitors 校验监控项并补全自动解析出的图标。
func normalizeSubmittedMonitors(submitted []channelmonitor.Monitor) ([]channelmonitor.Monitor, error) {
	groupRatio := ratio_setting.GetGroupRatioCopy()
	type groupModelCatalog struct {
		allModels   map[string]struct{}
		probeModels map[string]struct{}
	}
	groupCatalogs := make(map[string]groupModelCatalog)
	loadCatalog := func(group string) groupModelCatalog {
		if catalog, cached := groupCatalogs[group]; cached {
			return catalog
		}
		catalog := groupModelCatalog{
			allModels:   make(map[string]struct{}),
			probeModels: make(map[string]struct{}),
		}
		rows, err := model.GetGroupEnabledModelChannelTypes(group)
		if err != nil {
			for _, modelName := range model.GetGroupEnabledModels(group) {
				catalog.allModels[modelName] = struct{}{}
				if !channelmonitor.IsUnsupportedProbeModelName(modelName) {
					catalog.probeModels[modelName] = struct{}{}
				}
			}
		} else {
			for _, row := range rows {
				catalog.allModels[row.Model] = struct{}{}
				if !channelmonitor.IsUnsupportedProbeModelName(row.Model) && !channelmonitor.IsUnsupportedProbeChannelType(row.ChannelType) {
					catalog.probeModels[row.Model] = struct{}{}
				}
			}
		}
		groupCatalogs[group] = catalog
		return catalog
	}

	normalized, err := channelmonitor.ValidateMonitorsWithProbePolicy(
		submitted,
		channelmonitor.Monitors(),
		func(group string) bool {
			_, exists := groupRatio[group]
			return exists
		},
		func(group string, modelName string) bool {
			_, exists := loadCatalog(group).allModels[modelName]
			return exists
		},
		func(group string, modelName string) bool {
			_, supported := loadCatalog(group).probeModels[modelName]
			return supported
		},
	)
	if err != nil {
		return nil, err
	}

	// 图标缺省时按模型自动解析，保证状态页总能画出供应商图标。
	for index := range normalized {
		if normalized[index].Icon == "" {
			normalized[index].Icon = model.ResolveModelIconKey(normalized[index].Model)
		}
	}
	return normalized, nil
}

// GetGroupModels 返回某个分组下已启用的模型，供监控项表单联动使用。
// 当 probe_only=true 时，仅返回支持流式主动探活的模型，避免管理员误选 embedding / 出图 / 视频模型导致空闲留白。
func GetGroupModels(c *gin.Context) {
	group := c.Query("group")
	if group == "" {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "group is required",
		})
		return
	}
	probeOnly := c.Query("probe_only") == "true" || c.Query("probe_only") == "1"
	var models []string
	if probeOnly {
		rows, err := model.GetGroupEnabledModelChannelTypes(group)
		if err != nil {
			for _, modelName := range model.GetGroupEnabledModels(group) {
				if !channelmonitor.IsUnsupportedProbeModelName(modelName) {
					models = append(models, modelName)
				}
			}
		} else {
			seen := make(map[string]struct{}, len(rows))
			for _, row := range rows {
				if channelmonitor.IsUnsupportedProbeModelName(row.Model) || channelmonitor.IsUnsupportedProbeChannelType(row.ChannelType) {
					continue
				}
				if _, exists := seen[row.Model]; exists {
					continue
				}
				seen[row.Model] = struct{}{}
				models = append(models, row.Model)
			}
		}
		sort.Strings(models)
	} else {
		models = model.GetGroupEnabledModels(group)
	}
	if models == nil {
		models = []string{}
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    models,
	})
}

func resolveMonitorIcon(monitor channelmonitor.Monitor) string {
	if monitor.Icon != "" {
		return monitor.Icon
	}
	return model.ResolveModelIconKey(monitor.Model)
}
