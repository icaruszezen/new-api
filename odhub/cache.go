package odhub

import (
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"

	"gorm.io/gorm"
)

const (
	ManagedChannelName = "[OD 托管] OpenDesign Hub"
	ManagedChannelTag  = "od-hub-managed"
)

var ErrManagedChannelReadOnly = errors.New("该渠道由「OD配置」中心自动托管，请前往「OD配置」页面管理")

// Snapshot is an immutable point-in-time view of OD Hub config and models
// read on the relay hot path with zero DB queries.
type Snapshot struct {
	Config           ODHubConfig
	ManagedChannelID int
	Models           []*ODHubModel
	EnabledModels    []*ODHubModel
	ModelsByUpstream map[string]*ODHubModel
	ModelsByPublic   map[string]*ODHubModel
	Version          int64
}

var (
	cacheMu       sync.RWMutex
	cacheSnapshot *Snapshot
)

func buildSnapshot(cfg *ODHubConfig, models []*ODHubModel) *Snapshot {
	snap := &Snapshot{
		Models:           make([]*ODHubModel, 0, len(models)),
		EnabledModels:    make([]*ODHubModel, 0, len(models)),
		ModelsByUpstream: make(map[string]*ODHubModel, len(models)),
		ModelsByPublic:   make(map[string]*ODHubModel, len(models)),
	}
	if cfg != nil {
		snap.Config = *cfg
		snap.ManagedChannelID = cfg.ManagedChannelID
		snap.Version = cfg.UpdatedAt
	}
	for _, m := range models {
		if m == nil {
			continue
		}
		copyModel := *m
		copyModel.AdapterSupported = IsProfileSupported(copyModel.UpstreamModel)
		snap.Models = append(snap.Models, &copyModel)
		snap.ModelsByUpstream[copyModel.UpstreamModel] = &copyModel
		if copyModel.PublicModel != "" {
			existing, exists := snap.ModelsByPublic[copyModel.PublicModel]
			if !exists || (copyModel.Enabled && copyModel.AdapterSupported && !(existing.Enabled && existing.AdapterSupported)) {
				snap.ModelsByPublic[copyModel.PublicModel] = &copyModel
			}
		}
		if copyModel.Enabled && copyModel.AdapterSupported {
			snap.EnabledModels = append(snap.EnabledModels, &copyModel)
		}
		if copyModel.UpdatedAt > snap.Version {
			snap.Version = copyModel.UpdatedAt
		}
	}
	return snap
}

func setSnapshot(snap *Snapshot) {
	cacheMu.Lock()
	cacheSnapshot = snap
	cacheMu.Unlock()
}

// GetSnapshot returns the latest in-memory Snapshot (never nil).
func GetSnapshot() *Snapshot {
	cacheMu.RLock()
	snap := cacheSnapshot
	cacheMu.RUnlock()
	if snap != nil {
		return snap
	}
	return buildSnapshot(nil, nil)
}

// ReloadCache reloads OD Hub config and models from DB and atomically replaces the snapshot.
func ReloadCache() error {
	return ReloadCacheWithDB(getDB())
}

// ReloadCacheWithDB reloads the snapshot using the provided DB handle.
func ReloadCacheWithDB(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	cfg, err := GetOrCreateConfig(db)
	if err != nil {
		return err
	}
	models, err := ListModels(db)
	if err != nil {
		return err
	}
	setSnapshot(buildSnapshot(cfg, models))
	return nil
}

// SyncCacheLoop periodically checks whether DB state changed on another node
// and reloads the in-memory snapshot if needed.
func SyncCacheLoop(frequencySeconds int) {
	if frequencySeconds <= 0 {
		frequencySeconds = 60
	}
	ticker := time.NewTicker(time.Duration(frequencySeconds) * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		syncCacheOnce(getDB())
	}
}

func syncCacheOnce(db *gorm.DB) bool {
	if db == nil {
		return false
	}
	cfg, err := GetOrCreateConfig(db)
	if err != nil {
		common.SysLog("odhub: failed to reload config during sync: " + err.Error())
		return false
	}
	models, err := ListModels(db)
	if err != nil {
		common.SysLog("odhub: failed to reload models during sync: " + err.Error())
		return false
	}
	next := buildSnapshot(cfg, models)
	if snapshotsEqual(GetSnapshot(), next) {
		return false
	}
	setSnapshot(next)
	if common.MemoryCacheEnabled && model.DB != nil {
		model.InitChannelCache()
	}
	return true
}

func snapshotsEqual(a, b *Snapshot) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Config != b.Config || len(a.Models) != len(b.Models) {
		return false
	}
	for i := range a.Models {
		if a.Models[i] == nil || b.Models[i] == nil {
			if a.Models[i] != b.Models[i] {
				return false
			}
			continue
		}
		if *a.Models[i] != *b.Models[i] {
			return false
		}
	}
	return true
}

