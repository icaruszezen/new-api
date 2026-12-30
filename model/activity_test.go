package model

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupActivityTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	prevDB, prevLogDB := DB, LOG_DB
	prevRedis := common.RedisEnabled
	prevMain, prevLog := common.MainDatabaseType(), common.LogDatabaseType()
	common.RedisEnabled = false
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	DB, LOG_DB = db, db
	require.NoError(t, db.AutoMigrate(
		&User{},
		&Log{},
		&Redemption{},
		&TopUp{},
		&ActivityConfig{},
		&ActivityPrize{},
		&ActivityPrizeImage{},
		&ActivityUserRoundState{},
		&ActivityDailyUsage{},
		&ActivityInviteGrant{},
		&ActivityTopupGrant{},
		&ActivityChanceLog{},
		&ActivityDrawRecord{},
	))

	t.Cleanup(func() {
		SetActivityNowFuncForTest(nil)
		DB, LOG_DB = prevDB, prevLogDB
		common.RedisEnabled = prevRedis
		common.SetDatabaseTypes(prevMain, prevLog)
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func createActivityTestUser(t *testing.T, db *gorm.DB, username string, role int, quota int) *User {
	t.Helper()
	u := &User{
		Username: username,
		Password: "password",
		Role:     role,
		Status:   common.UserStatusEnabled,
		Group:    "default",
		AffCode:  "act-" + username,
		Quota:    quota,
	}
	require.NoError(t, db.Create(u).Error)
	return u
}

func TestValidateActivityPrizePoolContracts(t *testing.T) {
	tests := []struct {
		name    string
		prizes  []ActivityPrize
		wantErr bool
	}{
		{
			name:    "empty pool rejected",
			prizes:  nil,
			wantErr: true,
		},
		{
			name: "probability sum below 100% rejected",
			prizes: []ActivityPrize{
				{Name: "Gift", Type: ActivityPrizeTypeManual, ProbabilityBps: 5000, TotalStock: 5, RemainingStock: 5},
				{Name: "Thanks", Type: ActivityPrizeTypeThanks, ProbabilityBps: 4999, TotalStock: -1, RemainingStock: -1},
			},
			wantErr: true,
		},
		{
			name: "finite stock without thanks fallback rejected",
			prizes: []ActivityPrize{
				{Name: "Gift", Type: ActivityPrizeTypeManual, ProbabilityBps: 10000, TotalStock: 1, RemainingStock: 1},
			},
			wantErr: true,
		},
		{
			name: "quota prize exceeding MaxWalletQuota rejected",
			prizes: []ActivityPrize{
				{Name: "Huge Quota", Type: ActivityPrizeTypeQuota, Quota: common.MaxWalletQuota, ProbabilityBps: 10000, TotalStock: -1, RemainingStock: -1},
			},
			wantErr: true,
		},
		{
			name: "valid 100% pool with finite stock and thanks fallback",
			prizes: []ActivityPrize{
				{Name: "Keyboard", Type: ActivityPrizeTypeManual, ProbabilityBps: 2000, TotalStock: 2, RemainingStock: 2},
				{Name: "5 USD", Type: ActivityPrizeTypeQuota, Quota: 2500000, ProbabilityBps: 3000, TotalStock: -1, RemainingStock: -1},
				{Name: "Thanks", Type: ActivityPrizeTypeThanks, ProbabilityBps: 5000, TotalStock: -1, RemainingStock: -1},
			},
			wantErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateActivityPrizePool(tc.prizes)
			if tc.wantErr {
				assert.ErrorIs(t, err, ErrActivityInvalidPrizePool)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestActivityDrawDailyFreePriorityStockDegradeAndQuotaCredit(t *testing.T) {
	db := setupActivityTestDB(t)
	user := createActivityTestUser(t, db, "player1", common.RoleCommonUser, 1000)

	day1 := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	SetActivityNowFuncForTest(func() time.Time { return day1 })

	prizes, err := ReplaceActivityPrizes([]ActivityPrize{
		{Name: "Grand Mug", Type: ActivityPrizeTypeManual, ProbabilityBps: 3000, TotalStock: 1, RemainingStock: 1},
		{Name: "Bonus Quota", Type: ActivityPrizeTypeQuota, Quota: 5000, ProbabilityBps: 3000, TotalStock: -1, RemainingStock: -1},
		{Name: "Thanks", Type: ActivityPrizeTypeThanks, ProbabilityBps: 4000, TotalStock: -1, RemainingStock: -1},
	})
	require.NoError(t, err)
	require.Len(t, prizes, 3)

	_, err = SaveActivityConfig(&ActivityConfig{
		Visible:        true,
		Title:          "Winter Wheel",
		StartTime:      day1.Add(-time.Hour).Unix(),
		EndTime:        day1.Add(48 * time.Hour).Unix(),
		DailyFreeDraws: 1,
	})
	require.NoError(t, err)

	// Give 2 bonus draws to verify priority: daily free consumed first, then bonus.
	_, err = AdjustActivityUserBonusDraws(user.Id, 2, "seed", 1)
	require.NoError(t, err)

	// Spin 1: rolls 500 -> hits Grand Mug (stock 1 -> 0), consumes daily_free.
	res1, err := executeActivityDrawWithRoll(user.Id, func() (int, error) { return 500, nil })
	require.NoError(t, err)
	assert.False(t, res1.Degraded)
	assert.Equal(t, ActivityPrizeTypeManual, res1.Record.PrizeType)
	assert.Equal(t, ActivityChanceSourceDailyFree, res1.Record.ChanceSource)
	assert.Equal(t, ActivityClaimStatusPending, res1.Record.ClaimStatus)
	require.NotNil(t, res1.Record.RedeemCode)
	assert.True(t, strings.HasPrefix(*res1.Record.RedeemCode, "ACT-"))
	assert.Equal(t, 0, res1.DrawSummary.DailyFreeRemaining)
	assert.Equal(t, 2, res1.DrawSummary.BonusDraws)
	assert.Equal(t, 0, res1.Prize.RemainingStock)

	// Spin 2: rolls 500 again -> Grand Mug stock is 0, must degrade to Thanks and consume bonus.
	res2, err := executeActivityDrawWithRoll(user.Id, func() (int, error) { return 500, nil })
	require.NoError(t, err)
	assert.True(t, res2.Degraded)
	assert.Equal(t, ActivityPrizeTypeThanks, res2.Record.PrizeType)
	assert.Equal(t, prizes[0].Id, res2.Record.OriginalPrizeId)
	assert.Equal(t, prizes[2].Id, res2.Record.PrizeId)
	assert.Nil(t, res2.Record.RedeemCode)
	assert.Equal(t, ActivityChanceSourceBonus, res2.Record.ChanceSource)
	assert.Equal(t, 1, res2.DrawSummary.BonusDraws)

	// Spin 3: rolls 3500 -> hits Bonus Quota (5000), auto-credits user wallet.
	res3, err := executeActivityDrawWithRoll(user.Id, func() (int, error) { return 3500, nil })
	require.NoError(t, err)
	assert.False(t, res3.Degraded)
	assert.Equal(t, ActivityPrizeTypeQuota, res3.Record.PrizeType)
	assert.Equal(t, ActivityClaimStatusAutoIssued, res3.Record.ClaimStatus)
	assert.Equal(t, 0, res3.DrawSummary.TotalAvailableDraws)

	var reloaded User
	require.NoError(t, db.First(&reloaded, user.Id).Error)
	assert.Equal(t, 6000, reloaded.Quota)

	// Spin 4 on same day: no draws remaining.
	_, err = executeActivityDrawWithRoll(user.Id, func() (int, error) { return 3500, nil })
	assert.ErrorIs(t, err, ErrActivityNoDrawChances)

	// Advance to next day: daily free refreshes to 1 (does not accumulate past 1).
	SetActivityNowFuncForTest(func() time.Time { return day1.Add(24 * time.Hour) })
	summary, err := GetActivityUserDrawSummary(user.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, summary.DailyFreeRemaining)
	assert.Equal(t, 0, summary.BonusDraws)
	assert.Equal(t, 1, summary.TotalAvailableDraws)
}

func TestActivityInviteAndCumulativeRechargeHooks(t *testing.T) {
	db := setupActivityTestDB(t)
	inviter := createActivityTestUser(t, db, "inviter", common.RoleCommonUser, 0)
	invitee1 := createActivityTestUser(t, db, "invitee1", common.RoleCommonUser, 0)
	invitee2 := createActivityTestUser(t, db, "invitee2", common.RoleCommonUser, 0)

	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	SetActivityNowFuncForTest(func() time.Time { return now })

	_, err := ReplaceActivityPrizes([]ActivityPrize{
		{Name: "Thanks", Type: ActivityPrizeTypeThanks, ProbabilityBps: 10000, TotalStock: -1, RemainingStock: -1},
	})
	require.NoError(t, err)

	// Mode 1: invite rewards immediately on register (cap = 2), recharge awards 1 draw per 1000 quota (cap = 3).
	_, err = SaveActivityConfig(&ActivityConfig{
		Visible:             true,
		StartTime:           now.Add(-time.Hour).Unix(),
		EndTime:             now.Add(24 * time.Hour).Unix(),
		InviteRewardDraws:   2,
		InviteRequireTopup:  false,
		InviteMaxDraws:      2,
		TopupThresholdQuota: 1000,
		TopupRewardDraws:    1,
		TopupMaxDraws:       3,
	})
	require.NoError(t, err)

	// Invitee1 registers -> inviter gets 2 draws; duplicate hook is idempotent.
	HandleActivityInviteRegistration(inviter.Id, invitee1.Id)
	HandleActivityInviteRegistration(inviter.Id, invitee1.Id)
	// Invitee2 registers -> capped at InviteMaxDraws=2, so no extra draws.
	HandleActivityInviteRegistration(inviter.Id, invitee2.Id)

	summary, err := GetActivityUserDrawSummary(inviter.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, 2, summary.InviteDrawsAwarded)
	assert.Equal(t, 2, summary.BonusDraws)

	// Cumulative recharge across online topup (600) + redemption code (500) = 1100 -> 1 draw.
	HandleActivityRecharge(inviter.Id, 600, ActivityRechargeSourceTopup, "order-1")
	HandleActivityRecharge(inviter.Id, 600, ActivityRechargeSourceTopup, "order-1") // duplicate ignored
	HandleActivityRecharge(inviter.Id, 500, ActivityRechargeSourceRedemption, "redeem-1")
	summary, err = GetActivityUserDrawSummary(inviter.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, int64(1100), summary.TopupCumulativeQuota)
	assert.Equal(t, 1, summary.TopupDrawsAwarded)
	assert.Equal(t, int64(900), summary.NextTopupRemainingQuota)
	assert.Equal(t, 3, summary.BonusDraws)

	// Large recharge (5000) -> hits TopupMaxDraws cap of 3 total (+2 more draws).
	HandleActivityRecharge(inviter.Id, 5000, ActivityRechargeSourceTopup, "order-2")
	summary, err = GetActivityUserDrawSummary(inviter.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, 3, summary.TopupDrawsAwarded)
	assert.Equal(t, 5, summary.BonusDraws)

	// Reset round -> clears new round stats & enables InviteRequireTopup mode.
	cfg, err := ResetActivityRound(1)
	require.NoError(t, err)
	assert.Equal(t, 2, cfg.RoundId)

	cfg.InviteRequireTopup = true
	cfg.InviteMaxDraws = 0
	_, err = SaveActivityConfig(cfg)
	require.NoError(t, err)

	invitee3 := createActivityTestUser(t, db, "invitee3", common.RoleCommonUser, 0)
	HandleActivityInviteRegistration(inviter.Id, invitee3.Id)
	summary, err = GetActivityUserDrawSummary(inviter.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, 0, summary.BonusDraws, "invitee has not recharged yet")

	// Once invitee3 completes a redemption recharge, inviter receives the pending invite draws.
	HandleActivityRecharge(invitee3.Id, 500, ActivityRechargeSourceRedemption, "redeem-invitee3")
	summary, err = GetActivityUserDrawSummary(inviter.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, 2, summary.InviteDrawsAwarded)
	assert.Equal(t, 2, summary.BonusDraws)
}

func TestActivityClaimRevokeAndRoundPreservesHistory(t *testing.T) {
	db := setupActivityTestDB(t)
	player := createActivityTestUser(t, db, "winner", common.RoleCommonUser, 0)
	admin := createActivityTestUser(t, db, "operator", common.RoleAdminUser, 0)

	now := time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC)
	SetActivityNowFuncForTest(func() time.Time { return now })

	_, err := ReplaceActivityPrizes([]ActivityPrize{
		{Name: "Headphones", Type: ActivityPrizeTypeManual, ProbabilityBps: 10000, TotalStock: -1, RemainingStock: -1},
	})
	require.NoError(t, err)
	_, err = SaveActivityConfig(&ActivityConfig{
		Visible:        true,
		DailyFreeDraws: 1,
	})
	require.NoError(t, err)

	res, err := executeActivityDrawWithRoll(player.Id, func() (int, error) { return 0, nil })
	require.NoError(t, err)
	require.NotNil(t, res.Record.RedeemCode)
	code := *res.Record.RedeemCode

	// Lookup by lowercase/whitespace code works.
	found, err := GetActivityRecordByRedeemCode(" " + strings.ToLower(code) + " ")
	require.NoError(t, err)
	assert.Equal(t, res.Record.Id, found.Id)
	assert.Equal(t, player.Username, found.Username)

	// Claim record.
	claimed, err := ClaimActivityDrawRecord(found.Id, admin.Id, "Shipped SF-123")
	require.NoError(t, err)
	assert.Equal(t, ActivityClaimStatusClaimed, claimed.ClaimStatus)
	assert.Equal(t, admin.Username, claimed.ClaimedByName)
	assert.Equal(t, "Shipped SF-123", claimed.ClaimRemark)

	// Second claim rejected.
	_, err = ClaimActivityDrawRecord(found.Id, admin.Id, "duplicate")
	assert.ErrorIs(t, err, ErrActivityInvalidClaimOp)

	// Revoke claim back to pending.
	revoked, err := RevokeActivityDrawRecordClaim(found.Id, admin.Id, "Wrong click")
	require.NoError(t, err)
	assert.Equal(t, ActivityClaimStatusPending, revoked.ClaimStatus)
	assert.Equal(t, admin.Username, revoked.RevokedByName)
	assert.Equal(t, "Wrong click", revoked.RevokeRemark)

	// Resetting round keeps historical record & code verifiable.
	_, err = ResetActivityRound(admin.Id)
	require.NoError(t, err)
	stillFound, err := GetActivityRecordByRedeemCode(code)
	require.NoError(t, err)
	assert.Equal(t, found.Id, stillFound.Id)
}
