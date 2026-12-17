package openai

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

func OaiResponsesHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	// read response body
	var responsesResponse dto.OpenAIResponsesResponse
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}
	err = common.Unmarshal(responseBody, &responsesResponse)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if oaiError := responsesResponse.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}

	// compute usage
	usage := dto.Usage{}
	if responsesResponse.Usage != nil {
		usage.PromptTokens = responsesResponse.Usage.InputTokens
		usage.CompletionTokens = responsesResponse.Usage.OutputTokens
		usage.TotalTokens = responsesResponse.Usage.TotalTokens
		if responsesResponse.Usage.InputTokensDetails != nil {
			usage.PromptTokensDetails.CachedTokens = responsesResponse.Usage.InputTokensDetails.CachedTokens
			usage.PromptTokensDetails.CacheWriteTokens = responsesResponse.Usage.InputTokensDetails.CacheWriteTokens
			usage.PromptTokensDetails.CachedCreationTokens = responsesResponse.Usage.InputTokensDetails.CachedCreationTokens
			usage.PromptTokensDetails.CacheCreationInputTokens = responsesResponse.Usage.InputTokensDetails.CacheCreationInputTokens
			usage.InputTokensDetails = responsesResponse.Usage.InputTokensDetails
		}
	}
	service.ApplyChannelCacheReadBillingRatio(info, &usage, &responseBody)

	// 写入新的 response body
	service.IOCopyBytesGracefully(c, resp, responseBody)

	// Count actual tool invocations from Output (not tool declarations).
	for _, output := range responsesResponse.Output {
		switch output.Type {
		case dto.BuildInCallWebSearchCall:
			info.CountBillableToolCall(dto.BuildInCallWebSearchCall, "")
		case dto.BuildInCallFileSearchCall:
			info.CountBillableToolCall(dto.BuildInCallFileSearchCall, "")
		case dto.BuildInCallFunctionCall:
			info.CountBillableToolCall(dto.BuildInCallFunctionCall, output.Name)
		}
	}

	imageCounter := &relaycommon.ImageGenerationCallCounter{}
	if !relaycommon.IsNonBillableResponsesStatus(responsesResponse.Status) {
		for i := range responsesResponse.Output {
			idx := i
			imageCounter.Observe(&responsesResponse.Output[i], &idx)
		}
	}
	imageCounter.Commit(info)

	return &usage, nil
}

func OaiResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		logger.LogError(c, "invalid response or response body")
		return nil, types.NewError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse)
	}

	defer service.CloseResponseBodyGracefully(resp)

	var usage = &dto.Usage{}
	var responseTextBuilder strings.Builder
	cacheBillingApplied := false
	imageCounter := &relaycommon.ImageGenerationCallCounter{}
	imageCommitted := false
	var firstTokenScan responsesFirstTokenScan

	bufferPreOutput := info != nil && info.ShouldBufferResponsesStreamPreOutput(c)
	committed := !bufferPreOutput
	var (
		buffered            []bufferedResponsesEvent
		bufferedBytes       int
		preCommitErr        *types.NewAPIError
		rawNonDataBuilder   strings.Builder
		rawNonDataCapturing bool
		rawNonDataAborted   bool
	)

	flushBuffered := func(commitHeaders func()) {
		committed = true
		commitHeaders()
		for _, item := range buffered {
			_ = helper.ResponseChunkData(c, item.resp, item.data)
		}
		buffered = nil
		bufferedBytes = 0
	}

	var scannerOpts []helper.StreamScannerOption
	if bufferPreOutput {
		isJSONContentType := strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "application/json")
		scannerOpts = append(scannerOpts,
			helper.WithDeferEventStreamHeaders(),
			helper.WithDeferredPingCommit(func(commitHeaders func()) bool {
				if committed || preCommitErr != nil {
					return committed
				}
				flushBuffered(commitHeaders)
				return true
			}),
			helper.WithNonDataLineObserver(func(line string) {
				if info.ReceivedResponseCount > 0 || rawNonDataAborted {
					return
				}
				trimmed := strings.TrimSpace(line)
				if !rawNonDataCapturing {
					if trimmed == "" {
						return
					}
					if !isJSONContentType && !strings.HasPrefix(trimmed, "{") {
						if !strings.HasPrefix(trimmed, ":") &&
							!strings.HasPrefix(trimmed, "event:") &&
							!strings.HasPrefix(trimmed, "id:") &&
							!strings.HasPrefix(trimmed, "retry:") {
							rawNonDataAborted = true
						}
						return
					}
					rawNonDataCapturing = true
				}
				if rawNonDataBuilder.Len()+len(line)+1 > maxResponsesPreOutputBufferedBytes {
					rawNonDataAborted = true
					rawNonDataBuilder.Reset()
					return
				}
				if rawNonDataBuilder.Len() > 0 {
					rawNonDataBuilder.WriteByte('\n')
				}
				rawNonDataBuilder.WriteString(line)
			}),
		)
	}

	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {

		// 检查当前数据是否包含 completed 状态和 usage 信息
		var streamResponse dto.ResponsesStreamResponse
		if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
			logger.LogError(c, "failed to unmarshal stream response: "+err.Error())
			sr.Error(err)
			return
		}
		outboundData := data
		if !committed {
			if isResponsesPreOutputErrorEvent(&streamResponse) {
				preCommitErr = buildResponsesPreOutputStreamError(data, &streamResponse, info.ChannelSetting.ResponsesStreamPreOutputRetryKeywords)
				sr.Stop(preCommitErr)
				return
			}
			if isResponsesIncompleteEvent(&streamResponse) {
				if candidateErr := buildResponsesPreOutputStreamError(data, &streamResponse, info.ChannelSetting.ResponsesStreamPreOutputRetryKeywords); types.IsForceRetryError(candidateErr) {
					preCommitErr = candidateErr
					sr.Stop(preCommitErr)
					return
				}
			}
			if isResponsesPreludeEvent(data, &streamResponse) &&
				len(buffered) < maxResponsesPreOutputBufferedEvents &&
				bufferedBytes+len(outboundData) <= maxResponsesPreOutputBufferedBytes {
				observeResponsesFirstTokenEvent(&firstTokenScan, &streamResponse)
				buffered = append(buffered, bufferedResponsesEvent{
					resp: streamResponse,
					data: outboundData,
				})
				bufferedBytes += len(outboundData)
				return
			}
			flushBuffered(sr.CommitHeaders)
		}
		observeResponsesFirstTokenEvent(&firstTokenScan, &streamResponse)
		switch streamResponse.Type {
		case "response.completed", "response.done":
			if streamResponse.Response != nil {
				applyResponsesStreamUsage(usage, streamResponse.Response.Usage)
				if !imageCommitted {
					if relaycommon.IsNonBillableResponsesStatus(streamResponse.Response.Status) {
						imageCounter.Reset()
						imageCounter.Commit(info)
						imageCommitted = true
					} else {
						for i := range streamResponse.Response.Output {
							idx := i
							imageCounter.Observe(&streamResponse.Response.Output[i], &idx)
						}
						imageCounter.Commit(info)
						imageCommitted = true
					}
				}
			} else if !imageCommitted {
				imageCounter.Commit(info)
				imageCommitted = true
			}
			bodyBytes := []byte(outboundData)
			service.ApplyChannelCacheReadBillingRatio(info, usage, &bodyBytes)
			outboundData = string(bodyBytes)
			cacheBillingApplied = true
		case "response.failed", "response.incomplete", "response.cancelled", "response.canceled":
			if streamResponse.Response != nil {
				applyResponsesStreamUsage(usage, streamResponse.Response.Usage)
			}
			if !imageCommitted {
				imageCounter.Reset()
				imageCounter.Commit(info)
				imageCommitted = true
			}
		case "response.output_text.delta":
			// 处理输出文本
			responseTextBuilder.WriteString(streamResponse.Delta)
		case dto.ResponsesOutputTypeItemDone:
			if streamResponse.Item != nil {
				switch streamResponse.Item.Type {
				case dto.BuildInCallWebSearchCall:
					info.CountBillableToolCall(dto.BuildInCallWebSearchCall, "")
				case dto.BuildInCallFileSearchCall:
					info.CountBillableToolCall(dto.BuildInCallFileSearchCall, "")
				case dto.BuildInCallFunctionCall:
					info.CountBillableToolCall(dto.BuildInCallFunctionCall, streamResponse.Item.Name)
				case dto.ResponsesOutputTypeImageGenerationCall:
					if !imageCommitted {
						imageCounter.Observe(streamResponse.Item, streamResponse.OutputIndex)
					}
				}
			}
		}
		writeErr := helper.ResponseChunkData(c, streamResponse, outboundData)

		// A completed response is the last event of a Responses stream: stop
		// once it has been written instead of waiting for the upstream to close
		// the connection, which it may hold open until STREAMING_TIMEOUT.
		completed := (streamResponse.Type == "response.completed" || streamResponse.Type == "response.done") &&
			streamResponse.Response != nil && relaycommon.IsCompletedResponsesStatus(streamResponse.Response.Status)
		// Some upstreams send a fake one-token completion and then
		// response.failed; first-token error correction must still see it.
		mayBeFakeCompletion := common.FirstTokenErrorCorrectionEnabled && usage.CompletionTokens <= 1
		if !completed || mayBeFakeCompletion {
			return
		}
		// A write skipped because the client left leaves the end to the
		// disconnect handling, except while draining: there the completion is
		// the upstream's own end and must finish the drain.
		if writeErr != nil && !info.DrainUpstreamOnClientDisconnect {
			return
		}
		sr.Done()
	}, scannerOpts...)

	if !committed {
		resetResponsesUsage(usage)
		imageCounter.Reset()
		if preCommitErr != nil {
			return usage, preCommitErr
		}
		clientGone := (c != nil && c.Request != nil && c.Request.Context().Err() != nil) ||
			(info != nil && info.StreamStatus != nil && info.StreamStatus.EndReason == relaycommon.StreamEndReasonClientGone)
		if clientGone {
			return usage, nil
		}
		if !firstTokenScan.sawTrueCompleted {
			if !rawNonDataAborted && info.ReceivedResponseCount == 0 {
				if rawJSON := strings.TrimSpace(rawNonDataBuilder.String()); rawJSON != "" {
					if rawErr := buildResponsesPreOutputRawJSONError(rawJSON, info.ChannelSetting.ResponsesStreamPreOutputRetryKeywords); rawErr != nil {
						return usage, rawErr
					}
				}
			}
			var (
				endReason relaycommon.StreamEndReason
				endErr    error
			)
			if info != nil && info.StreamStatus != nil {
				endReason = info.StreamStatus.UpstreamEndReason()
				endErr = info.StreamStatus.EndError
			}
			return usage, buildResponsesPreOutputEOFError(endReason, endErr)
		}
	}

	upstreamCompletion := usage.CompletionTokens
	estimatedCompletion := 0
	if upstreamCompletion == 0 {
		tempStr := responseTextBuilder.String()
		if len(tempStr) > 0 {
			estimatedCompletion = service.CountTextToken(tempStr, info.UpstreamModelName)
		}
	}

	dirty := cloneResponsesUsage(usage)
	decisionTokens := upstreamCompletion
	if upstreamCompletion == 0 && estimatedCompletion == 1 {
		decisionTokens = 1
		dirty.CompletionTokens = 1
	}
	if dirty.PromptTokens == 0 && dirty.CompletionTokens != 0 {
		dirty.PromptTokens = info.GetEstimatePromptTokens()
	}
	dirty.TotalTokens = dirty.PromptTokens + dirty.CompletionTokens

	// A drained stream reports the upstream's own end, so an upstream that cut
	// off after the client left still meets criterion 4 like a connected one.
	endReason := info.StreamStatus.UpstreamEndReason()
	if common.FirstTokenErrorCorrectionEnabled {
		decision := decideResponsesFirstTokenError(firstTokenScan, decisionTokens, endReason, common.FirstTokenErrorTreatAllOutputOneEnabled)
		if decision.Hit {
			if !cacheBillingApplied {
				service.ApplyChannelCacheReadBillingRatio(info, dirty, nil)
			}
			service.HandleResponsesFirstTokenError(c, info, dirty, decision.ErrorMessage)
			resetResponsesUsage(usage)
			return usage, types.NewError(fmt.Errorf("%s", decision.ErrorMessage), types.ErrorCodeBadResponse, types.ErrOptionWithSkipRetry())
		}
	}

	if usage.CompletionTokens == 0 && !(firstTokenScan.actualError && estimatedCompletion != 1) {
		usage.CompletionTokens = estimatedCompletion
	}

	if usage.PromptTokens == 0 && usage.CompletionTokens != 0 {
		usage.PromptTokens = info.GetEstimatePromptTokens()
	}

	usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens

	if !cacheBillingApplied {
		service.ApplyChannelCacheReadBillingRatio(info, usage, nil)
	}

	return usage, nil
}
