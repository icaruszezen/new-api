package model

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const qqBotGatewayLockKey = "qqbot_ws_gateway"

// AcquireOrRenewQQBotGatewayLease ensures at most one master instance holds the
// QQ Bot WebSocket gateway connection at a time across SQLite, MySQL, and
// PostgreSQL using the existing system_task_locks table.
func AcquireOrRenewQQBotGatewayLease(holderID string, ttlSeconds int64) (bool, error) {
	if DB == nil {
		return true, nil
	}
	if ttlSeconds <= 0 {
		ttlSeconds = 45
	}

	now := common.GetTimestamp()
	lockUntil := now + ttlSeconds

	// Fast path: renew an existing lease already held by this instance.
	renew := DB.Model(&SystemTaskLock{}).
		Where("type = ? AND locked_by = ? AND locked_until >= ?", qqBotGatewayLockKey, holderID, now).
		Updates(map[string]any{
			"locked_until": lockUntil,
			"updated_at":   now,
		})
	if renew.Error != nil {
		return false, renew.Error
	}
	if renew.RowsAffected > 0 {
		return true, nil
	}

	// MySQL reports RowsAffected == 0 when updated values equal existing values
	// (for example, two calls within the same second). Confirm ownership before
	// attempting insert/takeover.
	var held int64
	if err := DB.Model(&SystemTaskLock{}).
		Where("type = ? AND locked_by = ? AND locked_until >= ?", qqBotGatewayLockKey, holderID, now).
		Count(&held).Error; err != nil {
		return false, err
	}
	if held > 0 {
		return true, nil
	}

	lock := &SystemTaskLock{
		Type:        qqBotGatewayLockKey,
		TaskID:      qqBotGatewayLockKey,
		LockedBy:    holderID,
		LockedUntil: lockUntil,
		UpdatedAt:   now,
	}
	if err := DB.Create(lock).Error; err == nil {
		return true, nil
	}

	var existing SystemTaskLock
	if err := DB.Where("type = ?", qqBotGatewayLockKey).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	if existing.LockedUntil >= now {
		return existing.LockedBy == holderID, nil
	}

	takeover := DB.Model(&SystemTaskLock{}).
		Where("type = ? AND locked_until < ?", qqBotGatewayLockKey, now).
		Updates(map[string]any{
			"task_id":      qqBotGatewayLockKey,
			"locked_by":    holderID,
			"locked_until": lockUntil,
			"updated_at":   now,
		})
	if takeover.Error != nil {
		return false, takeover.Error
	}
	return takeover.RowsAffected > 0, nil
}

func ReleaseQQBotGatewayLease(holderID string) error {
	if DB == nil {
		return nil
	}
	return DB.Where("type = ? AND locked_by = ?", qqBotGatewayLockKey, holderID).
		Delete(&SystemTaskLock{}).Error
}
