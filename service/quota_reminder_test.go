package service

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWalletQuotaReminderLatchAndRearm(t *testing.T) {
	truncate(t)

	prevRedis := common.RedisEnabled
	prevBatch := common.BatchUpdateEnabled
	prevThreshold := common.QuotaRemindThreshold
	t.Cleanup(func() {
		common.RedisEnabled = prevRedis
		common.BatchUpdateEnabled = prevBatch
		common.QuotaRemindThreshold = prevThreshold
		_ = model.ClearWalletQuotaReminder(950)
	})
	common.RedisEnabled = false
	common.BatchUpdateEnabled = false
	common.QuotaRemindThreshold = 1000

	const userID = 950
	seedUser(t, userID, 1200)
	require.NoError(t, model.ClearWalletQuotaReminder(userID))

	// Above threshold: not due.
	balance, due := walletQuotaReminderDue(userID, 1000)
	assert.Equal(t, 1200, balance)
	assert.False(t, due)

	// Drop below threshold: fires once, subsequent checks while still below stay latched.
	require.NoError(t, model.DecreaseUserQuota(userID, 400, true))
	balance, due = walletQuotaReminderDue(userID, 1000)
	assert.Equal(t, 800, balance)
	assert.True(t, due)

	balance, due = walletQuotaReminderDue(userID, 1000)
	assert.Equal(t, 800, balance)
	assert.False(t, due)

	// Partial credit still below threshold leaves latch intact.
	require.NoError(t, model.IncreaseUserQuota(userID, 100, true))
	model.RearmWalletQuotaReminderIfRecovered(userID)
	balance, due = walletQuotaReminderDue(userID, 1000)
	assert.Equal(t, 900, balance)
	assert.False(t, due)

	// Credit lifting balance >= threshold clears latch so next drop reminds again.
	require.NoError(t, model.IncreaseUserQuota(userID, 200, true))
	model.RearmWalletQuotaReminderIfRecovered(userID)
	require.NoError(t, model.DecreaseUserQuota(userID, 300, true))
	balance, due = walletQuotaReminderDue(userID, 1000)
	assert.Equal(t, 800, balance)
	assert.True(t, due)
}

func TestQuotaCacheSyncAndReminderRearmWithRedis(t *testing.T) {
	truncate(t)
	server := miniredis.RunT(t)

	prevRedis := common.RedisEnabled
	prevRDB := common.RDB
	prevBatch := common.BatchUpdateEnabled
	prevThreshold := common.QuotaRemindThreshold
	prevQuotaPerUnit := common.QuotaPerUnit
	common.RedisEnabled = true
	common.RDB = redis.NewClient(&redis.Options{Addr: server.Addr()})
	common.BatchUpdateEnabled = false
	common.QuotaRemindThreshold = 1000
	common.QuotaPerUnit = 100
	t.Cleanup(func() {
		_ = common.RDB.Close()
		common.RedisEnabled = prevRedis
		common.RDB = prevRDB
		common.BatchUpdateEnabled = prevBatch
		common.QuotaRemindThreshold = prevThreshold
		common.QuotaPerUnit = prevQuotaPerUnit
	})

	const userID = 951
	seedUser(t, userID, 500)
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", userID).Update("aff_quota", 1000).Error)

	// Hydrate Redis user cache at 500 and latch the low-balance reminder.
	cached, err := model.GetUserQuota(userID, false)
	require.NoError(t, err)
	require.Equal(t, 500, cached)
	balance, due := walletQuotaReminderDue(userID, 1000)
	require.Equal(t, 500, balance)
	require.True(t, due)

	// 1. TransferAffQuotaToQuota must update Redis cache synchronously and rearm the reminder latch.
	u := &model.User{Id: userID}
	require.NoError(t, u.TransferAffQuotaToQuota(600))
	cached, err = model.GetUserQuota(userID, false)
	require.NoError(t, err)
	assert.Equal(t, 1100, cached)

	// Drop below threshold again: latch must have been cleared by TransferAffQuotaToQuota so reminder fires.
	require.NoError(t, model.DecreaseUserQuota(userID, 400, true))
	balance, due = walletQuotaReminderDue(userID, 1000)
	assert.Equal(t, 700, balance)
	assert.True(t, due)

	// 2. OverrideUserQuota must update Redis cache synchronously and rearm on upward override.
	oldQuota, err := model.OverrideUserQuota(userID, 1500)
	require.NoError(t, err)
	assert.Equal(t, 700, oldQuota)
	cached, err = model.GetUserQuota(userID, false)
	require.NoError(t, err)
	assert.Equal(t, 1500, cached)

	// Downward override updates Redis cache without leaving stale balance, and triggers reminder since latch was cleared.
	oldQuota, err = model.OverrideUserQuota(userID, 600)
	require.NoError(t, err)
	assert.Equal(t, 1500, oldQuota)
	cached, err = model.GetUserQuota(userID, false)
	require.NoError(t, err)
	assert.Equal(t, 600, cached)
	balance, due = walletQuotaReminderDue(userID, 1000)
	assert.Equal(t, 600, balance)
	assert.True(t, due)

	// 3. CreditBillingCorrectionRefund must update Redis cache synchronously and rearm the reminder latch.
	credited, err := model.CreditBillingCorrectionRefund(&model.BillingCorrectionRefund{
		RequestId:  "redis-sync-refund",
		UserId:     userID,
		ChannelId:  1,
		Quota:      500,
		Kind:       model.BillingCorrectionRefundKindCredit,
		OperatorId: 1,
	})
	require.NoError(t, err)
	assert.True(t, credited)
	cached, err = model.GetUserQuota(userID, false)
	require.NoError(t, err)
	assert.Equal(t, 1100, cached)

	require.NoError(t, model.DecreaseUserQuota(userID, 300, true))
	balance, due = walletQuotaReminderDue(userID, 1000)
	assert.Equal(t, 800, balance)
	assert.True(t, due)

	// 4. TransferAffQuotaToQuota must enforce MaxWalletQuota ceiling.
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"quota":     common.MaxWalletQuota - 100,
		"aff_quota": 500,
	}).Error)
	err = (&model.User{Id: userID}).TransferAffQuotaToQuota(200)
	require.Error(t, err)
	assert.Equal(t, common.MaxWalletQuota-100, getUserQuota(t, userID))
}
