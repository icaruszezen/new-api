package healthmonitor

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

type aggCounters struct {
	successCount             int64
	finalErrorCount          int64
	finalIgnoredErrorCount   int64
	retryFailCount           int64
	retryIgnoredFailCount    int64
	retriedSuccessCount      int64
	retriedFinalErrorCount   int64
	retriedIgnoredErrorCount int64
	sameChannelRetryCount    int64
	crossChannelRetryCount   int64
	cacheInputTokens         int64
	cacheReadTokens          int64
	cacheWriteTokens         int64
	cachedOnlyInputTokens    int64
	cachedOnlyReadTokens     int64
	cachedOnlyWriteTokens    int64
	cacheSampleCount         int64
	cachedRequestCount       int64
	useTimeSumMs             int64
	useTimeCount             int64
	ttftSumMs                int64
	ttftCount                int64
}

func (c *aggCounters) addAgg(b model.HealthMonitorBucketAgg) {
	c.successCount += b.SuccessCount
	c.finalErrorCount += b.FinalErrorCount
	c.finalIgnoredErrorCount += b.FinalIgnoredErrorCount
	c.retryFailCount += b.RetryFailCount
	c.retryIgnoredFailCount += b.RetryIgnoredFailCount
	c.retriedSuccessCount += b.RetriedSuccessCount
	c.retriedFinalErrorCount += b.RetriedFinalErrorCount
	c.retriedIgnoredErrorCount += b.RetriedIgnoredErrorCount
	c.sameChannelRetryCount += b.SameChannelRetryCount
	c.crossChannelRetryCount += b.CrossChannelRetryCount
	c.cacheInputTokens += b.CacheInputTokens
	c.cacheReadTokens += b.CacheReadTokens
	c.cacheWriteTokens += b.CacheWriteTokens
	c.cachedOnlyInputTokens += b.CachedOnlyInputTokens
	c.cachedOnlyReadTokens += b.CachedOnlyReadTokens
	c.cachedOnlyWriteTokens += b.CachedOnlyWriteTokens
	c.cacheSampleCount += b.CacheSampleCount
	c.cachedRequestCount += b.CachedRequestCount
	c.useTimeSumMs += b.UseTimeSumMs
	c.useTimeCount += b.UseTimeCount
	c.ttftSumMs += b.TtftSumMs
	c.ttftCount += b.TtftCount
}

