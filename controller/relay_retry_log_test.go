package controller

import (
	"net/http"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupCrossChannelRetryLogEnv(t *testing.T, retryTimes int, errorLogEnabled bool) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := setupChannelRetryRelayEnv(t)
	prevRetryTimes := common.RetryTimes
	prevErrorLogEnabled := constant.ErrorLogEnabled
	prevLogConsumeEnabled := common.LogConsumeEnabled
	common.RetryTimes = retryTimes
	constant.ErrorLogEnabled = errorLogEnabled
	common.LogConsumeEnabled = true
	t.Cleanup(func() {
		common.RetryTimes = prevRetryTimes
		constant.ErrorLogEnabled = prevErrorLogEnabled
		common.LogConsumeEnabled = prevLogConsumeEnabled
	})
	return db
}

func createCrossChannelAbility(t *testing.T, db *gorm.DB, channel *model.Channel) {
	t.Helper()
	require.NoError(t, db.Create(&model.Ability{
		Group:     channel.Group,
		Model:     channel.Models,
		ChannelId: channel.Id,
		Enabled:   true,
		Priority:  channel.Priority,
		Weight:    uint(channel.GetWeight()),
	}).Error)
}

func TestRelayCrossChannelRetrySucceedsHidesRetryErrorsFromUser(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 2, true)

	first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
	second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK)
	ch1 := createChannelRetryTestChannel(t, db, 21, constant.ChannelTypeOpenAI, first.server.URL, "", "")
	ch2 := createChannelRetryTestChannel(t, db, 22, constant.ChannelTypeOpenAI, second.server.URL, "", "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
	c.Set(common.RequestIdKey, "req-cross-ok")

	Relay(c, types.RelayFormatOpenAI)

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	assert.Len(t, first.requestBodies(), 1, "failed channel must not be retried again")
	assert.Len(t, second.requestBodies(), 1)
	assert.Equal(t, []string{"21", "22"}, c.GetStringSlice("use_channel"))

	adminLogs, adminTotal, err := model.GetAllLogs(model.LogTypeUnknown, 0, 0, "", "", "", 0, 20, 0, "", "req-cross-ok", "")
	require.NoError(t, err)
	assert.Equal(t, int64(2), adminTotal)
	require.Len(t, adminLogs, 2)

	retryLogs, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-cross-ok", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), retryTotal)
	require.Len(t, retryLogs, 1)
	assert.Equal(t, 21, retryLogs[0].ChannelId)
	assert.Equal(t, model.LogTypeRetry, retryLogs[0].Type)

	userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-cross-ok", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), userTotal)
	require.Len(t, userLogs, 1)
	assert.Equal(t, model.LogTypeConsume, userLogs[0].Type)
	assert.Equal(t, 22, userLogs[0].ChannelId)

	tokenLogs, err := model.GetLogByTokenId(1)
	require.NoError(t, err)
	require.Len(t, tokenLogs, 1)
	assert.Equal(t, model.LogTypeConsume, tokenLogs[0].Type)
}

func TestRelayCrossChannelRetryExhaustsBudgetShowsOnlyLastFailureToUser(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 1, true)

	first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
	second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusServiceUnavailable)
	ch1 := createChannelRetryTestChannel(t, db, 31, constant.ChannelTypeOpenAI, first.server.URL, "", "")
	ch2 := createChannelRetryTestChannel(t, db, 32, constant.ChannelTypeOpenAI, second.server.URL, "", "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
	c.Set(common.RequestIdKey, "req-budget-exhausted")

	Relay(c, types.RelayFormatOpenAI)

	require.Equal(t, http.StatusServiceUnavailable, recorder.Code, recorder.Body.String())
	assert.Len(t, first.requestBodies(), 1)
	assert.Len(t, second.requestBodies(), 1)

	adminAll, adminTotal, err := model.GetAllLogs(model.LogTypeUnknown, 0, 0, "", "", "", 0, 20, 0, "", "req-budget-exhausted", "")
	require.NoError(t, err)
	assert.Equal(t, int64(2), adminTotal)
	require.Len(t, adminAll, 2)

	adminErrors, errTotal, err := model.GetAllLogs(model.LogTypeError, 0, 0, "", "", "", 0, 20, 0, "", "req-budget-exhausted", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), errTotal)
	require.Len(t, adminErrors, 1)
	assert.Equal(t, 32, adminErrors[0].ChannelId)

	adminRetries, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-budget-exhausted", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), retryTotal)
	require.Len(t, adminRetries, 1)
	assert.Equal(t, 31, adminRetries[0].ChannelId)

	userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-budget-exhausted", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), userTotal)
	require.Len(t, userLogs, 1)
	assert.Equal(t, model.LogTypeError, userLogs[0].Type)
	assert.Equal(t, 32, userLogs[0].ChannelId)

	require.Eventually(t, func() bool {
		userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
		return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
	}, 5*time.Second, 10*time.Millisecond)
}

