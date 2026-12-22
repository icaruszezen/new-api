package controller

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/channelmonitor"
	debugcapture "github.com/QuantumNous/new-api/pkg/debug_capture"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/relay"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/samber/lo"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func relayHandler(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	var err *types.NewAPIError
	switch info.RelayMode {
	case relayconstant.RelayModeImagesGenerations, relayconstant.RelayModeImagesEdits:
		err = relay.ImageHelper(c, info)
	case relayconstant.RelayModeAudioSpeech:
		fallthrough
	case relayconstant.RelayModeAudioTranslation:
		fallthrough
	case relayconstant.RelayModeAudioTranscription:
		err = relay.AudioHelper(c, info)
	case relayconstant.RelayModeRerank:
		err = relay.RerankHelper(c, info)
	case relayconstant.RelayModeEmbeddings:
		err = relay.EmbeddingHelper(c, info)
	case relayconstant.RelayModeResponses, relayconstant.RelayModeResponsesCompact:
		err = relay.ResponsesHelper(c, info)
	case relayconstant.RelayModeAlphaSearch:
		err = relay.AlphaSearchHelper(c, info)
	default:
		err = relay.TextHelper(c, info)
	}
	return err
}

func geminiRelayHandler(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	var err *types.NewAPIError
	if strings.Contains(c.Request.URL.Path, "embed") {
		err = relay.GeminiEmbeddingHandler(c, info)
	} else {
		err = relay.GeminiHelper(c, info)
	}
	return err
}

