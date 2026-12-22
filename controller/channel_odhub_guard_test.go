package controller

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/odhub"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestManagedOpenDesignChannelReadOnlyGuards(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)

	oldDB := model.DB
	oldLogDB := model.LOG_DB
	oldMainDBType := common.MainDatabaseType()
	oldLogDBType := common.LogDatabaseType()
	oldMemCache := common.MemoryCacheEnabled
	oldRedisEnabled := common.RedisEnabled
	oldOptionMap := common.OptionMap
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	common.MemoryCacheEnabled = false
	common.RedisEnabled = false
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	model.DB = db
	model.LOG_DB = db
	t.Cleanup(func() {
		odhub.Reset()
		model.DB = oldDB
		model.LOG_DB = oldLogDB
		common.SetDatabaseTypes(oldMainDBType, oldLogDBType)
		common.MemoryCacheEnabled = oldMemCache
		common.RedisEnabled = oldRedisEnabled
		common.OptionMap = oldOptionMap
	})

	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Log{}, &model.Channel{}, &model.Ability{}, &model.Option{}, &model.Task{}, &model.BillingCorrectionRule{}))
	require.NoError(t, odhub.Init(db))

	cfg, err := odhub.GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.APIKeys = "sk-amr-guard-test"
	require.NoError(t, odhub.SaveConfig(db, cfg))

	m, err := odhub.GetModelByUpstream(db, odhub.Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	m.SetGroups([]string{"default"})
	require.NoError(t, odhub.SaveModel(db, m))

	syncRes, err := odhub.SyncManagedResources(db)
	require.NoError(t, err)
	managedID := syncRes.ManagedChannelID
	require.Greater(t, managedID, 0)

	// Create an unrelated normal channel to verify reserved-tag spoofing guards.
	otherChannel := model.Channel{
		Type:   constant.ChannelTypeOpenAI,
		Name:   "normal-openai",
		Key:    "sk-normal",
		Status: common.ChannelStatusEnabled,
		Models: "gpt-4o",
		Group:  "default",
	}
	require.NoError(t, db.Create(&otherChannel).Error)

	type guardCase struct {
		name    string
		method  string
		path    string
		paramID string
		body    map[string]any
		handler gin.HandlerFunc
	}
	cases := []guardCase{
		{
			name:    "UpdateChannel rejected",
			method:  http.MethodPut,
			path:    "/api/channel/",
			body:    map[string]any{"id": managedID, "name": "hacked"},
			handler: UpdateChannel,
		},
		{
			name:    "UpdateChannel spoofing od-hub-managed tag on another channel rejected",
			method:  http.MethodPut,
			path:    "/api/channel/",
			body:    map[string]any{"id": otherChannel.Id, "tag": odhub.ManagedChannelTag},
			handler: UpdateChannel,
		},
		{
			name:    "AddChannel with reserved od-hub-managed tag rejected",
			method:  http.MethodPost,
			path:    "/api/channel/",
			body:    map[string]any{"mode": "single", "channel": map[string]any{"name": "spoof", "type": constant.ChannelTypeOpenAI, "key": "sk-x", "models": "gpt-4o", "group": "default", "tag": odhub.ManagedChannelTag}},
			handler: AddChannel,
		},
		{
			name:    "DeleteChannel rejected",
			method:  http.MethodDelete,
			path:    "/api/channel/" + strconv.Itoa(managedID),
			paramID: strconv.Itoa(managedID),
			handler: DeleteChannel,
		},
		{
			name:    "DeleteChannelBatch rejected",
			method:  http.MethodPost,
			path:    "/api/channel/batch",
			body:    map[string]any{"ids": []int{managedID}},
			handler: DeleteChannelBatch,
		},
		{
			name:    "UpdateChannelStatus rejected",
			method:  http.MethodPost,
			path:    "/api/channel/" + strconv.Itoa(managedID) + "/status",
			paramID: strconv.Itoa(managedID),
			body:    map[string]any{"status": common.ChannelStatusManuallyDisabled},
			handler: UpdateChannelStatus,
		},
		{
			name:    "BatchUpdateChannelStatus rejected",
			method:  http.MethodPost,
			path:    "/api/channel/status/batch",
			body:    map[string]any{"ids": []int{managedID}, "status": common.ChannelStatusManuallyDisabled},
			handler: BatchUpdateChannelStatus,
		},
		{
			name:    "DisableTagChannels rejected for od-hub-managed tag",
			method:  http.MethodPost,
			path:    "/api/channel/tag/disabled",
			body:    map[string]any{"tag": odhub.ManagedChannelTag},
			handler: DisableTagChannels,
		},
		{
			name:    "EditTagChannels rejected for od-hub-managed tag",
			method:  http.MethodPut,
			path:    "/api/channel/tag",
			body:    map[string]any{"tag": odhub.ManagedChannelTag, "models": "gpt-4o"},
			handler: EditTagChannels,
		},
		{
			name:    "EditTagChannels rejected when renaming another tag to od-hub-managed",
			method:  http.MethodPut,
			path:    "/api/channel/tag",
			body:    map[string]any{"tag": "custom-tag", "new_tag": odhub.ManagedChannelTag},
			handler: EditTagChannels,
		},
		{
			name:    "BatchSetChannelTag rejected when assigning od-hub-managed tag to other channel",
			method:  http.MethodPost,
			path:    "/api/channel/batch/tag",
			body:    map[string]any{"ids": []int{otherChannel.Id}, "tag": odhub.ManagedChannelTag},
			handler: BatchSetChannelTag,
		},
		{
			name:    "CopyChannel rejected on managed channel",
			method:  http.MethodPost,
			path:    "/api/channel/copy/" + strconv.Itoa(managedID),
			paramID: strconv.Itoa(managedID),
			handler: CopyChannel,
		},
		{
			name:    "ManageMultiKeys mutating action rejected on managed channel",
			method:  http.MethodPost,
			path:    "/api/channel/multi_key/manage",
			body:    map[string]any{"channel_id": managedID, "action": "disable_key", "key_index": 0},
			handler: ManageMultiKeys,
		},
		{
			name:    "ApplyChannelUpstreamModelUpdates rejected on managed channel",
			method:  http.MethodPost,
			path:    "/api/channel/upstream_updates/apply",
			body:    map[string]any{"id": managedID, "add_models": []string{"gpt-4o"}},
			handler: ApplyChannelUpstreamModelUpdates,
		},
		{
			name:    "DetectChannelUpstreamModelUpdates rejected on managed channel",
			method:  http.MethodPost,
			path:    "/api/channel/upstream_updates/detect",
			body:    map[string]any{"id": managedID},
			handler: DetectChannelUpstreamModelUpdates,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var bodyReader *bytes.Reader
			if tc.body != nil {
				b, mErr := common.Marshal(tc.body)
				require.NoError(t, mErr)
				bodyReader = bytes.NewReader(b)
			} else {
				bodyReader = bytes.NewReader(nil)
			}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(tc.method, tc.path, bodyReader)
			c.Request.Header.Set("Content-Type", "application/json")
			if tc.paramID != "" {
				c.Params = gin.Params{{Key: "id", Value: tc.paramID}}
			}

			tc.handler(c)

			var resp struct {
				Success bool   `json:"success"`
				Message string `json:"message"`
			}
			require.NoError(t, common.Unmarshal(w.Body.Bytes(), &resp))
			assert.False(t, resp.Success)
			assert.Contains(t, resp.Message, "OD配置")
		})
	}

	// Verify channel still exists and remains enabled.
	var ch model.Channel
	require.NoError(t, db.First(&ch, managedID).Error)
	assert.Equal(t, common.ChannelStatusEnabled, ch.Status)

	// Verify DeleteDisabledChannel deletes unrelated disabled channels while sparing a disabled OD managed channel.
	t.Run("DeleteDisabledChannel spares disabled OD managed channel", func(t *testing.T) {
		freshCfg, err := odhub.GetOrCreateConfig(db)
		require.NoError(t, err)
		freshCfg.Enabled = false
		require.NoError(t, odhub.SaveConfig(db, freshCfg))
		_, err = odhub.SyncManagedResources(db)
		require.NoError(t, err)

		disabledOther := model.Channel{
			Type:   constant.ChannelTypeOpenAI,
			Name:   "disabled-normal-openai",
			Key:    "sk-disabled",
			Status: common.ChannelStatusManuallyDisabled,
			Models: "gpt-4o",
			Group:  "default",
		}
		require.NoError(t, db.Create(&disabledOther).Error)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodDelete, "/api/channel/disabled", nil)
		DeleteDisabledChannel(c)

		var resp struct {
			Success bool  `json:"success"`
			Data    int64 `json:"data"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &resp))
		assert.True(t, resp.Success)
		assert.Equal(t, int64(1), resp.Data)

		var stillManaged model.Channel
		require.NoError(t, db.First(&stillManaged, managedID).Error)
		assert.Equal(t, common.ChannelStatusManuallyDisabled, stillManaged.Status)

		var otherCount int64
		require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", disabledOther.Id).Count(&otherCount).Error)
		assert.Equal(t, int64(0), otherCount)
	})
}

func TestVideoProxyOpenDesignUsesTaskPrivateKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)

	oldDB := model.DB
	oldMemCache := common.MemoryCacheEnabled
	oldRedisEnabled := common.RedisEnabled
	fetchSetting := system_setting.GetFetchSetting()
	oldFetch := *fetchSetting
	model.DB = db
	common.MemoryCacheEnabled = false
	common.RedisEnabled = false
	// Allow localhost httptest server for SSRF check inside this unit test.
	fetchSetting.EnableSSRFProtection = false
	fetchSetting.AllowPrivateIp = true
	fetchSetting.AllowedPorts = nil
	service.InitHttpClient()
	t.Cleanup(func() {
		model.DB = oldDB
		common.MemoryCacheEnabled = oldMemCache
		common.RedisEnabled = oldRedisEnabled
		*fetchSetting = oldFetch
	})

	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Task{}))

	var receivedAuth, receivedPath, receivedRange string
	fakeMP4 := []byte("\x00\x00\x00\x18ftypmp42opendesign-video")
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuth = r.Header.Get("Authorization")
		receivedPath = r.URL.Path
		receivedRange = r.Header.Get("Range")
		if receivedRange == "bytes=0-7" {
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-7/%d", len(fakeMP4)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(fakeMP4[:8])
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("ETag", `"od-etag-1"`)
		w.Header().Set("Last-Modified", "Mon, 01 Jan 2024 00:00:00 GMT")
		w.Header().Set("Content-Disposition", `inline; filename="sample.mp4"`)
		// Upstream CDN/infra/CORS/cookie headers that must NOT leak through VideoProxy.
		w.Header().Set("Alt-Svc", `h3=":443"; ma=86400`)
		w.Header().Set("Server", "cloudflare")
		w.Header().Set("Cf-Ray", "deadbeef1234-LAX")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Expose-Headers", "X-Internal-Secret")
		w.Header().Set("Set-Cookie", "upstream_sid=secret; Path=/")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(fakeMP4)
	}))
	defer upstream.Close()

	baseURL := upstream.URL
	ch := model.Channel{
		Type:    constant.ChannelTypeOpenDesign,
		Name:    odhub.ManagedChannelName,
		Key:     "sk-key-1\nsk-key-2",
		BaseURL: &baseURL,
		Status:  common.ChannelStatusEnabled,
		Models:  odhub.Kling45ModelID,
		Group:   "default",
	}
	require.NoError(t, db.Create(&ch).Error)

	task := model.Task{
		TaskID:    "task_od_proxy_1",
		UserId:    7,
		ChannelId: ch.Id,
		Status:    model.TaskStatusSuccess,
		PrivateData: model.TaskPrivateData{
			Key:            "sk-key-2",
			UpstreamTaskID: "vwt_upstream_999",
		},
	}
	require.NoError(t, db.Create(&task).Error)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("id", 7)
	c.Params = gin.Params{{Key: "task_id", Value: "task_od_proxy_1"}}
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/task_od_proxy_1/content", nil)

	VideoProxy(c)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "/api/v1/media/videos/tasks/vwt_upstream_999/content", receivedPath)
	assert.Equal(t, "Bearer sk-key-2", receivedAuth)
	assert.Equal(t, "video/mp4", w.Header().Get("Content-Type"))
	assert.Equal(t, "bytes", w.Header().Get("Accept-Ranges"))
	assert.Equal(t, `"od-etag-1"`, w.Header().Get("ETag"))
	assert.Equal(t, "Mon, 01 Jan 2024 00:00:00 GMT", w.Header().Get("Last-Modified"))
	assert.Equal(t, `inline; filename="sample.mp4"`, w.Header().Get("Content-Disposition"))
	assert.Equal(t, "private, max-age=86400", w.Header().Get("Cache-Control"))
	assert.Empty(t, w.Header().Get("Alt-Svc"))
	assert.Empty(t, w.Header().Get("Server"))
	assert.Empty(t, w.Header().Get("Cf-Ray"))
	assert.Empty(t, w.Header().Get("Access-Control-Allow-Credentials"))
	assert.Empty(t, w.Header().Get("Access-Control-Expose-Headers"))
	assert.Empty(t, w.Header().Get("Set-Cookie"))
	assert.Equal(t, fakeMP4, w.Body.Bytes())

	// Fallback key resolution skips leading blank lines when task.PrivateData.Key is empty.
	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", ch.Id).Update("key", "\r\n  sk-fallback-first \n sk-fallback-second").Error)
	fallbackTask := model.Task{
		TaskID:    "task_od_proxy_fallback",
		UserId:    7,
		ChannelId: ch.Id,
		Status:    model.TaskStatusSuccess,
		PrivateData: model.TaskPrivateData{
			Key:            "",
			UpstreamTaskID: "vwt_upstream_fallback",
		},
	}
	require.NoError(t, db.Create(&fallbackTask).Error)

	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Set("id", 7)
	c2.Params = gin.Params{{Key: "task_id", Value: "task_od_proxy_fallback"}}
	c2.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/task_od_proxy_fallback/content", nil)

	VideoProxy(c2)

	require.Equal(t, http.StatusOK, w2.Code)
	assert.Equal(t, "Bearer sk-fallback-first", receivedAuth)
	assert.Equal(t, "/api/v1/media/videos/tasks/vwt_upstream_fallback/content", receivedPath)

	// 302 redirect to a presigned CDN/S3 URL must follow cleanly and strip Authorization header.
	var cdnAuth string
	cdnServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cdnAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("ETag", `"od-etag-1"`)
		w.Header().Set("Last-Modified", "Mon, 01 Jan 2024 00:00:00 GMT")
		w.Header().Set("Content-Disposition", `inline; filename="sample.mp4"`)
		// Upstream CDN/infra/CORS/cookie headers that must NOT leak through VideoProxy.
		w.Header().Set("Alt-Svc", `h3=":443"; ma=86400`)
		w.Header().Set("Server", "cloudflare")
		w.Header().Set("Cf-Ray", "deadbeef1234-LAX")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Expose-Headers", "X-Internal-Secret")
		w.Header().Set("Set-Cookie", "upstream_sid=secret; Path=/")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(fakeMP4)
	}))
	defer cdnServer.Close()

	var apiAuthOnRedirect string
	redirectAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiAuthOnRedirect = r.Header.Get("Authorization")
		http.Redirect(w, r, cdnServer.URL+"/signed/video.mp4?X-Amz-Signature=deadbeef", http.StatusFound)
	}))
	defer redirectAPI.Close()

	redirectBase := redirectAPI.URL
	redirectCh := model.Channel{
		Type:    constant.ChannelTypeOpenDesign,
		Name:    odhub.ManagedChannelName + "-redir",
		Key:     "sk-key-redir",
		BaseURL: &redirectBase,
		Status:  common.ChannelStatusEnabled,
		Models:  odhub.Kling45ModelID,
		Group:   "default",
	}
	require.NoError(t, db.Create(&redirectCh).Error)
	redirectTask := model.Task{
		TaskID:    "task_od_proxy_redirect",
		UserId:    7,
		ChannelId: redirectCh.Id,
		Status:    model.TaskStatusSuccess,
		PrivateData: model.TaskPrivateData{
			Key:            "sk-key-redir",
			UpstreamTaskID: "vwt_upstream_redir",
		},
	}
	require.NoError(t, db.Create(&redirectTask).Error)

	w3 := httptest.NewRecorder()
	c3, _ := gin.CreateTestContext(w3)
	c3.Set("id", 7)
	c3.Params = gin.Params{{Key: "task_id", Value: "task_od_proxy_redirect"}}
	c3.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/task_od_proxy_redirect/content", nil)

	VideoProxy(c3)

	require.Equal(t, http.StatusOK, w3.Code)
	assert.Equal(t, "Bearer sk-key-redir", apiAuthOnRedirect)
	assert.Empty(t, cdnAuth, "Authorization header must be stripped when OpenDesign /content 302-redirects to presigned CDN/S3 URL")
	assert.Equal(t, fakeMP4, w3.Body.Bytes())

	// Admin session (role >= RoleAdminUser) can preview another user's video; non-admin user/API key gets 404.
	wAdmin := httptest.NewRecorder()
	cAdmin, _ := gin.CreateTestContext(wAdmin)
	cAdmin.Set("id", 1)
	cAdmin.Set("role", common.RoleAdminUser)
	cAdmin.Params = gin.Params{{Key: "task_id", Value: "task_od_proxy_1"}}
	cAdmin.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/task_od_proxy_1/content", nil)
	VideoProxy(cAdmin)
	require.Equal(t, http.StatusOK, wAdmin.Code)
	assert.Equal(t, fakeMP4, wAdmin.Body.Bytes())

	wOther := httptest.NewRecorder()
	cOther, _ := gin.CreateTestContext(wOther)
	cOther.Set("id", 99)
	cOther.Set("role", common.RoleCommonUser)
	cOther.Params = gin.Params{{Key: "task_id", Value: "task_od_proxy_1"}}
	cOther.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/task_od_proxy_1/content", nil)
	VideoProxy(cOther)
	assert.Equal(t, http.StatusNotFound, wOther.Code)

	// Range header forwarding + 206 Partial Content passthrough.
	wRange := httptest.NewRecorder()
	cRange, _ := gin.CreateTestContext(wRange)
	cRange.Set("id", 7)
	cRange.Params = gin.Params{{Key: "task_id", Value: "task_od_proxy_1"}}
	cRange.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/task_od_proxy_1/content", nil)
	cRange.Request.Header.Set("Range", "bytes=0-7")
	VideoProxy(cRange)
	require.Equal(t, http.StatusPartialContent, wRange.Code)
	assert.Equal(t, "bytes=0-7", receivedRange)
	assert.Equal(t, fakeMP4[:8], wRange.Body.Bytes())

	// Strict SSRF protection returns 403; admin gets Fetch Settings guidance, non-admin does not.
	fetchSetting.EnableSSRFProtection = true
	fetchSetting.AllowPrivateIp = false
	service.InitHttpClient()

	wSSRFAdmin := httptest.NewRecorder()
	cSSRFAdmin, _ := gin.CreateTestContext(wSSRFAdmin)
	cSSRFAdmin.Set("id", 1)
	cSSRFAdmin.Set("role", common.RoleAdminUser)
	cSSRFAdmin.Params = gin.Params{{Key: "task_id", Value: "task_od_proxy_1"}}
	cSSRFAdmin.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/task_od_proxy_1/content", nil)
	VideoProxy(cSSRFAdmin)
	require.Equal(t, http.StatusForbidden, wSSRFAdmin.Code)
	assert.Contains(t, wSSRFAdmin.Body.String(), "Fetch Settings")

	wSSRFUser := httptest.NewRecorder()
	cSSRFUser, _ := gin.CreateTestContext(wSSRFUser)
	cSSRFUser.Set("id", 7)
	cSSRFUser.Params = gin.Params{{Key: "task_id", Value: "task_od_proxy_1"}}
	cSSRFUser.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/task_od_proxy_1/content", nil)
	VideoProxy(cSSRFUser)
	require.Equal(t, http.StatusForbidden, wSSRFUser.Code)
	assert.NotContains(t, wSSRFUser.Body.String(), "Fetch Settings")
}
