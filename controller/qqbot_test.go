package controller

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupQQBotControllerTestRouter(t *testing.T, role int) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousRedisEnabled := common.RedisEnabled
	common.RedisEnabled = false
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.Log{}, &model.User{}))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	model.DB, model.LOG_DB = db, db
	require.NoError(t, db.Create(&model.User{
		Id:       1,
		Username: "tester",
		Password: "password",
		Role:     role,
		Status:   common.UserStatusEnabled,
		Group:    "default",
		AffCode:  "aff-tester",
	}).Error)
	model.InitOptionMap()
	service.InvalidateQQBotAccessToken()
	require.NoError(t, service.ClearQQBotRecentContacts())

	t.Cleanup(func() {
		service.InvalidateQQBotAccessToken()
		_ = model.UpdateOptionsBulk(map[string]string{
			operation_setting.QQBotEnabledOptionKey:          "false",
			operation_setting.QQBotAppIDOptionKey:            "",
			operation_setting.QQBotAppSecretOptionKey:        "",
			operation_setting.QQBotAPIBaseURLOptionKey:       "",
			operation_setting.QQBotWSGatewayURLOptionKey:     "",
			operation_setting.QQBotNotifyNewTicketOptionKey:  "true",
			operation_setting.QQBotNotifyUserReplyOptionKey:  "false",
			operation_setting.QQBotIncludeTicketURLOptionKey: "false",
			operation_setting.QQBotTargetsOptionKey:          "[]",
		})
		common.RedisEnabled = previousRedisEnabled
		model.DB, model.LOG_DB = previousDB, previousLogDB
		_ = sqlDB.Close()
	})

	r := gin.New()
	// Simulate authenticated context for role authorization testing.
	r.Use(func(c *gin.Context) {
		c.Set("id", 1)
		c.Set("username", "tester")
		c.Set("role", role)
		c.Next()
	})
	group := r.Group("/api/option")
	group.Use(func(c *gin.Context) {
		if c.GetInt("role") < common.RoleRootUser {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "无权进行此操作，权限不足"})
			c.Abort()
			return
		}
		c.Next()
	})
	group.GET("/", GetOptions)
	group.GET("/qqbot/status", GetQQBotStatus)
	group.POST("/qqbot/save", SaveQQBotSettings)
	group.POST("/qqbot/reconnect", ReconnectQQBot)
	group.POST("/qqbot/test", TestQQBotNotify)
	group.DELETE("/qqbot/recent-contacts", ClearQQBotRecentContacts)

	return r
}

