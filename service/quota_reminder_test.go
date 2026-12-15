package service

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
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
