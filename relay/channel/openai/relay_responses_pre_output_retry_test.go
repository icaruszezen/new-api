package openai

import (
	"bytes"
	"context"
	"fmt"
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
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runPreOutputResponsesStream(
	t *testing.T,
	setting dto.ChannelSettings,
	respHeader http.Header,
	sendDone bool,
	preWrite string,
	events ...string,
) (*gin.Context, *httptest.ResponseRecorder, *relaycommon.RelayInfo, *dto.Usage, *types.NewAPIError) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() {
		constant.StreamingTimeout = oldTimeout
	})

	var body strings.Builder
	for _, event := range events {
		body.WriteString("data: ")
		body.WriteString(event)
		body.WriteString("\n\n")
	}
	if sendDone {
		body.WriteString("data: [DONE]\n\n")
	}

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader([]byte(`{"model":"gpt-5.1","input":"hello","stream":true}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(common.RequestIdKey, "pre-out-test-req")
	c.Set("username", "alice")
	c.Set("token_name", "tok")
	c.Set("channel_name", "ch1")

	if preWrite != "" {
		_, err := c.Writer.WriteString(preWrite)
		require.NoError(t, err)
	}

	info := &relaycommon.RelayInfo{
		OriginModelName: "gpt-5.1",
		UserId:          7,
		TokenId:         9,
		UsingGroup:      "default",
		IsStream:        true,
		DisablePing:     true,
		RelayMode:       relayconstant.RelayModeResponses,
		RelayFormat:     types.RelayFormatOpenAIResponses,
		StartTime:       time.Now().Add(-50 * time.Millisecond),
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelId:         3,
			ApiType:           constant.APITypeOpenAI,
			UpstreamModelName: "gpt-5.1",
			ChannelSetting:    setting,
		},
	}
	info.FirstResponseTime = info.StartTime.Add(-time.Second)

	header := http.Header{"Content-Type": []string{"text/event-stream"}}
	for k, vals := range respHeader {
		header[k] = append([]string(nil), vals...)
	}

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body.String())),
		Header:     header,
	}

	usage, apiErr := OaiResponsesStreamHandler(c, info, resp)
	require.NotNil(t, usage)
	return c, recorder, info, usage, apiErr
}

func TestOaiResponsesStreamPreOutputRetryDisabledPreservesLegacyBehavior(t *testing.T) {
	setupFirstTokenErrorTestDB(t)
	c, recorder, info, usage, apiErr := runPreOutputResponsesStream(
		t,
		dto.ChannelSettings{
			ResponsesStreamPreOutputRetryEnabled:  false,
			ResponsesStreamPreOutputRetryKeywords: []string{"rate limit"},
		},
		nil,
		false,
		"",
		`{"type":"response.failed","response":{"status":"failed","error":{"code":"rate_limit_exceeded","message":"Upstream rate limit exceeded, please retry later"},"usage":{"input_tokens":40,"output_tokens":1}}}`,
	)

	require.NotNil(t, apiErr)
	assert.True(t, c.Writer.Written(), "disabled channel must stream directly as before")
	assert.Equal(t, "text/event-stream", recorder.Header().Get("Content-Type"))
	assert.True(t, types.IsSkipRetryError(apiErr))
	assert.False(t, types.IsForceRetryError(apiErr))
	assert.True(t, info.FirstTokenErrorHandled)
	assert.Zero(t, usage.TotalTokens)
}

func TestOaiResponsesStreamPreOutputRetryMatchedWithoutPrelude(t *testing.T) {
	setupFirstTokenErrorTestDB(t)
	setting := dto.ChannelSettings{
		ResponsesStreamPreOutputRetryEnabled: true,
		ResponsesStreamPreOutputRetryKeywords: []string{
			"Upstream rate limit exceeded, please retry later",
		},
	}

	c, recorder, info, usage, apiErr := runPreOutputResponsesStream(
		t,
		setting,
		http.Header{"X-Codex-Turn-State": []string{"turn-abc"}},
		false,
		"",
		`{"type":"error","error":{"type":"server_error","code":"rate_limit_exceeded","message":"UPSTREAM RATE LIMIT EXCEEDED, PLEASE RETRY LATER"}}`,
	)

	require.NotNil(t, apiErr)
	assert.False(t, c.Writer.Written(), "must not write any bytes to client before commit")
	assert.Empty(t, recorder.Header().Get("Content-Type"))
	assert.Empty(t, recorder.Header().Get("Transfer-Encoding"))
	assert.Empty(t, recorder.Header().Get("X-Accel-Buffering"))
	assert.Empty(t, recorder.Header().Get("X-Codex-Turn-State"))
	_, headersSet := c.Get("event_stream_headers_set")
	assert.False(t, headersSet)
	assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
	assert.Equal(t, http.StatusTooManyRequests, apiErr.UpstreamStatusCode())
	assert.False(t, types.IsSkipRetryError(apiErr))
	assert.True(t, types.IsForceRetryError(apiErr))
	assert.False(t, info.FirstTokenErrorHandled)
	assert.Zero(t, usage.PromptTokens)
	assert.Zero(t, usage.CompletionTokens)
	assert.Zero(t, usage.TotalTokens)

	var ftCount int64
	require.NoError(t, model.DB.Model(&model.FirstTokenErrorLog{}).Count(&ftCount).Error)
	assert.Zero(t, ftCount, "pre-commit intercepted errors must not write first_token_error_logs")
}

func TestOaiResponsesStreamPreOutputRetryMatchedWithPreludeEvents(t *testing.T) {
	setupFirstTokenErrorTestDB(t)
	setting := dto.ChannelSettings{
		ResponsesStreamPreOutputRetryEnabled:  true,
		ResponsesStreamPreOutputRetryKeywords: []string{"rate_limit_exceeded"},
	}

	c, recorder, info, usage, apiErr := runPreOutputResponsesStream(
		t,
		setting,
		nil,
		false,
		"",
		`{"type":"response.created","response":{"id":"resp_1","status":"in_progress","output":[]}}`,
		`{"type":"response.in_progress","response":{"id":"resp_1","status":"in_progress","output":[]}}`,
		`{"type":"response.output_item.added","item":{"id":"msg_1","type":"message","status":"in_progress","role":"assistant","content":[]}}`,
		`{"type":"response.content_part.added","part":{"type":"output_text","text":""}}`,
		`{"type":"response.failed","response":{"status":"failed","error":{"code":"rate_limit_exceeded","message":"Upstream rate limit exceeded, please retry later"},"usage":{"input_tokens":50,"output_tokens":1}}}`,
	)

	require.NotNil(t, apiErr)
	assert.False(t, c.Writer.Written())
	assert.Empty(t, recorder.Body.String())
	assert.Empty(t, recorder.Header().Get("Content-Type"))
	assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
	assert.Equal(t, http.StatusTooManyRequests, apiErr.UpstreamStatusCode())
	assert.True(t, types.IsForceRetryError(apiErr))
	assert.False(t, info.FirstTokenErrorHandled)
	assert.Zero(t, usage.TotalTokens)
}

func TestOaiResponsesStreamPreOutputRetryEmptyEOFAlwaysRetriesAs502(t *testing.T) {
	setupFirstTokenErrorTestDB(t)
	setting := dto.ChannelSettings{
		ResponsesStreamPreOutputRetryEnabled: true,
		// No keywords configured: empty-stream EOF still retries automatically.
	}

	c, recorder, info, usage, apiErr := runPreOutputResponsesStream(
		t,
		setting,
		nil,
		false,
		"",
		`{"type":"response.created","response":{"id":"resp_1","status":"in_progress"}}`,
	)

	require.NotNil(t, apiErr)
	assert.False(t, c.Writer.Written())
	assert.Empty(t, recorder.Header().Get("Content-Type"))
	assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
	assert.Equal(t, http.StatusBadGateway, apiErr.UpstreamStatusCode())
	assert.True(t, types.IsForceRetryError(apiErr))
	assert.False(t, types.IsSkipRetryError(apiErr))
	assert.False(t, info.FirstTokenErrorHandled)
	assert.Zero(t, usage.TotalTokens)
}

func TestOaiResponsesStreamPreOutputRetryUnmatchedErrorReturnsNonRetryableMappedStatus(t *testing.T) {
	setupFirstTokenErrorTestDB(t)
	setting := dto.ChannelSettings{
		ResponsesStreamPreOutputRetryEnabled:  true,
		ResponsesStreamPreOutputRetryKeywords: []string{"rate limit"},
	}

	tests := []struct {
		name             string
		event            string
		wantStatus       int
		wantAllowAutoBan bool
	}{
		{
			name:             "invalid_request_error maps to 400 without retry or auto-ban",
			event:            `{"type":"response.failed","response":{"status":"failed","error":{"type":"invalid_request_error","code":"context_length_exceeded","message":"context length exceeded"}}}`,
			wantStatus:       http.StatusBadRequest,
			wantAllowAutoBan: false,
		},
		{
			name:             "invalid_request_error containing digits 429 stays 400 instead of 429",
			event:            `{"type":"response.failed","response":{"status":"failed","error":{"type":"invalid_request_error","code":"invalid_value","message":"max_tokens 42900 exceeds limit (429)"}}}`,
			wantStatus:       http.StatusBadRequest,
			wantAllowAutoBan: false,
		},
		{
			name:             "invalid_api_key maps to 401 without retry but allows auto-ban",
			event:            `{"type":"error","error":{"type":"authentication_error","code":"invalid_api_key","message":"incorrect api key"}}`,
			wantStatus:       http.StatusUnauthorized,
			wantAllowAutoBan: true,
		},
		{
			name:             "upstream timeout status 504 maps to 504",
			event:            `{"type":"error","status":504,"error":{"type":"timeout_error","code":"upstream_timeout","message":"upstream timed out"}}`,
			wantStatus:       http.StatusGatewayTimeout,
			wantAllowAutoBan: true,
		},
		{
			name:             "overloaded error not matching keywords maps to 503 without retry",
			event:            `{"type":"response.failed","response":{"status":"failed","error":{"type":"server_error","code":"overloaded","message":"engine overloaded"}}}`,
			wantStatus:       http.StatusServiceUnavailable,
			wantAllowAutoBan: true,
		},
		{
			name:             "unknown stream error not matching keywords maps to 502 without retry",
			event:            `{"type":"response.failed","response":{"status":"failed","error":{"type":"custom_error","code":"weird_err","message":"something unexpected"}}}`,
			wantStatus:       http.StatusBadGateway,
			wantAllowAutoBan: true,
		},
		{
			name:             "code-only error without top-level type or message is still intercepted",
			event:            `{"error":{"code":"server_overloaded"}}`,
			wantStatus:       http.StatusServiceUnavailable,
			wantAllowAutoBan: true,
		},
		{
			name:             "server_error mentioning standalone 429 maps to 429",
			event:            `{"type":"error","error":{"type":"server_error","message":"upstream returned status 429"}}`,
			wantStatus:       http.StatusTooManyRequests,
			wantAllowAutoBan: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, recorder, info, usage, apiErr := runPreOutputResponsesStream(
				t,
				setting,
				nil,
				false,
				"",
				`{"type":"response.created","response":{"id":"resp_1","status":"in_progress"}}`,
				tt.event,
			)

			require.NotNil(t, apiErr)
			assert.False(t, c.Writer.Written())
			assert.Empty(t, recorder.Header().Get("Content-Type"))
			assert.Equal(t, tt.wantStatus, apiErr.StatusCode)
			assert.Equal(t, tt.wantStatus, apiErr.UpstreamStatusCode())
			assert.True(t, types.IsSkipRetryError(apiErr))
			assert.False(t, types.IsForceRetryError(apiErr))
			assert.Equal(t, tt.wantAllowAutoBan, types.AllowAutoBanOnSkipRetry(apiErr))
			assert.False(t, info.FirstTokenErrorHandled)
			assert.Zero(t, usage.TotalTokens)
		})
	}
}

func TestOaiResponsesStreamPreOutputRetryPostCommitErrorPreservesLegacyHandling(t *testing.T) {
	setupFirstTokenErrorTestDB(t)
	setting := dto.ChannelSettings{
		ResponsesStreamPreOutputRetryEnabled:  true,
		ResponsesStreamPreOutputRetryKeywords: []string{"rate limit"},
	}

	c, recorder, info, usage, apiErr := runPreOutputResponsesStream(
		t,
		setting,
		nil,
		false,
		"",
		`{"type":"response.created","response":{"id":"resp_1","status":"in_progress"}}`,
		`{"type":"response.output_text.delta","delta":"A"}`,
		`{"type":"response.failed","response":{"status":"failed","error":{"message":"Upstream rate limit exceeded"},"usage":{"input_tokens":88,"output_tokens":1,"total_tokens":89}}}`,
	)

	require.NotNil(t, apiErr)
	assert.True(t, c.Writer.Written())
	assert.Equal(t, "text/event-stream", recorder.Header().Get("Content-Type"))
	body := recorder.Body.String()
	createdIdx := strings.Index(body, `"type":"response.created"`)
	deltaIdx := strings.Index(body, `"type":"response.output_text.delta"`)
	failedIdx := strings.Index(body, `"type":"response.failed"`)
	require.GreaterOrEqual(t, createdIdx, 0)
	require.Greater(t, deltaIdx, createdIdx)
	require.Greater(t, failedIdx, deltaIdx)

	assert.True(t, types.IsSkipRetryError(apiErr))
	assert.False(t, types.IsForceRetryError(apiErr))
	assert.True(t, info.FirstTokenErrorHandled)
	assert.Zero(t, usage.TotalTokens)

	var ftCount int64
	require.NoError(t, model.DB.Model(&model.FirstTokenErrorLog{}).Count(&ftCount).Error)
	assert.Equal(t, int64(1), ftCount, "post-commit 1-token error must keep existing first_token_error_logs behavior")
}

func TestOaiResponsesStreamPreOutputRetryNormalStreamRegression(t *testing.T) {
	setupFirstTokenErrorTestDB(t)
	setting := dto.ChannelSettings{
		ResponsesStreamPreOutputRetryEnabled:  true,
		ResponsesStreamPreOutputRetryKeywords: []string{"rate limit"},
	}

	c, recorder, info, usage, apiErr := runPreOutputResponsesStream(
		t,
		setting,
		http.Header{
			"X-Reasoning-Included": []string{"true"},
			"X-Codex-Turn-State":   []string{"turn-ok"},
		},
		true,
		"",
		`{"type":"response.created","response":{"id":"resp_1","status":"in_progress"}}`,
		`{"type":"response.in_progress","response":{"id":"resp_1","status":"in_progress"}}`,
		`{"type":"response.output_text.delta","delta":"Hello "}`,
		`{"type":"response.output_text.delta","delta":"world"}`,
		`{"type":"response.completed","response":{"id":"resp_1","status":"completed","usage":{"input_tokens":100,"output_tokens":12,"total_tokens":112,"input_tokens_details":{"cached_tokens":40,"cache_creation_input_tokens":10}}}}`,
	)

	require.Nil(t, apiErr)
	assert.True(t, c.Writer.Written())
	assert.True(t, info.HasSendResponse())
	assert.Equal(t, "text/event-stream", recorder.Header().Get("Content-Type"))
	assert.Equal(t, []string{"true"}, recorder.Header().Values("X-Reasoning-Included"))
	assert.Equal(t, []string{"turn-ok"}, recorder.Header().Values("X-Codex-Turn-State"))

	body := recorder.Body.String()
	iCreated := strings.Index(body, `"type":"response.created"`)
	iInProgress := strings.Index(body, `"type":"response.in_progress"`)
	iDelta1 := strings.Index(body, `"delta":"Hello "`)
	iDelta2 := strings.Index(body, `"delta":"world"`)
	iCompleted := strings.Index(body, `"type":"response.completed"`)
	assert.True(t, iCreated >= 0 && iInProgress > iCreated && iDelta1 > iInProgress && iDelta2 > iDelta1 && iCompleted > iDelta2)

	assert.Equal(t, 100, usage.PromptTokens)
	assert.Equal(t, 12, usage.CompletionTokens)
	assert.Equal(t, 112, usage.TotalTokens)
	assert.Equal(t, 40, usage.PromptTokensDetails.CachedTokens)
	assert.Equal(t, 10, usage.PromptTokensDetails.CacheCreationInputTokens)
}

func TestOaiResponsesStreamPreOutputRetryDegradesOnPreludeOrBufferCap(t *testing.T) {
	t.Run("stream_prelude_enabled still buffers and retries matched pre-output errors", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		setting := dto.ChannelSettings{
			StreamPreludeEnabled:                  true,
			ResponsesStreamPreOutputRetryEnabled:  true,
			ResponsesStreamPreOutputRetryKeywords: []string{"rate limit"},
		}
		c, recorder, info, usage, apiErr := runPreOutputResponsesStream(
			t,
			setting,
			nil,
			false,
			"",
			`{"type":"response.created","response":{"id":"resp_1","status":"in_progress"}}`,
			`{"type":"response.failed","response":{"status":"failed","error":{"message":"Upstream rate limit exceeded"},"usage":{"input_tokens":10,"output_tokens":1}}}`,
		)
		require.NotNil(t, apiErr)
		assert.False(t, c.Writer.Written())
		assert.Empty(t, recorder.Body.String())
		assert.True(t, types.IsForceRetryError(apiErr))
		assert.False(t, info.FirstTokenErrorHandled)
		assert.Zero(t, usage.TotalTokens)
	})

	t.Run("exceeding 64 buffered prelude events commits and switches to pass-through", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		setting := dto.ChannelSettings{
			ResponsesStreamPreOutputRetryEnabled:  true,
			ResponsesStreamPreOutputRetryKeywords: []string{"rate limit"},
		}
		events := make([]string, 0, maxResponsesPreOutputBufferedEvents+2)
		for i := 0; i < maxResponsesPreOutputBufferedEvents+1; i++ {
			events = append(events, fmt.Sprintf(`{"type":"response.in_progress","response":{"id":"resp_%d","status":"in_progress"}}`, i))
		}
		events = append(events, `{"type":"response.failed","response":{"status":"failed","error":{"message":"Upstream rate limit exceeded"},"usage":{"input_tokens":10,"output_tokens":1}}}`)

		c, recorder, info, usage, apiErr := runPreOutputResponsesStream(t, setting, nil, false, "", events...)
		require.NotNil(t, apiErr)
		assert.True(t, c.Writer.Written(), "overflowing event cap must commit and stream through")
		assert.Equal(t, 1, len(recorder.Header().Values("Content-Type")))
		assert.Contains(t, recorder.Body.String(), `"id":"resp_0"`)
		assert.Contains(t, recorder.Body.String(), fmt.Sprintf(`"id":"resp_%d"`, maxResponsesPreOutputBufferedEvents))
		assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, types.AllowAutoBanOnSkipRetry(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
		assert.True(t, info.StreamStatus.ErrorEventForwarded())
		assert.False(t, info.FirstTokenErrorHandled)
		assert.Zero(t, usage.TotalTokens)
	})

	t.Run("exceeding 256KiB buffered bytes commits and switches to pass-through", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		setting := dto.ChannelSettings{
			ResponsesStreamPreOutputRetryEnabled:  true,
			ResponsesStreamPreOutputRetryKeywords: []string{"rate limit"},
		}
		largePad := strings.Repeat("x", 150*1024)
		e1 := fmt.Sprintf(`{"type":"response.created","response":{"id":"%s","status":"in_progress"}}`, largePad)
		e2 := fmt.Sprintf(`{"type":"response.in_progress","response":{"id":"%s","status":"in_progress"}}`, largePad)
		e3 := `{"type":"response.failed","response":{"status":"failed","error":{"message":"Upstream rate limit exceeded"},"usage":{"input_tokens":10,"output_tokens":1}}}`

		c, recorder, info, usage, apiErr := runPreOutputResponsesStream(t, setting, nil, false, "", e1, e2, e3)
		require.NotNil(t, apiErr)
		assert.True(t, c.Writer.Written())
		assert.Equal(t, "text/event-stream", recorder.Header().Get("Content-Type"))
		assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, types.AllowAutoBanOnSkipRetry(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
		assert.True(t, info.StreamStatus.ErrorEventForwarded())
		assert.False(t, info.FirstTokenErrorHandled)
		assert.Zero(t, usage.TotalTokens)
	})
}

func TestOaiResponsesStreamPreOutputRetryClientDisconnectDoesNotRetry(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() {
		constant.StreamingTimeout = oldTimeout
	})

	pr, pw := io.Pipe()
	defer pw.Close()

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	ctx, cancel := context.WithCancel(context.Background())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(ctx)

	info := &relaycommon.RelayInfo{
		OriginModelName: "gpt-5.1",
		IsStream:        true,
		DisablePing:     true,
		RelayMode:       relayconstant.RelayModeResponses,
		RelayFormat:     types.RelayFormatOpenAIResponses,
		ChannelMeta: &relaycommon.ChannelMeta{
			ApiType: constant.APITypeOpenAI,
			ChannelSetting: dto.ChannelSettings{
				ResponsesStreamPreOutputRetryEnabled:  true,
				ResponsesStreamPreOutputRetryKeywords: []string{"rate limit"},
			},
		},
	}

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       pr,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}

	done := make(chan *types.NewAPIError, 1)
	go func() {
		_, apiErr := OaiResponsesStreamHandler(c, info, resp)
		done <- apiErr
	}()

	_, err := io.WriteString(pw, "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_1\",\"status\":\"in_progress\"}}\n\n")
	require.NoError(t, err)
	cancel()

	select {
	case apiErr := <-done:
		assert.Nil(t, apiErr, "client disconnect before commit must exit cleanly without triggering retry")
		assert.False(t, c.Writer.Written())
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not exit promptly after client disconnect")
	}
}

func TestOaiResponsesStreamPreOutputRetryIncompleteEvents(t *testing.T) {
	t.Run("unmatched response.incomplete commits SSE and preserves usage for billing", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		setting := dto.ChannelSettings{
			ResponsesStreamPreOutputRetryEnabled:  true,
			ResponsesStreamPreOutputRetryKeywords: []string{"rate limit"},
		}
		c, recorder, info, usage, apiErr := runPreOutputResponsesStream(
			t,
			setting,
			nil,
			false,
			"",
			`{"type":"response.created","response":{"id":"resp_inc","status":"in_progress"}}`,
			`{"type":"response.output_item.added","item":{"id":"rs_1","type":"reasoning","summary":[]}}`,
			`{"type":"response.incomplete","response":{"id":"resp_inc","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"usage":{"input_tokens":120,"output_tokens":64,"total_tokens":184}}}`,
		)

		require.Nil(t, apiErr)
		assert.True(t, c.Writer.Written())
		assert.Equal(t, "text/event-stream", recorder.Header().Get("Content-Type"))
		body := recorder.Body.String()
		assert.Contains(t, body, `"type":"response.created"`)
		assert.Contains(t, body, `"type":"response.incomplete"`)
		assert.False(t, info.FirstTokenErrorHandled)
		assert.Equal(t, 120, usage.PromptTokens)
		assert.Equal(t, 64, usage.CompletionTokens)
		assert.Equal(t, 184, usage.TotalTokens)
	})

	t.Run("matched response.incomplete intercepts and retries before commit", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		setting := dto.ChannelSettings{
			ResponsesStreamPreOutputRetryEnabled:  true,
			ResponsesStreamPreOutputRetryKeywords: []string{"content_filter"},
		}
		c, recorder, _, usage, apiErr := runPreOutputResponsesStream(
			t,
			setting,
			nil,
			false,
			"",
			`{"type":"response.created","response":{"id":"resp_inc","status":"in_progress"}}`,
			`{"type":"response.incomplete","response":{"id":"resp_inc","status":"incomplete","incomplete_details":{"reason":"content_filter"},"usage":{"input_tokens":120,"output_tokens":16,"total_tokens":136}}}`,
		)

		require.NotNil(t, apiErr)
		assert.False(t, c.Writer.Written())
		assert.Empty(t, recorder.Body.String())
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		assert.True(t, types.IsForceRetryError(apiErr))
		assert.Zero(t, usage.TotalTokens)
	})
}

