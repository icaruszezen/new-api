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
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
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
	restoreRetrySetting := operation_setting.SetRetrySettingForTest(
		operation_setting.DefaultRetryFailureStatusCode,
		operation_setting.DefaultRetryFailureErrorMessage,
		nil,
	)
	common.RetryTimes = retryTimes
	constant.ErrorLogEnabled = errorLogEnabled
	common.LogConsumeEnabled = true
	t.Cleanup(func() {
		common.RetryTimes = prevRetryTimes
		constant.ErrorLogEnabled = prevErrorLogEnabled
		common.LogConsumeEnabled = prevLogConsumeEnabled
		restoreRetrySetting()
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

func TestRelayCrossChannelRetryExhaustsBudgetMasksErrorByDefault(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 1, true)

	first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
	second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusTooManyRequests)
	ch1 := createChannelRetryTestChannel(t, db, 31, constant.ChannelTypeOpenAI, first.server.URL, "", "")
	ch2 := createChannelRetryTestChannel(t, db, 32, constant.ChannelTypeOpenAI, second.server.URL, "", "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
	c.Set(common.RequestIdKey, "req-budget-exhausted")

	Relay(c, types.RelayFormatOpenAI)

	require.Equal(t, http.StatusServiceUnavailable, recorder.Code, recorder.Body.String())
	var resp struct {
		Error types.OpenAIError `json:"error"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &resp))
	assert.Contains(t, resp.Error.Message, operation_setting.DefaultRetryFailureErrorMessage)
	assert.Contains(t, resp.Error.Message, "req-budget-exhausted")
	assert.NotContains(t, resp.Error.Message, "upstream failed")
	assert.Equal(t, string(types.ErrorTypeServiceUnavailable), resp.Error.Type)
	assert.Equal(t, string(types.ErrorCodeServiceUnavailable), resp.Error.Code)

	assert.Len(t, first.requestBodies(), 1)
	assert.Len(t, second.requestBodies(), 1)

	adminAll, adminTotal, err := model.GetAllLogs(model.LogTypeUnknown, 0, 0, "", "", "", 0, 20, 0, "", "req-budget-exhausted", "")
	require.NoError(t, err)
	assert.Equal(t, int64(3), adminTotal)
	require.Len(t, adminAll, 3)

	adminErrors, errTotal, err := model.GetAllLogs(model.LogTypeError, 0, 0, "", "", "", 0, 20, 0, "", "req-budget-exhausted", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), errTotal)
	require.Len(t, adminErrors, 1)
	assert.Equal(t, 0, adminErrors[0].ChannelId)
	assert.Equal(t, "status_code=503, "+operation_setting.DefaultRetryFailureErrorMessage, adminErrors[0].Content)
	assert.Equal(t, []string{"31", "32"}, channelRetryAdminUseChannel(t, *adminErrors[0]))
	otherMap, err := common.StrToMap(adminErrors[0].Other)
	require.NoError(t, err)
	adminInfo, ok := otherMap["admin_info"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "retry_times_exhausted", adminInfo["retry_exhausted_reason"])
	assert.Equal(t, float64(http.StatusTooManyRequests), adminInfo["real_status_code"])

	adminRetries, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-budget-exhausted", "")
	require.NoError(t, err)
	assert.Equal(t, int64(2), retryTotal)
	require.Len(t, adminRetries, 2)

	userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-budget-exhausted", "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), userTotal)
	require.Len(t, userLogs, 1)
	assert.Equal(t, model.LogTypeError, userLogs[0].Type)
	assert.Equal(t, 0, userLogs[0].ChannelId)
	assert.Equal(t, "status_code=503, "+operation_setting.DefaultRetryFailureErrorMessage, userLogs[0].Content)
	userOther, err := common.StrToMap(userLogs[0].Other)
	require.NoError(t, err)
	assert.NotContains(t, userOther, "admin_info")

	require.Eventually(t, func() bool {
		userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
		return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
	}, 5*time.Second, 10*time.Millisecond)
}

func TestRelayCrossChannelRetryExhaustsAllGroupChannelsMasksErrorByDefault(t *testing.T) {
	db := setupCrossChannelRetryLogEnv(t, 3, true)

	first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway, http.StatusBadGateway)
	second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusTooManyRequests, http.StatusTooManyRequests)
	ch1 := createChannelRetryTestChannel(t, db, 41, constant.ChannelTypeOpenAI, first.server.URL, "", "")
	ch2 := createChannelRetryTestChannel(t, db, 42, constant.ChannelTypeOpenAI, second.server.URL, "", "")
	createCrossChannelAbility(t, db, ch1)
	createCrossChannelAbility(t, db, ch2)

	c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
	c.Set(common.RequestIdKey, "req-group-exhausted")

	Relay(c, types.RelayFormatOpenAI)

	require.Equal(t, http.StatusServiceUnavailable, recorder.Code, recorder.Body.String())
	assert.Contains(t, recorder.Body.String(), operation_setting.DefaultRetryFailureErrorMessage)
	assert.Contains(t, recorder.Body.String(), "req-group-exhausted")
	assert.NotContains(t, recorder.Body.String(), "可用渠道不存在（retry）")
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
	assert.Equal(t, "status_code=503, "+operation_setting.DefaultRetryFailureErrorMessage, userLogs[0].Content)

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

	t.Run("exhausts all group channels records masked final error for user", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 2, true)
		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryVideoOK, http.StatusBadGateway)
		ch1 := createChannelRetryTestChannel(t, db, 63, constant.ChannelTypeOpenAI, first.server.URL, "", "")
		createCrossChannelAbility(t, db, ch1)

		c, recorder := newChannelRetryRelayContext(t, "/v1/videos", ch1, channelRetryVideoRequest)
		c.Set("relay_mode", relayconstant.RelayModeVideoSubmit)
		c.Set(common.RequestIdKey, "req-task-exhausted")

		RelayTask(c)

		require.Equal(t, http.StatusServiceUnavailable, recorder.Code, recorder.Body.String())
		assert.Contains(t, recorder.Body.String(), `"code":"service_unavailable"`)
		assert.Contains(t, recorder.Body.String(), operation_setting.DefaultRetryFailureErrorMessage)
		assert.Contains(t, recorder.Body.String(), "req-task-exhausted")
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
		assert.Equal(t, "status_code=503, "+operation_setting.DefaultRetryFailureErrorMessage, userLogs[0].Content)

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

func waitForChannelRetryRefund(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.Eventually(t, func() bool {
		userQuota, tokenQuota := channelRetryUserAndTokenQuota(t, db)
		return userQuota == channelRetryTestQuota && tokenQuota == channelRetryTestQuota
	}, 5*time.Second, 10*time.Millisecond)
}

func createChannelRetryTestChannelInGroup(t *testing.T, db *gorm.DB, id int, group string, baseURL string) *model.Channel {
	t.Helper()
	ch := createChannelRetryTestChannel(t, db, id, constant.ChannelTypeOpenAI, baseURL, "", "")
	if group != ch.Group {
		ch.Group = group
		require.NoError(t, db.Model(ch).Update("group", group).Error)
	}
	createCrossChannelAbility(t, db, ch)
	return ch
}

func TestRelayRetryFailureCustomStatusAndMessagePreservedAcrossProtocols(t *testing.T) {
	customMsg := "Upstream connection refused temporarily, please retry later."

	t.Run("OpenAI format custom 429 and message containing network phrase", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 1, true)
		restore := operation_setting.SetRetrySettingForTest(http.StatusTooManyRequests, customMsg, nil)
		t.Cleanup(restore)

		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
		second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusInternalServerError)
		ch1 := createChannelRetryTestChannelInGroup(t, db, 81, "default", first.server.URL)
		_ = createChannelRetryTestChannelInGroup(t, db, 82, "default", second.server.URL)

		c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
		c.Set(common.RequestIdKey, "req-custom-openai")

		Relay(c, types.RelayFormatOpenAI)

		require.Equal(t, http.StatusTooManyRequests, recorder.Code, recorder.Body.String())
		var resp struct {
			Error types.OpenAIError `json:"error"`
		}
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &resp))
		assert.Equal(t, common.MessageWithRequestId(customMsg, "req-custom-openai"), resp.Error.Message)
		assert.Equal(t, string(types.ErrorTypeServiceUnavailable), resp.Error.Type)
		assert.Equal(t, string(types.ErrorCodeServiceUnavailable), resp.Error.Code)

		userLogs, total, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-custom-openai", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		require.Len(t, userLogs, 1)
		assert.Equal(t, "status_code=429, "+customMsg, userLogs[0].Content)
		waitForChannelRetryRefund(t, db)
	})

	t.Run("Claude format wraps service_unavailable error", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 1, true)
		restore := operation_setting.SetRetrySettingForTest(http.StatusServiceUnavailable, customMsg, nil)
		t.Cleanup(restore)

		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
		second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
		ch1 := createChannelRetryTestChannelInGroup(t, db, 83, "default", first.server.URL)
		_ = createChannelRetryTestChannelInGroup(t, db, 84, "default", second.server.URL)

		claudeReq := `{"model":"channel-retry-model","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`
		c, recorder := newChannelRetryRelayContext(t, "/v1/messages", ch1, claudeReq)
		c.Set(common.RequestIdKey, "req-custom-claude")

		Relay(c, types.RelayFormatClaude)

		require.Equal(t, http.StatusServiceUnavailable, recorder.Code, recorder.Body.String())
		var resp struct {
			Type  string            `json:"type"`
			Error types.ClaudeError `json:"error"`
		}
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &resp))
		assert.Equal(t, "error", resp.Type)
		assert.Equal(t, string(types.ErrorTypeServiceUnavailable), resp.Error.Type)
		assert.Equal(t, common.MessageWithRequestId(customMsg, "req-custom-claude"), resp.Error.Message)
		waitForChannelRetryRefund(t, db)
	})

	t.Run("RelayTask preserves custom 429 and custom message without Chinese saturation override", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 1, true)
		restore := operation_setting.SetRetrySettingForTest(http.StatusTooManyRequests, customMsg, nil)
		t.Cleanup(restore)

		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryVideoOK, http.StatusBadGateway)
		second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryVideoOK, http.StatusBadGateway)
		ch1 := createChannelRetryTestChannelInGroup(t, db, 85, "default", first.server.URL)
		_ = createChannelRetryTestChannelInGroup(t, db, 86, "default", second.server.URL)

		c, recorder := newChannelRetryRelayContext(t, "/v1/videos", ch1, channelRetryVideoRequest)
		c.Set("relay_mode", relayconstant.RelayModeVideoSubmit)
		c.Set(common.RequestIdKey, "req-custom-task")

		RelayTask(c)

		require.Equal(t, http.StatusTooManyRequests, recorder.Code, recorder.Body.String())
		var resp struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &resp))
		assert.Equal(t, string(types.ErrorCodeServiceUnavailable), resp.Code)
		assert.Equal(t, common.MessageWithRequestId(customMsg, "req-custom-task"), resp.Message)
		waitForChannelRetryRefund(t, db)
	})

	t.Run("custom message matching networkDiagnostic regex is preserved verbatim in HTTP response and logs", func(t *testing.T) {
		diagMsg := "Upstream connection failed (dial tcp timeout), please retry shortly."
		for _, tc := range []struct {
			name   string
			path   string
			body   string
			format types.RelayFormat
			isTask bool
			reqID  string
			okBody string
			chBase int
		}{
			{
				name:   "OpenAI",
				path:   "/v1/chat/completions",
				body:   channelRetryChatRequest,
				format: types.RelayFormatOpenAI,
				reqID:  "req-diag-openai",
				okBody: channelRetryChatOK,
				chBase: 181,
			},
			{
				name:   "Claude",
				path:   "/v1/messages",
				body:   `{"model":"channel-retry-model","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`,
				format: types.RelayFormatClaude,
				reqID:  "req-diag-claude",
				okBody: channelRetryChatOK,
				chBase: 183,
			},
			{
				name:   "RelayTask",
				path:   "/v1/videos",
				body:   channelRetryVideoRequest,
				isTask: true,
				reqID:  "req-diag-task",
				okBody: channelRetryVideoOK,
				chBase: 185,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				db := setupCrossChannelRetryLogEnv(t, 1, true)
				restore := operation_setting.SetRetrySettingForTest(http.StatusBadGateway, diagMsg, nil)
				t.Cleanup(restore)

				first := newScriptedUpstream(t, channelRetryContentTypeJSON, tc.okBody, http.StatusBadGateway)
				second := newScriptedUpstream(t, channelRetryContentTypeJSON, tc.okBody, http.StatusTooManyRequests)
				ch1 := createChannelRetryTestChannelInGroup(t, db, tc.chBase, "default", first.server.URL)
				_ = createChannelRetryTestChannelInGroup(t, db, tc.chBase+1, "default", second.server.URL)

				c, recorder := newChannelRetryRelayContext(t, tc.path, ch1, tc.body)
				if tc.isTask {
					c.Set("relay_mode", relayconstant.RelayModeVideoSubmit)
				}
				c.Set(common.RequestIdKey, tc.reqID)

				if tc.isTask {
					RelayTask(c)
				} else {
					Relay(c, tc.format)
				}

				require.Equal(t, http.StatusBadGateway, recorder.Code, recorder.Body.String())
				wantRespMsg := diagMsg + " (request id: " + tc.reqID + ")"
				assert.Contains(t, recorder.Body.String(), wantRespMsg)
				assert.NotContains(t, recorder.Body.String(), "Network connection failed or server not responding")

				wantLogContent := "status_code=502, " + diagMsg
				adminErrs, errTotal, err := model.GetAllLogs(model.LogTypeError, 0, 0, "", "", "", 0, 20, 0, "", tc.reqID, "")
				require.NoError(t, err)
				require.Equal(t, int64(1), errTotal)
				require.Len(t, adminErrs, 1)
				assert.Equal(t, wantLogContent, adminErrs[0].Content)

				userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", tc.reqID, "")
				require.NoError(t, err)
				require.Equal(t, int64(1), userTotal)
				require.Len(t, userLogs, 1)
				assert.Equal(t, wantLogContent, userLogs[0].Content)

				tokenLogs, err := model.GetLogByTokenId(1)
				require.NoError(t, err)
				require.Len(t, tokenLogs, 1)
				assert.Equal(t, wantLogContent, tokenLogs[0].Content)

				waitForChannelRetryRefund(t, db)
			})
		}
	})
}

