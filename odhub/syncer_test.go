package odhub

import (
	"context"
	"fmt"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openODHubTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)

	oldModelDB := model.DB
	oldHubDB := getDB()
	oldMainDBType := common.MainDatabaseType()
	oldMemCache := common.MemoryCacheEnabled
	oldOptionMap := common.OptionMap

	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	common.MemoryCacheEnabled = false
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	model.DB = db

	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.Option{}, &model.Task{}, &model.BillingCorrectionRule{}))
	require.NoError(t, Init(db))

	t.Cleanup(func() {
		model.DB = oldModelDB
		setDB(oldHubDB)
		common.SetMainDatabaseType(oldMainDBType)
		common.MemoryCacheEnabled = oldMemCache
		common.OptionMap = oldOptionMap
		model.RegisterChannelAbilityPairsHook(nil)
		model.RegisterProtectedChannelIDsHook(nil)
		setSnapshot(nil)
	})
	return db
}

// stubProfileB is a second test profile used to verify per-model group isolation
// without Cartesian product leakage across groups.
type stubProfileB struct{}

func (stubProfileB) UpstreamModelID() string { return "test-od-model-b" }
func (stubProfileB) DisplayName() string     { return "Test OD Model B" }
func (stubProfileB) MediaKind() MediaKind    { return MediaKindVideo }
func (stubProfileB) BasePriceSpecKey() string {
	return "1080p"
}
func (stubProfileB) DefaultSitePricing() map[string]float64 {
	return map[string]float64{"1080p": 0.10}
}
func (stubProfileB) DefaultCapabilities() map[string]any { return map[string]any{} }
func (stubProfileB) EstimateProbeSpecs() []EstimateProbeSpec {
	return []EstimateProbeSpec{{SpecKey: "1080p", Label: "1080p", Unit: "second", Payload: map[string]any{"model": "test-od-model-b"}}}
}
func (stubProfileB) NormalizeRequest(_ context.Context, _ *UnifiedInput) (*NormalizedRequest, *dto.TaskError) {
	return &NormalizedRequest{UpstreamModel: "test-od-model-b", Resolution: "1080p", Duration: 5}, nil
}
func (stubProfileB) ComputeBillingRatios(_ *NormalizedRequest, _ *ODHubModel) (map[string]float64, error) {
	return map[string]float64{"seconds": 5, "resolution": 1.0}, nil
}
func (stubProfileB) BuildUpstreamPayload(_ *NormalizedRequest, _ []UploadedAsset) (map[string]any, error) {
	return map[string]any{"model": "test-od-model-b"}, nil
}

func TestPerModelAbilityIsolationAndFixAbilityRegression(t *testing.T) {
	RegisterProfile(stubProfileB{})
	t.Cleanup(func() {
		profileRegistryMu.Lock()
		delete(profileRegistry, "test-od-model-b")
		profileRegistryMu.Unlock()
	})

	db := openODHubTestDB(t)

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.APIKeys = "sk-test-key-1"
	require.NoError(t, SaveConfig(db, cfg))

	m1, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m1.PublicModel = "kling-4.5"
	m1.Enabled = true
	m1.SetGroups([]string{"vip"})
	m1.SetSitePricing(map[string]float64{"480p": 0.07, "1080p": 0.25})
	require.NoError(t, SaveModel(db, m1))

	m2, err := GetModelByUpstream(db, "test-od-model-b")
	require.NoError(t, err)
	m2.PublicModel = "test-od-model-b"
	m2.Enabled = true
	m2.SetGroups([]string{"default"})
	m2.SetSitePricing(map[string]float64{"1080p": 0.12})
	require.NoError(t, SaveModel(db, m2))

	syncRes, err := SyncManagedResources(db)
	require.NoError(t, err)
	require.Greater(t, syncRes.ManagedChannelID, 0)
	assert.Equal(t, common.ChannelStatusEnabled, syncRes.ManagedChannelStatus)
	assert.Equal(t, 2, syncRes.EnabledModelCount)
	assert.Equal(t, 2, syncRes.AbilityCount)

	// Verify exact 2 ability rows (no Cartesian 2x2=4 leakage).
	var abilities []model.Ability
	require.NoError(t, db.Where("channel_id = ?", syncRes.ManagedChannelID).Order("model asc").Find(&abilities).Error)
	require.Len(t, abilities, 2)
	assert.Equal(t, "kling-4.5", abilities[0].Model)
	assert.Equal(t, "vip", abilities[0].Group)
	assert.True(t, abilities[0].Enabled)
	assert.Equal(t, "test-od-model-b", abilities[1].Model)
	assert.Equal(t, "default", abilities[1].Group)
	assert.True(t, abilities[1].Enabled)

	// Verify channel ModelMapping and ModelPrice sync.
	var ch model.Channel
	require.NoError(t, db.First(&ch, syncRes.ManagedChannelID).Error)
	assert.Equal(t, constant.ChannelTypeOpenDesign, ch.Type)
	assert.Equal(t, ManagedChannelTag, ch.GetTag())
	require.NotNil(t, ch.ModelMapping)
	assert.Contains(t, *ch.ModelMapping, `"kling-4.5":"kling-4.5-preview"`)

	price, ok := ratio_setting.GetModelPrice("kling-4.5", false)
	assert.True(t, ok)
	assert.InDelta(t, 0.25, price, 1e-9)

	// Regression check: FixAbility() must keep the exact 2 per-model pairs.
	_, _, fixErr := model.FixAbility()
	require.NoError(t, fixErr)

	var afterFix []model.Ability
	require.NoError(t, db.Where("channel_id = ?", syncRes.ManagedChannelID).Order("model asc").Find(&afterFix).Error)
	require.Len(t, afterFix, 2)
	assert.Equal(t, "vip", afterFix[0].Group)
	assert.Equal(t, "kling-4.5", afterFix[0].Model)
	assert.Equal(t, "default", afterFix[1].Group)
	assert.Equal(t, "test-od-model-b", afterFix[1].Model)

	// Regression check with MemoryCacheEnabled=true: InitChannelCache() must also
	// respect exact per-model pairs without Cartesian group leakage.
	common.MemoryCacheEnabled = true
	model.InitChannelCache()

	chVip, err := model.GetRandomSatisfiedChannel("vip", "kling-4.5", 0, "")
	require.NoError(t, err)
	assert.Equal(t, syncRes.ManagedChannelID, chVip.Id)

	chDefaultB, err := model.GetRandomSatisfiedChannel("default", "test-od-model-b", 0, "")
	require.NoError(t, err)
	assert.Equal(t, syncRes.ManagedChannelID, chDefaultB.Id)

	chLeakDefault, errLeakDefault := model.GetRandomSatisfiedChannel("default", "kling-4.5", 0, "")
	require.NoError(t, errLeakDefault)
	assert.Nil(t, chLeakDefault, "vip-only model must not leak into default group in memory cache")

	chLeakVip, errLeakVip := model.GetRandomSatisfiedChannel("vip", "test-od-model-b", 0, "")
	require.NoError(t, errLeakVip)
	assert.Nil(t, chLeakVip, "default-only model must not leak into vip group in memory cache")
}

