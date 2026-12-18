package openai

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/tidwall/gjson"
)

const (
	maxResponsesPreOutputBufferedEvents = 64
	maxResponsesPreOutputBufferedBytes  = 256 << 10 // 256 KiB
	maxResponsesRawFallbackErrorBytes   = 2 << 10   // 2 KiB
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
	case "error", "response.error", "response.failed":
		return true
	}
	if ev.Response != nil && relaycommon.IsFailedResponsesStatus(ev.Response.Status) {
		return true
	}
	return hasExplicitResponsesError(ev)
}

func isResponsesIncompleteEvent(ev *dto.ResponsesStreamResponse) bool {
	if ev == nil {
		return false
	}
	if ev.Type == "response.incomplete" {
		return true
	}
	return ev.Response != nil && relaycommon.IsIncompleteResponsesStatus(ev.Response.Status)
}

func hasExplicitResponsesError(ev *dto.ResponsesStreamResponse) bool {
	if ev == nil {
		return false
	}
	if ev.Response != nil && isNonEmptyOpenAIError(ev.Response.GetOpenAIError()) {
		return true
	}
	if isNonEmptyOpenAIError(dto.GetOpenAIError(ev.Error)) {
		return true
	}
	return extractResponsesStreamErrorMessage(ev) != ""
}

func isNonEmptyOpenAIError(oaiErr *types.OpenAIError) bool {
	if oaiErr == nil {
		return false
	}
	return strings.TrimSpace(oaiErr.Message) != "" ||
		strings.TrimSpace(oaiErr.Type) != "" ||
		formatErrorCode(oaiErr.Code) != ""
}

func isIgnorableResponsesBlankText(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		switch r {
		case '\x00', '\u200b', '\u200c', '\u200d', '\u2060', '\ufeff':
			continue
		default:
			return false
		}
	}
	return true
}

func isTextLikeResponsesPartType(partType string) bool {
	switch strings.TrimSpace(partType) {
	case "", "output_text", "input_text", "summary_text", "reasoning_text", "text":
		return true
	default:
		return false
	}
}

func isResponsesPreludeEvent(rawData string, ev *dto.ResponsesStreamResponse) bool {
	return isResponsesPreludeEventWithOptions(rawData, ev, false)
}