func TestRelayCrossChannelRetryExhaustsAllGroupChannelsReturnsNoChannelError(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 3, true)

	first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway, http.StatusBadGateway)
	second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusServiceUnavailable, http.StatusServiceUnavailable)
	ch1 := createChannelRetryTestChannel(t, db, 41, constant.ChannelTypeOpenAI, first.server.URL, "", "")
	ch2 := createChannelRetryTestChannel(t, db, 42, constant.ChannelTypeOpenAI, second.server.URL, "", "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
	c.Set(common.RequestIdKey, "req-group-exhausted")

	Relay(c, types.RelayFormatOpenAI)

	require.Equal(t, http.StatusInternalServerError, recorder.Code, recorder.Body.String())
	assert.Contains(t, recorder.Body.String(), "可用渠道不存在（retry）")
	assert.Len(t, first.requestBodies(), 1, "each channel in the group is tried at most once")
	assert.Len(t, second.requestBodies(), 1, "each channel in the group is tried at most once")
	assert.Equal(t, []string{"41", "42"}, c.GetStringSlice("use_channel"))

	adminRetries, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-group-exhausted", "")
	require.NoError(t, err)
	assert.Equal(t, int64(2), retryTotal)
	require.Len(t, adminRetries, 2)

	userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-group-exhausted", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), userTotal)
	require.Len(t, userLogs, 1)
	assert.Equal(t, model.LogTypeError, userLogs[0].Type)
	assert.Equal(t, 0, userLogs[0].ChannelId)
	assert.Contains(t, userLogs[0].Content, "可用渠道不存在（retry）")

	adminFinal, finalTotal, err := model.GetAllLogs(model.LogTypeError, 0, 0, "", "", "", 0, 20, 0, "", "req-group-exhausted", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), finalTotal)
	require.Len(t, adminFinal, 1)
	assert.Equal(t, []string{"41", "42"}, channelRetryAdminUseChannel(t, *adminFinal[0]))

	require.Eventually(t, func() bool {
		userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
		return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
	}, 5*time.Second, 10*time.Millisecond)
}

func TestRelayCrossChannelRetryRespectsErrorLogDisabled(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 1, false)

	first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
	second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusServiceUnavailable)
	ch1 := createChannelRetryTestChannel(t, db, 51, constant.ChannelTypeOpenAI, first.server.URL, "", "")
	ch2 := createChannelRetryTestChannel(t, db, 52, constant.ChannelTypeOpenAI, second.server.URL, "", "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
	c.Set(common.RequestIdKey, "req-errlog-off")

	Relay(c, types.RelayFormatOpenAI)

	require.Equal(t, http.StatusServiceUnavailable, recorder.Code, recorder.Body.String())
	adminLogs, total, err := model.GetAllLogs(model.LogTypeUnknown, 0, 0, "", "", "", 0, 20, 0, "", "req-errlog-off", "")
	require.NoError(t, err)
	assert.Equal(t, int64(0), total)
	assert.Empty(t, adminLogs)

	require.Eventually(t, func() bool {
		userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
		return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
	}, 5*time.Second, 10*time.Millisecond)
}

