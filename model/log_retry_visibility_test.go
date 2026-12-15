package model

import (
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupRetryLogVisibilityTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "retry-logs.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Log{}, &Channel{}))

	prevDB, prevLogDB := DB, LOG_DB
	prevMainType, prevLogType := common.MainDatabaseType(), common.LogDatabaseType()
	prevMemoryCache := common.MemoryCacheEnabled
	DB = db
	LOG_DB = db
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	common.SetLogDatabaseType(common.DatabaseTypeSQLite)
	common.MemoryCacheEnabled = false
	initCol()

	t.Cleanup(func() {
		DB = prevDB
		LOG_DB = prevLogDB
		common.SetMainDatabaseType(prevMainType)
		common.SetLogDatabaseType(prevLogType)
		common.MemoryCacheEnabled = prevMemoryCache
		initCol()
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestRetryErrorLogVisibilityAndFiltering(t *testing.T) {
	db := setupRetryLogVisibilityTestDB(t)
	require.NoError(t, db.Create(&Channel{Id: 11, Name: "bad-channel", Status: common.ChannelStatusEnabled}).Error)
	require.NoError(t, db.Create(&Channel{Id: 12, Name: "good-channel", Status: common.ChannelStatusEnabled}).Error)

	seed := []Log{
		{
			UserId:    7,
			Username:  "alice",
			CreatedAt: 1000,
			Type:      LogTypeRetry,
			Content:   "status_code=502, dial tcp backend.test:443: i/o timeout",
			ModelName: "gpt-4o",
			TokenName: "tok-a",
			TokenId:   101,
			ChannelId: 11,
			Group:     "default",
			RequestId: "req-retry-ok",
		},
		{
			UserId:    7,
			Username:  "alice",
			CreatedAt: 1001,
			Type:      LogTypeConsume,
			Content:   "",
			ModelName: "gpt-4o",
			TokenName: "tok-a",
			TokenId:   101,
			ChannelId: 12,
			Quota:     500,
			Group:     "default",
			RequestId: "req-retry-ok",
		},
		{
			UserId:    7,
			Username:  "alice",
			CreatedAt: 1002,
			Type:      LogTypeError,
			Content:   "status_code=503, upstream overloaded",
			ModelName: "gpt-4o",
			TokenName: "tok-a",
			TokenId:   101,
			ChannelId: 12,
			Group:     "default",
			RequestId: "req-final-fail",
		},
	}
	for i := range seed {
		require.NoError(t, db.Create(&seed[i]).Error)
	}

	t.Run("admin all logs includes retry, consume, and final error", func(t *testing.T) {
		logs, total, err := GetAllLogs(LogTypeUnknown, 0, 0, "", "", "", 0, 20, 0, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, int64(3), total)
		require.Len(t, logs, 3)

		typesByReq := map[int]string{}
		for _, item := range logs {
			typesByReq[item.Type] = item.Content
		}
		assert.Contains(t, typesByReq, LogTypeRetry)
		assert.Contains(t, typesByReq, LogTypeConsume)
		assert.Contains(t, typesByReq, LogTypeError)
		assert.NotContains(t, typesByReq[LogTypeRetry], "backend.test:443")
	})

	t.Run("admin error filter strictly returns final errors only", func(t *testing.T) {
		logs, total, err := GetAllLogs(LogTypeError, 0, 0, "", "", "", 0, 20, 0, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		require.Len(t, logs, 1)
		assert.Equal(t, LogTypeError, logs[0].Type)
		assert.Equal(t, "req-final-fail", logs[0].RequestId)
	})

	t.Run("admin retry filter strictly returns retry errors and supports channel filter", func(t *testing.T) {
		logs, total, err := GetAllLogs(LogTypeRetry, 0, 0, "", "", "", 0, 20, 11, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		require.Len(t, logs, 1)
		assert.Equal(t, LogTypeRetry, logs[0].Type)
		assert.Equal(t, 11, logs[0].ChannelId)
		assert.Equal(t, "bad-channel", logs[0].ChannelName)
	})

	t.Run("user all logs excludes retry errors and keeps exact total", func(t *testing.T) {
		logs, total, err := GetUserLogs(7, LogTypeUnknown, 0, 0, "", "", 0, 20, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, int64(2), total)
		require.Len(t, logs, 2)
		for _, item := range logs {
			assert.NotEqual(t, LogTypeRetry, item.Type)
		}
	})

	t.Run("user explicit retry filter returns empty", func(t *testing.T) {
		logs, total, err := GetUserLogs(7, LogTypeRetry, 0, 0, "", "", 0, 20, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, int64(0), total)
		assert.Empty(t, logs)
	})

	t.Run("token log lookup excludes retry errors", func(t *testing.T) {
		logs, err := GetLogByTokenId(101)
		require.NoError(t, err)
		require.Len(t, logs, 2)
		for _, item := range logs {
			assert.NotEqual(t, LogTypeRetry, item.Type)
		}
	})
}