func TestQQBotRoutesRequireRootAuth(t *testing.T) {
	// Verify real middleware.RootAuth rejects unauthenticated/non-root requests.
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/option/qqbot/status", middleware.RootAuth(), GetQQBotStatus)

	req := httptest.NewRequest(http.MethodGet, "/api/option/qqbot/status", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// Verify non-root admin (role=10) is blocked.
	adminRouter := setupQQBotControllerTestRouter(t, common.RoleAdminUser)
	adminReq := httptest.NewRequest(http.MethodGet, "/api/option/qqbot/status", nil)
	adminRec := httptest.NewRecorder()
	adminRouter.ServeHTTP(adminRec, adminReq)
	assert.Equal(t, http.StatusForbidden, adminRec.Code)
}

func TestSaveQQBotSettingsSecretPreservationAndRedaction(t *testing.T) {
	r := setupQQBotControllerTestRouter(t, common.RoleRootUser)

	// 1. Enabling without credentials must be rejected.
	badPayload, err := common.Marshal(SaveQQBotSettingsRequest{
		Enabled: true,
		AppID:   "10086",
	})
	require.NoError(t, err)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/option/qqbot/save", bytes.NewReader(badPayload)))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":false`)

	// 2. Save with credentials + target.
	savePayload, err := common.Marshal(SaveQQBotSettingsRequest{
		Enabled:         true,
		AppID:           "10086",
		AppSecret:       "super-secret-value",
		NotifyNewTicket: true,
		NotifyUserReply: true,
		Targets: []operation_setting.QQBotTarget{
			{Type: "c2c", OpenID: "user_abc", Remark: "On-call", Enabled: true},
		},
	})
	require.NoError(t, err)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/option/qqbot/save", bytes.NewReader(savePayload)))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":true`)
	assert.Contains(t, rec.Body.String(), `"has_app_secret":true`)
	assert.NotContains(t, rec.Body.String(), "super-secret-value")

	// 3. Updating without resending app_secret must preserve existing secret.
	updatePayload, err := common.Marshal(SaveQQBotSettingsRequest{
		Enabled:         true,
		AppID:           "10086",
		AppSecret:       "",
		NotifyNewTicket: true,
		Targets: []operation_setting.QQBotTarget{
			{Type: "c2c", OpenID: "user_abc", Remark: "Primary", Enabled: true},
		},
	})
	require.NoError(t, err)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/option/qqbot/save", bytes.NewReader(updatePayload)))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":true`)
	assert.Equal(t, "super-secret-value", operation_setting.GetQQBotSettingSnapshot().AppSecret)

	// 4. GET /api/option/ and GET /api/option/qqbot/status must never expose app_secret or qqbot_internal.* keys.
	service.RecordQQBotRecentContact("group", "grp_xyz", "GROUP_ADD_ROBOT", "")
	optRec := httptest.NewRecorder()
	r.ServeHTTP(optRec, httptest.NewRequest(http.MethodGet, "/api/option/", nil))
	require.Equal(t, http.StatusOK, optRec.Code)
	assert.NotContains(t, optRec.Body.String(), "super-secret-value")
	assert.NotContains(t, optRec.Body.String(), "qqbot_setting.app_secret")
	assert.NotContains(t, optRec.Body.String(), "qqbot_internal.")

	statusRec := httptest.NewRecorder()
	r.ServeHTTP(statusRec, httptest.NewRequest(http.MethodGet, "/api/option/qqbot/status", nil))
	require.Equal(t, http.StatusOK, statusRec.Code)
	assert.Contains(t, statusRec.Body.String(), `"has_app_secret":true`)
	assert.Contains(t, statusRec.Body.String(), "grp_xyz")
	assert.NotContains(t, statusRec.Body.String(), "super-secret-value")

	// 5. Clear recent contacts works.
	delRec := httptest.NewRecorder()
	r.ServeHTTP(delRec, httptest.NewRequest(http.MethodDelete, "/api/option/qqbot/recent-contacts", nil))
	require.Equal(t, http.StatusOK, delRec.Code)
	assert.Empty(t, service.GetQQBotRecentContacts())
}

func TestTestQQBotNotifyEndpoint(t *testing.T) {
	r := setupQQBotControllerTestRouter(t, common.RoleRootUser)

	mockQQ := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/app/getAppAccessToken":
			_, _ = w.Write([]byte(`{"access_token":"test_tok","expires_in":"7200"}`))
		case "/v2/groups/grp_test_1/messages":
			_, _ = w.Write([]byte(`{"id":"ok"}`))
		default:
			http.NotFound(w, req)
		}
	}))
	defer mockQQ.Close()

	savePayload, err := common.Marshal(SaveQQBotSettingsRequest{
		Enabled:         true,
		AppID:           "app-test",
		AppSecret:       "sec-test",
		APIBaseURL:      mockQQ.URL,
		NotifyNewTicket: true,
		Targets: []operation_setting.QQBotTarget{
			{Type: "group", OpenID: "grp_test_1", Remark: "Ops", Enabled: true},
		},
	})
	require.NoError(t, err)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/option/qqbot/save", bytes.NewReader(savePayload)))
	require.Equal(t, http.StatusOK, rec.Code)

	testRec := httptest.NewRecorder()
	r.ServeHTTP(testRec, httptest.NewRequest(http.MethodPost, "/api/option/qqbot/test", bytes.NewReader([]byte(`{}`))))
	require.Equal(t, http.StatusOK, testRec.Code)
	assert.Contains(t, testRec.Body.String(), `"success":true`)
	assert.Contains(t, testRec.Body.String(), `"sent_count":1`)
}
