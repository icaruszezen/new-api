package controller

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	responsesPreOutputStreamReq = `{"model":"channel-retry-model","input":"hi","stream":true}`
	responsesStreamOKSSE        = "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_ok\",\"status\":\"in_progress\"}}\n\n" +
		"data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello from healthy channel\"}\n\n" +
		"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_ok\",\"status\":\"completed\",\"usage\":{\"input_tokens\":12,\"output_tokens\":6,\"total_tokens\":18}}}\n\n"
	responsesStreamFake200RateLimitSSE = "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_bad\",\"status\":\"in_progress\"}}\n\n" +
		"data: {\"type\":\"response.failed\",\"response\":{\"status\":\"failed\",\"error\":{\"type\":\"server_error\",\"code\":\"rate_limit_exceeded\",\"message\":\"Upstream rate limit exceeded, please retry later\"},\"usage\":{\"input_tokens\":12,\"output_tokens\":1,\"total_tokens\":13}}}\n\n"
	responsesStreamFake200Custom502SSE = "data: {\"type\":\"response.failed\",\"response\":{\"status\":\"failed\",\"error\":{\"type\":\"upstream_error\",\"code\":\"gateway_hiccup\",\"message\":\"transient upstream hiccup, retry me\"}}}\n\n"
	responsesStreamEmptyEOFSSE         = "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_eof\",\"status\":\"in_progress\"}}\n\n"
	responsesStreamInvalidReqSSE       = "data: {\"type\":\"response.failed\",\"response\":{\"status\":\"failed\",\"error\":{\"type\":\"invalid_request_error\",\"code\":\"context_length_exceeded\",\"message\":\"prompt too long\"}}}\n\n"
)

type scriptedResponsesSSEUpstream struct {
	mu       sync.Mutex
	payloads []string
	bodies   [][]byte
	server   *httptest.Server
}

func newScriptedResponsesSSEUpstream(t *testing.T, payloads ...string) *scriptedResponsesSSEUpstream {
	t.Helper()
	u := &scriptedResponsesSSEUpstream{payloads: payloads}
	u.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		u.mu.Lock()
		idx := len(u.bodies)
		u.bodies = append(u.bodies, body)
		payload := responsesStreamOKSSE
		if idx < len(u.payloads) {
			payload = u.payloads[idx]
		}
		u.mu.Unlock()

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, payload)
	}))
	t.Cleanup(u.server.Close)
	return u
}

func (u *scriptedResponsesSSEUpstream) attemptCount() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(u.bodies)
}

func (u *scriptedResponsesSSEUpstream) requestBodies() [][]byte {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([][]byte(nil), u.bodies...)
}

func TestRelayResponsesPreOutputRetrySameChannelThenCrossChannelSucceeds(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 1, true)
	require.NoError(t, db.AutoMigrate(&model.FirstTokenErrorLog{}, &model.FirstTokenErrorBody{}))
	prevAutoRetry := operation_setting.AutomaticRetryStatusCodesToString()
	// Production-like config excluding 500 to verify matched stream errors still retry.
	require.NoError(t, operation_setting.AutomaticRetryStatusCodesFromString("100-199,300-399,401-407,409-421,423-499,501-503,505-523,525-599"))
	t.Cleanup(func() {
		require.NoError(t, operation_setting.AutomaticRetryStatusCodesFromString(prevAutoRetry))
	})

	// Channel 1 fails twice with a custom 502-mapped error matching its keyword.
	// Note retry_status_codes is unset (defaults to 429,503): keyword match still
	// authorizes both same-channel retry (1x) and cross-channel retry (1x).
	first := newScriptedResponsesSSEUpstream(t, responsesStreamFake200Custom502SSE, responsesStreamFake200Custom502SSE)
	second := newScriptedResponsesSSEUpstream(t, responsesStreamOKSSE)

	ch1Setting := `{"retry_times":1,"retry_interval_ms":0,"responses_stream_pre_output_retry_enabled":true,"responses_stream_pre_output_retry_keywords":["transient upstream hiccup, retry me"]}`
	ch1 := createChannelRetryTestChannel(t, db, 101, constant.ChannelTypeOpenAI, first.server.URL, ch1Setting, "")
	ch2 := createChannelRetryTestChannel(t, db, 102, constant.ChannelTypeOpenAI, second.server.URL, "", "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
	c.Set(common.RequestIdKey, "req-pre-output-both")

	Relay(c, types.RelayFormatOpenAIResponses)

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	assert.Equal(t, "text/event-stream", recorder.Header().Get("Content-Type"))
	assert.Contains(t, recorder.Body.String(), "hello from healthy channel")
	assert.NotContains(t, recorder.Body.String(), "transient upstream hiccup")
	assert.Equal(t, 2, first.attemptCount(), "channel 1 must retry once on the same channel")
	assert.Equal(t, 1, second.attemptCount(), "global retry must switch to channel 2")
	assert.Equal(t, []string{"101", "101", "102"}, c.GetStringSlice("use_channel"))

	bodies := first.requestBodies()
	require.Len(t, bodies, 2)
	assert.Equal(t, string(bodies[0]), string(bodies[1]), "same-channel retry must replay identical body")

	consumeLogs := channelRetryConsumeLogs(t, db)
	require.Len(t, consumeLogs, 1)
	assert.Equal(t, 102, consumeLogs[0].ChannelId)
	assert.Equal(t, []string{"101", "101", "102"}, channelRetryAdminUseChannel(t, consumeLogs[0]))

	retryLogs, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-pre-output-both", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), retryTotal)
	require.Len(t, retryLogs, 1)
	assert.Equal(t, 101, retryLogs[0].ChannelId)

	_, errTotal, err := model.GetAllLogs(model.LogTypeError, 0, 0, "", "", "", 0, 20, 0, "", "req-pre-output-both", "")
	require.NoError(t, err)
	assert.Zero(t, errTotal, "successful retry must not write misleading type=5 error logs")

	var ftCount int64
	require.NoError(t, db.Model(&model.FirstTokenErrorLog{}).Count(&ftCount).Error)
	assert.Zero(t, ftCount)
}

