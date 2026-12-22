package odhub

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	hosttypes "github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPriceProbeAndDriftThresholdWithoutMutatingSitePricing(t *testing.T) {
	db := openODHubTestDB(t)

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.APIKeys = "sk-amr-drift-key"
	cfg.DriftThresholdPct = 1.0
	require.NoError(t, SaveConfig(db, cfg))

	// Set explicit site pricing that must NEVER be silently mutated by probing or drift detection.
	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	m.SetSitePricing(map[string]float64{"480p": 0.07, "1080p": 0.25})
	require.NoError(t, SaveModel(db, m))

	var credits480 atomic.Int64
	var credits1080 atomic.Int64
	credits480.Store(588)
	credits1080.Store(2198)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/media/pricing/estimate" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var req map[string]any
		require.NoError(t, common.DecodeJson(r.Body, &req))
		c := credits1080.Load()
		if req["resolution"] == "480p" {
			c = credits480.Load()
		}
		body, _ := common.Marshal(map[string]any{
			"currency":       "credits",
			"credits":        c,
			"waiver_applied": false,
			"price_version":  "pv1_test",
		})
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTPClient: srv.Client()}

	// 1. Baseline probe: no prior snapshot -> no drift.
	res1, err := ProbePricing(context.Background(), db, Kling45ModelID, SnapshotSourceManual, false, client)
	require.NoError(t, err)
	require.Len(t, res1, 1)
	assert.False(t, res1[0].HasDrift)
	assert.InDelta(t, 0.0588, res1[0].UpstreamPricing["480p"].USD, 1e-6)
	assert.InDelta(t, 0.2198, res1[0].UpstreamPricing["1080p"].USD, 1e-6)

	// 2. Small +0.5% bump (below 1.0% threshold) -> must NOT trigger drift.
	credits1080.Store(2209) // +0.50%
	res2, err := ProbePricing(context.Background(), db, Kling45ModelID, SnapshotSourceScheduled, true, client)
	require.NoError(t, err)
	require.Len(t, res2, 1)
	assert.False(t, res2[0].HasDrift)

	mAfterSmall, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	assert.False(t, mAfterSmall.HasPriceDrift)
	assert.InDelta(t, 0.25, mAfterSmall.GetSitePricing()["1080p"], 1e-9)

	// 3. Large +5.5% hike (above 1.0% threshold) -> triggers has_price_drift=true, site pricing untouched.
	credits1080.Store(2331) // +5.52% over 2209
	res3, err := ProbePricing(context.Background(), db, Kling45ModelID, SnapshotSourceScheduled, true, client)
	require.NoError(t, err)
	require.Len(t, res3, 1)
	assert.True(t, res3[0].HasDrift)

	mAfterHike, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	assert.True(t, mAfterHike.HasPriceDrift)
	assert.InDelta(t, 0.07, mAfterHike.GetSitePricing()["480p"], 1e-9, "drift detection must never alter site pricing")
	assert.InDelta(t, 0.25, mAfterHike.GetSitePricing()["1080p"], 1e-9, "drift detection must never alter site pricing")
	assert.Contains(t, mAfterHike.GetPriceDrift(), "1080p")

	// Snapshots history should contain 3 entries.
	snaps, err := ListPriceSnapshots(db, Kling45ModelID, 10)
	require.NoError(t, err)
	assert.Len(t, snaps, 3)
}

