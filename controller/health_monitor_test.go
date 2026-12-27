package controller

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/healthmonitor"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupHealthMonitorControllerTestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.Channel{},
		&model.Log{},
		&model.HealthMonitorBucket{},
		&model.HealthMonitorError{},
		&model.HealthMonitorState{},
		&model.SystemTask{},
	))

	prevDB := model.DB
	prevLogDB := model.LOG_DB
	prevMainType := common.MainDatabaseType()
	prevLogType := common.LogDatabaseType()
	prevGroupRatio := ratio_setting.GetGroupRatioCopy()

	model.DB = db
	model.LOG_DB = db
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	common.SetLogDatabaseType(common.DatabaseTypeSQLite)
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1}`))

	t.Cleanup(func() {
		model.DB = prevDB
		model.LOG_DB = prevLogDB
		common.SetMainDatabaseType(prevMainType)
		common.SetLogDatabaseType(prevLogType)
		if payload, err := common.Marshal(prevGroupRatio); err == nil {
			_ = ratio_setting.UpdateGroupRatioByJSONString(string(payload))
		}
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	return db
}

func TestHealthMonitorEndpointsValidationAndResponses(t *testing.T) {
	db := setupHealthMonitorControllerTestEnv(t)
	nowTs := time.Now().Unix()

	require.NoError(t, db.Create(&model.Channel{
		Id:     11,
		Name:   "Test Upstream",
		Type:   1,
		Key:    "sk-test",
		Status: common.ChannelStatusEnabled,
		Group:  "default",
	}).Error)
	require.NoError(t, db.Create(&model.Log{
		CreatedAt:    nowTs - 60,
		Type:         model.LogTypeConsume,
		ChannelId:    11,
		Group:        "default",
		ModelName:    "gpt-4o",
		TokenId:      1,
		PromptTokens: 400,
		UseTime:      2,
		IsStream:     true,
		RequestId:    "req-ok-1",
		Other:        `{"frt":320,"cache_tokens":200,"admin_info":{"use_channel":["11"]}}`,
	}).Error)
	require.NoError(t, db.Create(&model.Log{
		CreatedAt: nowTs - 30,
		Type:      model.LogTypeError,
		ChannelId: 11,
		Group:     "default",
		ModelName: "gpt-4o",
		TokenId:   1,
		RequestId: "req-err-1",
		Content:   "upstream 502 error",
		Other:     `{"status_code":502,"error_type":"server_error","admin_info":{"use_channel":["11"]}}`,
	}).Error)

	_, err := healthmonitor.SyncOnce(context.Background(), nil)
	require.NoError(t, err)

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/api/health-monitor/overview", GetHealthMonitorOverview)
	engine.GET("/api/health-monitor/detail", GetHealthMonitorDetail)
	engine.GET("/api/health-monitor/recent-errors", GetHealthMonitorRecentErrors)

	// Invalid window returns success=false
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health-monitor/overview?window=999d", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var errResp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &errResp))
	assert.False(t, errResp.Success)
	assert.Contains(t, errResp.Message, "window")

	// Invalid channel_id=0 and invalid error_kind return success=false
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health-monitor/detail?window=1h&channel_id=0", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &errResp))
	assert.False(t, errResp.Success)
	assert.Contains(t, errResp.Message, "channel_id")

	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health-monitor/detail?window=1h&error_kind=bogus", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &errResp))
	assert.False(t, errResp.Success)
	assert.Contains(t, errResp.Message, "error_kind")

	// Valid overview
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health-monitor/overview?window=1h", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var overviewResp struct {
		Success bool                           `json:"success"`
		Data    healthmonitor.OverviewResponse `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &overviewResp))
	assert.True(t, overviewResp.Success)
	assert.Equal(t, int64(2), overviewResp.Data.Summary.TotalCount)
	require.Len(t, overviewResp.Data.Groups, 1)
	assert.Equal(t, "default", overviewResp.Data.Groups[0].Group)

	// Valid detail for channel 11
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health-monitor/detail?window=1h&group=default&channel_id=11", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var detailResp struct {
		Success bool                         `json:"success"`
		Data    healthmonitor.DetailResponse `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &detailResp))
	assert.True(t, detailResp.Success)
	assert.Equal(t, "channel", detailResp.Data.Scope)
	assert.Equal(t, "Test Upstream", detailResp.Data.ChannelName)
	assert.Equal(t, int64(2), detailResp.Data.Target.TotalCount)
	assert.Len(t, detailResp.Data.Errors, 1)

	// Valid recent errors
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health-monitor/recent-errors?window=1h&group=default&channel_id=11&limit=10", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var recentResp struct {
		Success bool                               `json:"success"`
		Data    healthmonitor.RecentErrorsResponse `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &recentResp))
	assert.True(t, recentResp.Success)
	require.Len(t, recentResp.Data.Items, 1)
	assert.Equal(t, "req-err-1", recentResp.Data.Items[0].RequestId)

	// Scheduled task Enabled() tracks LogConsumeEnabled || ErrorLogEnabled
	prevConsume := common.LogConsumeEnabled
	prevErrLog := constant.ErrorLogEnabled
	t.Cleanup(func() {
		common.LogConsumeEnabled = prevConsume
		constant.ErrorLogEnabled = prevErrLog
	})
	handler := healthMonitorCollectHandler{}
	common.LogConsumeEnabled = false
	constant.ErrorLogEnabled = false
	assert.False(t, handler.Enabled())
	common.LogConsumeEnabled = true
	assert.True(t, handler.Enabled())
	common.LogConsumeEnabled = false
	constant.ErrorLogEnabled = true
	assert.True(t, handler.Enabled())
}