// toSummary computes either request-level (channelMode=false) or attempt-level (channelMode=true) metrics.
func (c aggCounters) toSummary(channelMode bool, includeIgnored bool, excludeUncached bool) MetricSummary {
	var (
		effectiveErrors int64
		ignoredErrors   int64
		displayErrors   int64
		effectiveTotal  int64
		rawTotal        int64
		displayTotal    int64
		retriedReqs     int64
		retrySwitchOut  int64
		retryRate       *float64
		retryRecovery   *float64
	)

	if channelMode {
		effectiveErrors = c.finalErrorCount + c.retryFailCount + c.sameChannelRetryCount
		ignoredErrors = c.finalIgnoredErrorCount + c.retryIgnoredFailCount
		effectiveTotal = c.successCount + effectiveErrors
		rawTotal = effectiveTotal + ignoredErrors
		if includeIgnored {
			displayErrors = effectiveErrors + ignoredErrors
			displayTotal = rawTotal
			retrySwitchOut = c.retryFailCount + c.retryIgnoredFailCount
		} else {
			displayErrors = effectiveErrors
			displayTotal = effectiveTotal
			retrySwitchOut = c.retryFailCount
		}
		channelRetries := c.sameChannelRetryCount + retrySwitchOut
		retryRate = percentPtr(channelRetries, displayTotal)
	} else {
		effectiveErrors = c.finalErrorCount
		ignoredErrors = c.finalIgnoredErrorCount
		effectiveTotal = c.successCount + effectiveErrors
		rawTotal = effectiveTotal + ignoredErrors
		if includeIgnored {
			displayErrors = effectiveErrors + ignoredErrors
			displayTotal = rawTotal
			retriedReqs = c.retriedSuccessCount + c.retriedFinalErrorCount + c.retriedIgnoredErrorCount
		} else {
			displayErrors = effectiveErrors
			displayTotal = effectiveTotal
			retriedReqs = c.retriedSuccessCount + c.retriedFinalErrorCount
		}
		retrySwitchOut = c.retryFailCount
		if includeIgnored {
			retrySwitchOut += c.retryIgnoredFailCount
		}
		retryRate = percentPtr(retriedReqs, displayTotal)
		retryRecovery = percentPtr(c.retriedSuccessCount, retriedReqs)
	}

	effectiveRate := percentPtr(c.successCount, effectiveTotal)
	rawRate := percentPtr(c.successCount, rawTotal)
	activeRate := effectiveRate
	if includeIgnored {
		activeRate = rawRate
	}

	cacheInput := c.cacheInputTokens
	cacheRead := c.cacheReadTokens
	cacheWrite := c.cacheWriteTokens
	if excludeUncached {
		cacheInput = c.cachedOnlyInputTokens
		cacheRead = c.cachedOnlyReadTokens
		cacheWrite = c.cachedOnlyWriteTokens
	}
	cacheHitRate := percentPtr(cacheRead, cacheInput)
	cacheWriteRate := percentPtr(cacheWrite, cacheInput)
	cacheTotalRate := percentPtr(cacheRead+cacheWrite, cacheInput)

	var avgLatencyMs int64
	if c.useTimeCount > 0 {
		avgLatencyMs = c.useTimeSumMs / c.useTimeCount
	}
	var avgTtftMs int64
	if c.ttftCount > 0 {
		avgTtftMs = c.ttftSumMs / c.ttftCount
	}

	status := EvaluateHealthStatus(displayTotal, c.successCount, displayErrors, activeRate, retryRate)

	return MetricSummary{
		HealthStatus:        status,
		TotalCount:          displayTotal,
		SuccessCount:        c.successCount,
		ErrorCount:          displayErrors,
		IgnoredErrors:       ignoredErrors,
		SuccessRate:         activeRate,
		RawSuccessRate:      rawRate,
		AvgLatencyMs:        avgLatencyMs,
		LatencySampleCount:  c.useTimeCount,
		AvgTtftMs:           avgTtftMs,
		TtftSampleCount:     c.ttftCount,
		CacheHitRate:        cacheHitRate,
		CacheWriteRate:      cacheWriteRate,
		CacheTotalRate:      cacheTotalRate,
		CacheInputTokens:    cacheInput,
		CacheReadTokens:     cacheRead,
		CacheWriteTokens:    cacheWrite,
		CacheSampleCount:    c.cacheSampleCount,
		CachedRequestCount:  c.cachedRequestCount,
		RetriedRequestCount: retriedReqs,
		RetriedSuccessCount: c.retriedSuccessCount,
		RetryRate:           retryRate,
		RetryRecoveryRate:   retryRecovery,
		SameChannelRetries:  c.sameChannelRetryCount,
		CrossChannelRetries: c.crossChannelRetryCount,
		RetrySwitchOutCount: retrySwitchOut,
	}
}

type channelCatalog struct {
	byId    map[int]*model.HealthMonitorChannelMeta
	byGroup map[string][]*model.HealthMonitorChannelMeta
	groups  map[string]struct{}
}

func loadChannelCatalog() (*channelCatalog, error) {
	cat := &channelCatalog{
		byId:    make(map[int]*model.HealthMonitorChannelMeta),
		byGroup: make(map[string][]*model.HealthMonitorChannelMeta),
		groups:  make(map[string]struct{}),
	}
	for group := range ratio_setting.GetGroupRatioCopy() {
		trimmed := strings.TrimSpace(group)
		if trimmed != "" {
			cat.groups[trimmed] = struct{}{}
		}
	}
	channels, err := model.ListHealthMonitorChannels()
	if err != nil {
		return nil, err
	}
	for i := range channels {
		ch := &channels[i]
		cat.byId[ch.Id] = ch
		for _, g := range ch.GetGroups() {
			trimmed := strings.TrimSpace(g)
			if trimmed == "" {
				continue
			}
			cat.groups[trimmed] = struct{}{}
			cat.byGroup[trimmed] = append(cat.byGroup[trimmed], ch)
		}
	}
	return cat, nil
}

func isCollectorSyncingCrossInstance() bool {
	if IsSyncing() {
		return true
	}
	active, err := model.HasActiveHealthMonitorTask()
	return err == nil && active
}

