package router

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/odhub"
	"github.com/QuantumNous/new-api/relay"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tinyPNGBytes() []byte {
	b, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=")
	return b
}

func TestOpenDesignVideoRelayFullPipelineE2E(t *testing.T) {
	require.NoError(t, i18n.Init())
	gin.SetMode(gin.TestMode)

	originalIsMasterNode := common.IsMasterNode
	originalRedisEnabled := common.RedisEnabled
	originalSQLitePath := common.SQLitePath
	originalMainDatabaseType := common.MainDatabaseType()
	originalLogDatabaseType := common.LogDatabaseType()
	originalSQLDSN, hadSQLDSN := os.LookupEnv("SQL_DSN")

	common.IsMasterNode = false
	common.RedisEnabled = false
	common.SQLitePath = fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	require.NoError(t, os.Setenv("SQL_DSN", "local"))
	require.NoError(t, model.InitDB())
	model.LOG_DB = model.DB
	db := model.DB

	// Preserve and restore global state.
	oldMemCache := common.MemoryCacheEnabled
	oldQuotaPerUnit := common.QuotaPerUnit
	oldOptionMap := common.OptionMap
	oldRetryTimes := common.RetryTimes
	oldGetAdaptor := service.GetTaskAdaptorFunc
	fetchSetting := system_setting.GetFetchSetting()
	oldFetch := *fetchSetting

	common.MemoryCacheEnabled = true
	common.QuotaPerUnit = 500000
	common.RetryTimes = 0
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	fetchSetting.EnableSSRFProtection = false
	fetchSetting.AllowPrivateIp = true
	fetchSetting.AllowedPorts = nil
	service.InitHttpClient()
	service.GetTaskAdaptorFunc = func(platform constant.TaskPlatform) service.TaskPollingAdaptor {
		return relay.GetTaskAdaptor(platform)
	}

	t.Cleanup(func() {
		odhub.Reset()
		common.MemoryCacheEnabled = oldMemCache
		common.QuotaPerUnit = oldQuotaPerUnit
		common.OptionMap = oldOptionMap
		common.RetryTimes = oldRetryTimes
		service.GetTaskAdaptorFunc = oldGetAdaptor
		*fetchSetting = oldFetch
		if sqlDB, err := model.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
		common.IsMasterNode = originalIsMasterNode
		common.RedisEnabled = originalRedisEnabled
		common.SQLitePath = originalSQLitePath
		common.SetDatabaseTypes(originalMainDatabaseType, originalLogDatabaseType)
		if hadSQLDSN {
			_ = os.Setenv("SQL_DSN", originalSQLDSN)
		} else {
			_ = os.Unsetenv("SQL_DSN")
		}
	})

	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.Token{},
		&model.Ability{},
		&model.Channel{},
		&model.Option{},
		&model.Task{},
		&model.Log{},
		&model.QuotaData{},
		&model.BillingCorrectionRule{},
		&model.UserSubscription{},
	))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":0.8}`))
	require.NoError(t, odhub.Init(db))

	// Controllable mock OpenDesign upstream server.
	var (
		mu             sync.Mutex
		taskCounter    atomic.Int64
		submitPayloads = make(map[string]map[string]any)
		submitAuths    = make(map[string]string)
		submitIdemKeys = make(map[string]string)
		pollResponses  = make(map[string][]struct {
			code int
			body string
		})
		s3PutAuthHeaders  []string
		contentAuthHeader string
		uploadInitHook    func(authHeader string) (int, string)
		fakeMP4           = []byte("\x00\x00\x00\x18ftypmp42opendesign-e2e-mp4")
	)

	var upstream *httptest.Server
	upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/media/uploads":
			mu.Lock()
			hook := uploadInitHook
			mu.Unlock()
			if hook != nil {
				if code, body := hook(r.Header.Get("Authorization")); code > 0 {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(code)
					_, _ = w.Write([]byte(body))
					return
				}
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"asset_id":"ast_e2e_1","upload_url":"` + upstream.URL + `/s3/put-1","upload_headers":{"Content-Type":"image/png","Authorization":"must-be-stripped"}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/s3/put-1":
			mu.Lock()
			s3PutAuthHeaders = append(s3PutAuthHeaders, r.Header.Get("Authorization"))
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/media/uploads/ast_e2e_1/commit":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"asset_id":"ast_e2e_1","status":"committed"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/media/videos/tasks":
			id := fmt.Sprintf("vwt_e2e_%d", taskCounter.Add(1))
			raw, _ := io.ReadAll(r.Body)
			var payload map[string]any
			_ = common.Unmarshal(raw, &payload)
			mu.Lock()
			submitPayloads[id] = payload
			submitAuths[id] = r.Header.Get("Authorization")
			submitIdemKeys[id] = r.Header.Get("Idempotency-Key")
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"task_id":"` + id + `","status":"queued"}`))
		case r.Method == http.MethodGet && bytes.HasSuffix([]byte(r.URL.Path), []byte("/content")):
			mu.Lock()
			contentAuthHeader = r.Header.Get("Authorization")
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(fakeMP4)
		case r.Method == http.MethodGet && bytes.HasPrefix([]byte(r.URL.Path), []byte("/api/v1/media/videos/tasks/")):
			id := r.URL.Path[len("/api/v1/media/videos/tasks/"):]
			mu.Lock()
			queue := pollResponses[id]
			var next struct {
				code int
				body string
			}
			if len(queue) > 0 {
				next = queue[0]
				pollResponses[id] = queue[1:]
			} else {
				next = struct {
					code int
					body string
				}{http.StatusOK, `{"task_id":"` + id + `","status":"succeeded","content":{}}`}
			}
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(next.code)
			_, _ = w.Write([]byte(next.body))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	// Configure OD Hub with multi-key pool and vip-only kling-4.5 alias + custom site rates.
	cfg, err := odhub.GetOrCreateConfig(db)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.BaseURL = upstream.URL
	cfg.APIKeys = "sk-amr-key-alpha\nsk-amr-key-beta"
	require.NoError(t, odhub.SaveConfig(db, cfg))

	m, err := odhub.GetModelByUpstream(db, odhub.Kling45ModelID)
	require.NoError(t, err)
	m.PublicModel = "kling-4.5"
	m.Enabled = true
	m.SetGroups([]string{"vip"})
	m.SetSitePricing(map[string]float64{"480p": 0.08, "1080p": 0.25})
	require.NoError(t, odhub.SaveModel(db, m))

	syncRes, err := odhub.SyncManagedResources(db)
	require.NoError(t, err)
	require.Greater(t, syncRes.ManagedChannelID, 0)

	// Create two users & tokens: one in "vip", one in "default".
	const initialQuota = 5_000_000
	vipUser := model.User{
		Username: "vip_user",
		Password: "hashedpassword",
		Role:     common.RoleCommonUser,
		Status:   common.UserStatusEnabled,
		Quota:    initialQuota,
		Group:    "vip",
		AffCode:  "VIP1",
	}
	require.NoError(t, db.Create(&vipUser).Error)
	vipToken := model.Token{
		UserId:         vipUser.Id,
		Key:            "viptokenkey1234567890abcdef",
		Status:         common.TokenStatusEnabled,
		Name:           "vip-tok",
		UnlimitedQuota: true,
		ExpiredTime:    -1,
		Group:          "vip",
	}
	require.NoError(t, db.Create(&vipToken).Error)

	defaultUser := model.User{
		Username: "default_user",
		Password: "hashedpassword",
		Role:     common.RoleCommonUser,
		Status:   common.UserStatusEnabled,
		Quota:    initialQuota,
		Group:    "default",
		AffCode:  "DEF1",
	}
	require.NoError(t, db.Create(&defaultUser).Error)
	defaultToken := model.Token{
		UserId:         defaultUser.Id,
		Key:            "defaulttokenkey1234567890abcdef",
		Status:         common.TokenStatusEnabled,
		Name:           "def-tok",
		UnlimitedQuota: true,
		ExpiredTime:    -1,
		Group:          "default",
	}
	require.NoError(t, db.Create(&defaultToken).Error)

	// Mount real video router!
	engine := gin.New()
	SetVideoRouter(engine)

	getUserQuota := func(userID int) int {
		var u model.User
		require.NoError(t, db.First(&u, userID).Error)
		return u.Quota
	}

	// -------------------------------------------------------------------------
	// 1. MemoryCacheEnabled=true cross-group isolation: default user rejected for vip-only alias.
	// -------------------------------------------------------------------------
	t.Run("default group cannot access vip-only OD model in MemoryCacheEnabled mode", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(`{"model":"kling-4.5","prompt":"blocked"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer sk-"+defaultToken.Key)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		assert.NotEqual(t, http.StatusOK, w.Code)
		assert.Equal(t, initialQuota, getUserQuota(defaultUser.Id))
	})

	// -------------------------------------------------------------------------
	// 2. Full /v1/videos JSON lifecycle: submit -> transient 503 poll -> success -> fetch -> proxy -> overview.
	// -------------------------------------------------------------------------
	t.Run("POST /v1/videos -> transient 503 poll -> success -> GET /v1/videos/:id -> /content proxy -> overview", func(t *testing.T) {
		quotaBefore := getUserQuota(vipUser.Id)

		req := httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(`{"model":"kling-4.5","prompt":"ocean sunset","seconds":"5","size":"848x480"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer sk-"+vipToken.Key)
		req.Header.Set("Idempotency-Key", "client-dup-idem-key")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var submitResp struct {
			ID      string `json:"id"`
			Status  string `json:"status"`
			Seconds string `json:"seconds"`
			Size    string `json:"size"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &submitResp))
		assert.True(t, bytes.HasPrefix([]byte(submitResp.ID), []byte("task_")), "must expose public task_ ID")
		assert.Equal(t, "5", submitResp.Seconds)
		assert.Equal(t, "480p", submitResp.Size)

		// Verify exact quota deducted: 480p ($0.08/s) * 5s * vip (0.8) * 500,000 = 160,000.
		expectedCharge := 160000
		assert.Equal(t, quotaBefore-expectedCharge, getUserQuota(vipUser.Id))

		var dbTask model.Task
		require.NoError(t, db.Where("task_id = ?", submitResp.ID).First(&dbTask).Error)
		upstreamID := dbTask.GetUpstreamTaskID()
		require.NotEmpty(t, upstreamID)
		assert.NotEmpty(t, dbTask.PrivateData.Key, "selected multi-key must be persisted on task")
		assert.Equal(t, "Bearer "+dbTask.PrivateData.Key, submitAuths[upstreamID])
		assert.Equal(t, submitResp.ID, submitIdemKeys[upstreamID], "upstream Idempotency-Key must use server-generated task ID, ignoring client header")
		assert.Equal(t, "480p", dbTask.PrivateData.BillingContext.BillingSpec)

		// Immediate GET /v1/videos/:id before first poll (DB status NOT_START) must map to "queued" and omit completed_at.
		prePollReq := httptest.NewRequest(http.MethodGet, "/v1/videos/"+submitResp.ID, nil)
		prePollReq.Header.Set("Authorization", "Bearer sk-"+vipToken.Key)
		ppw := httptest.NewRecorder()
		engine.ServeHTTP(ppw, prePollReq)
		require.Equal(t, http.StatusOK, ppw.Code, ppw.Body.String())
		var prePollResp map[string]any
		require.NoError(t, common.Unmarshal(ppw.Body.Bytes(), &prePollResp))
		assert.Equal(t, "queued", prePollResp["status"])
		_, hasPreCompletedAt := prePollResp["completed_at"]
		assert.False(t, hasPreCompletedAt, "non-terminal task must omit completed_at")

		// Queue a transient 503 followed by succeeded on poll.
		mu.Lock()
		pollResponses[upstreamID] = []struct {
			code int
			body string
		}{
			{http.StatusServiceUnavailable, `{"error":{"code":"overloaded","message":"temporary 503"}}`},
			{http.StatusOK, `{"task_id":"` + upstreamID + `","status":"succeeded","content":{}}`},
		}
		mu.Unlock()

		// Poll #1 hits 503: must NOT mark task failed or refund user!
		_ = service.UpdateVideoTasks(context.Background(), dbTask.Platform,
			map[int][]string{dbTask.ChannelId: {upstreamID}},
			map[string]*model.Task{upstreamID: &dbTask},
		)
		var after503 model.Task
		require.NoError(t, db.Where("task_id = ?", submitResp.ID).First(&after503).Error)
		assert.NotEqual(t, model.TaskStatus(model.TaskStatusFailure), after503.Status, "transient 503 must not fail running task")
		assert.Equal(t, quotaBefore-expectedCharge, getUserQuota(vipUser.Id), "transient 503 must not trigger refund")

		// Poll #2 hits succeeded: marks task SUCCESS and builds proxy ResultURL.
		require.NoError(t, service.UpdateVideoTasks(context.Background(), after503.Platform,
			map[int][]string{after503.ChannelId: {upstreamID}},
			map[string]*model.Task{upstreamID: &after503},
		))
		var afterSuccess model.Task
		require.NoError(t, db.Where("task_id = ?", submitResp.ID).First(&afterSuccess).Error)
		assert.Equal(t, model.TaskStatus(model.TaskStatusSuccess), afterSuccess.Status)
		assert.Contains(t, afterSuccess.GetResultURL(), "/v1/videos/"+submitResp.ID+"/content")

		// GET /v1/videos/:id returns completed OpenAI Video JSON with seconds & 480p.
		fetchReq := httptest.NewRequest(http.MethodGet, "/v1/videos/"+submitResp.ID, nil)
		fetchReq.Header.Set("Authorization", "Bearer sk-"+vipToken.Key)
		fw := httptest.NewRecorder()
		engine.ServeHTTP(fw, fetchReq)
		require.Equal(t, http.StatusOK, fw.Code, fw.Body.String())
		var fetchResp map[string]any
		require.NoError(t, common.Unmarshal(fw.Body.Bytes(), &fetchResp))
		assert.Equal(t, "completed", fetchResp["status"])
		assert.Equal(t, "5", fetchResp["seconds"])
		assert.Equal(t, "480p", fetchResp["size"])

		// GET /v1/videos/:id/content proxies MP4 using task.PrivateData.Key.
		proxyReq := httptest.NewRequest(http.MethodGet, "/v1/videos/"+submitResp.ID+"/content", nil)
		proxyReq.Header.Set("Authorization", "Bearer sk-"+vipToken.Key)
		pw := httptest.NewRecorder()
		engine.ServeHTTP(pw, proxyReq)
		require.Equal(t, http.StatusOK, pw.Code, pw.Body.String())
		assert.Equal(t, fakeMP4, pw.Body.Bytes())
		assert.Equal(t, "Bearer "+afterSuccess.PrivateData.Key, contentAuthHeader)

		// POST /v1/videos/:id/remix is unsupported on OpenDesign and must return HTTP 400 cleanly (never panic/500) without deducting quota.
		quotaBeforeRemix := getUserQuota(vipUser.Id)
		remixReq := httptest.NewRequest(http.MethodPost, "/v1/videos/"+submitResp.ID+"/remix", bytes.NewBufferString(`{"prompt":"remix attempt"}`))
		remixReq.Header.Set("Content-Type", "application/json")
		remixReq.Header.Set("Authorization", "Bearer sk-"+vipToken.Key)
		rmw := httptest.NewRecorder()
		engine.ServeHTTP(rmw, remixReq)
		assert.Equal(t, http.StatusBadRequest, rmw.Code, rmw.Body.String())
		assert.Contains(t, rmw.Body.String(), "unsupported_action")
		assert.Equal(t, quotaBeforeRemix, getUserQuota(vipUser.Id), "rejected remix must not deduct quota")
	})

	// -------------------------------------------------------------------------
	// 3. Failed task on /v1/video/generations auto-refunds exact pre-consumed quota.
	// -------------------------------------------------------------------------
	t.Run("failed upstream task auto-refunds exact quota", func(t *testing.T) {
		quotaBefore := getUserQuota(vipUser.Id)

		req := httptest.NewRequest(http.MethodPost, "/v1/video/generations", bytes.NewBufferString(`{"model":"kling-4.5","prompt":"will fail","duration":4,"resolution":"1080p"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer sk-"+vipToken.Key)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var submitResp struct {
			ID string `json:"id"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &submitResp))

		// 1080p ($0.25/s) * 4s * vip (0.8) * 500,000 = 400,000 quota pre-consumed.
		assert.Equal(t, quotaBefore-400000, getUserQuota(vipUser.Id))

		var dbTask model.Task
		require.NoError(t, db.Where("task_id = ?", submitResp.ID).First(&dbTask).Error)
		upstreamID := dbTask.GetUpstreamTaskID()

		mu.Lock()
		pollResponses[upstreamID] = []struct {
			code int
			body string
		}{
			{http.StatusOK, `{"task_id":"` + upstreamID + `","status":"failed","error":{"code":"safety","message":"blocked by moderation"}}`},
		}
		mu.Unlock()

		require.NoError(t, service.UpdateVideoTasks(context.Background(), dbTask.Platform,
			map[int][]string{dbTask.ChannelId: {upstreamID}},
			map[string]*model.Task{upstreamID: &dbTask},
		))

		var afterFail model.Task
		require.NoError(t, db.Where("task_id = ?", submitResp.ID).First(&afterFail).Error)
		assert.Equal(t, model.TaskStatus(model.TaskStatusFailure), afterFail.Status)
		assert.Equal(t, quotaBefore, getUserQuota(vipUser.Id), "failed task must refund exact pre-consumed quota")
	})

	// -------------------------------------------------------------------------
	// 4. Real /kling/v1/videos/text2video & GET /kling/v1/videos/text2video/:task_id through KlingRequestConvert!
	// -------------------------------------------------------------------------
	t.Run("POST and GET /kling/v1/videos/text2video work end-to-end with model_name", func(t *testing.T) {
		klingBody := `{"model_name":"kling-4.5","prompt":"mountain sunrise","mode":"std","duration":"6","aspect_ratio":"9:16"}`
		req := httptest.NewRequest(http.MethodPost, "/kling/v1/videos/text2video", bytes.NewBufferString(klingBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer sk-"+vipToken.Key)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var submitResp struct {
			ID      string `json:"id"`
			Seconds string `json:"seconds"`
			Size    string `json:"size"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &submitResp))
		assert.Equal(t, "6", submitResp.Seconds)
		assert.Equal(t, "480p", submitResp.Size)

		var dbTask model.Task
		require.NoError(t, db.Where("task_id = ?", submitResp.ID).First(&dbTask).Error)
		payload := submitPayloads[dbTask.GetUpstreamTaskID()]
		assert.Equal(t, "kling-4.5-preview", payload["model"])
		assert.Equal(t, "480p", payload["resolution"])
		assert.Equal(t, float64(6), payload["duration"])
		assert.Equal(t, "9:16", payload["ratio"])

		// GET /kling/v1/videos/text2video/:task_id must succeed without failing JSON parsing.
		getReq := httptest.NewRequest(http.MethodGet, "/kling/v1/videos/text2video/"+submitResp.ID, nil)
		getReq.Header.Set("Authorization", "Bearer sk-"+vipToken.Key)
		gw := httptest.NewRecorder()
		engine.ServeHTTP(gw, getReq)
		require.Equal(t, http.StatusOK, gw.Code, gw.Body.String())
		assert.Contains(t, gw.Body.String(), submitResp.ID)
	})

	// -------------------------------------------------------------------------
	// 5. Multipart I2V: valid PNG runs 3-step upload (no Auth on S3 PUT), fake .jpg returns 400 before pre-consume!
	// -------------------------------------------------------------------------
	t.Run("multipart I2V uploads PNG with no Auth on PUT, and fake .jpg returns HTTP 400 with zero quota charge", func(t *testing.T) {
		// 5a: Bad disguised .jpg returns 400 BEFORE quota deduction.
		quotaBeforeBad := getUserQuota(vipUser.Id)
		var badBuf bytes.Buffer
		badWriter := multipart.NewWriter(&badBuf)
		require.NoError(t, badWriter.WriteField("model", "kling-4.5"))
		require.NoError(t, badWriter.WriteField("prompt", "bad image"))
		require.NoError(t, badWriter.WriteField("seconds", "4"))
		badPart, err := badWriter.CreateFormFile("input_reference", "fake.jpg")
		require.NoError(t, err)
		_, err = badPart.Write([]byte("not-a-real-jpeg-file"))
		require.NoError(t, err)
		require.NoError(t, badWriter.Close())

		badReq := httptest.NewRequest(http.MethodPost, "/v1/videos", &badBuf)
		badReq.Header.Set("Content-Type", badWriter.FormDataContentType())
		badReq.Header.Set("Authorization", "Bearer sk-"+vipToken.Key)
		bw := httptest.NewRecorder()
		engine.ServeHTTP(bw, badReq)
		assert.Equal(t, http.StatusBadRequest, bw.Code, bw.Body.String())
		assert.Contains(t, bw.Body.String(), "unsupported_image_mime")
		assert.Equal(t, quotaBeforeBad, getUserQuota(vipUser.Id), "invalid image must fail before charging quota")

		// 5b: Valid PNG multipart upload succeeds end-to-end.
		// Arm the reminder latch beforehand so we can deterministically observe
		// SettleBilling's background walletQuotaReminderDue clearing it before test teardown.
		_, _ = model.ClaimWalletQuotaReminder(vipUser.Id, true)
		var okBuf bytes.Buffer
		okWriter := multipart.NewWriter(&okBuf)
		require.NoError(t, okWriter.WriteField("model", "kling-4.5"))
		require.NoError(t, okWriter.WriteField("prompt", "animate portrait"))
		require.NoError(t, okWriter.WriteField("seconds", "3"))
		okPart, err := okWriter.CreateFormFile("input_reference", "first.png")
		require.NoError(t, err)
		_, err = okPart.Write(tinyPNGBytes())
		require.NoError(t, err)
		require.NoError(t, okWriter.Close())

		okReq := httptest.NewRequest(http.MethodPost, "/v1/videos", &okBuf)
		okReq.Header.Set("Content-Type", okWriter.FormDataContentType())
		okReq.Header.Set("Authorization", "Bearer sk-"+vipToken.Key)
		ow := httptest.NewRecorder()
		engine.ServeHTTP(ow, okReq)
		require.Equal(t, http.StatusOK, ow.Code, ow.Body.String())

		// Wait deterministically for async quota-reminder goroutine to complete
		// before t.Cleanup restores global flags (prevents -race flake).
		require.Eventually(t, func() bool {
			rearmed, _ := model.ClaimWalletQuotaReminder(vipUser.Id, true)
			if rearmed {
				_ = model.ClearWalletQuotaReminder(vipUser.Id)
				return true
			}
			return false
		}, time.Second, time.Millisecond)

		mu.Lock()
		require.NotEmpty(t, s3PutAuthHeaders)
		assert.Empty(t, s3PutAuthHeaders[0], "presigned S3 PUT must omit Authorization header")
		mu.Unlock()

		// 5c: SSRF-blocked private URL returns HTTP 400 before pre-consume when SSRF protection is enabled.
		prevSSRF := fetchSetting.EnableSSRFProtection
		prevAllowPriv := fetchSetting.AllowPrivateIp
		fetchSetting.EnableSSRFProtection = true
		fetchSetting.AllowPrivateIp = false
		service.InitHttpClient()
		t.Cleanup(func() {
			fetchSetting.EnableSSRFProtection = prevSSRF
			fetchSetting.AllowPrivateIp = prevAllowPriv
			service.InitHttpClient()
		})

		quotaBeforeSSRF := getUserQuota(vipUser.Id)
		ssrfReq := httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(`{"model":"kling-4.5","prompt":"ssrf","images":["http://127.0.0.1/internal.png"]}`))
		ssrfReq.Header.Set("Content-Type", "application/json")
		ssrfReq.Header.Set("Authorization", "Bearer sk-"+vipToken.Key)
		sw := httptest.NewRecorder()
		engine.ServeHTTP(sw, ssrfReq)
		assert.Equal(t, http.StatusBadRequest, sw.Code, sw.Body.String())
		assert.Equal(t, quotaBeforeSSRF, getUserQuota(vipUser.Id), "SSRF-blocked image URL must fail before charging quota")

		fetchSetting.EnableSSRFProtection = prevSSRF
		fetchSetting.AllowPrivateIp = prevAllowPriv
		service.InitHttpClient()
	})

	// -------------------------------------------------------------------------
	// 6. Overview stats reflect real completed & failed tasks with exact spec breakdown.
	// -------------------------------------------------------------------------
	t.Run("BuildOverviewStats aggregates real E2E tasks accurately", func(t *testing.T) {
		now := common.GetTimestamp()
		stats, err := odhub.BuildOverviewStats(db, now-3600, now+60)
		require.NoError(t, err)
		assert.Equal(t, syncRes.ManagedChannelID, stats.ManagedChannelID)
		assert.GreaterOrEqual(t, stats.TotalTasks, 4)
		assert.Equal(t, 1, stats.SucceededTasks)
		assert.Equal(t, 1, stats.FailedTasks)
		assert.InDelta(t, 0.32, stats.TotalRevenueUSD, 1e-6)           // 160,000 / 500,000
		assert.InDelta(t, 0.0588*5, stats.EstimatedUpstreamCost, 1e-6) // 480p * 5s
		require.NotEmpty(t, stats.Breakdown)
	})

	// -------------------------------------------------------------------------
	// 7. Multi-key upload rotation: key returning 401 on Step 1 InitUpload rotates
	//    to the healthy key; upstream 400 fails immediately without retrying and refunds quota.
	// -------------------------------------------------------------------------
	t.Run("Step 1 InitUpload 401 rotates to healthy key in multi-key pool and 400 stops without retry", func(t *testing.T) {
		prevRetry := common.RetryTimes
		common.RetryTimes = 2
		t.Cleanup(func() {
			common.RetryTimes = prevRetry
			mu.Lock()
			uploadInitHook = nil
			mu.Unlock()
		})

		var triedAuths []string
		mu.Lock()
		uploadInitHook = func(authHeader string) (int, string) {
			triedAuths = append(triedAuths, authHeader)
			if len(triedAuths) == 1 {
				return http.StatusUnauthorized, `{"error":"invalid api key"}`
			}
			return 0, ""
		}
		mu.Unlock()

		// Arm wallet reminder latch before submit so background goroutine settles cleanly.
		_, _ = model.ClaimWalletQuotaReminder(vipUser.Id, true)
		pngDataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(tinyPNGBytes())
		rotReq := httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(`{"model":"kling-4.5","prompt":"rotate on upload 401","seconds":"3","images":["`+pngDataURI+`"]}`))
		rotReq.Header.Set("Content-Type", "application/json")
		rotReq.Header.Set("Authorization", "Bearer sk-"+vipToken.Key)
		rw := httptest.NewRecorder()
		engine.ServeHTTP(rw, rotReq)
		require.Equal(t, http.StatusOK, rw.Code, rw.Body.String())

		require.Eventually(t, func() bool {
			rearmed, _ := model.ClaimWalletQuotaReminder(vipUser.Id, true)
			if rearmed {
				_ = model.ClearWalletQuotaReminder(vipUser.Id)
				return true
			}
			return false
		}, time.Second, time.Millisecond)

		mu.Lock()
		require.Len(t, triedAuths, 2, "must fail first key with 401 and rotate to second key")
		assert.NotEqual(t, triedAuths[0], triedAuths[1], "retry must pick a different key from the multi-key pool")
		expectedGoodKey := strings.TrimPrefix(triedAuths[1], "Bearer ")
		mu.Unlock()

		var rotResp struct {
			ID string `json:"id"`
		}
		require.NoError(t, common.Unmarshal(rw.Body.Bytes(), &rotResp))
		var rotTask model.Task
		require.NoError(t, db.Where("task_id = ?", rotResp.ID).First(&rotTask).Error)
		assert.Equal(t, expectedGoodKey, rotTask.PrivateData.Key, "healthy rotated key must be persisted on task")

		// Upstream 400 on InitUpload must fail fast without retrying across keys and refund quota.
		var bad400Attempts atomic.Int32
		mu.Lock()
		uploadInitHook = func(string) (int, string) {
			bad400Attempts.Add(1)
			return http.StatusBadRequest, `{"error":"unsupported image aspect ratio"}`
		}
		mu.Unlock()

		quotaBefore400 := getUserQuota(vipUser.Id)
		badReq := httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(`{"model":"kling-4.5","prompt":"bad aspect","seconds":"3","images":["`+pngDataURI+`"]}`))
		badReq.Header.Set("Content-Type", "application/json")
		badReq.Header.Set("Authorization", "Bearer sk-"+vipToken.Key)
		bw := httptest.NewRecorder()
		engine.ServeHTTP(bw, badReq)
		assert.Equal(t, http.StatusBadRequest, bw.Code, bw.Body.String())
		assert.Equal(t, int32(1), bad400Attempts.Load(), "upstream 400 on InitUpload must not retry across keys")
		require.Eventually(t, func() bool {
			return getUserQuota(vipUser.Id) == quotaBefore400
		}, time.Second, time.Millisecond, "failed upload must refund pre-consumed quota")
	})
}
