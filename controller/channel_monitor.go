package controller

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/channelmonitor"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/channel_monitoring_setting"

	"github.com/gin-gonic/gin"
)

const (
	channelMonitorProbeConcurrency = 5
	channelMonitorProbeMinTimeout  = 90 * time.Second
	channelMonitorProbeMaxTimeout  = 180 * time.Second
)

type channelMonitorProbeSummary struct {
	Monitors int `json:"monitors"`
	Probed   int `json:"probed"`
	Failed   int `json:"failed"`
}

type channelMonitorProbeJob struct {
	monitor        channelmonitor.Monitor
	probeStartTs   int64
	probeStartNano int64
	resetAt        int64
}

// runChannelMonitorProbeTask 先确保新监控项完成首次 24 小时历史日志回填，
// 再对空闲的监控分组使用配置的测试模型并发发出最小 token 探测，
// 按生产选渠与重试策略回退并将结果归入发起探测时的 5 分钟目标桶（成功即记该 5 分钟格成功率为 100%）。
func runChannelMonitorProbeTask(ctx context.Context, report func(processed, total int)) (channelMonitorProbeSummary, error) {
	summary := channelMonitorProbeSummary{}
	setting := channel_monitoring_setting.GetSetting()
	if !setting.Enabled {
		return summary, nil
	}

	monitors := channelmonitor.EnabledMonitors()
	summary.Monitors = len(monitors)
	if len(monitors) == 0 {
		return summary, nil
	}

	channelmonitor.EnsureBackfilled(ctx, monitors)

	probeUserID, err := resolveChannelTestUserID(nil)
	if err != nil {
		return summary, err
	}

	monitorIds := make([]string, 0, len(monitors))
	for _, monitor := range monitors {
		monitorIds = append(monitorIds, monitor.Id)
	}
	states, err := model.GetChannelMonitorStates(monitorIds)
	if err != nil {
		return summary, err
	}
	stateById := make(map[string]model.ChannelMonitorState, len(states))
	for _, state := range states {
		stateById[state.MonitorId] = state
	}

	windowSeconds := int64(setting.SampleWindowSeconds)
	idleSeconds := int64(setting.ProbeIntervalSeconds)
	graceSeconds := int64(channel_monitoring_setting.ProbeGraceSeconds)
	probeTimeout := channelMonitorProbeTimeout(setting.SlowThresholdMs)

	idleJobs := make([]channelMonitorProbeJob, 0, len(monitors))
	processed := 0

	for _, monitor := range monitors {
		if ctx.Err() != nil {
			break
		}

		state := stateById[monitor.Id]
		uninitialized := state.BackfilledAt == 0 && state.ResetAt == 0 && state.CacheResetAt == 0
		if channelmonitor.IsBackfilling(monitor.Id) || (uninitialized && channelmonitor.IsBackfillRunning()) {
			processed++
			if report != nil {
				report(processed, len(monitors))
			}
			continue
		}

		nowTime := time.Now()
		now := nowTime.Unix()
		currentBucket := now - (now % windowSeconds)

		// 用户流量优先：当前 5 分钟格已有本节点或集群其它节点的流式样本时跳过；
		// 仅当当前 5 分钟格为空且满足「首次采样或重置后 / 距上次活动满探测间隔 /
		// （默认 <=5m 探测间隔时）进入新 5 分钟格满 60 秒」时补发最小 token 探测。
		hotLatest := channelmonitor.LatestHotSampleTs(monitor.Id)
		lastActivityTs := max(state.LastBeatTs, hotLatest)
		hasCurrentBucketActivity := channelmonitor.HasActivityInBucket(monitor.Id, currentBucket) ||
			state.LastBeatTs >= currentBucket ||
			channelmonitor.HasClusterBucketActivity(monitor.Id, currentBucket)

		if !isChannelMonitorIdleForProbe(now, currentBucket, windowSeconds, idleSeconds, graceSeconds, lastActivityTs, hasCurrentBucketActivity) {
			processed++
			if report != nil {
				report(processed, len(monitors))
			}
			continue
		}

		idleJobs = append(idleJobs, channelMonitorProbeJob{
			monitor:        monitor,
			probeStartTs:   now,
			probeStartNano: nowTime.UnixNano(),
			resetAt:        state.ResetAt,
		})
	}

	if len(idleJobs) == 0 || ctx.Err() != nil {
		return summary, nil
	}

	jobCh := make(chan channelMonitorProbeJob, len(idleJobs))
	for _, job := range idleJobs {
		jobCh <- job
	}
	close(jobCh)

	workers := min(len(idleJobs), channelMonitorProbeConcurrency)
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		recorded bool
	)

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobCh {
				if ctx.Err() != nil {
					return
				}

				probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
				outcome := probeChannelMonitorGroupWithParent(probeCtx, ctx, job.monitor, probeUserID)
				cancel()

				if !channelmonitor.WasResetAfter(job.monitor.Id, job.probeStartNano) {
					sampleTs := job.probeStartTs
					if job.resetAt > 0 && sampleTs <= job.resetAt {
						sampleTs = job.resetAt + 1
					}

					mu.Lock()
					switch {
					case outcome.noAvailableChannel:
						// 分组内没有可用渠道时用户请求同样会失败，记一次失败 beat。
						channelmonitor.RecordProbeResultAt(job.monitor.Id, false, 0, 0, sampleTs)
						summary.Failed++
						recorded = true
					case outcome.skipped:
						// 跳过不可探活的模型/渠道或父任务取消。
					case outcome.probed && outcome.success:
						summary.Probed++
						channelmonitor.RecordProbeResultAt(job.monitor.Id, true, outcome.ttftMs, outcome.winningChannel.Id, sampleTs)
						recorded = true
					case outcome.probed:
						summary.Probed++
						if !outcome.ignored {
							summary.Failed++
							channelmonitor.RecordProbeResultAt(job.monitor.Id, false, 0, outcome.lastChannelId, sampleTs)
							recorded = true
						}
					}
					processed++
					if report != nil {
						report(processed, len(monitors))
					}
					mu.Unlock()
				} else {
					mu.Lock()
					processed++
					if report != nil {
						report(processed, len(monitors))
					}
					mu.Unlock()
				}

				if outcome.probed && common.RequestInterval > 0 {
					timer := time.NewTimer(common.RequestInterval)
					select {
					case <-ctx.Done():
						timer.Stop()
						return
					case <-timer.C:
					}
				}
			}
		}()
	}

	wg.Wait()
	if recorded {
		channelmonitor.InvalidateStatusCache()
	}

	return summary, nil
}