func loadCollectorStatus() (CollectorStatus, error) {
	state, err := model.GetHealthMonitorState()
	if err != nil {
		return CollectorStatus{}, err
	}
	return CollectorStatus{
		LogConsumeEnabled:   common.LogConsumeEnabled,
		ErrorLogEnabled:     constant.ErrorLogEnabled,
		BackfillCompleted:   state.BackfillCompletedAt > 0,
		BackfillCompletedAt: state.BackfillCompletedAt,
		Syncing:             isCollectorSyncingCrossInstance(),
		LastSyncAt:          state.LastSyncAt,
		LastSyncError:       state.LastSyncError,
		LastProcessedRows:   state.LastProcessedRows,
	}, nil
}

// QueryOverview returns global KPIs, collector readiness, available models, and the sorted group list.
func QueryOverview(params QueryParams) (*OverviewResponse, error) {
	nowTs := params.NowTs
	if nowTs <= 0 {
		nowTs = time.Now().Unix()
	}
	window := ResolveWindow(params.Window, nowTs)

	collectorStatus, err := loadCollectorStatus()
	if err != nil {
		return nil, err
	}
	catalog, err := loadChannelCatalog()
	if err != nil {
		return nil, err
	}
	groupAggs, err := model.QueryHealthMonitorGroupAggs(window.Granularity, window.StartTs, window.EndTs, strings.TrimSpace(params.Model))
	if err != nil {
		return nil, err
	}
	models, err := model.QueryHealthMonitorDistinctModels(window.Granularity, window.StartTs, window.EndTs, "")
	if err != nil {
		return nil, err
	}
	if models == nil {
		models = []string{}
	}

	var globalCounters aggCounters
	groupCounters := make(map[string]aggCounters, len(groupAggs))
	for _, agg := range groupAggs {
		globalCounters.addAgg(agg)
		gc := groupCounters[agg.GroupName]
		gc.addAgg(agg)
		groupCounters[agg.GroupName] = gc
		catalog.groups[agg.GroupName] = struct{}{}
	}

	groupItems := make([]GroupHealthItem, 0, len(catalog.groups))
	for groupName := range catalog.groups {
		counters := groupCounters[groupName]
		chList := catalog.byGroup[groupName]
		enabledCount := 0
		for _, ch := range chList {
			if ch.Status == common.ChannelStatusEnabled {
				enabledCount++
			}
		}
		groupItems = append(groupItems, GroupHealthItem{
			Group:               groupName,
			EnabledChannelCount: enabledCount,
			TotalChannelCount:   len(chList),
			MetricSummary:       counters.toSummary(false, params.IncludeIgnored, params.ExcludeUncached),
		})
	}

	sort.Slice(groupItems, func(i, j int) bool {
		ri := healthStatusSortRank(groupItems[i].HealthStatus)
		rj := healthStatusSortRank(groupItems[j].HealthStatus)
		if ri != rj {
			return ri < rj
		}
		if groupItems[i].TotalCount != groupItems[j].TotalCount {
			return groupItems[i].TotalCount > groupItems[j].TotalCount
		}
		return groupItems[i].Group < groupItems[j].Group
	})

	return &OverviewResponse{
		Collector:       collectorStatus,
		Window:          window,
		Summary:         globalCounters.toSummary(false, params.IncludeIgnored, params.ExcludeUncached),
		Groups:          groupItems,
		AvailableModels: models,
	}, nil
}

