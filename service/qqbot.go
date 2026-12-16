package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

const (
	QQBotStateDisabled     = "disabled"
	QQBotStateStandby      = "standby"
	QQBotStateConnecting   = "connecting"
	QQBotStateConnected    = "connected"
	QQBotStateReconnecting = "reconnecting"
	QQBotStateError        = "error"

	qqBotTokenRefreshBuffer     = 120 * time.Second
	qqBotDefaultTokenTTLSeconds = 7200
	qqBotMaxRecentContacts      = 20
	qqBotMaxPreviewRunes        = 60
	qqBotMaxResponseBodyBytes   = 64 << 10
)

type QQBotRecentContact struct {
	Type       string `json:"type"`
	OpenID     string `json:"openid"`
	EventType  string `json:"event_type"`
	Preview    string `json:"preview"`
	LastSeenAt int64  `json:"last_seen_at"`
}

type QQBotRuntimeStatus struct {
	State           string `json:"state"`
	Connected       bool   `json:"connected"`
	BotID           string `json:"bot_id"`
	BotUsername     string `json:"bot_username"`
	SessionID       string `json:"session_id"`
	GatewayURL      string `json:"gateway_url"`
	ConnectedAt     int64  `json:"connected_at"`
	LastHeartbeatAt int64  `json:"last_heartbeat_at"`
	LastError       string `json:"last_error"`
	LastErrorAt     int64  `json:"last_error_at"`
	UpdatedAt       int64  `json:"updated_at"`
}

type qqBotAccessTokenCache struct {
	mu        sync.Mutex
	cacheKey  string
	token     string
	expiresAt time.Time
}

type qqBotAccessTokenRequest struct {
	AppID        string `json:"appId"`
	ClientSecret string `json:"clientSecret"`
}

type qqBotAccessTokenResponse struct {
	AccessToken string          `json:"access_token"`
	ExpiresIn   json.RawMessage `json:"expires_in"`
	Code        int             `json:"code"`
	Message     string          `json:"message"`
}

type qqBotGatewayResponse struct {
	URL     string `json:"url"`
	Code    int    `json:"code"`
	ErrCode int    `json:"err_code"`
	Message string `json:"message"`
	TraceID string `json:"trace_id"`
}

type qqBotSendMessageRequest struct {
	Content string `json:"content"`
	MsgType int    `json:"msg_type"`
	MsgID   string `json:"msg_id,omitempty"`
	MsgSeq  int    `json:"msg_seq,omitempty"`
}

type qqBotAPIErrorResponse struct {
	Code    int    `json:"code"`
	ErrCode int    `json:"err_code"`
	Message string `json:"message"`
	TraceID string `json:"trace_id"`
}

var (
	qqBotTokenState qqBotAccessTokenCache

	qqBotRecentContactsMu     sync.RWMutex
	qqBotRecentContactsLoaded bool
	qqBotRecentContacts       []QQBotRecentContact

	qqBotRuntimeStatusMu sync.RWMutex
	qqBotRuntimeStatus   = QQBotRuntimeStatus{State: QQBotStateDisabled}
)