func isChannelMonitorIdleForProbe(
	now int64,
	currentBucket int64,
	windowSeconds int64,
	idleSeconds int64,
	graceSeconds int64,
	lastActivityTs int64,
	hasCurrentBucketActivity bool,
) bool {
	if hasCurrentBucketActivity {
		return false
	}
	if lastActivityTs == 0 || now-lastActivityTs >= idleSeconds {
		return true
	}
	return idleSeconds <= windowSeconds && now-currentBucket >= graceSeconds
}

func channelMonitorProbeTimeout(slowThresholdMs int) time.Duration {
	timeout := time.Duration(slowThresholdMs)*time.Millisecond + 30*time.Second
	if timeout < channelMonitorProbeMinTimeout {
		return channelMonitorProbeMinTimeout
	}
	if timeout > channelMonitorProbeMaxTimeout {
		return channelMonitorProbeMaxTimeout
	}
	return timeout
}

type channelMonitorProbeResult struct {
	success bool
	ignored bool
	ttftMs  int
}

type channelMonitorGroupProbeOutcome struct {
	noAvailableChannel bool
	skipped            bool
	probed             bool
	success            bool
	ignored            bool
	ttftMs             int
	winningChannel     *model.Channel
	lastChannelId      int
	attemptedChannels  []*model.Channel
}

// probeChannelMonitorGroup 按生产选渠与重试策略（单渠道重试 + 跨渠道/多 Key 排除 +
// 全局 RetryTimes 上限）对整个监控分组执行最小 token 流式探测。不写消费/错误日志，也不触发自动禁用。
func probeChannelMonitorGroup(ctx context.Context, monitor channelmonitor.Monitor, probeUserID int) channelMonitorGroupProbeOutcome {
	return probeChannelMonitorGroupWithParent(ctx, ctx, monitor, probeUserID)
}

