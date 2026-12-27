package controller

import (
	"context"
	"errors"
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
	"github.com/QuantumNous/new-api/pkg/channelmonitor"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/config"
	_ "github.com/QuantumNous/new-api/setting/perf_metrics_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestShouldSkipChannelMonitorSyntheticProbe(t *testing.T) {
	cases := []struct {
		name    string
		channel *model.Channel
		model   string
		skip    bool
	}{
		{name: "chat model", model: "gpt-5", skip: false},
		{name: "embedding by name", model: "text-embedding-3-large", skip: true},
		{name: "bge embedding", model: "bge-m3", skip: true},
		{name: "rerank", model: "jina-rerank-v2", skip: true},
		{name: "moka embeddings channel", channel: &model.Channel{Type: constant.ChannelTypeMokaAI}, model: "m3e-base", skip: true},
		{name: "seedream image", channel: &model.Channel{Type: constant.ChannelTypeVolcEngine}, model: "seedream-4", skip: true},
		{name: "kling video", channel: &model.Channel{Type: constant.ChannelTypeKling}, model: "kling-v1", skip: true},
		{name: "gemini chat still probes", model: "gemini-2.5-pro", skip: false},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.skip, shouldSkipChannelMonitorSyntheticProbe(testCase.channel, testCase.model))
		})
	}
}

func TestBuildTestRequestHonorsCheapMonitorProbeBudget(t *testing.T) {
	gemini := buildTestRequest("gemini-2.5-pro", "", nil, true, common.GetPointer(uint(16)))
	req, ok := gemini.(*dto.GeneralOpenAIRequest)
	require.True(t, ok)
	require.NotNil(t, req.MaxTokens)
	assert.Equal(t, uint(16), *req.MaxTokens)

	native := buildTestRequest("gemini-2.5-pro", string(constant.EndpointTypeGemini), nil, true, common.GetPointer(uint(16)))
	geminiReq, ok := native.(*dto.GeminiChatRequest)
	require.True(t, ok)
	require.NotNil(t, geminiReq.GenerationConfig.MaxOutputTokens)
	assert.Equal(t, uint(16), *geminiReq.GenerationConfig.MaxOutputTokens)

	unbounded := buildTestRequest("gemini-2.5-pro", "", nil, true, nil)
	defaultReq, ok := unbounded.(*dto.GeneralOpenAIRequest)
	require.True(t, ok)
	require.NotNil(t, defaultReq.MaxTokens)
	assert.Equal(t, uint(3000), *defaultReq.MaxTokens)

	responses := buildTestRequest("gpt-5-codex", "", nil, true, common.GetPointer(uint(16)))
	respReq, ok := responses.(*dto.OpenAIResponsesRequest)
	require.True(t, ok)
	require.NotNil(t, respReq.MaxOutputTokens)
	assert.Equal(t, uint(16), *respReq.MaxOutputTokens)
}

func TestChannelMonitorProbeResultFromTest(t *testing.T) {
	cases := []struct {
		name   string
		input  testResult
		expect channelMonitorProbeResult
	}{
		{
			name:   "successful probe preserves ttft",
			input:  testResult{ttftMs: 320},
			expect: channelMonitorProbeResult{success: true, ttftMs: 320},
		},
		{
			name: "400 response is ignored",
			input: testResult{
				localErr: errors.New("bad request"),
				newAPIError: types.NewErrorWithStatusCode(
					errors.New("bad request"),
					types.ErrorCodeBadResponseStatusCode,
					http.StatusBadRequest,
				),
			},
			expect: channelMonitorProbeResult{ignored: true},
		},
		{
			name: "522 response is ignored",
			input: testResult{
				localErr: errors.New("connection timed out"),
				newAPIError: types.NewErrorWithStatusCode(
					errors.New("connection timed out"),
					types.ErrorCodeBadResponseStatusCode,
					522,
				),
			},
			expect: channelMonitorProbeResult{ignored: true},
		},
		{
			name: "upstream 522 with mapped status code is ignored",
			input: testResult{
				localErr: errors.New("proxy connect 522"),
				newAPIError: types.NewErrorWithStatusCode(
					errors.New("proxy connect 522"),
					types.ErrorCodeDoRequestFailed,
					http.StatusInternalServerError,
					types.ErrOptionWithUpstreamStatusCode(522),
				),
			},
			expect: channelMonitorProbeResult{ignored: true},
		},
		{
			name: "502 response still counts as probe failure",
			input: testResult{
				localErr: errors.New("bad gateway"),
				newAPIError: types.NewErrorWithStatusCode(
					errors.New("bad gateway"),
					types.ErrorCodeBadResponseStatusCode,
					http.StatusBadGateway,
				),
			},
			expect: channelMonitorProbeResult{success: false, ignored: false},
		},
		{
			name: "401 response still counts as probe failure",
			input: testResult{
				localErr: errors.New("unauthorized"),
				newAPIError: types.NewErrorWithStatusCode(
					errors.New("unauthorized"),
					types.ErrorCodeBadResponseStatusCode,
					http.StatusUnauthorized,
				),
			},
			expect: channelMonitorProbeResult{success: false, ignored: false},
		},
		{
			name: "local error without api error counts as probe failure",
			input: testResult{
				localErr: errors.New("dial tcp timeout"),
			},
			expect: channelMonitorProbeResult{success: false, ignored: false},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expect, channelMonitorProbeResultFromTest(testCase.input))
		})
	}
}

