package channelmonitor

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/channel_monitoring_setting"
)

const (
	// MaxMonitors 同时限制探测开销与公开响应体积。
	MaxMonitors = 50
	// MaxMonitorNameLength 与前端表单校验保持一致。
	MaxMonitorNameLength = 64
	MaxMonitorIconLength = 128
)

// registry 缓存已解析的监控项，并按 group 建索引供请求热路径查询。
// 配置存在 option 表中并由 SyncOptions 周期性热更新，因此这里以原始 JSON
// 字符串作为版本标记，只在内容变化时重建。
type registry struct {
	mu       sync.RWMutex
	raw      string
	monitors []Monitor
	byGroup  map[string][]Monitor
}

var monitorRegistry registry

// Monitors 返回全部监控项（含未启用的），按 sort 再按 name 稳定排序。
func Monitors() []Monitor {
	snapshot := monitorRegistry.load()
	out := make([]Monitor, len(snapshot.monitors))
	copy(out, snapshot.monitors)
	return out
}

// EnabledMonitors 返回启用中的监控项。
func EnabledMonitors() []Monitor {
	snapshot := monitorRegistry.load()
	out := make([]Monitor, 0, len(snapshot.monitors))
	for _, monitor := range snapshot.monitors {
		if monitor.Enabled {
			out = append(out, monitor)
		}
	}
	return out
}

// LookupByGroup 按分组查找启用中的监控项，供请求埋点在热路径调用。
// 返回切片以兼容旧版配置里同分组可能残留多条监控项的平滑升级。
func LookupByGroup(group string) []Monitor {
	if group == "" {
		return nil
	}
	snapshot := monitorRegistry.load()
	return snapshot.byGroup[group]
}

type registrySnapshot struct {
	monitors []Monitor
	byGroup  map[string][]Monitor
}

func (r *registry) load() registrySnapshot {
	raw := channel_monitoring_setting.RawMonitors()

	r.mu.RLock()
	if r.raw == raw {
		snapshot := registrySnapshot{monitors: r.monitors, byGroup: r.byGroup}
		r.mu.RUnlock()
		return snapshot
	}
	r.mu.RUnlock()

	monitors, err := ParseMonitors(raw)
	if err != nil {
		common.SysError("failed to parse channel monitoring monitors: " + err.Error())
		r.mu.RLock()
		snapshot := registrySnapshot{monitors: r.monitors, byGroup: r.byGroup}
		r.mu.RUnlock()
		return snapshot
	}
	byGroup := make(map[string][]Monitor, len(monitors))
	for _, monitor := range monitors {
		if monitor.Enabled {
			byGroup[monitor.Group] = append(byGroup[monitor.Group], monitor)
		}
	}

	r.mu.Lock()
	r.raw = raw
	r.monitors = monitors
	r.byGroup = byGroup
	snapshot := registrySnapshot{monitors: r.monitors, byGroup: r.byGroup}
	r.mu.Unlock()
	return snapshot
}

// ParseMonitors 解析监控项 JSON 数组并按展示顺序排序。空输入返回空切片。
func ParseMonitors(raw string) ([]Monitor, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" || trimmed == "null" {
		return []Monitor{}, nil
	}
	var monitors []Monitor
	if err := common.UnmarshalJsonStr(trimmed, &monitors); err != nil {
		return nil, err
	}
	sortMonitors(monitors)
	return monitors, nil
}

// ValidateMonitors 校验管理员提交的监控项，返回归一化后的结果。
// groupExists / modelInGroup 由调用方注入，便于在没有数据库的场景下测试。
func ValidateMonitors(monitors []Monitor, groupExists func(string) bool, modelInGroup func(string, string) bool) ([]Monitor, error) {
	return ValidateMonitorsWithExisting(monitors, nil, groupExists, modelInGroup)
}

