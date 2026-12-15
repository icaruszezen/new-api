package claude

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/relayconvert"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/model_setting"

	"github.com/gin-gonic/gin"
)

func stopReasonClaude2OpenAI(reason string) string {
	return relayconvert.StopReasonClaudeToOpenAI(reason)
}

func maybeMarkClaudeRefusal(c *gin.Context, stopReason string) {
	if c == nil {
		return
	}
	if strings.EqualFold(stopReason, "refusal") {
		common.SetContextKey(c, constant.ContextKeyAdminRejectReason, "claude_stop_reason=refusal")
	}
}

func StreamResponseClaude2OpenAI(claudeResponse *dto.ClaudeResponse) *dto.ChatCompletionsStreamResponse {
	return relayconvert.StreamResponseClaude2OpenAI(claudeResponse)
}

func ResponseClaude2OpenAI(claudeResponse *dto.ClaudeResponse) *dto.OpenAITextResponse {
	return relayconvert.ResponseClaude2OpenAI(claudeResponse)
}

type ClaudeResponseInfo = relayconvert.ClaudeResponseInfo

func cacheCreationTokensForOpenAIUsage(usage *dto.Usage) int {
	if usage == nil {
		return 0
	}
	openAIUsage := relayconvert.UsageFromClaudeUsage(usage)
	if openAIUsage == nil {
		return 0
	}
	return openAIUsage.PromptTokens - usage.PromptTokens - usage.PromptTokensDetails.CachedTokens
}

func buildOpenAIStyleUsageFromClaudeUsage(usage *dto.Usage) dto.Usage {
	mapped := relayconvert.UsageFromClaudeUsage(usage)
	if mapped == nil {
		return dto.Usage{}
	}
	return *mapped
}

func buildMessageDeltaPatchUsage(claudeResponse *dto.ClaudeResponse, claudeInfo *ClaudeResponseInfo) *dto.ClaudeUsage {
	return relayconvert.BuildMessageDeltaPatchUsage(claudeResponse, claudeInfo)
}

func shouldSkipClaudeMessageDeltaUsagePatch(info *relaycommon.RelayInfo) bool {
	if model_setting.GetGlobalSettings().PassThroughRequestEnabled {
		return true
	}
	if info == nil {
		return false
	}
	return info.ChannelSetting.PassThroughBodyEnabled
}

func patchClaudeMessageDeltaUsageData(data string, usage *dto.ClaudeUsage) string {
	return relayconvert.PatchClaudeMessageDeltaUsageData(data, usage)
}

func FormatClaudeResponseInfo(claudeResponse *dto.ClaudeResponse, oaiResponse *dto.ChatCompletionsStreamResponse, claudeInfo *ClaudeResponseInfo) bool {
	return relayconvert.FormatClaudeResponseInfo(claudeResponse, oaiResponse, claudeInfo)
}

func patchClaudeStreamChunkCacheBilling(info *relaycommon.RelayInfo, usage *dto.Usage, data string) string {
	bodyBytes := []byte(data)
	service.ApplyChannelCacheReadBillingRatio(info, usage, &bodyBytes)
	return string(bodyBytes)
}

// Stream tracks what reached the client separately from the upstream usage
// estimate. A converter can buffer or drop a whole Claude content block.
type Stream struct {
	*ClaudeResponseInfo
	started   bool
	hasOutput bool
}

func NewStream(c *gin.Context, info *relaycommon.RelayInfo) *Stream {
	return &Stream{ClaudeResponseInfo: &ClaudeResponseInfo{
		ResponseId: helper.GetResponseID(c),
		Created:    common.GetTimestamp(),
		Model:      info.UpstreamModelName,
		Usage:      &dto.Usage{},
	}}
}