func Relay(c *gin.Context, relayFormat types.RelayFormat) {

	requestId := c.GetString(common.RequestIdKey)
	//group := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	//originalModel := common.GetContextKeyString(c, constant.ContextKeyOriginalModel)

	var (
		newAPIError *types.NewAPIError
		ws          *websocket.Conn
		relayInfo   *relaycommon.RelayInfo
	)

	// 调试捕获：在 relay 生命周期结束时统一记录请求。尽早注册以覆盖请求解析、
	// GenRelayInfo 等早期失败（此时 relayInfo 可能为 nil）。WebSocket Realtime 已排除。
	if relayFormat != types.RelayFormatOpenAIRealtime {
		defer func() {
			debugcapture.FinalizeCapture(c, relayInfo, newAPIError)
		}()
	}

	if relayFormat == types.RelayFormatOpenAIRealtime {
		var err error
		ws, err = upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			helper.WssError(c, ws, types.NewError(err, types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry()).ToOpenAIError())
			return
		}
		defer ws.Close()
	}

	defer func() {
		if newAPIError != nil {
			logger.LogError(c, fmt.Sprintf("relay error: %s", common.LocalLogPreview(newAPIError.Error())))
			service.ApplyErrorMessageOverride(c, newAPIError)
			if newAPIError.GetErrorType() == types.ErrorTypeServiceUnavailable {
				newAPIError.SetMessage(fmt.Sprintf("%s (request id: %s)", newAPIError.Error(), requestId))
			} else {
				newAPIError.SetMessage(common.MessageWithRequestId(newAPIError.Error(), requestId))
			}
			if relayInfo != nil && relayInfo.FirstTokenErrorHandled && c.Writer.Written() {
				return
			}
			if relayFormat != types.RelayFormatOpenAIRealtime && c.Writer.Written() &&
				strings.HasPrefix(c.Writer.Header().Get("Content-Type"), "text/event-stream") {
				if relayInfo == nil || relayInfo.StreamStatus == nil || !relayInfo.StreamStatus.ErrorEventForwarded() {
					helper.StreamErrorData(c, relayFormat, newAPIError)
				}
				return
			}
			if relayFormat != types.RelayFormatOpenAIRealtime {
				if !c.Writer.Written() {
					headers := c.Writer.Header()
					headers.Del("Transfer-Encoding")
					headers.Del("X-Accel-Buffering")
					headers.Del("Cache-Control")
					headers.Del("Connection")
					headers.Del("X-Reasoning-Included")
					headers.Del("X-Codex-Turn-State")
				}
				c.Header("Content-Type", "application/json; charset=utf-8")
			}
			switch relayFormat {
			case types.RelayFormatOpenAIRealtime:
				helper.WssError(c, ws, newAPIError.ToOpenAIError())
			case types.RelayFormatClaude:
				c.JSON(newAPIError.StatusCode, gin.H{
					"type":  "error",
					"error": newAPIError.ToClaudeError(),
				})
			default:
				c.JSON(newAPIError.StatusCode, gin.H{
					"error": newAPIError.ToOpenAIError(),
				})
			}
		}
	}()

	request, err := helper.GetAndValidateRequest(c, relayFormat)
	if err != nil {
		// Map "request body too large" to 413 so clients can handle it correctly
		if common.IsRequestBodyTooLargeError(err) || errors.Is(err, common.ErrRequestBodyTooLarge) {
			newAPIError = types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
		} else {
			newAPIError = types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithStatusCode(http.StatusBadRequest), types.ErrOptionWithSkipRetry())
		}
		return
	}

	relayInfo, err = relaycommon.GenRelayInfo(c, relayFormat, request, ws)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeGenRelayInfoFailed)
		return
	}

	needSensitiveCheck := setting.ShouldCheckPromptSensitive()
	needCountToken := constant.CountToken
	// Avoid building huge CombineText (strings.Join) when token counting and sensitive check are both disabled.
	var meta *types.TokenCountMeta
	if needSensitiveCheck || needCountToken {
		meta = request.GetTokenCountMeta()
	} else {
		meta = fastTokenCountMetaForPricing(request)
	}

	if needSensitiveCheck && meta != nil {
		contains, words := service.CheckSensitiveText(meta.CombineText)
		if contains {
			logger.LogWarn(c, fmt.Sprintf("user sensitive words detected: %s", strings.Join(words, ", ")))
			newAPIError = types.NewError(err, types.ErrorCodeSensitiveWordsDetected)
			return
		}
	}

	tokens, err := service.EstimateRequestToken(c, meta, relayInfo)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeCountTokenFailed)
		return
	}

	relayInfo.SetEstimatePromptTokens(tokens)

	priceData, err := helper.ModelPriceHelper(c, relayInfo, tokens, meta)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeModelPriceError, types.ErrOptionWithStatusCode(http.StatusBadRequest))
		return
	}

	// common.SetContextKey(c, constant.ContextKeyTokenCountMeta, meta)

	if priceData.FreeModel {
		logger.LogInfo(c, fmt.Sprintf("模型 %s 免费，跳过预扣费", relayInfo.OriginModelName))
	} else {
		newAPIError = service.PreConsumeBilling(c, priceData.QuotaToPreConsume, relayInfo)
		if newAPIError != nil {
			return
		}
	}

	defer func() {
		// Only return quota if downstream failed and quota was actually pre-consumed
		if newAPIError != nil {
			newAPIError = service.NormalizeViolationFeeError(newAPIError)
			if relayInfo.Billing != nil {
				relayInfo.Billing.Refund(c)
			}
			service.ChargeViolationFeeIfNeeded(c, relayInfo, newAPIError)
		}
	}()

	retryParam := &service.RetryParam{
		Ctx:         c,
		TokenGroup:  relayInfo.TokenGroup,
		ModelName:   relayInfo.OriginModelName,
		RequestPath: common.NormalizeRelayPath(c.Request.URL.Path),
		Retry:       common.GetPointer(0),
	}
	relayInfo.RetryIndex = 0
	relayInfo.LastError = nil
	attemptState := relayInfo.SaveAttemptState()
	crossChannelRetried := false
	var lastFailure *channelAttemptFailureSnapshot
	var pendingRetryLog *relayErrorLogRecord

	for ; retryParam.GetRetry() <= common.RetryTimes; retryParam.IncreaseRetry() {
		relayInfo.RetryIndex = retryParam.GetRetry()
		if retryParam.HasFailedChannels() {
			c.Set(common.UpstreamRequestIdKey, "")
		}
		channel, channelErr := getChannel(c, relayInfo, retryParam)
		if channelErr != nil {
			logger.LogError(c, channelErr.Error())
			if crossChannelRetried && lastFailure != nil {
				tokenGroup, usingGroup := resolveEffectiveUsingGroup(c, relayInfo, lastFailure.usingGroup)
				if operation_setting.ShouldReturnRealErrorOnRetryFailure(tokenGroup, usingGroup) {
					pendingRetryLog = nil
					restoreFailureChannelContext(c, relayInfo, lastFailure)
					newAPIError = lastFailure.apiErr
					recordRelayErrorLogWithAdminInfo(c, relayInfo, newAPIError, false, true, map[string]interface{}{
						"retry_exhausted_reason": "no_available_channel",
					})
				} else {
					writeRelayErrorLogRecord(c, pendingRetryLog, true)
					pendingRetryLog = nil
					statusCode, errMsg := operation_setting.GetRetryFailureErrorConfig()
					maskedErr := types.NewServiceUnavailableError(errMsg, statusCode)
					c.Set(common.UpstreamRequestIdKey, "")
					if lastFailure.emptyFailure && relayInfo != nil {
						if relayInfo.StreamStatus == nil {
							relayInfo.StreamStatus = relaycommon.NewStreamStatus()
						}
						relayInfo.StreamStatus.MarkEmptyFailure()
					}
					recordRelayErrorLogWithAdminInfo(c, relayInfo, maskedErr, false, false, buildRetryFailureAdminInfo("no_available_channel", lastFailure))
					newAPIError = maskedErr
				}
				break
			}
			writeRelayErrorLogRecord(c, pendingRetryLog, true)
			pendingRetryLog = nil
			newAPIError = channelErr
			relayInfo.LastError = newAPIError
			recordRelayErrorLog(c, relayInfo, newAPIError, false, false)
			break
		}
		writeRelayErrorLogRecord(c, pendingRetryLog, true)
		pendingRetryLog = nil
		relayInfo.StreamStatus = nil
		addUsedChannel(c, channel.Id)
		if billingErr := service.PrepareTieredBillingForSelectedGroup(c, relayInfo); billingErr != nil {
			newAPIError = billingErr
			relayInfo.LastError = newAPIError
			if retryParam.HasFailedChannels() {
				recordRelayErrorLog(c, relayInfo, newAPIError, false, true)
			}
			break
		}

		bodyStorage, bodyErr := common.GetBodyStorage(c)
		if bodyErr != nil {
			// Ensure consistent 413 for oversized bodies even when error occurs later (e.g., retry path)
			if common.IsRequestBodyTooLargeError(bodyErr) || errors.Is(bodyErr, common.ErrRequestBodyTooLarge) {
				newAPIError = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
			} else {
				newAPIError = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
			}
			relayInfo.LastError = newAPIError
			if retryParam.HasFailedChannels() {
				recordRelayErrorLog(c, relayInfo, newAPIError, false, true)
			}
			break
		}
		c.Request.Body = io.NopCloser(bodyStorage)

		// The channel's own retries re-send the request to this same channel
		// and do not count against the global retries below.
		channelRetry := service.GetChannelRetryPolicy(c)
		if retryParam.GetRetry() > 0 || crossChannelRetried {
			relayInfo.MarkAttemptStart(time.Now())
		}
		for channelRetried := 0; ; channelRetried++ {
			switch relayFormat {
			case types.RelayFormatOpenAIRealtime:
				newAPIError = relay.WssHelper(c, relayInfo)
			case types.RelayFormatClaude:
				newAPIError = relay.ClaudeHelper(c, relayInfo)
			case types.RelayFormatGemini:
				newAPIError = geminiRelayHandler(c, relayInfo)
			default:
				newAPIError = relayHandler(c, relayInfo)
			}

			if newAPIError == nil {
				_, attemptGroup := resolveEffectiveUsingGroup(c, relayInfo, "")
				relayInfo.RecordMonitorGroupSuccess(attemptGroup, channel.Id)
				relayInfo.LastError = nil
				return
			}

			newAPIError = service.NormalizeViolationFeeError(newAPIError)
			_, attemptGroup := resolveEffectiveUsingGroup(c, relayInfo, "")
			relayInfo.RecordMonitorGroupFailure(attemptGroup, channel.Id, !channelmonitor.ShouldIgnoreError(newAPIError))
			if !shouldRetrySameChannel(c, relayFormat, channelRetry, channel.GetAutoBan(), newAPIError, channelRetried) {
				break
			}
			logger.LogWarn(c, fmt.Sprintf("channel #%d returned upstream status %d, retrying the same channel (%d/%d) after %dms",
				channel.Id, newAPIError.UpstreamStatusCode(), channelRetried+1, channelRetry.Times, channelRetry.Interval.Milliseconds()))
			if !channelRetry.WaitBeforeRetry(c.Request.Context()) {
				break
			}
			if bodyStorage, bodyErr = common.GetBodyStorage(c); bodyErr != nil {
				break
			}
			c.Request.Body = io.NopCloser(bodyStorage)
			c.Set(common.UpstreamRequestIdKey, "")
			relayInfo.RestoreAttemptState(attemptState)
			relayInfo.MarkAttemptStart(time.Now())
			addUsedChannel(c, channel.Id)
		}
		relayInfo.LastError = newAPIError

		isMultiKey := common.GetContextKeyBool(c, constant.ContextKeyChannelIsMultiKey)
		multiKeyIndex := common.GetContextKeyInt(c, constant.ContextKeyChannelMultiKeyIndex)
		tokenGroup, usingGroup := resolveEffectiveUsingGroup(c, relayInfo, "")
		lastFailure = &channelAttemptFailureSnapshot{
			apiErr:        newAPIError,
			channelId:     channel.Id,
			channelName:   channel.Name,
			channelType:   channel.Type,
			usingGroup:    usingGroup,
			isMultiKey:    isMultiKey,
			multiKeyIndex: multiKeyIndex,
			upstreamReqId: c.GetString(common.UpstreamRequestIdKey),
			emptyFailure:  relayInfo != nil && relayInfo.StreamStatus != nil && relayInfo.StreamStatus.IsEmptyFailure(),
		}
		retryParam.RecordFailedChannel(channel.Id, isMultiKey, multiKeyIndex)

		willRetry := retryParam.HasNextIteration(common.RetryTimes) &&
			shouldRetry(c, relayFormat, newAPIError, common.RetryTimes-retryParam.GetRetry())
		channelErrInfo := *types.NewChannelError(channel.Id, channel.Type, channel.Name, isMultiKey, common.GetContextKeyString(c, constant.ContextKeyChannelKey), channel.GetAutoBan())
		if willRetry {
			handleChannelFailure(c, channelErrInfo, newAPIError)
			pendingRetryLog = buildRelayErrorLogRecord(c, relayInfo, newAPIError, true, nil)
			if relayFormat != types.RelayFormatOpenAIRealtime && (c.Writer == nil || !c.Writer.Written()) {
				relayInfo.RestoreAttemptState(attemptState)
			}
			crossChannelRetried = true
			continue
		}

		if !crossChannelRetried ||
			newAPIError.GetErrorCode() == types.ErrorCodeViolationFeeGrokCSAM ||
			(relayFormat != types.RelayFormatOpenAIRealtime && c.Writer != nil && c.Writer.Written()) ||
			operation_setting.ShouldReturnRealErrorOnRetryFailure(tokenGroup, usingGroup) {
			processChannelError(c, relayInfo, channelErrInfo, newAPIError, false)
			break
		}

		processChannelError(c, relayInfo, channelErrInfo, newAPIError, true)
		reason := "retry_stopped"
		if !retryParam.HasNextIteration(common.RetryTimes) {
			reason = "retry_times_exhausted"
		}
		statusCode, errMsg := operation_setting.GetRetryFailureErrorConfig()
		maskedErr := types.NewServiceUnavailableError(errMsg, statusCode)
		c.Set(common.UpstreamRequestIdKey, "")
		recordRelayErrorLogWithAdminInfo(c, relayInfo, maskedErr, false, false, buildRetryFailureAdminInfo(reason, lastFailure))
		newAPIError = maskedErr
		break
	}

	useChannel := c.GetStringSlice("use_channel")
	if len(useChannel) > 1 {
		retryLogStr := fmt.Sprintf("重试：%s", strings.Trim(strings.Join(strings.Fields(fmt.Sprint(useChannel)), "->"), "[]"))
		logger.LogInfo(c, retryLogStr)
	}
	if newAPIError != nil {
		gopool.Go(func() {
			perfmetrics.RecordRelaySample(relayInfo, false, 0)
			channelmonitor.RecordRelaySample(relayInfo, false)
		})
	}
}