func setupChannelMonitorProbeTestEnv(t *testing.T, monitorsJSON string, retryTimes int) *gorm.DB {
	t.Helper()
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(
		&model.Option{},
		&model.Log{},
		&model.Token{},
		&model.UserSubscription{},
		&model.ChannelMonitorBeat{},
		&model.ChannelMonitorStat{},
		&model.ChannelMonitorState{},
	))

	prevRetryTimes := common.RetryTimes
	prevMemoryCache := common.MemoryCacheEnabled
	prevAutoDisable := common.AutomaticDisableChannelEnabled
	prevRequestInterval := common.RequestInterval
	prevStreamingTimeout := constant.StreamingTimeout
	prevModelPrices := ratio_setting.ModelPrice2JSONString()
	savedConfigs := config.GlobalConfig.ExportAllConfigs()

	common.RetryTimes = retryTimes
	common.MemoryCacheEnabled = true
	common.AutomaticDisableChannelEnabled = false
	common.RequestInterval = 0
	constant.StreamingTimeout = 300
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"channel-retry-model":0.01}`))
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"channel_monitoring_setting.enabled":  "true",
		"channel_monitoring_setting.monitors": monitorsJSON,
		"perf_metrics_setting.enabled":        "false",
	}))
	channelmonitor.InvalidateStatusCache()

	t.Cleanup(func() {
		for _, monitor := range channelmonitor.Monitors() {
			_ = channelmonitor.ResetMonitorData(monitor.Id)
		}
		_ = db.Where("1 = 1").Delete(&model.Channel{}).Error
		_ = db.Where("1 = 1").Delete(&model.Ability{}).Error
		model.InitChannelCache()
		_ = config.GlobalConfig.LoadFromDB(savedConfigs)
		channelmonitor.InvalidateStatusCache()
		common.RetryTimes = prevRetryTimes
		common.MemoryCacheEnabled = prevMemoryCache
		common.AutomaticDisableChannelEnabled = prevAutoDisable
		common.RequestInterval = prevRequestInterval
		constant.StreamingTimeout = prevStreamingTimeout
		require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(prevModelPrices))
	})

	require.NoError(t, db.Create(&model.User{
		Id:       1,
		Username: "root",
		Role:     common.RoleRootUser,
		Status:   common.UserStatusEnabled,
		Group:    "default",
		Quota:    channelRetryTestQuota,
		Setting:  `{"accept_unset_model_ratio_model":true}`,
	}).Error)
	require.NoError(t, db.Create(&model.Token{
		Id:          1,
		UserId:      1,
		Key:         channelRetryTestTokenKey,
		Name:        "monitor-test-token",
		Status:      common.TokenStatusEnabled,
		RemainQuota: channelRetryTestQuota,
	}).Error)

	return db
}

func createMonitorTestChannel(t *testing.T, db *gorm.DB, id int, group string, priority int64, baseURL string, setting string, autoBan int) *model.Channel {
	t.Helper()
	weight := uint(1)
	ch := &model.Channel{
		Id:       id,
		Type:     constant.ChannelTypeOpenAI,
		Key:      fmt.Sprintf("sk-monitor-%d", id),
		Name:     fmt.Sprintf("monitor-ch-%d", id),
		Status:   common.ChannelStatusEnabled,
		Models:   channelRetryTestModel,
		Group:    group,
		BaseURL:  &baseURL,
		Priority: &priority,
		Weight:   &weight,
		AutoBan:  &autoBan,
	}
	if setting != "" {
		ch.Setting = &setting
	}
	require.NoError(t, db.Create(ch).Error)
	require.NoError(t, ch.AddAbilities(db))
	return ch
}

func TestRunChannelMonitorProbeTaskRetriesAcrossGroupChannels(t *testing.T) {
	monitorsJSON := `[{"id":"m-group","name":"Group","group":"default","model":"channel-retry-model","enabled":true}]`
	db := setupChannelMonitorProbeTestEnv(t, monitorsJSON, 2)
	common.AutomaticDisableChannelEnabled = true

	var firstPostCount int
	var secondPostCount int
	var mu sync.Mutex

	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			mu.Lock()
			firstPostCount++
			mu.Unlock()
			w.Header().Set("Content-Type", channelRetryContentTypeJSON)
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, channelRetryErrorBody)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(first.Close)

	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			mu.Lock()
			secondPostCount++
			mu.Unlock()
			w.Header().Set("Content-Type", channelRetryContentTypeEvent)
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, channelRetryChatSSE)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(second.Close)

	ch1 := createMonitorTestChannel(t, db, 201, "default", 10, first.URL, "", 1)
	ch2 := createMonitorTestChannel(t, db, 202, "default", 5, second.URL, "", 1)
	model.InitChannelCache()

	summary, err := runChannelMonitorProbeTask(context.Background(), nil)
	require.NoError(t, err)
	assert.Equal(t, 1, summary.Monitors)
	assert.Equal(t, 1, summary.Probed)
	assert.Equal(t, 0, summary.Failed)

	mu.Lock()
	assert.Equal(t, 1, firstPostCount, "highest-priority channel is attempted first")
	assert.Equal(t, 1, secondPostCount, "probe retries lower-priority backup channel in the same group")
	mu.Unlock()

	channelmonitor.InvalidateStatusCache()
	status, err := channelmonitor.Status()
	require.NoError(t, err)
	require.Len(t, status.Monitors, 1)
	assert.Equal(t, channelmonitor.MonitorStatusUp, status.Monitors[0].Status)
	require.Len(t, status.Monitors[0].Beats, 1)
	assert.Equal(t, int64(1), status.Monitors[0].Beats[0].RequestUp)
	assert.Equal(t, int64(0), status.Monitors[0].Beats[0].RequestDown)
	require.NotNil(t, status.Monitors[0].Beats[0].SuccessRate)
	assert.InDelta(t, 100.0, *status.Monitors[0].Beats[0].SuccessRate, 0.0001)

	// Synthetic probe must remain side-effect-free: no Auto-Ban and no consume/error logs.
	var reloaded model.Channel
	require.NoError(t, db.First(&reloaded, ch1.Id).Error)
	assert.Equal(t, common.ChannelStatusEnabled, reloaded.Status)
	var logCount int64
	require.NoError(t, db.Model(&model.Log{}).Count(&logCount).Error)
	assert.Zero(t, logCount)
	_ = ch2
}

func TestRunChannelMonitorProbeTaskRetriesMultiKeyChannel(t *testing.T) {
	monitorsJSON := `[{"id":"m-multikey","name":"MultiKey","group":"default","model":"channel-retry-model","enabled":true}]`
	db := setupChannelMonitorProbeTestEnv(t, monitorsJSON, 2)

	var seenAuth []string
	var mu sync.Mutex
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusOK)
			return
		}
		auth := r.Header.Get("Authorization")
		mu.Lock()
		seenAuth = append(seenAuth, auth)
		mu.Unlock()
		if auth == "Bearer sk-bad" {
			w.Header().Set("Content-Type", channelRetryContentTypeJSON)
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"message":"invalid api key","type":"invalid_request_error"}}`)
			return
		}
		w.Header().Set("Content-Type", channelRetryContentTypeEvent)
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, channelRetryChatSSE)
	}))
	t.Cleanup(upstream.Close)

	priority := int64(10)
	weight := uint(1)
	autoBan := 1
	ch := &model.Channel{
		Id:       211,
		Type:     constant.ChannelTypeOpenAI,
		Key:      "sk-bad\nsk-good",
		Name:     "multi-key-ch",
		Status:   common.ChannelStatusEnabled,
		Models:   channelRetryTestModel,
		Group:    "default",
		BaseURL:  &upstream.URL,
		Priority: &priority,
		Weight:   &weight,
		AutoBan:  &autoBan,
		ChannelInfo: model.ChannelInfo{
			IsMultiKey:           true,
			MultiKeySize:         2,
			MultiKeyMode:         constant.MultiKeyModePolling,
			MultiKeyPollingIndex: 0,
			MultiKeyStatusList: map[int]int{
				0: common.ChannelStatusEnabled,
				1: common.ChannelStatusEnabled,
			},
		},
	}
	require.NoError(t, db.Create(ch).Error)
	require.NoError(t, ch.AddAbilities(db))
	model.InitChannelCache()

	summary, err := runChannelMonitorProbeTask(context.Background(), nil)
	require.NoError(t, err)
	assert.Equal(t, 1, summary.Probed)
	assert.Equal(t, 0, summary.Failed)

	mu.Lock()
	assert.Equal(t, []string{"Bearer sk-bad", "Bearer sk-good"}, seenAuth)
	mu.Unlock()

	channelmonitor.InvalidateStatusCache()
	status, err := channelmonitor.Status()
	require.NoError(t, err)
	require.Len(t, status.Monitors, 1)
	assert.Equal(t, channelmonitor.MonitorStatusUp, status.Monitors[0].Status)
}