func isResponsesPreludeEventWithOptions(rawData string, ev *dto.ResponsesStreamResponse, ignoreBlank bool) bool {
	if ev == nil {
		return false
	}
	if !ignoreBlank {
		if ev.Delta != "" {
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

	if isResponsesPreOutputErrorEvent(ev) || isResponsesIncompleteEvent(ev) {
		return false
	}
	switch ev.Type {
	case "response.completed", "response.done", "response.cancelled", "response.canceled":
		return false
	}
	if ev.Response != nil && (relaycommon.IsCompletedResponsesStatus(ev.Response.Status) ||
		relaycommon.IsFailedOrIncompleteResponsesStatus(ev.Response.Status) ||
		relaycommon.IsNonBillableResponsesStatus(ev.Response.Status)) {
		return false
	}
	if rawData != "" && gjson.Get(rawData, "sub2api_placeholder").Bool() {
		return true
	}

	switch ev.Type {
	case "response.metadata":
		return true
	case "response.created", "response.queued", "response.in_progress":
		if !isIgnorableResponsesBlankText(ev.Delta) {
			return false
		}
		if ev.Response == nil {
			return true
		}
		for i := range ev.Response.Output {
			if responsesOutputHasSubstantiveContentWithOptions(&ev.Response.Output[i], rawData, fmt.Sprintf("response.output.%d", i), true) {
				return false
			}
		}
		return true
	case dto.ResponsesOutputTypeItemAdded, dto.ResponsesOutputTypeItemDone:
		if !isIgnorableResponsesBlankText(ev.Delta) {
			return false
		}
		return !responsesOutputHasSubstantiveContentWithOptions(ev.Item, rawData, "item", true)
	case "response.content_part.added", "response.content_part.done",
		"response.reasoning_summary_part.added", "response.reasoning_summary_part.done":
		if !isIgnorableResponsesBlankText(ev.Delta) {
			return false
		}
		if ev.Part != nil && (!isTextLikeResponsesPartType(ev.Part.Type) || !isIgnorableResponsesBlankText(ev.Part.Text)) {
			return false
		}
		if rawData != "" {
			if !isTextLikeResponsesPartType(gjson.Get(rawData, "part.type").String()) {
				return false
			}
			if !isIgnorableResponsesBlankText(gjson.Get(rawData, "part.refusal").String()) {
				return false
			}
		}
		return true
	case "response.output_text.delta", "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
		return isIgnorableResponsesBlankText(ev.Delta)
	case "response.output_text.done", "response.reasoning_summary_text.done", "response.reasoning_text.done":
		if !isIgnorableResponsesBlankText(ev.Delta) {
			return false
		}
		if rawData != "" && !isIgnorableResponsesBlankText(gjson.Get(rawData, "text").String()) {
			return false
		}
		return true
	default:
		return false
	}
}

func responsesOutputHasSubstantiveContent(item *dto.ResponsesOutput) bool {
	return responsesOutputHasSubstantiveContentWithOptions(item, "", "", false)
}

func responsesOutputHasSubstantiveContentWithOptions(item *dto.ResponsesOutput, rawData string, itemPath string, ignoreBlank bool) bool {
	if item == nil {
		return false
	}
	switch item.Type {
	case "", "message", "reasoning":
	default:
		return true
	}
	if !ignoreBlank {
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

	if !isIgnorableResponsesBlankText(item.Result) {
		return true
	}
	if !isIgnorableResponsesBlankText(item.ArgumentsString()) {
		return true
	}
	for idx, content := range item.Content {
		if !isTextLikeResponsesPartType(content.Type) {
			return true
		}
		if !isIgnorableResponsesBlankText(content.Text) {
			return true
		}
		if rawData != "" && itemPath != "" && !isIgnorableResponsesBlankText(gjson.Get(rawData, fmt.Sprintf("%s.content.%d.refusal", itemPath, idx)).String()) {
			return true
		}
	}
	for _, summary := range item.Summary {
		if !isTextLikeResponsesPartType(summary.Type) {
			return true
		}
		if !isIgnorableResponsesBlankText(summary.Text) {
			return true
		}
	}
	return false
}

func buildResponsesPreOutputStreamError(rawData string, ev *dto.ResponsesStreamResponse, keywords []string, alreadyCommitted bool) *types.NewAPIError {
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

	var rawEventCode any
	if ev != nil {
		rawEventCode = ev.Code
	}
	errCode := firstNonEmptyErrorCode(rawEventCode, eventErr, responseErr)

	msg := extractResponsesStreamErrorMessage(ev)
	if msg == "" && incompleteReason != "" {
		msg = incompleteReason
	}
	if msg == "" && errCode != "" {
		msg = errCode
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

	errParam := ""
	if responseErr != nil && strings.TrimSpace(responseErr.Param) != "" {
		errParam = strings.TrimSpace(responseErr.Param)
	} else if eventErr != nil && strings.TrimSpace(eventErr.Param) != "" {
		errParam = strings.TrimSpace(eventErr.Param)
	}

	matchFields := collectResponsesStreamErrorMatchFields(ev, responseErr, eventErr, incompleteReason, msg)
	matched := matchesResponsesPreOutputRetryKeywords(matchFields, keywords)

	statusCode := classifyResponsesPreOutputStreamStatus(rawData, ev, responseErr, eventErr, msg, errCode, errType, incompleteReason)

	codeField := any(errCode)
	if errCode == "" {
		codeField = types.ErrorCodeBadResponse
	}
	oaiErr := types.OpenAIError{
		Message: msg,
		Type:    errType,
		Param:   errParam,
		Code:    codeField,
	}

	opts := []types.NewAPIErrorOptions{types.ErrOptionWithUpstreamStatusCode(statusCode)}
	if !alreadyCommitted && matched {
		opts = append(opts, types.ErrOptionWithForceRetry())
	} else {
		opts = append(opts, types.ErrOptionWithSkipRetry())
		if statusCode != http.StatusBadRequest {
			opts = append(opts, types.ErrOptionWithAllowAutoBan())
		}
	}
	return types.WithOpenAIError(oaiErr, statusCode, opts...)
}

func buildResponsesPreOutputRawNonEventError(rawText string, keywords []string, alreadyCommitted bool) *types.NewAPIError {
	trimmed := strings.TrimSpace(rawText)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "{") && gjson.Valid(trimmed) {
		var streamResp dto.ResponsesStreamResponse
		if err := common.UnmarshalJsonStr(trimmed, &streamResp); err == nil {
			if (streamResp.Response != nil && isResponsesPreOutputErrorEvent(&streamResp)) ||
				streamResp.Type == "response.failed" ||
				streamResp.Type == "response.error" ||
				streamResp.Type == "response.incomplete" {
				return buildResponsesPreOutputStreamError(trimmed, &streamResp, keywords, alreadyCommitted)
			}
		}

		var extractedMsg, extractedType, extractedCode, extractedParam string
		for _, path := range []string{
			"error.message",
			"error.msg",
			"error.detail",
			"error",
			"message",
			"msg",
			"err",
			"error_msg",
			"err_msg",
			"detail",
			"error_description",
			"reason",
			"header.message",
			"response.error.message",
			"errors.0.message",
			"errors.0.detail",
		} {
			if res := gjson.Get(trimmed, path); res.Type == gjson.String {
				if s := strings.TrimSpace(res.String()); s != "" {
					extractedMsg = s
					break
				}
			}
		}
		for _, path := range []string{
			"error.code",
			"response.error.code",
			"code",
			"err_code",
			"error_code",
			"errors.0.code",
		} {
			if res := gjson.Get(trimmed, path); res.Exists() && (res.Type == gjson.String || res.Type == gjson.Number) {
				if s := strings.TrimSpace(res.String()); s != "" {
					extractedCode = s
					break
				}
			}
		}
		for _, path := range []string{
			"error.type",
			"response.error.type",
			"type",
			"status_text",
			"errors.0.type",
		} {
			if res := gjson.Get(trimmed, path); res.Type == gjson.String {
				s := strings.TrimSpace(res.String())
				if s == "" || (path == "type" && strings.EqualFold(s, "error")) {
					continue
				}
				extractedType = s
				break
			}
		}
		for _, path := range []string{"error.param", "response.error.param", "param"} {
			if res := gjson.Get(trimmed, path); res.Type == gjson.String {
				if s := strings.TrimSpace(res.String()); s != "" {
					extractedParam = s
					break
				}
			}
		}
		if extractedMsg != "" || extractedType != "" || extractedCode != "" {
			var codeVal any
			if extractedCode != "" {
				codeVal = extractedCode
			}
			return buildResponsesPreOutputStreamError(trimmed, &dto.ResponsesStreamResponse{
				Type: "error",
				Error: types.OpenAIError{
					Message: extractedMsg,
					Type:    extractedType,
					Param:   extractedParam,
					Code:    codeVal,
				},
			}, keywords, alreadyCommitted)
		}
	}
	snippet := strings.TrimSpace(strings.ToValidUTF8(trimmed, ""))
	if len(snippet) > maxResponsesRawFallbackErrorBytes {
		snippet = snippet[:maxResponsesRawFallbackErrorBytes]
		for len(snippet) > 0 && !utf8.ValidString(snippet) {
			snippet = snippet[:len(snippet)-1]
		}
		snippet = strings.TrimSpace(snippet)
	}
	if snippet == "" {
		return nil
	}
	return buildResponsesPreOutputStreamError("", &dto.ResponsesStreamResponse{
		Type:    "error",
		Message: snippet,
	}, keywords, alreadyCommitted)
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
		containsAnySubstring(lowerMsg, "rate limit", "rate_limit", "too many requests", "quota exceeded", "concurrency limit") {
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
		containsAnySubstring(lowerReason, "content_filter", "max_output_tokens")) {
		return http.StatusBadRequest
	}

	// 4. Upstream timeout -> 504 (checked before standalone "429" token scan so
	// gateway timeout HTML pages containing incidental 429 numbers stay 504).
	if numericStatus == http.StatusGatewayTimeout ||
		numericStatus == 524 ||
		containsAnySubstring(lowerCode, "timeout", "timed_out") ||
		containsAnySubstring(lowerType, "timeout") ||
		containsAnySubstring(lowerMsg, "gateway time-out", "gateway timeout") {
		return http.StatusGatewayTimeout
	}

	// 5. Explicit overloaded / service unavailable -> 503, and explicit 502 Bad
	// Gateway -> 502 (checked before standalone "429" so HTML 502/503 pages are
	// not misclassified; generic server_error stays after step 6 because proxies
	// often wrap "status 429" inside type="server_error").
	if numericStatus == http.StatusServiceUnavailable ||
		numericStatus == 529 ||
		containsAnySubstring(lowerCode, "overloaded", "service_unavailable", "model_overloaded", "slow_down") ||
		containsAnySubstring(lowerType, "overloaded", "service_unavailable", "model_overloaded") ||
		containsAnySubstring(lowerMsg, "overloaded", "temporarily unavailable", "service unavailable", "server is busy") {
		return http.StatusServiceUnavailable
	}
	if numericStatus == http.StatusBadGateway ||
		containsAnySubstring(lowerMsg, "502 bad gateway", "bad gateway") {
		return http.StatusBadGateway
	}

	// 6. Standalone "429" token in upstream error text (checked after client 400
	// and explicit 502/503/504 phrases, and before generic server_error).
	if containsStandaloneNumberToken(lowerMsg, "429") {
		return http.StatusTooManyRequests
	}

	// 7. Generic upstream server_error -> 503.
	if containsAnySubstring(lowerCode, "server_error") ||
		containsAnySubstring(lowerType, "server_error") {
		return http.StatusServiceUnavailable
	}

	// 8. Fallback -> 502 Bad Gateway (never default 500).
	return http.StatusBadGateway
}

func containsStandaloneNumberToken(s string, token string) bool {
	if s == "" || token == "" {
		return false
	}
	for offset := 0; offset < len(s); {
		idx := strings.Index(s[offset:], token)
		if idx < 0 {
			return false
		}
		start := offset + idx
		end := start + len(token)
		prevIsAlphaNum := start > 0 && ((s[start-1] >= '0' && s[start-1] <= '9') || (s[start-1] >= 'a' && s[start-1] <= 'z') || (s[start-1] >= 'A' && s[start-1] <= 'Z'))
		nextIsAlphaNum := end < len(s) && ((s[end] >= '0' && s[end] <= '9') || (s[end] >= 'a' && s[end] <= 'z') || (s[end] >= 'A' && s[end] <= 'Z'))
		if !prevIsAlphaNum && !nextIsAlphaNum {
			return true
		}
		offset = start + 1
	}
	return false
}

func extractResponsesStreamHTTPStatus(
	rawData string,
	ev *dto.ResponsesStreamResponse,
	responseErr *types.OpenAIError,
	eventErr *types.OpenAIError,
) int {
	if rawData != "" {
		for _, res := range gjson.GetMany(rawData, "status", "status_code", "http_status", "error.status", "response.error.status") {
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

func buildResponsesPreOutputEOFError(endReason relaycommon.StreamEndReason, endErr error, alreadyCommitted bool) *types.NewAPIError {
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
	errCode := types.ErrorCodeEmptyResponse
	if endReason == relaycommon.StreamEndReasonScannerErr && endErr != nil {
		msg = endErr.Error()
		errCode = types.ErrorCodeBadResponse
	}
	opts := []types.NewAPIErrorOptions{
		types.ErrOptionWithUpstreamStatusCode(http.StatusBadGateway),
	}
	if alreadyCommitted {
		opts = append(opts, types.ErrOptionWithSkipRetry())
	} else {
		opts = append(opts, types.ErrOptionWithForceRetry())
	}
	return types.NewOpenAIError(
		errors.New(msg),
		errCode,
		http.StatusBadGateway,
		opts...,
	)
}