func TestRelayResponsesPreOutputRetrySameChannelOnlyEmptyEOF(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 0, true)

	first := newScriptedResponsesSSEUpstream(t, responsesStreamEmptyEOFSSE, responsesStreamOKSSE)
	ch1Setting := `{"retry_times":2,"retry_interval_ms":0,"responses_stream_pre_output_retry_enabled":true}`
	ch1 := createChannelRetryTestChannel(t, db, 103, constant.ChannelTypeOpenAI, first.server.URL, ch1Setting, "")

	c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
	Relay(c, types.RelayFormatOpenAIResponses)

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	assert.Contains(t, recorder.Body.String(), "hello from healthy channel")
	assert.NotContains(t, recorder.Body.String(), "resp_eof")
	assert.Equal(t, 2, first.attemptCount())
	assert.Equal(t, []string{"103", "103"}, c.GetStringSlice("use_channel"))
	consumeLogs := channelRetryConsumeLogs(t, db)
	require.Len(t, consumeLogs, 1)
	assert.Equal(t, 103, consumeLogs[0].ChannelId)
}

func TestRelayResponsesPreOutputRetryCrossChannelOnlyWithProdRetryCodes(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 1, true)
	prevAutoRetry := operation_setting.AutomaticRetryStatusCodesToString()
	require.NoError(t, operation_setting.AutomaticRetryStatusCodesFromString("100-199,300-399,401-407,409-421,423-499,501-503,505-523,525-599"))
	t.Cleanup(func() {
		require.NoError(t, operation_setting.AutomaticRetryStatusCodesFromString(prevAutoRetry))
	})

	first := newScriptedResponsesSSEUpstream(t, responsesStreamFake200RateLimitSSE)
	second := newScriptedResponsesSSEUpstream(t, responsesStreamOKSSE)

	ch1Setting := `{"responses_stream_pre_output_retry_enabled":true,"responses_stream_pre_output_retry_keywords":["Upstream rate limit exceeded, please retry later"]}`
	ch1 := createChannelRetryTestChannel(t, db, 104, constant.ChannelTypeOpenAI, first.server.URL, ch1Setting, "")
	ch2 := createChannelRetryTestChannel(t, db, 105, constant.ChannelTypeOpenAI, second.server.URL, "", "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
	Relay(c, types.RelayFormatOpenAIResponses)

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	assert.Contains(t, recorder.Body.String(), "hello from healthy channel")
	assert.NotContains(t, recorder.Body.String(), "resp_bad")
	assert.Equal(t, 1, first.attemptCount())
	assert.Equal(t, 1, second.attemptCount())
	assert.Equal(t, []string{"104", "105"}, c.GetStringSlice("use_channel"))
}

