package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	relaytypes "github.com/QuantumNous/new-api/relaykit/types"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFormatUserLogsStripsQuotaSaturation verifies the admin-only quota
// saturation marker (nested under other.admin_info) is removed for non-admin
// log views, since formatUserLogs strips the whole admin_info object.
func TestFormatUserLogsStripsQuotaSaturation(t *testing.T) {
	other := common.MapToJsonStr(map[string]interface{}{
		"model_price": 0.004,
		"admin_info": map[string]interface{}{
			"quota_saturation": map[string]interface{}{
				"op":      "QuotaFromDecimal",
				"kind":    "overflow",
				"clamped": common.MaxQuota,
			},
		},
	})
	logs := []*Log{{Other: other}}

	formatUserLogs(logs, 0)

	parsed, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	_, hasAdminInfo := parsed["admin_info"]
	require.False(t, hasAdminInfo, "admin_info (and nested quota_saturation) must be stripped for non-admin views")
	// Non-admin billing fields remain visible.
	require.Contains(t, parsed, "model_price")
}

func TestUserConsumeLogHidesStoredStreamConnectionErrors(t *testing.T) {
	logs := []*Log{{Type: LogTypeConsume, Other: `{"stream_status":{"status":"error","end_reason":"scanner_error","end_error":"read tcp backend.test:8080: i/o timeout","errors":["dial tcp backend.test:8080: i/o timeout","Overloaded"]}}`}}
	formatUserLogs(logs, 0)
	assert.JSONEq(t, `{"stream_status":{"status":"error","end_reason":"scanner_error","end_error":"Network connection failed or server not responding","errors":["Network connection failed or server not responding","Overloaded"]}}`, logs[0].Other)
}

func TestFormatUserLogsStripsLegacyPrivilegedFields(t *testing.T) {
	other := common.MapToJsonStr(map[string]interface{}{
		"request_path":  "/v1/chat/completions",
		"channel_id":    202,
		"channel_name":  "legacy-secret-channel",
		"channel_type":  1,
		"reject_reason": "legacy-policy-rejection",
		"admin_info": map[string]interface{}{
			"existing_admin_field": "preserved",
		},
		"audit_info": map[string]interface{}{
			"method": "POST",
		},
	})
	logs := []*Log{{
		Id:          99,
		ChannelId:   77,
		ChannelName: "resolved-secret-channel",
		Other:       other,
	}}

	formatUserLogs(logs, 10)

	assert.Equal(t, 11, logs[0].Id)
	assert.Equal(t, 77, logs[0].ChannelId)
	assert.Empty(t, logs[0].ChannelName)
	parsed, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	assert.Equal(t, "/v1/chat/completions", parsed["request_path"])
	for _, key := range []string{
		"channel_id",
		"channel_name",
		"channel_type",
		"reject_reason",
		"admin_info",
		"audit_info",
	} {
		assert.NotContains(t, parsed, key)
	}
}

func TestFormatErrorLogPreservesAdminServiceUnavailableMessage(t *testing.T) {
	const customContent = "status_code=502, Upstream unavailable (dial tcp timeout), please retry shortly."
	serviceUnavailableOther := common.MapToJsonStr(map[string]interface{}{
		"error_type":  string(relaytypes.ErrorTypeServiceUnavailable),
		"error_code":  string(relaytypes.ErrorCodeServiceUnavailable),
		"status_code": 502,
		"admin_info": map[string]interface{}{
			"real_error": "dial tcp 10.0.0.1:8080: i/o timeout",
		},
	})

	adminLog := &Log{
		Type:    LogTypeError,
		Content: customContent,
		Other:   serviceUnavailableOther,
	}
	formatLogErrorFields(adminLog)
	assert.Equal(t, customContent, adminLog.Content, "admin-configured service_unavailable message must not be overwritten by PublicErrorText")

	userLogs := []*Log{{
		Type:    LogTypeError,
		Content: customContent,
		Other:   serviceUnavailableOther,
	}}
	formatUserLogs(userLogs, 0)
	assert.Equal(t, customContent, userLogs[0].Content, "user view must preserve admin-configured service_unavailable message")
	userOther, err := common.StrToMap(userLogs[0].Other)
	require.NoError(t, err)
	assert.NotContains(t, userOther, "admin_info", "admin_info must still be stripped for users")

	// Ordinary upstream error logs and retry logs must still redact network diagnostics.
	for _, logType := range []int{LogTypeError, LogTypeRetry} {
		upstreamLog := &Log{
			Type:    logType,
			Content: "status_code=502, dial tcp 10.0.0.1:8080: i/o timeout",
			Other: common.MapToJsonStr(map[string]interface{}{
				"error_type": string(relaytypes.ErrorTypeUpstreamError),
				"error_code": string(relaytypes.ErrorCodeBadResponseStatusCode),
			}),
		}
		formatLogErrorFields(upstreamLog)
		assert.Equal(t, "Network connection failed or server not responding", upstreamLog.Content)
	}
}