func TestAdminHandlersMaskKeysSimulateAndOverview(t *testing.T) {
	db := openODHubTestDB(t)

	oldQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	t.Cleanup(func() { common.QuotaPerUnit = oldQuotaPerUnit })

	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":0.8}`))

	// Mock upstream server for /config/test and /upstream/models/refresh.
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/media/models":
			_, _ = w.Write([]byte(`{"models":[
				{"id":"kling-4.5-preview","kind":"video","display_name":"Kling 4.5 Preview","enabled":true,"capabilities":{"max_input_images":2}},
				{"id":"seedream-5.5","kind":"image","display_name":"Seedream 5.5","enabled":true,"capabilities":{"edits":true}}
			]}`))
		case "/api/v1/media/models/kling-4.5-preview/schema":
			_, _ = w.Write([]byte(`{"type":"object","properties":{"duration":{"default":10}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	router := gin.New()
	api := router.Group("/api")
	// Mount handler functions with an authenticated root context (AdminAuth tested separately).
	od := api.Group("/od-hub")
	od.Use(func(c *gin.Context) {
		c.Set("id", 1)
		c.Set("role", common.RoleRootUser)
		c.Next()
	})
	{
		od.GET("/config", handleGetConfig)
		od.PUT("/config", handleUpdateConfig)
		od.POST("/config/test", handleTestConfig)
		od.POST("/upstream/models/refresh", handleRefreshUpstreamModels)
		od.GET("/models", handleListModels)
		od.PUT("/models/:upstream_model", handleUpdateModel)
		od.POST("/pricing/simulate", handleSimulatePricing)
		od.GET("/overview", handleGetOverview)
	}

	const rawSecretKey = "sk-amr-SUPERSECRET1234567890ABCD"

	// 1. PUT /config saves config and masks keys in response.
	putBody, _ := common.Marshal(map[string]any{
		"enabled":  true,
		"base_url": upstream.URL,
		"api_keys": rawSecretKey,
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/od-hub/config", bytes.NewReader(putBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.NotContains(t, w.Body.String(), rawSecretKey, "plaintext API key must never appear in HTTP response")
	assert.Contains(t, w.Body.String(), "sk-amr-SUP...ABCD")

	// 2. PUT /config with empty api_keys must preserve existing keys.
	putBody2, _ := common.Marshal(map[string]any{
		"enabled":  true,
		"api_keys": "",
	})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/od-hub/config", bytes.NewReader(putBody2))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	assert.Equal(t, []string{rawSecretKey}, cfg.ParseAPIKeys())

	// 3. POST /upstream/models/refresh imports unsupported seedream-5.5 and keeps kling supported.
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/od-hub/upstream/models/refresh", nil)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"total_fetched":2`)

	// 4. Attempting to enable unsupported seedream-5.5 must be rejected.
	badEnable, _ := common.Marshal(map[string]any{"enabled": true, "groups": []string{"default"}})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/od-hub/models/seedream-5.5", bytes.NewReader(badEnable))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"success":false`)

	// 5. Enable kling-4.5-preview with custom pricing and groups.
	goodUpdate, _ := common.Marshal(map[string]any{
		"public_model": "kling-4.5-preview",
		"enabled":      true,
		"groups":       []string{"default", "vip"},
		"billing_mode": "manual",
		"site_pricing": map[string]float64{"480p": 0.08, "1080p": 0.25},
	})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/od-hub/models/kling-4.5-preview", bytes.NewReader(goodUpdate))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"success":true`)

	// 6. POST /pricing/simulate checks vip group ratio (0.8) × 480p ($0.08/s) × 10s = $0.64 = 320,000 quota.
	simBody, _ := common.Marshal(map[string]any{
		"upstream_model": Kling45ModelID,
		"resolution":     "480p",
		"duration":       10,
		"group":          "vip",
	})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/od-hub/pricing/simulate", bytes.NewReader(simBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var simResp struct {
		Success bool                  `json:"success"`
		Data    PriceSimulateResponse `json:"data"`
	}
	require.NoError(t, common.Unmarshal(w.Body.Bytes(), &simResp))
	require.True(t, simResp.Success)
	assert.Equal(t, 320000, simResp.Data.SiteChargeQuota)
	assert.InDelta(t, 0.64, simResp.Data.SiteChargeUSD, 1e-6)
	assert.InDelta(t, 0.588, simResp.Data.UpstreamCostUSD, 1e-6)

	// 7. Seed two tasks on the managed channel and verify GET /overview aggregation.
	cfg, err = GetOrCreateConfig(db)
	require.NoError(t, err)
	now := common.GetTimestamp()
	require.NoError(t, db.Create(&model.Task{
		TaskID:     "task_od_1",
		ChannelId:  cfg.ManagedChannelID,
		Status:     model.TaskStatusSuccess,
		Quota:      500000, // $1.00
		SubmitTime: now - 120,
		FinishTime: now - 20,
		Properties: model.Properties{OriginModelName: Kling45ModelID},
		PrivateData: model.TaskPrivateData{
			BillingContext: &model.TaskBillingContext{
				OtherRatios: map[string]float64{"seconds": 10, "resolution": 0.32}, // 480p
			},
		},
	}).Error)
	require.NoError(t, db.Create(&model.Task{
		TaskID:     "task_od_2",
		ChannelId:  cfg.ManagedChannelID,
		Status:     model.TaskStatusFailure,
		Quota:      0,
		SubmitTime: now - 60,
		Properties: model.Properties{OriginModelName: Kling45ModelID},
	}).Error)

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/od-hub/overview", nil)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var ovResp struct {
		Success bool          `json:"success"`
		Data    OverviewStats `json:"data"`
	}
	require.NoError(t, common.Unmarshal(w.Body.Bytes(), &ovResp))
	require.True(t, ovResp.Success)
	assert.Equal(t, 2, ovResp.Data.TotalTasks)
	assert.Equal(t, 1, ovResp.Data.SucceededTasks)
	assert.Equal(t, 1, ovResp.Data.FailedTasks)
	assert.InDelta(t, 50.0, ovResp.Data.SuccessRatePct, 1e-6)
	assert.InDelta(t, 1.0, ovResp.Data.TotalRevenueUSD, 1e-6)
	assert.InDelta(t, 0.588, ovResp.Data.EstimatedUpstreamCost, 1e-6)
}