func probeChannelMonitorGroupWithParent(probeCtx context.Context, parentCtx context.Context, monitor channelmonitor.Monitor, probeUserID int) channelMonitorGroupProbeOutcome {
	if shouldSkipChannelMonitorSyntheticProbe(nil, monitor.Model) {
		return channelMonitorGroupProbeOutcome{skipped: true}
	}

	requestPath := channelMonitorRequestPath(monitor.Model, monitor.ProbeEndpointType)
	selectCtx := newChannelMonitorSelectionContext(probeCtx, monitor, requestPath)
	retryParam := &service.RetryParam{
		Ctx:         selectCtx,
		TokenGroup:  monitor.Group,
		ModelName:   monitor.Model,
		RequestPath: requestPath,
		Retry:       common.GetPointer(0),
	}

	maxRetries := max(common.RetryTimes, 0)
	attemptedChannels := make([]*model.Channel, 0, maxRetries+1)
	seenChannelIds := make(map[int]struct{}, maxRetries+1)
	attemptCount := 0
	skippedChannelCount := 0
	hasCountableFailure := false
	lastChannelId := 0
	probeMaxTokens := channelMonitorProbeMaxTokens(monitor.Model)

	for ; retryParam.GetRetry() <= maxRetries; retryParam.IncreaseRetry() {
		if parentCtx.Err() != nil {
			break
		}
		if probeCtx.Err() != nil {
			if attemptCount > 0 {
				hasCountableFailure = true
			}
			break
		}

		channel, _, selectErr := service.CacheGetRandomSatisfiedChannel(retryParam)
		if selectErr != nil || channel == nil {
			if attemptCount == 0 && skippedChannelCount == 0 && len(attemptedChannels) == 0 {
				reason := fmt.Sprintf("no channel available for group %s model %s", monitor.Group, monitor.Model)
				if selectErr != nil {
					reason = selectErr.Error()
				}
				common.SysError(fmt.Sprintf("channel monitor %s has no available channel: %s", monitor.Id, reason))
				return channelMonitorGroupProbeOutcome{noAvailableChannel: true}
			}
			break
		}

		if _, seen := seenChannelIds[channel.Id]; !seen {
			seenChannelIds[channel.Id] = struct{}{}
			attemptedChannels = append(attemptedChannels, channel)
		}

		endpointType, endpointSupported := resolveChannelMonitorProbeEndpoint(channel, monitor)
		if shouldSkipChannelMonitorSyntheticProbe(channel, monitor.Model) || !endpointSupported {
			skippedChannelCount++
			retryParam.RecordFailedChannel(channel.Id, false, 0)
			continue
		}

		var (
			pinned *channelTestPinnedKey
			result testResult
		)
		for channelRetried := 0; ; channelRetried++ {
			attemptCount++
			lastChannelId = channel.Id
			result = testChannel(probeCtx, channel, probeUserID, monitor.Model, endpointType, true, channelTestOptions{
				group:          monitor.Group,
				skipConsumeLog: true,
				maxTokens:      probeMaxTokens,
				retryExclusion: retryParam.Exclusion,
				pinnedKey:      pinned,
			})
			single := channelMonitorProbeResultFromTest(result)
			if single.success {
				return channelMonitorGroupProbeOutcome{
					probed:            true,
					success:           true,
					ttftMs:            single.ttftMs,
					winningChannel:    channel,
					lastChannelId:     channel.Id,
					attemptedChannels: attemptedChannels,
				}
			}
			if parentCtx.Err() != nil {
				return channelMonitorGroupProbeOutcome{
					skipped:           true,
					attemptedChannels: attemptedChannels,
				}
			}
			if probeCtx.Err() != nil {
				return channelMonitorGroupProbeOutcome{
					probed:            true,
					success:           false,
					ignored:           false,
					lastChannelId:     lastChannelId,
					attemptedChannels: attemptedChannels,
				}
			}
			if !single.ignored {
				hasCountableFailure = true
			}
			if pinned == nil && result.context != nil {
				pinned = &channelTestPinnedKey{
					key:        common.GetContextKeyString(result.context, constant.ContextKeyChannelKey),
					isMultiKey: common.GetContextKeyBool(result.context, constant.ContextKeyChannelIsMultiKey),
					keyIndex:   common.GetContextKeyInt(result.context, constant.ContextKeyChannelMultiKeyIndex),
				}
			}

			apiErr := probeAttemptAPIError(result)
			if result.context == nil {
				break
			}
			channelRetry := service.GetChannelRetryPolicy(result.context)
			if !shouldRetrySameChannel(result.context, result.relayFormat, channelRetry, channel.GetAutoBan(), apiErr, channelRetried) {
				break
			}
			if !channelRetry.WaitBeforeRetry(probeCtx) {
				if parentCtx.Err() != nil {
					return channelMonitorGroupProbeOutcome{
						skipped:           true,
						attemptedChannels: attemptedChannels,
					}
				}
				return channelMonitorGroupProbeOutcome{
					probed:            true,
					success:           false,
					ignored:           false,
					lastChannelId:     lastChannelId,
					attemptedChannels: attemptedChannels,
				}
			}
		}

		if parentCtx.Err() != nil {
			return channelMonitorGroupProbeOutcome{
				skipped:           true,
				attemptedChannels: attemptedChannels,
			}
		}
		if probeCtx.Err() != nil {
			return channelMonitorGroupProbeOutcome{
				probed:            true,
				success:           false,
				ignored:           false,
				lastChannelId:     lastChannelId,
				attemptedChannels: attemptedChannels,
			}
		}

		isMultiKey := channel.ChannelInfo.IsMultiKey
		keyIndex := 0
		if pinned != nil {
			isMultiKey = pinned.isMultiKey
			keyIndex = pinned.keyIndex
		}
		retryParam.RecordFailedChannel(channel.Id, isMultiKey, keyIndex)

		apiErr := probeAttemptAPIError(result)
		willRetry := retryParam.HasNextIteration(maxRetries) &&
			result.context != nil &&
			shouldRetry(result.context, result.relayFormat, apiErr, maxRetries-retryParam.GetRetry())
		if !willRetry {
			break
		}
	}

	if parentCtx.Err() != nil || attemptCount == 0 {
		return channelMonitorGroupProbeOutcome{
			skipped:           true,
			attemptedChannels: attemptedChannels,
		}
	}

	return channelMonitorGroupProbeOutcome{
		probed:            true,
		success:           false,
		ignored:           !hasCountableFailure,
		lastChannelId:     lastChannelId,
		attemptedChannels: attemptedChannels,
	}
}