var upgrader = websocket.Upgrader{
	Subprotocols: []string{"realtime"}, // WS 握手支持的协议，如果有使用 Sec-WebSocket-Protocol，则必须在此声明对应的 Protocol TODO add other protocol
	CheckOrigin: func(r *http.Request) bool {
		return true // 允许跨域
	},
}

func addUsedChannel(c *gin.Context, channelId int) {
	useChannel := c.GetStringSlice("use_channel")
	useChannel = append(useChannel, fmt.Sprintf("%d", channelId))
	c.Set("use_channel", useChannel)
}

func fastTokenCountMetaForPricing(request dto.Request) *types.TokenCountMeta {
	if request == nil {
		return &types.TokenCountMeta{}
	}
	meta := &types.TokenCountMeta{
		TokenType: types.TokenTypeTokenizer,
	}
	switch r := request.(type) {
	case *dto.GeneralOpenAIRequest:
		maxCompletionTokens := lo.FromPtrOr(r.MaxCompletionTokens, uint(0))
		maxTokens := lo.FromPtrOr(r.MaxTokens, uint(0))
		if maxCompletionTokens > maxTokens {
			meta.MaxTokens = int(maxCompletionTokens)
		} else {
			meta.MaxTokens = int(maxTokens)
		}
	case *dto.OpenAIResponsesRequest:
		meta.MaxTokens = int(lo.FromPtrOr(r.MaxOutputTokens, uint(0)))
	case *dto.ClaudeRequest:
		meta.MaxTokens = int(lo.FromPtr(r.MaxTokens))
	case *dto.ImageRequest:
		// Pricing for image requests depends on ImagePriceRatio; safe to compute even when CountToken is disabled.
		return r.GetTokenCountMeta()
	default:
		// Best-effort: leave CombineText empty to avoid large allocations.
	}
	return meta
}