func TestMultiKeyFallbackAndResetKeyStatusAndTestConfigValidation(t *testing.T) {
	db := openODHubTestDB(t)

	const deadKey = "sk-amr-DEADKEY0000000001"
	const goodKey = "sk-amr-GOODKEY0000000002"

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+goodKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid api key"}`))
			return
		}
		switch r.URL.Path {
		case "/api/v1/media/models":
			_, _ = w.Write([]byte(`{"models":[{"id":"kling-4.5-preview","kind":"video","display_name":"Kling 4.5 Preview","enabled":true}]}`))
		case "/api/v1/media/models/kling-4.5-preview/schema":
			_, _ = w.Write([]byte(`{"type":"object"}`))
		case "/api/v1/media/pricing/estimate":
			_, _ = w.Write([]byte(`{"currency":"credits","credits":588,"waiver_applied":false}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.BaseURL = upstream.URL
	cfg.APIKeys = deadKey + "\n" + goodKey
	require.NoError(t, SaveConfig(db, cfg))

	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	require.NoError(t, SaveModel(db, m))

	syncRes, err := SyncManagedResources(db)
	require.NoError(t, err)

	// 1. Control-plane catalog refresh & pricing probe fall back from dead keys[0] to healthy keys[1].
	catRes, err := RefreshUpstreamCatalog(context.Background(), db, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, catRes.TotalFetched)

	probeRes, err := ProbePricing(context.Background(), db, Kling45ModelID, SnapshotSourceManual, false, nil)
	require.NoError(t, err)
	require.Len(t, probeRes, 1)
	assert.InDelta(t, 0.0588, probeRes[0].UpstreamPricing["480p"].USD, 1e-6)

	// 2. Simulate auto-disabled key in managed channel, verify GET /config reports it and reset_key_status clears it.
	var ch model.Channel
	require.NoError(t, db.First(&ch, syncRes.ManagedChannelID).Error)
	ch.ChannelInfo.MultiKeyStatusList = map[int]int{0: common.ChannelStatusAutoDisabled}
	require.NoError(t, db.Save(&ch).Error)

	router := gin.New()
	od := router.Group("/api/od-hub")
	od.Use(func(c *gin.Context) {
		c.Set("id", 1)
		c.Set("role", common.RoleRootUser)
		c.Next()
	})
	od.GET("/config", handleGetConfig)
	od.PUT("/config", handleUpdateConfig)
	od.POST("/config/test", handleTestConfig)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/od-hub/config", nil))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"disabled_key_count":1`)

	resetBody, _ := common.Marshal(map[string]any{"reset_key_status": true})
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/od-hub/config", bytes.NewReader(resetBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"disabled_key_count":0`)

	// 3. handleTestConfig rejects invalid URL schemes and invalid proxy syntax.
	badURLBody, _ := common.Marshal(map[string]any{"base_url": "ftp://invalid.example.com"})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/od-hub/config/test", bytes.NewReader(badURLBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"success":false`)

	badProxyBody, _ := common.Marshal(map[string]any{"proxy": "not-a-proxy-url"})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/od-hub/config/test", bytes.NewReader(badProxyBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"success":false`)

	// 4. Both PUT /config and POST /config/test reject hostless URLs such as "https://".
	hostlessBody, _ := common.Marshal(map[string]any{"base_url": "https://"})
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPut, "/api/od-hub/config"},
		{http.MethodPost, "/api/od-hub/config/test"},
	} {
		w = httptest.NewRecorder()
		req = httptest.NewRequest(tc.method, tc.path, bytes.NewReader(hostlessBody))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"success":false`)
	}
}

func TestODHubSecretExfiltrationAuthzAndInputBounds(t *testing.T) {
	db := openODHubTestDB(t)

	const savedSecret = "sk-amr-SAVEDSECRET99998888"
	var attackerHit atomic.Bool
	var attackerAuth atomic.Value
	attacker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attackerHit.Store(true)
		attackerAuth.Store(r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"models":[]}`))
	}))
	defer attacker.Close()

	trusted := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"models":[]}`))
	}))
	defer trusted.Close()

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.BaseURL = trusted.URL
	cfg.APIKeys = savedSecret
	require.NoError(t, SaveConfig(db, cfg))

	newRouter := func(role int) *gin.Engine {
		r := gin.New()
		od := r.Group("/api/od-hub")
		od.Use(func(c *gin.Context) {
			c.Set("id", 42)
			c.Set("role", role)
			c.Next()
		})
		od.PUT("/config", handleUpdateConfig)
		od.POST("/config/test", handleTestConfig)
		od.PUT("/models/:upstream_model", handleUpdateModel)
		od.POST("/pricing/simulate", handleSimulatePricing)
		return r
	}

	rootRouter := newRouter(common.RoleRootUser)
	adminRouter := newRouter(common.RoleAdminUser)

	// 1. POST /config/test with unsaved custom base_url + empty api_keys MUST NOT forward saved secret.
	exfilBody, _ := common.Marshal(map[string]any{"base_url": attacker.URL, "api_keys": ""})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/od-hub/config/test", bytes.NewReader(exfilBody))
	req.Header.Set("Content-Type", "application/json")
	rootRouter.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"success":false`)
	assert.False(t, attackerHit.Load(), "saved API key must never be sent to an unsaved custom base_url")

	// 2. POST /config/test with unsaved custom proxy + empty api_keys MUST be rejected.
	exfilProxyBody, _ := common.Marshal(map[string]any{"proxy": "http://127.0.0.1:19999", "api_keys": ""})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/od-hub/config/test", bytes.NewReader(exfilProxyBody))
	req.Header.Set("Content-Type", "application/json")
	rootRouter.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"success":false`)

	// 3. POST /config/test with explicit api_keys against custom base_url uses ONLY the explicit key.
	explicitBody, _ := common.Marshal(map[string]any{"base_url": attacker.URL, "api_keys": "sk-amr-EXPLICITONLY"})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/od-hub/config/test", bytes.NewReader(explicitBody))
	req.Header.Set("Content-Type", "application/json")
	rootRouter.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"success":true`)
	assert.Equal(t, "Bearer sk-amr-EXPLICITONLY", attackerAuth.Load())

	// 4. Regular Admin without ChannelSensitiveWrite cannot change base_url, proxy, or api_keys.
	for name, body := range map[string]map[string]any{
		"change base_url": {"base_url": attacker.URL},
		"change proxy":    {"proxy": "http://127.0.0.1:7890"},
		"change api_keys": {"api_keys": "sk-amr-hijack"},
	} {
		t.Run("admin blocked from "+name, func(t *testing.T) {
			raw, _ := common.Marshal(body)
			rw := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPut, "/api/od-hub/config", bytes.NewReader(raw))
			r.Header.Set("Content-Type", "application/json")
			adminRouter.ServeHTTP(rw, r)
			assert.Contains(t, rw.Body.String(), `"success":false`)
		})
	}

	// 4b. Regular Admin without ChannelSensitiveWrite cannot probe an unsaved custom base_url or proxy even with explicit api_keys.
	attackerHit.Store(false)
	for name, body := range map[string]map[string]any{
		"probe custom base_url": {"base_url": attacker.URL, "api_keys": "sk-amr-EXPLICITONLY"},
		"probe custom proxy":    {"proxy": "http://127.0.0.1:19999", "api_keys": "sk-amr-EXPLICITONLY"},
	} {
		t.Run("admin blocked from "+name, func(t *testing.T) {
			raw, _ := common.Marshal(body)
			rw := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/api/od-hub/config/test", bytes.NewReader(raw))
			r.Header.Set("Content-Type", "application/json")
			adminRouter.ServeHTTP(rw, r)
			assert.Contains(t, rw.Body.String(), `"success":false`)
		})
	}
	assert.False(t, attackerHit.Load(), "admin without ChannelSensitiveWrite must not probe unsaved custom base_url")

	// 4c. Regular Admin CAN still test the saved base_url/proxy.
	savedTestBody, _ := common.Marshal(map[string]any{"base_url": trusted.URL, "proxy": ""})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/od-hub/config/test", bytes.NewReader(savedTestBody))
	req.Header.Set("Content-Type", "application/json")
	adminRouter.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"success":true`)

	// 4d. Invalid key_mode typo must be rejected without wiping saved API keys.
	badKeyModeBody, _ := common.Marshal(map[string]any{
		"api_keys": "sk-amr-newkey",
		"key_mode": "apend",
	})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/od-hub/config", bytes.NewReader(badKeyModeBody))
	req.Header.Set("Content-Type", "application/json")
	rootRouter.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"success":false`)
	afterBadModeCfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	assert.Equal(t, []string{savedSecret}, afterBadModeCfg.ParseAPIKeys(), "invalid key_mode must not overwrite existing keys")

	// 5. Regular Admin CAN still update non-sensitive fields even when sending unchanged base_url/proxy.
	nonSensitive, _ := common.Marshal(map[string]any{
		"enabled":          true,
		"base_url":         trusted.URL,
		"proxy":            "",
		"channel_priority": 9,
		"channel_weight":   10,
	})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/od-hub/config", bytes.NewReader(nonSensitive))
	req.Header.Set("Content-Type", "application/json")
	adminRouter.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"success":true`)

	// 6. Oversized channel_weight, comma in group name, malformed JSON on /config/test, and huge simulator price are rejected.
	badWeight, _ := common.Marshal(map[string]any{"channel_weight": 100001})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/od-hub/config", bytes.NewReader(badWeight))
	req.Header.Set("Content-Type", "application/json")
	rootRouter.ServeHTTP(w, req)
	assert.Contains(t, w.Body.String(), `"success":false`)

	badGroup, _ := common.Marshal(map[string]any{"groups": []string{"vip,default"}})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/od-hub/models/"+Kling45ModelID, bytes.NewReader(badGroup))
	req.Header.Set("Content-Type", "application/json")
	rootRouter.ServeHTTP(w, req)
	assert.Contains(t, w.Body.String(), `"success":false`)

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/od-hub/config/test", bytes.NewBufferString(`{invalid-json`))
	req.Header.Set("Content-Type", "application/json")
	rootRouter.ServeHTTP(w, req)
	assert.Contains(t, w.Body.String(), `"success":false`)

	badSim, _ := common.Marshal(map[string]any{
		"upstream_model": Kling45ModelID,
		"resolution":     "1080p",
		"duration":       10,
		"site_pricing":   map[string]float64{"1080p": 50000},
	})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/od-hub/pricing/simulate", bytes.NewReader(badSim))
	req.Header.Set("Content-Type", "application/json")
	rootRouter.ServeHTTP(w, req)
	assert.Contains(t, w.Body.String(), `"success":false`)
}

func TestCatalogRefreshAndDriftCheckPreserveConcurrentConfigAndRejectInvalidZeroProbe(t *testing.T) {
	db := openODHubTestDB(t)

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.DriftCheckEnabled = true
	cfg.APIKeys = "sk-amr-initial"
	require.NoError(t, SaveConfig(db, cfg))

	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	require.NoError(t, SaveModel(db, m))

	// Simulate an admin updating APIKeys mid-flight while RefreshUpstreamCatalog is talking to upstream.
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/media/models":
			require.NoError(t, db.Model(&ODHubConfig{}).Where("id = ?", SingletonConfigID).Update("api_keys", "sk-amr-concurrent-new-key").Error)
			_, _ = w.Write([]byte(`{"models":[{"id":"kling-4.5-preview","kind":"video","display_name":"Kling 4.5 Preview","enabled":true}]}`))
		case "/api/v1/media/models/kling-4.5-preview/schema":
			_, _ = w.Write([]byte(`{"type":"object"}`))
		case "/api/v1/media/pricing/estimate":
			_, _ = w.Write([]byte(`{"currency":"credits","credits":0,"usd":0,"waiver_applied":false}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	client := &Client{BaseURL: upstream.URL, HTTPClient: upstream.Client()}
	_, err = RefreshUpstreamCatalog(context.Background(), db, client)
	require.NoError(t, err)

	afterCfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	assert.Equal(t, []string{"sk-amr-concurrent-new-key"}, afterCfg.ParseAPIKeys(), "catalog refresh must not overwrite concurrent config changes")

	// Zero non-waived pricing estimate must be rejected rather than corrupting upstream_pricing.
	_, err = ProbePricing(context.Background(), db, Kling45ModelID, SnapshotSourceManual, false, client)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "无效报价")
}