func probeAttemptAPIError(result testResult) *types.NewAPIError {
	if result.newAPIError != nil {
		return service.NormalizeViolationFeeError(result.newAPIError)
	}
	if result.localErr != nil {
		return types.NewOpenAIError(result.localErr, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
	}
	return nil
}

func channelMonitorProbeResultFromTest(result testResult) channelMonitorProbeResult {
	if result.newAPIError != nil && channelmonitor.IsExcludedMonitorStatusError(result.newAPIError) {
		return channelMonitorProbeResult{ignored: true}
	}
	if result.localErr != nil || result.newAPIError != nil {
		return channelMonitorProbeResult{}
	}
	return channelMonitorProbeResult{success: true, ttftMs: result.ttftMs}
}

func newChannelMonitorSelectionContext(ctx context.Context, monitor channelmonitor.Monitor, requestPath string) *gin.Context {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	targetPath := requestPath
	if targetPath == "" {
		targetPath = "/v1/chat/completions"
	}
	c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, targetPath, nil)
	common.SetContextKey(c, constant.ContextKeyUserGroup, monitor.Group)
	common.SetContextKey(c, constant.ContextKeyUsingGroup, monitor.Group)
	return c
}

// channelMonitorProbeMaxTokens 为常规对话模型使用最小 16 token 探活预算，
// 但对 Gemini 及 thinking 思考模型放开至测试默认安全上限，避免因思考预算不足触发 400 或空响应。
func channelMonitorProbeMaxTokens(modelName string) *uint {
	lower := strings.ToLower(strings.TrimSpace(modelName))
	if strings.Contains(lower, "gemini") || strings.Contains(lower, "thinking") {
		return nil
	}
	return common.GetPointer(uint(16))
}

