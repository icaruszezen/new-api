package model

import (
	"fmt"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestQQBotGatewayLeaseLifecycle(t *testing.T) {
	previousDB := DB
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&SystemTaskLock{}))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	DB = db
	t.Cleanup(func() {
		DB = previousDB
		_ = sqlDB.Close()
	})

	acquiredA, err := AcquireOrRenewQQBotGatewayLease("node-a", 45)
	require.NoError(t, err)
	assert.True(t, acquiredA)

	// Competing node cannot take an active lease.
	acquiredB, err := AcquireOrRenewQQBotGatewayLease("node-b", 45)
	require.NoError(t, err)
	assert.False(t, acquiredB)

	// Same node renewing within the same second still holds ownership.
	renewedA, err := AcquireOrRenewQQBotGatewayLease("node-a", 45)
	require.NoError(t, err)
	assert.True(t, renewedA)

	// Expired lease can be taken over by node-b.
	require.NoError(t, DB.Model(&SystemTaskLock{}).
		Where("type = ?", qqBotGatewayLockKey).
		Update("locked_until", common.GetTimestamp()-10).Error)

	takeoverB, err := AcquireOrRenewQQBotGatewayLease("node-b", 45)
	require.NoError(t, err)
	assert.True(t, takeoverB)

	// Releasing by non-owner does not remove node-b's lease.
	require.NoError(t, ReleaseQQBotGatewayLease("node-a"))
	stillHeldByB, err := AcquireOrRenewQQBotGatewayLease("node-a", 45)
	require.NoError(t, err)
	assert.False(t, stillHeldByB)

	// Releasing by owner allows node-a to acquire again.
	require.NoError(t, ReleaseQQBotGatewayLease("node-b"))
	reacquiredA, err := AcquireOrRenewQQBotGatewayLease("node-a", 45)
	require.NoError(t, err)
	assert.True(t, reacquiredA)
}