func TestRelayRetryFailurePerGroupRealErrorPolicy(t *testing.T) {
	t.Run("configured group receives last channel real error on group exhaustion", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 3, true)
		restore := operation_setting.SetRetrySettingForTest(
			operation_setting.DefaultRetryFailureStatusCode,
			operation_setting.DefaultRetryFailureErrorMessage,
			[]string{"vip"},
		)
		t.Cleanup(restore)

		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusTooManyRequests)
		second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
		ch1 := createChannelRetryTestChannelInGroup(t, db, 91, "vip", first.server.URL)
		_ = createChannelRetryTestChannelInGroup(t, db, 92, "vip", second.server.URL)

		c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
		common.SetContextKey(c, constant.ContextKeyTokenGroup, "vip")
		common.SetContextKey(c, constant.ContextKeyUsingGroup, "vip")
		c.Set(common.RequestIdKey, "req-vip-exhausted")

		Relay(c, types.RelayFormatOpenAI)

		require.Equal(t, http.StatusBadGateway, recorder.Code, recorder.Body.String())
		assert.NotContains(t, recorder.Body.String(), "可用渠道不存在（retry）")
		assert.NotContains(t, recorder.Body.String(), operation_setting.DefaultRetryFailureErrorMessage)

		adminRetries, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-vip-exhausted", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), retryTotal, "last failed channel must not be duplicated in LogTypeRetry")
		require.Len(t, adminRetries, 1)
		assert.Equal(t, 91, adminRetries[0].ChannelId)

		adminErrors, errTotal, err := model.GetAllLogs(model.LogTypeError, 0, 0, "", "", "", 0, 20, 0, "", "req-vip-exhausted", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), errTotal)
		require.Len(t, adminErrors, 1)
		assert.Equal(t, 92, adminErrors[0].ChannelId)

		userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-vip-exhausted", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), userTotal)
		require.Len(t, userLogs, 1)
		assert.Equal(t, model.LogTypeError, userLogs[0].Type)
		assert.Equal(t, 92, userLogs[0].ChannelId)
		assert.Contains(t, userLogs[0].Content, "status_code=502")
		waitForChannelRetryRefund(t, db)
	})

	t.Run("configured group task receives last channel real error without duplicate retry log on group exhaustion", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 3, true)
		restore := operation_setting.SetRetrySettingForTest(
			operation_setting.DefaultRetryFailureStatusCode,
			operation_setting.DefaultRetryFailureErrorMessage,
			[]string{"vip"},
		)
		t.Cleanup(restore)

		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryVideoOK, http.StatusTooManyRequests)
		second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryVideoOK, http.StatusBadGateway)
		ch1 := createChannelRetryTestChannelInGroup(t, db, 191, "vip", first.server.URL)
		_ = createChannelRetryTestChannelInGroup(t, db, 192, "vip", second.server.URL)

		c, recorder := newChannelRetryRelayContext(t, "/v1/videos", ch1, channelRetryVideoRequest)
		c.Set("relay_mode", relayconstant.RelayModeVideoSubmit)
		common.SetContextKey(c, constant.ContextKeyTokenGroup, "vip")
		common.SetContextKey(c, constant.ContextKeyUsingGroup, "vip")
		c.Set(common.RequestIdKey, "req-vip-task-exhausted")

		RelayTask(c)

		require.Equal(t, http.StatusBadGateway, recorder.Code, recorder.Body.String())
		assert.NotContains(t, recorder.Body.String(), operation_setting.DefaultRetryFailureErrorMessage)

		adminRetries, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-vip-task-exhausted", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), retryTotal, "last failed task channel must not be duplicated in LogTypeRetry")
		require.Len(t, adminRetries, 1)
		assert.Equal(t, 191, adminRetries[0].ChannelId)

		userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-vip-task-exhausted", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), userTotal)
		require.Len(t, userLogs, 1)
		assert.Equal(t, model.LogTypeError, userLogs[0].Type)
		assert.Equal(t, 192, userLogs[0].ChannelId)
		assert.Contains(t, userLogs[0].Content, "status_code=502")
		waitForChannelRetryRefund(t, db)
	})

	t.Run("configured group receives last channel real error on budget exhaustion", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 1, true)
		restore := operation_setting.SetRetrySettingForTest(
			operation_setting.DefaultRetryFailureStatusCode,
			operation_setting.DefaultRetryFailureErrorMessage,
			[]string{"vip"},
		)
		t.Cleanup(restore)

		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusTooManyRequests)
		second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
		ch1 := createChannelRetryTestChannelInGroup(t, db, 93, "vip", first.server.URL)
		_ = createChannelRetryTestChannelInGroup(t, db, 94, "vip", second.server.URL)

		c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
		common.SetContextKey(c, constant.ContextKeyTokenGroup, "vip")
		common.SetContextKey(c, constant.ContextKeyUsingGroup, "vip")
		c.Set(common.RequestIdKey, "req-vip-budget")

		Relay(c, types.RelayFormatOpenAI)

		require.Equal(t, http.StatusBadGateway, recorder.Code, recorder.Body.String())

		adminRetries, retryTotal, err := model.GetAllLogs(model.LogTypeRetry, 0, 0, "", "", "", 0, 20, 0, "", "req-vip-budget", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), retryTotal)
		require.Len(t, adminRetries, 1)
		assert.Equal(t, 93, adminRetries[0].ChannelId)

		userLogs, userTotal, err := model.GetUserLogs(1, model.LogTypeUnknown, 0, 0, "", "", 0, 20, "", "req-vip-budget", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), userTotal)
		require.Len(t, userLogs, 1)
		assert.Equal(t, 94, userLogs[0].ChannelId)
		assert.Contains(t, userLogs[0].Content, "status_code=502")
		waitForChannelRetryRefund(t, db)
	})

	t.Run("unconfigured group stays masked while vip is configured", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 1, true)
		restore := operation_setting.SetRetrySettingForTest(
			operation_setting.DefaultRetryFailureStatusCode,
			operation_setting.DefaultRetryFailureErrorMessage,
			[]string{"vip"},
		)
		t.Cleanup(restore)

		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
		second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
		ch1 := createChannelRetryTestChannelInGroup(t, db, 95, "default", first.server.URL)
		_ = createChannelRetryTestChannelInGroup(t, db, 96, "default", second.server.URL)

		c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
		c.Set(common.RequestIdKey, "req-default-masked")

		Relay(c, types.RelayFormatOpenAI)

		require.Equal(t, http.StatusServiceUnavailable, recorder.Code, recorder.Body.String())
		assert.Contains(t, recorder.Body.String(), operation_setting.DefaultRetryFailureErrorMessage)
		waitForChannelRetryRefund(t, db)
	})
}

