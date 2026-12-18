package odhub

import (
	"github.com/QuantumNous/new-api/model"

	"gorm.io/gorm"
)

// Init initializes the OpenDesign Hub module: runs cross-DB table migration,
// seeds built-in profiles, wires low-intrusion model hooks, and warms the cache.
func Init(db *gorm.DB) error {
	setDB(db)
	if err := AutoMigrate(db); err != nil {
		return err
	}
	if _, err := GetOrCreateConfig(db); err != nil {
		return err
	}
	if err := SeedBuiltInProfiles(db); err != nil {
		return err
	}
	model.RegisterChannelAbilityPairsHook(abilityPairsForChannel)
	model.RegisterProtectedChannelIDsHook(protectedManagedChannelIDs)
	return ReloadCacheWithDB(db)
}