func TestRelayTaskCrossChannelRetryHidesRetryErrorsFromUser(t *testing.T) {
	t.Run("succeeds on second channel", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 2, true)
		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryVideoOK, http.StatusBadGateway)
		second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryVideoOK)
		ch1 := createChannelRetryTestChannel(t, db, 61, constant.ChannelTypeOpenAI, first.server.URL, "", "")
		ch2 := createChannelRetryTestChannel(t, db, 62, constant.ChannelTypeOpenAI, second.server.URL, "", "")
		createCrossChannelAbility(t, db, ch1)
		createCrossChannelAbility(t, db, ch2)

		c, recorder := newChannelRetryRelayContext(t, "/v1/videos", ch1, channelRetryVideoRequest)
		c.Set("relay_mode", relayconstant.RelayModeVideoSubmit)
		c.Set(common.RequestIdKey, "req-task-ok")

		RelayTask(c)

		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
		assert.Equal(t, []string{"61", "62"}, c.GetStringSlice("use_channel"))

		retryLogs, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-task-ok", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), retryTotal)
		require.Len(t, retryLogs, 1)
		assert.Equal(t, 61, retryLogs[0].ChannelId)

		userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-task-ok", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), userTotal)
		require.Len(t, userLogs, 1)
		assert.Equal(t, model.LogTypeConsume, userLogs[0].Type)
		assert.Equal(t, 62, userLogs[0].ChannelId)
	})

	t.Run("exhausts all group channels records final error for user", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 2, true)
		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryVideoOK, http.StatusBadGateway)
		ch1 := createChannelRetryTestChannel(t, db, 63, constant.ChannelTypeOpenAI, first.server.URL, "", "")
		createCrossChannelAbility(t, db, ch1)

		c, recorder := newChannelRetryRelayContext(t, "/v1/videos", ch1, channelRetryVideoRequest)
		c.Set("relay_mode", relayconstant.RelayModeVideoSubmit)
		c.Set(common.RequestIdKey, "req-task-exhausted")

		RelayTask(c)

		require.Equal(t, http.StatusInternalServerError, recorder.Code, recorder.Body.String())
		assert.Len(t, first.requestBodies(), 1)

		retryLogs, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-task-exhausted", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), retryTotal)
		require.Len(t, retryLogs, 1)
		assert.Equal(t, 63, retryLogs[0].ChannelId)

		userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-task-exhausted", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), userTotal)
		require.Len(t, userLogs, 1)
		assert.Equal(t, model.LogTypeError, userLogs[0].Type)
		assert.Equal(t, 0, userLogs[0].ChannelId)
		assert.Contains(t, userLogs[0].Content, "可用渠道不存在（retry）")

		require.Eventually(t, func() bool {
			userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
			return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
		}, 5*time.Second, 10*time.Millisecond)
	})
}

func TestRelaySameChannelRetrySuccessWritesNoRetryErrorLog(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 2, true)
	upstream := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusTooManyRequests)
	ch := createChannelRetryTestChannel(t, db, 71, constant.ChannelTypeOpenAI, upstream.server.URL, `{"retry_times":1,"retry_interval_ms":0}`, "")
	createCrossChannelAbility(t, db, ch)

	c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch, channelRetryChatRequest)
	c.Set(common.RequestIdKey, "req-same-channel-ok")

	Relay(c, types.RelayFormatOpenAI)

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	assert.Len(t, upstream.requestBodies(), 2)

	retryLogs, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-same-channel-ok", "")
	require.NoError(t, err)
	assert.Equal(t, int64(0), retryTotal)
	assert.Empty(t, retryLogs)

	userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-same-channel-ok", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), userTotal)
	require.Len(t, userLogs, 1)
	assert.Equal(t, model.LogTypeConsume, userLogs[0].Type)
}