func TestRunChannelMonitorProbeTaskHonorsSameChannelRetry(t *testing.T) {
	monitorsJSON := `[{"id":"m-same-ch","name":"SameChannel","group":"default","model":"channel-retry-model","enabled":true}]`
	db := setupChannelMonitorProbeTestEnv(t, monitorsJSON, 0)

	var postAttempts int
	var mu sync.Mutex
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusOK)
			return
		}
		mu.Lock()
		postAttempts++
		attempt := postAttempts
		mu.Unlock()
		if attempt == 1 {
			w.Header().Set("Content-Type", channelRetryContentTypeJSON)
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, channelRetryErrorBody)
			return
		}
		w.Header().Set("Content-Type", channelRetryContentTypeEvent)
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, channelRetryChatSSE)
	}))
	t.Cleanup(upstream.Close)

	createMonitorTestChannel(t, db, 221, "default", 10, upstream.URL, `{"retry_times":1,"retry_interval_ms":0}`, 0)
	model.InitChannelCache()

	summary, err := runChannelMonitorProbeTask(context.Background(), nil)
	require.NoError(t, err)
	assert.Equal(t, 1, summary.Probed)
	assert.Equal(t, 0, summary.Failed)

	mu.Lock()
	assert.Equal(t, 2, postAttempts)
	mu.Unlock()

	channelmonitor.InvalidateStatusCache()
	status, err := channelmonitor.Status()
	require.NoError(t, err)
	require.Len(t, status.Monitors, 1)
	assert.Equal(t, channelmonitor.MonitorStatusUp, status.Monitors[0].Status)
}