func getChannel(c *gin.Context, info *relaycommon.RelayInfo, retryParam *service.RetryParam) (*model.Channel, *types.NewAPIError) {
	if info.ChannelMeta == nil {
		autoBan := c.GetBool("auto_ban")
		autoBanInt := 1
		if !autoBan {
			autoBanInt = 0
		}
		return &model.Channel{
			Id:      c.GetInt("channel_id"),
			Type:    c.GetInt("channel_type"),
			Name:    c.GetString("channel_name"),
			AutoBan: &autoBanInt,
			ChannelInfo: model.ChannelInfo{
				IsMultiKey: common.GetContextKeyBool(c, constant.ContextKeyChannelIsMultiKey),
			},
		}, nil
	}
	channel, selectGroup, err := service.CacheGetRandomSatisfiedChannel(retryParam)
	if err != nil {
		return nil, types.NewError(fmt.Errorf("获取分组 %s 下模型 %s 的可用渠道失败（retry）: %s", selectGroup, info.OriginModelName, err.Error()), types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}
	if channel == nil {
		return nil, types.NewError(fmt.Errorf("分组 %s 下模型 %s 的可用渠道不存在（retry）", selectGroup, info.OriginModelName), types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}

	info.PriceData.GroupRatioInfo = helper.HandleGroupRatio(c, info)

	newAPIError := middleware.SetupContextForSelectedChannel(c, channel, info.OriginModelName)
	if newAPIError != nil {
		return nil, newAPIError
	}
	return channel, nil
}

func shouldRetry(c *gin.Context, relayFormat types.RelayFormat, openaiErr *types.NewAPIError, retryTimes int) bool {
	if openaiErr == nil {
		return false
	}
	if relayFormat != types.RelayFormatOpenAIRealtime && c.Writer != nil && c.Writer.Written() {
		return false
	}
	// Nobody is waiting for another channel's answer. On a channel that drains
	// after a client disconnect, a retry would also be read to the end and billed.
	if c.Request.Context().Err() != nil {
		return false
	}
	if service.ShouldSkipRetryAfterChannelAffinityFailure(c) {
		return false
	}
	if types.IsChannelError(openaiErr) {
		return true
	}
	if types.IsSkipRetryError(openaiErr) {
		return false
	}
	if retryTimes <= 0 {
		return false
	}
	if _, ok := c.Get("specific_channel_id"); ok {
		return false
	}
	if types.IsForceRetryError(openaiErr) {
		return true
	}
	code := openaiErr.StatusCode
	if code >= 200 && code < 300 {
		return false
	}
	if code < 100 || code > 599 {
		return true
	}
	if operation_setting.IsAlwaysSkipRetryCode(openaiErr.GetErrorCode()) {
		return false
	}
	return operation_setting.ShouldRetryByStatusCode(code)
}

// shouldRetrySameChannel reports whether a failed attempt is re-sent to the
// channel that just served it, per that channel's own retry setting. It matches
// the status the upstream actually answered with, before the channel's status
// code mapping, so local and network failures never qualify.
func shouldRetrySameChannel(c *gin.Context, relayFormat types.RelayFormat, policy service.ChannelRetryPolicy, autoBan bool, err *types.NewAPIError, retried int) bool {
	if err == nil || retried >= policy.Times {
		return false
	}
	if types.IsSkipRetryError(err) || types.IsChannelError(err) {
		return false
	}
	if !types.IsForceRetryError(err) && !policy.RetriesUpstreamStatus(err.UpstreamStatusCode()) {
		return false
	}
	// A channel that is about to be disabled is not worth another attempt.
	if autoBan && service.ShouldDisableChannel(err) {
		return false
	}
	if c.Request.Context().Err() != nil {
		return false
	}
	// Nothing may have reached the client yet. Realtime hijacks the connection
	// before the first attempt, so Written() is always true there; its upstream
	// status is only recorded when the handshake is rejected, before any frame
	// is relayed.
	return relayFormat == types.RelayFormatOpenAIRealtime || !c.Writer.Written()
}

func handleChannelFailure(c *gin.Context, channelError types.ChannelError, err *types.NewAPIError) {
	logger.LogError(c, fmt.Sprintf("channel error (channel #%d, status code: %d): %s", channelError.ChannelId, err.StatusCode, common.LocalLogPreview(err.Error())))
	// 不要使用context获取渠道信息，异步处理时可能会出现渠道信息不一致的情况
	// do not use context to get channel info, there may be inconsistent channel info when processing asynchronously
	if service.ShouldDisableChannel(err) && channelError.AutoBan {
		gopool.Go(func() {
			service.DisableChannel(channelError, err.ErrorWithStatusCode())
		})
	}
}

func processChannelError(c *gin.Context, relayInfo *relaycommon.RelayInfo, channelError types.ChannelError, err *types.NewAPIError, isRetry bool) {
	handleChannelFailure(c, channelError, err)
	recordRelayErrorLog(c, relayInfo, err, isRetry, true)
}

type relayErrorLogRecord struct {
	userId         int
	channelId      int
	modelName      string
	tokenName      string
	content        string
	tokenId        int
	useTimeSeconds int
	isStream       bool
	userGroup      string
	upstreamReqId  string
	other          map[string]interface{}
}

func buildRelayErrorLogRecord(c *gin.Context, relayInfo *relaycommon.RelayInfo, err *types.NewAPIError, includeChannel bool, extraAdminInfo map[string]interface{}) *relayErrorLogRecord {
	emptyFailure := relayInfo != nil && relayInfo.StreamStatus != nil && relayInfo.StreamStatus.IsEmptyFailure()
	if (!constant.ErrorLogEnabled && !emptyFailure) || !types.IsRecordErrorLog(err) {
		return nil
	}
	if relayInfo != nil && relayInfo.FirstTokenErrorHandled {
		return nil
	}
	userGroup := ""
	if relayInfo != nil {
		userGroup = relayInfo.UsingGroup
	}
	if userGroup == "" {
		userGroup = c.GetString("group")
	}
	other := make(map[string]interface{})
	if c.Request != nil && c.Request.URL != nil {
		other["request_path"] = c.Request.URL.Path
	}
	other["error_type"] = err.GetErrorType()
	other["error_code"] = err.GetErrorCode()
	other["status_code"] = err.StatusCode
	if emptyFailure {
		other["empty_failure"] = true
	}

	channelId := 0
	adminInfo := make(map[string]interface{})
	adminInfo["use_channel"] = append([]string(nil), c.GetStringSlice("use_channel")...)
	if includeChannel {
		channelId = c.GetInt("channel_id")
		other["channel_id"] = channelId
		other["channel_name"] = c.GetString("channel_name")
		other["channel_type"] = c.GetInt("channel_type")
		if common.GetContextKeyBool(c, constant.ContextKeyChannelIsMultiKey) {
			adminInfo["is_multi_key"] = true
			adminInfo["multi_key_index"] = common.GetContextKeyInt(c, constant.ContextKeyChannelMultiKeyIndex)
		}
	}
	for k, v := range extraAdminInfo {
		adminInfo[k] = v
	}
	service.AppendChannelAffinityAdminInfo(c, adminInfo)
	other["admin_info"] = adminInfo

	startTime := common.GetContextKeyTime(c, constant.ContextKeyRequestStartTime)
	if startTime.IsZero() {
		startTime = time.Now()
	}
	return &relayErrorLogRecord{
		userId:         c.GetInt("id"),
		channelId:      channelId,
		modelName:      c.GetString("original_model"),
		tokenName:      c.GetString("token_name"),
		content:        err.MaskSensitiveErrorWithStatusCode(),
		tokenId:        c.GetInt("token_id"),
		useTimeSeconds: int(time.Since(startTime).Seconds()),
		isStream:       common.GetContextKeyBool(c, constant.ContextKeyIsStream),
		userGroup:      userGroup,
		upstreamReqId:  c.GetString(common.UpstreamRequestIdKey),
		other:          other,
	}
}

func writeRelayErrorLogRecord(c *gin.Context, rec *relayErrorLogRecord, isRetry bool) {
	if rec == nil {
		return
	}
	prevUpstreamReqId := c.GetString(common.UpstreamRequestIdKey)
	c.Set(common.UpstreamRequestIdKey, rec.upstreamReqId)
	if isRetry {
		model.RecordRetryErrorLog(c, rec.userId, rec.channelId, rec.modelName, rec.tokenName, rec.content, rec.tokenId, rec.useTimeSeconds, rec.isStream, rec.userGroup, rec.other)
	} else {
		model.RecordErrorLog(c, rec.userId, rec.channelId, rec.modelName, rec.tokenName, rec.content, rec.tokenId, rec.useTimeSeconds, rec.isStream, rec.userGroup, rec.other)
	}
	c.Set(common.UpstreamRequestIdKey, prevUpstreamReqId)
}

type channelAttemptFailureSnapshot struct {
	apiErr        *types.NewAPIError
	taskErr       *taskdto.TaskError
	channelId     int
	channelName   string
	channelType   int
	usingGroup    string
	isMultiKey    bool
	multiKeyIndex int
	upstreamReqId string
	emptyFailure  bool
}

func resolveEffectiveUsingGroup(c *gin.Context, relayInfo *relaycommon.RelayInfo, fallbackUsingGroup string) (string, string) {
	tokenGroup := ""
	usingGroup := ""
	if relayInfo != nil {
		tokenGroup = relayInfo.TokenGroup
		usingGroup = relayInfo.UsingGroup
	}
	if usingGroup == "" && c != nil {
		usingGroup = c.GetString("group")
	}
	if (usingGroup == "" || usingGroup == "auto") && c != nil {
		if autoGroup := common.GetContextKeyString(c, constant.ContextKeyAutoGroup); autoGroup != "" {
			usingGroup = autoGroup
		}
	}
	if (usingGroup == "" || usingGroup == "auto") && fallbackUsingGroup != "" {
		usingGroup = fallbackUsingGroup
	}
	return tokenGroup, usingGroup
}

func restoreFailureChannelContext(c *gin.Context, relayInfo *relaycommon.RelayInfo, snap *channelAttemptFailureSnapshot) {
	if c == nil || snap == nil {
		return
	}
	c.Set("channel_id", snap.channelId)
	c.Set("channel_name", snap.channelName)
	c.Set("channel_type", snap.channelType)
	c.Set(common.UpstreamRequestIdKey, snap.upstreamReqId)
	common.SetContextKey(c, constant.ContextKeyChannelIsMultiKey, snap.isMultiKey)
	common.SetContextKey(c, constant.ContextKeyChannelMultiKeyIndex, snap.multiKeyIndex)
	if relayInfo != nil && snap.usingGroup != "" {
		relayInfo.UsingGroup = snap.usingGroup
	}
	if relayInfo != nil {
		if snap.emptyFailure {
			if relayInfo.StreamStatus == nil {
				relayInfo.StreamStatus = relaycommon.NewStreamStatus()
			}
			relayInfo.StreamStatus.MarkEmptyFailure()
		} else {
			relayInfo.StreamStatus = nil
		}
	}
}

func buildRetryFailureAdminInfo(reason string, snap *channelAttemptFailureSnapshot) map[string]interface{} {
	info := map[string]interface{}{
		"retry_exhausted_reason": reason,
	}
	if snap != nil {
		if snap.channelId > 0 {
			info["last_channel_id"] = snap.channelId
		}
		if snap.apiErr != nil {
			info["real_status_code"] = snap.apiErr.StatusCode
			info["real_error"] = snap.apiErr.MaskSensitiveError()
		}
	}
	return info
}

func buildMaskedTaskRetryError(c *gin.Context, relayInfo *relaycommon.RelayInfo, reason string, snap *channelAttemptFailureSnapshot) *taskdto.TaskError {
	statusCode, errMsg := operation_setting.GetRetryFailureErrorConfig()
	maskedAPIErr := types.NewServiceUnavailableError(errMsg, statusCode)
	c.Set(common.UpstreamRequestIdKey, "")
	recordRelayErrorLogWithAdminInfo(c, relayInfo, maskedAPIErr, false, false, buildRetryFailureAdminInfo(reason, snap))
	return &taskdto.TaskError{
		Code:       string(types.ErrorCodeServiceUnavailable),
		Message:    fmt.Sprintf("%s (request id: %s)", errMsg, c.GetString(common.RequestIdKey)),
		StatusCode: statusCode,
		LocalError: true,
		Error:      errors.New(errMsg),
	}
}

func recordRelayErrorLog(c *gin.Context, relayInfo *relaycommon.RelayInfo, err *types.NewAPIError, isRetry bool, includeChannel bool) {
	recordRelayErrorLogWithAdminInfo(c, relayInfo, err, isRetry, includeChannel, nil)
}

func recordRelayErrorLogWithAdminInfo(c *gin.Context, relayInfo *relaycommon.RelayInfo, err *types.NewAPIError, isRetry bool, includeChannel bool, extraAdminInfo map[string]interface{}) {
	rec := buildRelayErrorLogRecord(c, relayInfo, err, includeChannel, extraAdminInfo)
	writeRelayErrorLogRecord(c, rec, isRetry)
}

func RelayMidjourney(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatMjProxy, nil, nil)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"description": fmt.Sprintf("failed to generate relay info: %s", common.PublicError(err)),
			"type":        "upstream_error",
			"code":        4,
		})
		return
	}

	var mjErr *taskdto.MidjourneyResponse
	switch relayInfo.RelayMode {
	case relayconstant.RelayModeMidjourneyNotify:
		mjErr = relay.RelayMidjourneyNotify(c)
	case relayconstant.RelayModeMidjourneyTaskFetch, relayconstant.RelayModeMidjourneyTaskFetchByCondition:
		mjErr = relay.RelayMidjourneyTask(c, relayInfo.RelayMode)
	case relayconstant.RelayModeMidjourneyTaskImageSeed:
		mjErr = relay.RelayMidjourneyTaskImageSeed(c)
	case relayconstant.RelayModeSwapFace:
		mjErr = relay.RelaySwapFace(c, relayInfo)
	default:
		mjErr = relay.RelayMidjourneySubmit(c, relayInfo)
	}
	//err = relayMidjourneySubmit(c, relayMode)
	log.Println(mjErr)
	if mjErr != nil {
		statusCode := http.StatusBadRequest
		if mjErr.Code == 30 {
			mjErr.Result = "当前分组负载已饱和，请稍后再试，或升级账户以提升服务质量。"
			statusCode = http.StatusTooManyRequests
		}
		c.JSON(statusCode, gin.H{
			"description": common.PublicErrorText(fmt.Sprintf("%s %s", mjErr.Description, mjErr.Result)),
			"type":        "upstream_error",
			"code":        mjErr.Code,
		})
		channelId := c.GetInt("channel_id")
		logger.LogError(c, fmt.Sprintf("relay error (channel #%d, status code %d): %s", channelId, statusCode, fmt.Sprintf("%s %s", mjErr.Description, mjErr.Result)))
	}
}