func TestRelayResponsesPreOutputRetryAllRetriesExhaustedReturnsCleanJSON(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 1, true)
	restoreRetry := operation_setting.SetRetrySettingForTest(
		operation_setting.DefaultRetryFailureStatusCode,
		operation_setting.DefaultRetryFailureErrorMessage,
		[]string{"default"},
	)
	t.Cleanup(restoreRetry)

	first := newScriptedResponsesSSEUpstream(t, responsesStreamFake200RateLimitSSE)
	second := newScriptedResponsesSSEUpstream(t, responsesStreamFake200RateLimitSSE)
	setting := `{"responses_stream_pre_output_retry_enabled":true,"responses_stream_pre_output_retry_keywords":["rate_limit_exceeded"]}`

	ch1 := createChannelRetryTestChannel(t, db, 106, constant.ChannelTypeOpenAI, first.server.URL, setting, "")
	ch2 := createChannelRetryTestChannel(t, db, 107, constant.ChannelTypeOpenAI, second.server.URL, setting, "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
	c.Set(common.RequestIdKey, "req-pre-output-exhausted")

	Relay(c, types.RelayFormatOpenAIResponses)

	require.Equal(t, http.StatusTooManyRequests, recorder.Code, recorder.Body.String())
	assert.Equal(t, "application/json; charset=utf-8", recorder.Header().Get("Content-Type"))
	assert.Empty(t, recorder.Header().Get("Transfer-Encoding"))
	assert.Empty(t, recorder.Header().Get("X-Accel-Buffering"))
	assert.Contains(t, recorder.Body.String(), `"error"`)
	assert.Contains(t, recorder.Body.String(), "Upstream rate limit exceeded, please retry later")
	assert.Equal(t, []string{"106", "107"}, c.GetStringSlice("use_channel"))
	assert.Empty(t, channelRetryConsumeLogs(t, db))

	_, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-pre-output-exhausted", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), retryTotal)

	_, errTotal, err := model.GetAllLogs(model.LogTypeError, 0, 0, "", "", "", 0, 20, 0, "", "req-pre-output-exhausted", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), errTotal)

	require.Eventually(t, func() bool {
		userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
		return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
	}, 5*time.Second, 10*time.Millisecond)
}

func TestRelayResponsesPreOutputRetryUnmatchedClientErrorSkipsRetry(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 1, true)

	first := newScriptedResponsesSSEUpstream(t, responsesStreamInvalidReqSSE)
	second := newScriptedResponsesSSEUpstream(t, responsesStreamOKSSE)
	setting := `{"retry_times":2,"retry_interval_ms":0,"responses_stream_pre_output_retry_enabled":true,"responses_stream_pre_output_retry_keywords":["rate limit"]}`

	ch1 := createChannelRetryTestChannel(t, db, 108, constant.ChannelTypeOpenAI, first.server.URL, setting, "")
	ch2 := createChannelRetryTestChannel(t, db, 109, constant.ChannelTypeOpenAI, second.server.URL, "", "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
	Relay(c, types.RelayFormatOpenAIResponses)

	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
	assert.Equal(t, "application/json; charset=utf-8", recorder.Header().Get("Content-Type"))
	assert.Contains(t, recorder.Body.String(), "prompt too long")
	assert.Equal(t, 1, first.attemptCount(), "unmatched invalid_request_error must not retry same channel")
	assert.Equal(t, 0, second.attemptCount(), "unmatched invalid_request_error must not switch channel")
	assert.Empty(t, channelRetryConsumeLogs(t, db))

	require.Eventually(t, func() bool {
		userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
		return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
	}, 5*time.Second, 10*time.Millisecond)
}

func TestRelayResponsesPreOutputRetryDisabledChannelDoesNotRetry(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 1, true)
	prevFirstTokenLog := common.FirstTokenErrorLogEnabled
	common.FirstTokenErrorLogEnabled = false
	t.Cleanup(func() { common.FirstTokenErrorLogEnabled = prevFirstTokenLog })

	first := newScriptedResponsesSSEUpstream(t, responsesStreamFake200RateLimitSSE)
	second := newScriptedResponsesSSEUpstream(t, responsesStreamOKSSE)

	// Switch is off on channel 1 (default): must NOT retry onto channel 2.
	ch1 := createChannelRetryTestChannel(t, db, 110, constant.ChannelTypeOpenAI, first.server.URL, `{"retry_times":2,"retry_interval_ms":0}`, "")
	ch2 := createChannelRetryTestChannel(t, db, 111, constant.ChannelTypeOpenAI, second.server.URL, "", "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
	Relay(c, types.RelayFormatOpenAIResponses)

	assert.Equal(t, 1, first.attemptCount())
	assert.Equal(t, 0, second.attemptCount())
	assert.Contains(t, recorder.Body.String(), `"type":"response.failed"`)
	assert.Empty(t, channelRetryConsumeLogs(t, db))
	require.Eventually(t, func() bool {
		userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
		return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
	}, 5*time.Second, 10*time.Millisecond)
}

