package controller

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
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

func setupActivityControllerTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	prevDB, prevLogDB := model.DB, model.LOG_DB
	prevRedis := common.RedisEnabled
	prevMain, prevLog := common.MainDatabaseType(), common.LogDatabaseType()
	common.RedisEnabled = false
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	model.InvalidateActivityCaches()

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	model.DB, model.LOG_DB = db, db
	require.NoError(t, db.AutoMigrate(
		&model.User{},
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
		model.SetActivityNowFuncForTest(nil)
		model.InvalidateActivityCaches()
		model.DB, model.LOG_DB = prevDB, prevLogDB
		common.RedisEnabled = prevRedis
		common.SetDatabaseTypes(prevMain, prevLog)
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func makeActivityPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 245, G: 158, B: 11, A: 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func serveActivitySessionRequest(t *testing.T, handler gin.HandlerFunc, actor *model.User, request ticketTestRequest, headers map[string]string, withSession bool) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(request.method, request.target, request.body)
	if request.contentType != "" {
		c.Request.Header.Set("Content-Type", request.contentType)
	}
	for k, v := range headers {
		c.Request.Header.Set(k, v)
	}
	c.Params = request.params
	c.Set("id", actor.Id)
	c.Set("role", actor.Role)
	c.Set("username", actor.Username)
	if withSession {
		c.Set("session_id", "sess-test-1")
		c.Set("auth_version", int64(1))
		c.Set("session_version", int64(1))
	}
	handler(c)
	return recorder
}

func TestActivityControllerFullFlowAndSecurityGuards(t *testing.T) {
	db := setupActivityControllerTestDB(t)
	rootUser := createTicketControllerUser(t, db, "rootadmin", common.RoleRootUser)
	adminUser := createTicketControllerUser(t, db, "normaladmin", common.RoleAdminUser)
	normalUser := createTicketControllerUser(t, db, "guest1", common.RoleCommonUser)

	// 1. Disabled activity rejects overview.
	rec := serveTicketRequest(t, GetActivityOverview, normalUser, ticketTestRequest{
		method: http.MethodGet,
		target: "/api/activity/overview",
	})
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// 2. Root uploads a valid PNG prize image.
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "gift.png")
	require.NoError(t, err)
	_, err = part.Write(makeActivityPNG(t))
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	rec = serveTicketRequest(t, RootUploadActivityPrizeImage, rootUser, ticketTestRequest{
		method:      http.MethodPost,
		target:      "/api/activity/admin/images",
		body:        &body,
		contentType: writer.FormDataContentType(),
	})
	uploadResp := decodeTicketResponse(t, rec)
	require.True(t, uploadResp.Success, uploadResp.Message)
	var uploadedImg model.ActivityPrizeImage
	require.NoError(t, common.Unmarshal(uploadResp.Data, &uploadedImg))
	require.Greater(t, uploadedImg.Id, 0)

	// 2b. Unreferenced image is hidden (404) from regular users, visible to admins.
	rec = serveTicketRequest(t, GetActivityPrizeImage, normalUser, ticketTestRequest{
		method: http.MethodGet,
		target: fmt.Sprintf("/api/activity/images/%d", uploadedImg.Id),
		params: gin.Params{{Key: "id", Value: fmt.Sprintf("%d", uploadedImg.Id)}},
	})
	assert.Equal(t, http.StatusNotFound, rec.Code)

	rec = serveTicketRequest(t, GetActivityPrizeImage, adminUser, ticketTestRequest{
		method: http.MethodGet,
		target: fmt.Sprintf("/api/activity/images/%d", uploadedImg.Id),
		params: gin.Params{{Key: "id", Value: fmt.Sprintf("%d", uploadedImg.Id)}},
	})
	assert.Equal(t, http.StatusOK, rec.Code)

	// 3. Root rejects SVG upload.
	var svgBody bytes.Buffer
	svgWriter := multipart.NewWriter(&svgBody)
	svgPart, err := svgWriter.CreateFormFile("file", "evil.svg")
	require.NoError(t, err)
	_, err = svgPart.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`))
	require.NoError(t, err)
	require.NoError(t, svgWriter.Close())
	rec = serveTicketRequest(t, RootUploadActivityPrizeImage, rootUser, ticketTestRequest{
		method:      http.MethodPost,
		target:      "/api/activity/admin/images",
		body:        &svgBody,
		contentType: svgWriter.FormDataContentType(),
	})
	svgResp := decodeTicketResponse(t, rec)
	assert.False(t, svgResp.Success)

	// 4. Root saves prizes (100% total) and enables activity.
	prizesPayload, err := common.Marshal(map[string]any{
		"prizes": []map[string]any{
			{
				"name":            "VIP Gift",
				"type":            model.ActivityPrizeTypeManual,
				"probability":     100,
				"unlimited_stock": true,
				"image_id":        uploadedImg.Id,
			},
		},
	})
	require.NoError(t, err)
	rec = serveTicketRequest(t, RootUpdateActivityPrizes, rootUser, ticketTestRequest{
		method:      http.MethodPut,
		target:      "/api/activity/admin/prizes",
		body:        bytes.NewReader(prizesPayload),
		contentType: "application/json",
	})
	require.True(t, decodeTicketResponse(t, rec).Success)

	now := time.Now().Unix()
	cfgPayload, err := common.Marshal(map[string]any{
		"visible":          true,
		"menu_title":       "Lucky Wheel",
		"title":            "Spring Festival",
		"rules_markdown":   "**Rule 1**",
		"start_time":       now - 60,
		"end_time":         now + 3600,
		"daily_free_draws": 1,
	})
	require.NoError(t, err)
	rec = serveTicketRequest(t, RootUpdateActivityConfig, rootUser, ticketTestRequest{
		method:      http.MethodPut,
		target:      "/api/activity/admin/config",
		body:        bytes.NewReader(cfgPayload),
		contentType: "application/json",
	})
	require.True(t, decodeTicketResponse(t, rec).Success)

	// 5. User fetches referenced image with nosniff + sandbox CSP + ETag headers, and If-None-Match returns 304.
	rec = serveTicketRequest(t, GetActivityPrizeImage, normalUser, ticketTestRequest{
		method: http.MethodGet,
		target: fmt.Sprintf("/api/activity/images/%d", uploadedImg.Id),
		params: gin.Params{{Key: "id", Value: fmt.Sprintf("%d", uploadedImg.Id)}},
	})
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Contains(t, rec.Header().Get("Content-Security-Policy"), "sandbox")
	assert.Equal(t, "image/png", rec.Header().Get("Content-Type"))
	etag := rec.Header().Get("ETag")
	require.NotEmpty(t, etag)

	rec = serveActivitySessionRequest(t, GetActivityPrizeImage, normalUser, ticketTestRequest{
		method: http.MethodGet,
		target: fmt.Sprintf("/api/activity/images/%d", uploadedImg.Id),
		params: gin.Params{{Key: "id", Value: fmt.Sprintf("%d", uploadedImg.Id)}},
	}, map[string]string{"If-None-Match": etag}, true)
	assert.Equal(t, http.StatusNotModified, rec.Code)

	// 6a. PAT / non-session call to DrawActivityWheel must be rejected with 403.
	rec = serveActivitySessionRequest(t, DrawActivityWheel, normalUser, ticketTestRequest{
		method: http.MethodPost,
		target: "/api/activity/draw",
	}, nil, false)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// 6b. Real browser session draws and wins manual prize with redeem code.
	rec = serveActivitySessionRequest(t, DrawActivityWheel, normalUser, ticketTestRequest{
		method: http.MethodPost,
		target: "/api/activity/draw",
	}, nil, true)
	drawResp := decodeTicketResponse(t, rec)
	require.True(t, drawResp.Success, drawResp.Message)
	var drawResult model.ActivityDrawResult
	require.NoError(t, common.Unmarshal(drawResp.Data, &drawResult))
	require.NotNil(t, drawResult.Record.RedeemCode)

	// 7. Normal admin verifies, claims, and revokes (revoke requires remark).
	rec = serveTicketRequest(t, AdminVerifyActivityRedeemCode, adminUser, ticketTestRequest{
		method: http.MethodGet,
		target: "/api/activity/admin/records/verify?code=" + *drawResult.Record.RedeemCode,
	})
	verifyResp := decodeTicketResponse(t, rec)
	require.True(t, verifyResp.Success)

	claimBody, _ := common.Marshal(map[string]string{"remark": "Delivered via WeChat"})
	rec = serveTicketRequest(t, AdminClaimActivityRecord, adminUser, ticketTestRequest{
		method:      http.MethodPost,
		target:      fmt.Sprintf("/api/activity/admin/records/%d/claim", drawResult.Record.Id),
		body:        bytes.NewReader(claimBody),
		contentType: "application/json",
		params:      gin.Params{{Key: "id", Value: fmt.Sprintf("%d", drawResult.Record.Id)}},
	})
	claimResp := decodeTicketResponse(t, rec)
	require.True(t, claimResp.Success)

	// Revoke without remark must fail.
	emptyRevoke, _ := common.Marshal(map[string]string{"remark": "   "})
	rec = serveTicketRequest(t, AdminRevokeActivityRecordClaim, adminUser, ticketTestRequest{
		method:      http.MethodPost,
		target:      fmt.Sprintf("/api/activity/admin/records/%d/revoke", drawResult.Record.Id),
		body:        bytes.NewReader(emptyRevoke),
		contentType: "application/json",
		params:      gin.Params{{Key: "id", Value: fmt.Sprintf("%d", drawResult.Record.Id)}},
	})
	assert.False(t, decodeTicketResponse(t, rec).Success)

	// Revoke with remark succeeds.
	validRevoke, _ := common.Marshal(map[string]string{"remark": "Mistakenly marked"})
	rec = serveTicketRequest(t, AdminRevokeActivityRecordClaim, adminUser, ticketTestRequest{
		method:      http.MethodPost,
		target:      fmt.Sprintf("/api/activity/admin/records/%d/revoke", drawResult.Record.Id),
		body:        bytes.NewReader(validRevoke),
		contentType: "application/json",
		params:      gin.Params{{Key: "id", Value: fmt.Sprintf("%d", drawResult.Record.Id)}},
	})
	revokeResp := decodeTicketResponse(t, rec)
	require.True(t, revokeResp.Success)

	var revokedRecord model.ActivityDrawRecord
	require.NoError(t, common.Unmarshal(revokeResp.Data, &revokedRecord))
	assert.Equal(t, model.ActivityClaimStatusPending, revokedRecord.ClaimStatus)
}

func TestActivityControllerFallbackPrizeFlow(t *testing.T) {
	db := setupActivityControllerTestDB(t)
	rootUser := createTicketControllerUser(t, db, "rootfallback", common.RoleRootUser)
	normalUser := createTicketControllerUser(t, db, "playerfallback", common.RoleCommonUser)

	// 1. Enabling fallback without a thanks sector must fail.
	badPayload, err := common.Marshal(map[string]any{
		"prizes": []map[string]any{
			{
				"name":            "VIP Gift",
				"type":            model.ActivityPrizeTypeManual,
				"probability":     100,
				"unlimited_stock": true,
			},
		},
		"fallback_prize": map[string]any{
			"enabled":   true,
			"name":      "Consolation",
			"min_quota": 5000,
			"max_quota": 5000,
		},
	})
	require.NoError(t, err)
	rec := serveTicketRequest(t, RootUpdateActivityPrizes, rootUser, ticketTestRequest{
		method:      http.MethodPut,
		target:      "/api/activity/admin/prizes",
		body:        bytes.NewReader(badPayload),
		contentType: "application/json",
	})
	assert.False(t, decodeTicketResponse(t, rec).Success)

	// 2. Save 100% thanks pool with fallback prize enabled.
	goodPayload, err := common.Marshal(map[string]any{
		"prizes": []map[string]any{
			{
				"name":            "Thanks",
				"type":            model.ActivityPrizeTypeThanks,
				"probability":     100,
				"unlimited_stock": true,
			},
		},
		"fallback_prize": map[string]any{
			"enabled":     true,
			"name":        "Participation Bonus",
			"description": "Every spin wins quota",
			"min_quota":   2500,
			"max_quota":   2500,
		},
	})
	require.NoError(t, err)
	rec = serveTicketRequest(t, RootUpdateActivityPrizes, rootUser, ticketTestRequest{
		method:      http.MethodPut,
		target:      "/api/activity/admin/prizes",
		body:        bytes.NewReader(goodPayload),
		contentType: "application/json",
	})
	require.True(t, decodeTicketResponse(t, rec).Success)

	// 3. Enable activity via RootUpdateActivityConfig and confirm fallback settings survive.
	now := time.Now().Unix()
	cfgPayload, err := common.Marshal(map[string]any{
		"visible":          true,
		"title":            "Fallback Festival",
		"start_time":       now - 60,
		"end_time":         now + 3600,
		"daily_free_draws": 1,
	})
	require.NoError(t, err)
	rec = serveTicketRequest(t, RootUpdateActivityConfig, rootUser, ticketTestRequest{
		method:      http.MethodPut,
		target:      "/api/activity/admin/config",
		body:        bytes.NewReader(cfgPayload),
		contentType: "application/json",
	})
	require.True(t, decodeTicketResponse(t, rec).Success)

	// 4. Overview exposes fallback configuration to frontend.
	rec = serveTicketRequest(t, GetActivityOverview, normalUser, ticketTestRequest{
		method: http.MethodGet,
		target: "/api/activity/overview",
	})
	overviewResp := decodeTicketResponse(t, rec)
	require.True(t, overviewResp.Success)
	var overviewData struct {
		Config struct {
			FallbackPrizeEnabled     bool   `json:"fallback_prize_enabled"`
			FallbackPrizeName        string `json:"fallback_prize_name"`
			FallbackPrizeDescription string `json:"fallback_prize_description"`
			FallbackPrizeMinQuota    int    `json:"fallback_prize_min_quota"`
			FallbackPrizeMaxQuota    int    `json:"fallback_prize_max_quota"`
		} `json:"config"`
	}
	require.NoError(t, common.Unmarshal(overviewResp.Data, &overviewData))
	assert.True(t, overviewData.Config.FallbackPrizeEnabled)
	assert.Equal(t, "Participation Bonus", overviewData.Config.FallbackPrizeName)
	assert.Equal(t, "Every spin wins quota", overviewData.Config.FallbackPrizeDescription)
	assert.Equal(t, 2500, overviewData.Config.FallbackPrizeMinQuota)
	assert.Equal(t, 2500, overviewData.Config.FallbackPrizeMaxQuota)

	// 5. User draws and directly receives fallback quota.
	rec = serveActivitySessionRequest(t, DrawActivityWheel, normalUser, ticketTestRequest{
		method: http.MethodPost,
		target: "/api/activity/draw",
	}, nil, true)
	drawResp := decodeTicketResponse(t, rec)
	require.True(t, drawResp.Success, drawResp.Message)
	var drawResult model.ActivityDrawResult
	require.NoError(t, common.Unmarshal(drawResp.Data, &drawResult))
	assert.True(t, drawResult.Record.IsFallback)
	assert.Equal(t, "Participation Bonus", drawResult.Record.PrizeName)
	assert.Equal(t, 2500, drawResult.Record.PrizeQuota)
	assert.Equal(t, model.ActivityClaimStatusAutoIssued, drawResult.Record.ClaimStatus)

	// 6. Self records with only_winners=true includes fallback record.
	rec = serveTicketRequest(t, GetSelfActivityRecords, normalUser, ticketTestRequest{
		method: http.MethodGet,
		target: "/api/activity/records/self?only_winners=true",
	})
	selfResp := decodeTicketResponse(t, rec)
	require.True(t, selfResp.Success)
	var selfPage struct {
		Total int                        `json:"total"`
		Items []model.ActivityDrawRecord `json:"items"`
	}
	require.NoError(t, common.Unmarshal(selfResp.Data, &selfPage))
	assert.Equal(t, 1, selfPage.Total)
	require.Len(t, selfPage.Items, 1)
	assert.True(t, selfPage.Items[0].IsFallback)
}
