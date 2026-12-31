package middleware

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActivityImageRateLimitIsolatesUsersBehindSameIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	redisServer, _ := useRateLimitMiniRedis(t)

	router := gin.New()
	setUser := func(c *gin.Context) {
		id, err := strconv.Atoi(c.GetHeader("X-Test-User"))
		require.NoError(t, err)
		c.Set("id", id)
	}
	router.GET("/api/activity/images/:id", setUser, ActivityImageRateLimit(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	send := func(userID int) int {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/activity/images/1", nil)
		req.RemoteAddr = "203.0.113.10:12345"
		req.Header.Set("X-Test-User", strconv.Itoa(userID))
		router.ServeHTTP(rec, req)
		return rec.Code
	}

	for i := 0; i < activityImageRateLimitNum; i++ {
		require.Equal(t, http.StatusOK, send(701), "user 701 request %d", i+1)
	}
	assert.Equal(t, http.StatusTooManyRequests, send(701))
	assert.Equal(t, http.StatusOK, send(702), "another user behind the same IP has an independent bucket")

	key := redisUserRateLimitKey("AI", 701)
	assert.Equal(t, 60*time.Second, redisServer.TTL(key))
}
