package odhub

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"gorm.io/gorm"
)

var syncMu sync.Mutex

// SyncResult summarizes the outcome of syncing OD Hub state into new-api's
// managed channel, ability table, and ModelPrice option.
type SyncResult struct {
	ManagedChannelID     int                 `json:"managed_channel_id"`
	ManagedChannelStatus int                 `json:"managed_channel_status"`
	EnabledModelCount    int                 `json:"enabled_model_count"`
	AbilityCount         int                 `json:"ability_count"`
	SyncedPrices         map[string]float64  `json:"synced_prices"`
	ConflictingModels    map[string][]string `json:"conflicting_models,omitempty"`
}

// SyncManagedResources atomically reconciles the managed ChannelTypeOpenDesign channel,
// per-model Ability pairs, ModelPrice entries, and in-memory caches while preserving
// existing multi-key disabled statuses across reorders.
func SyncManagedResources(db *gorm.DB) (*SyncResult, error) {
	return SyncManagedResourcesWithOptions(db, false)
}

// SyncManagedResourcesWithOptions reconciles managed resources and optionally clears
// disabled multi-key statuses (e.g., when an admin replaces keys or requests a reset).
func SyncManagedResourcesWithOptions(db *gorm.DB, resetKeyStatuses bool) (*SyncResult, error) {
	syncMu.Lock()
	defer syncMu.Unlock()

	if db == nil {
		db = getDB()
	}
	if db == nil {
		return nil, errors.New("database is nil")
	}

	cfg, err := GetOrCreateConfig(db)
	if err != nil {
		return nil, err
	}
	models, err := ListModels(db)
	if err != nil {
		return nil, err
	}

	enabledModels := make([]*ODHubModel, 0, len(models))
	publicModelSet := make(map[string]struct{})
	publicModels := make([]string, 0)
	groupSet := make(map[string]struct{})
	groupsUnion := make([]string, 0)
	modelMapping := make(map[string]string)
	abilityPairCount := 0
	syncedPrices := make(map[string]float64)

	for _, m := range models {
		if !m.Enabled || !m.AdapterSupported {
			continue
		}
		pub := strings.TrimSpace(m.PublicModel)
		if pub == "" {
			pub = strings.TrimSpace(m.UpstreamModel)
		}
		if pub == "" {
			continue
		}
		enabledModels = append(enabledModels, m)
		if _, ok := publicModelSet[pub]; !ok {
			publicModelSet[pub] = struct{}{}
			publicModels = append(publicModels, pub)
		}
		if pub != m.UpstreamModel {
			modelMapping[pub] = m.UpstreamModel
		}
		for _, g := range m.GetGroups() {
			abilityPairCount++
			if _, ok := groupSet[g]; !ok {
				groupSet[g] = struct{}{}
				groupsUnion = append(groupsUnion, g)
			}
		}

		if profile := GetProfile(m.UpstreamModel); profile != nil {
			baseKey := profile.BasePriceSpecKey()
			sitePricing := m.GetSitePricing()
			if basePrice, ok := sitePricing[baseKey]; ok && isPositiveFinite(basePrice) {
				syncedPrices[pub] = basePrice
			}
		}
	}

	sort.Strings(publicModels)
	sort.Strings(groupsUnion)

	keys := cfg.ParseAPIKeys()
	keysJoined := strings.Join(keys, "\n")

	targetStatus := common.ChannelStatusManuallyDisabled
	if cfg.Enabled && len(enabledModels) > 0 && len(keys) > 0 {
		targetStatus = common.ChannelStatusEnabled
	}

	groupStr := formatManagedChannelGroupColumn(groupsUnion)
	modelsStr := strings.Join(publicModels, ",")

	var mappingStr string
	if len(modelMapping) > 0 {
		if b, mErr := common.Marshal(modelMapping); mErr == nil {
			mappingStr = string(b)
		}
	}

	oldProxy := ""
	var managedChannel model.Channel
	channelID := cfg.ManagedChannelID
	// Resolve existing managed channel ID before starting the DB transaction so we
	// can acquire its per-channel polling lock without nesting lock acquisition
	// inside an open transaction. Verify row existence so a stale ManagedChannelID
	// still locks the real tagged channel healed inside the transaction.
	lockChannelID := 0
	if channelID > 0 {
		var existingRef model.Channel
		if err := db.Select("id").Where("id = ?", channelID).First(&existingRef).Error; err == nil && existingRef.Id > 0 {
			lockChannelID = existingRef.Id
		}
	}
	if lockChannelID <= 0 {
		var tagged model.Channel
		if err := db.Select("id").
			Where("type = ? AND tag = ?", constant.ChannelTypeOpenDesign, ManagedChannelTag).
			Order("id asc").First(&tagged).Error; err == nil && tagged.Id > 0 {
			lockChannelID = tagged.Id
		}
	}
	if lockChannelID > 0 {
		pollingLock := model.GetChannelPollingLock(lockChannelID)
		pollingLock.Lock()
		defer pollingLock.Unlock()
	}

	txErr := db.Transaction(func(tx *gorm.DB) error {
		var existing *model.Channel
		if channelID > 0 {
			var found model.Channel
			if err := tx.Where("id = ?", channelID).First(&found).Error; err == nil {
				existing = &found
				oldProxy = found.GetSetting().Proxy
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		// Fallback lookup by reserved managed tag so a stale/zero ManagedChannelID
		// never orphans an existing managed channel or creates a duplicate.
		if existing == nil {
			var found model.Channel
			if err := tx.Where("type = ? AND tag = ?", constant.ChannelTypeOpenDesign, ManagedChannelTag).
				Order("id asc").First(&found).Error; err == nil {
				existing = &found
				oldProxy = found.GetSetting().Proxy
				channelID = found.Id
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}

		baseURL := cfg.BaseURL
		tag := ManagedChannelTag
		priority := cfg.ChannelPriority
		weight := cfg.ChannelWeight
		autoBan := 0 // Managed by OD Hub; avoid accidental chat auto-banning.

		if existing == nil {
			ch := model.Channel{
				Type:         constant.ChannelTypeOpenDesign,
				Key:          keysJoined,
				Status:       targetStatus,
				Name:         ManagedChannelName,
				Weight:       &weight,
				Priority:     &priority,
				AutoBan:      &autoBan,
				CreatedTime:  common.GetTimestamp(),
				BaseURL:      &baseURL,
				Models:       modelsStr,
				Group:        groupStr,
				ModelMapping: &mappingStr,
				Tag:          &tag,
			}
			applyMultiKeyState(&ch, nil, keys, resetKeyStatuses)
			applyProxySetting(&ch, cfg.Proxy)

			if err := tx.Create(&ch).Error; err != nil {
				return fmt.Errorf("create managed channel failed: %w", err)
			}
			managedChannel = ch
			channelID = ch.Id
			cfg.ManagedChannelID = channelID
			cfg.UpdatedAt = common.GetTimestamp()
			if err := tx.Model(&ODHubConfig{}).Where("id = ?", cfg.ID).Updates(map[string]any{
				"managed_channel_id": channelID,
				"updated_at":         cfg.UpdatedAt,
			}).Error; err != nil {
				return fmt.Errorf("update managed_channel_id failed: %w", err)
			}
		} else {
			ch := *existing
			ch.Type = constant.ChannelTypeOpenDesign
			ch.Name = ManagedChannelName
			ch.Key = keysJoined
			ch.Status = targetStatus
			ch.BaseURL = &baseURL
			ch.Models = modelsStr
			ch.Group = groupStr
			ch.ModelMapping = &mappingStr
			ch.Tag = &tag
			ch.Priority = &priority
			ch.Weight = &weight
			ch.AutoBan = &autoBan
			applyMultiKeyState(&ch, existing, keys, resetKeyStatuses)
			applyProxySetting(&ch, cfg.Proxy)

			// Update only managed configuration columns so concurrent runtime
			// accounting (used_quota, balance, response_time, test_time) is never clobbered.
			if err := tx.Model(&model.Channel{}).Where("id = ?", existing.Id).
				Select("type", "name", "key", "status", "base_url", "models", "group", "model_mapping", "tag", "priority", "weight", "auto_ban", "channel_info", "setting").
				Updates(&ch).Error; err != nil {
				return fmt.Errorf("update managed channel failed: %w", err)
			}
			managedChannel = ch
			if cfg.ManagedChannelID != ch.Id {
				cfg.ManagedChannelID = ch.Id
				cfg.UpdatedAt = common.GetTimestamp()
				if err := tx.Model(&ODHubConfig{}).Where("id = ?", cfg.ID).Updates(map[string]any{
					"managed_channel_id": ch.Id,
					"updated_at":         cfg.UpdatedAt,
				}).Error; err != nil {
					return fmt.Errorf("heal managed_channel_id failed: %w", err)
				}
			}
		}

		// Update the in-memory snapshot before UpdateAbilities(tx) so the ability
		// hook reads the exact latest per-model groups without issuing an extra DB query.
		setSnapshot(buildSnapshot(cfg, models))

		if err := managedChannel.UpdateAbilities(tx); err != nil {
			return fmt.Errorf("update managed channel abilities failed: %w", err)
		}
		return nil
	})
	if txErr != nil {
		// Restore cache from committed DB state on rollback.
		_ = ReloadCacheWithDB(db)
		return nil, txErr
	}

	// Persist ModelPrice entries for enabled models without clobbering unrelated models.
	if len(syncedPrices) > 0 {
		if err := syncModelPricesOption(syncedPrices); err != nil {
			return nil, fmt.Errorf("sync ModelPrice option failed: %w", err)
		}
	}

	if oldProxy != "" && oldProxy != cfg.Proxy {
		service.InvalidateProxyClient(oldProxy)
	}

	// Refresh core channel/pricing cache and OD hub snapshot.
	if err := ReloadCacheWithDB(db); err != nil {
		return nil, err
	}
	if model.DB != nil {
		model.InitChannelCache()
	}

	conflicts, _ := FindConflictingChannels(db, managedChannel.Id, publicModels)

	return &SyncResult{
		ManagedChannelID:     managedChannel.Id,
		ManagedChannelStatus: managedChannel.Status,
		EnabledModelCount:    len(enabledModels),
		AbilityCount:         abilityPairCount,
		SyncedPrices:         syncedPrices,
		ConflictingModels:    conflicts,
	}, nil
}

func applyMultiKeyState(target *model.Channel, prev *model.Channel, keys []string, resetStatuses bool) {
	if len(keys) <= 1 {
		target.ChannelInfo = model.ChannelInfo{
			IsMultiKey:   false,
			MultiKeySize: 0,
		}
		return
	}

	// Preserve disabled status/reasons by matching previous key strings unless resetStatuses is requested.
	prevStatusByKey := make(map[string]int)
	prevReasonByKey := make(map[string]string)
	prevTimeByKey := make(map[string]int64)
	if !resetStatuses && prev != nil && prev.ChannelInfo.IsMultiKey {
		prevKeys := NormalizeAPIKeyLines(prev.Key)
		for idx, k := range prevKeys {
			if st, ok := prev.ChannelInfo.MultiKeyStatusList[idx]; ok {
				prevStatusByKey[k] = st
			}
			if r, ok := prev.ChannelInfo.MultiKeyDisabledReason[idx]; ok {
				prevReasonByKey[k] = r
			}
			if ts, ok := prev.ChannelInfo.MultiKeyDisabledTime[idx]; ok {
				prevTimeByKey[k] = ts
			}
		}
	}

	newStatus := make(map[int]int)
	newReason := make(map[int]string)
	newTime := make(map[int]int64)
	for idx, k := range keys {
		if st, ok := prevStatusByKey[k]; ok {
			newStatus[idx] = st
		}
		if r, ok := prevReasonByKey[k]; ok {
			newReason[idx] = r
		}
		if ts, ok := prevTimeByKey[k]; ok {
			newTime[idx] = ts
		}
	}

	mode := constant.MultiKeyModePolling
	pollingIdx := 0
	if prev != nil {
		if prev.ChannelInfo.MultiKeyMode != "" {
			mode = prev.ChannelInfo.MultiKeyMode
		}
		if prev.ChannelInfo.MultiKeyPollingIndex >= 0 && prev.ChannelInfo.MultiKeyPollingIndex < len(keys) {
			pollingIdx = prev.ChannelInfo.MultiKeyPollingIndex
		}
	}

	target.ChannelInfo = model.ChannelInfo{
		IsMultiKey:             true,
		MultiKeySize:           len(keys),
		MultiKeyStatusList:     newStatus,
		MultiKeyDisabledReason: newReason,
		MultiKeyDisabledTime:   newTime,
		MultiKeyPollingIndex:   pollingIdx,
		MultiKeyMode:           mode,
	}
}

const maxChannelGroupColumnLen = 64

// formatManagedChannelGroupColumn fits as many complete group names as possible
// into channels.group (gorm:"type:varchar(64)") so MySQL and PostgreSQL never
// reject managed channel updates when models span many groups. Exact per-model
// routing continues to use all groups via abilityPairsForChannel.
func formatManagedChannelGroupColumn(groups []string) string {
	var b strings.Builder
	for _, g := range groups {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		sepLen := 0
		if b.Len() > 0 {
			sepLen = 1
		}
		if b.Len()+sepLen+len(g) > maxChannelGroupColumnLen {
			break
		}
		if sepLen > 0 {
			b.WriteByte(',')
		}
		b.WriteString(g)
	}
	if b.Len() == 0 {
		return "default"
	}
	return b.String()
}

func applyProxySetting(ch *model.Channel, proxy string) {
	setting := dto.ChannelSettings{}
	if ch.Setting != nil && strings.TrimSpace(*ch.Setting) != "" {
		_ = common.UnmarshalJsonStr(*ch.Setting, &setting)
	}
	setting.Proxy = strings.TrimSpace(proxy)
	if b, err := common.Marshal(setting); err == nil {
		s := string(b)
		ch.Setting = &s
	}
}

func syncModelPricesOption(updates map[string]float64) error {
	prices := ratio_setting.GetModelPriceCopy()
	if prices == nil {
		prices = make(map[string]float64, len(updates))
	}
	for modelName, price := range updates {
		if strings.TrimSpace(modelName) != "" && isPositiveFinite(price) {
			prices[modelName] = price
		}
	}
	jsonBytes, err := common.Marshal(prices)
	if err != nil {
		return err
	}
	if model.DB != nil {
		if err := model.UpdateOption("ModelPrice", string(jsonBytes)); err != nil {
			return err
		}
	} else {
		if err := ratio_setting.UpdateModelPriceByJSONString(string(jsonBytes)); err != nil {
			return err
		}
	}
	ratio_setting.InvalidateExposedDataCache()
	return nil
}
