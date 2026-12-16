package operation_setting

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

const (
	QQBotEnabledOptionKey          = "qqbot_setting.enabled"
	QQBotAppIDOptionKey            = "qqbot_setting.app_id"
	QQBotAppSecretOptionKey        = "qqbot_setting.app_secret"
	QQBotSandboxOptionKey          = "qqbot_setting.sandbox"
	QQBotAPIBaseURLOptionKey       = "qqbot_setting.api_base_url"
	QQBotWSGatewayURLOptionKey     = "qqbot_setting.ws_gateway_url"
	QQBotNotifyNewTicketOptionKey  = "qqbot_setting.notify_new_ticket"
	QQBotNotifyUserReplyOptionKey  = "qqbot_setting.notify_user_reply"
	QQBotIncludeTicketURLOptionKey = "qqbot_setting.include_ticket_url"
	QQBotTargetsOptionKey          = "qqbot_setting.targets"

	QQBotInternalPrefix            = "qqbot_internal."
	QQBotInternalRecentContactsKey = "qqbot_internal.recent_contacts"
	QQBotInternalRuntimeStatusKey  = "qqbot_internal.runtime_status"

	QQBotTargetTypeC2C   = "c2c"
	QQBotTargetTypeGroup = "group"

	MaxQQBotTargets            = 50
	MaxQQBotOpenIDLength       = 128
	MaxQQBotTargetRemarkRunes  = 100
	DefaultQQBotProdAPIBaseURL = "https://api.bot.qq.com"
	DefaultQQBotSandboxBaseURL = "https://sandbox.api.sgroup.qq.com"
	DefaultQQBotTokenPath      = "/app/getAppAccessToken"
)

type QQBotTarget struct {
	Type    string `json:"type"`
	OpenID  string `json:"openid"`
	Remark  string `json:"remark"`
	Enabled bool   `json:"enabled"`
}

type QQBotSetting struct {
	Enabled          bool   `json:"enabled"`
	AppID            string `json:"app_id"`
	AppSecret        string `json:"app_secret"`
	Sandbox          bool   `json:"sandbox"`
	APIBaseURL       string `json:"api_base_url"`
	WSGatewayURL     string `json:"ws_gateway_url"`
	NotifyNewTicket  bool   `json:"notify_new_ticket"`
	NotifyUserReply  bool   `json:"notify_user_reply"`
	IncludeTicketURL bool   `json:"include_ticket_url"`
	Targets          string `json:"targets"`
}

type QQBotSettingSnapshot struct {
	Enabled          bool
	AppID            string
	AppSecret        string
	Sandbox          bool
	APIBaseURL       string
	WSGatewayURL     string
	NotifyNewTicket  bool
	NotifyUserReply  bool
	IncludeTicketURL bool
	Targets          []QQBotTarget
}

var qqbotSetting = QQBotSetting{
	Enabled:          false,
	NotifyNewTicket:  true,
	NotifyUserReply:  false,
	IncludeTicketURL: false,
	Targets:          "[]",
}

var (
	currentQQBotSnapshot atomic.Pointer[QQBotSettingSnapshot]

	qqbotConfigHookMu sync.RWMutex
	qqbotConfigHooks  []func()
)

func init() {
	config.GlobalConfig.Register("qqbot_setting", &qqbotSetting)
	RebuildQQBotSettingSnapshot()
}

func RegisterQQBotConfigChangeHook(fn func()) {
	if fn == nil {
		return
	}
	qqbotConfigHookMu.Lock()
	qqbotConfigHooks = append(qqbotConfigHooks, fn)
	qqbotConfigHookMu.Unlock()
}

func NotifyQQBotConfigChanged() {
	qqbotConfigHookMu.RLock()
	hooks := make([]func(), len(qqbotConfigHooks))
	copy(hooks, qqbotConfigHooks)
	qqbotConfigHookMu.RUnlock()

	for _, fn := range hooks {
		fn()
	}
}

func RebuildQQBotSettingSnapshot() {
	targets, err := ValidateQQBotTargetsJSON(qqbotSetting.Targets)
	if err != nil {
		targets = []QQBotTarget{}
	}

	snap := &QQBotSettingSnapshot{
		Enabled:          qqbotSetting.Enabled,
		AppID:            strings.TrimSpace(qqbotSetting.AppID),
		AppSecret:        strings.TrimSpace(qqbotSetting.AppSecret),
		Sandbox:          qqbotSetting.Sandbox,
		APIBaseURL:       strings.TrimRight(strings.TrimSpace(qqbotSetting.APIBaseURL), "/"),
		WSGatewayURL:     strings.TrimSpace(qqbotSetting.WSGatewayURL),
		NotifyNewTicket:  qqbotSetting.NotifyNewTicket,
		NotifyUserReply:  qqbotSetting.NotifyUserReply,
		IncludeTicketURL: qqbotSetting.IncludeTicketURL,
		Targets:          targets,
	}
	currentQQBotSnapshot.Store(snap)
}

func GetQQBotSettingSnapshot() *QQBotSettingSnapshot {
	snap := currentQQBotSnapshot.Load()
	if snap == nil {
		return &QQBotSettingSnapshot{
			NotifyNewTicket: true,
			Targets:         []QQBotTarget{},
		}
	}
	return snap
}

func (s *QQBotSettingSnapshot) HasCredentials() bool {
	if s == nil {
		return false
	}
	return s.AppID != "" && s.AppSecret != ""
}

