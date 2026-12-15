package helper

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type errResponseWriter struct {
	gin.ResponseWriter
	err error
}

func (w *errResponseWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func (w *errResponseWriter) WriteString(string) (int, error) {
	return 0, w.err
}

func TestStreamErrorDataFormats(t *testing.T) {
	apiErr := types.NewOpenAIError(errors.New("upstream failed"), types.ErrorCodeBadResponse, http.StatusBadGateway)

	tests := []struct {
		name           string
		format         types.RelayFormat
		wantContains   []string
		wantNotContain []string
	}{
		{
			name:         "openai chat emits error data and done",
			format:       types.RelayFormatOpenAI,
			wantContains: []string{`data: {"error":`, `"message":"upstream failed"`, "data: [DONE]\n\n"},
		},
		{
			name:           "claude emits event error without done",
			format:         types.RelayFormatClaude,
			wantContains:   []string{"event: error\n", `data: {"type":"error","error":`, `"message":"upstream failed"`},
			wantNotContain: []string{"[DONE]"},
		},
		{
			name:           "openai responses emits event error without done",
			format:         types.RelayFormatOpenAIResponses,
			wantContains:   []string{"event: error\n", `"type":"error"`, `"error":{`, `"message":"upstream failed"`},
			wantNotContain: []string{"[DONE]"},
		},
		{
			name:           "gemini emits error data without done",
			format:         types.RelayFormatGemini,
			wantContains:   []string{`data: {"error":`, `"message":"upstream failed"`},
			wantNotContain: []string{"[DONE]", "event: error"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

			StreamErrorData(c, tc.format, apiErr)

			body := rec.Body.String()
			for _, sub := range tc.wantContains {
				assert.Contains(t, body, sub)
			}
			for _, sub := range tc.wantNotContain {
				assert.NotContains(t, body, sub)
			}
		})
	}
}

func TestStringDataAndClaudeDataPropagateWriteErrors(t *testing.T) {
	writeErr := errors.New("connection reset by peer")

	t.Run("StringData returns write error", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		c.Writer = &errResponseWriter{ResponseWriter: c.Writer, err: writeErr}

		err := StringData(c, `{"ok":true}`)
		require.ErrorIs(t, err, writeErr)
	})

	t.Run("ClaudeData returns write error", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		c.Writer = &errResponseWriter{ResponseWriter: c.Writer, err: writeErr}

		err := ClaudeData(c, dto.ClaudeResponse{Type: "ping"})
		require.ErrorIs(t, err, writeErr)
	})
}