func TestRelayRetryFailureAutoGroupRealErrorMatching(t *testing.T) {
	prevUsableGroups := setting.UserUsableGroups2JSONString()
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"default","vip":"vip","svip":"svip","auto":"auto"}`))
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(prevUsableGroups))
	})

	t.Run("auto listed in real_error_groups returns last channel real error", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 2, true)
		restore := operation_setting.SetRetrySettingForTest(
			operation_setting.DefaultRetryFailureStatusCode,
			operation_setting.DefaultRetryFailureErrorMessage,
			[]string{"auto"},
		)
		t.Cleanup(restore)

		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusTooManyRequests)
		second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
		ch1 := createChannelRetryTestChannelInGroup(t, db, 101, "vip", first.server.URL)
		_ = createChannelRetryTestChannelInGroup(t, db, 102, "svip", second.server.URL)

		c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
		common.SetContextKey(c, constant.ContextKeyTokenGroup, "auto")
		common.SetContextKey(c, constant.ContextKeyUsingGroup, "auto")
		common.SetContextKey(c, constant.ContextKeyAutoGroup, "vip")
		common.SetContextKey(c, constant.ContextKeyAutoGroupIndex, 0)
		common.SetContextKey(c, constant.ContextKeyTokenAutoGroups, []string{"vip", "svip"})
		common.SetContextKey(c, constant.ContextKeyTokenCrossGroupRetry, true)
		c.Set(common.RequestIdKey, "req-auto-self")

		Relay(c, types.RelayFormatOpenAI)

		require.Equal(t, http.StatusBadGateway, recorder.Code, recorder.Body.String())
		assert.NotContains(t, recorder.Body.String(), operation_setting.DefaultRetryFailureErrorMessage)
		assert.Equal(t, []string{"101", "102"}, c.GetStringSlice("use_channel"))
		waitForChannelRetryRefund(t, db)
	})

	t.Run("final auto sub-group in real_error_groups returns real error", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 2, true)
		restore := operation_setting.SetRetrySettingForTest(
			operation_setting.DefaultRetryFailureStatusCode,
			operation_setting.DefaultRetryFailureErrorMessage,
			[]string{"svip"},
		)
		t.Cleanup(restore)

		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusTooManyRequests)
		second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
		ch1 := createChannelRetryTestChannelInGroup(t, db, 103, "vip", first.server.URL)
		_ = createChannelRetryTestChannelInGroup(t, db, 104, "svip", second.server.URL)

		c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
		common.SetContextKey(c, constant.ContextKeyTokenGroup, "auto")
		common.SetContextKey(c, constant.ContextKeyUsingGroup, "auto")
		common.SetContextKey(c, constant.ContextKeyAutoGroup, "vip")
		common.SetContextKey(c, constant.ContextKeyAutoGroupIndex, 0)
		common.SetContextKey(c, constant.ContextKeyTokenAutoGroups, []string{"vip", "svip"})
		common.SetContextKey(c, constant.ContextKeyTokenCrossGroupRetry, true)
		c.Set(common.RequestIdKey, "req-auto-subgroup-hit")

		Relay(c, types.RelayFormatOpenAI)

		require.Equal(t, http.StatusBadGateway, recorder.Code, recorder.Body.String())
		assert.NotContains(t, recorder.Body.String(), operation_setting.DefaultRetryFailureErrorMessage)
		assert.Equal(t, []string{"103", "104"}, c.GetStringSlice("use_channel"))
		waitForChannelRetryRefund(t, db)
	})

	t.Run("unmatched auto sub-group returns masked 503", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 2, true)
		restore := operation_setting.SetRetrySettingForTest(
			operation_setting.DefaultRetryFailureStatusCode,
			operation_setting.DefaultRetryFailureErrorMessage,
			[]string{"other"},
		)
		t.Cleanup(restore)

		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusTooManyRequests)
		second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
		ch1 := createChannelRetryTestChannelInGroup(t, db, 105, "vip", first.server.URL)
		_ = createChannelRetryTestChannelInGroup(t, db, 106, "svip", second.server.URL)

		c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
		common.SetContextKey(c, constant.ContextKeyTokenGroup, "auto")
		common.SetContextKey(c, constant.ContextKeyUsingGroup, "auto")
		common.SetContextKey(c, constant.ContextKeyAutoGroup, "vip")
		common.SetContextKey(c, constant.ContextKeyAutoGroupIndex, 0)
		common.SetContextKey(c, constant.ContextKeyTokenAutoGroups, []string{"vip", "svip"})
		common.SetContextKey(c, constant.ContextKeyTokenCrossGroupRetry, true)
		c.Set(common.RequestIdKey, "req-auto-subgroup-miss")

		Relay(c, types.RelayFormatOpenAI)

		require.Equal(t, http.StatusServiceUnavailable, recorder.Code, recorder.Body.String())
		assert.Contains(t, recorder.Body.String(), operation_setting.DefaultRetryFailureErrorMessage)
		assert.Equal(t, []string{"105", "106"}, c.GetStringSlice("use_channel"))
		waitForChannelRetryRefund(t, db)
	})
}

func TestRelayNonRetryFailurePreservesRealErrorEvenWhenMaskedByDefault(t *testing.T) {
	t.Run("first attempt 400 does not trigger cross-channel retry and preserves 400", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 2, true)
		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadRequest)
		second := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK)
		ch1 := createChannelRetryTestChannelInGroup(t, db, 111, "default", first.server.URL)
		_ = createChannelRetryTestChannelInGroup(t, db, 112, "default", second.server.URL)

		c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
		c.Set(common.RequestIdKey, "req-non-retry-400")

		Relay(c, types.RelayFormatOpenAI)

		require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
		assert.Empty(t, second.requestBodies())
		assert.NotContains(t, recorder.Body.String(), operation_setting.DefaultRetryFailureErrorMessage)
		waitForChannelRetryRefund(t, db)
	})

	t.Run("RetryTimes 0 does not mask single attempt upstream 502", func(t *testing.T) {
		db := setupCrossChannelRetryLogEnv(t, 0, true)
		first := newScriptedUpstream(t, channelRetryContentTypeJSON, channelRetryChatOK, http.StatusBadGateway)
		ch1 := createChannelRetryTestChannelInGroup(t, db, 113, "default", first.server.URL)

		c, recorder := newChannelRetryRelayContext(t, "/v1/chat/completions", ch1, channelRetryChatRequest)
		c.Set(common.RequestIdKey, "req-retry-zero")

		Relay(c, types.RelayFormatOpenAI)

		require.Equal(t, http.StatusBadGateway, recorder.Code, recorder.Body.String())
		assert.NotContains(t, recorder.Body.String(), operation_setting.DefaultRetryFailureErrorMessage)
		waitForChannelRetryRefund(t, db)
	})
}