func TestOaiResponsesStreamPreOutputRetryRawJSONFake200(t *testing.T) {
	runRawBody := func(t *testing.T, contentType string, body string, keywords []string) (*gin.Context, *httptest.ResponseRecorder, *types.NewAPIError) {
		t.Helper()
		gin.SetMode(gin.TestMode)
		oldTimeout := constant.StreamingTimeout
		constant.StreamingTimeout = 30
		t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		info := &relaycommon.RelayInfo{
			OriginModelName: "gpt-5.1",
			IsStream:        true,
			DisablePing:     true,
			RelayMode:       relayconstant.RelayModeResponses,
			RelayFormat:     types.RelayFormatOpenAIResponses,
			ChannelMeta: &relaycommon.ChannelMeta{
				ApiType: constant.APITypeOpenAI,
				ChannelSetting: dto.ChannelSettings{
					ResponsesStreamPreOutputRetryEnabled:  true,
					ResponsesStreamPreOutputRetryKeywords: keywords,
				},
			},
		}
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{contentType}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}
		_, apiErr := OaiResponsesStreamHandler(c, info, resp)
		return c, recorder, apiErr
	}

	t.Run("application/json 400 error returns 400 without retrying", func(t *testing.T) {
		c, recorder, apiErr := runRawBody(
			t,
			"application/json",
			`{"error":{"type":"invalid_request_error","code":"context_length_exceeded","message":"prompt too long"}}`,
			[]string{"rate limit"},
		)
		require.NotNil(t, apiErr)
		assert.False(t, c.Writer.Written())
		assert.Empty(t, recorder.Header().Get("Content-Type"))
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		assert.Contains(t, apiErr.Error(), "prompt too long")
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.False(t, types.IsForceRetryError(apiErr))
		assert.False(t, types.AllowAutoBanOnSkipRetry(apiErr))
	})

	t.Run("raw JSON error sent with text/event-stream content-type matches retry keywords", func(t *testing.T) {
		c, _, apiErr := runRawBody(
			t,
			"text/event-stream",
			"{\n  \"error\": {\n    \"type\": \"server_error\",\n    \"code\": \"rate_limit_exceeded\",\n    \"message\": \"Upstream rate limit exceeded, please retry later\"\n  }\n}\n",
			[]string{"Upstream rate limit exceeded, please retry later"},
		)
		require.NotNil(t, apiErr)
		assert.False(t, c.Writer.Written())
		assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
		assert.True(t, types.IsForceRetryError(apiErr))
	})

	t.Run("unmatched raw JSON 401 still allows auto-ban evaluation", func(t *testing.T) {
		prevAutoDisable := common.AutomaticDisableChannelEnabled
		common.AutomaticDisableChannelEnabled = true
		t.Cleanup(func() { common.AutomaticDisableChannelEnabled = prevAutoDisable })

		_, _, apiErr := runRawBody(
			t,
			"application/json",
			`{"error":{"type":"authentication_error","code":"invalid_api_key","message":"incorrect api key"}}`,
			[]string{"rate limit"},
		)
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusUnauthorized, apiErr.StatusCode)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, types.AllowAutoBanOnSkipRetry(apiErr))
		assert.True(t, service.ShouldDisableChannel(apiErr))
	})
}