func RelayNotImplemented(c *gin.Context) {
	err := types.OpenAIError{
		Message: "API not implemented",
		Type:    "new_api_error",
		Param:   "",
		Code:    "api_not_implemented",
	}
	c.JSON(http.StatusNotImplemented, gin.H{
		"error": err,
	})
}

func RelayNotFound(c *gin.Context) {
	// The web fallback may already have applied static-asset cache headers.
	// A missing API or asset can appear after an upgrade; never cache its 404.
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, private, max-age=0")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")
	err := types.OpenAIError{
		Message: fmt.Sprintf("Invalid URL (%s %s)", c.Request.Method, c.Request.URL.Path),
		Type:    "invalid_request_error",
		Param:   "",
		Code:    "",
	}
	c.JSON(http.StatusNotFound, gin.H{
		"error": err,
	})
}

func RelayTaskFetch(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		respondTaskError(c, &taskdto.TaskError{
			Code:       "gen_relay_info_failed",
			Message:    err.Error(),
			StatusCode: http.StatusInternalServerError,
		})
		return
	}
	if taskErr := relay.RelayTaskFetch(c, relayInfo.RelayMode); taskErr != nil {
		respondTaskError(c, taskErr)
	}
}

func RelayTask(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		respondTaskError(c, &taskdto.TaskError{
			Code:       "gen_relay_info_failed",
			Message:    err.Error(),
			StatusCode: http.StatusInternalServerError,
		})
		return
	}

	if taskErr := relay.ResolveOriginTask(c, relayInfo); taskErr != nil {
		respondTaskError(c, taskErr)
		return
	}

	var result *relay.TaskSubmitResult
	var taskErr *taskdto.TaskError
	defer func() {
		if taskErr != nil && relayInfo.Billing != nil {
			relayInfo.Billing.Refund(c)
		}
	}()

	retryParam := &service.RetryParam{
		Ctx:         c,
		TokenGroup:  relayInfo.TokenGroup,
		ModelName:   relayInfo.OriginModelName,
		RequestPath: common.NormalizeRelayPath(c.Request.URL.Path),
		Retry:       common.GetPointer(0),
	}
	crossChannelRetried := false
	retryFailureMasked := false
	var lastFailure *channelAttemptFailureSnapshot
	var pendingRetryLog *relayErrorLogRecord

	for ; retryParam.GetRetry() <= common.RetryTimes; retryParam.IncreaseRetry() {
		var channel *model.Channel
		if retryParam.HasFailedChannels() {
			c.Set(common.UpstreamRequestIdKey, "")
		}

		if lockedCh, ok := relayInfo.LockedChannel.(*model.Channel); ok && lockedCh != nil {
			channel = lockedCh
			if retryParam.GetRetry() > 0 {
				if setupErr := middleware.SetupContextForSelectedChannel(c, channel, relayInfo.OriginModelName); setupErr != nil {
					if crossChannelRetried && lastFailure != nil {
						tokenGroup, usingGroup := resolveEffectiveUsingGroup(c, relayInfo, lastFailure.usingGroup)
						if operation_setting.ShouldReturnRealErrorOnRetryFailure(tokenGroup, usingGroup) {
							pendingRetryLog = nil
							restoreFailureChannelContext(c, relayInfo, lastFailure)
							taskErr = lastFailure.taskErr
							recordRelayErrorLogWithAdminInfo(c, relayInfo, lastFailure.apiErr, false, true, map[string]interface{}{
								"retry_exhausted_reason": "no_available_channel",
							})
						} else {
							writeRelayErrorLogRecord(c, pendingRetryLog, true)
							pendingRetryLog = nil
							taskErr = buildMaskedTaskRetryError(c, relayInfo, "no_available_channel", lastFailure)
							retryFailureMasked = true
						}
						break
					}
					writeRelayErrorLogRecord(c, pendingRetryLog, true)
					pendingRetryLog = nil
					taskErr = service.TaskErrorWrapperLocal(setupErr.Err, "setup_locked_channel_failed", http.StatusInternalServerError)
					recordRelayErrorLog(c, relayInfo, setupErr, false, false)
					break
				}
			}
			writeRelayErrorLogRecord(c, pendingRetryLog, true)
			pendingRetryLog = nil
		} else {
			var channelErr *types.NewAPIError
			channel, channelErr = getChannel(c, relayInfo, retryParam)
			if channelErr != nil {
				logger.LogError(c, channelErr.Error())
				if crossChannelRetried && lastFailure != nil {
					tokenGroup, usingGroup := resolveEffectiveUsingGroup(c, relayInfo, lastFailure.usingGroup)
					if operation_setting.ShouldReturnRealErrorOnRetryFailure(tokenGroup, usingGroup) {
						pendingRetryLog = nil
						restoreFailureChannelContext(c, relayInfo, lastFailure)
						taskErr = lastFailure.taskErr
						recordRelayErrorLogWithAdminInfo(c, relayInfo, lastFailure.apiErr, false, true, map[string]interface{}{
							"retry_exhausted_reason": "no_available_channel",
						})
					} else {
						writeRelayErrorLogRecord(c, pendingRetryLog, true)
						pendingRetryLog = nil
						taskErr = buildMaskedTaskRetryError(c, relayInfo, "no_available_channel", lastFailure)
						retryFailureMasked = true
					}
					break
				}
				writeRelayErrorLogRecord(c, pendingRetryLog, true)
				pendingRetryLog = nil
				taskErr = service.TaskErrorWrapperLocal(channelErr.Err, "get_channel_failed", http.StatusInternalServerError)
				recordRelayErrorLog(c, relayInfo, channelErr, false, false)
				break
			}
			writeRelayErrorLogRecord(c, pendingRetryLog, true)
			pendingRetryLog = nil
		}

		addUsedChannel(c, channel.Id)
		bodyStorage, bodyErr := common.GetBodyStorage(c)
		if bodyErr != nil {
			var apiBodyErr *types.NewAPIError
			if common.IsRequestBodyTooLargeError(bodyErr) || errors.Is(bodyErr, common.ErrRequestBodyTooLarge) {
				taskErr = service.TaskErrorWrapperLocal(bodyErr, "read_request_body_failed", http.StatusRequestEntityTooLarge)
				apiBodyErr = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
			} else {
				taskErr = service.TaskErrorWrapperLocal(bodyErr, "read_request_body_failed", http.StatusBadRequest)
				apiBodyErr = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
			}
			if retryParam.HasFailedChannels() {
				recordRelayErrorLog(c, relayInfo, apiBodyErr, false, true)
			}
			break
		}
		c.Request.Body = io.NopCloser(bodyStorage)

		// The channel's own retries re-send the submit to this same channel
		// and do not count against the global retries below.
		channelRetry := service.GetChannelRetryPolicy(c)
		for channelRetried := 0; ; channelRetried++ {
			result, taskErr = relay.RelayTaskSubmit(c, relayInfo)
			if !shouldRetryTaskSameChannel(c, channelRetry, channel.GetAutoBan(), taskErr, channelRetried) {
				break
			}
			logger.LogWarn(c, fmt.Sprintf("channel #%d returned upstream status %d, retrying the same channel (%d/%d) after %dms",
				channel.Id, taskErr.UpstreamStatusCode, channelRetried+1, channelRetry.Times, channelRetry.Interval.Milliseconds()))
			if !channelRetry.WaitBeforeRetry(c.Request.Context()) {
				break
			}
			if bodyStorage, bodyErr = common.GetBodyStorage(c); bodyErr != nil {
				break
			}
			c.Request.Body = io.NopCloser(bodyStorage)
			addUsedChannel(c, channel.Id)
		}
		if taskErr == nil {
			break
		}

		hadPreviousRetry := retryParam.HasFailedChannels()
		isMultiKey := common.GetContextKeyBool(c, constant.ContextKeyChannelIsMultiKey)
		multiKeyIndex := common.GetContextKeyInt(c, constant.ContextKeyChannelMultiKeyIndex)
		tokenGroup, usingGroup := resolveEffectiveUsingGroup(c, relayInfo, "")
		var taskAPIErr *types.NewAPIError
		if !taskErr.LocalError {
			taskAPIErr = types.NewOpenAIError(taskErr.Error, types.ErrorCodeBadResponseStatusCode, taskErr.StatusCode)
			lastFailure = &channelAttemptFailureSnapshot{
				apiErr:        taskAPIErr,
				taskErr:       taskErr,
				channelId:     channel.Id,
				channelName:   channel.Name,
				channelType:   channel.Type,
				usingGroup:    usingGroup,
				isMultiKey:    isMultiKey,
				multiKeyIndex: multiKeyIndex,
				upstreamReqId: c.GetString(common.UpstreamRequestIdKey),
			}
		}
		retryParam.RecordFailedChannel(channel.Id, isMultiKey, multiKeyIndex)

		willRetry := retryParam.HasNextIteration(common.RetryTimes) &&
			shouldRetryTaskRelay(c, channel.Id, taskErr, common.RetryTimes-retryParam.GetRetry())
		channelErrInfo := *types.NewChannelError(channel.Id, channel.Type, channel.Name, isMultiKey,
			common.GetContextKeyString(c, constant.ContextKeyChannelKey), channel.GetAutoBan())
		if willRetry {
			if !taskErr.LocalError {
				handleChannelFailure(c, channelErrInfo, taskAPIErr)
				pendingRetryLog = buildRelayErrorLogRecord(c, relayInfo, taskAPIErr, true, nil)
			}
			crossChannelRetried = true
			continue
		}

		if taskErr.LocalError {
			if hadPreviousRetry {
				recordRelayErrorLog(c, relayInfo,
					types.NewOpenAIError(taskErr.Error, types.ErrorCode(taskErr.Code), taskErr.StatusCode),
					false, true)
			}
			break
		}

		if !crossChannelRetried || operation_setting.ShouldReturnRealErrorOnRetryFailure(tokenGroup, usingGroup) {
			processChannelError(c, relayInfo, channelErrInfo, taskAPIErr, false)
			break
		}

		processChannelError(c, relayInfo, channelErrInfo, taskAPIErr, true)
		reason := "retry_stopped"
		if !retryParam.HasNextIteration(common.RetryTimes) {
			reason = "retry_times_exhausted"
		}
		taskErr = buildMaskedTaskRetryError(c, relayInfo, reason, lastFailure)
		retryFailureMasked = true
		break
	}

	useChannel := c.GetStringSlice("use_channel")
	if len(useChannel) > 1 {
		retryLogStr := fmt.Sprintf("重试：%s", strings.Trim(strings.Join(strings.Fields(fmt.Sprint(useChannel)), "->"), "[]"))
		logger.LogInfo(c, retryLogStr)
	}

	// ── 成功：结算 + 日志 + 插入任务 ──
	if taskErr == nil {
		if settleErr := service.SettleBilling(c, relayInfo, result.Quota); settleErr != nil {
			common.SysError("settle task billing error: " + settleErr.Error())
		}
		service.LogTaskConsumption(c, relayInfo)

		task := model.InitTask(result.Platform, relayInfo)
		task.PrivateData.UpstreamTaskID = result.UpstreamTaskID
		task.PrivateData.BillingSource = relayInfo.BillingSource
		task.PrivateData.SubscriptionId = relayInfo.SubscriptionId
		task.PrivateData.TokenId = relayInfo.TokenId
		task.PrivateData.NodeName = common.NodeName
		task.PrivateData.BillingContext = &model.TaskBillingContext{
			ModelPrice:      relayInfo.PriceData.ModelPrice,
			GroupRatio:      relayInfo.PriceData.GroupRatioInfo.GroupRatio,
			ModelRatio:      relayInfo.PriceData.ModelRatio,
			OtherRatios:     relayInfo.PriceData.OtherRatios(),
			BillingSpec:     relayInfo.BillingSpec,
			OriginModelName: relayInfo.OriginModelName,
			PerCallBilling:  common.StringsContains(constant.TaskPricePatches, relayInfo.OriginModelName) || relayInfo.PriceData.UsePrice,
		}
		task.Quota = result.Quota
		task.Data = result.TaskData
		task.Action = relayInfo.Action
		if insertErr := task.Insert(); insertErr != nil {
			common.SysError("insert task error: " + insertErr.Error())
		}
	}

	if taskErr != nil {
		if retryFailureMasked {
			c.JSON(taskErr.StatusCode, taskErr)
		} else {
			respondTaskError(c, taskErr)
		}
	}
}

