package model

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupChannelRetrySelectionTestDB(t *testing.T, memoryCache bool) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "channel-select.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Channel{}, &Ability{}))

	prevDB := DB
	prevMainType := common.MainDatabaseType()
	prevMemoryCache := common.MemoryCacheEnabled
	DB = db
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	common.MemoryCacheEnabled = memoryCache
	initCol()

	t.Cleanup(func() {
		DB = prevDB
		common.SetMainDatabaseType(prevMainType)
		common.MemoryCacheEnabled = prevMemoryCache
		initCol()
		if prevMemoryCache && prevDB != nil && prevDB.Migrator().HasTable(&Channel{}) && prevDB.Migrator().HasTable(&Ability{}) {
			InitChannelCache()
		}
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func seedRetrySelectionChannel(t *testing.T, db *gorm.DB, id int, priority int64, weight uint, key string, info ChannelInfo) *Channel {
	t.Helper()
	ch := &Channel{
		Id:          id,
		Name:        fmt.Sprintf("ch-%d", id),
		Type:        constant.ChannelTypeOpenAI,
		Key:         key,
		Status:      common.ChannelStatusEnabled,
		Models:      "gpt-retry-test",
		Group:       "default",
		Priority:    &priority,
		Weight:      &weight,
		ChannelInfo: info,
	}
	require.NoError(t, db.Create(ch).Error)
	require.NoError(t, ch.AddAbilities(db))
	return ch
}

func TestChannelRetrySelectionExhaustsSamePriorityBeforeDowngrading(t *testing.T) {
	for _, memoryCache := range []bool{true, false} {
		name := "db"
		if memoryCache {
			name = "memory_cache"
		}
		t.Run(name, func(t *testing.T) {
			db := setupChannelRetrySelectionTestDB(t, memoryCache)
			seedRetrySelectionChannel(t, db, 101, 10, 1, "k-101", ChannelInfo{})
			seedRetrySelectionChannel(t, db, 102, 10, 1, "k-102", ChannelInfo{})
			seedRetrySelectionChannel(t, db, 103, 5, 1, "k-103", ChannelInfo{})
			if memoryCache {
				InitChannelCache()
			}

			exclusion := &ChannelRetryExclusion{}
			exclusion.RecordFailure(101, false, 0)

			// Same-priority sibling (102) must be picked before downgrading to 103.
			ch, err := GetRandomSatisfiedChannelExcluding("default", "gpt-retry-test", 1, "/v1/chat/completions", exclusion)
			require.NoError(t, err)
			require.NotNil(t, ch)
			assert.Equal(t, 102, ch.Id)

			// After both P10 channels failed, selection downgrades to P5 (103).
			exclusion.RecordFailure(102, false, 0)
			ch, err = GetRandomSatisfiedChannelExcluding("default", "gpt-retry-test", 2, "/v1/chat/completions", exclusion)
			require.NoError(t, err)
			require.NotNil(t, ch)
			assert.Equal(t, 103, ch.Id)

			// After all channels in the group failed, selection returns nil instead of re-picking.
			exclusion.RecordFailure(103, false, 0)
			ch, err = GetRandomSatisfiedChannelExcluding("default", "gpt-retry-test", 3, "/v1/chat/completions", exclusion)
			require.NoError(t, err)
			assert.Nil(t, ch)
		})
	}
}

func TestChannelRetrySelectionMultiKeyFallbackAndKeyExclusion(t *testing.T) {
	for _, memoryCache := range []bool{true, false} {
		for _, mode := range []constant.MultiKeyMode{constant.MultiKeyModePolling, constant.MultiKeyModeRandom} {
			name := fmt.Sprintf("cache=%v_mode=%s", memoryCache, mode)
			t.Run(name, func(t *testing.T) {
				db := setupChannelRetrySelectionTestDB(t, memoryCache)
				multiInfo := ChannelInfo{
					IsMultiKey:   true,
					MultiKeySize: 3,
					MultiKeyMode: mode,
					MultiKeyStatusList: map[int]int{
						0: common.ChannelStatusEnabled,
						1: common.ChannelStatusEnabled,
						2: common.ChannelStatusAutoDisabled,
					},
				}
				seedRetrySelectionChannel(t, db, 201, 10, 1, "sk-0\nsk-1\nsk-2", multiInfo)
				seedRetrySelectionChannel(t, db, 202, 5, 1, "sk-single", ChannelInfo{})
				if memoryCache {
					InitChannelCache()
				}

				exclusion := &ChannelRetryExclusion{}
				exclusion.RecordFailure(201, true, 0)

				// Untried channel 202 is preferred before rotating multi-key channel 201.
				ch, err := GetRandomSatisfiedChannelExcluding("default", "gpt-retry-test", 1, "/v1/chat/completions", exclusion)
				require.NoError(t, err)
				require.NotNil(t, ch)
				assert.Equal(t, 202, ch.Id)

				// Once 202 also fails, multi-key channel 201 is selected because key index 1 is still untried & enabled.
				exclusion.RecordFailure(202, false, 0)
				ch, err = GetRandomSatisfiedChannelExcluding("default", "gpt-retry-test", 2, "/v1/chat/completions", exclusion)
				require.NoError(t, err)
				require.NotNil(t, ch)
				assert.Equal(t, 201, ch.Id)

				key, keyIdx, apiErr := ch.GetNextEnabledKeyExcluding(exclusion.ExcludedKeyIndices(ch.Id))
				require.Nil(t, apiErr)
				assert.Equal(t, "sk-1", key)
				assert.Equal(t, 1, keyIdx)

				// After key 1 also fails (and key 2 is disabled), no untried keys remain -> nil.
				exclusion.RecordFailure(201, true, 1)
				ch, err = GetRandomSatisfiedChannelExcluding("default", "gpt-retry-test", 3, "/v1/chat/completions", exclusion)
				require.NoError(t, err)
				assert.Nil(t, ch)
			})
		}
	}
}
