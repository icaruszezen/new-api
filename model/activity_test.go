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
	InvalidateActivityCaches()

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
		InvalidateActivityCaches()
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
			name: "invalid hex color rejected",
			prizes: []ActivityPrize{
				{Name: "Thanks", Type: ActivityPrizeTypeThanks, Color: "not-a-color", ProbabilityBps: 10000, TotalStock: -1, RemainingStock: -1},
			},
			wantErr: true,
		},
		{
			name: "valid 100% pool with finite stock and thanks fallback",
			prizes: []ActivityPrize{
				{Name: "Keyboard", Type: ActivityPrizeTypeManual, Color: "#15B597", ProbabilityBps: 2000, TotalStock: 2, RemainingStock: 2},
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

	// Resetting round on the SAME day must NOT grant extra daily free spins.
	_, err = ResetActivityRound(1, false)
	require.NoError(t, err)
	sameDaySummary, err := GetActivityUserDrawSummary(user.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, 0, sameDaySummary.DailyFreeRemaining, "daily free draws must stay globally limited per day across rounds")

	// Advance to next day: daily free refreshes to 1 (does not accumulate past 1).
	SetActivityNowFuncForTest(func() time.Time { return day1.Add(24 * time.Hour) })
	summary, err := GetActivityUserDrawSummary(user.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, summary.DailyFreeRemaining)
	assert.Equal(t, 0, summary.BonusDraws)
	assert.Equal(t, 1, summary.TotalAvailableDraws)
}

func TestActivityFreeDrawEligibilityGates(t *testing.T) {
	db := setupActivityTestDB(t)
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	SetActivityNowFuncForTest(func() time.Time { return now })

	newUser := createActivityTestUser(t, db, "newbie", common.RoleCommonUser, 0)
	require.NoError(t, db.Model(newUser).Update("created_at", now.Add(-2*time.Hour).Unix()).Error)

	_, err := ReplaceActivityPrizes([]ActivityPrize{
		{Name: "Thanks", Type: ActivityPrizeTypeThanks, ProbabilityBps: 10000, TotalStock: -1, RemainingStock: -1},
	})
	require.NoError(t, err)

	_, err = SaveActivityConfig(&ActivityConfig{
		Visible:                true,
		DailyFreeDraws:         2,
		FreeDrawRequireEmail:   true,
		FreeDrawMinAccountDays: 3,
		FreeDrawMinTopupQuota:  1000,
	})
	require.NoError(t, err)

	summary, err := GetActivityUserDrawSummary(newUser.Id, nil)
	require.NoError(t, err)
	assert.False(t, summary.DailyFreeEligible)
	assert.ElementsMatch(t, []string{
		ActivityFreeIneligibleEmailRequired,
		ActivityFreeIneligibleAccountAge,
		ActivityFreeIneligibleTopupRequired,
	}, summary.DailyFreeIneligibleReasons)
	assert.Equal(t, 0, summary.DailyFreeRemaining)
	assert.Equal(t, 0, summary.TotalAvailableDraws)

	// Cannot consume daily free spins while ineligible.
	_, err = executeActivityDrawWithRoll(newUser.Id, func() (int, error) { return 0, nil })
	assert.ErrorIs(t, err, ErrActivityNoDrawChances)

	// Satisfy all three gates -> becomes eligible.
	require.NoError(t, db.Model(newUser).Updates(map[string]any{
		"email":      "newbie@example.com",
		"created_at": now.Add(-4 * 24 * time.Hour).Unix(),
	}).Error)
	require.NoError(t, db.Create(&TopUp{
		UserId:        newUser.Id,
		TradeNo:       "elig-topup-1",
		Status:        common.TopUpStatusSuccess,
		CreditedQuota: 1000,
	}).Error)

	summary, err = GetActivityUserDrawSummary(newUser.Id, nil)
	require.NoError(t, err)
	assert.True(t, summary.DailyFreeEligible)
	assert.Empty(t, summary.DailyFreeIneligibleReasons)
	assert.Equal(t, 2, summary.DailyFreeRemaining)

	res, err := executeActivityDrawWithRoll(newUser.Id, func() (int, error) { return 0, nil })
	require.NoError(t, err)
	assert.Equal(t, ActivityChanceSourceDailyFree, res.Record.ChanceSource)
	assert.Equal(t, 1, res.DrawSummary.DailyFreeRemaining)
}

func TestActivityInviteMinThresholdRedemptionToggleAndPendingQuota(t *testing.T) {
	db := setupActivityTestDB(t)
	inviter := createActivityTestUser(t, db, "inviter", common.RoleCommonUser, 0)
	invitee1 := createActivityTestUser(t, db, "invitee1", common.RoleCommonUser, 0)
	invitee2 := createActivityTestUser(t, db, "invitee2", common.RoleCommonUser, 0)
	require.NoError(t, db.Model(invitee1).Update("inviter_id", inviter.Id).Error)
	require.NoError(t, db.Model(invitee2).Update("inviter_id", inviter.Id).Error)

	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	SetActivityNowFuncForTest(func() time.Time { return now })

	_, err := ReplaceActivityPrizes([]ActivityPrize{
		{Name: "Thanks", Type: ActivityPrizeTypeThanks, ProbabilityBps: 10000, TotalStock: -1, RemainingStock: -1},
	})
	require.NoError(t, err)

	// Default CountRedemptionAsTopup = false; InviteRequireTopup = true with min quota 1000.
	_, err = SaveActivityConfig(&ActivityConfig{
		Visible:                true,
		StartTime:              now.Add(-time.Hour).Unix(),
		EndTime:                now.Add(24 * time.Hour).Unix(),
		InviteRewardDraws:      2,
		InviteRequireTopup:     true,
		InviteTopupMinQuota:    1000,
		InviteMaxDraws:         4,
		TopupThresholdQuota:    1000,
		TopupRewardDraws:       1,
		TopupMaxDraws:          10,
		CountRedemptionAsTopup: false,
	})
	require.NoError(t, err)

	// Invitee1 registers -> pending.
	HandleActivityInviteRegistration(inviter.Id, invitee1.Id)

	// Redemption code must be ignored while CountRedemptionAsTopup is false.
	HandleActivityRecharge(invitee1.Id, 2000, ActivityRechargeSourceRedemption, "free-promo-code")
	summary, err := GetActivityUserDrawSummary(inviter.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, 0, summary.BonusDraws, "redemption code should not count when CountRedemptionAsTopup is disabled")

	// Invitee1 online topup of 600 (< 1000 threshold) keeps invite pending.
	HandleActivityRecharge(invitee1.Id, 600, ActivityRechargeSourceTopup, "inv1-ord-1")
	HandleActivityRecharge(invitee1.Id, 600, ActivityRechargeSourceTopup, "inv1-ord-1") // duplicate ignored
	summary, err = GetActivityUserDrawSummary(inviter.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, 0, summary.BonusDraws, "below invite_topup_min_quota should remain pending")

	// Invitee1 second online topup of 400 reaches 1000 -> unlocks inviter's 2 draws.
	HandleActivityRecharge(invitee1.Id, 400, ActivityRechargeSourceTopup, "inv1-ord-2")
	summary, err = GetActivityUserDrawSummary(inviter.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, 2, summary.InviteDrawsAwarded)
	assert.Equal(t, 2, summary.BonusDraws)

	// Now test mid-round threshold change using incremental pending quota:
	// inviter recharges 1200 at threshold 1000 -> earns 1 draw, pending = 200.
	HandleActivityRecharge(inviter.Id, 1200, ActivityRechargeSourceTopup, "inv-ord-1")
	summary, err = GetActivityUserDrawSummary(inviter.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, summary.TopupDrawsAwarded)
	assert.Equal(t, int64(200), summary.TopupPendingQuota)
	assert.Equal(t, int64(800), summary.NextTopupRemainingQuota)

	// Root lowers threshold from 1000 -> 500 mid-round and enables CountRedemptionAsTopup.
	cfg, err := GetActivityConfig()
	require.NoError(t, err)
	cfg.TopupThresholdQuota = 500
	cfg.CountRedemptionAsTopup = true
	_, err = SaveActivityConfig(cfg)
	require.NoError(t, err)

	// Next recharge of 300 (redemption now allowed): pending = 200 + 300 = 500 -> earns ONLY 1 draw (NOT retroactive on historical 1200!).
	HandleActivityRecharge(inviter.Id, 300, ActivityRechargeSourceRedemption, "redeem-2")
	summary, err = GetActivityUserDrawSummary(inviter.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, 2, summary.TopupDrawsAwarded)
	assert.Equal(t, int64(0), summary.TopupPendingQuota)
	assert.Equal(t, int64(500), summary.NextTopupRemainingQuota)
}

func TestActivityPrizeStockPreservationOptimisticLockAndRoundRestore(t *testing.T) {
	db := setupActivityTestDB(t)
	player := createActivityTestUser(t, db, "stockplayer", common.RoleCommonUser, 0)

	now := time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC)
	SetActivityNowFuncForTest(func() time.Time { return now })

	prizes, err := ReplaceActivityPrizes([]ActivityPrize{
		{Name: "Keyboard", Type: ActivityPrizeTypeManual, ProbabilityBps: 5000, TotalStock: 5, RemainingStock: 5},
		{Name: "Thanks", Type: ActivityPrizeTypeThanks, ProbabilityBps: 5000, TotalStock: -1, RemainingStock: -1},
	})
	require.NoError(t, err)
	_, err = SaveActivityConfig(&ActivityConfig{Visible: true, DailyFreeDraws: 5})
	require.NoError(t, err)

	initialVersion := prizes[0].Version

	// User wins 2 Keyboards -> live DB remaining_stock drops from 5 to 3, version increments.
	_, err = executeActivityDrawWithRoll(player.Id, func() (int, error) { return 100, nil })
	require.NoError(t, err)
	_, err = executeActivityDrawWithRoll(player.Id, func() (int, error) { return 100, nil })
	require.NoError(t, err)

	// 1. Non-stock edit (Root changes prize name/color with stale remaining_stock=5 and StockEdited=false)
	// MUST preserve live remaining_stock=3 and NEVER resurrect consumed stock!
	updated, err := ReplaceActivityPrizes([]ActivityPrize{
		{
			Id:              prizes[0].Id,
			Name:            "Mechanical Keyboard",
			Color:           "#15B597",
			Type:            ActivityPrizeTypeManual,
			ProbabilityBps:  5000,
			TotalStock:      5,
			RemainingStock:  5, // stale browser snapshot
			ExpectedVersion: &initialVersion,
			StockEdited:     false,
		},
		{Id: prizes[1].Id, Name: "Thanks", Type: ActivityPrizeTypeThanks, ProbabilityBps: 5000, TotalStock: -1, RemainingStock: -1},
	})
	require.NoError(t, err)
	assert.Equal(t, 3, updated[0].RemainingStock, "non-stock edit must never resurrect consumed stock")

	// 2. Explicit stock edit with stale ExpectedVersion MUST fail with ErrActivityPrizeConflict.
	_, err = ReplaceActivityPrizes([]ActivityPrize{
		{
			Id:              prizes[0].Id,
			Name:            "Mechanical Keyboard",
			Type:            ActivityPrizeTypeManual,
			ProbabilityBps:  5000,
			TotalStock:      5,
			RemainingStock:  4,
			ExpectedVersion: &initialVersion,
			StockEdited:     true,
		},
		{Id: prizes[1].Id, Name: "Thanks", Type: ActivityPrizeTypeThanks, ProbabilityBps: 5000, TotalStock: -1, RemainingStock: -1},
	})
	assert.ErrorIs(t, err, ErrActivityPrizeConflict)

	// 3. ResetActivityRound with restoreStock=true restores remaining_stock to total_stock (5).
	_, err = ResetActivityRound(1, true)
	require.NoError(t, err)
	restoredPrizes, err := GetActivityPrizes()
	require.NoError(t, err)
	assert.Equal(t, 5, restoredPrizes[0].RemainingStock)
}