func TestSyncManagedMultiKeyAndDeleteDisabledProtection(t *testing.T) {
	db := openODHubTestDB(t)

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.APIKeys = "sk-key-a\nsk-key-b\n"
	require.NoError(t, SaveConfig(db, cfg))

	m1, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m1.Enabled = true
	m1.SetGroups([]string{"default"})
	require.NoError(t, SaveModel(db, m1))

	res, err := SyncManagedResources(db)
	require.NoError(t, err)

	var ch model.Channel
	require.NoError(t, db.First(&ch, res.ManagedChannelID).Error)
	assert.True(t, ch.ChannelInfo.IsMultiKey)
	assert.Equal(t, 2, ch.ChannelInfo.MultiKeySize)

	// Simulate key 0 ("sk-key-a") disabled, then reorder keys so "sk-key-a" moves to index 1.
	ch.ChannelInfo.MultiKeyStatusList = map[int]int{0: common.ChannelStatusAutoDisabled}
	ch.ChannelInfo.MultiKeyDisabledReason = map[int]string{0: "rate_limited"}
	require.NoError(t, db.Save(&ch).Error)

	cfg, err = GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.APIKeys = "sk-key-b\nsk-key-a\nsk-key-c"
	require.NoError(t, SaveConfig(db, cfg))

	_, err = SyncManagedResources(db)
	require.NoError(t, err)
	require.NoError(t, db.First(&ch, res.ManagedChannelID).Error)
	assert.True(t, ch.ChannelInfo.IsMultiKey)
	assert.Equal(t, 3, ch.ChannelInfo.MultiKeySize)
	assert.Equal(t, common.ChannelStatusAutoDisabled, ch.ChannelInfo.MultiKeyStatusList[1])
	assert.Equal(t, "rate_limited", ch.ChannelInfo.MultiKeyDisabledReason[1])
	_, hasIdx0 := ch.ChannelInfo.MultiKeyStatusList[0]
	assert.False(t, hasIdx0)

	// Simulate runtime usage and response-time counters accumulated on the managed channel,
	// then sync again and verify SyncManagedResources does not clobber them.
	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", res.ManagedChannelID).Updates(map[string]any{
		"used_quota":    123456,
		"response_time": 420,
	}).Error)

	// Shrink to single key and disable OD Hub; managed channel must survive DeleteDisabledChannel.
	cfg, err = GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = false
	cfg.APIKeys = "sk-only-one"
	require.NoError(t, SaveConfig(db, cfg))

	_, err = SyncManagedResources(db)
	require.NoError(t, err)
	require.NoError(t, db.First(&ch, res.ManagedChannelID).Error)
	assert.False(t, ch.ChannelInfo.IsMultiKey)
	assert.Equal(t, common.ChannelStatusManuallyDisabled, ch.Status)
	assert.Equal(t, int64(123456), ch.UsedQuota, "sync must preserve runtime used_quota counter")
	assert.Equal(t, 420, ch.ResponseTime, "sync must preserve runtime response_time")

	// Create an unrelated disabled channel and call DeleteDisabledChannel().
	unrelated := model.Channel{
		Type:   constant.ChannelTypeOpenAI,
		Name:   "unrelated-disabled",
		Key:    "sk-unrelated",
		Status: common.ChannelStatusManuallyDisabled,
		Models: "gpt-4o",
		Group:  "default",
	}
	require.NoError(t, db.Create(&unrelated).Error)

	deleted, err := model.DeleteDisabledChannel()
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted)

	var remaining int64
	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", res.ManagedChannelID).Count(&remaining).Error)
	assert.Equal(t, int64(1), remaining, "managed OD channel must not be deleted by DeleteDisabledChannel")

	// Simulate a stale/zero ManagedChannelID overwrite and verify SyncManagedResources
	// adopts & heals the existing managed channel instead of creating a duplicate.
	cfg, err = GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.ManagedChannelID = 0
	cfg.Enabled = true
	require.NoError(t, SaveConfig(db, cfg))

	healed, err := SyncManagedResources(db)
	require.NoError(t, err)
	assert.Equal(t, res.ManagedChannelID, healed.ManagedChannelID)
	assert.Equal(t, common.ChannelStatusEnabled, healed.ManagedChannelStatus)

	var odChannelCount int64
	require.NoError(t, db.Model(&model.Channel{}).
		Where("type = ? AND tag = ?", constant.ChannelTypeOpenDesign, ManagedChannelTag).
		Count(&odChannelCount).Error)
	assert.Equal(t, int64(1), odChannelCount, "must never create duplicate managed OD channels")

	reloadedCfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	assert.Equal(t, res.ManagedChannelID, reloadedCfg.ManagedChannelID)

	// Stale in-memory snapshot (ManagedChannelID=0, simulating another node before
	// SyncCacheLoop runs) MUST still identify & protect the managed channel via DB fallback.
	setSnapshot(buildSnapshot(&ODHubConfig{ID: SingletonConfigID, ManagedChannelID: 0}, nil))
	assert.True(t, IsManagedChannel(res.ManagedChannelID), "stale zero snapshot must still guard managed channel via DB fallback")

	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", res.ManagedChannelID).Update("status", common.ChannelStatusManuallyDisabled).Error)
	deletedWithStaleSnap, err := model.DeleteDisabledChannel()
	require.NoError(t, err)
	assert.Equal(t, int64(0), deletedWithStaleSnap, "DeleteDisabledChannel must spare managed OD channel even with stale snapshot")
}