// QueryDetail returns trend series, channel list, model breakdown, and top error patterns
// for either global scope (group==""), group scope (group!=""), or channel scope (channelId!=nil).
func QueryDetail(params QueryParams) (*DetailResponse, error) {
	nowTs := params.NowTs
	if nowTs <= 0 {
		nowTs = time.Now().Unix()
	}
	window := ResolveWindow(params.Window, nowTs)
	groupName := strings.TrimSpace(params.Group)
	modelName := strings.TrimSpace(params.Model)
	errorKind := normalizeErrorKind(params.ErrorKind)

	isChannelScope := params.ChannelId != nil && *params.ChannelId > 0
	scope := "global"
	if isChannelScope {
		scope = "channel"
	} else if groupName != "" {
		scope = "group"
	}

	catalog, err := loadChannelCatalog()
	if err != nil {
		return nil, err
	}

	trendAggs, err := model.QueryHealthMonitorTrendAggs(window.Granularity, window.StartTs, window.EndTs, groupName, params.ChannelId, modelName)
	if err != nil {
		return nil, err
	}
	modelAggs, err := model.QueryHealthMonitorModelAggs(window.Granularity, window.StartTs, window.EndTs, groupName, params.ChannelId, modelName)
	if err != nil {
		return nil, err
	}
	var channelAggs []model.HealthMonitorBucketAgg
	if !isChannelScope {
		channelAggs, err = model.QueryHealthMonitorChannelAggs(window.Granularity, window.StartTs, window.EndTs, groupName, modelName)
		if err != nil {
			return nil, err
		}
	}
	errorAggs, totalErrCount, err := model.QueryHealthMonitorErrorAggs(
		window.Granularity,
		window.StartTs,
		window.EndTs,
		groupName,
		params.ChannelId,
		modelName,
		params.IncludeIgnored,
		errorKind,
		MaxErrorSummaryItems,
	)
	if err != nil {
		return nil, err
	}

	var targetCounters aggCounters
	trendByTs := make(map[int64]aggCounters, len(trendAggs))
	for _, agg := range trendAggs {
		targetCounters.addAgg(agg)
		tc := trendByTs[agg.BucketTs]
		tc.addAgg(agg)
		trendByTs[agg.BucketTs] = tc
	}

	// Build aligned trend points across [StartTs, EndTs].
	trend := make([]TrendPoint, 0, window.BucketCount)
	step := int64(window.Granularity)
	for ts := window.StartTs; ts <= window.EndTs; ts += step {
		counters := trendByTs[ts]
		summary := counters.toSummary(isChannelScope, params.IncludeIgnored, params.ExcludeUncached)
		retryCount := summary.RetriedRequestCount
		if isChannelScope {
			retryCount = summary.SameChannelRetries + summary.RetrySwitchOutCount
		}
		trend = append(trend, TrendPoint{
			Ts:           ts,
			TotalCount:   summary.TotalCount,
			SuccessCount: summary.SuccessCount,
			ErrorCount:   summary.ErrorCount,
			RetryCount:   retryCount,
			SuccessRate:  summary.SuccessRate,
			CacheHitRate: summary.CacheHitRate,
			RetryRate:    summary.RetryRate,
			AvgTtftMs:    summary.AvgTtftMs,
		})
	}

	// Build channels list (populated for global and group scopes).
	channelCounters := make(map[int]*aggCounters, len(channelAggs))
	for _, agg := range channelAggs {
		cc := &aggCounters{}
		cc.addAgg(agg)
		channelCounters[agg.ChannelId] = cc
	}
	channels := buildChannelHealthItems(catalog, groupName, channelCounters, params.IncludeIgnored, params.ExcludeUncached, isChannelScope)

	// Build model breakdown list.
	modelCounters := make(map[string]*aggCounters, len(modelAggs))
	for _, agg := range modelAggs {
		mKey := agg.ModelName
		if mKey == "" {
			mKey = "unknown"
		}
		mc, ok := modelCounters[mKey]
		if !ok {
			mc = &aggCounters{}
			modelCounters[mKey] = mc
		}
		mc.addAgg(agg)
	}
	modelItems := make([]ModelHealthItem, 0, len(modelCounters))
	for mName, mc := range modelCounters {
		modelItems = append(modelItems, ModelHealthItem{
			ModelName:     mName,
			MetricSummary: mc.toSummary(isChannelScope, params.IncludeIgnored, params.ExcludeUncached),
		})
	}
	sort.Slice(modelItems, func(i, j int) bool {
		ri := healthStatusSortRank(modelItems[i].HealthStatus)
		rj := healthStatusSortRank(modelItems[j].HealthStatus)
		if ri != rj {
			return ri < rj
		}
		if modelItems[i].TotalCount != modelItems[j].TotalCount {
			return modelItems[i].TotalCount > modelItems[j].TotalCount
		}
		return modelItems[i].ModelName < modelItems[j].ModelName
	})

	// Map SQL-aggregated error summaries into response DTOs.
	errItems := make([]ErrorSummaryItem, 0, len(errorAggs))
	for _, agg := range errorAggs {
		chName := ""
		if agg.ChannelId > 0 {
			if ch, exists := catalog.byId[agg.ChannelId]; exists {
				chName = ch.Name
			} else {
				chName = fmt.Sprintf("#%d", agg.ChannelId)
			}
		}
		var share float64
		if totalErrCount > 0 {
			share = roundTwoDecimals(float64(agg.TotalCount) / float64(totalErrCount) * 100)
		}
		errItems = append(errItems, ErrorSummaryItem{
			FingerprintHash:   agg.FingerprintHash,
			StatusCode:        agg.StatusCode,
			ErrorType:         agg.ErrorType,
			ErrorCode:         agg.ErrorCode,
			NormalizedMessage: agg.NormalizedMessage,
			SampleMessage:     agg.SampleMessage,
			SampleRequestId:   agg.SampleRequestId,
			IsRetryError:      agg.IsRetryError,
			IsIgnored:         agg.IsIgnored,
			IsRetryExhausted:  agg.IsRetryExhausted,
			IsGroupLevel:      agg.ChannelId == 0,
			GroupName:         agg.GroupName,
			ChannelId:         agg.ChannelId,
			ChannelName:       chName,
			ModelName:         agg.ModelName,
			Count:             agg.TotalCount,
			Share:             share,
			LastSeenAt:        agg.MaxLastSeenAt,
		})
	}

	resp := &DetailResponse{
		Window:          window,
		Scope:           scope,
		Group:           groupName,
		Target:          targetCounters.toSummary(isChannelScope, params.IncludeIgnored, params.ExcludeUncached),
		Trend:           trend,
		Channels:        channels,
		Models:          modelItems,
		Errors:          errItems,
		TotalErrorCount: totalErrCount,
	}
	if isChannelScope {
		chId := *params.ChannelId
		resp.ChannelId = chId
		if ch, ok := catalog.byId[chId]; ok {
			resp.ChannelName = ch.Name
		} else {
			resp.ChannelName = fmt.Sprintf("#%d", chId)
			resp.ChannelDeleted = true
		}
	}
	return resp, nil
}