// ValidateMonitorsWithExisting 在 ValidateMonitors 的基础上结合当前已保存配置处理升级与分组变更语义：
// 1. 若已有监控项修改了 group，则自动清空其 id 以重新分配新标识，避免旧分组历史串组污染并触发新分组 24h 回填；
// 2. 禁止新增同分组重复监控项，但若旧版升级遗留了同分组多条监控项，允许在保留原 id 的前提下逐条删除或编辑其它字段，避免前端陷入无法清理的死锁。
func ValidateMonitorsWithExisting(monitors []Monitor, existing []Monitor, groupExists func(string) bool, modelInGroup func(string, string) bool) ([]Monitor, error) {
	if len(monitors) > MaxMonitors {
		return nil, fmt.Errorf("at most %d channel monitors are allowed", MaxMonitors)
	}

	existingById := make(map[string]Monitor, len(existing))
	existingIdsByGroup := make(map[string]map[string]struct{}, len(existing))
	for _, prev := range existing {
		id := strings.TrimSpace(prev.Id)
		group := strings.TrimSpace(prev.Group)
		if id == "" {
			continue
		}
		existingById[id] = prev
		if group != "" {
			if existingIdsByGroup[group] == nil {
				existingIdsByGroup[group] = make(map[string]struct{})
			}
			existingIdsByGroup[group][id] = struct{}{}
		}
	}

	maxPeriodHours := channel_monitoring_setting.MaxCacheRatePeriodHours()
	seenIds := make(map[string]struct{}, len(monitors))
	groupLegacyOnly := make(map[string]bool, len(monitors))
	groupCount := make(map[string]int, len(monitors))
	normalized := make([]Monitor, 0, len(monitors))

	for index := range monitors {
		monitor := monitors[index]
		monitor.Id = strings.TrimSpace(monitor.Id)
		monitor.Name = strings.TrimSpace(monitor.Name)
		monitor.Group = strings.TrimSpace(monitor.Group)
		monitor.Model = strings.TrimSpace(monitor.Model)
		monitor.Icon = strings.TrimSpace(monitor.Icon)

		if monitor.Name == "" {
			return nil, fmt.Errorf("monitor #%d: display name is required", index+1)
		}
		if len([]rune(monitor.Name)) > MaxMonitorNameLength {
			return nil, fmt.Errorf("monitor %q: display name must be at most %d characters", monitor.Name, MaxMonitorNameLength)
		}
		if len(monitor.Icon) > MaxMonitorIconLength {
			return nil, fmt.Errorf("monitor %q: icon name is too long", monitor.Name)
		}
		if monitor.Group == "" {
			return nil, fmt.Errorf("monitor %q: group is required", monitor.Name)
		}
		if monitor.Model == "" {
			return nil, fmt.Errorf("monitor %q: probe model is required", monitor.Name)
		}
		if groupExists != nil && !groupExists(monitor.Group) {
			return nil, fmt.Errorf("monitor %q: group %q does not exist", monitor.Name, monitor.Group)
		}
		if modelInGroup != nil && !modelInGroup(monitor.Group, monitor.Model) {
			return nil, fmt.Errorf("monitor %q: model %q is not available in group %q", monitor.Name, monitor.Model, monitor.Group)
		}

		// 若编辑监控项时切换了分组，分配新 id 以隔离历史数据并触发新分组 24h 自动回填。
		if monitor.Id != "" {
			if prev, exists := existingById[monitor.Id]; exists && strings.TrimSpace(prev.Group) != monitor.Group {
				monitor.Id = ""
			}
		}

		_, existedInSameGroup := existingIdsByGroup[monitor.Group][monitor.Id]
		if groupCount[monitor.Group] == 0 {
			groupLegacyOnly[monitor.Group] = monitor.Id != "" && existedInSameGroup
		} else {
			if !groupLegacyOnly[monitor.Group] || monitor.Id == "" || !existedInSameGroup {
				return nil, fmt.Errorf("duplicated monitor for group %q", monitor.Group)
			}
		}
		groupCount[monitor.Group]++

		if monitor.Id == "" {
			monitor.Id = common.GetRandomString(16)
		}
		if len(monitor.Id) > 64 {
			return nil, fmt.Errorf("monitor %q: id is too long", monitor.Name)
		}
		if _, exists := seenIds[monitor.Id]; exists {
			return nil, fmt.Errorf("duplicated monitor id %q", monitor.Id)
		}
		seenIds[monitor.Id] = struct{}{}

		scope, err := normalizeUptimeScope(monitor.UptimeScope)
		if err != nil {
			return nil, fmt.Errorf("monitor %q: %w", monitor.Name, err)
		}
		monitor.UptimeScope = scope

		cacheScope, err := normalizeCacheRateScope(monitor.CacheRateScope)
		if err != nil {
			return nil, fmt.Errorf("monitor %q: %w", monitor.Name, err)
		}
		monitor.CacheRateScope = cacheScope

		if cacheScope == CacheRateScopePeriod {
			hours := monitor.CacheRatePeriodHours
			if hours == 0 {
				hours = DefaultCacheRatePeriodHours
			}
			if hours < MinCacheRatePeriodHours || hours > maxPeriodHours {
				return nil, fmt.Errorf("monitor %q: cache rate period hours must be between %d and %d", monitor.Name, MinCacheRatePeriodHours, maxPeriodHours)
			}
			monitor.CacheRatePeriodHours = hours
		} else {
			monitor.CacheRatePeriodHours = 0
		}

		if math.IsNaN(monitor.CacheRateOffset) || math.IsInf(monitor.CacheRateOffset, 0) ||
			monitor.CacheRateOffset < MinCacheRateOffset || monitor.CacheRateOffset > MaxCacheRateOffset {
			return nil, fmt.Errorf("monitor %q: cache rate offset must be between %.0f and %.0f", monitor.Name, MinCacheRateOffset, MaxCacheRateOffset)
		}
		if monitor.CacheRateOffset == 0 {
			monitor.CacheRateOffset = 0
		}

		monitor.Sort = index
		normalized = append(normalized, monitor)
	}

	return normalized, nil
}