type syncedResponseRecorder struct {
	mu sync.Mutex
	*httptest.ResponseRecorder
	pinged chan struct{}
}

func (r *syncedResponseRecorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, err := r.ResponseRecorder.Write(p)
	if r.pinged != nil && bytes.Contains(p, []byte(": PING")) {
		select {
		case r.pinged <- struct{}{}:
		default:
		}
	}
	return n, err
}

func (r *syncedResponseRecorder) WriteString(s string) (int, error) {
	return r.Write([]byte(s))
}

func TestOaiResponsesStreamPreOutputRetryPingKeepAliveAutoCommitsLongThinking(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	general := operation_setting.GetGeneralSetting()
	prevPingEnabled := general.PingIntervalEnabled
	prevPingSeconds := general.PingIntervalSeconds
	general.PingIntervalEnabled = true
	general.PingIntervalSeconds = 1
	t.Cleanup(func() {
		general.PingIntervalEnabled = prevPingEnabled
		general.PingIntervalSeconds = prevPingSeconds
	})

	pr, pw := io.Pipe()
	defer pw.Close()

	recorder := &syncedResponseRecorder{
		ResponseRecorder: httptest.NewRecorder(),
		pinged:           make(chan struct{}, 1),
	}
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	info := &relaycommon.RelayInfo{
		OriginModelName: "gpt-5.1",
		IsStream:        true,
		DisablePing:     false,
		RelayMode:       relayconstant.RelayModeResponses,
		RelayFormat:     types.RelayFormatOpenAIResponses,
		StartTime:       time.Now(),
		ChannelMeta: &relaycommon.ChannelMeta{
			ApiType: constant.APITypeOpenAI,
			ChannelSetting: dto.ChannelSettings{
				ResponsesStreamPreOutputRetryEnabled:  true,
				ResponsesStreamPreOutputRetryKeywords: []string{"rate limit"},
			},
		},
	}

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       pr,
	}

	type result struct {
		usage *dto.Usage
		err   *types.NewAPIError
	}
	done := make(chan result, 1)
	go func() {
		usage, apiErr := OaiResponsesStreamHandler(c, info, resp)
		done <- result{usage: usage, err: apiErr}
	}()

	_, err := io.WriteString(pw, "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_slow\",\"status\":\"in_progress\"}}\n\n")
	require.NoError(t, err)

	select {
	case <-recorder.pinged:
	case <-time.After(4 * time.Second):
		t.Fatal("keepalive ping did not fire after deferred commit")
	}

	_, err = io.WriteString(pw,
		"data: {\"type\":\"response.output_text.delta\",\"delta\":\"thought complete\"}\n\n"+
			"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_slow\",\"status\":\"completed\",\"usage\":{\"input_tokens\":20,\"output_tokens\":5,\"total_tokens\":25}}}\n\n",
	)
	require.NoError(t, err)
	require.NoError(t, pw.Close())

	select {
	case res := <-done:
		require.Nil(t, res.err)
		require.NotNil(t, res.usage)
		assert.Equal(t, 25, res.usage.TotalTokens)
		body := recorder.Body.String()
		createdIdx := strings.Index(body, `"type":"response.created"`)
		pingIdx := strings.Index(body, ": PING")
		deltaIdx := strings.Index(body, `"delta":"thought complete"`)
		require.GreaterOrEqual(t, createdIdx, 0)
		assert.Greater(t, pingIdx, createdIdx)
		assert.Greater(t, deltaIdx, pingIdx)
		assert.False(t, info.StreamStatus.IsEmptyFailure())
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not complete after ping auto-commit")
	}
}

