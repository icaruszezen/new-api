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
			if _, exists := snap.ModelsByPublic[copyModel.PublicModel]; !exists || copyModel.Enabled {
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

// SyncCacheLoop periodically checks whether DB timestamps changed on another node
// and reloads the in-memory snapshot if needed.
func SyncCacheLoop(frequencySeconds int) {
	if frequencySeconds <= 0 {
		frequencySeconds = 60
	}
	ticker := time.NewTicker(time.Duration(frequencySeconds) * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		db := getDB()
		if db == nil {
			continue
		}
		ver, err := GetCacheVersion(db)
		if err != nil {
			common.SysLog("odhub: failed to check cache version: " + err.Error())
			continue
		}
		if ver != GetSnapshot().Version {
			if err := ReloadCacheWithDB(db); err != nil {
				common.SysError("odhub: failed to reload cache: " + err.Error())
			} else if common.MemoryCacheEnabled && model.DB != nil {
				model.InitChannelCache()
			}
		}
	}
}

// GetCachedModelByPublicOrUpstream resolves a public model alias or upstream ID from cache.
func GetCachedModelByPublicOrUpstream(name string) *ODHubModel {
	key := strings.TrimSpace(name)
	if key == "" {
		return nil
	}
	snap := GetSnapshot()
	if m, ok := snap.ModelsByPublic[key]; ok {
		return m
	}
	if m, ok := snap.ModelsByUpstream[key]; ok {
		return m
	}
	return nil
}

// Reset clears in-memory state and DB binding (intended for test cleanup).
func Reset() {
	setDB(nil)
	setSnapshot(nil)
	model.RegisterChannelAbilityPairsHook(nil)
	model.RegisterProtectedChannelIDsHook(nil)
}

// IsManagedChannel returns true if channelID is the OD Hub managed channel.
func IsManagedChannel(channelID int) bool {
	if channelID <= 0 {
		return false
	}
	cacheMu.RLock()
	snap := cacheSnapshot
	cacheMu.RUnlock()
	if snap != nil {
		return snap.ManagedChannelID > 0 && snap.ManagedChannelID == channelID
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
		return cfg.ManagedChannelID > 0 && cfg.ManagedChannelID == channelID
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
	var isManaged bool
	if snap.ManagedChannelID > 0 {
		isManaged = channel.Id == snap.ManagedChannelID
	} else {
		isManaged = strings.TrimSpace(channel.GetTag()) == ManagedChannelTag
	}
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
	snap := GetSnapshot()
	if snap.ManagedChannelID > 0 {
		return []int{snap.ManagedChannelID}
	}
	return nil
}
