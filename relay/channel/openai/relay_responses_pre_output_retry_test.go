package openai

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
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
		name       string
		event      string
		wantStatus int
	}{
		{
			name:       "invalid_request_error maps to 400 without retry",
			event:      `{"type":"response.failed","response":{"status":"failed","error":{"type":"invalid_request_error","code":"context_length_exceeded","message":"context length exceeded"}}}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid_api_key maps to 401 rather than 400",
			event:      `{"type":"error","error":{"type":"authentication_error","code":"invalid_api_key","message":"incorrect api key"}}`,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "overloaded error not matching keywords maps to 503 without retry",
			event:      `{"type":"response.failed","response":{"status":"failed","error":{"type":"server_error","code":"overloaded","message":"engine overloaded"}}}`,
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:       "unknown stream error not matching keywords maps to 502 without retry",
			event:      `{"type":"response.failed","response":{"status":"failed","error":{"type":"custom_error","code":"weird_err","message":"something unexpected"}}}`,
			wantStatus: http.StatusBadGateway,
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
	t.Run("stream_prelude_enabled skips buffering and streams directly", func(t *testing.T) {
		setupFirstTokenErrorTestDB(t)
		setting := dto.ChannelSettings{
			StreamPreludeEnabled:                  true,
			ResponsesStreamPreOutputRetryEnabled:  true,
			ResponsesStreamPreOutputRetryKeywords: []string{"rate limit"},
		}
		c, recorder, info, _, apiErr := runPreOutputResponsesStream(
			t,
			setting,
			nil,
			false,
			"",
			`{"type":"response.created","response":{"id":"resp_1","status":"in_progress"}}`,
			`{"type":"response.failed","response":{"status":"failed","error":{"message":"Upstream rate limit exceeded"},"usage":{"input_tokens":10,"output_tokens":1}}}`,
		)
		require.NotNil(t, apiErr)
		assert.True(t, c.Writer.Written())
		assert.Contains(t, recorder.Body.String(), `"type":"response.created"`)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, info.FirstTokenErrorHandled)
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

		c, recorder, info, _, apiErr := runPreOutputResponsesStream(t, setting, nil, false, "", events...)
		require.NotNil(t, apiErr)
		assert.True(t, c.Writer.Written(), "overflowing event cap must commit and stream through")
		assert.Equal(t, 1, len(recorder.Header().Values("Content-Type")))
		assert.Contains(t, recorder.Body.String(), `"id":"resp_0"`)
		assert.Contains(t, recorder.Body.String(), fmt.Sprintf(`"id":"resp_%d"`, maxResponsesPreOutputBufferedEvents))
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, info.FirstTokenErrorHandled)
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

		c, recorder, info, _, apiErr := runPreOutputResponsesStream(t, setting, nil, false, "", e1, e2, e3)
		require.NotNil(t, apiErr)
		assert.True(t, c.Writer.Written())
		assert.Equal(t, "text/event-stream", recorder.Header().Get("Content-Type"))
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.True(t, info.FirstTokenErrorHandled)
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
