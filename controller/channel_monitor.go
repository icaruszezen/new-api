package controller

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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

type channelMonitorProbeSummary struct {
	Monitors int `json:"monitors"`
	Probed   int `json:"probed"`
	Failed   int `json:"failed"`
}

// runChannelMonitorProbeTask 先确保新监控项完成首次 24 小时历史日志回填，
// 再对 5 分钟内无任何流式请求的监控分组使用配置的测试模型发出一次最小 token 探测，
// 按生产选渠与重试策略回退并记录分组状态（成功即记该 5 分钟格成功率为 100%）。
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
	finalCheckMargin := int64(channel_monitoring_setting.ProbeFinalCheckMarginSeconds)

	for index, monitor := range monitors {
		if ctx.Err() != nil {
			break
		}

		state := stateById[monitor.Id]
		uninitialized := state.BackfilledAt == 0 && state.ResetAt == 0 && state.CacheResetAt == 0
		if channelmonitor.IsBackfilling(monitor.Id) || (uninitialized && channelmonitor.IsBackfillRunning()) {
			if report != nil {
				report(index+1, len(monitors))
			}
			continue
		}

		now := time.Now().Unix()
		currentBucket := now - (now % windowSeconds)

		// 用户流量优先：当前 5 分钟格已有本节点或集群其它节点的流式样本时跳过；
		// 仅当当前 5 分钟格为空且满足「首次采样 / 距上次活动满探测间隔 /（默认 <=5m 探测间隔时）进入当前格末尾 90s 兜底窗」时补发最小 token 探测。
		hotLatest := channelmonitor.LatestHotSampleTs(monitor.Id)
		lastActivityTs := max(state.LastBeatTs, hotLatest)
		hasCurrentBucketActivity := channelmonitor.HasActivityInBucket(monitor.Id, currentBucket) ||
			state.LastBeatTs >= currentBucket ||
			channelmonitor.HasClusterBucketActivity(monitor.Id, currentBucket)
		inFinalMargin := idleSeconds <= windowSeconds && now-currentBucket >= windowSeconds-finalCheckMargin
		isIdle := !hasCurrentBucketActivity && (lastActivityTs == 0 ||
			now-lastActivityTs >= idleSeconds ||
			inFinalMargin)

		if !isIdle {
			if report != nil {
				report(index+1, len(monitors))
			}
			continue
		}

		outcome := probeChannelMonitorGroup(ctx, monitor, probeUserID)
		switch {
		case outcome.noAvailableChannel:
			// 分组内没有可用渠道时用户请求同样会失败，记一次失败 beat。
			channelmonitor.RecordProbeResult(monitor.Id, false, 0, 0)
			summary.Failed++
		case outcome.skipped:
			// 跳过 embedding / 出图 / rerank / 视频等合成探测。
		case outcome.probed && outcome.success:
			summary.Probed++
			channelmonitor.RecordProbeResult(monitor.Id, true, outcome.ttftMs, outcome.winningChannel.Id)
		case outcome.probed:
			summary.Probed++
			if !outcome.ignored {
				summary.Failed++
				channelmonitor.RecordProbeResult(monitor.Id, false, 0, outcome.lastChannelId)
			}
		}

		if report != nil {
			report(index+1, len(monitors))
		}
		if outcome.probed && common.RequestInterval > 0 {
			time.Sleep(common.RequestInterval)
		}
	}

	return summary, nil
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
	if shouldSkipChannelMonitorSyntheticProbe(nil, monitor.Model) {
		return channelMonitorGroupProbeOutcome{skipped: true}
	}

	requestPath := channelMonitorRequestPath(monitor.Model)
	selectCtx := newChannelMonitorSelectionContext(ctx, monitor, requestPath)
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
	hasCountableFailure := false
	lastChannelId := 0

	for ; retryParam.GetRetry() <= maxRetries; retryParam.IncreaseRetry() {
		if ctx.Err() != nil {
			break
		}

		channel, _, selectErr := service.CacheGetRandomSatisfiedChannel(retryParam)
		if selectErr != nil || channel == nil {
			if attemptCount == 0 && len(attemptedChannels) == 0 {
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

		if shouldSkipChannelMonitorSyntheticProbe(channel, monitor.Model) {
			if attemptCount == 0 {
				return channelMonitorGroupProbeOutcome{
					skipped:           true,
					attemptedChannels: attemptedChannels,
				}
			}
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
			result = testChannel(ctx, channel, probeUserID, monitor.Model, "", true, channelTestOptions{
				group:          monitor.Group,
				skipConsumeLog: true,
				maxTokens:      common.GetPointer(uint(16)),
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
			if ctx.Err() != nil {
				return channelMonitorGroupProbeOutcome{
					skipped:           true,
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
			if !channelRetry.WaitBeforeRetry(ctx) {
				return channelMonitorGroupProbeOutcome{
					skipped:           true,
					attemptedChannels: attemptedChannels,
				}
			}
		}

		if ctx.Err() != nil {
			return channelMonitorGroupProbeOutcome{
				skipped:           true,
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

	if ctx.Err() != nil || attemptCount == 0 {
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
	c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, requestPath, nil)
	common.SetContextKey(c, constant.ContextKeyUserGroup, monitor.Group)
	common.SetContextKey(c, constant.ContextKeyUsingGroup, monitor.Group)
	return c
}

// channelMonitorRequestPath 按模型名推导出与 testChannel 一致的入口路径，
// 保证选渠时的路径路由过滤与实际探测一致。
func channelMonitorRequestPath(modelName string) string {
	trimmed := strings.TrimSpace(modelName)
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "rerank") {
		return "/v1/rerank"
	}
	if strings.Contains(lower, "embedding") ||
		strings.HasPrefix(trimmed, "m3e") ||
		strings.Contains(trimmed, "bge-") ||
		strings.Contains(lower, "embed") {
		return "/v1/embeddings"
	}
	if strings.Contains(lower, "codex") {
		return "/v1/responses"
	}
	return "/v1/chat/completions"
}

// shouldSkipChannelMonitorSyntheticProbe 跳过 embedding / 出图 / rerank / 视频类合成请求。
// 这些路径复用渠道测试时会打出高价上游调用；状态条仍靠用户流量维持。
func shouldSkipChannelMonitorSyntheticProbe(channel *model.Channel, modelName string) bool {
	modelName = strings.TrimSpace(modelName)
	lower := strings.ToLower(modelName)
	if strings.Contains(lower, "rerank") {
		return true
	}
	if strings.Contains(lower, "embedding") ||
		strings.HasPrefix(modelName, "m3e") ||
		strings.Contains(modelName, "bge-") ||
		strings.Contains(lower, "embed") ||
		(channel != nil && channel.Type == constant.ChannelTypeMokaAI) {
		return true
	}
	if channel != nil && channel.Type == constant.ChannelTypeVolcEngine && strings.Contains(modelName, "seedream") {
		return true
	}
	if channel == nil {
		return false
	}
	switch channel.Type {
	case constant.ChannelTypeMidjourney,
		constant.ChannelTypeMidjourneyPlus,
		constant.ChannelTypeSunoAPI,
		constant.ChannelTypeKling,
		constant.ChannelTypeJimeng,
		constant.ChannelTypeDoubaoVideo,
		constant.ChannelTypeVidu:
		return true
	default:
		return false
	}
}
