package middleware

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func useRateLimitMiniRedis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()

	previousRedisEnabled := common.RedisEnabled
	previousRedisClient := common.RDB
	redisServer := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	require.NoError(t, redisClient.Ping(context.Background()).Err())

	common.RedisEnabled = true
	common.RDB = redisClient
	t.Cleanup(func() {
		_ = redisClient.Close()
		common.RedisEnabled = previousRedisEnabled
		common.RDB = previousRedisClient
	})

	return redisServer, redisClient
}

func performRateLimitRequest(router http.Handler, path string, remoteAddr string) *httptest.ResponseRecorder {
	return performRateLimitRequestWithAuth(router, path, remoteAddr, "")
}

func performRateLimitRequestWithAuth(router http.Handler, path string, remoteAddr string, token string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.RemoteAddr = remoteAddr
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	router.ServeHTTP(recorder, request)
	return recorder
}

func restoreChannelMonitoringStatusRateLimit(t *testing.T) {
	t.Helper()
	previousEnable := common.ChannelMonitoringStatusRateLimitEnable
	previousGuestNum := common.ChannelMonitoringStatusRateLimitNum
	previousUserNum := common.ChannelMonitoringStatusUserRateLimitNum
	previousDuration := common.ChannelMonitoringStatusRateLimitDuration
	t.Cleanup(func() {
		common.ChannelMonitoringStatusRateLimitEnable = previousEnable
		common.ChannelMonitoringStatusRateLimitNum = previousGuestNum
		common.ChannelMonitoringStatusUserRateLimitNum = previousUserNum
		common.ChannelMonitoringStatusRateLimitDuration = previousDuration
	})
}

func TestRedisIPRateLimiterThresholdTTLAndNamespace(t *testing.T) {
	gin.SetMode(gin.TestMode)
	redisServer, _ := useRateLimitMiniRedis(t)

	router := gin.New()
	require.NoError(t, router.SetTrustedProxies(nil))
	router.GET("/limited", rateLimitFactory(2, 37, "TEST"), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	remoteAddr := "192.0.2.10:12345"
	legacyKey := "rateLimit:TEST192.0.2.10"
	_, err := redisServer.Push(legacyKey, "legacy-list-entry")
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/limited", remoteAddr).Code)
	assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/limited", remoteAddr).Code)
	limitedResponse := performRateLimitRequest(router, "/limited", remoteAddr)
	assert.Equal(t, http.StatusTooManyRequests, limitedResponse.Code)
	assert.Equal(t, "37", limitedResponse.Header().Get("Retry-After"))

	key := redisIPRateLimitKey("TEST", "192.0.2.10")
	count, err := redisServer.Get(key)
	require.NoError(t, err)
	assert.Equal(t, "3", count)
	assert.Equal(t, 37*time.Second, redisServer.TTL(key))
	assert.True(t, redisServer.Exists(legacyKey), "the v2 counter must not touch an old list key")
}

func TestRedisUserRateLimiterUsesSharedFixedWindow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	redisServer, _ := useRateLimitMiniRedis(t)

	router := gin.New()
	router.GET(
		"/limited",
		func(c *gin.Context) { c.Set("id", 42) },
		userRateLimitFactory(1, 23, "USER"),
		func(c *gin.Context) { c.Status(http.StatusNoContent) },
	)

	assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/limited", "192.0.2.20:12345").Code)
	assert.Equal(t, http.StatusTooManyRequests, performRateLimitRequest(router, "/limited", "198.51.100.20:12345").Code)

	key := redisUserRateLimitKey("USER", 42)
	assert.True(t, redisServer.Exists(key))
	assert.Equal(t, 23*time.Second, redisServer.TTL(key))
}

