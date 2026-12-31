package router

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestActivityRouterAuthBoundaries(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prevDB, prevLogDB := model.DB, model.LOG_DB
	prevRedis := common.RedisEnabled
	prevMain, prevLog := common.MainDatabaseType(), common.LogDatabaseType()
	common.RedisEnabled = false
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	model.DB, model.LOG_DB = db, db
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.UserSession{},
		&model.Log{},
		&model.ActivityConfig{},
		&model.ActivityPrize{},
		&model.ActivityPrizeImage{},
		&model.ActivityUserRoundState{},
		&model.ActivityDailyUsage{},
		&model.ActivityInviteGrant{},
		&model.ActivityTopupGrant{},
		&model.ActivityChanceLog{},
		&model.ActivityDrawRecord{},
	))
	t.Cleanup(func() {
		model.DB, model.LOG_DB = prevDB, prevLogDB
		common.RedisEnabled = prevRedis
		common.SetDatabaseTypes(prevMain, prevLog)
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	createAuthedUser := func(username string, role int) string {
		token := "tok-" + username
		u := &model.User{
			Username:    username,
			Password:    "password",
			Role:        role,
			Status:      common.UserStatusEnabled,
			Group:       "default",
			AffCode:     "r-" + username,
			AccessToken: &token,
			AuthVersion: 1,
		}
		require.NoError(t, db.Create(u).Error)
		return token
	}

	userToken := createAuthedUser("u1", common.RoleCommonUser)
	adminToken := createAuthedUser("a1", common.RoleAdminUser)
	rootToken := createAuthedUser("r1", common.RoleRootUser)

	engine := gin.New()
	api := engine.Group("/api")
	registerActivityRoutes(api)

	doReq := func(method, target, token string, body []byte) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, target, bytes.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if len(body) > 0 {
			req.Header.Set("Content-Type", "application/json")
		}
		engine.ServeHTTP(rec, req)
		return rec
	}

	// Unauthenticated user cannot access activity overview.
	rec := doReq(http.MethodGet, "/api/activity/overview", "", nil)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// Regular user cannot access admin endpoints.
	rec = doReq(http.MethodGet, "/api/activity/admin/records", userToken, nil)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Normal admin CAN read admin config & records, but CANNOT update config, prizes, reset round, or adjust chances.
	rec = doReq(http.MethodGet, "/api/activity/admin/config", adminToken, nil)
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = doReq(http.MethodGet, "/api/activity/admin/records", adminToken, nil)
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = doReq(http.MethodPut, "/api/activity/admin/config", adminToken, []byte(`{"visible":false}`))
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = doReq(http.MethodPut, "/api/activity/admin/prizes", adminToken, []byte(`{"prizes":[]}`))
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = doReq(http.MethodPost, "/api/activity/admin/rounds/reset", adminToken, nil)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = doReq(http.MethodPost, "/api/activity/admin/chances/adjust", adminToken, []byte(`{"user_id":1,"delta":1}`))
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Root PAT CAN read admin endpoints, but CANNOT call admin/root write endpoints (session-only).
	rec = doReq(http.MethodGet, "/api/activity/admin/config", rootToken, nil)
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = doReq(http.MethodGet, "/api/activity/admin/chances/logs", rootToken, nil)
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = doReq(http.MethodPut, "/api/activity/admin/config", rootToken, []byte(`{"visible":false,"menu_title":"Spin"}`))
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = doReq(http.MethodPut, "/api/activity/admin/prizes", rootToken, []byte(`{"prizes":[]}`))
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = doReq(http.MethodPost, "/api/activity/admin/rounds/reset", rootToken, nil)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = doReq(http.MethodPost, "/api/activity/admin/chances/adjust", rootToken, []byte(`{"user_id":1,"delta":1}`))
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = doReq(http.MethodPost, "/api/activity/admin/records/1/claim", adminToken, []byte(`{"remark":"pat"}`))
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = doReq(http.MethodPost, "/api/activity/admin/records/1/revoke", adminToken, []byte(`{"remark":"pat"}`))
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// PAT-authenticated user CANNOT invoke /activity/draw (requires live browser session).
	rec = doReq(http.MethodPost, "/api/activity/draw", userToken, nil)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Prize image route must NOT emit conflicting Pragma/Expires no-cache headers from DisableCache.
	img := &model.ActivityPrizeImage{
		MimeType: "image/png",
		Size:     4,
		Width:    1,
		Height:   1,
		Sha256:   "deadbeef",
		Data:     []byte{0x89, 0x50, 0x4e, 0x47},
	}
	require.NoError(t, db.Create(img).Error)
	rec = doReq(http.MethodGet, fmt.Sprintf("/api/activity/images/%d", img.Id), adminToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "private, max-age=86400", rec.Header().Get("Cache-Control"))
	assert.Empty(t, rec.Header().Get("Pragma"))
	assert.Empty(t, rec.Header().Get("Expires"))
}
