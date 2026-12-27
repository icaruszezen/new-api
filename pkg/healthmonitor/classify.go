package healthmonitor

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/relaykit/types"
)

const statusOriginConnectionTimedOut = 522

var (
	reUUID            = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	rePrefixedID      = regexp.MustCompile(`(?i)\b(?:req|chatcmpl|cmpl|resp|msg|run|call|trace|span|batch|file|ftjob|asst|thread|toolu|srvtoolu|gen)[_-][a-z0-9_-]{6,}\b`)
	reRequestIdClause = regexp.MustCompile(`(?i)\(\s*request\s*id\s*:\s*[^)]+\)`)
	reISOTimestamp    = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?\b`)
	reIPv4            = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}(?::\d{1,5})?\b`)
	reLongHex         = regexp.MustCompile(`(?i)\b(?:0x)?[0-9a-f]{12,}\b`)
	reLargeNumber     = regexp.MustCompile(`\b\d{5,}\b`)
	reWhitespace      = regexp.MustCompile(`\s+`)
)

// ShouldIgnoreErrorLog classifies client/business errors that should be excluded from effective
// health success rates (aligned with channelmonitor's ignore rules).
func ShouldIgnoreErrorLog(statusCode int, errorType string, errorCode string, content string) bool {
	if statusCode == http.StatusBadRequest || statusCode == statusOriginConnectionTimedOut {
		return true
	}
	if strings.HasPrefix(errorCode, "channel:") {
		return false
	}

	switch types.ErrorCode(errorCode) {
	case types.ErrorCodeInsufficientUserQuota,
		types.ErrorCodePreConsumeTokenQuotaFailed,
		types.ErrorCodeAccessDenied,
		types.ErrorCodeModelNotFound,
		types.ErrorCodePromptBlocked,
		types.ErrorCodeSensitiveWordsDetected,
		types.ErrorCodeViolationFeeGrokCSAM:
		return true
	}

	switch statusCode {
	case http.StatusUnauthorized, http.StatusNotFound, 499:
		return true
	}

	text := strings.ToLower(strings.Join([]string{
		errorCode,
		errorType,
		content,
	}, " "))
	return containsIgnoredErrorText(text)
}

func containsIgnoredErrorText(text string) bool {
	needles := []string{
		"context canceled",
		"context cancelled",
		"client cancelled",
		"client canceled",
		"unauthorized",
		"invalid api key",
		"invalid_api_key",
		"content policy",
		"content_policy",
		"safety policy",
		"moderation",
		"blocked keyword",
		"context window",
		"context length",
		"maximum prompt length",
		"group not allowed",
		"group_not_allowed",
		"does not support the requested model",
		"model not supported",
		"unsupported model",
		"run out of credits",
		"insufficient balance",
		"insufficient quota",
		"quota exceeded",
	}
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

// NormalizeErrorMessage strips dynamic identifiers (UUIDs, request IDs, timestamps, IPs, long numbers)
// so structurally identical errors collapse into one fingerprint.
func NormalizeErrorMessage(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = reRequestIdClause.ReplaceAllString(s, "")
	s = reUUID.ReplaceAllString(s, "<uuid>")
	s = rePrefixedID.ReplaceAllString(s, "<id>")
	s = reISOTimestamp.ReplaceAllString(s, "<ts>")
	s = reIPv4.ReplaceAllString(s, "<ip>")
	s = reLongHex.ReplaceAllString(s, "<hex>")
	s = reLargeNumber.ReplaceAllString(s, "<num>")
	s = reWhitespace.ReplaceAllString(strings.TrimSpace(s), " ")
	return truncateRunes(s, 220)
}

// BuildErrorFingerprint returns a deterministic 40-char hex hash for an error bucket row.
func BuildErrorFingerprint(statusCode int, errorType string, errorCode string, normalizedMsg string, isRetryError bool, isIgnored bool) string {
	payload := fmt.Sprintf("%d|%s|%s|%s|%t|%t",
		statusCode,
		strings.ToLower(strings.TrimSpace(errorType)),
		strings.ToLower(strings.TrimSpace(errorCode)),
		strings.ToLower(strings.TrimSpace(normalizedMsg)),
		isRetryError,
		isIgnored,
	)
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:20])
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes])
}