func TestRedisEmailVerificationRateLimiterPreservesResponseAndTTL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	redisServer, _ := useRateLimitMiniRedis(t)

	router := gin.New()
	require.NoError(t, router.SetTrustedProxies(nil))
	router.GET("/verify", EmailVerificationRateLimit(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	remoteAddr := "192.0.2.30:12345"
	assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/verify", remoteAddr).Code)
	assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/verify", remoteAddr).Code)
	response := performRateLimitRequest(router, "/verify", remoteAddr)
	assert.Equal(t, http.StatusTooManyRequests, response.Code)
	assert.JSONEq(t, `{"success":false,"message":"发送过于频繁，请等待 30 秒后再试"}`, response.Body.String())

	key := redisIPRateLimitKey(EmailVerificationRateLimitMark, "192.0.2.30")
	assert.True(t, redisServer.Exists(key))
	assert.Equal(t, time.Duration(EmailVerificationDuration)*time.Second, redisServer.TTL(key))
}

func TestRedisFixedWindowIsAtomicUnderConcurrency(t *testing.T) {
	redisServer, _ := useRateLimitMiniRedis(t)
	const (
		requestCount = 20
		maximumCount = 7
		duration     = int64(41)
	)
	key := redisIPRateLimitKey("CONCURRENT", "192.0.2.40")

	var allowedCount atomic.Int64
	errorsFound := make(chan error, requestCount)
	var waitGroup sync.WaitGroup
	waitGroup.Add(requestCount)
	for range requestCount {
		go func() {
			defer waitGroup.Done()
			allowed, _, _, err := redisFixedWindowTake(context.Background(), key, maximumCount, duration)
			if err != nil {
				errorsFound <- err
				return
			}
			if allowed {
				allowedCount.Add(1)
			}
		}()
	}
	waitGroup.Wait()
	close(errorsFound)
	for err := range errorsFound {
		require.NoError(t, err)
	}

	assert.Equal(t, int64(maximumCount), allowedCount.Load())
	count, err := redisServer.Get(key)
	require.NoError(t, err)
	assert.Equal(t, "20", count)
	assert.Equal(t, time.Duration(duration)*time.Second, redisServer.TTL(key))
}

func TestRedisFixedWindowResetsAtBoundary(t *testing.T) {
	redisServer, _ := useRateLimitMiniRedis(t)
	const duration = int64(10)
	key := redisIPRateLimitKey("BOUNDARY", "192.0.2.50")

	for range 2 {
		allowed, _, _, err := redisFixedWindowTake(context.Background(), key, 2, duration)
		require.NoError(t, err)
		assert.True(t, allowed)
	}
	allowed, _, _, err := redisFixedWindowTake(context.Background(), key, 2, duration)
	require.NoError(t, err)
	assert.False(t, allowed)

	// This reset is intentional fixed-window behavior. A client can consume one
	// full allowance immediately before and another immediately after a boundary.
	redisServer.FastForward(time.Duration(duration) * time.Second)
	for range 2 {
		allowed, _, _, err = redisFixedWindowTake(context.Background(), key, 2, duration)
		require.NoError(t, err)
		assert.True(t, allowed)
	}
}

func TestRedisFixedWindowRepairsCounterWithoutTTL(t *testing.T) {
	redisServer, _ := useRateLimitMiniRedis(t)
	const duration = int64(29)
	key := redisIPRateLimitKey("MISSING-TTL", "192.0.2.51")
	redisServer.Set(key, "5")

	allowed, count, ttl, err := redisFixedWindowTake(context.Background(), key, 3, duration)
	require.NoError(t, err)
	assert.False(t, allowed)
	assert.Equal(t, int64(6), count)
	assert.Equal(t, duration, ttl)
	assert.Equal(t, time.Duration(duration)*time.Second, redisServer.TTL(key))

	redisServer.FastForward(time.Duration(duration) * time.Second)
	assert.False(t, redisServer.Exists(key), "a recovered counter must not remain permanently rate-limited")
}

func TestChannelMonitoringStatusRateLimitUsesIsolatedBucket(t *testing.T) {
	gin.SetMode(gin.TestMode)
	redisServer, _ := useRateLimitMiniRedis(t)

	previousCriticalEnable := common.CriticalRateLimitEnable
	previousCriticalNum := common.CriticalRateLimitNum
	previousCriticalDuration := common.CriticalRateLimitDuration
	restoreChannelMonitoringStatusRateLimit(t)
	common.CriticalRateLimitEnable = true
	common.CriticalRateLimitNum = 1
	common.CriticalRateLimitDuration = 45
	common.ChannelMonitoringStatusRateLimitEnable = true
	common.ChannelMonitoringStatusRateLimitNum = 1
	common.ChannelMonitoringStatusRateLimitDuration = 29
	t.Cleanup(func() {
		common.CriticalRateLimitEnable = previousCriticalEnable
		common.CriticalRateLimitNum = previousCriticalNum
		common.CriticalRateLimitDuration = previousCriticalDuration
	})

	router := gin.New()
	require.NoError(t, router.SetTrustedProxies(nil))
	router.GET("/critical", CriticalRateLimit(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	router.GET("/monitor", ChannelMonitoringStatusRateLimit(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	remoteAddr := "192.0.2.70:12345"
	assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/critical", remoteAddr).Code)
	assert.Equal(t, http.StatusTooManyRequests, performRateLimitRequest(router, "/critical", remoteAddr).Code)

	monitorOK := performRateLimitRequest(router, "/monitor", remoteAddr)
	assert.Equal(t, http.StatusNoContent, monitorOK.Code, "exhausting CT must not starve the CM status poll")

	monitorLimited := performRateLimitRequest(router, "/monitor", remoteAddr)
	assert.Equal(t, http.StatusTooManyRequests, monitorLimited.Code)
	assert.Equal(t, "29", monitorLimited.Header().Get("Retry-After"))

	assert.True(t, redisServer.Exists(redisIPRateLimitKey("CT", "192.0.2.70")))
	assert.True(t, redisServer.Exists(redisIPRateLimitKey(channelMonitoringStatusRateLimitMark, "192.0.2.70")))
}

func TestChannelMonitoringStatusRateLimitSplitsGuestAndUserBuckets(t *testing.T) {
	setupDashboardAuthMiddlewareTest(t)
	gin.SetMode(gin.TestMode)
	redisServer, _ := useRateLimitMiniRedis(t)
	restoreChannelMonitoringStatusRateLimit(t)
	common.ChannelMonitoringStatusRateLimitEnable = true
	common.ChannelMonitoringStatusRateLimitNum = 1
	common.ChannelMonitoringStatusUserRateLimitNum = 1
	common.ChannelMonitoringStatusRateLimitDuration = 41

	user, _, userToken := createMiddlewareSessionUser(t, "monitor-user", common.RoleCommonUser, common.UserStatusEnabled)
	admin, _, adminToken := createMiddlewareSessionUser(t, "monitor-admin", common.RoleAdminUser, common.UserStatusEnabled)

	router := gin.New()
	require.NoError(t, router.SetTrustedProxies(nil))
	router.GET("/monitor", ChannelMonitoringStatusRateLimit(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	remoteAddr := "192.0.2.80:12345"
	assert.Equal(t, http.StatusNoContent, performRateLimitRequestWithAuth(router, "/monitor", remoteAddr, userToken).Code)
	assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/monitor", remoteAddr).Code)

	userLimited := performRateLimitRequestWithAuth(router, "/monitor", remoteAddr, userToken)
	assert.Equal(t, http.StatusTooManyRequests, userLimited.Code)
	assert.Equal(t, "41", userLimited.Header().Get("Retry-After"))
	assert.Empty(t, userLimited.Body.String())

	guestLimited := performRateLimitRequest(router, "/monitor", remoteAddr)
	assert.Equal(t, http.StatusTooManyRequests, guestLimited.Code)
	assert.Equal(t, "41", guestLimited.Header().Get("Retry-After"))

	assert.True(t, redisServer.Exists(redisUserRateLimitKey(channelMonitoringStatusUserRateLimitMark, user.Id)))
	assert.True(t, redisServer.Exists(redisIPRateLimitKey(channelMonitoringStatusRateLimitMark, "192.0.2.80")))
	assert.False(t, redisServer.Exists(redisUserRateLimitKey(channelMonitoringStatusUserRateLimitMark, admin.Id)))

	assert.Equal(t, http.StatusNoContent, performRateLimitRequestWithAuth(router, "/monitor", remoteAddr, adminToken).Code)
	assert.True(t, redisServer.Exists(redisUserRateLimitKey(channelMonitoringStatusUserRateLimitMark, admin.Id)))
}

func TestChannelMonitoringStatusRateLimitTreatsInvalidTokenAsGuest(t *testing.T) {
	setupDashboardAuthMiddlewareTest(t)
	gin.SetMode(gin.TestMode)
	redisServer, _ := useRateLimitMiniRedis(t)
	restoreChannelMonitoringStatusRateLimit(t)
	common.ChannelMonitoringStatusRateLimitEnable = true
	common.ChannelMonitoringStatusRateLimitNum = 1
	common.ChannelMonitoringStatusUserRateLimitNum = 1
	common.ChannelMonitoringStatusRateLimitDuration = 17

	user, identity, _ := createMiddlewareSessionUser(t, "monitor-expired-user", common.RoleCommonUser, common.UserStatusEnabled)
	expiredToken := issueExpiredDashboardAccessToken(t, identity)

	router := gin.New()
	require.NoError(t, router.SetTrustedProxies(nil))
	router.GET("/monitor", ChannelMonitoringStatusRateLimit(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	remoteAddr := "192.0.2.81:12345"
	first := performRateLimitRequestWithAuth(router, "/monitor", remoteAddr, expiredToken)
	assert.Equal(t, http.StatusNoContent, first.Code)
	assert.NotContains(t, first.Body.String(), "AUTH_")

	second := performRateLimitRequestWithAuth(router, "/monitor", remoteAddr, expiredToken)
	assert.Equal(t, http.StatusTooManyRequests, second.Code)
	assert.Empty(t, second.Body.String())
	assert.NotContains(t, second.Body.String(), "AUTH_")

	assert.True(t, redisServer.Exists(redisIPRateLimitKey(channelMonitoringStatusRateLimitMark, "192.0.2.81")))
	assert.False(t, redisServer.Exists(redisUserRateLimitKey(channelMonitoringStatusUserRateLimitMark, user.Id)))
}

func TestRedisFailurePolicies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, redisClient := useRateLimitMiniRedis(t)
	require.NoError(t, redisClient.Close())

	router := gin.New()
	require.NoError(t, router.SetTrustedProxies(nil))
	router.GET("/ip", rateLimitFactory(1, 30, "FAIL-IP"), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	router.GET(
		"/user",
		func(c *gin.Context) { c.Set("id", 7) },
		userRateLimitFactory(1, 30, "FAIL-USER"),
		func(c *gin.Context) { c.Status(http.StatusNoContent) },
	)
	router.GET("/email", EmailVerificationRateLimit(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	ipResponse := performRateLimitRequest(router, "/ip", "192.0.2.60:12345")
	assert.Equal(t, http.StatusInternalServerError, ipResponse.Code)
	assert.Empty(t, ipResponse.Body.String())
	userResponse := performRateLimitRequest(router, "/user", "192.0.2.61:12345")
	assert.Equal(t, http.StatusInternalServerError, userResponse.Code)
	assert.Empty(t, userResponse.Body.String())
	assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/email", "192.0.2.62:12345").Code)
}

func TestRedisRateLimiterRequestContextErrors(t *testing.T) {
	useRateLimitMiniRedis(t)

	canceledContext := func() context.Context {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx
	}
	expiredContext := func() context.Context {
		ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
		cancel()
		return ctx
	}

	tests := []struct {
		name       string
		path       string
		requestCtx func() context.Context
		wantStatus int
		wantLogged bool
	}{
		{name: "IP limiter client canceled", path: "/ip", requestCtx: canceledContext, wantStatus: 499},
		{name: "user limiter client canceled", path: "/user", requestCtx: canceledContext, wantStatus: 499},
		{name: "IP limiter deadline exceeded", path: "/ip", requestCtx: expiredContext, wantStatus: http.StatusInternalServerError, wantLogged: true},
		{name: "user limiter deadline exceeded", path: "/user", requestCtx: expiredContext, wantStatus: http.StatusInternalServerError, wantLogged: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			common.LogWriterMu.Lock()
			previousErrorWriter := gin.DefaultErrorWriter
			gin.DefaultErrorWriter = &logs
			common.LogWriterMu.Unlock()
			restoreErrorWriter := func() {
				common.LogWriterMu.Lock()
				gin.DefaultErrorWriter = previousErrorWriter
				common.LogWriterMu.Unlock()
			}
			t.Cleanup(restoreErrorWriter)

			downstreamCalled := false
			downstream := func(c *gin.Context) {
				downstreamCalled = true
				c.Status(http.StatusNoContent)
			}
			router := gin.New()
			require.NoError(t, router.SetTrustedProxies(nil))
			router.GET("/ip", rateLimitFactory(1, 30, "CTX-IP"), downstream)
			router.GET("/user", func(c *gin.Context) { c.Set("id", 9) }, userRateLimitFactory(1, 30, "CTX-USER"), downstream)

			recorder := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(tt.requestCtx(), http.MethodGet, tt.path, nil)
			request.RemoteAddr = "192.0.2.63:12345"
			router.ServeHTTP(recorder, request)
			restoreErrorWriter()

			assert.Equal(t, tt.wantStatus, recorder.Code)
			assert.Empty(t, recorder.Body.String())
			assert.False(t, downstreamCalled)
			assert.Equal(t, tt.wantLogged, strings.Contains(logs.String(), "rate limit check failed"), logs.String())
		})
	}
}

func TestGlobalWebRateLimitCountsFrontendFilesInStaticBucket(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousWebEnable, previousWebNum, previousWebDuration := common.GlobalWebRateLimitEnable, common.GlobalWebRateLimitNum, common.GlobalWebRateLimitDuration
	previousStaticEnable, previousStaticNum, previousStaticDuration := common.GlobalStaticRateLimitEnable, common.GlobalStaticRateLimitNum, common.GlobalStaticRateLimitDuration
	t.Cleanup(func() {
		common.GlobalWebRateLimitEnable, common.GlobalWebRateLimitNum, common.GlobalWebRateLimitDuration = previousWebEnable, previousWebNum, previousWebDuration
		common.GlobalStaticRateLimitEnable, common.GlobalStaticRateLimitNum, common.GlobalStaticRateLimitDuration = previousStaticEnable, previousStaticNum, previousStaticDuration
	})
	common.GlobalWebRateLimitEnable, common.GlobalWebRateLimitNum, common.GlobalWebRateLimitDuration = true, 2, 41
	common.GlobalStaticRateLimitNum, common.GlobalStaticRateLimitDuration = 2, 43

	frontendDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(frontendDir, "static", "js"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(frontendDir, "static", "js", "app.js"), []byte("app"), 0o644))
	frontendFS := static.LocalFile(frontendDir, false)

	const clientIP = "192.0.2.70"
	const remoteAddr = clientIP + ":12345"

	t.Run("static limiter disabled by default", func(t *testing.T) {
		redisServer, _ := useRateLimitMiniRedis(t)
		common.GlobalStaticRateLimitEnable = false
		router := gin.New()
		require.NoError(t, router.SetTrustedProxies(nil))
		router.NoRoute(GlobalWebRateLimit(frontendFS), func(c *gin.Context) { c.Status(http.StatusNoContent) })

		for range 5 {
			assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/static/js/app.js", remoteAddr).Code)
		}
		assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/channels", remoteAddr).Code)
		assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/static/js/missing.js", remoteAddr).Code)
		pageResponse := performRateLimitRequest(router, "/channels", remoteAddr)
		assert.Equal(t, http.StatusTooManyRequests, pageResponse.Code)
		assert.Equal(t, "41", pageResponse.Header().Get("Retry-After"))

		webCount, err := redisServer.Get(redisIPRateLimitKey("GW", clientIP))
		require.NoError(t, err)
		assert.Equal(t, "3", webCount)
		assert.False(t, redisServer.Exists(redisIPRateLimitKey("GS", clientIP)))
	})

	t.Run("static limiter enabled uses its own bucket", func(t *testing.T) {
		redisServer, _ := useRateLimitMiniRedis(t)
		common.GlobalStaticRateLimitEnable = true
		router := gin.New()
		require.NoError(t, router.SetTrustedProxies(nil))
		router.NoRoute(GlobalWebRateLimit(frontendFS), func(c *gin.Context) { c.Status(http.StatusNoContent) })

		assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/static/js/app.js", remoteAddr).Code)
		assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/static/js/app.js", remoteAddr).Code)
		staticResponse := performRateLimitRequest(router, "/static/js/app.js", remoteAddr)
		assert.Equal(t, http.StatusTooManyRequests, staticResponse.Code)
		assert.Equal(t, "43", staticResponse.Header().Get("Retry-After"))
		assert.Equal(t, http.StatusNoContent, performRateLimitRequest(router, "/channels", remoteAddr).Code)

		staticCount, err := redisServer.Get(redisIPRateLimitKey("GS", clientIP))
		require.NoError(t, err)
		assert.Equal(t, "3", staticCount)
		webCount, err := redisServer.Get(redisIPRateLimitKey("GW", clientIP))
		require.NoError(t, err)
		assert.Equal(t, "1", webCount)
	})
}