func buildChannelHealthItems(
	catalog *channelCatalog,
	groupName string,
	channelCounters map[int]*aggCounters,
	includeIgnored bool,
	excludeUncached bool,
	isChannelScope bool,
) []ChannelHealthItem {
	if isChannelScope {
		return []ChannelHealthItem{}
	}

	seen := make(map[int]struct{})
	items := make([]ChannelHealthItem, 0)

	addConfiguredChannel := func(ch *model.HealthMonitorChannelMeta) {
		if ch == nil {
			return
		}
		if _, ok := seen[ch.Id]; ok {
			return
		}
		seen[ch.Id] = struct{}{}
		var counters aggCounters
		if cc, ok := channelCounters[ch.Id]; ok {
			counters = *cc
		}
		groups := ch.GetGroups()
		var priority int64
		if ch.Priority != nil {
			priority = *ch.Priority
		}
		var weight uint
		if ch.Weight != nil {
			weight = *ch.Weight
		}
		items = append(items, ChannelHealthItem{
			ChannelId:     ch.Id,
			ChannelName:   ch.Name,
			ChannelType:   ch.Type,
			Status:        ch.Status,
			Priority:      priority,
			Weight:        weight,
			Groups:        groups,
			MultiGroup:    len(groups) > 1,
			MetricSummary: counters.toSummary(true, includeIgnored, excludeUncached),
		})
	}

	if groupName != "" {
		for _, ch := range catalog.byGroup[groupName] {
			addConfiguredChannel(ch)
		}
	} else {
		for _, ch := range catalog.byId {
			addConfiguredChannel(ch)
		}
	}

	// Include historical traffic from deleted channels or channels later removed from this group.
	for chId, cc := range channelCounters {
		if _, ok := seen[chId]; ok {
			continue
		}
		seen[chId] = struct{}{}
		item := ChannelHealthItem{
			ChannelId:     chId,
			ChannelName:   fmt.Sprintf("#%d", chId),
			Deleted:       true,
			Groups:        []string{},
			MetricSummary: cc.toSummary(true, includeIgnored, excludeUncached),
		}
		if ch, exists := catalog.byId[chId]; exists {
			groups := ch.GetGroups()
			item.ChannelName = ch.Name
			item.ChannelType = ch.Type
			item.Status = ch.Status
			item.Groups = groups
			item.MultiGroup = len(groups) > 1
			item.Deleted = false
			item.RemovedFromGroup = groupName != ""
			if ch.Priority != nil {
				item.Priority = *ch.Priority
			}
			if ch.Weight != nil {
				item.Weight = *ch.Weight
			}
		}
		items = append(items, item)
	}

	sort.Slice(items, func(i, j int) bool {
		ri := healthStatusSortRank(items[i].HealthStatus)
		rj := healthStatusSortRank(items[j].HealthStatus)
		if ri != rj {
			return ri < rj
		}
		if items[i].TotalCount != items[j].TotalCount {
			return items[i].TotalCount > items[j].TotalCount
		}
		if items[i].Deleted != items[j].Deleted {
			return !items[i].Deleted
		}
		return items[i].ChannelId < items[j].ChannelId
	})
	return items
}

