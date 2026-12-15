package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetLogsSelfStatScopedToUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousLogDB := model.LOG_DB
	previousLogType := common.LogDatabaseType()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Log{}))
	model.LOG_DB = db
	common.SetLogDatabaseType(common.DatabaseTypeSQLite)
	t.Cleanup(func() {
		model.LOG_DB = previousLogDB
		common.SetLogDatabaseType(previousLogType)
	})

	const username = "usage%"
	now := time.Now().Unix()
	logs := []model.Log{
		{UserId: 41, Username: "before-rename", Type: model.LogTypeConsume, CreatedAt: now - 300, Quota: 11},
		{UserId: 41, Username: username, Type: model.LogTypeConsume, CreatedAt: now, Quota: 2, PromptTokens: 3, CompletionTokens: 4},
		{UserId: 42, Username: "usage-team", Type: model.LogTypeConsume, CreatedAt: now - 300, Quota: 23},
		{UserId: 42, Username: "usage-team", Type: model.LogTypeConsume, CreatedAt: now, Quota: 5, PromptTokens: 8, CompletionTokens: 2},
	}
	require.NoError(t, model.LOG_DB.Create(&logs).Error)

	call := func(handler gin.HandlerFunc, userID, role int, query string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/log/self/stat?"+query, nil)
		c.Set("id", userID)
		c.Set("role", role)
		c.Set("username", username)
		handler(c)
		require.Equal(t, http.StatusOK, rec.Code)
		var body map[string]any
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &body))
		return body
	}

	historical := fmt.Sprintf("start_timestamp=%d&end_timestamp=%d", now-600, now-120)
	own := call(GetLogsSelfStat, 41, common.RoleCommonUser, historical)
	require.Equal(t, true, own["success"])
	assert.Equal(t, map[string]any{"quota": 11.0, "rpm": 1.0, "tpm": 7.0}, own["data"])

	missingID := call(GetLogsSelfStat, 0, common.RoleCommonUser, "")
	assert.Equal(t, false, missingID["success"])

	admin := call(GetLogsStat, 3, common.RoleAdminUser, "username=usage%25")
	require.Equal(t, true, admin["success"])
	assert.Equal(t, map[string]any{"quota": 30.0, "rpm": 2.0, "tpm": 17.0}, admin["data"])
}