func TestRunChannelMonitorProbeTaskMixedExcludedAndCountableFailures(t *testing.T) {
	cases := []struct {
		name           string
		firstStatus    int
		secondStatus   int
		wantSecondHits int
		wantFailed     int
		wantStatus     string
		wantBeats      int
	}{
		{
			name:           "retryable 522 retries backup channel and succeeds",
			firstStatus:    522,
			secondStatus:   http.StatusOK,
			wantSecondHits: 1,
			wantFailed:     0,
			wantStatus:     channelmonitor.MonitorStatusUp,
			wantBeats:      1,
		},
		{
			name:           "countable 502 followed by ignored 522 still counts as down",
			firstStatus:    http.StatusBadGateway,
			secondStatus:   522,
			wantSecondHits: 1,
			wantFailed:     1,
			wantStatus:     channelmonitor.MonitorStatusDown,
			wantBeats:      1,
		},
		{
			name:           "all attempts returning 522 are ignored",
			firstStatus:    522,
			secondStatus:   522,
			wantSecondHits: 1,
			wantFailed:     0,
			wantStatus:     channelmonitor.MonitorStatusUnknown,
			wantBeats:      0,
		},
		{
			name:           "non-retryable 400 stops immediately and is ignored",
			firstStatus:    http.StatusBadRequest,
			secondStatus:   http.StatusOK,
			wantSecondHits: 0,
			wantFailed:     0,
			wantStatus:     channelmonitor.MonitorStatusUnknown,
			wantBeats:      0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			monitorsJSON := `[{"id":"m-mixed","name":"Mixed","group":"default","model":"channel-retry-model","enabled":true}]`
			db := setupChannelMonitorProbeTestEnv(t, monitorsJSON, 2)

			var secondHits int
			var mu sync.Mutex
			makeUpstream := func(statusCode int, countPost *int) *httptest.Server {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method != http.MethodPost {
						w.WriteHeader(http.StatusOK)
						return
					}
					if countPost != nil {
						mu.Lock()
						*countPost++
						mu.Unlock()
					}
					if statusCode != http.StatusOK {
						w.Header().Set("Content-Type", channelRetryContentTypeJSON)
						w.WriteHeader(statusCode)
						_, _ = io.WriteString(w, channelRetryErrorBody)
						return
					}
					w.Header().Set("Content-Type", channelRetryContentTypeEvent)
					w.WriteHeader(http.StatusOK)
					_, _ = io.WriteString(w, channelRetryChatSSE)
				}))
				t.Cleanup(srv.Close)
				return srv
			}

			first := makeUpstream(tc.firstStatus, nil)
			second := makeUpstream(tc.secondStatus, &secondHits)

			createMonitorTestChannel(t, db, 231, "default", 10, first.URL, "", 0)
			createMonitorTestChannel(t, db, 232, "default", 5, second.URL, "", 0)
			model.InitChannelCache()

			summary, err := runChannelMonitorProbeTask(context.Background(), nil)
			require.NoError(t, err)
			assert.Equal(t, 1, summary.Probed)
			assert.Equal(t, tc.wantFailed, summary.Failed)

			mu.Lock()
			assert.Equal(t, tc.wantSecondHits, secondHits)
			mu.Unlock()

			channelmonitor.InvalidateStatusCache()
			status, err := channelmonitor.Status()
			require.NoError(t, err)
			require.Len(t, status.Monitors, 1)
			assert.Equal(t, tc.wantStatus, status.Monitors[0].Status)
			assert.Len(t, status.Monitors[0].Beats, tc.wantBeats)
		})
	}
}

