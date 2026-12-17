package openai

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/tidwall/gjson"
)

const (
	maxResponsesPreOutputBufferedEvents = 64
	maxResponsesPreOutputBufferedBytes  = 256 << 10 // 256 KiB
)

type bufferedResponsesEvent struct {
	resp dto.ResponsesStreamResponse
	data string
}

func isResponsesPreOutputErrorEvent(ev *dto.ResponsesStreamResponse) bool {
	if ev == nil {
		return false
	}
	switch ev.Type {
	case "error", "response.error", "response.failed", "response.incomplete":
		return true
	}
	if ev.Response != nil && relaycommon.IsFailedOrIncompleteResponsesStatus(ev.Response.Status) {
		return true
	}
	return extractResponsesStreamErrorMessage(ev) != ""
}

func isResponsesPreludeEvent(rawData string, ev *dto.ResponsesStreamResponse) bool {
	if ev == nil || ev.Delta != "" {
		return false
	}
	switch ev.Type {
	case "response.created", "response.queued", "response.in_progress":
		if ev.Response == nil {
			return true
		}
		for i := range ev.Response.Output {
			if responsesOutputHasSubstantiveContent(&ev.Response.Output[i]) {
				return false
			}
		}
		return true
	case dto.ResponsesOutputTypeItemAdded:
		return !responsesOutputHasSubstantiveContent(ev.Item)
	case "response.content_part.added", "response.reasoning_summary_part.added":
		if ev.Part != nil && ev.Part.Text != "" {
			return false
		}
		if rawData != "" && gjson.Get(rawData, "part.refusal").String() != "" {
			return false
		}
		return true
	default:
		return false
	}
}

func responsesOutputHasSubstantiveContent(item *dto.ResponsesOutput) bool {
	if item == nil {
		return false
	}
	switch item.Type {
	case "", "message", "reasoning":
	default:
		return true
	}
	if strings.TrimSpace(item.Result) != "" {
		return true
	}
	if strings.TrimSpace(item.ArgumentsString()) != "" {
		return true
	}
	for _, content := range item.Content {
		if content.Text != "" {
			return true
		}
	}
	for _, summary := range item.Summary {
		if summary.Text != "" {
			return true
		}
	}
	return false
}

func buildResponsesPreOutputStreamError(rawData string, ev *dto.ResponsesStreamResponse, keywords []string) *types.NewAPIError {
	var responseErr *types.OpenAIError
	var incompleteReason string
	if ev != nil && ev.Response != nil {
		responseErr = ev.Response.GetOpenAIError()
		if ev.Response.IncompleteDetails != nil {
			incompleteReason = strings.TrimSpace(ev.Response.IncompleteDetails.Reason)
		}
	}
	var eventErr *types.OpenAIError
	if ev != nil {
		eventErr = dto.GetOpenAIError(ev.Error)
	}

	msg := extractResponsesStreamErrorMessage(ev)
	if msg == "" && incompleteReason != "" {
		msg = incompleteReason
	}
	if msg == "" {
		if ev != nil && ev.Type != "" {
			msg = fmt.Sprintf("responses stream error: %s", ev.Type)
		} else {
			msg = "responses stream error"
		}
	}

	errType := ""
	if responseErr != nil && strings.TrimSpace(responseErr.Type) != "" {
		errType = strings.TrimSpace(responseErr.Type)
	} else if eventErr != nil && strings.TrimSpace(eventErr.Type) != "" {
		errType = strings.TrimSpace(eventErr.Type)
	}
	if errType == "" {
		errType = "upstream_error"
	}

	var rawEventCode any
	if ev != nil {
		rawEventCode = ev.Code
	}
	errCode := firstNonEmptyErrorCode(rawEventCode, eventErr, responseErr)

	errParam := ""
	if responseErr != nil && strings.TrimSpace(responseErr.Param) != "" {
		errParam = strings.TrimSpace(responseErr.Param)
	} else if eventErr != nil && strings.TrimSpace(eventErr.Param) != "" {
		errParam = strings.TrimSpace(eventErr.Param)
	}

	var errMetadata []byte
	if responseErr != nil && len(responseErr.Metadata) > 0 {
		errMetadata = responseErr.Metadata
	} else if eventErr != nil && len(eventErr.Metadata) > 0 {
		errMetadata = eventErr.Metadata
	}

	matchFields := collectResponsesStreamErrorMatchFields(ev, responseErr, eventErr, incompleteReason, msg)
	matched := matchesResponsesPreOutputRetryKeywords(matchFields, keywords)

	statusCode := classifyResponsesPreOutputStreamStatus(rawData, ev, responseErr, eventErr, msg, errCode, errType, incompleteReason)

	codeField := any(errCode)
	if errCode == "" {
		codeField = types.ErrorCodeBadResponse
	}
	oaiErr := types.OpenAIError{
		Message:  msg,
		Type:     errType,
		Param:    errParam,
		Code:     codeField,
		Metadata: errMetadata,
	}

	opts := []types.NewAPIErrorOptions{types.ErrOptionWithUpstreamStatusCode(statusCode)}
	if matched {
		opts = append(opts, types.ErrOptionWithForceRetry())
	} else {
		opts = append(opts, types.ErrOptionWithSkipRetry())
	}
	return types.WithOpenAIError(oaiErr, statusCode, opts...)
}