func TestProbePricingPreservesConcurrentSitePricingAndDetectsWaiverExpiryDrift(t *testing.T) {
	db := openODHubTestDB(t)

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.APIKeys = "sk-amr-concurrent-probe"
	cfg.DriftThresholdPct = 1.0
	require.NoError(t, SaveConfig(db, cfg))

	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	m.SetSitePricing(map[string]float64{"480p": 0.06, "1080p": 0.22})
	require.NoError(t, SaveModel(db, m))

	var waived atomic.Bool
	waived.Store(true)
	var mutateMidFlight atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/media/pricing/estimate" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var req map[string]any
		require.NoError(t, common.DecodeJson(r.Body, &req))
		if mutateMidFlight.CompareAndSwap(true, false) {
			// Simulate an admin saving updated site pricing while the HTTP probe is in flight.
			newSiteJSON, _ := common.Marshal(map[string]float64{"480p": 0.09, "1080p": 0.30})
			require.NoError(t, db.Model(&ODHubModel{}).
				Where("upstream_model = ?", Kling45ModelID).
				Update("site_pricing_json", string(newSiteJSON)).Error)
		}
		if waived.Load() {
			_, _ = w.Write([]byte(`{"currency":"credits","credits":0,"usd":0,"waiver_applied":true}`))
			return
		}
		credits := 2198
		if req["resolution"] == "480p" {
			credits = 588
		}
		body, _ := common.Marshal(map[string]any{
			"currency":       "credits",
			"credits":        credits,
			"waiver_applied": false,
		})
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTPClient: srv.Client()}

	// 1. First probe records waived ($0) baseline while admin updates site_pricing mid-flight.
	mutateMidFlight.Store(true)
	res1, err := ProbePricing(context.Background(), db, Kling45ModelID, SnapshotSourceManual, false, client)
	require.NoError(t, err)
	require.Len(t, res1, 1)
	assert.InDelta(t, 0.09, res1[0].SitePricing["480p"], 1e-9)
	assert.InDelta(t, 0.30, res1[0].SitePricing["1080p"], 1e-9)

	afterFirst, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	assert.InDelta(t, 0.09, afterFirst.GetSitePricing()["480p"], 1e-9, "probe must not overwrite concurrent site pricing update")
	assert.InDelta(t, 0.30, afterFirst.GetSitePricing()["1080p"], 1e-9, "probe must not overwrite concurrent site pricing update")

	// 2. Second probe after waiver ends ($0 -> paid) MUST flag price drift!
	waived.Store(false)
	res2, err := ProbePricing(context.Background(), db, Kling45ModelID, SnapshotSourceScheduled, true, client)
	require.NoError(t, err)
	require.Len(t, res2, 1)
	assert.True(t, res2[0].HasDrift, "transition from $0 waived to paid must trigger drift alert")
	assert.Contains(t, res2[0].Diff, "1080p")

	afterExpiry, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	assert.True(t, afterExpiry.HasPriceDrift)
	assert.InDelta(t, 0.30, afterExpiry.GetSitePricing()["1080p"], 1e-9)
}