func (s *Stream) HandleData(c *gin.Context, info *relaycommon.RelayInfo, data string) *types.NewAPIError {
	var claudeResponse dto.ClaudeResponse
	err := common.UnmarshalJsonStr(data, &claudeResponse)
	if err != nil {
		common.SysLog("error unmarshalling stream response: " + err.Error())
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if claudeError := claudeResponse.GetClaudeError(); claudeError != nil && claudeError.Type != "" {
		return types.WithClaudeError(*claudeError, http.StatusInternalServerError)
	}
	if claudeResponse.StopReason != "" {
		maybeMarkClaudeRefusal(c, claudeResponse.StopReason)
	}
	if claudeResponse.Delta != nil && claudeResponse.Delta.StopReason != nil {
		maybeMarkClaudeRefusal(c, *claudeResponse.Delta.StopReason)
	}
	if info.RelayFormat == types.RelayFormatClaude {
		FormatClaudeResponseInfo(&claudeResponse, nil, s.ClaudeResponseInfo)

		switch claudeResponse.Type {
		case "message_start":
			if claudeResponse.Message != nil {
				info.UpstreamModelName = claudeResponse.Message.Model
			}
			data = patchClaudeStreamChunkCacheBilling(info, s.Usage, data)
		case "message_delta":
			// 确保 message_delta 的 usage 包含完整的 input_tokens 和 cache 相关字段
			// 解决 AWS Bedrock 等上游返回的 message_delta 缺少这些字段的问题
			if !shouldSkipClaudeMessageDeltaUsagePatch(info) {
				data = patchClaudeMessageDeltaUsageData(data, buildMessageDeltaPatchUsage(&claudeResponse, s.ClaudeResponseInfo))
			}
			data = patchClaudeStreamChunkCacheBilling(info, s.Usage, data)
		}
		countClaudeStreamBillableTools(c, info, &claudeResponse)
		if err := helper.ClaudeChunkData(c, claudeResponse, data); err != nil {
			if !errors.Is(err, helper.ErrClientGone) {
				return types.NewError(err, types.ErrorCodeBadResponse, types.ErrOptionWithSkipRetry())
			}
		} else {
			s.started = true
			// In the native format the entire block is forwarded, including
			// server-side tool calls that are hidden in Chat Completions.
			s.hasOutput = s.hasOutput || s.ResponseText.Len() > 0
			if block := claudeResponse.ContentBlock; block != nil {
				switch block.Type {
				case "tool_use", "server_tool_use", "mcp_tool_use":
					s.hasOutput = s.hasOutput || block.Name != ""
				}
			}
		}
	} else if info.RelayFormat == types.RelayFormatOpenAI {
		response := StreamResponseClaude2OpenAI(&claudeResponse)

		if !FormatClaudeResponseInfo(&claudeResponse, response, s.ClaudeResponseInfo) {
			return nil
		}

		countClaudeStreamBillableTools(c, info, &claudeResponse)

		if response == nil {
			return nil
		}
		// 客户端已断开时写入被跳过，不是发送失败；usage 已在上面解析，排水继续
		if err := helper.ObjectData(c, response); err != nil {
			if !errors.Is(err, helper.ErrClientGone) {
				return types.NewError(err, types.ErrorCodeBadResponse, types.ErrOptionWithSkipRetry())
			}
		} else {
			s.started = true
			for _, choice := range response.Choices {
				delta := choice.Delta
				if delta.GetContentString() != "" || delta.GetReasoningContent() != "" || len(delta.ToolCalls) > 0 {
					s.hasOutput = true
				}
			}
		}
	}
	return nil
}

func countClaudeStreamBillableTools(c *gin.Context, info *relaycommon.RelayInfo, claudeResponse *dto.ClaudeResponse) {
	if claudeResponse == nil {
		return
	}
	if claudeResponse.Type == "content_block_start" &&
		claudeResponse.ContentBlock != nil &&
		claudeResponse.ContentBlock.Type == "tool_use" {
		info.CountBillableToolCall(dto.BuildInCallToolUse, claudeResponse.ContentBlock.Name)
	}
	if claudeResponse.Type == "message_delta" &&
		claudeResponse.Usage != nil &&
		claudeResponse.Usage.ServerToolUse != nil &&
		claudeResponse.Usage.ServerToolUse.WebSearchRequests > 0 {
		c.Set("claude_web_search_requests", claudeResponse.Usage.ServerToolUse.WebSearchRequests)
	}
}

// Finish handles a Claude or Bedrock stream exactly once. Once an event
// reaches the client, retrying would splice a second message into the first.
func (s *Stream) Finish(c *gin.Context, info *relaycommon.RelayInfo, streamErr *types.NewAPIError) (*dto.Usage, *types.NewAPIError) {
	if streamErr != nil {
		if !s.started {
			return nil, streamErr
		}
		if !s.hasOutput {
			types.ErrOptionWithSkipRetry()(streamErr)
			return nil, streamErr
		}
		if info != nil && info.StreamStatus != nil {
			info.StreamStatus.RecordError(streamErr.Error())
		}
		helper.StreamErrorData(c, info.RelayFormat, streamErr)
		completeClaudeStreamUsage(c, info, s.ClaudeResponseInfo)
		return s.Usage, nil
	}
	completeClaudeStreamUsage(c, info, s.ClaudeResponseInfo)

	if info.RelayFormat == types.RelayFormatOpenAI {
		// Intermediate OpenAI-format stream chunks omit usage; scale once for billing/final usage chunk.
		service.ApplyChannelCacheReadBillingRatio(info, s.Usage, nil)
		if info.ShouldIncludeUsage {
			openAIUsage := buildOpenAIStyleUsageFromClaudeUsage(s.Usage)
			response := helper.GenerateFinalUsageResponse(s.ResponseId, s.Created, info.UpstreamModelName, openAIUsage)
			err := helper.ObjectData(c, response)
			if err != nil && !errors.Is(err, helper.ErrClientGone) {
				common.SysLog("send final response failed: " + err.Error())
			}
		}
		helper.Done(c)
	}
	return s.Usage, nil
}

// completeClaudeStreamUsage fills the usage a stream left unreported from the
// streamed content and finalizes its billing usage.
func completeClaudeStreamUsage(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo) {
	// Claude input_tokens excludes cache reads and writes, so a fully cached
	// prompt reports zero input; the prompt is uncounted only when the total
	// with cache is zero as well. Zero output is uncounted only when content
	// was streamed, so a refusal before any output keeps its zeros.
	missingInputUsage := buildOpenAIStyleUsageFromClaudeUsage(claudeInfo.Usage).PromptTokens == 0
	missingOutputUsage := claudeInfo.Usage.CompletionTokens == 0 && claudeInfo.ResponseText.Len() > 0
	if missingInputUsage || missingOutputUsage || !claudeInfo.Done {
		if common.DebugEnabled {
			common.SysLog("claude response usage is not complete, maybe upstream error")
		}
		// 只补缺失字段，不整份覆盖——保留 message_start 已拿到的 cache 字段
		fallback := service.ResponseText2Usage(c, claudeInfo.ResponseText.String(), info.UpstreamModelName, info.GetEstimatePromptTokens())
		if missingOutputUsage ||
			(!claudeInfo.Done && fallback.CompletionTokens > claudeInfo.Usage.CompletionTokens) {
			claudeInfo.Usage.CompletionTokens = fallback.CompletionTokens
		}
		if missingInputUsage {
			claudeInfo.Usage.PromptTokens = fallback.PromptTokens
		}
		claudeInfo.Usage.TotalTokens = claudeInfo.Usage.PromptTokens + claudeInfo.Usage.CompletionTokens
		// 结算读的是 BillingUsage，它按 message_start/message_delta 当时的上游数建好（message_start 的 output_tokens 通常只有 1）。
		// 上面用本地估算补了输出时（message_delta 没到：客户端断开、排水超时、上游截断）要同步进去，
		// 否则这类流只按 1 个输出 token 结算。输入只在上游一个 prompt token 都没报（连 cache 也没有）时才补：
		// Anthropic 的 input_tokens 不含 cache，上游报了 cache 时本地估算的整段 prompt 会把缓存部分再按原价计一次。
		if billing := claudeInfo.Usage.BillingUsage; billing != nil && billing.ClaudeUsage != nil {
			cu := billing.ClaudeUsage
			if cu.OutputTokens != claudeInfo.Usage.CompletionTokens {
				cu.OutputTokens = claudeInfo.Usage.CompletionTokens
				billing.Estimated = true
			}
			if cu.InputTokens == 0 && cu.CacheReadInputTokens == 0 && cu.GetCacheCreationTotalTokens() == 0 && claudeInfo.Usage.PromptTokens > 0 {
				cu.InputTokens = claudeInfo.Usage.PromptTokens
				billing.Estimated = true
			}
		}
	}
	if claudeInfo.Usage != nil {
		claudeInfo.Usage.UsageSemantic = "anthropic"
	}
	if claudeInfo.Usage != nil && claudeInfo.Usage.BillingUsage == nil {
		billingUsage := buildMessageDeltaPatchUsage(nil, claudeInfo)
		if billingUsage.OutputTokens == 0 {
			// 上游没给 usage 时，本地补估的输出也要进计费用量，否则有输出仍按 0 输出结算
			billingUsage.OutputTokens = claudeInfo.Usage.CompletionTokens
		}
		claudeInfo.Usage.BillingUsage = dto.NewClaudeMessagesBillingUsage(billingUsage)
	}
}

func ClaudeStreamHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (*dto.Usage, *types.NewAPIError) {
	stream := NewStream(c, info)
	var err *types.NewAPIError
	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		err = stream.HandleData(c, info, data)
		if err != nil {
			sr.Stop(err)
		}
	})
	return stream.Finish(c, info, err)
}