func TestActivityImageAccessDedupAndSafeSearch(t *testing.T) {
	db := setupActivityTestDB(t)
	winner := createActivityTestUser(t, db, "alice_100", common.RoleCommonUser, 0)
	other := createActivityTestUser(t, db, "bob", common.RoleCommonUser, 0)

	img1, err := CreateActivityPrizeImage(&ActivityPrizeImage{
		MimeType: "image/png",
		Size:     4,
		Width:    1,
		Height:   1,
		Sha256:   "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Data:     []byte{1, 2, 3, 4},
	})
	require.NoError(t, err)
	// Same sha256 + mime_type deduplicates to same row.
	img1Dup, err := CreateActivityPrizeImage(&ActivityPrizeImage{
		MimeType: "image/png",
		Size:     4,
		Width:    1,
		Height:   1,
		Sha256:   "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Data:     []byte{1, 2, 3, 4},
	})
	require.NoError(t, err)
	assert.Equal(t, img1.Id, img1Dup.Id)

	draftImg, err := CreateActivityPrizeImage(&ActivityPrizeImage{
		MimeType: "image/png",
		Size:     4,
		Width:    1,
		Height:   1,
		Sha256:   "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		Data:     []byte{5, 6, 7, 8},
	})
	require.NoError(t, err)

	_, err = ReplaceActivityPrizes([]ActivityPrize{
		{Name: "50% Off Coupon", Type: ActivityPrizeTypeManual, ProbabilityBps: 10000, TotalStock: -1, RemainingStock: -1, ImageId: img1.Id},
	})
	require.NoError(t, err)

	// While activity is hidden: regular user cannot access pool image, admin can.
	allowed, err := CanUserAccessActivityPrizeImage(other.Id, common.RoleCommonUser, img1.Id)
	require.NoError(t, err)
	assert.False(t, allowed)
	allowed, err = CanUserAccessActivityPrizeImage(other.Id, common.RoleAdminUser, draftImg.Id)
	require.NoError(t, err)
	assert.True(t, allowed)

	// Enable activity -> regular user can access active pool image, still NOT draft image.
	_, err = SaveActivityConfig(&ActivityConfig{Visible: true, DailyFreeDraws: 1})
	require.NoError(t, err)
	allowed, err = CanUserAccessActivityPrizeImage(other.Id, common.RoleCommonUser, img1.Id)
	require.NoError(t, err)
	assert.True(t, allowed)
	allowed, err = CanUserAccessActivityPrizeImage(other.Id, common.RoleCommonUser, draftImg.Id)
	require.NoError(t, err)
	assert.False(t, allowed)

	// Winner spins & wins prize with img1.
	_, err = executeActivityDrawWithRoll(winner.Id, func() (int, error) { return 0, nil })
	require.NoError(t, err)

	// Hide activity -> winner can still access their historical prize image, other user cannot.
	_, err = SaveActivityConfig(&ActivityConfig{Visible: false, DailyFreeDraws: 1})
	require.NoError(t, err)
	allowed, err = CanUserAccessActivityPrizeImage(winner.Id, common.RoleCommonUser, img1.Id)
	require.NoError(t, err)
	assert.True(t, allowed)
	allowed, err = CanUserAccessActivityPrizeImage(other.Id, common.RoleCommonUser, img1.Id)
	require.NoError(t, err)
	assert.False(t, allowed)

	// Search with literal '%' matches "50% Off Coupon", while literal '_' does not match arbitrary chars.
	pageInfo := &common.PageInfo{Page: 1, PageSize: 20}
	recs, total, err := GetAdminActivityRecords(ActivityAdminRecordFilter{Keyword: "50%"}, pageInfo)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, recs, 1)

	recs, total, err = GetAdminActivityRecords(ActivityAdminRecordFilter{Keyword: "a_ice"}, pageInfo)
	require.NoError(t, err)
	assert.Equal(t, int64(0), total, "underscore must be escaped as literal character")
	assert.Empty(t, recs)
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
	_, err = ResetActivityRound(admin.Id, false)
	require.NoError(t, err)
	stillFound, err := GetActivityRecordByRedeemCode(code)
	require.NoError(t, err)
	assert.Equal(t, found.Id, stillFound.Id)
}

