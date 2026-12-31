package controller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

const (
	activityImageMaxRequestBytes = service.TicketImageMaxUploadBytes + 1<<20
	activityImageMultipartMemory = 4 << 20
	activityJSONMaxBytes         = 1 << 20
)

var activityImageExtensions = map[string]string{
	"image/png":  "png",
	"image/jpeg": "jpg",
}

func respondActivityError(c *gin.Context, err error) {
	var i18nErr *model.ActivityI18nError
	if errors.As(err, &i18nErr) && i18nErr.Key != "" {
		common.ApiErrorI18n(c, i18nErr.Key, i18nErr.Data)
		return
	}
	switch {
	case errors.Is(err, model.ErrActivityDisabled):
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": common.TranslateMessage(c, i18n.MsgActivityDisabled)})
	case errors.Is(err, model.ErrActivityUserDisabled):
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": common.TranslateMessage(c, i18n.MsgActivityUserDisabled)})
	case errors.Is(err, model.ErrActivityNotStarted):
		common.ApiErrorI18n(c, i18n.MsgActivityNotStarted)
	case errors.Is(err, model.ErrActivityEnded):
		common.ApiErrorI18n(c, i18n.MsgActivityEnded)
	case errors.Is(err, model.ErrActivityNoDrawChances):
		common.ApiErrorI18n(c, i18n.MsgActivityNoDrawChances)
	case errors.Is(err, model.ErrActivityInvalidPrizePool):
		common.ApiErrorI18n(c, i18n.MsgActivityInvalidPrizePool)
	case errors.Is(err, model.ErrActivityPrizeConflict):
		c.JSON(http.StatusConflict, gin.H{"success": false, "message": common.TranslateMessage(c, i18n.MsgActivityPrizeConflict)})
	case errors.Is(err, service.ErrActivityInvalidConfig):
		common.ApiErrorI18n(c, i18n.MsgActivityInvalidConfig)
	case errors.Is(err, model.ErrActivityRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": common.TranslateMessage(c, i18n.MsgActivityRecordNotFound)})
	case errors.Is(err, model.ErrActivityInvalidClaimOp):
		common.ApiErrorI18n(c, i18n.MsgActivityInvalidClaimOp)
	case errors.Is(err, model.ErrActivityImageNotFound):
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": common.TranslateMessage(c, i18n.MsgActivityImageNotFound)})
	case errors.Is(err, model.ErrActivityUserNotFound):
		common.ApiErrorI18n(c, i18n.MsgActivityUserNotFound)
	case errors.Is(err, model.ErrActivityInsufficientDraw):
		common.ApiErrorI18n(c, i18n.MsgActivityInsufficientDraw)
	case errors.Is(err, model.ErrActivityInvalidDelta):
		common.ApiErrorI18n(c, i18n.MsgActivityInvalidDelta)
	case errors.Is(err, model.ErrTopUpQuotaLimitExceeded):
		common.ApiErrorMsg(c, model.ErrTopUpQuotaLimitExceeded.Error())
	case errors.Is(err, service.ErrActivityDrawInProgress):
		common.ApiErrorI18n(c, i18n.MsgActivityDrawInProgress)
	case errors.Is(err, service.ErrTicketImageTooLarge):
		common.ApiErrorI18n(c, i18n.MsgTicketImageTooLarge, map[string]any{"MaxMB": service.TicketImageMaxUploadBytes >> 20})
	case errors.Is(err, service.ErrTicketImageType):
		common.ApiErrorI18n(c, i18n.MsgTicketImageInvalidType)
	case errors.Is(err, service.ErrTicketImageDimensions):
		common.ApiErrorI18n(c, i18n.MsgTicketImageDimensionsTooLarge, map[string]any{
			"MaxSide":       service.TicketImageMaxSide,
			"MaxMegapixels": service.TicketImageMaxPixels / 1_000_000,
			"MaxPixelsWan":  service.TicketImageMaxPixels / 10_000,
		})
	case errors.Is(err, service.ErrTicketImageInvalid):
		common.ApiErrorI18n(c, i18n.MsgTicketImageInvalid)
	case errors.Is(err, service.ErrTicketImageTooComplex):
		common.ApiErrorI18n(c, i18n.MsgTicketImageTooComplex)
	case errors.Is(err, service.ErrTicketImageBusy):
		common.ApiErrorI18n(c, i18n.MsgTicketImageBusy)
	case errors.Is(err, context.Canceled):
		c.Abort()
	default:
		logger.LogError(c, fmt.Sprintf("activity request failed: %v", err))
		common.ApiErrorI18n(c, i18n.MsgDatabaseError)
	}
}

func requireActivitySession(c *gin.Context, msgKey string) bool {
	if _, ok := middleware.GetSessionAuthIdentity(c); !ok {
		c.JSON(http.StatusForbidden, gin.H{
			"success": false,
			"message": common.TranslateMessage(c, msgKey),
		})
		return false
	}
	return true
}

func parsePositiveInt(raw string) int {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

func parseBoolQuery(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

// GetActivityOverview GET /api/activity/overview
func GetActivityOverview(c *gin.Context) {
	cfg, err := model.GetActivityConfig()
	if err != nil {
		respondActivityError(c, err)
		return
	}
	if !cfg.Visible {
		respondActivityError(c, model.ErrActivityDisabled)
		return
	}

	prizes, err := model.GetActivityPrizes()
	if err != nil {
		respondActivityError(c, err)
		return
	}

	userId := c.GetInt("id")
	drawSummary, err := model.GetActivityUserDrawSummary(userId, cfg)
	if err != nil {
		respondActivityError(c, err)
		return
	}

	now := model.ActivityNowUnix()
	common.ApiSuccess(c, gin.H{
		"config": gin.H{
			"round_id":                   cfg.RoundId,
			"visible":                    cfg.Visible,
			"phase":                      cfg.PhaseAt(now),
			"menu_title":                 cfg.MenuTitle,
			"title":                      cfg.Title,
			"rules_markdown":             cfg.RulesMarkdown,
			"start_time":                 cfg.StartTime,
			"end_time":                   cfg.EndTime,
			"server_time":                now,
			"daily_free_draws":           cfg.DailyFreeDraws,
			"free_draw_require_email":    cfg.FreeDrawRequireEmail,
			"free_draw_min_account_days": cfg.FreeDrawMinAccountDays,
			"free_draw_min_topup_quota":  cfg.FreeDrawMinTopupQuota,
			"invite_reward_draws":        cfg.InviteRewardDraws,
			"invite_require_topup":       cfg.InviteRequireTopup,
			"invite_topup_min_quota":     cfg.InviteTopupMinQuota,
			"invite_max_draws":           cfg.InviteMaxDraws,
			"topup_threshold_quota":      cfg.TopupThresholdQuota,
			"topup_reward_draws":         cfg.TopupRewardDraws,
			"topup_max_draws":            cfg.TopupMaxDraws,
			"count_redemption_as_topup":  cfg.CountRedemptionAsTopup,
			"fallback_prize_enabled":     cfg.FallbackPrizeEnabled,
			"fallback_prize_name":        cfg.FallbackPrizeName,
			"fallback_prize_description": cfg.FallbackPrizeDescription,
			"fallback_prize_min_quota":   cfg.FallbackPrizeMinQuota,
			"fallback_prize_max_quota":   cfg.FallbackPrizeMaxQuota,
		},
		"prizes":       prizes,
		"draw_summary": drawSummary,
	})
}

// GetSelfActivityRecords GET /api/activity/records/self
func GetSelfActivityRecords(c *gin.Context) {
	cfg, err := model.GetActivityConfig()
	if err != nil {
		respondActivityError(c, err)
		return
	}
	if !cfg.Visible {
		respondActivityError(c, model.ErrActivityDisabled)
		return
	}

	pageInfo := common.GetPageQuery(c)
	onlyWinners := parseBoolQuery(c.Query("only_winners"))
	records, total, err := model.GetUserActivityRecords(c.GetInt("id"), onlyWinners, pageInfo)
	if err != nil {
		respondActivityError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(records)
	common.ApiSuccess(c, pageInfo)
}

// DrawActivityWheel POST /api/activity/draw
func DrawActivityWheel(c *gin.Context) {
	if !requireActivitySession(c, i18n.MsgActivitySessionRequired) {
		return
	}

	userId := c.GetInt("id")
	release, err := service.AcquireActivityDrawLock(c.Request.Context(), userId)
	if err != nil {
		respondActivityError(c, err)
		return
	}
	defer release()

	result, err := model.ExecuteActivityDraw(userId)
	if err != nil {
		respondActivityError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

// GetActivityPrizeImage GET /api/activity/images/:id
func GetActivityPrizeImage(c *gin.Context) {
	imageId := parsePositiveInt(c.Param("id"))
	if imageId == 0 {
		respondActivityError(c, model.ErrActivityImageNotFound)
		return
	}
	allowed, err := model.CanUserAccessActivityPrizeImage(c.GetInt("id"), c.GetInt("role"), imageId)
	if err != nil {
		respondActivityError(c, err)
		return
	}
	if !allowed {
		respondActivityError(c, model.ErrActivityImageNotFound)
		return
	}

	img, err := model.GetActivityPrizeImage(imageId)
	if err != nil {
		respondActivityError(c, err)
		return
	}
	ext, ok := activityImageExtensions[img.MimeType]
	if !ok {
		respondActivityError(c, model.ErrActivityImageNotFound)
		return
	}

	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; img-src 'self' data: blob:; sandbox")
	c.Header("Content-Disposition", fmt.Sprintf(`inline; filename="activity-prize-%d.%s"`, img.Id, ext))
	c.Header("Cache-Control", "private, max-age=86400")
	c.Header("Cross-Origin-Resource-Policy", "same-origin")
	if img.Sha256 != "" {
		etag := fmt.Sprintf(`"%s"`, img.Sha256)
		c.Header("ETag", etag)
		if match := strings.TrimSpace(c.GetHeader("If-None-Match")); match == etag || match == "W/"+etag {
			c.AbortWithStatus(http.StatusNotModified)
			return
		}
	}
	c.Data(http.StatusOK, img.MimeType, img.Data)
}

// AdminGetActivityConfig GET /api/activity/admin/config (Admin + Root read-only)
func AdminGetActivityConfig(c *gin.Context) {
	cfg, err := model.GetActivityConfig()
	if err != nil {
		respondActivityError(c, err)
		return
	}
	prizes, err := model.GetActivityPrizes()
	if err != nil {
		respondActivityError(c, err)
		return
	}
	now := model.ActivityNowUnix()
	common.ApiSuccess(c, gin.H{
		"config":      cfg,
		"phase":       cfg.PhaseAt(now),
		"server_time": now,
		"prizes":      prizes,
	})
}

// AdminGetActivityRecords GET /api/activity/admin/records (Admin + Root)
func AdminGetActivityRecords(c *gin.Context) {
	filter := model.ActivityAdminRecordFilter{
		Keyword:     c.Query("keyword"),
		RedeemCode:  c.Query("redeem_code"),
		PrizeId:     parsePositiveInt(c.Query("prize_id")),
		PrizeType:   c.Query("prize_type"),
		RoundId:     parsePositiveInt(c.Query("round_id")),
		OnlyWinners: parseBoolQuery(c.Query("only_winners")),
	}
	if rawStatus := strings.TrimSpace(c.Query("claim_status")); rawStatus != "" {
		v, err := strconv.Atoi(rawStatus)
		if err != nil || v < model.ActivityClaimStatusNone || v > model.ActivityClaimStatusAutoIssued {
			common.ApiErrorI18n(c, i18n.MsgActivityInvalidClaimStatusFilter)
			return
		}
		filter.ClaimStatus = &v
	}
	if rawStart := strings.TrimSpace(c.Query("start_time")); rawStart != "" {
		if v, err := strconv.ParseInt(rawStart, 10, 64); err == nil && v > 0 {
			filter.StartTime = v
		}
	}
	if rawEnd := strings.TrimSpace(c.Query("end_time")); rawEnd != "" {
		if v, err := strconv.ParseInt(rawEnd, 10, 64); err == nil && v > 0 {
			filter.EndTime = v
		}
	}

	pageInfo := common.GetPageQuery(c)
	records, total, err := model.GetAdminActivityRecords(filter, pageInfo)
	if err != nil {
		respondActivityError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(records)
	common.ApiSuccess(c, pageInfo)
}

// AdminVerifyActivityRedeemCode GET /api/activity/admin/records/verify?code=... (Admin + Root)
func AdminVerifyActivityRedeemCode(c *gin.Context) {
	code := strings.TrimSpace(c.Query("code"))
	if code == "" {
		common.ApiErrorI18n(c, i18n.MsgActivityRedeemCodeRequired)
		return
	}
	record, err := model.GetActivityRecordByRedeemCode(code)
	if err != nil {
		respondActivityError(c, err)
		return
	}
	common.ApiSuccess(c, record)
}

type activityClaimRequest struct {
	Remark string `json:"remark"`
}

// AdminClaimActivityRecord POST /api/activity/admin/records/:id/claim (Admin + Root, session-only)
func AdminClaimActivityRecord(c *gin.Context) {
	if !requireActivitySession(c, i18n.MsgActivityAdminSessionRequired) {
		return
	}
	recordId := parsePositiveInt(c.Param("id"))
	if recordId == 0 {
		respondActivityError(c, model.ErrActivityRecordNotFound)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	var req activityClaimRequest
	if c.Request.ContentLength != 0 {
		if err := common.DecodeJson(c.Request.Body, &req); err != nil && !errors.Is(err, io.EOF) {
			common.ApiErrorI18n(c, i18n.MsgActivityInvalidParams)
			return
		}
	}
	if len([]rune(strings.TrimSpace(req.Remark))) > 500 {
		common.ApiErrorI18n(c, i18n.MsgActivityClaimRemarkTooLong)
		return
	}

	record, err := model.ClaimActivityDrawRecord(recordId, c.GetInt("id"), req.Remark)
	if err != nil {
		respondActivityError(c, err)
		return
	}
	recordManageAuditFor(c, record.UserId, "activity.record_claim", map[string]interface{}{
		"record_id": record.Id,
		"prize":     record.PrizeName,
	})
	common.ApiSuccess(c, record)
}

// AdminRevokeActivityRecordClaim POST /api/activity/admin/records/:id/revoke (Admin + Root, session-only)
func AdminRevokeActivityRecordClaim(c *gin.Context) {
	if !requireActivitySession(c, i18n.MsgActivityAdminSessionRequired) {
		return
	}
	recordId := parsePositiveInt(c.Param("id"))
	if recordId == 0 {
		respondActivityError(c, model.ErrActivityRecordNotFound)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	var req activityClaimRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorI18n(c, i18n.MsgActivityInvalidParams)
		return
	}
	remark := strings.TrimSpace(req.Remark)
	if remark == "" {
		common.ApiErrorI18n(c, i18n.MsgActivityRevokeReasonRequired)
		return
	}
	if len([]rune(remark)) > 500 {
		common.ApiErrorI18n(c, i18n.MsgActivityRevokeRemarkTooLong)
		return
	}

	record, err := model.RevokeActivityDrawRecordClaim(recordId, c.GetInt("id"), remark)
	if err != nil {
		respondActivityError(c, err)
		return
	}
	recordManageAuditFor(c, record.UserId, "activity.record_revoke", map[string]interface{}{
		"record_id": record.Id,
		"remark":    remark,
	})
	common.ApiSuccess(c, record)
}

// RootUpdateActivityConfig PUT /api/activity/admin/config (Root only, session-only)
func RootUpdateActivityConfig(c *gin.Context) {
	if !requireActivitySession(c, i18n.MsgActivityAdminSessionRequired) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, activityJSONMaxBytes)
	var req service.ActivityConfigInput
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorI18n(c, i18n.MsgActivityInvalidConfigParams)
		return
	}
	saved, err := service.SaveActivityConfig(req, c.GetInt("id"))
	if err != nil {
		respondActivityError(c, err)
		return
	}
	recordManageAudit(c, "activity.config_update", map[string]interface{}{
		"visible":  saved.Visible,
		"round_id": saved.RoundId,
	})
	common.ApiSuccess(c, saved)
}

type rootUpdatePrizesRequest struct {
	Prizes        []service.ActivityPrizeInput        `json:"prizes"`
	FallbackPrize *service.ActivityFallbackPrizeInput `json:"fallback_prize,omitempty"`
}

// RootUpdateActivityPrizes PUT /api/activity/admin/prizes (Root only, session-only)
func RootUpdateActivityPrizes(c *gin.Context) {
	if !requireActivitySession(c, i18n.MsgActivityAdminSessionRequired) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, activityJSONMaxBytes)
	var req rootUpdatePrizesRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorI18n(c, i18n.MsgActivityInvalidPrizesParams)
		return
	}
	prizes, cfg, err := service.SaveActivityPrizesWithFallback(req.Prizes, req.FallbackPrize, c.GetInt("id"))
	if err != nil {
		respondActivityError(c, err)
		return
	}
	auditDetail := map[string]interface{}{
		"count": len(prizes),
	}
	if cfg != nil {
		auditDetail["fallback_enabled"] = cfg.FallbackPrizeEnabled
	}
	recordManageAudit(c, "activity.prizes_update", auditDetail)
	common.ApiSuccess(c, prizes)
}

// RootUploadActivityPrizeImage POST /api/activity/admin/images (Root only, session-only)
func RootUploadActivityPrizeImage(c *gin.Context) {
	if !requireActivitySession(c, i18n.MsgActivityAdminSessionRequired) {
		return
	}
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" {
		common.ApiErrorI18n(c, i18n.MsgActivityUploadMultipartRequired)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, activityImageMaxRequestBytes)
	if err := c.Request.ParseMultipartForm(activityImageMultipartMemory); err != nil {
		if common.IsRequestBodyTooLargeError(err) {
			respondActivityError(c, service.ErrTicketImageTooLarge)
			return
		}
		common.ApiErrorI18n(c, i18n.MsgActivityUploadFormInvalid)
		return
	}
	form := c.Request.MultipartForm
	defer form.RemoveAll()

	files := form.File["file"]
	if len(files) == 0 {
		common.ApiErrorI18n(c, i18n.MsgActivityUploadFileRequired)
		return
	}
	fh := files[0]
	f, err := fh.Open()
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgActivityUploadReadFailed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(f, service.TicketImageMaxUploadBytes+1))
	_ = f.Close()
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgActivityUploadReadFailed)
		return
	}
	if len(raw) > service.TicketImageMaxUploadBytes {
		respondActivityError(c, service.ErrTicketImageTooLarge)
		return
	}

	img, err := service.UploadActivityPrizeImage(c.Request.Context(), c.GetInt("id"), raw)
	if err != nil {
		respondActivityError(c, err)
		return
	}
	recordManageAudit(c, "activity.image_upload", map[string]interface{}{
		"image_id": img.Id,
	})
	common.ApiSuccess(c, img)
}