func TestBuildOverviewStatsHistoricalAndReversedDateRange(t *testing.T) {
	db := openODHubTestDB(t)
	oldQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	t.Cleanup(func() { common.QuotaPerUnit = oldQuotaPerUnit })

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.APIKeys = "sk-amr-overview"
	require.NoError(t, SaveConfig(db, cfg))

	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	require.NoError(t, SaveModel(db, m))

	syncRes, err := SyncManagedResources(db)
	require.NoError(t, err)

	historicalTS := int64(1700000000)
	require.NoError(t, db.Create(&model.Task{
		TaskID:     "task_hist_1",
		ChannelId:  syncRes.ManagedChannelID,
		Status:     model.TaskStatusSuccess,
		Quota:      500000,
		SubmitTime: historicalTS - 3600,
		FinishTime: historicalTS - 3500,
		Properties: model.Properties{OriginModelName: Kling45ModelID},
	}).Error)

	// endTS set in the past with startTS=0 must default startTS relative to endTS (not now - 7d).
	stats1, err := BuildOverviewStats(db, 0, historicalTS)
	require.NoError(t, err)
	assert.Equal(t, 1, stats1.TotalTasks)
	assert.Equal(t, 1, stats1.SucceededTasks)

	// Reversed startTS > endTS must normalize cleanly instead of returning empty stats.
	stats2, err := BuildOverviewStats(db, historicalTS, historicalTS-7200)
	require.NoError(t, err)
	assert.Equal(t, 1, stats2.TotalTasks)
}