func collectResponsesStreamErrorMatchFields(
	ev *dto.ResponsesStreamResponse,
	responseErr *types.OpenAIError,
	eventErr *types.OpenAIError,
	incompleteReason string,
	fallbackMsg string,
) []string {
	var fields []string
	appendNonEmpty := func(s string) {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			fields = append(fields, trimmed)
		}
	}
	if responseErr != nil {
		appendNonEmpty(responseErr.Message)
		appendNonEmpty(responseErr.Type)
		appendNonEmpty(formatErrorCode(responseErr.Code))
	}
	if eventErr != nil {
		appendNonEmpty(eventErr.Message)
		appendNonEmpty(eventErr.Type)
		appendNonEmpty(formatErrorCode(eventErr.Code))
	}
	if ev != nil {
		appendNonEmpty(ev.Message)
		appendNonEmpty(formatErrorCode(ev.Code))
	}
	appendNonEmpty(incompleteReason)
	if len(fields) == 0 {
		appendNonEmpty(fallbackMsg)
	}
	return fields
}

func matchesResponsesPreOutputRetryKeywords(fields []string, keywords []string) bool {
	if len(fields) == 0 || len(keywords) == 0 {
		return false
	}
	lowerFields := make([]string, 0, len(fields))
	for _, field := range fields {
		lowerFields = append(lowerFields, strings.ToLower(field))
	}
	for _, keyword := range keywords {
		trimmed := strings.TrimSpace(keyword)
		if trimmed == "" {
			continue
		}
		needle := strings.ToLower(trimmed)
		for _, field := range lowerFields {
			if strings.Contains(field, needle) {
				return true
			}
		}
	}
	return false
}