func TestSyncManagedChannelGroupColumnFitsVarchar64AndSubSecondCacheSync(t *testing.T) {
	db := openODHubTestDB(t)

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.APIKeys = "sk-key-many-groups"
	require.NoError(t, SaveConfig(db, cfg))

	manyGroups := []string{
		"alpha-enterprise-group",
		"beta-production-group",
		"gamma-video-studio",
		"delta-partner-access",
	}
	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	m.SetGroups(manyGroups)
	require.NoError(t, SaveModel(db, m))

	res, err := SyncManagedResources(db)
	require.NoError(t, err)
	assert.Equal(t, len(manyGroups), res.AbilityCount)

	// channels.group must fit within varchar(64) for MySQL/PostgreSQL compatibility
	// while abilities retain every single group via abilityPairsForChannel.
	var ch model.Channel
	require.NoError(t, db.First(&ch, res.ManagedChannelID).Error)
	assert.LessOrEqual(t, len(ch.Group), maxChannelGroupColumnLen)
	assert.NotEmpty(t, ch.Group)

	var abilities []model.Ability
	require.NoError(t, db.Where("channel_id = ?", res.ManagedChannelID).Find(&abilities).Error)
	require.Len(t, abilities, len(manyGroups))
	gotGroups := make([]string, 0, len(abilities))
	for _, a := range abilities {
		gotGroups = append(gotGroups, a.Group)
	}
	assert.ElementsMatch(t, manyGroups, gotGroups)

	// Sub-second multi-node sync: mutate site pricing in DB while keeping the exact same updated_at second.
	snapBefore := GetSnapshot()
	fixedTS := snapBefore.ModelsByUpstream[Kling45ModelID].UpdatedAt
	newPricingJSON := `{"480p":0.0911,"1080p":0.3123}`
	require.NoError(t, db.Model(&ODHubModel{}).
		Where("upstream_model = ?", Kling45ModelID).
		Updates(map[string]any{
			"site_pricing_json": newPricingJSON,
			"updated_at":        fixedTS,
		}).Error)

	assert.True(t, syncCacheOnce(db), "syncCacheOnce must detect content changes even within the same Unix second")
	assert.InDelta(t, 0.3123, GetSnapshot().ModelsByUpstream[Kling45ModelID].GetSitePricing()["1080p"], 1e-9)
	assert.False(t, syncCacheOnce(db), "second syncCacheOnce with no DB change should be a no-op")
}