// channelMonitorRequestPath 按显式探活端点或模型名推导选渠路径。
// 自动模式下，仅对明确 Responses-only 模型限定 /v1/responses，其余返回空路径，
// 让仅配置了 /v1/messages 或 /v1beta 等路由的 AdvancedCustom 渠道也能被正确选中。
func channelMonitorRequestPath(modelName string, probeEndpointType string) string {
	trimmed := strings.TrimSpace(modelName)
	switch strings.TrimSpace(probeEndpointType) {
	case channelmonitor.ProbeEndpointOpenAI:
		return "/v1/chat/completions"
	case channelmonitor.ProbeEndpointOpenAIResponse:
		return "/v1/responses"
	case channelmonitor.ProbeEndpointAnthropic:
		return "/v1/messages"
	case channelmonitor.ProbeEndpointGemini:
		return "/v1beta/models/" + trimmed + ":streamGenerateContent"
	}

	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "codex") || common.IsOpenAIResponseOnlyModel(trimmed) {
		return "/v1/responses"
	}
	return ""
}

// resolveChannelMonitorProbeEndpoint 根据监控项配置与实际选中的渠道类型决定 testChannel 使用的端点协议。
func resolveChannelMonitorProbeEndpoint(channel *model.Channel, monitor channelmonitor.Monitor) (string, bool) {
	explicit := strings.TrimSpace(monitor.ProbeEndpointType)
	if explicit != "" {
		return explicit, true
	}

	trimmedModel := strings.TrimSpace(monitor.Model)
	lowerModel := strings.ToLower(trimmedModel)
	isResponsesOnly := strings.Contains(lowerModel, "codex") || common.IsOpenAIResponseOnlyModel(trimmedModel)

	if channel != nil && channel.Type == constant.ChannelTypeAdvancedCustom {
		cfg := channel.GetOtherSettings().AdvancedCustom
		if cfg == nil {
			return "", false
		}
		supported := cfg.SupportedEndpointTypesForModel(trimmedModel)
		if len(supported) == 0 {
			return "", false
		}
		hasEndpoint := func(target types.EndpointType) bool {
			for _, ep := range supported {
				if ep == target {
					return true
				}
			}
			return false
		}
		var preferred []types.EndpointType
		switch {
		case isResponsesOnly:
			preferred = []types.EndpointType{types.EndpointTypeOpenAIResponse}
		case strings.Contains(lowerModel, "claude"):
			preferred = []types.EndpointType{types.EndpointTypeAnthropic, types.EndpointTypeOpenAI, types.EndpointTypeOpenAIResponse, types.EndpointTypeGemini}
		case strings.Contains(lowerModel, "gemini"):
			preferred = []types.EndpointType{types.EndpointTypeGemini, types.EndpointTypeOpenAI, types.EndpointTypeOpenAIResponse, types.EndpointTypeAnthropic}
		default:
			preferred = []types.EndpointType{types.EndpointTypeOpenAI, types.EndpointTypeOpenAIResponse, types.EndpointTypeAnthropic, types.EndpointTypeGemini}
		}
		for _, candidate := range preferred {
			if hasEndpoint(candidate) {
				return string(candidate), true
			}
		}
		return "", false
	}

	if channel != nil && channel.Type == constant.ChannelTypeCodex {
		return string(constant.EndpointTypeOpenAIResponse), true
	}
	if isResponsesOnly {
		return string(constant.EndpointTypeOpenAIResponse), true
	}
	if channel != nil && channel.Type == constant.ChannelTypeSub2API {
		if strings.Contains(lowerModel, "claude") {
			return string(constant.EndpointTypeAnthropic), true
		}
		if strings.Contains(lowerModel, "gemini") {
			return string(constant.EndpointTypeGemini), true
		}
	}
	return "", true
}

// shouldSkipChannelMonitorSyntheticProbe 跳过 embedding / 出图 / rerank / 视频等非流式高成本合成请求。
func shouldSkipChannelMonitorSyntheticProbe(channel *model.Channel, modelName string) bool {
	if channelmonitor.IsUnsupportedProbeModelName(modelName) {
		return true
	}
	if channel != nil && channelmonitor.IsUnsupportedProbeChannelType(channel.Type) {
		return true
	}
	return false
}
