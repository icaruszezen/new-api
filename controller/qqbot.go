package controller

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
)

type SaveQQBotSettingsRequest struct {
	Enabled          bool                            `json:"enabled"`
	AppID            string                          `json:"app_id"`
	AppSecret        string                          `json:"app_secret"`
	ClearAppSecret   bool                            `json:"clear_app_secret"`
	Sandbox          bool                            `json:"sandbox"`
	APIBaseURL       string                          `json:"api_base_url"`
	WSGatewayURL     string                          `json:"ws_gateway_url"`
	NotifyNewTicket  bool                            `json:"notify_new_ticket"`
	NotifyUserReply  bool                            `json:"notify_user_reply"`
	IncludeTicketURL bool                            `json:"include_ticket_url"`
	Targets          []operation_setting.QQBotTarget `json:"targets"`
}

type TestQQBotNotifyRequest struct {
	Type   string `json:"type"`
	OpenID string `json:"openid"`
}

func GetQQBotStatus(c *gin.Context) {
	snap := operation_setting.GetQQBotSettingSnapshot()
	common.ApiSuccess(c, gin.H{
		"has_app_secret":  snap.AppSecret != "",
		"status":          service.GetQQBotRuntimeStatus(),
		"recent_contacts": service.GetQQBotRecentContacts(),
	})
}

func SaveQQBotSettings(c *gin.Context) {
	var req SaveQQBotSettingsRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "无效的参数",
		})
		return
	}

	appID := strings.TrimSpace(req.AppID)
	apiBaseURL := strings.TrimRight(strings.TrimSpace(req.APIBaseURL), "/")
	wsGatewayURL := strings.TrimSpace(req.WSGatewayURL)

	if err := operation_setting.ValidateQQBotAPIBaseURL(apiBaseURL); err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	if err := operation_setting.ValidateQQBotWSGatewayURL(wsGatewayURL); err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}

	normalizedTargets, err := operation_setting.ValidateQQBotTargets(req.Targets)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	targetsJSON, err := operation_setting.MarshalQQBotTargets(normalizedTargets)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	currentSnap := operation_setting.GetQQBotSettingSnapshot()
	effectiveSecret := currentSnap.AppSecret
	if req.ClearAppSecret {
		effectiveSecret = ""
	} else if trimmedSecret := strings.TrimSpace(req.AppSecret); trimmedSecret != "" {
		effectiveSecret = trimmedSecret
	}

	if req.Enabled && (appID == "" || effectiveSecret == "") {
		common.ApiErrorMsg(c, "无法启用 QQ Bot，请先填写 AppID 和 AppSecret！")
		return
	}

	values := map[string]string{
		operation_setting.QQBotEnabledOptionKey:          strconv.FormatBool(req.Enabled),
		operation_setting.QQBotAppIDOptionKey:            appID,
		operation_setting.QQBotAppSecretOptionKey:        effectiveSecret,
		operation_setting.QQBotSandboxOptionKey:          strconv.FormatBool(req.Sandbox),
		operation_setting.QQBotAPIBaseURLOptionKey:       apiBaseURL,
		operation_setting.QQBotWSGatewayURLOptionKey:     wsGatewayURL,
		operation_setting.QQBotNotifyNewTicketOptionKey:  strconv.FormatBool(req.NotifyNewTicket),
		operation_setting.QQBotNotifyUserReplyOptionKey:  strconv.FormatBool(req.NotifyUserReply),
		operation_setting.QQBotIncludeTicketURLOptionKey: strconv.FormatBool(req.IncludeTicketURL),
		operation_setting.QQBotTargetsOptionKey:          targetsJSON,
	}

	if err := model.UpdateOptionsBulk(values); err != nil {
		common.ApiError(c, err)
		return
	}

	if currentSnap.AppID != appID || currentSnap.AppSecret != effectiveSecret || currentSnap.APIBaseURL != apiBaseURL {
		service.InvalidateQQBotAccessToken()
	}
	service.NotifyQQBotGatewayReload()

	recordManageAudit(c, "option.qqbot.save", map[string]any{
		"enabled":       req.Enabled,
		"targets_count": len(normalizedTargets),
	})

	updatedSnap := operation_setting.GetQQBotSettingSnapshot()
	common.ApiSuccess(c, gin.H{
		"has_app_secret": updatedSnap.AppSecret != "",
		"status":         service.GetQQBotRuntimeStatus(),
	})
}

func ReconnectQQBot(c *gin.Context) {
	snap := operation_setting.GetQQBotSettingSnapshot()
	if !snap.Enabled {
		common.ApiErrorMsg(c, "QQ Bot 未启用，请先启用并保存配置")
		return
	}
	if !snap.HasCredentials() {
		common.ApiErrorMsg(c, "请先配置并保存 QQ Bot AppID 和 AppSecret")
		return
	}

	service.ForceReconnectQQBot()
	recordManageAudit(c, "option.qqbot.reconnect", nil)

	common.ApiSuccess(c, gin.H{
		"status": service.GetQQBotRuntimeStatus(),
	})
}

func TestQQBotNotify(c *gin.Context) {
	var req TestQQBotNotifyRequest
	if c.Request.Body != nil {
		if err := common.DecodeJson(c.Request.Body, &req); err != nil && err != io.EOF {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "无效的参数",
			})
			return
		}
	}

	snap := operation_setting.GetQQBotSettingSnapshot()
	var singleTarget *operation_setting.QQBotTarget
	if strings.TrimSpace(req.Type) != "" || strings.TrimSpace(req.OpenID) != "" {
		singleTarget = &operation_setting.QQBotTarget{
			Type:    req.Type,
			OpenID:  req.OpenID,
			Enabled: true,
		}
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	sentCount, err := service.SendQQBotTestNotification(ctx, snap, singleTarget)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": fmt.Sprintf("测试消息已发送（成功 %d 个目标）", sentCount),
		"data": gin.H{
			"sent_count": sentCount,
		},
	})
}

func ClearQQBotRecentContacts(c *gin.Context) {
	if err := service.ClearQQBotRecentContacts(); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}