func getQQBotHTTPClient() *http.Client {
	if client := GetHttpClient(); client != nil {
		return client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func InvalidateQQBotAccessToken() {
	qqBotTokenState.mu.Lock()
	qqBotTokenState.cacheKey = ""
	qqBotTokenState.token = ""
	qqBotTokenState.expiresAt = time.Time{}
	qqBotTokenState.mu.Unlock()
}

func parseQQBotExpiresIn(raw json.RawMessage) int {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return qqBotDefaultTokenTTLSeconds
	}
	var asInt int
	if err := common.Unmarshal([]byte(trimmed), &asInt); err == nil && asInt > 0 {
		return asInt
	}
	var asStr string
	if err := common.Unmarshal([]byte(trimmed), &asStr); err == nil {
		if parsed, parseErr := strconv.Atoi(strings.TrimSpace(asStr)); parseErr == nil && parsed > 0 {
			return parsed
		}
	}
	return qqBotDefaultTokenTTLSeconds
}

func GetQQBotAccessToken(ctx context.Context, snap *operation_setting.QQBotSettingSnapshot) (string, error) {
	if snap == nil || !snap.HasCredentials() {
		return "", errors.New("QQ Bot AppID and AppSecret are required")
	}

	tokenURL := snap.EffectiveTokenURL()
	cacheKey := snap.AppID + "|" + snap.AppSecret + "|" + tokenURL

	qqBotTokenState.mu.Lock()
	if qqBotTokenState.cacheKey == cacheKey &&
		qqBotTokenState.token != "" &&
		time.Now().Add(qqBotTokenRefreshBuffer).Before(qqBotTokenState.expiresAt) {
		token := qqBotTokenState.token
		qqBotTokenState.mu.Unlock()
		return token, nil
	}
	qqBotTokenState.mu.Unlock()

	bodyBytes, err := common.Marshal(qqBotAccessTokenRequest{
		AppID:        snap.AppID,
		ClientSecret: snap.AppSecret,
	})
	if err != nil {
		return "", fmt.Errorf("marshal QQ Bot token request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", fmt.Errorf("create QQ Bot token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := getQQBotHTTPClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("request QQ Bot access token: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, qqBotMaxResponseBodyBytes))
	if err != nil {
		return "", fmt.Errorf("read QQ Bot token response: %w", err)
	}

	var parsed qqBotAccessTokenResponse
	if err := common.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("decode QQ Bot token response (HTTP %d): %w", resp.StatusCode, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 || parsed.Code != 0 || strings.TrimSpace(parsed.AccessToken) == "" {
		msg := strings.TrimSpace(parsed.Message)
		if msg == "" {
			msg = string(bytes.TrimSpace(respBytes))
		}
		return "", fmt.Errorf("QQ Bot getAppAccessToken failed (http=%d code=%d): %s", resp.StatusCode, parsed.Code, msg)
	}

	ttlSeconds := parseQQBotExpiresIn(parsed.ExpiresIn)
	expiresAt := time.Now().Add(time.Duration(ttlSeconds) * time.Second)

	qqBotTokenState.mu.Lock()
	qqBotTokenState.cacheKey = cacheKey
	qqBotTokenState.token = parsed.AccessToken
	qqBotTokenState.expiresAt = expiresAt
	qqBotTokenState.mu.Unlock()

	return parsed.AccessToken, nil
}

func formatQQBotAPIError(statusCode int, respBytes []byte, headerTraceID string) error {
	var apiErr qqBotAPIErrorResponse
	_ = common.Unmarshal(respBytes, &apiErr)

	errCode := apiErr.ErrCode
	if errCode == 0 {
		errCode = apiErr.Code
	}
	traceID := strings.TrimSpace(apiErr.TraceID)
	if traceID == "" {
		traceID = strings.TrimSpace(headerTraceID)
	}
	message := strings.TrimSpace(apiErr.Message)
	if message == "" {
		message = strings.TrimSpace(string(respBytes))
	}
	if traceID != "" {
		return fmt.Errorf("QQ Bot API error (http=%d code=%d trace=%s): %s", statusCode, errCode, traceID, message)
	}
	return fmt.Errorf("QQ Bot API error (http=%d code=%d): %s", statusCode, errCode, message)
}

func FetchQQBotGatewayURL(ctx context.Context, snap *operation_setting.QQBotSettingSnapshot) (string, error) {
	if snap == nil {
		return "", errors.New("QQ Bot settings not initialized")
	}
	if snap.WSGatewayURL != "" {
		return snap.WSGatewayURL, nil
	}

	endpoint := snap.EffectiveAPIBaseURL() + "/gateway"
	for attempt := 0; attempt < 2; attempt++ {
		token, err := GetQQBotAccessToken(ctx, snap)
		if err != nil {
			return "", err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return "", fmt.Errorf("create QQ Bot gateway request: %w", err)
		}
		req.Header.Set("Authorization", "QQBot "+token)

		resp, err := getQQBotHTTPClient().Do(req)
		if err != nil {
			return "", fmt.Errorf("fetch QQ Bot gateway URL: %w", err)
		}
		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, qqBotMaxResponseBodyBytes))
		traceID := resp.Header.Get("X-Tps-trace-ID")
		_ = resp.Body.Close()
		if readErr != nil {
			return "", fmt.Errorf("read QQ Bot gateway response: %w", readErr)
		}

		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			InvalidateQQBotAccessToken()
			continue
		}

		var parsed qqBotGatewayResponse
		if err := common.Unmarshal(respBytes, &parsed); err != nil {
			return "", fmt.Errorf("decode QQ Bot gateway response (HTTP %d): %w", resp.StatusCode, err)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 || parsed.ErrCode != 0 || parsed.Code != 0 || strings.TrimSpace(parsed.URL) == "" {
			return "", formatQQBotAPIError(resp.StatusCode, respBytes, traceID)
		}
		return strings.TrimSpace(parsed.URL), nil
	}

	return "", errors.New("failed to fetch QQ Bot gateway URL after token refresh")
}

func SendQQBotTextMessage(ctx context.Context, snap *operation_setting.QQBotSettingSnapshot, targetType string, openID string, content string, replyMsgID string) error {
	if snap == nil || !snap.HasCredentials() {
		return errors.New("QQ Bot AppID and AppSecret are required")
	}
	cleanTarget, err := operation_setting.ValidateQQBotTarget(operation_setting.QQBotTarget{
		Type:    targetType,
		OpenID:  openID,
		Enabled: true,
	})
	if err != nil {
		return err
	}
	trimmedContent := strings.TrimSpace(content)
	if trimmedContent == "" {
		return errors.New("QQ Bot message content is empty")
	}

	var path string
	switch cleanTarget.Type {
	case operation_setting.QQBotTargetTypeC2C:
		path = "/v2/users/" + url.PathEscape(cleanTarget.OpenID) + "/messages"
	case operation_setting.QQBotTargetTypeGroup:
		path = "/v2/groups/" + url.PathEscape(cleanTarget.OpenID) + "/messages"
	default:
		return fmt.Errorf("unsupported QQ Bot target type %q", cleanTarget.Type)
	}

	payload := qqBotSendMessageRequest{
		Content: trimmedContent,
		MsgType: 0,
	}
	if strings.TrimSpace(replyMsgID) != "" {
		payload.MsgID = strings.TrimSpace(replyMsgID)
		payload.MsgSeq = 1
	}

	payloadBytes, err := common.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal QQ Bot message payload: %w", err)
	}

	endpoint := snap.EffectiveAPIBaseURL() + path
	for attempt := 0; attempt < 2; attempt++ {
		token, err := GetQQBotAccessToken(ctx, snap)
		if err != nil {
			return err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payloadBytes))
		if err != nil {
			return fmt.Errorf("create QQ Bot send request: %w", err)
		}
		req.Header.Set("Authorization", "QQBot "+token)
		req.Header.Set("Content-Type", "application/json; charset=utf-8")

		resp, err := getQQBotHTTPClient().Do(req)
		if err != nil {
			return fmt.Errorf("send QQ Bot message: %w", err)
		}
		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, qqBotMaxResponseBodyBytes))
		traceID := resp.Header.Get("X-Tps-trace-ID")
		_ = resp.Body.Close()
		if readErr != nil {
			return fmt.Errorf("read QQ Bot send response: %w", readErr)
		}

		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			InvalidateQQBotAccessToken()
			continue
		}

		var apiErr qqBotAPIErrorResponse
		_ = common.Unmarshal(respBytes, &apiErr)
		if resp.StatusCode < 200 || resp.StatusCode >= 300 || apiErr.ErrCode != 0 || apiErr.Code != 0 {
			return formatQQBotAPIError(resp.StatusCode, respBytes, traceID)
		}
		return nil
	}

	return errors.New("QQ Bot message send failed after token refresh")
}

