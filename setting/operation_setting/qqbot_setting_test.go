package operation_setting

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateQQBotTargetsJSON(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		wantCount int
		wantErr   string
	}{
		{
			name:      "empty string returns empty slice",
			raw:       "",
			wantCount: 0,
		},
		{
			name:      "null returns empty slice",
			raw:       "null",
			wantCount: 0,
		},
		{
			name:      "valid c2c and group targets",
			raw:       `[{"type":"C2C","openid":"USER_OPENID_1","remark":"On-call","enabled":true},{"type":"group","openid":"GROUP-OPENID.2","remark":"Support Group","enabled":false}]`,
			wantCount: 2,
		},
		{
			name:    "rejects guild channel target type",
			raw:     `[{"type":"channel","openid":"12345","enabled":true}]`,
			wantErr: "invalid QQ Bot target type",
		},
		{
			name:    "rejects empty openid",
			raw:     `[{"type":"c2c","openid":"   ","enabled":true}]`,
			wantErr: "openid is required",
		},
		{
			name:    "rejects path injection characters in openid",
			raw:     `[{"type":"c2c","openid":"abc/../def","enabled":true}]`,
			wantErr: "unsupported characters",
		},
		{
			name:    "rejects query characters in openid",
			raw:     `[{"type":"group","openid":"abc?x=1","enabled":true}]`,
			wantErr: "unsupported characters",
		},
		{
			name:    "rejects duplicate type and openid",
			raw:     `[{"type":"c2c","openid":"SAME_ID","enabled":true},{"type":"c2c","openid":"SAME_ID","enabled":false}]`,
			wantErr: "duplicate QQ Bot target",
		},
		{
			name:    "allows same openid across different target types",
			raw:     `[{"type":"c2c","openid":"SHARED_ID","enabled":true},{"type":"group","openid":"SHARED_ID","enabled":true}]`,
			wantCount: 2,
		},
		{
			name:    "rejects invalid JSON",
			raw:     `{not-json`,
			wantErr: "invalid QQ Bot targets JSON",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			targets, err := ValidateQQBotTargetsJSON(tt.raw)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Len(t, targets, tt.wantCount)
			for _, item := range targets {
				assert.Equal(t, strings.ToLower(item.Type), item.Type)
			}
		})
	}
}

func TestValidateQQBotTargetsLimit(t *testing.T) {
	targets := make([]QQBotTarget, 0, MaxQQBotTargets+1)
	for i := 0; i <= MaxQQBotTargets; i++ {
		targets = append(targets, QQBotTarget{
			Type:    QQBotTargetTypeC2C,
			OpenID:  "openid_" + string(rune('a'+i%26)) + "_" + strings.Repeat("x", i%5+1),
			Enabled: true,
		})
	}
	_, err := ValidateQQBotTargets(targets)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot exceed")
}

func TestValidateQQBotURLs(t *testing.T) {
	t.Run("api base url", func(t *testing.T) {
		require.NoError(t, ValidateQQBotAPIBaseURL(""))
		require.NoError(t, ValidateQQBotAPIBaseURL("https://api.bot.qq.com"))
		require.NoError(t, ValidateQQBotAPIBaseURL("http://127.0.0.1:8080/proxy"))
		require.Error(t, ValidateQQBotAPIBaseURL("wss://api.bot.qq.com"))
		require.Error(t, ValidateQQBotAPIBaseURL("https://user:pass@api.bot.qq.com"))
		require.Error(t, ValidateQQBotAPIBaseURL("https://"))
	})

	t.Run("ws gateway url", func(t *testing.T) {
		require.NoError(t, ValidateQQBotWSGatewayURL(""))
		require.NoError(t, ValidateQQBotWSGatewayURL("wss://api.bot.qq.com/websocket/"))
		require.NoError(t, ValidateQQBotWSGatewayURL("ws://127.0.0.1:9000/ws"))
		require.Error(t, ValidateQQBotWSGatewayURL("https://api.bot.qq.com/websocket"))
		require.Error(t, ValidateQQBotWSGatewayURL("wss://user:pass@api.bot.qq.com/websocket"))
	})
}

func TestQQBotSnapshotEndpointsAndFingerprint(t *testing.T) {
	prod := &QQBotSettingSnapshot{Enabled: true, AppID: "1001", AppSecret: "sec"}
	assert.Equal(t, DefaultQQBotProdAPIBaseURL, prod.EffectiveAPIBaseURL())
	assert.Equal(t, DefaultQQBotProdAPIBaseURL+DefaultQQBotTokenPath, prod.EffectiveTokenURL())

	sandbox := &QQBotSettingSnapshot{Enabled: true, AppID: "1001", AppSecret: "sec", Sandbox: true}
	assert.Equal(t, DefaultQQBotSandboxBaseURL, sandbox.EffectiveAPIBaseURL())
	assert.Equal(t, DefaultQQBotProdAPIBaseURL+DefaultQQBotTokenPath, sandbox.EffectiveTokenURL())
	assert.NotEqual(t, prod.ConnectionFingerprint(), sandbox.ConnectionFingerprint())

	proxy := &QQBotSettingSnapshot{Enabled: true, AppID: "1001", AppSecret: "sec", APIBaseURL: "http://127.0.0.1:9999"}
	assert.Equal(t, "http://127.0.0.1:9999", proxy.EffectiveAPIBaseURL())
	assert.Equal(t, "http://127.0.0.1:9999"+DefaultQQBotTokenPath, proxy.EffectiveTokenURL())

	// Toggling ticket notification options should not alter the WS connection fingerprint.
	prodWithReply := *prod
	prodWithReply.NotifyUserReply = true
	prodWithReply.IncludeTicketURL = true
	assert.Equal(t, prod.ConnectionFingerprint(), prodWithReply.ConnectionFingerprint())
}