func HandleClaudeResponseData(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo, httpResp *http.Response, data []byte) *types.NewAPIError {
	var claudeResponse dto.ClaudeResponse
	err := common.Unmarshal(data, &claudeResponse)
	if err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if claudeError := claudeResponse.GetClaudeError(); claudeError != nil && claudeError.Type != "" {
		return types.WithClaudeError(*claudeError, http.StatusInternalServerError)
	}
	maybeMarkClaudeRefusal(c, claudeResponse.StopReason)
	if claudeInfo.Usage == nil {
		claudeInfo.Usage = &dto.Usage{}
	}
	if claudeResponse.Usage != nil {
		claudeInfo.Usage.PromptTokens = claudeResponse.Usage.InputTokens
		claudeInfo.Usage.CompletionTokens = claudeResponse.Usage.OutputTokens
		claudeInfo.Usage.TotalTokens = claudeResponse.Usage.InputTokens + claudeResponse.Usage.OutputTokens
		claudeInfo.Usage.UsageSemantic = "anthropic"
		claudeInfo.Usage.BillingUsage = dto.NewClaudeMessagesBillingUsage(claudeResponse.Usage)
		claudeInfo.Usage.PromptTokensDetails.CachedTokens = claudeResponse.Usage.CacheReadInputTokens
		claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens = claudeResponse.Usage.CacheCreationInputTokens
		claudeInfo.Usage.ClaudeCacheCreation5mTokens = claudeResponse.Usage.GetCacheCreation5mTokens()
		claudeInfo.Usage.ClaudeCacheCreation1hTokens = claudeResponse.Usage.GetCacheCreation1hTokens()
		claudeInfo.Usage.CompletionTokenDetails.ReasoningTokens = claudeResponse.Usage.GetThinkingTokens()
	}
	var responseData []byte
	switch info.RelayFormat {
	case types.RelayFormatOpenAI:
		service.ApplyChannelCacheReadBillingRatio(info, claudeInfo.Usage, nil)
		openaiResponse := ResponseClaude2OpenAI(&claudeResponse)
		openaiResponse.Usage = buildOpenAIStyleUsageFromClaudeUsage(claudeInfo.Usage)
		responseData, err = common.Marshal(openaiResponse)
		if err != nil {
			return types.NewError(err, types.ErrorCodeBadResponseBody)
		}
	case types.RelayFormatClaude:
		responseData = data
		service.ApplyChannelCacheReadBillingRatio(info, claudeInfo.Usage, &responseData)
	}

	if claudeResponse.Usage != nil && claudeResponse.Usage.ServerToolUse != nil && claudeResponse.Usage.ServerToolUse.WebSearchRequests > 0 {
		c.Set("claude_web_search_requests", claudeResponse.Usage.ServerToolUse.WebSearchRequests)
	}

	for _, block := range claudeResponse.Content {
		if block.Type == "tool_use" {
			info.CountBillableToolCall(dto.BuildInCallToolUse, block.Name)
		}
	}

	service.IOCopyBytesGracefully(c, httpResp, responseData)
	return nil
}

func ClaudeHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	claudeInfo := &ClaudeResponseInfo{
		ResponseId:   helper.GetResponseID(c),
		Created:      common.GetTimestamp(),
		Model:        info.UpstreamModelName,
		ResponseText: strings.Builder{},
		Usage:        &dto.Usage{},
	}
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	logger.LogDebug(c, "responseBody: %s", responseBody)
	handleErr := HandleClaudeResponseData(c, info, claudeInfo, resp, responseBody)
	if handleErr != nil {
		return nil, handleErr
	}
	return claudeInfo.Usage, nil
}