func SendQQBotTestNotification(ctx context.Context, snap *operation_setting.QQBotSettingSnapshot, singleTarget *operation_setting.QQBotTarget) (int, error) {
	if snap == nil || !snap.HasCredentials() {
		return 0, errors.New("请先配置并保存 QQ Bot AppID 和 AppSecret")
	}

	var targets []operation_setting.QQBotTarget
	if singleTarget != nil {
		clean, err := operation_setting.ValidateQQBotTarget(*singleTarget)
		if err != nil {
			return 0, err
		}
		targets = []operation_setting.QQBotTarget{clean}
	} else {
		targets = snap.EnabledTargets()
		if len(targets) == 0 {
			return 0, errors.New("请先添加并启用至少一个通知接收目标")
		}
	}

	content := fmt.Sprintf("【测试通知】QQ Bot 通知配置测试成功。\n发送时间：%s", time.Now().Format("2006-01-02 15:04:05"))
	sentCount := 0
	var errs []string
	for _, target := range targets {
		if err := SendQQBotTextMessage(ctx, snap, target.Type, target.OpenID, content, ""); err != nil {
			errs = append(errs, fmt.Sprintf("%s(%s): %s", target.Type, target.OpenID, err.Error()))
			continue
		}
		sentCount++
	}
	if len(errs) > 0 {
		return sentCount, errors.New(strings.Join(errs, "; "))
	}
	return sentCount, nil
}