func TestValidateActivityFallbackPrizeContracts(t *testing.T) {
	thanksPool := []ActivityPrize{
		{Name: "Gift", Type: ActivityPrizeTypeManual, ProbabilityBps: 2000, TotalStock: 2, RemainingStock: 2},
		{Name: "Thanks", Type: ActivityPrizeTypeThanks, ProbabilityBps: 8000, TotalStock: -1, RemainingStock: -1},
	}
	noThanksPool := []ActivityPrize{
		{Name: "Unlimited Gift", Type: ActivityPrizeTypeManual, ProbabilityBps: 10000, TotalStock: -1, RemainingStock: -1},
	}

	tests := []struct {
		name     string
		fallback ActivityFallbackPrizeConfig
		prizes   []ActivityPrize
		wantErr  bool
	}{
		{
			name:     "disabled without thanks sector allowed",
			fallback: ActivityFallbackPrizeConfig{Enabled: false},
			prizes:   noThanksPool,
			wantErr:  false,
		},
		{
			name: "enabled with non-positive min quota rejected",
			fallback: ActivityFallbackPrizeConfig{
				Enabled:  true,
				MinQuota: 0,
				MaxQuota: 5000,
			},
			prizes:  thanksPool,
			wantErr: true,
		},
		{
			name: "enabled with max below min rejected",
			fallback: ActivityFallbackPrizeConfig{
				Enabled:  true,
				MinQuota: 10000,
				MaxQuota: 5000,
			},
			prizes:  thanksPool,
			wantErr: true,
		},
		{
			name: "enabled exceeding MaxWalletQuota rejected",
			fallback: ActivityFallbackPrizeConfig{
				Enabled:  true,
				MinQuota: 1000,
				MaxQuota: common.MaxWalletQuota,
			},
			prizes:  thanksPool,
			wantErr: true,
		},
		{
			name: "enabled without thanks sector rejected",
			fallback: ActivityFallbackPrizeConfig{
				Enabled:  true,
				Name:     "Consolation",
				MinQuota: 5000,
				MaxQuota: 5000,
			},
			prizes:  noThanksPool,
			wantErr: true,
		},
		{
			name: "enabled with fixed quota and thanks sector allowed",
			fallback: ActivityFallbackPrizeConfig{
				Enabled:  true,
				Name:     "Consolation",
				MinQuota: 5000,
				MaxQuota: 5000,
			},
			prizes:  thanksPool,
			wantErr: false,
		},
		{
			name: "enabled with random quota range and thanks sector allowed",
			fallback: ActivityFallbackPrizeConfig{
				Enabled:     true,
				Name:        "Consolation Range",
				Description: "Guaranteed credit on every spin",
				MinQuota:    5000,
				MaxQuota:    20000,
			},
			prizes:  thanksPool,
			wantErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateActivityFallbackPrize(tc.fallback, tc.prizes)
			if tc.wantErr {
				assert.ErrorIs(t, err, ErrActivityInvalidPrizePool)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestActivityDrawFallbackPrizeFixedRangeDegradeAndFilters(t *testing.T) {
	db := setupActivityTestDB(t)
	user := createActivityTestUser(t, db, "fallback_player", common.RoleCommonUser, 1000)

	now := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	SetActivityNowFuncForTest(func() time.Time { return now })

	prizes, savedCfg, err := ReplaceActivityPrizesWithFallback(
		[]ActivityPrize{
			{Name: "Limited Mug", Type: ActivityPrizeTypeManual, ProbabilityBps: 2000, TotalStock: 1, RemainingStock: 1},
			{Name: "Thanks", Description: "Sector desc", Type: ActivityPrizeTypeThanks, ProbabilityBps: 8000, TotalStock: -1, RemainingStock: -1},
		},
		&ActivityFallbackPrizeConfig{
			Enabled:     true,
			Name:        "Sunshine Bonus",
			Description: "Auto-credited on non-winning spins",
			MinQuota:    5000,
			MaxQuota:    5000,
		},
		1,
	)
	require.NoError(t, err)
	require.Len(t, prizes, 2)
	assert.True(t, savedCfg.FallbackPrizeEnabled)
	assert.Equal(t, "Sunshine Bonus", savedCfg.FallbackPrizeName)

	// Saving basic config must preserve fallback prize configuration.
	cfgAfterBasicSave, err := SaveActivityConfig(&ActivityConfig{
		Visible:        true,
		Title:          "Guaranteed Wheel",
		StartTime:      now.Add(-time.Hour).Unix(),
		EndTime:        now.Add(24 * time.Hour).Unix(),
		DailyFreeDraws: 5,
	})
	require.NoError(t, err)
	assert.True(t, cfgAfterBasicSave.FallbackPrizeEnabled)
	assert.Equal(t, "Sunshine Bonus", cfgAfterBasicSave.FallbackPrizeName)
	assert.Equal(t, 5000, cfgAfterBasicSave.FallbackPrizeMinQuota)
	assert.Equal(t, 5000, cfgAfterBasicSave.FallbackPrizeMaxQuota)

	// Removing thanks sector while fallback is enabled must be rejected even when fallback param is omitted.
	_, err = ReplaceActivityPrizes([]ActivityPrize{
		{Name: "Unlimited Mug", Type: ActivityPrizeTypeManual, ProbabilityBps: 10000, TotalStock: -1, RemainingStock: -1},
	})
	assert.ErrorIs(t, err, ErrActivityInvalidPrizePool)

	// Spin 1: hits Thanks directly -> awards fixed fallback quota (5000).
	res1, err := executeActivityDrawWithRoll(user.Id, func() (int, error) { return 5000, nil })
	require.NoError(t, err)
	assert.False(t, res1.Degraded)
	assert.True(t, res1.Record.IsFallback)
	assert.Equal(t, prizes[1].Id, res1.Record.PrizeId)
	assert.Equal(t, ActivityPrizeTypeThanks, res1.Record.PrizeType)
	assert.Equal(t, "Sunshine Bonus", res1.Record.PrizeName)
	assert.Equal(t, 5000, res1.Record.PrizeQuota)
	assert.Equal(t, ActivityClaimStatusAutoIssued, res1.Record.ClaimStatus)
	assert.Equal(t, "Auto-credited on non-winning spins", res1.Prize.Description)

	// Switch fallback to random range [2000, 8000] with empty name (uses default name).
	_, _, err = ReplaceActivityPrizesWithFallback(
		prizes,
		&ActivityFallbackPrizeConfig{
			Enabled:  true,
			Name:     "",
			MinQuota: 2000,
			MaxQuota: 8000,
		},
		1,
	)
	require.NoError(t, err)

	// Spin 2: wins the only Limited Mug (stock 1 -> 0).
	res2, err := executeActivityDrawWithRoll(user.Id, func() (int, error) { return 100, nil })
	require.NoError(t, err)
	assert.False(t, res2.Record.IsFallback)
	assert.Equal(t, ActivityPrizeTypeManual, res2.Record.PrizeType)

	// Spin 3: rolls Limited Mug again -> stock depleted -> degrades to Thanks -> triggers range fallback!
	res3, err := executeActivityDrawWithFuncs(
		user.Id,
		func() (int, error) { return 100, nil },
		func(minQ, maxQ int) (int, error) {
			assert.Equal(t, 2000, minQ)
			assert.Equal(t, 8000, maxQ)
			return 6500, nil
		},
	)
	require.NoError(t, err)
	assert.True(t, res3.Degraded)
	assert.True(t, res3.Record.IsFallback)
	assert.Equal(t, prizes[0].Id, res3.Record.OriginalPrizeId)
	assert.Equal(t, prizes[1].Id, res3.Record.PrizeId)
	assert.Equal(t, "", res3.Record.PrizeName)
	assert.Equal(t, 6500, res3.Record.PrizeQuota)
	assert.Equal(t, ActivityClaimStatusAutoIssued, res3.Record.ClaimStatus)
	assert.Equal(t, "Sector desc", res3.Prize.Description)

	// Verify wallet credited accurately: 1000 + 5000 + 6500 = 12500.
	var reloaded User
	require.NoError(t, db.First(&reloaded, user.Id).Error)
	assert.Equal(t, 12500, reloaded.Quota)

	// Disable fallback -> Spin 4 lands on Thanks with NO reward.
	_, _, err = ReplaceActivityPrizesWithFallback(
		prizes,
		&ActivityFallbackPrizeConfig{
			Enabled:  false,
			MinQuota: 2000,
			MaxQuota: 8000,
		},
		1,
	)
	require.NoError(t, err)

	res4, err := executeActivityDrawWithRoll(user.Id, func() (int, error) { return 5000, nil })
	require.NoError(t, err)
	assert.False(t, res4.Record.IsFallback)
	assert.Equal(t, ActivityPrizeTypeThanks, res4.Record.PrizeType)
	assert.Equal(t, ActivityClaimStatusNone, res4.Record.ClaimStatus)
	assert.Equal(t, 0, res4.Record.PrizeQuota)

	// Verify only_winners includes manual + fallback records (3 total), excludes plain Thanks (res4).
	pageInfo := &common.PageInfo{Page: 1, PageSize: 20}
	userWinners, userWinnerTotal, err := GetUserActivityRecords(user.Id, true, pageInfo)
	require.NoError(t, err)
	assert.Equal(t, int64(3), userWinnerTotal)
	assert.Len(t, userWinners, 3)

	adminWinners, adminWinnerTotal, err := GetAdminActivityRecords(ActivityAdminRecordFilter{
		OnlyWinners: true,
		RoundId:     1,
	}, pageInfo)
	require.NoError(t, err)
	assert.Equal(t, int64(3), adminWinnerTotal)
	assert.Len(t, adminWinners, 3)

	// All records returns all 4 spins.
	_, allTotal, err := GetUserActivityRecords(user.Id, false, pageInfo)
	require.NoError(t, err)
	assert.Equal(t, int64(4), allTotal)

	// Wallet overflow guard: re-enable fallback when user wallet is near MaxWalletQuota -> rolls back draw.
	_, _, err = ReplaceActivityPrizesWithFallback(
		prizes,
		&ActivityFallbackPrizeConfig{
			Enabled:  true,
			Name:     "Overflow Check",
			MinQuota: 1000,
			MaxQuota: 1000,
		},
		1,
	)
	require.NoError(t, err)
	require.NoError(t, db.Model(&User{}).Where("id = ?", user.Id).Update("quota", common.MaxWalletQuota-500).Error)

	beforeSummary, err := GetActivityUserDrawSummary(user.Id, nil)
	require.NoError(t, err)
	_, err = executeActivityDrawWithRoll(user.Id, func() (int, error) { return 5000, nil })
	assert.ErrorIs(t, err, ErrTopUpQuotaLimitExceeded)
	afterSummary, err := GetActivityUserDrawSummary(user.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, beforeSummary.DailyFreeRemaining, afterSummary.DailyFreeRemaining, "failed wallet credit must roll back draw consumption")
}

func TestActivityTitleAndMenuTitleSync(t *testing.T) {
	_ = setupActivityTestDB(t)

	// Saving Title with an empty or mismatched MenuTitle syncs both to Title.
	saved, err := SaveActivityConfig(&ActivityConfig{
		Visible:   false,
		Title:     "新春鸿运大转盘",
		MenuTitle: "旧菜单名",
	})
	require.NoError(t, err)
	assert.Equal(t, "新春鸿运大转盘", saved.Title)
	assert.Equal(t, "新春鸿运大转盘", saved.MenuTitle)
	assert.Equal(t, "新春鸿运大转盘", GetActivityStatusSummary().MenuTitle)

	// Legacy caller supplying only MenuTitle mirrors it into Title.
	savedLegacy, err := SaveActivityConfig(&ActivityConfig{
		Visible:   false,
		Title:     "",
		MenuTitle: "Spring Wheel",
	})
	require.NoError(t, err)
	assert.Equal(t, "Spring Wheel", savedLegacy.Title)
	assert.Equal(t, "Spring Wheel", savedLegacy.MenuTitle)
	assert.Equal(t, "Spring Wheel", GetActivityStatusSummary().MenuTitle)
}

func TestActivityCreateZeroStockPrizesAndAdminThanksFilter(t *testing.T) {
	db := setupActivityTestDB(t)
	now := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	SetActivityNowFuncForTest(func() time.Time { return now })

	user := &User{
		Username: "zero_stock_player",
		Password: "secret",
		Role:     common.RoleCommonUser,
		Status:   common.UserStatusEnabled,
		Group:    "default",
		AffCode:  "zsp1",
	}
	require.NoError(t, db.Create(user).Error)

	// P0-1 regression: creating new limited-stock prizes with total_stock=0 or remaining_stock=0
	// must persist literal 0 rather than falling back to -1 (unlimited or invalid negative stock).
	created, err := ReplaceActivityPrizes([]ActivityPrize{
		{
			Name:           "Zero Total Gift",
			Type:           ActivityPrizeTypeManual,
			ProbabilityBps: 5000,
			TotalStock:     0,
			RemainingStock: 0,
			UnlimitedStock: false,
		},
		{
			Name:           "Depleted Gift",
			Type:           ActivityPrizeTypeManual,
			ProbabilityBps: 5000,
			TotalStock:     1,
			RemainingStock: 0,
			UnlimitedStock: false,
		},
		{
			Name:           "Thanks",
			Type:           ActivityPrizeTypeThanks,
			ProbabilityBps: 0,
			TotalStock:     -1,
			RemainingStock: -1,
			UnlimitedStock: true,
		},
	})
	require.NoError(t, err)
	require.Len(t, created, 3)

	assert.Equal(t, 0, created[0].TotalStock)
	assert.Equal(t, 0, created[0].RemainingStock)
	assert.False(t, created[0].UnlimitedStock)

	assert.Equal(t, 1, created[1].TotalStock)
	assert.Equal(t, 0, created[1].RemainingStock)
	assert.False(t, created[1].UnlimitedStock)

	_, err = SaveActivityConfig(&ActivityConfig{
		Visible:        true,
		Title:          "Zero Stock Wheel",
		StartTime:      now.Add(-time.Hour).Unix(),
		EndTime:        now.Add(time.Hour).Unix(),
		DailyFreeDraws: 2,
	})
	require.NoError(t, err)

	// Drawing against a newly created 0-remaining prize must degrade cleanly to Thanks without pool errors.
	drawRes, err := executeActivityDrawWithRoll(user.Id, func() (int, error) { return 6000, nil })
	require.NoError(t, err)
	assert.True(t, drawRes.Degraded)
	assert.Equal(t, ActivityPrizeTypeThanks, drawRes.Record.PrizeType)
	assert.Equal(t, ActivityClaimStatusNone, drawRes.Record.ClaimStatus)

	// P1-1 regression: explicit claim_status=0 (Thanks) must still return Thanks records even if OnlyWinners=true.
	thanksStatus := ActivityClaimStatusNone
	records, total, err := GetAdminActivityRecords(ActivityAdminRecordFilter{
		OnlyWinners: true,
		ClaimStatus: &thanksStatus,
	}, &common.PageInfo{Page: 1, PageSize: 20})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, records, 1)
	assert.Equal(t, drawRes.Record.Id, records[0].Id)
}