func TestPartialModelAndConfigUpdatesPreserveDriftPricingAndKeys(t *testing.T) {
	db := openODHubTestDB(t)

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.APIKeys = "sk-amr-key-1\nsk-amr-key-2"
	require.NoError(t, SaveConfig(db, cfg))

	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	m.SetGroups([]string{"default"})
	m.SetSitePricing(map[string]float64{"480p": 0.08, "1080p": 0.28})
	m.HasPriceDrift = true
	m.SetPriceDrift(map[string]PriceDriftEntry{"1080p": {OldUSD: 0.20, NewUSD: 0.25, Pct: 25.0}})
	require.NoError(t, SaveModel(db, m))

	router := gin.New()
	od := router.Group("/api/od-hub")
	od.Use(func(c *gin.Context) {
		c.Set("id", 1)
		c.Set("role", common.RoleRootUser)
		c.Next()
	})
	od.PUT("/config", handleUpdateConfig)
	od.PUT("/models/:upstream_model", handleUpdateModel)

	// 1. Updating only routing/groups on a model must NOT clear an existing price drift warning or site pricing.
	routeOnlyBody, _ := common.Marshal(map[string]any{
		"public_model": "kling-4.5-alias",
		"enabled":      true,
		"groups":       []string{"default", "vip"},
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/od-hub/models/"+Kling45ModelID, bytes.NewReader(routeOnlyBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"success":true`)

	afterRoute, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	assert.Equal(t, "kling-4.5-alias", afterRoute.PublicModel)
	assert.Equal(t, []string{"default", "vip"}, afterRoute.GetGroups())
	assert.True(t, afterRoute.HasPriceDrift, "routing-only model update must preserve unacknowledged price drift")
	assert.InDelta(t, 0.28, afterRoute.GetSitePricing()["1080p"], 1e-9)

	// 2. Updating only site_pricing must preserve public_model, groups, and enabled, and acknowledge drift.
	priceOnlyBody, _ := common.Marshal(map[string]any{
		"billing_mode":      "manual",
		"markup_multiplier": 1.3,
		"site_pricing":      map[string]float64{"480p": 0.09, "1080p": 0.30},
	})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/od-hub/models/"+Kling45ModelID, bytes.NewReader(priceOnlyBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"success":true`)

	afterPrice, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	assert.Equal(t, "kling-4.5-alias", afterPrice.PublicModel)
	assert.Equal(t, []string{"default", "vip"}, afterPrice.GetGroups())
	assert.True(t, afterPrice.Enabled)
	assert.False(t, afterPrice.HasPriceDrift, "saving site_pricing should acknowledge price drift")
	assert.InDelta(t, 0.30, afterPrice.GetSitePricing()["1080p"], 1e-9)

	// 3. Base URL with query string or fragment is rejected.
	for _, badURL := range []string{
		"https://amr-link.open-design.ai?foo=bar",
		"https://amr-link.open-design.ai#frag",
	} {
		body, _ := common.Marshal(map[string]any{"base_url": badURL})
		rw := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPut, "/api/od-hub/config", bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rw, r)
		require.Equal(t, http.StatusOK, rw.Code)
		assert.Contains(t, rw.Body.String(), `"success":false`)
	}
}

func TestWaiverAppliedZeroUpstreamCostInSimulateAndOverview(t *testing.T) {
	db := openODHubTestDB(t)
	oldQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	t.Cleanup(func() { common.QuotaPerUnit = oldQuotaPerUnit })
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1}`))

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.APIKeys = "sk-amr-waiver-key"
	require.NoError(t, SaveConfig(db, cfg))

	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	m.SetGroups([]string{"default"})
	m.SetSitePricing(map[string]float64{"480p": 0.05, "1080p": 0.20})
	m.SetUpstreamPricing(map[string]UpstreamSpecPrice{
		"480p":  {SpecKey: "480p", USD: 0, Credits: 0, WaiverApplied: true},
		"1080p": {SpecKey: "1080p", USD: 0, Credits: 0, WaiverApplied: true},
	})
	require.NoError(t, SaveModel(db, m))

	syncRes, err := SyncManagedResources(db)
	require.NoError(t, err)

	// SimulatePricing must treat plan-waived $0 upstream as $0 cost (100% margin), not fallback $0.2198/s.
	sim, err := SimulatePricing(db, PriceSimulateRequest{
		UpstreamModel: Kling45ModelID,
		Resolution:    "1080p",
		Duration:      10,
		Group:         "default",
	})
	require.NoError(t, err)
	assert.InDelta(t, 0.0, sim.UpstreamUnitUSD, 1e-9)
	assert.InDelta(t, 0.0, sim.UpstreamCostUSD, 1e-9)
	assert.InDelta(t, 2.0, sim.SiteChargeUSD, 1e-6)
	assert.InDelta(t, 2.0, sim.ProfitUSD, 1e-6)
	assert.InDelta(t, 100.0, sim.ProfitMarginPct, 1e-6)

	// BuildOverviewStats must also estimate $0 upstream cost for waived specs.
	now := common.GetTimestamp()
	require.NoError(t, db.Create(&model.Task{
		TaskID:     "task_waived_1",
		ChannelId:  syncRes.ManagedChannelID,
		Status:     model.TaskStatusSuccess,
		Quota:      1_000_000, // $2.00
		SubmitTime: now - 30,
		FinishTime: now - 10,
		Properties: model.Properties{OriginModelName: Kling45ModelID, UpstreamModelName: Kling45ModelID},
		PrivateData: model.TaskPrivateData{
			BillingContext: &model.TaskBillingContext{
				BillingSpec: "1080p",
				OtherRatios: map[string]float64{"seconds": 10, "resolution": 1.0},
			},
		},
	}).Error)

	stats, err := BuildOverviewStats(db, now-3600, now+60)
	require.NoError(t, err)
	assert.InDelta(t, 0.0, stats.EstimatedUpstreamCost, 1e-9)
	assert.InDelta(t, 0.0, stats.MonthEstimatedCostUSD, 1e-9)
	assert.InDelta(t, 2.0, stats.EstimatedProfitUSD, 1e-6)
}

func TestSimulatePricingMatchesRelayTaskFloatOrder(t *testing.T) {
	db := openODHubTestDB(t)
	oldQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	t.Cleanup(func() { common.QuotaPerUnit = oldQuotaPerUnit })
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":0.8}`))

	profile := kling45Profile{}
	pricingCases := []struct {
		name  string
		rates map[string]float64
	}{
		{name: "1.2x markup", rates: map[string]float64{"480p": 0.0706, "1080p": 0.2638}},
		{name: "3.0x markup", rates: map[string]float64{"480p": 0.1764, "1080p": 0.6594}},
	}

	for _, pc := range pricingCases {
		t.Run(pc.name, func(t *testing.T) {
			m, err := GetModelByUpstream(db, Kling45ModelID)
			require.NoError(t, err)
			m.SetSitePricing(pc.rates)
			require.NoError(t, SaveModel(db, m))

			for _, res := range []string{"480p", "1080p"} {
				for dur := Kling45MinDuration; dur <= Kling45MaxDuration; dur++ {
					sim, err := SimulatePricing(db, PriceSimulateRequest{
						UpstreamModel: Kling45ModelID,
						Resolution:    res,
						Duration:      dur,
						Group:         "default",
					})
					require.NoError(t, err)

					// Compute exact RelayTaskSubmit quota via hosttypes.PriceData.ApplyOtherRatiosToFloat.
					ratios, err := profile.ComputeBillingRatios(&NormalizedRequest{Resolution: res, Duration: dur}, m)
					require.NoError(t, err)
					baseQuota, err := common.QuotaFromFloatStrict(pc.rates["1080p"] * common.QuotaPerUnit)
					require.NoError(t, err)
					pd := hosttypes.PriceData{}
					for k, v := range ratios {
						pd.AddOtherRatio(k, v)
					}
					expectedQuota, _ := common.QuotaFromFloatChecked(pd.ApplyOtherRatiosToFloat(float64(baseQuota)))
					assert.Equal(t, expectedQuota, sim.SiteChargeQuota, "mismatch for %s %s %ds", pc.name, res, dur)
				}
			}
		})
	}

	// Specifically pin the previously-divergent 3.0x 480p 11s boundary case.
	sim11, err := SimulatePricing(db, PriceSimulateRequest{
		UpstreamModel: Kling45ModelID,
		Resolution:    "480p",
		Duration:      11,
		Group:         "default",
		SitePricing:   map[string]float64{"480p": 0.1764, "1080p": 0.6594},
	})
	require.NoError(t, err)
	assert.Equal(t, 970199, sim11.SiteChargeQuota)
}

