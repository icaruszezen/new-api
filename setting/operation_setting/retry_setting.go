package operation_setting

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

const (
	RetryFailureStatusCodeOptionKey   = "retry_setting.failure_status_code"
	RetryFailureErrorMessageOptionKey = "retry_setting.failure_error_message"
	RetryRealErrorGroupsOptionKey     = "retry_setting.real_error_groups"

	DefaultRetryFailureStatusCode   = http.StatusServiceUnavailable
	MinRetryFailureStatusCode       = 400
	MaxRetryFailureStatusCode       = 599
	DefaultRetryFailureErrorMessage = "Service temporarily unavailable, please try again later."
)

type RetrySetting struct {
	FailureStatusCode   int      `json:"failure_status_code"`
	FailureErrorMessage string   `json:"failure_error_message"`
	RealErrorGroups     []string `json:"real_error_groups"`
}

type retryFailureSnapshot struct {
	statusCode      int
	errorMessage    string
	realErrorGroups map[string]struct{}
}

var retrySetting = RetrySetting{
	FailureStatusCode:   DefaultRetryFailureStatusCode,
	FailureErrorMessage: DefaultRetryFailureErrorMessage,
	RealErrorGroups:     []string{},
}

var currentRetrySnapshot atomic.Pointer[retryFailureSnapshot]

func init() {
	config.GlobalConfig.Register("retry_setting", &retrySetting)
	RebuildRetrySettingSnapshot()
}

func RebuildRetrySettingSnapshot() {
	statusCode := retrySetting.FailureStatusCode
	if statusCode < MinRetryFailureStatusCode || statusCode > MaxRetryFailureStatusCode {
		statusCode = DefaultRetryFailureStatusCode
	}

	errorMessage := strings.TrimSpace(retrySetting.FailureErrorMessage)
	if errorMessage == "" {
		errorMessage = DefaultRetryFailureErrorMessage
	}

	groups := make(map[string]struct{}, len(retrySetting.RealErrorGroups))
	for _, group := range retrySetting.RealErrorGroups {
		trimmed := strings.TrimSpace(group)
		if trimmed != "" {
			groups[trimmed] = struct{}{}
		}
	}

	currentRetrySnapshot.Store(&retryFailureSnapshot{
		statusCode:      statusCode,
		errorMessage:    errorMessage,
		realErrorGroups: groups,
	})
}

func GetRetryFailureErrorConfig() (int, string) {
	snap := currentRetrySnapshot.Load()
	if snap == nil {
		return DefaultRetryFailureStatusCode, DefaultRetryFailureErrorMessage
	}
	return snap.statusCode, snap.errorMessage
}

func ShouldReturnRealErrorOnRetryFailure(tokenGroup, usingGroup string) bool {
	snap := currentRetrySnapshot.Load()
	if snap == nil || len(snap.realErrorGroups) == 0 {
		return false
	}

	trimmedUsing := strings.TrimSpace(usingGroup)
	trimmedToken := strings.TrimSpace(tokenGroup)

	if trimmedUsing != "" {
		if _, ok := snap.realErrorGroups[trimmedUsing]; ok {
			return true
		}
	}
	if trimmedToken == "auto" {
		if _, ok := snap.realErrorGroups["auto"]; ok {
			return true
		}
	}
	if trimmedUsing == "" && trimmedToken != "" {
		if _, ok := snap.realErrorGroups[trimmedToken]; ok {
			return true
		}
	}
	return false
}

func ValidateRetryFailureStatusCode(value string) error {
	code, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || code < MinRetryFailureStatusCode || code > MaxRetryFailureStatusCode {
		return fmt.Errorf("retry failure status code must be between %d and %d", MinRetryFailureStatusCode, MaxRetryFailureStatusCode)
	}
	return nil
}

func ValidateRetryRealErrorGroupsJSON(value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	var groups []string
	if err := common.UnmarshalJsonStr(trimmed, &groups); err != nil {
		return fmt.Errorf("invalid retry real error groups JSON: %w", err)
	}
	return nil
}

func SetRetrySettingForTest(statusCode int, errorMessage string, realErrorGroups []string) func() {
	common.OptionMapRWMutex.Lock()
	prev := RetrySetting{
		FailureStatusCode:   retrySetting.FailureStatusCode,
		FailureErrorMessage: retrySetting.FailureErrorMessage,
		RealErrorGroups:     append([]string{}, retrySetting.RealErrorGroups...),
	}
	retrySetting.FailureStatusCode = statusCode
	retrySetting.FailureErrorMessage = errorMessage
	if realErrorGroups == nil {
		retrySetting.RealErrorGroups = []string{}
	} else {
		retrySetting.RealErrorGroups = append([]string{}, realErrorGroups...)
	}
	RebuildRetrySettingSnapshot()
	common.OptionMapRWMutex.Unlock()

	return func() {
		common.OptionMapRWMutex.Lock()
		retrySetting = prev
		RebuildRetrySettingSnapshot()
		common.OptionMapRWMutex.Unlock()
	}
}
