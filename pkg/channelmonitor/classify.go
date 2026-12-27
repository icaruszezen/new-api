package channelmonitor

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/relaykit/types"
)

// statusOriginConnectionTimedOut 是 Cloudflare 等反代返回的回源连接超时状态码。
const statusOriginConnectionTimedOut = 522

// IsExcludedMonitorStatusError 判定该错误是否携带始终排除出渠道监控统计的 HTTP 状态码
// （400 / 522），同时检查最终状态码与状态码映射前的上游原始状态码。
func IsExcludedMonitorStatusError(err *types.NewAPIError) bool {
	if err == nil {
		return false
	}
	switch err.StatusCode {
	case http.StatusBadRequest, statusOriginConnectionTimedOut:
		return true
	}
	switch err.UpstreamStatusCode() {
	case http.StatusBadRequest, statusOriginConnectionTimedOut:
		return true
	}
	return false
}

// ShouldIgnoreError 判定该失败是否应从渠道监控成败分母中扣除。
func ShouldIgnoreError(err *types.NewAPIError) bool {
	return shouldIgnoreMonitorError(err)
}

// shouldIgnoreMonitorError 判定该失败是否应从渠道监控成败分母中扣除。
// 对齐 sub2api V2 默认忽略分类，并排除全部 400 / 522 报错：这些错误不算成功，也不记失败。
func shouldIgnoreMonitorError(err *types.NewAPIError) bool {
	if err == nil {
		return false
	}
	if IsExcludedMonitorStatusError(err) {
		return true
	}
	if types.IsChannelError(err) {
		return false
	}

	switch err.GetErrorCode() {
	case types.ErrorCodeInsufficientUserQuota,
		types.ErrorCodePreConsumeTokenQuotaFailed,
		types.ErrorCodeAccessDenied,
		types.ErrorCodeModelNotFound,
		types.ErrorCodePromptBlocked,
		types.ErrorCodeSensitiveWordsDetected,
		types.ErrorCodeViolationFeeGrokCSAM:
		return true
	}

	switch err.StatusCode {
	case http.StatusUnauthorized, http.StatusNotFound, 499:
		return true
	}

	if errors.Is(err, context.Canceled) {
		return true
	}

	text := strings.ToLower(strings.Join([]string{
		string(err.GetErrorCode()),
		string(err.GetErrorType()),
		err.Error(),
	}, " "))
	return containsMonitorIgnoreText(text)
}

// ShouldIgnoreErrorLog 对日志表中回填的错误记录复用与实时采样一致的排除规则。
func ShouldIgnoreErrorLog(statusCode int, errorType string, errorCode string, content string) bool {
	if statusCode == http.StatusBadRequest || statusCode == statusOriginConnectionTimedOut {
		return true
	}
	if strings.HasPrefix(errorCode, "channel:") {
		return false
	}

	switch types.ErrorCode(errorCode) {
	case types.ErrorCodeInsufficientUserQuota,
		types.ErrorCodePreConsumeTokenQuotaFailed,
		types.ErrorCodeAccessDenied,
		types.ErrorCodeModelNotFound,
		types.ErrorCodePromptBlocked,
		types.ErrorCodeSensitiveWordsDetected,
		types.ErrorCodeViolationFeeGrokCSAM:
		return true
	}

	switch statusCode {
	case http.StatusUnauthorized, http.StatusNotFound, 499:
		return true
	}

	text := strings.ToLower(strings.Join([]string{
		errorCode,
		errorType,
		content,
	}, " "))
	return containsMonitorIgnoreText(text)
}

func containsMonitorIgnoreText(text string) bool {
	needles := []string{
		"context canceled",
		"context cancelled",
		"client cancelled",
		"client canceled",
		"unauthorized",
		"invalid api key",
		"invalid_api_key",
		"content policy",
		"content_policy",
		"safety policy",
		"moderation",
		"blocked keyword",
		"context window",
		"context length",
		"maximum prompt length",
		"group not allowed",
		"group_not_allowed",
		"does not support the requested model",
		"model not supported",
		"unsupported model",
		"run out of credits",
		"insufficient balance",
		"insufficient quota",
		"quota exceeded",
	}
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}