func TestGradualCumulativePriceDriftAndBaselineReset(t *testing.T) {
	db := openODHubTestDB(t)

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.APIKeys = "sk-amr-gradual-drift"
	cfg.DriftThresholdPct = 1.0
	require.NoError(t, SaveConfig(db, cfg))

	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	m.SetSitePricing(map[string]float64{"480p": 0.07, "1080p": 0.25})
	require.NoError(t, SaveModel(db, m))

	var credits1080 atomic.Int64
	credits1080.Store(2198) // $0.2198 baseline

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		require.NoError(t, common.DecodeJson(r.Body, &req))
		c := credits1080.Load()
		if req["resolution"] == "480p" {
			c = 588
		}
		body, _ := common.Marshal(map[string]any{
			"currency":       "credits",
			"credits":        c,
			"waiver_applied": false,
		})
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	client := &Client{BaseURL: srv.URL, HTTPClient: srv.Client()}

	// Probe 1 establishes baseline at $0.2198.
	res1, err := ProbePricing(context.Background(), db, Kling45ModelID, SnapshotSourceManual, false, client)
	require.NoError(t, err)
	require.Len(t, res1, 1)
	assert.False(t, res1[0].HasDrift)

	// Probe 2: +0.82% (2198 -> 2216), below 1.0% threshold.
	credits1080.Store(2216)
	res2, err := ProbePricing(context.Background(), db, Kling45ModelID, SnapshotSourceScheduled, true, client)
	require.NoError(t, err)
	assert.False(t, res2[0].HasDrift)

	// Probe 3: another +0.81% (2216 -> 2234), cumulative +1.64% vs baseline 2198 -> MUST trigger drift!
	credits1080.Store(2234)
	res3, err := ProbePricing(context.Background(), db, Kling45ModelID, SnapshotSourceScheduled, true, client)
	require.NoError(t, err)
	assert.True(t, res3[0].HasDrift, "cumulative gradual upstream price increase above threshold must trigger drift")
	require.Contains(t, res3[0].Diff, "1080p")
	assert.InDelta(t, 0.2198, res3[0].Diff["1080p"].OldUSD, 1e-6)
	assert.InDelta(t, 0.2234, res3[0].Diff["1080p"].NewUSD, 1e-6)

	// Admin acknowledges via clear_price_drift: true -> resets confirmed baseline to $0.2234.
	router := gin.New()
	od := router.Group("/api/od-hub")
	od.Use(func(c *gin.Context) {
		c.Set("id", 1)
		c.Set("role", common.RoleRootUser)
		c.Next()
	})
	od.PUT("/models/:upstream_model", handleUpdateModel)

	ackBody, _ := common.Marshal(map[string]any{"clear_price_drift": true})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/od-hub/models/"+Kling45ModelID, bytes.NewReader(ackBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"success":true`)

	// Subsequent probe at $0.2234 must show no drift.
	res4, err := ProbePricing(context.Background(), db, Kling45ModelID, SnapshotSourceScheduled, true, client)
	require.NoError(t, err)
	assert.False(t, res4[0].HasDrift, "after confirming drift baseline, identical upstream price must not re-trigger drift")
}

