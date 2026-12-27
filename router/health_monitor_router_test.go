package router

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/service/authz"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthMonitorRoutesUseChannelReadPermission(t *testing.T) {
	expected := []struct {
		method  string
		path    string
		handler any
	}{
		{http.MethodGet, "/overview", controller.GetHealthMonitorOverview},
		{http.MethodGet, "/detail", controller.GetHealthMonitorDetail},
		{http.MethodGet, "/recent-errors", controller.GetHealthMonitorRecentErrors},
	}

	require.Len(t, healthMonitorPermissionRoutes, len(expected))
	for _, tc := range expected {
		found := false
		for _, route := range healthMonitorPermissionRoutes {
			if route.method == tc.method && route.path == tc.path {
				found = true
				assert.Equal(t, authz.ChannelRead, route.permission)
				assert.Equal(t, reflect.ValueOf(tc.handler).Pointer(), reflect.ValueOf(route.handler).Pointer())
			}
		}
		assert.True(t, found, "missing route %s %s", tc.method, tc.path)
	}
}

func TestHealthMonitorRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	SetApiRouter(engine)
	SetRelayRouter(engine)
	engine.NoRoute(controller.RelayNotFound)

	for _, path := range []string{
		"/api/health-monitor/overview",
		"/api/health-monitor/detail",
		"/api/health-monitor/recent-errors",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		require.NotEqual(t, http.StatusNotFound, rec.Code, "GET %s fell through to RelayNotFound", path)
	}
}