func sanitizeQQBotPreview(raw string) string {
	collapsed := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if utf8.RuneCountInString(collapsed) <= qqBotMaxPreviewRunes {
		return collapsed
	}
	runes := []rune(collapsed)
	return string(runes[:qqBotMaxPreviewRunes]) + "..."
}

func loadQQBotRecentContactsFromOptionMap() []QQBotRecentContact {
	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[operation_setting.QQBotInternalRecentContactsKey]
	common.OptionMapRWMutex.RUnlock()
	if strings.TrimSpace(raw) == "" {
		return []QQBotRecentContact{}
	}
	var parsed []QQBotRecentContact
	if err := common.UnmarshalJsonStr(raw, &parsed); err != nil {
		return []QQBotRecentContact{}
	}
	if len(parsed) > qqBotMaxRecentContacts {
		parsed = parsed[:qqBotMaxRecentContacts]
	}
	return parsed
}

func RecordQQBotRecentContact(targetType string, openID string, eventType string, rawPreview string) {
	clean, err := operation_setting.ValidateQQBotTarget(operation_setting.QQBotTarget{
		Type:    targetType,
		OpenID:  openID,
		Enabled: true,
	})
	if err != nil {
		return
	}

	entry := QQBotRecentContact{
		Type:       clean.Type,
		OpenID:     clean.OpenID,
		EventType:  strings.TrimSpace(eventType),
		Preview:    sanitizeQQBotPreview(rawPreview),
		LastSeenAt: common.GetTimestamp(),
	}

	qqBotRecentContactsMu.Lock()
	if !qqBotRecentContactsLoaded {
		qqBotRecentContacts = loadQQBotRecentContactsFromOptionMap()
		qqBotRecentContactsLoaded = true
	}
	updated := make([]QQBotRecentContact, 0, qqBotMaxRecentContacts)
	updated = append(updated, entry)
	for _, existing := range qqBotRecentContacts {
		if existing.Type == entry.Type && existing.OpenID == entry.OpenID {
			continue
		}
		updated = append(updated, existing)
		if len(updated) >= qqBotMaxRecentContacts {
			break
		}
	}
	qqBotRecentContacts = updated
	snapshot := make([]QQBotRecentContact, len(updated))
	copy(snapshot, updated)
	qqBotRecentContactsMu.Unlock()

	persistQQBotInternalJSON(operation_setting.QQBotInternalRecentContactsKey, snapshot)
}