// GetCachedModelByPublicOrUpstream resolves a public model alias or upstream ID from cache,
// preferring enabled & supported models when names overlap with disabled entries.
func GetCachedModelByPublicOrUpstream(name string) *ODHubModel {
	key := strings.TrimSpace(name)
	if key == "" {
		return nil
	}
	snap := GetSnapshot()
	pubMatch := snap.ModelsByPublic[key]
	upMatch := snap.ModelsByUpstream[key]
	if pubMatch != nil && pubMatch.Enabled && pubMatch.AdapterSupported {
		return pubMatch
	}
	if upMatch != nil && upMatch.Enabled && upMatch.AdapterSupported {
		return upMatch
	}
	if pubMatch != nil {
		return pubMatch
	}
	return upMatch
}

// Reset clears in-memory state and DB binding (intended for test cleanup).
func Reset() {
	setDB(nil)
	setSnapshot(nil)
	model.RegisterChannelAbilityPairsHook(nil)
	model.RegisterProtectedChannelIDsHook(nil)
}

// IsManagedChannel returns true if channelID is the OD Hub managed channel.
// It checks the in-memory snapshot first and falls back to DB (config ID +
// reserved managed tag) when initialized so stale multi-node caches or
// unhealed ManagedChannelID values cannot bypass read-only channel guards.
func IsManagedChannel(channelID int) bool {
	if channelID <= 0 {
		return false
	}
	cacheMu.RLock()
	snap := cacheSnapshot
	cacheMu.RUnlock()
	if snap != nil && snap.ManagedChannelID > 0 && snap.ManagedChannelID == channelID {
		return true
	}
	// Only fall back to DB when odhub has been initialized with an explicit DB handle.
	hubDBMu.RLock()
	db := hubDB
	hubDBMu.RUnlock()
	if db == nil {
		return false
	}
	var cfg ODHubConfig
	if err := db.Select("managed_channel_id").Where("id = ?", SingletonConfigID).First(&cfg).Error; err == nil {
		if cfg.ManagedChannelID > 0 && cfg.ManagedChannelID == channelID {
			return true
		}
	}
	var count int64
	if err := db.Model(&model.Channel{}).
		Where("id = ? AND type = ? AND tag = ?", channelID, constant.ChannelTypeOpenDesign, ManagedChannelTag).
		Count(&count).Error; err == nil && count > 0 {
		return true
	}
	return false
}

// IsManagedChannelTag returns true when tag matches the reserved OD Hub managed tag.
func IsManagedChannelTag(tag string) bool {
	return strings.TrimSpace(tag) == ManagedChannelTag
}

// GuardManagedChannel returns ErrManagedChannelReadOnly if channelID is managed by OD Hub.
func GuardManagedChannel(channelID int) error {
	if IsManagedChannel(channelID) {
		return ErrManagedChannelReadOnly
	}
	return nil
}

// GuardManagedChannels checks a slice of channel IDs and returns ErrManagedChannelReadOnly
// if any ID is managed by OD Hub.
func GuardManagedChannels(ids []int) error {
	for _, id := range ids {
		if IsManagedChannel(id) {
			return ErrManagedChannelReadOnly
		}
	}
	return nil
}

// abilityPairsForChannel implements model.RegisterChannelAbilityPairsHook using only
// in-memory snapshot state so it is safe to call inside DB transactions and FixAbility().
func abilityPairsForChannel(channel *model.Channel) ([]model.AbilityPair, bool) {
	if channel == nil || channel.Type != constant.ChannelTypeOpenDesign {
		return nil, false
	}
	snap := GetSnapshot()
	isManaged := (snap.ManagedChannelID > 0 && channel.Id == snap.ManagedChannelID) ||
		strings.TrimSpace(channel.GetTag()) == ManagedChannelTag
	if !isManaged {
		return nil, false
	}

	pairs := make([]model.AbilityPair, 0, len(snap.EnabledModels)*2)
	for _, m := range snap.EnabledModels {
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
		for _, g := range m.GetGroups() {
			if g != "" {
				pairs = append(pairs, model.AbilityPair{
					Group: g,
					Model: pub,
				})
			}
		}
	}
	return pairs, true
}

func protectedManagedChannelIDs() []int {
	idSet := make(map[int]struct{})
	if snap := GetSnapshot(); snap.ManagedChannelID > 0 {
		idSet[snap.ManagedChannelID] = struct{}{}
	}
	hubDBMu.RLock()
	db := hubDB
	hubDBMu.RUnlock()
	if db != nil {
		var cfg ODHubConfig
		if err := db.Select("managed_channel_id").Where("id = ?", SingletonConfigID).First(&cfg).Error; err == nil && cfg.ManagedChannelID > 0 {
			idSet[cfg.ManagedChannelID] = struct{}{}
		}
		var taggedIDs []int
		if err := db.Model(&model.Channel{}).
			Where("type = ? AND tag = ?", constant.ChannelTypeOpenDesign, ManagedChannelTag).
			Pluck("id", &taggedIDs).Error; err == nil {
			for _, id := range taggedIDs {
				if id > 0 {
					idSet[id] = struct{}{}
				}
			}
		}
	}
	if len(idSet) == 0 {
		return nil
	}
	ids := make([]int, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	return ids
}