func (s *QQBotSettingSnapshot) EffectiveAPIBaseURL() string {
	if s != nil && s.APIBaseURL != "" {
		return s.APIBaseURL
	}
	if s != nil && s.Sandbox {
		return DefaultQQBotSandboxBaseURL
	}
	return DefaultQQBotProdAPIBaseURL
}

func (s *QQBotSettingSnapshot) EffectiveTokenURL() string {
	if s != nil && s.APIBaseURL != "" && !strings.EqualFold(s.APIBaseURL, DefaultQQBotSandboxBaseURL) {
		return s.APIBaseURL + DefaultQQBotTokenPath
	}
	return DefaultQQBotProdAPIBaseURL + DefaultQQBotTokenPath
}

func (s *QQBotSettingSnapshot) EnabledTargets() []QQBotTarget {
	if s == nil || len(s.Targets) == 0 {
		return nil
	}
	result := make([]QQBotTarget, 0, len(s.Targets))
	for _, target := range s.Targets {
		if target.Enabled {
			result = append(result, target)
		}
	}
	return result
}

// ConnectionFingerprint summarizes connection-defining settings so periodic
// option syncs do not disconnect a healthy WebSocket when nothing changed.
func (s *QQBotSettingSnapshot) ConnectionFingerprint() string {
	if s == nil {
		return ""
	}
	raw := fmt.Sprintf(
		"%t|%s|%s|%s|%s|%s",
		s.Enabled,
		s.AppID,
		s.AppSecret,
		s.EffectiveAPIBaseURL(),
		s.EffectiveTokenURL(),
		s.WSGatewayURL,
	)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func ValidateQQBotTarget(target QQBotTarget) (QQBotTarget, error) {
	targetType := strings.ToLower(strings.TrimSpace(target.Type))
	if targetType != QQBotTargetTypeC2C && targetType != QQBotTargetTypeGroup {
		return QQBotTarget{}, fmt.Errorf("invalid QQ Bot target type %q: must be %q or %q", target.Type, QQBotTargetTypeC2C, QQBotTargetTypeGroup)
	}

	openID := strings.TrimSpace(target.OpenID)
	if openID == "" {
		return QQBotTarget{}, errors.New("QQ Bot target openid is required")
	}
	if len(openID) > MaxQQBotOpenIDLength {
		return QQBotTarget{}, fmt.Errorf("QQ Bot target openid exceeds %d characters", MaxQQBotOpenIDLength)
	}
	for i := 0; i < len(openID); i++ {
		ch := openID[i]
		isAlphaNum := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
		if !isAlphaNum && ch != '_' && ch != '-' && ch != '.' {
			return QQBotTarget{}, fmt.Errorf("QQ Bot target openid %q contains unsupported characters", openID)
		}
	}

	remark := strings.TrimSpace(target.Remark)
	if utf8.RuneCountInString(remark) > MaxQQBotTargetRemarkRunes {
		remark = string([]rune(remark)[:MaxQQBotTargetRemarkRunes])
	}

	return QQBotTarget{
		Type:    targetType,
		OpenID:  openID,
		Remark:  remark,
		Enabled: target.Enabled,
	}, nil
}

func ValidateQQBotTargets(targets []QQBotTarget) ([]QQBotTarget, error) {
	if len(targets) > MaxQQBotTargets {
		return nil, fmt.Errorf("QQ Bot targets cannot exceed %d entries", MaxQQBotTargets)
	}

	normalized := make([]QQBotTarget, 0, len(targets))
	seen := make(map[string]struct{}, len(targets))
	for _, item := range targets {
		clean, err := ValidateQQBotTarget(item)
		if err != nil {
			return nil, err
		}
		key := clean.Type + ":" + clean.OpenID
		if _, dup := seen[key]; dup {
			return nil, fmt.Errorf("duplicate QQ Bot target (%s: %s)", clean.Type, clean.OpenID)
		}
		seen[key] = struct{}{}
		normalized = append(normalized, clean)
	}
	return normalized, nil
}

func ValidateQQBotTargetsJSON(raw string) ([]QQBotTarget, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return []QQBotTarget{}, nil
	}

	var parsed []QQBotTarget
	if err := common.UnmarshalJsonStr(trimmed, &parsed); err != nil {
		return nil, fmt.Errorf("invalid QQ Bot targets JSON: %w", err)
	}
	return ValidateQQBotTargets(parsed)
}

func MarshalQQBotTargets(targets []QQBotTarget) (string, error) {
	normalized, err := ValidateQQBotTargets(targets)
	if err != nil {
		return "", err
	}
	data, err := common.Marshal(normalized)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func ValidateQQBotAPIBaseURL(raw string) error {
	return validateQQBotURL(raw, "API base URL", "https", "http")
}

func ValidateQQBotWSGatewayURL(raw string) error {
	return validateQQBotURL(raw, "WebSocket gateway URL", "wss", "ws")
}

func validateQQBotURL(raw string, label string, allowedSchemes ...string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid QQ Bot %s: %w", label, err)
	}
	schemeAllowed := false
	for _, scheme := range allowedSchemes {
		if strings.EqualFold(parsed.Scheme, scheme) {
			schemeAllowed = true
			break
		}
	}
	if !schemeAllowed {
		return fmt.Errorf("QQ Bot %s must use scheme %s", label, strings.Join(allowedSchemes, " or "))
	}
	if strings.TrimSpace(parsed.Host) == "" {
		return fmt.Errorf("QQ Bot %s must include a host", label)
	}
	if parsed.User != nil {
		return fmt.Errorf("QQ Bot %s must not embed credentials", label)
	}
	return nil
}