func TestRunChannelMonitorProbeTaskSkipsActiveGroupWithoutProbingOrPinging(t *testing.T) {
	monitorsJSON := `[{"id":"m-active","name":"ActiveGroup","group":"default","model":"channel-retry-model","enabled":true}]`
	db := setupChannelMonitorProbeTestEnv(t, monitorsJSON, 2)

	// Mark monitor active in the current 5-minute window so synthetic probing is skipped.
	require.NoError(t, model.TouchChannelMonitorBeatTs("m-active", time.Now().Unix(), model.ChannelMonitorSourceUser))

	var requestHits int
	var mu sync.Mutex
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		requestHits++
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)

	createMonitorTestChannel(t, db, 241, "default", 10, upstream.URL, "", 0)
	model.InitChannelCache()

	summary, err := runChannelMonitorProbeTask(context.Background(), nil)
	require.NoError(t, err)
	assert.Equal(t, 0, summary.Probed, "active group must not trigger synthetic chat probes")
	assert.Equal(t, 0, summary.Failed)

	mu.Lock()
	assert.Zero(t, requestHits, "endpoint ping and synthetic probes must both be skipped for active groups")
	mu.Unlock()
}

func TestRelayStreamingRetryRecordsGroupSuccessWithWinningAttemptTtft(t *testing.T) {
	monitorsJSON := `[{"id":"m-relay","name":"RelayGroup","group":"default","model":"channel-retry-model","enabled":true}]`
	db := setupChannelMonitorProbeTestEnv(t, monitorsJSON, 2)

	const firstAttemptDelay = 180 * time.Millisecond
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(firstAttemptDelay)
		w.Header().Set("Content-Type", channelRetryContentTypeJSON)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, channelRetryErrorBody)
	}))
	t.Cleanup(first.Close)

	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", channelRetryContentTypeEvent)
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, channelRetryChatSSE)
	}))
	t.Cleanup(second.Close)

	ch1 := createMonitorTestChannel(t, db, 251, "default", 10, first.URL, "", 0)
	createMonitorTestChannel(t, db, 252, "default", 5, second.URL, "", 0)
	model.InitChannelCache()

	streamReq := `{"model":"channel-retry-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`
	c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, streamReq)

	Relay(c, types.RelayFormatOpenAI)

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	assert.Equal(t, []string{"251", "252"}, c.GetStringSlice("use_channel"))

	var beat channelmonitor.BeatView
	require.Eventually(t, func() bool {
		channelmonitor.InvalidateStatusCache()
		status, err := channelmonitor.Status()
		if err != nil || len(status.Monitors) != 1 || len(status.Monitors[0].Beats) != 1 {
			return false
		}
		beat = status.Monitors[0].Beats[0]
		return true
	}, 3*time.Second, 20*time.Millisecond)

	assert.Equal(t, model.ChannelMonitorStatusUp, beat.Status)
	assert.Equal(t, int64(1), beat.RequestTotal)
	assert.Equal(t, int64(1), beat.RequestUp)
	assert.Equal(t, int64(0), beat.RequestDown)
	assert.Less(t, beat.TtftMs, int(firstAttemptDelay.Milliseconds()),
		"winning-attempt TTFT must exclude the failed first channel's delay")
}