func classifyResponsesPreOutputStreamStatus(
	rawData string,
	ev *dto.ResponsesStreamResponse,
	responseErr *types.OpenAIError,
	eventErr *types.OpenAIError,
	msg string,
	errCode string,
	errType string,
	incompleteReason string,
) int {
	numericStatus := extractResponsesStreamHTTPStatus(rawData, ev, responseErr, eventErr)
	lowerCode := strings.ToLower(errCode)
	lowerType := strings.ToLower(errType)
	lowerMsg := strings.ToLower(msg)
	lowerReason := strings.ToLower(incompleteReason)

	// 1. Rate limit -> 429 (checked before server_error because proxies often wrap
	// rate-limit messages inside type="server_error").
	if numericStatus == http.StatusTooManyRequests ||
		containsAnySubstring(lowerCode, "rate_limit", "too_many_requests", "tokens_per_min", "requests_per_min") ||
		containsAnySubstring(lowerType, "rate_limit", "too_many_requests") ||
		containsAnySubstring(lowerMsg, "rate limit", "rate_limit", "too many requests", "429", "quota exceeded", "concurrency limit") {
		return http.StatusTooManyRequests
	}

	// 2. Upstream authentication / key error -> 401 (never misclassified as client 400).
	if numericStatus == http.StatusUnauthorized ||
		containsAnySubstring(lowerCode, "invalid_api_key", "authentication_error") ||
		containsAnySubstring(lowerType, "invalid_api_key", "authentication_error") {
		return http.StatusUnauthorized
	}

	// 3. Client request / policy / parameter validation error -> 400.
	isUpstreamAccountErr := containsAnySubstring(lowerCode, "invalid_api_key", "authentication_error", "permission_denied", "insufficient_quota") ||
		containsAnySubstring(lowerType, "invalid_api_key", "authentication_error", "permission_denied", "insufficient_quota")
	if !isUpstreamAccountErr && (numericStatus == http.StatusBadRequest ||
		numericStatus == http.StatusRequestEntityTooLarge ||
		numericStatus == http.StatusUnprocessableEntity ||
		containsAnySubstring(lowerCode,
			"invalid_request",
			"context_length_exceeded",
			"content_policy_violation",
			"content_filter",
			"string_above_max_length",
			"invalid_prompt",
			"invalid_value",
			"missing_required_parameter",
			"unsupported_parameter",
		) ||
		containsAnySubstring(lowerType,
			"invalid_request",
			"context_length_exceeded",
			"content_policy_violation",
			"content_filter",
		) ||
		containsAnySubstring(lowerReason, "content_filter")) {
		return http.StatusBadRequest
	}

	// 4. Overloaded / unavailable / upstream server_error -> 503.
	if numericStatus == http.StatusServiceUnavailable ||
		numericStatus == 529 ||
		containsAnySubstring(lowerCode, "server_error", "overloaded", "service_unavailable", "model_overloaded", "slow_down") ||
		containsAnySubstring(lowerType, "server_error", "overloaded", "service_unavailable", "model_overloaded") ||
		containsAnySubstring(lowerMsg, "overloaded", "temporarily unavailable", "service unavailable", "server is busy") {
		return http.StatusServiceUnavailable
	}

	// 5. Fallback -> 502 Bad Gateway (never default 500).
	return http.StatusBadGateway
}

func extractResponsesStreamHTTPStatus(
	rawData string,
	ev *dto.ResponsesStreamResponse,
	responseErr *types.OpenAIError,
	eventErr *types.OpenAIError,
) int {
	if rawData != "" {
		for _, res := range gjson.GetMany(rawData, "status", "error.status", "response.error.status") {
			if code := parseHTTPStatusFromGJSON(res); code != 0 {
				return code
			}
		}
	}
	var rawCode any
	if ev != nil {
		rawCode = ev.Code
	}
	for _, candidate := range []string{
		formatErrorCode(rawCode),
		errorCodeString(eventErr),
		errorCodeString(responseErr),
	} {
		if code, err := strconv.Atoi(candidate); err == nil && code >= 400 && code <= 599 {
			return code
		}
	}
	return 0
}

func parseHTTPStatusFromGJSON(res gjson.Result) int {
	if !res.Exists() {
		return 0
	}
	if res.Type == gjson.Number {
		code := int(res.Int())
		if code >= 400 && code <= 599 {
			return code
		}
		return 0
	}
	if res.Type == gjson.String {
		if code, err := strconv.Atoi(strings.TrimSpace(res.String())); err == nil && code >= 400 && code <= 599 {
			return code
		}
	}
	return 0
}

func errorCodeString(oaiErr *types.OpenAIError) string {
	if oaiErr == nil {
		return ""
	}
	return formatErrorCode(oaiErr.Code)
}

func containsAnySubstring(haystack string, needles ...string) bool {
	if haystack == "" {
		return false
	}
	for _, needle := range needles {
		if strings.Contains(haystack, needle) {
			return true
		}
	}
	return false
}

func buildResponsesPreOutputEOFError(endReason relaycommon.StreamEndReason, endErr error) *types.NewAPIError {
	if endReason == relaycommon.StreamEndReasonTimeout {
		return types.NewOpenAIError(
			errors.New("upstream stream timed out before output"),
			types.ErrorCodeBadResponse,
			http.StatusGatewayTimeout,
			types.ErrOptionWithUpstreamStatusCode(http.StatusGatewayTimeout),
			types.ErrOptionWithSkipRetry(),
		)
	}
	msg := firstTokenErrorEOFMessage
	if endReason == relaycommon.StreamEndReasonScannerErr && endErr != nil {
		msg = endErr.Error()
	}
	return types.NewOpenAIError(
		errors.New(msg),
		types.ErrorCodeBadResponse,
		http.StatusBadGateway,
		types.ErrOptionWithUpstreamStatusCode(http.StatusBadGateway),
		types.ErrOptionWithForceRetry(),
	)
}
