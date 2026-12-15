package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCacheGetRandomSatisfiedChannelExcludesFailedChannels(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default","vip":"VIP","empty":"Empty"}`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":1,"empty":1}`))

	const modelName = "retry-exclude-model"
	const requestPath = "/v1/chat/completions"
	for _, spec := range []struct {
		id       int
		priority int64
		group    string
	}{
		{1, 10, "vip"},
		{2, 10, "default"},
		{3, 5, "default"},
	} {
		channel := model.Channel{
			Id:       spec.id,
			Name:     fmt.Sprintf("ch-%d", spec.id),
			Type:     constant.ChannelTypeOpenAI,
			Key:      "test-key",
			Status:   common.ChannelStatusEnabled,
			Models:   modelName,
			Group:    spec.group,
			Priority: common.GetPointer(spec.priority),
			Weight:   common.GetPointer(uint(1)),
		}
		require.NoError(t, db.Create(&channel).Error)
		require.NoError(t, channel.AddAbilities(db))
	}
	gin.SetMode(gin.TestMode)
	model.InitChannelCache()

	t.Run("auto cross-group switches immediately when current group channels are exhausted", func(t *testing.T) {
		common.RetryTimes = 3
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodPost, requestPath, nil)
		common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
		common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"vip", "default"})
		common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)

		param := &RetryParam{
			Ctx:         ctx,
			TokenGroup:  "auto",
			ModelName:   modelName,
			RequestPath: requestPath,
			Retry:       common.GetPointer(0),
		}

		// Initial attempt selects vip/ch1.
		ch, group, err := CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		require.NotNil(t, ch)
		assert.Equal(t, 1, ch.Id)
		assert.Equal(t, "vip", group)

		// Ch1 fails: vip has no remaining channels, so cross-group immediately moves to default/ch2.
		param.RecordFailedChannel(1, false, 0)
		param.IncreaseRetry()
		ch, group, err = CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		require.NotNil(t, ch)
		assert.Equal(t, 2, ch.Id)
		assert.Equal(t, "default", group)

		// Ch2 fails: next retry selects default/ch3.
		param.RecordFailedChannel(2, false, 0)
		param.IncreaseRetry()
		ch, group, err = CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		require.NotNil(t, ch)
		assert.Equal(t, 3, ch.Id)
		assert.Equal(t, "default", group)

		// Ch3 fails: all groups exhausted -> returns nil.
		param.RecordFailedChannel(3, false, 0)
		param.IncreaseRetry()
		ch, _, err = CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		assert.Nil(t, ch)
	})

	t.Run("auto without cross-group does not spill into next group when committed group is exhausted", func(t *testing.T) {
		common.RetryTimes = 3
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodPost, requestPath, nil)
		common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
		common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"vip", "default"})
		common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, false)

		param := &RetryParam{
			Ctx:         ctx,
			TokenGroup:  "auto",
			ModelName:   modelName,
			RequestPath: requestPath,
			Retry:       common.GetPointer(0),
		}

		ch, group, err := CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		require.NotNil(t, ch)
		assert.Equal(t, 1, ch.Id)
		assert.Equal(t, "vip", group)

		param.RecordFailedChannel(1, false, 0)
		param.IncreaseRetry()
		ch, group, err = CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		assert.Nil(t, ch)
		assert.Equal(t, "vip", group)
	})

	t.Run("auto without cross-group stops at committed group even after skipping empty group without index", func(t *testing.T) {
		common.RetryTimes = 3
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodPost, requestPath, nil)
		common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
		common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"empty", "vip", "default"})
		common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, false)
		// Committed group was "vip", without ContextKeyAutoGroupIndex pre-populated.
		common.SetContextKey(ctx, constant.ContextKeyAutoGroup, "vip")

		param := &RetryParam{
			Ctx:         ctx,
			TokenGroup:  "auto",
			ModelName:   modelName,
			RequestPath: requestPath,
			Retry:       common.GetPointer(1),
		}
		param.RecordFailedChannel(1, false, 0)

		ch, group, err := CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		assert.Nil(t, ch)
		assert.Equal(t, "vip", group)
	})

	t.Run("affinity fallback skips already-failed bound channel", func(t *testing.T) {
		affinity := operation_setting.GetChannelAffinitySetting()
		previousAffinity := *affinity
		t.Cleanup(func() { *affinity = previousAffinity })

		common.RetryTimes = 2
		*affinity = operation_setting.ChannelAffinitySetting{
			Enabled:           true,
			DefaultTTLSeconds: 60,
			MaxEntries:        100,
			Rules: []operation_setting.ChannelAffinityRule{{
				Name:       "affinity-exclude-rule",
				ModelRegex: []string{"^" + modelName + "$"},
				KeySources: []operation_setting.ChannelAffinityKeySource{{Type: "request_header", Key: "X-Session"}},
			}},
		}
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodPost, requestPath, nil)
		ctx.Request.Header.Set("X-Session", "sess-1")
		common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")

		// Attempt 0 hit bound channel 3 (priority 5) and failed.
		MarkChannelAffinityUsed(ctx, "default", 3)
		param := &RetryParam{
			Ctx:         ctx,
			TokenGroup:  "default",
			ModelName:   modelName,
			RequestPath: requestPath,
			Retry:       common.GetPointer(0),
		}
		param.RecordFailedChannel(3, false, 0)
		param.IncreaseRetry()

		// Retry 1 picks highest remaining channel 2 (priority 10).
		ch, _, err := CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		require.NotNil(t, ch)
		assert.Equal(t, 2, ch.Id)

		// Retry 2 sees both 3 and 2 failed -> nil (never re-picks 3).
		param.RecordFailedChannel(2, false, 0)
		param.IncreaseRetry()
		ch, _, err = CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		assert.Nil(t, ch)
	})
}

func TestRetryParamHasNextIteration(t *testing.T) {
	p := &RetryParam{Retry: common.GetPointer(0)}
	assert.False(t, p.HasNextIteration(0))
	assert.True(t, p.HasNextIteration(1))

	p.SetRetry(1)
	assert.False(t, p.HasNextIteration(1))

	p.SetRetry(0)
	p.ResetRetryNextTry()
	assert.True(t, p.HasNextIteration(0))
}