func GetQQBotRecentContacts() []QQBotRecentContact {
	qqBotRecentContactsMu.Lock()
	defer qqBotRecentContactsMu.Unlock()

	fromOption := loadQQBotRecentContactsFromOptionMap()
	if !qqBotRecentContactsLoaded {
		qqBotRecentContacts = fromOption
		qqBotRecentContactsLoaded = true
	} else if len(fromOption) > 0 && (len(qqBotRecentContacts) == 0 || fromOption[0].LastSeenAt > qqBotRecentContacts[0].LastSeenAt) {
		qqBotRecentContacts = fromOption
	}

	result := make([]QQBotRecentContact, len(qqBotRecentContacts))
	copy(result, qqBotRecentContacts)
	return result
}

func ClearQQBotRecentContacts() error {
	qqBotRecentContactsMu.Lock()
	qqBotRecentContacts = []QQBotRecentContact{}
	qqBotRecentContactsLoaded = true
	qqBotRecentContactsMu.Unlock()

	if model.DB != nil {
		return model.UpdateOption(operation_setting.QQBotInternalRecentContactsKey, "[]")
	}
	common.OptionMapRWMutex.Lock()
	if common.OptionMap != nil {
		common.OptionMap[operation_setting.QQBotInternalRecentContactsKey] = "[]"
	}
	common.OptionMapRWMutex.Unlock()
	return nil
}

func setQQBotRuntimeStatus(status QQBotRuntimeStatus, persist bool) {
	status.UpdatedAt = common.GetTimestamp()
	qqBotRuntimeStatusMu.Lock()
	qqBotRuntimeStatus = status
	qqBotRuntimeStatusMu.Unlock()

	if persist {
		persistQQBotInternalJSON(operation_setting.QQBotInternalRuntimeStatusKey, status)
	}
}

func updateQQBotRuntimeStatus(persist bool, mutate func(status *QQBotRuntimeStatus)) {
	qqBotRuntimeStatusMu.Lock()
	status := qqBotRuntimeStatus
	mutate(&status)
	status.UpdatedAt = common.GetTimestamp()
	qqBotRuntimeStatus = status
	qqBotRuntimeStatusMu.Unlock()

	if persist {
		persistQQBotInternalJSON(operation_setting.QQBotInternalRuntimeStatusKey, status)
	}
}

func GetQQBotRuntimeStatus() QQBotRuntimeStatus {
	snap := operation_setting.GetQQBotSettingSnapshot()
	if !snap.Enabled {
		return QQBotRuntimeStatus{
			State:     QQBotStateDisabled,
			Connected: false,
		}
	}

	qqBotRuntimeStatusMu.RLock()
	local := qqBotRuntimeStatus
	qqBotRuntimeStatusMu.RUnlock()

	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[operation_setting.QQBotInternalRuntimeStatusKey]
	common.OptionMapRWMutex.RUnlock()
	if strings.TrimSpace(raw) != "" {
		var persisted QQBotRuntimeStatus
		if err := common.UnmarshalJsonStr(raw, &persisted); err == nil && persisted.UpdatedAt > local.UpdatedAt {
			return persisted
		}
	}

	if local.State == "" || local.State == QQBotStateDisabled {
		local.State = QQBotStateStandby
	}
	return local
}

func persistQQBotInternalJSON(key string, value any) {
	data, err := common.Marshal(value)
	if err != nil {
		return
	}
	if model.DB != nil {
		if err := model.UpdateOption(key, string(data)); err != nil {
			common.SysLog(fmt.Sprintf("failed to persist %s: %v", key, err))
		}
		return
	}
	common.OptionMapRWMutex.Lock()
	if common.OptionMap != nil {
		common.OptionMap[key] = string(data)
	}
	common.OptionMapRWMutex.Unlock()
}