func TestRelayResponsesPreOutputRetryCleansStaleSSEHeadersOnCrossChannelJSONError(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 1, true)
	restoreRetry := operation_setting.SetRetrySettingForTest(
		operation_setting.DefaultRetryFailureStatusCode,
		operation_setting.DefaultRetryFailureErrorMessage,
		[]string{"default"},
	)
	t.Cleanup(restoreRetry)

	// Channel 1 does not enable pre-output buffering so doRequest sets SSE headers,
	// then returns HTTP 429 before writing any bytes.
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"error":{"type":"rate_limit_error","message":"busy"}}`)
	}))
	t.Cleanup(first.Close)

	// Channel 2 enables pre-output buffering and returns an unmatched 400 JSON error.
	second := newScriptedResponsesSSEUpstream(t, responsesStreamInvalidReqSSE)

	ch1 := createChannelRetryTestChannel(t, db, 112, constant.ChannelTypeOpenAI, first.URL, "", "")
	ch2Setting := `{"responses_stream_pre_output_retry_enabled":true,"responses_stream_pre_output_retry_keywords":["rate limit"]}`
	ch2 := createChannelRetryTestChannel(t, db, 113, constant.ChannelTypeOpenAI, second.server.URL, ch2Setting, "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
	Relay(c, types.RelayFormatOpenAIResponses)

	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
	assert.Equal(t, "application/json; charset=utf-8", recorder.Header().Get("Content-Type"))
	assert.Empty(t, recorder.Header().Get("Transfer-Encoding"))
	assert.Empty(t, recorder.Header().Get("X-Accel-Buffering"))
	assert.Empty(t, recorder.Header().Get("Cache-Control"))
	assert.Empty(t, recorder.Header().Get("Connection"))
	assert.Contains(t, recorder.Body.String(), "prompt too long")
	assert.Equal(t, []string{"112", "113"}, c.GetStringSlice("use_channel"))
	require.Eventually(t, func() bool {
		userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
		return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
	}, 5*time.Second, 10*time.Millisecond)
}

func TestRelayResponsesPreOutputRetryUnmatched401TriggersAutoBanWithoutRetrying(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 1, true)
	prevAutoDisable := common.AutomaticDisableChannelEnabled
	common.AutomaticDisableChannelEnabled = true
	t.Cleanup(func() { common.AutomaticDisableChannelEnabled = prevAutoDisable })

	first := newScriptedResponsesSSEUpstream(t, `data: {"type":"error","error":{"type":"authentication_error","code":"invalid_api_key","message":"incorrect api key"}}`+"\n\n")
	second := newScriptedResponsesSSEUpstream(t, responsesStreamOKSSE)

	setting := `{"retry_times":2,"retry_interval_ms":0,"responses_stream_pre_output_retry_enabled":true,"responses_stream_pre_output_retry_keywords":["rate limit"]}`
	ch1 := createChannelRetryTestChannel(t, db, 114, constant.ChannelTypeOpenAI, first.server.URL, setting, "")
	ch2 := createChannelRetryTestChannel(t, db, 115, constant.ChannelTypeOpenAI, second.server.URL, "", "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
	Relay(c, types.RelayFormatOpenAIResponses)

	require.Equal(t, http.StatusUnauthorized, recorder.Code, recorder.Body.String())
	assert.Equal(t, 1, first.attemptCount(), "unmatched 401 must not retry same channel")
	assert.Equal(t, 0, second.attemptCount(), "unmatched 401 must not switch channel")
	require.Eventually(t, func() bool {
		var updated model.Channel
		if err := db.First(&updated, ch1.Id).Error; err != nil {
			return false
		}
		return updated.Status == common.ChannelStatusAutoDisabled
	}, 5*time.Second, 20*time.Millisecond, "unmatched 401 must still trigger auto-ban when enabled")
	require.Eventually(t, func() bool {
		userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
		return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
	}, 5*time.Second, 10*time.Millisecond)
}

func TestRelayResponsesPreOutputEmptyFailureLogsWithErrorLogDisabled(t *testing.T) {
	t.Run("retry success records admin-only type 8 empty_failure and zero type 5 logs even with ErrorLogEnabled=false", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 1, false)
		first := newScriptedResponsesSSEUpstream(t, responsesStreamFake200RateLimitSSE)
		second := newScriptedResponsesSSEUpstream(t, responsesStreamOKSSE)

		ch1Setting := `{"responses_stream_pre_output_retry_enabled":true,"responses_stream_pre_output_retry_keywords":["rate limit"]}`
		ch1 := createChannelRetryTestChannel(t, db, 116, constant.ChannelTypeOpenAI, first.server.URL, ch1Setting, "")
		ch2 := createChannelRetryTestChannel(t, db, 117, constant.ChannelTypeOpenAI, second.server.URL, "", "")
		createCrossChannelAbility(t, db, ch1)
		createCrossChannelAbility(t, db, ch2)

		c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
		c.Set(common.RequestIdKey, "req-empty-failure-retry-ok")
		Relay(c, types.RelayFormatOpenAIResponses)

		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

		retryLogs, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-empty-failure-retry-ok", "")
		require.NoError(t, err)
		require.Equal(t, int64(1), retryTotal)
		var other map[string]any
		require.NoError(t, common.UnmarshalJsonStr(retryLogs[0].Other, &other))
		assert.Equal(t, true, other["empty_failure"])

		_, errTotal, err := model.GetAllLogs(model.LogTypeError, 0, 0, "", "", "", 0, 20, 0, "", "req-empty-failure-retry-ok", "")
		require.NoError(t, err)
		assert.Zero(t, errTotal, "successful retry must not write type=5 error log")

		userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-empty-failure-retry-ok", "")
		require.NoError(t, err)
		require.Equal(t, int64(1), userTotal)
		assert.Equal(t, model.LogTypeConsume, userLogs[0].Type, "regular user must not see type=8 retry error log")
	})

	t.Run("exhausted retries write type 8 for intermediate attempts and type 5 for final masked failure even with ErrorLogEnabled=false", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 2, false)
		first := newScriptedResponsesSSEUpstream(t, responsesStreamEmptyEOFSSE)
		second := newScriptedResponsesSSEUpstream(t, responsesStreamEmptyEOFSSE)

		chSetting := `{"responses_stream_pre_output_retry_enabled":true}`
		ch1 := createChannelRetryTestChannel(t, db, 118, constant.ChannelTypeOpenAI, first.server.URL, chSetting, "")
		ch2 := createChannelRetryTestChannel(t, db, 119, constant.ChannelTypeOpenAI, second.server.URL, chSetting, "")
		createCrossChannelAbility(t, db, ch1)
		createCrossChannelAbility(t, db, ch2)

		c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
		c.Set(common.RequestIdKey, "req-empty-failure-exhausted")
		Relay(c, types.RelayFormatOpenAIResponses)

		require.Equal(t, operation_setting.DefaultRetryFailureStatusCode, recorder.Code, recorder.Body.String())

		retryLogs, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-empty-failure-exhausted", "")
		require.NoError(t, err)
		require.Equal(t, int64(2), retryTotal)
		for _, logItem := range retryLogs {
			var other map[string]any
			require.NoError(t, common.UnmarshalJsonStr(logItem.Other, &other))
			assert.Equal(t, true, other["empty_failure"])
		}

		userErrLogs, errTotal, err := model.GetUserLogs(1, model.LogTypeError, 0, 0, "", "", 0, 20, "", "req-empty-failure-exhausted", "")
		require.NoError(t, err)
		require.Equal(t, int64(1), errTotal)
		var finalOther map[string]any
		require.NoError(t, common.UnmarshalJsonStr(userErrLogs[0].Other, &finalOther))
		assert.Equal(t, true, finalOther["empty_failure"])

		require.Eventually(t, func() bool {
			userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
			return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
		}, 5*time.Second, 10*time.Millisecond)
	})
}

func TestRelayResponsesPreOutputPostPingFallbackThroughController(t *testing.T) {
	setupPing := func(t *testing.T) {
		t.Helper()
		general := operation_setting.GetGeneralSetting()
		prevPingEnabled := general.PingIntervalEnabled
		prevPingSeconds := general.PingIntervalSeconds
		general.PingIntervalEnabled = true
		general.PingIntervalSeconds = 1
		t.Cleanup(func() {
			general.PingIntervalEnabled = prevPingEnabled
			general.PingIntervalSeconds = prevPingSeconds
		})
	}

	t.Run("abrupt EOF after ping emits one SSE error, refunds quota, and writes type 5 empty_failure without retrying", func(t *testing.T) {
		setupPing(t)
		db := setupCrossChannelRetryLogEnv(t, 1, false)
		first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			time.Sleep(1500 * time.Millisecond)
		}))
		t.Cleanup(first.Close)
		second := newScriptedResponsesSSEUpstream(t, responsesStreamOKSSE)

		ch1 := createChannelRetryTestChannel(t, db, 120, constant.ChannelTypeOpenAI, first.URL, `{"responses_stream_pre_output_retry_enabled":true}`, "")
		ch2 := createChannelRetryTestChannel(t, db, 121, constant.ChannelTypeOpenAI, second.server.URL, "", "")
		createCrossChannelAbility(t, db, ch1)
		createCrossChannelAbility(t, db, ch2)

		c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
		c.Set(common.RequestIdKey, "req-post-ping-eof")
		Relay(c, types.RelayFormatOpenAIResponses)

		body := recorder.Body.String()
		assert.Equal(t, 0, second.attemptCount(), "must not retry after ping committed SSE stream")
		assert.Contains(t, body, ": PING")
		assert.Equal(t, 1, strings.Count(body, "event: error\n"), "must emit exactly one SSE error frame")

		errLogs, errTotal, err := model.GetUserLogs(1, model.LogTypeError, 0, 0, "", "", 0, 20, "", "req-post-ping-eof", "")
		require.NoError(t, err)
		require.Equal(t, int64(1), errTotal)
		var other map[string]any
		require.NoError(t, common.UnmarshalJsonStr(errLogs[0].Other, &other))
		assert.Equal(t, true, other["empty_failure"])

		require.Eventually(t, func() bool {
			userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
			return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
		}, 5*time.Second, 10*time.Millisecond)
	})

	t.Run("forwarded response.failed after ping suppresses duplicate SSE error, refunds quota, and writes type 5 empty_failure", func(t *testing.T) {
		setupPing(t)
		db := setupCrossChannelRetryLogEnv(t, 1, false)
		prevFirstToken := common.FirstTokenErrorCorrectionEnabled
		common.FirstTokenErrorCorrectionEnabled = true
		t.Cleanup(func() { common.FirstTokenErrorCorrectionEnabled = prevFirstToken })

		first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_pf\",\"status\":\"in_progress\"}}\n\n")
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			time.Sleep(1500 * time.Millisecond)
			_, _ = io.WriteString(w, "data: {\"type\":\"response.failed\",\"response\":{\"id\":\"resp_pf\",\"status\":\"failed\",\"error\":{\"code\":\"server_error\",\"message\":\"upstream crashed\"},\"usage\":{\"input_tokens\":12,\"output_tokens\":1,\"total_tokens\":13}}}\n\n")
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		}))
		t.Cleanup(first.Close)
		second := newScriptedResponsesSSEUpstream(t, responsesStreamOKSSE)

		ch1 := createChannelRetryTestChannel(t, db, 122, constant.ChannelTypeOpenAI, first.URL, `{"responses_stream_pre_output_retry_enabled":true,"responses_stream_pre_output_retry_keywords":["crashed"]}`, "")
		ch2 := createChannelRetryTestChannel(t, db, 123, constant.ChannelTypeOpenAI, second.server.URL, "", "")
		createCrossChannelAbility(t, db, ch1)
		createCrossChannelAbility(t, db, ch2)

		c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
		c.Set(common.RequestIdKey, "req-post-ping-failed")
		Relay(c, types.RelayFormatOpenAIResponses)

		body := recorder.Body.String()
		assert.Equal(t, 0, second.attemptCount(), "must not retry after ping committed SSE stream")
		assert.Contains(t, body, `"type":"response.failed"`)
		assert.Equal(t, 0, strings.Count(body, "event: error\n"), "must not append duplicate SSE error frame after response.failed")
		assert.Empty(t, channelRetryConsumeLogs(t, db))

		errLogs, errTotal, err := model.GetUserLogs(1, model.LogTypeError, 0, 0, "", "", 0, 20, "", "req-post-ping-failed", "")
		require.NoError(t, err)
		require.Equal(t, int64(1), errTotal)
		assert.Equal(t, ch1.Id, errLogs[0].ChannelId)
		assert.Contains(t, errLogs[0].Content, "upstream crashed")
		var other map[string]any
		require.NoError(t, common.UnmarshalJsonStr(errLogs[0].Other, &other))
		assert.Equal(t, true, other["empty_failure"])

		waitForChannelRetryRefund(t, db)
	})

	t.Run("cross-channel retry then post-ping response.failed records channel 1 as type 8 and channel 2 directly as final type 5 without masking", func(t *testing.T) {
		setupPing(t)
		db := setupCrossChannelRetryLogEnv(t, 2, false)
		prevFirstToken := common.FirstTokenErrorCorrectionEnabled
		common.FirstTokenErrorCorrectionEnabled = true
		t.Cleanup(func() { common.FirstTokenErrorCorrectionEnabled = prevFirstToken })

		first := newScriptedResponsesSSEUpstream(t, responsesStreamFake200RateLimitSSE)
		second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_pf2\",\"status\":\"in_progress\"}}\n\n")
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			time.Sleep(1500 * time.Millisecond)
			_, _ = io.WriteString(w, "data: {\"type\":\"response.failed\",\"response\":{\"id\":\"resp_pf2\",\"status\":\"failed\",\"error\":{\"code\":\"server_error\",\"message\":\"upstream crashed\"},\"usage\":{\"input_tokens\":50,\"output_tokens\":8,\"total_tokens\":58}}}\n\n")
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		}))
		t.Cleanup(second.Close)

		ch1 := createChannelRetryTestChannel(t, db, 124, constant.ChannelTypeOpenAI, first.server.URL, `{"responses_stream_pre_output_retry_enabled":true,"responses_stream_pre_output_retry_keywords":["rate limit"]}`, "")
		ch2 := createChannelRetryTestChannel(t, db, 125, constant.ChannelTypeOpenAI, second.URL, `{"responses_stream_pre_output_retry_enabled":true,"responses_stream_pre_output_retry_keywords":["crashed"]}`, "")
		createCrossChannelAbility(t, db, ch1)
		createCrossChannelAbility(t, db, ch2)

		c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
		c.Set(common.RequestIdKey, "req-cross-then-post-ping-failed")
		Relay(c, types.RelayFormatOpenAIResponses)

		body := recorder.Body.String()
		assert.Equal(t, 1, first.attemptCount())
		assert.Equal(t, []string{"124", "125"}, c.GetStringSlice("use_channel"))
		assert.Contains(t, body, `"type":"response.failed"`)
		assert.Equal(t, 0, strings.Count(body, "event: error\n"), "must not append duplicate SSE error frame after response.failed")
		assert.Empty(t, channelRetryConsumeLogs(t, db))

		retryLogs, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-cross-then-post-ping-failed", "")
		require.NoError(t, err)
		require.Equal(t, int64(1), retryTotal, "only channel 1 retry attempt must be recorded as type=8")
		assert.Equal(t, ch1.Id, retryLogs[0].ChannelId)
		var retryOther map[string]any
		require.NoError(t, common.UnmarshalJsonStr(retryLogs[0].Other, &retryOther))
		assert.Equal(t, true, retryOther["empty_failure"])

		userErrLogs, errTotal, err := model.GetUserLogs(1, model.LogTypeError, 0, 0, "", "", 0, 20, "", "req-cross-then-post-ping-failed", "")
		require.NoError(t, err)
		require.Equal(t, int64(1), errTotal)
		assert.Equal(t, ch2.Id, userErrLogs[0].ChannelId, "committed channel 2 failure must keep its real channel attribution")
		assert.Contains(t, userErrLogs[0].Content, "upstream crashed")
		assert.NotContains(t, userErrLogs[0].Content, operation_setting.DefaultRetryFailureErrorMessage)
		var finalOther map[string]any
		require.NoError(t, common.UnmarshalJsonStr(userErrLogs[0].Other, &finalOther))
		assert.Equal(t, true, finalOther["empty_failure"])

		waitForChannelRetryRefund(t, db)
	})
}

func TestRelayResponsesPreOutputIgnoreBlankCrossChannelFailover(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 1, false)
	require.NoError(t, db.AutoMigrate(&model.FirstTokenErrorLog{}, &model.FirstTokenErrorBody{}))
	prevFirstToken := common.FirstTokenErrorCorrectionEnabled
	common.FirstTokenErrorCorrectionEnabled = true
	t.Cleanup(func() { common.FirstTokenErrorCorrectionEnabled = prevFirstToken })

	kedayaFailedSSE := "" +
		"data: {\"type\":\"response.created\",\"sequence_number\":0,\"response\":{\"id\":\"resp_ft_fail\",\"status\":\"in_progress\",\"output\":[]}}\n\n" +
		"data: {\"type\":\"response.in_progress\",\"sequence_number\":1,\"response\":{\"id\":\"resp_ft_fail\",\"status\":\"in_progress\",\"output\":[]}}\n\n" +
		"data: {\"type\":\"response.output_item.added\",\"sequence_number\":2,\"output_index\":0,\"item\":{\"id\":\"item_ph\",\"type\":\"message\",\"status\":\"in_progress\",\"role\":\"assistant\",\"content\":[]},\"sub2api_placeholder\":true}\n\n" +
		"data: {\"type\":\"response.content_part.added\",\"sequence_number\":3,\"output_index\":0,\"content_index\":0,\"item_id\":\"item_ph\",\"part\":{\"type\":\"output_text\",\"text\":\"\"},\"sub2api_placeholder\":true}\n\n" +
		"data: {\"type\":\"response.output_text.delta\",\"sequence_number\":4,\"output_index\":0,\"content_index\":0,\"item_id\":\"item_ph\",\"delta\":\" \",\"sub2api_placeholder\":true}\n\n" +
		"data: {\"type\":\"response.output_text.done\",\"sequence_number\":5,\"output_index\":0,\"content_index\":0,\"item_id\":\"item_ph\",\"text\":\" \",\"sub2api_placeholder\":true}\n\n" +
		"data: {\"type\":\"response.content_part.done\",\"sequence_number\":6,\"output_index\":0,\"content_index\":0,\"item_id\":\"item_ph\",\"part\":{\"annotations\":[],\"logprobs\":[],\"text\":\" \",\"type\":\"output_text\"},\"sub2api_placeholder\":true}\n\n" +
		"data: {\"type\":\"response.output_item.done\",\"sequence_number\":7,\"output_index\":0,\"item\":{\"content\":[{\"annotations\":[],\"logprobs\":[],\"text\":\" \",\"type\":\"output_text\"}],\"id\":\"item_ph\",\"role\":\"assistant\",\"status\":\"completed\",\"type\":\"message\"},\"sub2api_placeholder\":true}\n\n" +
		":\n\n: keepalive\n\n" +
		"data: {\"type\":\"response.failed\",\"response\":{\"status\":\"failed\",\"error\":{\"type\":\"server_error\",\"code\":\"rate_limit_exceeded\",\"message\":\"Upstream rate limit exceeded, please retry later\"}}}\n\n"

	first := newScriptedResponsesSSEUpstream(t, kedayaFailedSSE)
	second := newScriptedResponsesSSEUpstream(t, responsesStreamOKSSE)

	ch1Setting := `{"responses_stream_pre_output_retry_enabled":true,"responses_stream_pre_output_retry_ignore_blank_enabled":true,"responses_stream_pre_output_retry_keywords":["Upstream rate limit exceeded"]}`
	ch1 := createChannelRetryTestChannel(t, db, 126, constant.ChannelTypeOpenAI, first.server.URL, ch1Setting, "")
	ch2 := createChannelRetryTestChannel(t, db, 127, constant.ChannelTypeOpenAI, second.server.URL, "", "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/responses", ch1, responsesPreOutputStreamReq)
	c.Set(common.RequestIdKey, "req-ignore-blank-failover")
	Relay(c, types.RelayFormatOpenAIResponses)

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	assert.Contains(t, recorder.Body.String(), "hello from healthy channel")
	assert.NotContains(t, recorder.Body.String(), "resp_ft_fail")
	assert.NotContains(t, recorder.Body.String(), "sub2api_placeholder")
	assert.Equal(t, 1, first.attemptCount())
	assert.Equal(t, 1, second.attemptCount())
	assert.Equal(t, []string{"126", "127"}, c.GetStringSlice("use_channel"))

	retryLogs, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-ignore-blank-failover", "")
	require.NoError(t, err)
	require.Equal(t, int64(1), retryTotal)
	assert.Equal(t, ch1.Id, retryLogs[0].ChannelId)
	var other map[string]any
	require.NoError(t, common.UnmarshalJsonStr(retryLogs[0].Other, &other))
	assert.Equal(t, true, other["empty_failure"])

	_, errTotal, err := model.GetAllLogs(model.LogTypeError, 0, 0, "", "", "", 0, 20, 0, "", "req-ignore-blank-failover", "")
	require.NoError(t, err)
	assert.Zero(t, errTotal)

	var ftCount int64
	require.NoError(t, db.Model(&model.FirstTokenErrorLog{}).Count(&ftCount).Error)
	assert.Zero(t, ftCount)
}