type rootResetRoundRequest struct {
	RestoreStock bool `json:"restore_stock"`
}

// RootResetActivityRound POST /api/activity/admin/rounds/reset (Root only, session-only)
func RootResetActivityRound(c *gin.Context) {
	if !requireActivitySession(c, i18n.MsgActivityAdminSessionRequired) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
	var req rootResetRoundRequest
	if c.Request.ContentLength != 0 {
		if err := common.DecodeJson(c.Request.Body, &req); err != nil && !errors.Is(err, io.EOF) {
			common.ApiErrorI18n(c, i18n.MsgActivityInvalidParams)
			return
		}
	}
	cfg, err := model.ResetActivityRound(c.GetInt("id"), req.RestoreStock)
	if err != nil {
		respondActivityError(c, err)
		return
	}
	recordManageAudit(c, "activity.round_reset", map[string]interface{}{
		"round_id":      cfg.RoundId,
		"restore_stock": req.RestoreStock,
	})
	common.ApiSuccess(c, cfg)
}

type rootAdjustChancesRequest struct {
	UserId   int    `json:"user_id"`
	Username string `json:"username"`
	Delta    int    `json:"delta"`
	Remark   string `json:"remark"`
}

// RootAdjustActivityUserDraws POST /api/activity/admin/chances/adjust (Root only, session-only)
func RootAdjustActivityUserDraws(c *gin.Context) {
	if !requireActivitySession(c, i18n.MsgActivityAdminSessionRequired) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	var req rootAdjustChancesRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorI18n(c, i18n.MsgActivityInvalidAdjustParams)
		return
	}
	targetUserId := req.UserId
	if targetUserId <= 0 && strings.TrimSpace(req.Username) != "" {
		var u model.User
		if err := model.DB.Select("id").Where("username = ?", strings.TrimSpace(req.Username)).First(&u).Error; err == nil {
			targetUserId = u.Id
		}
	}
	if targetUserId <= 0 {
		respondActivityError(c, model.ErrActivityUserNotFound)
		return
	}
	if len([]rune(strings.TrimSpace(req.Remark))) > 255 {
		common.ApiErrorI18n(c, i18n.MsgActivityAdjustRemarkTooLong)
		return
	}

	state, err := model.AdjustActivityUserBonusDraws(targetUserId, req.Delta, req.Remark, c.GetInt("id"))
	if err != nil {
		respondActivityError(c, err)
		return
	}
	recordManageAuditFor(c, targetUserId, "activity.chances_adjust", map[string]interface{}{
		"delta":    req.Delta,
		"round_id": state.RoundId,
	})
	common.ApiSuccess(c, state)
}

// RootGetActivityChanceLogs GET /api/activity/admin/chances/logs (Root only)
func RootGetActivityChanceLogs(c *gin.Context) {
	filter := model.ActivityChanceLogFilter{
		Keyword: c.Query("keyword"),
		RoundId: parsePositiveInt(c.Query("round_id")),
		Source:  c.Query("source"),
	}
	pageInfo := common.GetPageQuery(c)
	logs, total, err := model.GetAdminActivityChanceLogs(filter, pageInfo)
	if err != nil {
		respondActivityError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(logs)
	common.ApiSuccess(c, pageInfo)
}