// respondTaskError 统一输出 Task 错误响应（含 429 限流提示改写）
func respondTaskError(c *gin.Context, taskErr *taskdto.TaskError) {
	public := *taskErr
	public.Message = common.PublicErrorText(taskErr.Message)
	if taskErr.StatusCode == http.StatusTooManyRequests {
		public.Message = "当前分组上游负载已饱和，请稍后再试"
	}
	if !taskErr.LocalError {
		if replacement, ok := service.MatchErrorMessageOverride(c, public.Message); ok {
			public.Message = replacement
		}
	}
	c.JSON(public.StatusCode, &public)
}

// shouldRetryTaskSameChannel is shouldRetrySameChannel for task submits, whose
// upstream status is never remapped.
func shouldRetryTaskSameChannel(c *gin.Context, policy service.ChannelRetryPolicy, autoBan bool, taskErr *taskdto.TaskError, retried int) bool {
	if taskErr == nil || retried >= policy.Times {
		return false
	}
	if !policy.RetriesUpstreamStatus(taskErr.UpstreamStatusCode) {
		return false
	}
	// Same check processChannelError makes before disabling the channel.
	if autoBan && service.ShouldDisableChannel(types.NewOpenAIError(taskErr.Error, types.ErrorCodeBadResponseStatusCode, taskErr.StatusCode)) {
		return false
	}
	return c.Request.Context().Err() == nil && !c.Writer.Written()
}

func shouldRetryTaskRelay(c *gin.Context, channelId int, taskErr *taskdto.TaskError, retryTimes int) bool {
	if taskErr == nil {
		return false
	}
	if c.Request != nil && c.Request.Context().Err() != nil {
		return false
	}
	if c.Writer != nil && c.Writer.Written() {
		return false
	}
	if service.ShouldSkipRetryAfterChannelAffinityFailure(c) {
		return false
	}
	if retryTimes <= 0 {
		return false
	}
	if _, ok := c.Get("specific_channel_id"); ok {
		return false
	}
	if taskErr.StatusCode == http.StatusTooManyRequests {
		return true
	}
	if taskErr.StatusCode == 307 {
		return true
	}
	if taskErr.StatusCode/100 == 5 {
		// 超时不重试
		if operation_setting.IsAlwaysSkipRetryStatusCode(taskErr.StatusCode) {
			return false
		}
		return true
	}
	if taskErr.StatusCode == http.StatusBadRequest {
		return false
	}
	if taskErr.StatusCode == 408 {
		// azure处理超时不重试
		return false
	}
	if taskErr.LocalError {
		return false
	}
	if taskErr.StatusCode/100 == 2 {
		return false
	}
	return true
}
