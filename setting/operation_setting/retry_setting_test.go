package operation_setting

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRetryFailureErrorConfigDefaultsAndFallbacks(t *testing.T) {
	restore := SetRetrySettingForTest(DefaultRetryFailureStatusCode, DefaultRetryFailureErrorMessage, nil)
	t.Cleanup(restore)

	statusCode, message := GetRetryFailureErrorConfig()
	assert.Equal(t, 503, statusCode)
	assert.Equal(t, "Service temporarily unavailable, please try again later.", message)

	cases := []struct {
		name           string
		statusCode     int
		message        string
		wantStatusCode int
		wantMessage    string
	}{
		{
			name:           "custom valid status and message",
			statusCode:     429,
			message:        "Upstream busy, please retry shortly.",
			wantStatusCode: 429,
			wantMessage:    "Upstream busy, please retry shortly.",
		},
		{
			name:           "empty message falls back to default",
			statusCode:     502,
			message:        "   ",
			wantStatusCode: 502,
			wantMessage:    DefaultRetryFailureErrorMessage,
		},
		{
			name:           "out of range low status falls back to 503",
			statusCode:     200,
			message:        "custom",
			wantStatusCode: DefaultRetryFailureStatusCode,
			wantMessage:    "custom",
		},
		{
			name:           "out of range high status falls back to 503",
			statusCode:     600,
			message:        "custom",
			wantStatusCode: DefaultRetryFailureStatusCode,
			wantMessage:    "custom",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := SetRetrySettingForTest(tc.statusCode, tc.message, nil)
			t.Cleanup(r)

			gotCode, gotMsg := GetRetryFailureErrorConfig()
			assert.Equal(t, tc.wantStatusCode, gotCode)
			assert.Equal(t, tc.wantMessage, gotMsg)
		})
	}
}

func TestShouldReturnRealErrorOnRetryFailure(t *testing.T) {
	cases := []struct {
		name       string
		configured []string
		tokenGroup string
		usingGroup string
		want       bool
	}{
		{
			name:       "empty configured groups never returns real error",
			configured: nil,
			tokenGroup: "vip",
			usingGroup: "vip",
			want:       false,
		},
		{
			name:       "regular group matches using group",
			configured: []string{"vip", "internal"},
			tokenGroup: "vip",
			usingGroup: "vip",
			want:       true,
		},
		{
			name:       "regular group not in list returns false",
			configured: []string{"vip"},
			tokenGroup: "default",
			usingGroup: "default",
			want:       false,
		},
		{
			name:       "auto token matches auto entry directly",
			configured: []string{"auto"},
			tokenGroup: "auto",
			usingGroup: "default",
			want:       true,
		},
		{
			name:       "auto token matches final resolved sub-group",
			configured: []string{"svip"},
			tokenGroup: "auto",
			usingGroup: "svip",
			want:       true,
		},
		{
			name:       "auto token without matching auto or sub-group returns false",
			configured: []string{"svip"},
			tokenGroup: "auto",
			usingGroup: "vip",
			want:       false,
		},
		{
			name:       "empty using group falls back to token group",
			configured: []string{"vip"},
			tokenGroup: "vip",
			usingGroup: "",
			want:       true,
		},
		{
			name:       "whitespace around configured and request groups is trimmed",
			configured: []string{" vip "},
			tokenGroup: " vip ",
			usingGroup: " vip ",
			want:       true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			restore := SetRetrySettingForTest(DefaultRetryFailureStatusCode, DefaultRetryFailureErrorMessage, tc.configured)
			t.Cleanup(restore)

			assert.Equal(t, tc.want, ShouldReturnRealErrorOnRetryFailure(tc.tokenGroup, tc.usingGroup))
		})
	}
}

func TestValidateRetrySettingOptions(t *testing.T) {
	statusCases := []struct {
		value   string
		wantErr bool
	}{
		{value: "400", wantErr: false},
		{value: "503", wantErr: false},
		{value: "599", wantErr: false},
		{value: " 429 ", wantErr: false},
		{value: "399", wantErr: true},
		{value: "600", wantErr: true},
		{value: "abc", wantErr: true},
		{value: "", wantErr: true},
	}
	for _, tc := range statusCases {
		err := ValidateRetryFailureStatusCode(tc.value)
		if tc.wantErr {
			require.Error(t, err, "value=%q", tc.value)
		} else {
			require.NoError(t, err, "value=%q", tc.value)
		}
	}

	groupCases := []struct {
		value   string
		wantErr bool
	}{
		{value: "", wantErr: false},
		{value: "[]", wantErr: false},
		{value: `["vip","auto"]`, wantErr: false},
		{value: `{"vip":true}`, wantErr: true},
		{value: `[123]`, wantErr: true},
		{value: `not-json`, wantErr: true},
	}
	for _, tc := range groupCases {
		err := ValidateRetryRealErrorGroupsJSON(tc.value)
		if tc.wantErr {
			require.Error(t, err, "value=%q", tc.value)
		} else {
			require.NoError(t, err, "value=%q", tc.value)
		}
	}
}
