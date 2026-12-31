package i18n

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestActivityMessagesTranslatedInEveryLocale(t *testing.T) {
	keys := []string{
		MsgActivityDisabled, MsgActivityUserDisabled, MsgActivityNotStarted, MsgActivityEnded,
		MsgActivityNoDrawChances, MsgActivityInvalidPrizePool, MsgActivityPrizeConflict, MsgActivityInvalidConfig,
		MsgActivityRecordNotFound, MsgActivityInvalidClaimOp, MsgActivityImageNotFound, MsgActivityUserNotFound,
		MsgActivityInsufficientDraw, MsgActivityInvalidDelta, MsgActivityDrawInProgress, MsgActivitySessionRequired,
		MsgActivityAdminSessionRequired, MsgActivityInvalidClaimStatusFilter, MsgActivityRedeemCodeRequired,
		MsgActivityInvalidParams, MsgActivityClaimRemarkTooLong, MsgActivityRevokeReasonRequired,
		MsgActivityRevokeRemarkTooLong, MsgActivityInvalidConfigParams, MsgActivityInvalidPrizesParams,
		MsgActivityUploadMultipartRequired, MsgActivityUploadFormInvalid, MsgActivityUploadFileRequired,
		MsgActivityUploadReadFailed, MsgActivityInvalidAdjustParams, MsgActivityAdjustRemarkTooLong,
		MsgActivityPrizeCountRange, MsgActivityPrizeNameInvalid, MsgActivityPrizeDescTooLong,
		MsgActivityPrizeColorInvalid, MsgActivityPrizeProbRange, MsgActivityPrizeStockInvalid,
		MsgActivityPrizeQuotaOutOfRange, MsgActivityPrizeTypeUnsupported, MsgActivityPrizeProbSumExact,
		MsgActivityPrizeFiniteNeedsThanks, MsgActivityPrizeStockDeltaInvalid, MsgActivityPrizeStockShrinkInsufficient,
		MsgActivityFallbackNameTooLong, MsgActivityFallbackDescTooLong, MsgActivityFallbackQuotaOutOfRange,
		MsgActivityFallbackQuotaRangeInvalid, MsgActivityFallbackNeedsThanks, MsgActivityMenuTitleTooLong,
		MsgActivityTitleTooLong, MsgActivityRulesTooLong, MsgActivityTimeNegative, MsgActivityEndBeforeStart,
		MsgActivityDailyFreeOutOfRange, MsgActivityFreeMinDaysOutOfRange, MsgActivityFreeMinTopupOutOfRange,
		MsgActivityInviteRewardOutOfRange, MsgActivityInviteTopupOutOfRange, MsgActivityInviteMaxOutOfRange,
		MsgActivityTopupThresholdOutOfRange, MsgActivityTopupRewardOutOfRange, MsgActivityTopupMaxOutOfRange,
	}
	for _, file := range []string{"locales/en.yaml", "locales/zh-CN.yaml", "locales/zh-TW.yaml"} {
		raw, err := localeFS.ReadFile(file)
		require.NoError(t, err)
		var messages map[string]string
		require.NoError(t, yaml.Unmarshal(raw, &messages))
		for _, key := range keys {
			assert.NotEmpty(t, messages[key], "%s is missing %s", file, key)
		}
	}

	require.NoError(t, Init())
	data := map[string]any{"Max": 24}
	for _, lang := range []string{LangEn, LangZhCN, LangZhTW} {
		for _, key := range keys {
			message := Translate(lang, key, data)
			assert.NotEqual(t, key, message, "%s %s", lang, key)
			assert.NotContains(t, message, "<no value>", "%s %s uses an unknown template field", lang, key)
		}
	}
	assert.Equal(t, "Invalid prize pool: prize count must be between 1 and 24", Translate(LangEn, MsgActivityPrizeCountRange, data))
	assert.Equal(t, "奖池配置无效：奖品数量须在 1 到 24 个之间", Translate(LangZhCN, MsgActivityPrizeCountRange, data))
	assert.Equal(t, "獎池設定無效：獎品數量須在 1 到 24 個之間", Translate(LangZhTW, MsgActivityPrizeCountRange, data))
}