func normalizeUptimeScope(scope string) (string, error) {
	switch strings.TrimSpace(scope) {
	case "", UptimeScopeRecent:
		return UptimeScopeRecent, nil
	case UptimeScopeAll:
		return UptimeScopeAll, nil
	default:
		return "", fmt.Errorf("uptime scope must be %q or %q", UptimeScopeRecent, UptimeScopeAll)
	}
}

func uptimeScopeOf(monitor Monitor) string {
	if strings.TrimSpace(monitor.UptimeScope) == UptimeScopeAll {
		return UptimeScopeAll
	}
	return UptimeScopeRecent
}

func normalizeCacheRateScope(scope string) (string, error) {
	switch strings.TrimSpace(scope) {
	case "", CacheRateScopeAll:
		return CacheRateScopeAll, nil
	case CacheRateScopePeriod:
		return CacheRateScopePeriod, nil
	default:
		return "", fmt.Errorf("cache rate scope must be %q or %q", CacheRateScopeAll, CacheRateScopePeriod)
	}
}

func cacheRateScopeOf(monitor Monitor) string {
	if strings.TrimSpace(monitor.CacheRateScope) == CacheRateScopePeriod {
		return CacheRateScopePeriod
	}
	return CacheRateScopeAll
}

func cacheRatePeriodHoursOf(monitor Monitor, maxHours int) int {
	hours := monitor.CacheRatePeriodHours
	if hours < MinCacheRatePeriodHours {
		hours = DefaultCacheRatePeriodHours
	}
	if maxHours > 0 && hours > maxHours {
		hours = maxHours
	}
	return hours
}

func sortMonitors(monitors []Monitor) {
	// 简单插入排序即可：监控项数量上限为 50，且需要保持同 sort 值的原始顺序。
	for i := 1; i < len(monitors); i++ {
		for j := i; j > 0 && monitors[j].Sort < monitors[j-1].Sort; j-- {
			monitors[j], monitors[j-1] = monitors[j-1], monitors[j]
		}
	}
}