func TestRelayMultiKeyFallbackRotatesKeysAndHidesRetryErrorFromUser(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 2, true)
	upstream := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
	priority := int64(0)
	weight := uint(1)
	baseURL := upstream.server.URL
	ch := &model.Channel{
		Id:       72,
		Type:     constant.ChannelTypeOpenAI,
		Key:      "sk-key-0\nsk-key-1",
		Name:     "multi-key-ch",
		Status:   common.ChannelStatusEnabled,
		Models:   channelRetryTestModel,
		Group:    "default",
		BaseURL:  &baseURL,
		Priority: &priority,
		Weight:   &weight,
		ChannelInfo: model.ChannelInfo{
			IsMultiKey:   true,
			MultiKeySize: 2,
			MultiKeyMode: constant.MultiKeyModePolling,
		},
	}
	require.NoError(t, db.Create(ch).Error)
	createCrossChannelAbility(t, db, ch)

	c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch, channelRetryChatRequest)
	c.Set(common.RequestIdKey, "req-multikey-ok")

	Relay(c, types.RelayFormatOpenAI)

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	assert.Len(t, upstream.requestBodies(), 2)
	assert.Equal(t, []string{"72", "72"}, c.GetStringSlice("use_channel"))

	retryLogs, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-multikey-ok", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), retryTotal)
	require.Len(t, retryLogs, 1)
	assert.Equal(t, 72, retryLogs[0].ChannelId)

	userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-multikey-ok", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), userTotal)
	require.Len(t, userLogs, 1)
	assert.Equal(t, model.LogTypeConsume, userLogs[0].Type)
}

func TestRelayFirstTokenErrorDoesNotWriteDuplicateErrorLogWhenErrorLogEnabled(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 1, true)
	prevFirstTokenLog := common.FirstTokenErrorLogEnabled
	common.FirstTokenErrorLogEnabled = false
	t.Cleanup(func() { common.FirstTokenErrorLogEnabled = prevFirstTokenLog })

	sseBody := "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"usage\":{\"input_tokens\":17000,\"output_tokens\":1,\"total_tokens\":17001}}}\n\n" +
		"data: {\"type\":\"response.failed\",\"response\":{\"status\":\"failed\",\"error\":{\"message\":\"after fake completed\"}}}\n\n"
	upstream := newScriptedUpstream(t, channelRetryContentTypeEvent, sseBody)
	ch := createChannelRetryTestChannel(t, db, 73, constant.ChannelTypeOpenAI, upstream.server.URL, "", "")
	createCrossChannelAbility(t, db, ch)

	c, _ := newChannelRetryRelayContext(t, "/v1/responses", ch, `{"model":"channel-retry-model","input":"hi","stream":true}`)
	c.Set(common.RequestIdKey, "req-first-token-err")

	Relay(c, types.RelayFormatOpenAIResponses)

	adminLogs, adminTotal, err := model.GetAllLogs(model.LogTypeError, 0, 0, "", "", "", 0, 20, 0, "", "req-first-token-err", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), adminTotal, "FirstTokenErrorHandled must not write a duplicate error log")
	require.Len(t, adminLogs, 1)

	userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-first-token-err", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), userTotal)
	require.Len(t, userLogs, 1)
	assert.Equal(t, model.LogTypeError, userLogs[0].Type)

	require.Eventually(t, func() bool {
		userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
		return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
	}, 5*time.Second, 10*time.Millisecond)
}

func TestRelayTaskPreConsumeInsufficientQuotaDoesNotRetryOrRecordChannelRetryLog(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 2, true)
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", 1).Update("quota", 0).Error)
	require.NoError(t, db.Model(&model.Token{}).Where("id = ?", 1).Update("remain_quota", 0).Error)

	first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryVideoOK)
	second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryVideoOK)
	ch1 := createChannelRetryTestChannel(t, db, 74, constant.ChannelTypeOpenAI, first.server.URL, "", "")
	ch2 := createChannelRetryTestChannel(t, db, 75, constant.ChannelTypeOpenAI, second.server.URL, "", "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/videos", ch1, channelRetryVideoRequest)
	c.Set("relay_mode", relayconstant.RelayModeVideoSubmit)
	c.Set(common.RequestIdKey, "req-task-no-quota")

	RelayTask(c)

	require.Equal(t, http.StatusForbidden, recorder.Code, recorder.Body.String())
	assert.Empty(t, first.requestBodies(), "insufficient quota must fail before calling upstream")
	assert.Empty(t, second.requestBodies(), "insufficient quota must not retry onto another channel")

	adminLogs, total, err := model.GetAllLogs(model.LogTypeUnknown, 0, 0, "", "", "", 0, 20, 0, "", "req-task-no-quota", "")
	require.NoError(t, err)
	assert.Equal(t, int64(0), total)
	assert.Empty(t, adminLogs)
}