func normalizeErrorKind(kind string) string {
	switch strings.TrimSpace(kind) {
	case ErrorKindFinal:
		return ErrorKindFinal
	case ErrorKindRetry:
		return ErrorKindRetry
	default:
		return ErrorKindAll
	}
}

// QueryRecentErrors fetches raw recent error/retry logs directly from LOG_DB for drawer inspection.
// When client-ignored errors are excluded, it scans up to 5 bounded pages so bursts of ignored 400s
// do not hide recent effective upstream failures.
func QueryRecentErrors(params RecentErrorsParams) (*RecentErrorsResponse, error) {
	nowTs := params.NowTs
	if nowTs <= 0 {
		nowTs = time.Now().Unix()
	}
	window := ResolveWindow(params.Window, nowTs)
	limit := params.Limit
	if limit <= 0 {
		limit = DefaultRecentErrors
	}
	if limit > MaxRecentErrors {
		limit = MaxRecentErrors
	}
	errorKind := normalizeErrorKind(params.ErrorKind)

	catalog, err := loadChannelCatalog()
	if err != nil {
		return nil, err
	}

	pageSize := limit
	maxPages := 1
	if !params.IncludeIgnored {
		pageSize = max(limit*2, 100)
		maxPages = 5
	}

	items := make([]RecentErrorItem, 0, limit)
	for page := 0; page < maxPages && len(items) < limit; page++ {
		rawRows, err := model.QueryHealthMonitorRecentErrorLogs(
			window.StartTs,
			nowTs,
			strings.TrimSpace(params.Group),
			params.ChannelId,
			strings.TrimSpace(params.Model),
			errorKind,
			pageSize,
			page*pageSize,
		)
		if err != nil {
			return nil, err
		}
		if len(rawRows) == 0 {
			break
		}

		for _, row := range rawRows {
			var other parsedLogOther
			if strings.TrimSpace(row.Other) != "" {
				_ = common.UnmarshalJsonStr(row.Other, &other)
			}
			isRetry := row.Type == model.LogTypeRetry
			statusCode, errType, errCode, effectiveMsg := extractErrorDetails(model.HealthMonitorLogRow{
				Content: row.Content,
				Other:   row.Other,
			}, other)
			isRetryExhausted := !isRetry && row.ChannelId == 0 && other.AdminInfo != nil && strings.TrimSpace(other.AdminInfo.RetryExhaustedReason) != ""
			ignored := ShouldIgnoreErrorLog(statusCode, errType, errCode, effectiveMsg)
			if !params.IncludeIgnored && ignored {
				continue
			}

			chName := ""
			if row.ChannelId > 0 {
				if ch, ok := catalog.byId[row.ChannelId]; ok {
					chName = ch.Name
				} else {
					chName = fmt.Sprintf("#%d", row.ChannelId)
				}
			}

			realErr := ""
			retryReason := ""
			if other.AdminInfo != nil {
				realErr = strings.TrimSpace(other.AdminInfo.RealError)
				retryReason = strings.TrimSpace(other.AdminInfo.RetryExhaustedReason)
			}

			items = append(items, RecentErrorItem{
				Id:                row.Id,
				CreatedAt:         row.CreatedAt,
				LogType:           row.Type,
				IsRetryError:      isRetry,
				IsIgnored:         ignored,
				IsRetryExhausted:  isRetryExhausted,
				IsGroupLevel:      row.ChannelId == 0,
				GroupName:         normalizeGroupName(row.Group),
				ChannelId:         row.ChannelId,
				ChannelName:       chName,
				ModelName:         row.ModelName,
				Username:          row.Username,
				TokenName:         row.TokenName,
				UseTime:           row.UseTime,
				IsStream:          row.IsStream,
				RequestId:         row.RequestId,
				UpstreamRequestId: row.UpstreamRequestId,
				StatusCode:        statusCode,
				ErrorType:         errType,
				ErrorCode:         errCode,
				Message:           strings.TrimSpace(row.Content),
				RealError:         realErr,
				RetryReason:       retryReason,
				UseChannel:        parseUseChannelStrings(other),
			})
			if len(items) >= limit {
				break
			}
		}

		if len(rawRows) < pageSize {
			break
		}
	}

	return &RecentErrorsResponse{
		Window: window,
		Items:  items,
	}, nil
}