func TestChannelMonitoringAdminConfigAndCacheRateResetAPI(t *testing.T) {
	monitorsJSON := `[{"id":"m-api","name":"API Monitor","group":"default","model":"channel-retry-model","enabled":true}]`
	db := setupChannelMonitorProbeTestEnv(t, monitorsJSON, 0)
	prevOptionMap := common.OptionMap
	common.OptionMap = map[string]string{}
	t.Cleanup(func() {
		common.OptionMap = prevOptionMap
	})
	createMonitorTestChannel(t, db, 261, "default", 10, "http://127.0.0.1:1", "", 0)
	model.InitChannelCache()

	// PersistChannelMonitorSample meta updated.
	now := time.Now().Unix()
	bucketTs := now - (now % 300)
	require.NoError(t, model.PersistChannelMonitorSample(model.ChannelMonitorBeat{
		MonitorId:             "m-api",
		BucketTs:              bucketTs,
		Status:                model.ChannelMonitorStatusUp,
		RequestTotal:          4,
		RequestUp:             4,
		TtftSumMs:             800,
		TtftCount:             4,
		CacheInputTokens:      1000,
		CacheHitTokens:        800,
		CachedOnlyInputTokens: 1000,
		CachedOnlyHitTokens:   800,
	}, &model.ChannelMonitorStat{
		MonitorId:             "m-api",
		HourTs:                bucketTs - (bucketTs % 3600),
		Total:                 4,
		UpCount:               4,
		TtftSumMs:             800,
		TtftCount:             4,
		CacheInputTokens:      1000,
		CacheHitTokens:        800,
		CachedOnlyInputTokens: 1000,
		CachedOnlyHitTokens:   800,
	}, model.ChannelMonitorSampleMeta{
		FirstSampleTs:      now,
		LastSampleTs:       now,
		CacheFirstSampleTs: now,
		CacheLastSampleTs:  now,
	}))

	gin.SetMode(gin.TestMode)

	// Update global switches + per-monitor cache rate config.
	putBody := `{"show_cache_rate":true,"cache_rate_exclude_uncached":true,"monitors":[{"id":"m-api","name":"API Monitor","group":"default","model":"channel-retry-model","enabled":true,"cache_rate_scope":"period","cache_rate_period_hours":6,"cache_rate_offset":2.5}]}`
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/channel-monitoring/config", strings.NewReader(putBody))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("id", 1)
	UpdateChannelMonitoringConfig(c)

	require.Equal(t, http.StatusOK, rec.Code)
	var cfgResp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Data    struct {
			Enabled                  bool                     `json:"enabled"`
			ShowCacheRate            bool                     `json:"show_cache_rate"`
			CacheRateExcludeUncached bool                     `json:"cache_rate_exclude_uncached"`
			MaxCacheRatePeriodHours  int                      `json:"max_cache_rate_period_hours"`
			Monitors                 []channelmonitor.Monitor `json:"monitors"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &cfgResp))
	require.True(t, cfgResp.Success, cfgResp.Message)
	assert.True(t, cfgResp.Data.ShowCacheRate)
	assert.True(t, cfgResp.Data.CacheRateExcludeUncached)
	assert.Equal(t, 168, cfgResp.Data.MaxCacheRatePeriodHours)
	require.Len(t, cfgResp.Data.Monitors, 1)
	assert.Equal(t, channelmonitor.CacheRateScopePeriod, cfgResp.Data.Monitors[0].CacheRateScope)
	assert.Equal(t, 6, cfgResp.Data.Monitors[0].CacheRatePeriodHours)
	assert.InDelta(t, 2.5, cfgResp.Data.Monitors[0].CacheRateOffset, 0.0001)

	// Public status reflects adjusted cache rate (80% + 2.5% = 82.5%).
	channelmonitor.InvalidateStatusCache()
	status, err := channelmonitor.Status()
	require.NoError(t, err)
	require.Len(t, status.Monitors, 1)
	require.NotNil(t, status.Monitors[0].CacheRate)
	assert.InDelta(t, 82.5, *status.Monitors[0].CacheRate, 0.0001)

	// Reset cache rate only: cache_rate becomes nil while uptime stays 100%.
	resetRec := httptest.NewRecorder()
	rc, _ := gin.CreateTestContext(resetRec)
	rc.Request = httptest.NewRequest(http.MethodPost, "/api/channel-monitoring/m-api/reset-cache-rate", nil)
	rc.Params = gin.Params{{Key: "id", Value: "m-api"}}
	rc.Set("id", 1)
	ResetChannelMonitorCacheRate(rc)

	require.Equal(t, http.StatusOK, resetRec.Code)
	assert.Contains(t, resetRec.Body.String(), `"success":true`)

	status, err = channelmonitor.Status()
	require.NoError(t, err)
	require.Len(t, status.Monitors, 1)
	assert.Nil(t, status.Monitors[0].CacheRate)
	require.NotNil(t, status.Monitors[0].Uptime)
	assert.InDelta(t, 100.0, *status.Monitors[0].Uptime, 0.0001)
}

func TestRunChannelMonitorProbeTaskRespectsProbeIntervalAboveFiveMinutes(t *testing.T) {
	monitorsJSON := `[{"id":"m-long","name":"LongInterval","group":"default","model":"channel-retry-model","enabled":true}]`
	db := setupChannelMonitorProbeTestEnv(t, monitorsJSON, 0)

	// Raise probe interval above 300s (e.g. 900s) and mark last activity 6 minutes ago
	// (previous 5m bucket, so current 5m bucket is empty, yet elapsed < 900s).
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"channel_monitoring_setting.enabled":                "true",
		"channel_monitoring_setting.probe_interval_seconds": "900",
		"channel_monitoring_setting.monitors":               monitorsJSON,
	}))
	now := time.Now().Unix()
	require.NoError(t, model.TouchChannelMonitorBeatTs("m-long", now-360, model.ChannelMonitorSourceUser))

	var hits int
	var mu sync.Mutex
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	createMonitorTestChannel(t, db, 271, "default", 10, upstream.URL, "", 0)
	model.InitChannelCache()

	summary, err := runChannelMonitorProbeTask(context.Background(), nil)
	require.NoError(t, err)
	assert.Equal(t, 0, summary.Probed, "probe_interval_seconds > 300 must not be forced every 5 minutes")
	mu.Lock()
	assert.Zero(t, hits)
	mu.Unlock()
}
