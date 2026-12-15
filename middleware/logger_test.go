package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetUpLoggerMasksQueryCredentials(t *testing.T) {
	common.LogWriterMu.Lock()
	previousMode, previousWriter := gin.Mode(), gin.DefaultWriter
	common.LogWriterMu.Unlock()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() {
		gin.SetMode(previousMode)
		common.LogWriterMu.Lock()
		gin.DefaultWriter = previousWriter
		common.LogWriterMu.Unlock()
	})

	for _, tc := range []struct{ target, loggedPath string }{
		{"/v1/models?%6bey=first&key=second&API-Key=third&session_token=fourth&alt=sse",
			"/v1/models?API-Key=%2A%2A%2Amasked%2A%2A%2A&alt=sse&key=%2A%2A%2Amasked%2A%2A%2A&session_token=%2A%2A%2Amasked%2A%2A%2A"},
		{"/v1/models%23test%25?key=#secret&alt=#sse",
			"/v1/models%23test%25?alt=%23sse&key=%2A%2A%2Amasked%2A%2A%2A"},
		{"//v1%2Fmodels?key=secret", "//v1%2Fmodels?key=%2A%2A%2Amasked%2A%2A%2A"},
		{"/v1/models?key=bad%ZZ&%ZZ=bad&token=bad;other=true&alt=sse", "/v1/models?alt=sse"},
		{"/v1/models?key=bad%ZZ", "/v1/models?"},
		{"/v1/models?alt=sse&api-version=2024-02-01", "/v1/models?alt=sse&api-version=2024-02-01"},
		{"/api/verification?turnstile=private-code", "/api/verification?turnstile=%2A%2A%2Amasked%2A%2A%2A"},
		{"/v1/models", "/v1/models"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			var output bytes.Buffer
			common.LogWriterMu.Lock()
			gin.DefaultWriter = &output
			common.LogWriterMu.Unlock()
			router := gin.New()
			SetUpLogger(router)
			request := httptest.NewRequest(http.MethodGet, tc.target, nil)
			originalURL := *request.URL
			router.NoRoute(func(c *gin.Context) {
				assert.Equal(t, originalURL, *c.Request.URL)
				assert.Equal(t, tc.target, c.Request.RequestURI)
				c.Status(http.StatusUnauthorized)
			})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			require.Equal(t, http.StatusUnauthorized, response.Code)
			_, loggedPath, found := strings.Cut(strings.TrimSuffix(output.String(), "\n"), "GET ")
			require.True(t, found)
			assert.Equal(t, tc.loggedPath, loggedPath)
			assert.Equal(t, originalURL, *request.URL)
			assert.Equal(t, tc.target, request.RequestURI)
		})
	}
}

// Task adapters rewrite c.Request.URL.Path for routing; the access log keeps
// the path the client called while still masking its query credentials.
func TestSetUpLoggerKeepsClientPathWhenRouteRewritesIt(t *testing.T) {
	common.LogWriterMu.Lock()
	previousMode, previousWriter := gin.Mode(), gin.DefaultWriter
	common.LogWriterMu.Unlock()
	gin.SetMode(gin.TestMode)
	var output bytes.Buffer
	common.LogWriterMu.Lock()
	gin.DefaultWriter = &output
	common.LogWriterMu.Unlock()
	t.Cleanup(func() {
		gin.SetMode(previousMode)
		common.LogWriterMu.Lock()
		gin.DefaultWriter = previousWriter
		common.LogWriterMu.Unlock()
	})

	router := gin.New()
	SetUpLogger(router)
	router.NoRoute(func(c *gin.Context) {
		c.Request.URL.Path = "/v1/video/generations"
		c.Status(http.StatusUnauthorized)
	})
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/jimeng/?Action=CVSync2AsyncSubmitTask&key=secret", nil))

	_, loggedPath, found := strings.Cut(strings.TrimSuffix(output.String(), "\n"), "POST ")
	require.True(t, found)
	assert.Equal(t, "/jimeng/?Action=CVSync2AsyncSubmitTask&key=%2A%2A%2Amasked%2A%2A%2A", loggedPath)
}

// OAuth callbacks carry one-time authorization codes and state in the query
// string; the access log must drop them while the handler still sees them.
func TestSetUpLoggerRedactsOAuthCallbackQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var output bytes.Buffer
	common.LogWriterMu.Lock()
	previousWriter := gin.DefaultWriter
	gin.DefaultWriter = &output
	common.LogWriterMu.Unlock()
	t.Cleanup(func() {
		common.LogWriterMu.Lock()
		gin.DefaultWriter = previousWriter
		common.LogWriterMu.Unlock()
	})

	engine := gin.New()
	SetUpLogger(engine)
	var handlerCode string
	engine.GET("/api/oauth/:provider", func(c *gin.Context) {
		handlerCode = c.Query("code")
		c.Status(http.StatusOK)
	})
	engine.GET("/api/status", func(c *gin.Context) { c.Status(http.StatusOK) })

	tests := []struct {
		name       string
		target     string
		wantLogged string
		forbidden  string
	}{
		{name: "oauth callback", target: "/api/oauth/github?code=secret-code&state=secret-state", wantLogged: " /api/oauth/github\n", forbidden: "secret"},
		{name: "other routes keep query", target: "/api/status?verbose=1", wantLogged: " /api/status?verbose=1\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output.Reset()
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, tt.target, nil))

			require.Equal(t, http.StatusOK, recorder.Code)
			logged := output.String()
			assert.Contains(t, logged, tt.wantLogged)
			if tt.forbidden != "" {
				assert.NotContains(t, logged, tt.forbidden)
			}
		})
	}
	assert.Equal(t, "secret-code", handlerCode)
}