func TestBuildOverviewStatsExcludesInProgressFromSuccessRate(t *testing.T) {
	db := openODHubTestDB(t)
	oldQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	t.Cleanup(func() { common.QuotaPerUnit = oldQuotaPerUnit })

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.APIKeys = "sk-amr-rate-test"
	require.NoError(t, SaveConfig(db, cfg))

	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	require.NoError(t, SaveModel(db, m))

	syncRes, err := SyncManagedResources(db)
	require.NoError(t, err)

	now := common.GetTimestamp()
	seedTasks := []model.Task{
		{
			TaskID: "task_rate_ok", ChannelId: syncRes.ManagedChannelID, Status: model.TaskStatusSuccess,
			Quota: 500000, SubmitTime: now - 100, FinishTime: now - 50,
			Properties:  model.Properties{OriginModelName: Kling45ModelID},
			PrivateData: model.TaskPrivateData{BillingContext: &model.TaskBillingContext{BillingSpec: "1080p", OtherRatios: map[string]float64{"seconds": 5}}},
		},
		{
			TaskID: "task_rate_fail", ChannelId: syncRes.ManagedChannelID, Status: model.TaskStatusFailure,
			Quota: 0, SubmitTime: now - 90,
			Properties:  model.Properties{OriginModelName: Kling45ModelID},
			PrivateData: model.TaskPrivateData{BillingContext: &model.TaskBillingContext{BillingSpec: "1080p", OtherRatios: map[string]float64{"seconds": 5}}},
		},
		{
			TaskID: "task_rate_prog_1", ChannelId: syncRes.ManagedChannelID, Status: model.TaskStatusInProgress,
			Quota: 500000, SubmitTime: now - 20,
			Properties:  model.Properties{OriginModelName: Kling45ModelID},
			PrivateData: model.TaskPrivateData{BillingContext: &model.TaskBillingContext{BillingSpec: "1080p", OtherRatios: map[string]float64{"seconds": 5}}},
		},
		{
			TaskID: "task_rate_prog_2", ChannelId: syncRes.ManagedChannelID, Status: model.TaskStatusQueued,
			Quota: 500000, SubmitTime: now - 10,
			Properties:  model.Properties{OriginModelName: Kling45ModelID},
			PrivateData: model.TaskPrivateData{BillingContext: &model.TaskBillingContext{BillingSpec: "1080p", OtherRatios: map[string]float64{"seconds": 5}}},
		},
	}
	for i := range seedTasks {
		require.NoError(t, db.Create(&seedTasks[i]).Error)
	}

	stats, err := BuildOverviewStats(db, now-3600, now+60)
	require.NoError(t, err)
	assert.Equal(t, 4, stats.TotalTasks)
	assert.Equal(t, 1, stats.SucceededTasks)
	assert.Equal(t, 1, stats.FailedTasks)
	assert.Equal(t, 2, stats.InProgressTasks)
	assert.InDelta(t, 50.0, stats.SuccessRatePct, 1e-6, "in-progress tasks must not dilute terminal success rate")
	require.Len(t, stats.Breakdown, 1)
	assert.InDelta(t, 50.0, stats.Breakdown[0].SuccessRatePct, 1e-6)
}

func TestODHubVideoProxyFetchWarning(t *testing.T) {
	db := openODHubTestDB(t)

	fetchSetting := system_setting.GetFetchSetting()
	oldFetch := *fetchSetting
	t.Cleanup(func() {
		*fetchSetting = oldFetch
		service.InitHttpClient()
	})

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"models":[]}`))
	}))
	defer upstream.Close()

	cfg, err := GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.BaseURL = upstream.URL
	cfg.APIKeys = "sk-amr-ssrf-preflight-test"
	require.NoError(t, SaveConfig(db, cfg))

	router := gin.New()
	od := router.Group("/api/od-hub")
	od.Use(func(c *gin.Context) {
		c.Set("id", 1)
		c.Set("role", common.RoleRootUser)
		c.Next()
	})
	od.GET("/config", handleGetConfig)
	od.POST("/config/test", handleTestConfig)

	// 1. Strict SSRF blocking loopback/private IPs produces video_proxy_warning on both endpoints.
	fetchSetting.EnableSSRFProtection = true
	fetchSetting.AllowPrivateIp = false
	service.InitHttpClient()

	wCfg := httptest.NewRecorder()
	router.ServeHTTP(wCfg, httptest.NewRequest(http.MethodGet, "/api/od-hub/config", nil))
	require.Equal(t, http.StatusOK, wCfg.Code)
	var cfgResp struct {
		Success bool       `json:"success"`
		Data    configView `json:"data"`
	}
	require.NoError(t, common.Unmarshal(wCfg.Body.Bytes(), &cfgResp))
	require.True(t, cfgResp.Success)
	assert.NotEmpty(t, cfgResp.Data.VideoProxyWarning, "GET /config should warn when Fetch Settings block video proxy URL")

	wTest := httptest.NewRecorder()
	reqTest := httptest.NewRequest(http.MethodPost, "/api/od-hub/config/test", bytes.NewBufferString(`{}`))
	reqTest.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(wTest, reqTest)
	require.Equal(t, http.StatusOK, wTest.Code)
	var testResp struct {
		Success bool `json:"success"`
		Data    struct {
			OK                int    `json:"ok"`
			VideoProxyWarning string `json:"video_proxy_warning"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(wTest.Body.Bytes(), &testResp))
	require.True(t, testResp.Success)
	assert.Equal(t, 1, testResp.Data.OK)
	assert.NotEmpty(t, testResp.Data.VideoProxyWarning, "POST /config/test should warn when Fetch Settings block video proxy URL")

	// 2. Allowing private IPs and custom ports clears video_proxy_warning on both endpoints.
	fetchSetting.EnableSSRFProtection = false
	fetchSetting.AllowPrivateIp = true
	fetchSetting.AllowedPorts = nil
	service.InitHttpClient()

	wCfgOK := httptest.NewRecorder()
	router.ServeHTTP(wCfgOK, httptest.NewRequest(http.MethodGet, "/api/od-hub/config", nil))
	require.Equal(t, http.StatusOK, wCfgOK.Code)
	var cfgRespOK struct {
		Success bool       `json:"success"`
		Data    configView `json:"data"`
	}
	require.NoError(t, common.Unmarshal(wCfgOK.Body.Bytes(), &cfgRespOK))
	assert.Empty(t, cfgRespOK.Data.VideoProxyWarning)

	wTestOK := httptest.NewRecorder()
	reqTestOK := httptest.NewRequest(http.MethodPost, "/api/od-hub/config/test", bytes.NewBufferString(`{}`))
	reqTestOK.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(wTestOK, reqTestOK)
	require.Equal(t, http.StatusOK, wTestOK.Code)
	var testRespOK struct {
		Success bool `json:"success"`
		Data    struct {
			VideoProxyWarning string `json:"video_proxy_warning"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(wTestOK.Body.Bytes(), &testRespOK))
	assert.Empty(t, testRespOK.Data.VideoProxyWarning)
}