func TestOaiResponsesStreamPreOutputRawNonEventErrors(t *testing.T) {
	runBody := func(t *testing.T, contentType, body string, keywords []string) (*relaycommon.RelayInfo, *types.NewAPIError) {
		t.Helper()
		gin.SetMode(gin.TestMode)
		oldTimeout := constant.StreamingTimeout
		constant.StreamingTimeout = 30
		t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		info := &relaycommon.RelayInfo{
			OriginModelName: "gpt-5.1",
			IsStream:        true,
			DisablePing:     true,
			RelayMode:       relayconstant.RelayModeResponses,
			RelayFormat:     types.RelayFormatOpenAIResponses,
			ChannelMeta: &relaycommon.ChannelMeta{
				ApiType: constant.APITypeOpenAI,
				ChannelSetting: dto.ChannelSettings{
					ResponsesStreamPreOutputRetryEnabled:  true,
					ResponsesStreamPreOutputRetryKeywords: keywords,
				},
			},
		}
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{contentType}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}
		_, apiErr := OaiResponsesStreamHandler(c, info, resp)
		return info, apiErr
	}

	t.Run("non-standard JSON detail field matches keyword and classifies status", func(t *testing.T) {
		info, apiErr := runBody(t, "application/json", `{"detail":"upstream overloaded, please retry"}`, []string{"overloaded"})
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
		assert.Contains(t, apiErr.Error(), "upstream overloaded")
		assert.True(t, types.IsForceRetryError(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
	})

	t.Run("non-standard JSON msg field unmatched does not force retry and allows auto-ban", func(t *testing.T) {
		info, apiErr := runBody(t, "application/json", `{"code":429,"msg":"rate limit reached"}`, []string{"something else"})
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
		assert.Contains(t, apiErr.Error(), "rate limit reached")
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, types.AllowAutoBanOnSkipRetry(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
	})

	t.Run("non-standard JSON numeric code classifies 429 even when msg has no rate-limit phrase", func(t *testing.T) {
		info, apiErr := runBody(t, "application/json", `{"code":429,"msg":"request rejected"}`, []string{"something else"})
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
		assert.Equal(t, "429", string(apiErr.GetErrorCode()))
		assert.Contains(t, apiErr.Error(), "request rejected")
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, types.AllowAutoBanOnSkipRetry(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
	})

	t.Run("non-standard JSON code field matches retry keyword alongside detail", func(t *testing.T) {
		info, apiErr := runBody(t, "application/json", `{"code":"rate_limit_exceeded","detail":"please wait"}`, []string{"rate_limit_exceeded"})
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
		assert.Equal(t, "rate_limit_exceeded", string(apiErr.GetErrorCode()))
		assert.Contains(t, apiErr.Error(), "please wait")
		assert.True(t, types.IsForceRetryError(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
	})

	t.Run("non-standard JSON type field matches retry keyword alongside detail", func(t *testing.T) {
		info, apiErr := runBody(t, "application/json", `{"type":"overloaded_error","detail":"try again"}`, []string{"overloaded_error"})
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
		assert.Equal(t, "overloaded_error", apiErr.ToOpenAIError().Type)
		assert.Contains(t, apiErr.Error(), "try again")
		assert.True(t, types.IsForceRetryError(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
	})

	t.Run("non-standard JSON with error null or false does not turn into literal null or false", func(t *testing.T) {
		infoNull, errNull := runBody(t, "application/json", `{"error":null,"code":503,"msg":"backend unavailable"}`, []string{"unavailable"})
		require.NotNil(t, errNull)
		assert.Equal(t, http.StatusServiceUnavailable, errNull.StatusCode)
		assert.Contains(t, errNull.Error(), "backend unavailable")
		assert.NotContains(t, errNull.Error(), "null")
		assert.True(t, types.IsForceRetryError(errNull))
		assert.True(t, infoNull.StreamStatus.IsEmptyFailure())

		infoFalse, errFalse := runBody(t, "application/json", `{"error":false,"code":401,"detail":"bad key"}`, []string{"rate limit"})
		require.NotNil(t, errFalse)
		assert.Equal(t, http.StatusUnauthorized, errFalse.StatusCode)
		assert.Contains(t, errFalse.Error(), "bad key")
		assert.NotContains(t, errFalse.Error(), "false")
		assert.True(t, types.IsSkipRetryError(errFalse))
		assert.True(t, types.AllowAutoBanOnSkipRetry(errFalse))
		assert.True(t, infoFalse.StreamStatus.IsEmptyFailure())
	})

	t.Run("plain text gateway error preserves snippet and respects keywords", func(t *testing.T) {
		info, apiErr := runBody(t, "text/plain", "upstream connect error or disconnect/reset before headers\n", []string{"connect error"})
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
		assert.Contains(t, apiErr.Error(), "upstream connect error")
		assert.True(t, types.IsForceRetryError(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
	})

	t.Run("HTML 504 gateway timeout page classifies 504 and skips retry when unmatched", func(t *testing.T) {
		info, apiErr := runBody(t, "text/html", "<html><head><title>504 Gateway Time-out</title></head><body>nginx</body></html>\n", []string{"overloaded"})
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusGatewayTimeout, apiErr.StatusCode)
		assert.Contains(t, apiErr.Error(), "504 Gateway Time-out")
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, types.AllowAutoBanOnSkipRetry(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
	})

	t.Run("HTML 504 and 502 pages containing CSS 429px or hex 429e are not misclassified as 429", func(t *testing.T) {
		_, err504 := runBody(t, "text/html", "<html><head><title>504 Gateway Time-out</title><style>.box{max-width:429px}</style></head><body>Ray ID: 8f1-429e-12a (incident 429)</body></html>\n", nil)
		require.NotNil(t, err504)
		assert.Equal(t, http.StatusGatewayTimeout, err504.StatusCode)

		_, err502 := runBody(t, "text/html", "<html><head><title>502 Bad Gateway</title></head><body>Ray ID: 8f1-429e-12a</body></html>\n", nil)
		require.NotNil(t, err502)
		assert.Equal(t, http.StatusBadGateway, err502.StatusCode)
	})

	t.Run("oversized multi-byte non-JSON body truncates cleanly on valid UTF-8 boundary", func(t *testing.T) {
		body := strings.Repeat("错", 1000) + "\xff\xfe\n"
		_, apiErr := runBody(t, "text/plain", body, []string{"no-match"})
		require.NotNil(t, apiErr)
		assert.LessOrEqual(t, len(apiErr.Error()), maxResponsesRawFallbackErrorBytes)
		assert.NotContains(t, apiErr.Error(), "\ufffd")
	})

	t.Run("pure empty EOF uses ErrorCodeEmptyResponse and forces retry", func(t *testing.T) {
		info, apiErr := runBody(t, "text/event-stream", "", nil)
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
		assert.Equal(t, types.ErrorCodeEmptyResponse, apiErr.GetErrorCode())
		assert.True(t, types.IsForceRetryError(apiErr))
		assert.True(t, info.StreamStatus.EndedWithoutEvent())
		assert.True(t, info.StreamStatus.IsEmptyFailure())
	})
}

func TestOaiResponsesStreamPreOutputPostPingFallback(t *testing.T) {
	setupPing := func(t *testing.T) {
		t.Helper()
		gin.SetMode(gin.TestMode)
		oldTimeout := constant.StreamingTimeout
		constant.StreamingTimeout = 30
		t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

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

	runAfterPing := func(t *testing.T, beforePing, afterPing string, keywords []string) (*syncedResponseRecorder, *relaycommon.RelayInfo, *dto.Usage, *types.NewAPIError) {
		t.Helper()
		setupPing(t)

		pr, pw := io.Pipe()
		defer pw.Close()

		recorder := &syncedResponseRecorder{
			ResponseRecorder: httptest.NewRecorder(),
			pinged:           make(chan struct{}, 1),
		}
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		info := &relaycommon.RelayInfo{
			OriginModelName: "gpt-5.1",
			IsStream:        true,
			DisablePing:     false,
			RelayMode:       relayconstant.RelayModeResponses,
			RelayFormat:     types.RelayFormatOpenAIResponses,
			StartTime:       time.Now(),
			ChannelMeta: &relaycommon.ChannelMeta{
				ApiType: constant.APITypeOpenAI,
				ChannelSetting: dto.ChannelSettings{
					ResponsesStreamPreOutputRetryEnabled:  true,
					ResponsesStreamPreOutputRetryKeywords: keywords,
				},
			},
		}
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       pr,
		}
		type result struct {
			usage *dto.Usage
			err   *types.NewAPIError
		}
		done := make(chan result, 1)
		go func() {
			u, err := OaiResponsesStreamHandler(c, info, resp)
			done <- result{usage: u, err: err}
		}()

		if beforePing != "" {
			_, err := io.WriteString(pw, beforePing)
			require.NoError(t, err)
		}
		select {
		case <-recorder.pinged:
		case <-time.After(4 * time.Second):
			t.Fatal("keepalive ping did not fire")
		}
		if afterPing != "" {
			_, err := io.WriteString(pw, afterPing)
			require.NoError(t, err)
		}
		require.NoError(t, pw.Close())

		select {
		case res := <-done:
			return recorder, info, res.usage, res.err
		case <-time.After(5 * time.Second):
			t.Fatal("handler did not exit")
			return nil, nil, nil, nil
		}
	}

	t.Run("zero-event empty EOF after ping returns skip-retry ErrorCodeEmptyResponse", func(t *testing.T) {
		_, info, usage, apiErr := runAfterPing(t, "", "", []string{"rate limit"})
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
		assert.Equal(t, types.ErrorCodeEmptyResponse, apiErr.GetErrorCode())
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.False(t, types.IsForceRetryError(apiErr))
		assert.True(t, info.StreamStatus.EndedWithoutEvent())
		assert.True(t, info.StreamStatus.IsEmptyFailure())
		assert.False(t, info.StreamStatus.ErrorEventForwarded())
		assert.Zero(t, usage.TotalTokens)
	})

	t.Run("prelude flushed on ping then abrupt EOF returns skip-retry ErrorCodeEmptyResponse", func(t *testing.T) {
		prelude := "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_p1\",\"status\":\"in_progress\"}}\n\n"
		recorder, info, _, apiErr := runAfterPing(t, prelude, "", nil)
		require.NotNil(t, apiErr)
		assert.Contains(t, recorder.Body.String(), `"type":"response.created"`)
		assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
		assert.Equal(t, types.ErrorCodeEmptyResponse, apiErr.GetErrorCode())
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
		assert.False(t, info.StreamStatus.ErrorEventForwarded())
	})

	t.Run("bare non-SSE error body after ping preserves text and skips retry", func(t *testing.T) {
		_, info, _, apiErr := runAfterPing(t, "", `{"detail":"upstream overloaded"}`+"\n", []string{"overloaded"})
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
		assert.Contains(t, apiErr.Error(), "upstream overloaded")
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, types.AllowAutoBanOnSkipRetry(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
		assert.False(t, info.StreamStatus.ErrorEventForwarded())
	})

	t.Run("in-stream response.failed after ping with zero output marks ErrorEventForwarded and skips retry", func(t *testing.T) {
		prelude := "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_p2\",\"status\":\"in_progress\"}}\n\n"
		failed := "data: {\"type\":\"response.failed\",\"response\":{\"id\":\"resp_p2\",\"status\":\"failed\",\"error\":{\"code\":\"server_error\",\"message\":\"upstream crashed\"}}}\n\n"
		recorder, info, usage, apiErr := runAfterPing(t, prelude, failed, []string{"crashed"})
		require.NotNil(t, apiErr)
		assert.Contains(t, recorder.Body.String(), `"type":"response.failed"`)
		assert.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
		assert.True(t, info.StreamStatus.ErrorEventForwarded())
		assert.False(t, info.FirstTokenErrorHandled)
		assert.Zero(t, usage.TotalTokens)
	})

	t.Run("in-stream response.failed after ping with output_tokens=1 under default FirstTokenErrorCorrection keeps 401, AllowAutoBan, and empty_failure", func(t *testing.T) {
		prevFirstToken := common.FirstTokenErrorCorrectionEnabled
		common.FirstTokenErrorCorrectionEnabled = true
		t.Cleanup(func() { common.FirstTokenErrorCorrectionEnabled = prevFirstToken })

		prelude := "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_p3\",\"status\":\"in_progress\"}}\n\n"
		failed := "data: {\"type\":\"response.failed\",\"response\":{\"id\":\"resp_p3\",\"status\":\"failed\",\"error\":{\"type\":\"authentication_error\",\"code\":\"invalid_api_key\",\"message\":\"incorrect api key\"},\"usage\":{\"input_tokens\":12,\"output_tokens\":1,\"total_tokens\":13}}}\n\n"
		recorder, info, usage, apiErr := runAfterPing(t, prelude, failed, []string{"rate limit"})
		require.NotNil(t, apiErr)
		assert.Contains(t, recorder.Body.String(), `"type":"response.failed"`)
		assert.Equal(t, http.StatusUnauthorized, apiErr.StatusCode)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, types.AllowAutoBanOnSkipRetry(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
		assert.True(t, info.StreamStatus.ErrorEventForwarded())
		assert.False(t, info.FirstTokenErrorHandled)
		assert.Zero(t, usage.TotalTokens)
	})

	t.Run("in-stream response.failed after ping with output_tokens>=2 still fails, marks empty_failure, and zeroes usage", func(t *testing.T) {
		prelude := "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_p4\",\"status\":\"in_progress\"}}\n\n"
		failed := "data: {\"type\":\"response.failed\",\"response\":{\"id\":\"resp_p4\",\"status\":\"failed\",\"error\":{\"code\":\"server_error\",\"message\":\"upstream crashed during reasoning\"},\"usage\":{\"input_tokens\":100,\"output_tokens\":15,\"total_tokens\":115}}}\n\n"
		recorder, info, usage, apiErr := runAfterPing(t, prelude, failed, []string{"crashed"})
		require.NotNil(t, apiErr)
		assert.Contains(t, recorder.Body.String(), `"type":"response.failed"`)
		assert.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, types.AllowAutoBanOnSkipRetry(apiErr))
		assert.True(t, info.StreamStatus.IsEmptyFailure())
		assert.True(t, info.StreamStatus.ErrorEventForwarded())
		assert.Zero(t, usage.TotalTokens)
	})
}

var kedayaPlaceholderPreludeEvents = []string{
	`{"type":"response.created","sequence_number":0,"response":{"id":"resp_ft_bd8e98ea6d304bd898328c419bd6e256","status":"in_progress","output":[]}}`,
	`{"type":"response.in_progress","sequence_number":1,"response":{"id":"resp_ft_bd8e98ea6d304bd898328c419bd6e256","status":"in_progress","output":[]}}`,
	`{"type":"response.output_item.added","sequence_number":2,"output_index":0,"item":{"id":"item_c8f882bcecbacac4f53a5336","type":"message","status":"in_progress","role":"assistant","content":[]},"sub2api_placeholder":true}`,
	`{"type":"response.content_part.added","sequence_number":3,"output_index":0,"content_index":0,"item_id":"item_c8f882bcecbacac4f53a5336","part":{"type":"output_text","text":""},"sub2api_placeholder":true}`,
	`{"type":"response.output_text.delta","sequence_number":4,"output_index":0,"content_index":0,"item_id":"item_c8f882bcecbacac4f53a5336","delta":" ","sub2api_placeholder":true}`,
	`{"type":"response.output_text.done","sequence_number":5,"output_index":0,"content_index":0,"item_id":"item_c8f882bcecbacac4f53a5336","text":" ","sub2api_placeholder":true}`,
	`{"type":"response.content_part.done","sequence_number":6,"output_index":0,"content_index":0,"item_id":"item_c8f882bcecbacac4f53a5336","part":{"annotations":[],"logprobs":[],"text":" ","type":"output_text"},"sub2api_placeholder":true}`,
	`{"type":"response.output_item.done","sequence_number":7,"output_index":0,"item":{"content":[{"annotations":[],"logprobs":[],"text":" ","type":"output_text"}],"id":"item_c8f882bcecbacac4f53a5336","role":"assistant","status":"completed","type":"message"},"sub2api_placeholder":true}`,
	`{"type":"response.metadata","sequence_number":8,"headers":{"x-codex-turn-state":"turn-state-1"}}`,
}

func TestOaiResponsesStreamPreOutputIgnoreBlank_KedayaCaptureScenarios(t *testing.T) {
	service.InitTokenEncoders()
	t.Run("sub-switch disabled preserves legacy commit on space delta", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		setting := dto.ChannelSettings{
			ResponsesStreamPreOutputRetryEnabled:            true,
			ResponsesStreamPreOutputRetryIgnoreBlankEnabled: false,
			ResponsesStreamPreOutputRetryKeywords:           []string{"Upstream rate limit exceeded"},
		}
		events := append(append([]string(nil), kedayaPlaceholderPreludeEvents[:8]...),
			`{"type":"response.failed","response":{"status":"failed","error":{"type":"server_error","code":"rate_limit_exceeded","message":"Upstream rate limit exceeded, please retry later"}}}`,
		)
		c, recorder, info, usage, apiErr := runPreOutputResponsesStream(t, setting, nil, false, "", events...)

		require.NotNil(t, apiErr)
		assert.True(t, c.Writer.Written(), "sub-switch off must still commit on space delta")
		assert.Contains(t, recorder.Body.String(), `"delta":" "`)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.False(t, types.IsForceRetryError(apiErr))
		assert.True(t, info.FirstTokenErrorHandled)
		assert.Zero(t, usage.TotalTokens)
	})

	t.Run("mode A rate limit after sub2api placeholder intercepts cleanly before commit", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		setting := dto.ChannelSettings{
			ResponsesStreamPreOutputRetryEnabled:            true,
			ResponsesStreamPreOutputRetryIgnoreBlankEnabled: true,
			ResponsesStreamPreOutputRetryKeywords:           []string{"Upstream rate limit exceeded"},
		}
		events := append(append([]string(nil), kedayaPlaceholderPreludeEvents...),
			`{"type":"error","error":{"type":"server_error","code":"rate_limit_exceeded","message":"Upstream rate limit exceeded, please retry later"}}`,
		)
		c, recorder, info, usage, apiErr := runPreOutputResponsesStream(t, setting, nil, false, "", events...)

		require.NotNil(t, apiErr)
		assert.False(t, c.Writer.Written())
		assert.Empty(t, recorder.Body.String())
		assert.Empty(t, recorder.Header().Get("Content-Type"))
		assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
		assert.True(t, types.IsForceRetryError(apiErr))
		assert.False(t, info.FirstTokenErrorHandled)
		assert.False(t, info.HasSendResponse(), "ignored placeholder and error must not stamp FRT")
		assert.Zero(t, usage.TotalTokens)

		var ftCount int64
		require.NoError(t, model.DB.Model(&model.FirstTokenErrorLog{}).Count(&ftCount).Error)
		assert.Zero(t, ftCount)
	})

	t.Run("mode C abrupt EOF after placeholder retries as 502 even with empty keywords", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		setting := dto.ChannelSettings{
			ResponsesStreamPreOutputRetryEnabled:            true,
			ResponsesStreamPreOutputRetryIgnoreBlankEnabled: true,
		}
		c, recorder, info, usage, apiErr := runPreOutputResponsesStream(t, setting, nil, false, "", kedayaPlaceholderPreludeEvents...)

		require.NotNil(t, apiErr)
		assert.False(t, c.Writer.Written())
		assert.Empty(t, recorder.Body.String())
		assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
		assert.True(t, types.IsForceRetryError(apiErr))
		assert.False(t, info.FirstTokenErrorHandled)
		assert.False(t, info.HasSendResponse())
		assert.Zero(t, usage.TotalTokens)
	})

	t.Run("normal completion replays seq 0..10 verbatim before real output and stamps FRT on real output", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		gin.SetMode(gin.TestMode)
		oldTimeout := constant.StreamingTimeout
		constant.StreamingTimeout = 30
		t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

		pr, pw := io.Pipe()
		defer pw.Close()

		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

		start := time.Now()
		info := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			IsStream:        true,
			DisablePing:     true,
			RelayMode:       relayconstant.RelayModeResponses,
			RelayFormat:     types.RelayFormatOpenAIResponses,
			StartTime:       start,
			ChannelMeta: &relaycommon.ChannelMeta{
				ApiType:           constant.APITypeSub2API,
				UpstreamModelName: "gpt-6.3-astra",
				ChannelSetting: dto.ChannelSettings{
					ResponsesStreamPreOutputRetryEnabled:            true,
					ResponsesStreamPreOutputRetryIgnoreBlankEnabled: true,
					ResponsesStreamPreOutputRetryKeywords:           []string{"Upstream rate limit exceeded"},
				},
			},
		}
		info.FirstResponseTime = start.Add(-time.Second)

		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       pr,
		}

		type result struct {
			usage *dto.Usage
			err   *types.NewAPIError
		}
		done := make(chan result, 1)
		go func() {
			u, err := OaiResponsesStreamHandler(c, info, resp)
			done <- result{usage: u, err: err}
		}()

		for _, ev := range kedayaPlaceholderPreludeEvents {
			_, err := io.WriteString(pw, "data: "+ev+"\n\n")
			require.NoError(t, err)
		}
		_, err := io.WriteString(pw, ":\n\n: keepalive\n\n")
		require.NoError(t, err)
		time.Sleep(60 * time.Millisecond)

		realOutputSentAt := time.Now()
		realEvents := []string{
			`{"type":"response.output_item.added","sequence_number":9,"output_index":1,"item":{"id":"msg_0b015569","type":"message","status":"in_progress","role":"assistant","content":[]}}`,
			`{"type":"response.content_part.added","sequence_number":10,"output_index":1,"content_index":0,"item_id":"msg_0b015569","part":{"type":"output_text","text":""}}`,
			`{"type":"response.output_text.delta","sequence_number":11,"output_index":1,"content_index":0,"item_id":"msg_0b015569","delta":"OK"}`,
			`{"type":"response.output_text.done","sequence_number":13,"output_index":1,"content_index":0,"item_id":"msg_0b015569","text":"OK"}`,
			`{"type":"response.content_part.done","sequence_number":14,"output_index":1,"content_index":0,"item_id":"msg_0b015569","part":{"type":"output_text","text":"OK"}}`,
			`{"type":"response.output_item.done","sequence_number":15,"output_index":1,"item":{"id":"msg_0b015569","type":"message","status":"completed","role":"assistant","content":[{"type":"output_text","text":"OK"}]}}`,
			`{"type":"response.completed","sequence_number":16,"response":{"id":"resp_ft_bd8e98ea6d304bd898328c419bd6e256","status":"completed","output":[{"id":"item_c8f882bcecbacac4f53a5336","type":"message","status":"completed","role":"assistant","content":[{"type":"output_text","text":" "}]},{"id":"msg_0b015569","type":"message","status":"completed","role":"assistant","content":[{"type":"output_text","text":"OK"}]}],"usage":{"input_tokens":20,"output_tokens":5,"total_tokens":25}}}`,
		}
		for _, ev := range realEvents {
			_, err := io.WriteString(pw, "data: "+ev+"\n\n")
			require.NoError(t, err)
		}
		require.NoError(t, pw.Close())

		select {
		case res := <-done:
			require.Nil(t, res.err)
			require.NotNil(t, res.usage)
			assert.True(t, c.Writer.Written())
			assert.Equal(t, 20, res.usage.PromptTokens)
			assert.Equal(t, 5, res.usage.CompletionTokens)
			assert.Equal(t, 25, res.usage.TotalTokens)
			assert.True(t, info.HasSendResponse())
			assert.False(t, info.FirstResponseTime.Before(realOutputSentAt), "FRT must stamp when real output arrives, not on placeholder frames")

			body := recorder.Body.String()
			idxSeq0 := strings.Index(body, `"sequence_number":0`)
			idxSeq4 := strings.Index(body, `"sequence_number":4`)
			idxSeq7 := strings.Index(body, `"sequence_number":7`)
			idxSeq8 := strings.Index(body, `"sequence_number":8`)
			idxSeq9 := strings.Index(body, `"sequence_number":9`)
			idxSeq11 := strings.Index(body, `"delta":"OK"`)
			idxSeq16 := strings.Index(body, `"type":"response.completed"`)
			assert.True(t, idxSeq0 >= 0 && idxSeq4 > idxSeq0 && idxSeq7 > idxSeq4 && idxSeq8 > idxSeq7 && idxSeq9 > idxSeq8 && idxSeq11 > idxSeq9 && idxSeq16 > idxSeq11, "all buffered events must replay verbatim in original order")
		case <-time.After(5 * time.Second):
			t.Fatal("handler did not finish")
		}
	})

	t.Run("mode B suppresses premature SSE ping commit while waiting past blank placeholder", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		gin.SetMode(gin.TestMode)
		oldTimeout := constant.StreamingTimeout
		constant.StreamingTimeout = 30
		t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

		general := operation_setting.GetGeneralSetting()
		prevPingEnabled := general.PingIntervalEnabled
		prevPingSeconds := general.PingIntervalSeconds
		general.PingIntervalEnabled = true
		general.PingIntervalSeconds = 1
		t.Cleanup(func() {
			general.PingIntervalEnabled = prevPingEnabled
			general.PingIntervalSeconds = prevPingSeconds
		})

		pr, pw := io.Pipe()
		defer pw.Close()

		recorder := &syncedResponseRecorder{
			ResponseRecorder: httptest.NewRecorder(),
			pinged:           make(chan struct{}, 1),
		}
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		info := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			IsStream:        true,
			DisablePing:     false,
			RelayMode:       relayconstant.RelayModeResponses,
			RelayFormat:     types.RelayFormatOpenAIResponses,
			StartTime:       time.Now(),
			ChannelMeta: &relaycommon.ChannelMeta{
				ApiType: constant.APITypeOpenAI,
				ChannelSetting: dto.ChannelSettings{
					ResponsesStreamPreOutputRetryEnabled:            true,
					ResponsesStreamPreOutputRetryIgnoreBlankEnabled: true,
					ResponsesStreamPreOutputRetryKeywords:           []string{"Upstream service temporarily unavailable"},
				},
			},
		}
		info.FirstResponseTime = info.StartTime.Add(-time.Second)

		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       pr,
		}

		type result struct {
			usage *dto.Usage
			err   *types.NewAPIError
		}
		done := make(chan result, 1)
		go func() {
			u, err := OaiResponsesStreamHandler(c, info, resp)
			done <- result{usage: u, err: err}
		}()

		for _, ev := range kedayaPlaceholderPreludeEvents[:8] {
			_, err := io.WriteString(pw, "data: "+ev+"\n\n")
			require.NoError(t, err)
		}
		// Wait past one 1s ping interval while sending SSE keepalive comments.
		select {
		case <-recorder.pinged:
			t.Fatal("SSE ping must not commit headers prematurely when ignore-blank is enabled")
		case <-time.After(1300 * time.Millisecond):
		}
		_, err := io.WriteString(pw, ": keepalive\n\ndata: {\"type\":\"response.failed\",\"response\":{\"status\":\"failed\",\"error\":{\"type\":\"server_error\",\"message\":\"Upstream service temporarily unavailable\"}}}\n\n")
		require.NoError(t, err)
		require.NoError(t, pw.Close())

		select {
		case res := <-done:
			require.NotNil(t, res.err)
			assert.False(t, c.Writer.Written())
			assert.Empty(t, recorder.Body.String())
			assert.Equal(t, http.StatusServiceUnavailable, res.err.StatusCode)
			assert.True(t, types.IsForceRetryError(res.err))
			assert.False(t, info.HasSendResponse())
			assert.Zero(t, res.usage.TotalTokens)
		case <-time.After(5 * time.Second):
			t.Fatal("handler did not exit")
		}
	})
}

func TestOaiResponsesStreamPreOutputIgnoreBlank_GenericWhitespaceAndEdgeCases(t *testing.T) {
	service.InitTokenEncoders()
	t.Run("generic whitespace, zero-width, and null placeholders without sub2api marker retry on error", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		setting := dto.ChannelSettings{
			ResponsesStreamPreOutputRetryEnabled:            true,
			ResponsesStreamPreOutputRetryIgnoreBlankEnabled: true,
			ResponsesStreamPreOutputRetryKeywords:           []string{"Concurrency limit exceeded"},
		}
		c, recorder, info, usage, apiErr := runPreOutputResponsesStream(
			t,
			setting,
			nil,
			false,
			"",
			`{"type":"response.created","response":{"id":"resp_gen","status":"in_progress","output":[]}}`,
			`{"type":"response.output_item.added","item":{"id":"rs_1","type":"reasoning","summary":[]}}`,
			`{"type":"response.reasoning_summary_part.added","part":{"type":"summary_text","text":""}}`,
			`{"type":"response.reasoning_summary_text.delta","delta":"\u200b\ufeff"}`,
			`{"type":"response.reasoning_summary_text.done","text":"\u200b\ufeff"}`,
			`{"type":"response.reasoning_summary_part.done","part":{"type":"summary_text","text":"\u200b\ufeff"}}`,
			`{"type":"response.output_item.done","item":{"id":"rs_1","type":"reasoning","summary":[{"type":"summary_text","text":"\u200b\ufeff"}]}}`,
			`{"type":"response.output_item.added","item":{"id":"msg_1","type":"message","role":"assistant","content":[]}}`,
			`{"type":"response.content_part.added","part":{"type":"output_text","text":" "}}`,
			`{"type":"response.output_text.delta","delta":" \t\n\u0000\u200c\u200d\u2060"}`,
			`{"type":"response.output_text.done","text":" \t\n\u0000\u200c\u200d\u2060"}`,
			`{"type":"response.content_part.done","part":{"type":"output_text","text":" \t\n"}}`,
			`{"type":"response.output_item.done","item":{"id":"msg_1","type":"message","role":"assistant","content":[{"type":"output_text","text":" \t\n"}]}}`,
			`{"type":"response.metadata","headers":{"x-trace":"abc"}}`,
			`{"type":"error","error":{"type":"server_error","message":"Concurrency limit exceeded for account, please retry later"}}`,
		)

		require.NotNil(t, apiErr)
		assert.False(t, c.Writer.Written())
		assert.Empty(t, recorder.Body.String())
		assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
		assert.True(t, types.IsForceRetryError(apiErr))
		assert.False(t, info.HasSendResponse())
		assert.Zero(t, usage.TotalTokens)
	})

	t.Run("non-blank text, refusal, or tool call flushes immediately", func(t *testing.T) {
		tests := []struct {
			name  string
			event string
		}{
			{
				name:  "visible single-character text delta",
				event: `{"type":"response.output_text.delta","delta":"A"}`,
			},
			{
				name:  "refusal content part",
				event: `{"type":"response.content_part.added","part":{"type":"refusal","refusal":"cannot comply"}}`,
			},
			{
				name:  "function_call item",
				event: `{"type":"response.output_item.added","item":{"id":"fc_1","type":"function_call","name":"get_weather","arguments":""}}`,
			},
			{
				name:  "web_search_call item",
				event: `{"type":"response.output_item.added","item":{"id":"ws_1","type":"web_search_call","status":"in_progress"}}`,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				setupFirstTokenErrorTestDB(t)
				setting := dto.ChannelSettings{
					ResponsesStreamPreOutputRetryEnabled:            true,
					ResponsesStreamPreOutputRetryIgnoreBlankEnabled: true,
					ResponsesStreamPreOutputRetryKeywords:           []string{"rate limit"},
				}
				c, recorder, info, _, apiErr := runPreOutputResponsesStream(
					t,
					setting,
					nil,
					false,
					"",
					`{"type":"response.created","response":{"id":"resp_1","status":"in_progress"}}`,
					`{"type":"response.output_text.delta","delta":" "}`,
					tt.event,
					`{"type":"response.completed","response":{"id":"resp_1","status":"completed","usage":{"input_tokens":10,"output_tokens":3,"total_tokens":13}}}`,
				)
				require.Nil(t, apiErr)
				assert.True(t, c.Writer.Written())
				assert.True(t, info.HasSendResponse())
				assert.Contains(t, recorder.Body.String(), `"delta":" "`)
			})
		}
	})

	t.Run("legitimate whitespace-only completion without usage flushes and estimates 1 token without false first-token error", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		setting := dto.ChannelSettings{
			ResponsesStreamPreOutputRetryEnabled:            true,
			ResponsesStreamPreOutputRetryIgnoreBlankEnabled: true,
			ResponsesStreamPreOutputRetryKeywords:           []string{"rate limit"},
		}
		c, recorder, info, usage, apiErr := runPreOutputResponsesStream(
			t,
			setting,
			nil,
			true,
			"",
			`{"type":"response.created","response":{"id":"resp_ws","status":"in_progress"}}`,
			`{"type":"response.output_text.delta","delta":" "}`,
			`{"type":"response.output_text.done","text":" "}`,
			`{"type":"response.completed","response":{"id":"resp_ws","status":"completed"}}`,
		)

		require.Nil(t, apiErr)
		assert.True(t, c.Writer.Written())
		assert.True(t, info.HasSendResponse())
		assert.False(t, info.FirstTokenErrorHandled)
		assert.Contains(t, recorder.Body.String(), `"delta":" "`)
		assert.Contains(t, recorder.Body.String(), `"type":"response.completed"`)
		assert.Equal(t, 1, usage.CompletionTokens)
	})

	t.Run("post-commit 1 real token crash after ignored blank placeholder preserves FirstTokenErrorCorrection", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		setting := dto.ChannelSettings{
			ResponsesStreamPreOutputRetryEnabled:            true,
			ResponsesStreamPreOutputRetryIgnoreBlankEnabled: true,
			ResponsesStreamPreOutputRetryKeywords:           []string{"rate limit"},
		}
		events := append(append([]string(nil), kedayaPlaceholderPreludeEvents...),
			`{"type":"response.output_text.delta","delta":"A"}`,
			`{"type":"response.failed","response":{"status":"failed","error":{"message":"mid-stream crash"}}}`,
		)
		c, recorder, info, usage, apiErr := runPreOutputResponsesStream(t, setting, nil, false, "", events...)

		require.NotNil(t, apiErr)
		assert.True(t, c.Writer.Written())
		assert.Contains(t, recorder.Body.String(), `"delta":"A"`)
		assert.True(t, info.FirstTokenErrorHandled, "ignored placeholder space must not skew fallback token count past 1")
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.Zero(t, usage.TotalTokens)

		var ftCount int64
		require.NoError(t, model.DB.Model(&model.FirstTokenErrorLog{}).Count(&ftCount).Error)
		assert.Equal(t, int64(1), ftCount)
	})
}
