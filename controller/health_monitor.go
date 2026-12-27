package controller

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/healthmonitor"
	"github.com/gin-gonic/gin"
)

func parseHealthMonitorQueryParams(c *gin.Context) (healthmonitor.QueryParams, string) {
	window := strings.TrimSpace(c.Query("window"))
	if window != "" &&
		window != healthmonitor.Window1h &&
		window != healthmonitor.Window6h &&
		window != healthmonitor.Window24h &&
		window != healthmonitor.Window7d {
		return healthmonitor.QueryParams{}, "invalid window parameter"
	}

	var channelId *int
	if rawChannelId := strings.TrimSpace(c.Query("channel_id")); rawChannelId != "" {
		parsed, err := strconv.Atoi(rawChannelId)
		if err != nil || parsed <= 0 {
			return healthmonitor.QueryParams{}, "invalid channel_id parameter"
		}
		channelId = &parsed
	}

	errorKind := strings.TrimSpace(c.Query("error_kind"))
	if errorKind != "" &&
		errorKind != healthmonitor.ErrorKindAll &&
		errorKind != healthmonitor.ErrorKindFinal &&
		errorKind != healthmonitor.ErrorKindRetry {
		return healthmonitor.QueryParams{}, "invalid error_kind parameter"
	}

	includeIgnored, _ := strconv.ParseBool(c.Query("include_ignored"))
	excludeUncached, _ := strconv.ParseBool(c.Query("exclude_uncached"))

	return healthmonitor.QueryParams{
		Window:          window,
		Group:           strings.TrimSpace(c.Query("group")),
		ChannelId:       channelId,
		Model:           strings.TrimSpace(c.Query("model")),
		ErrorKind:       errorKind,
		IncludeIgnored:  includeIgnored,
		ExcludeUncached: excludeUncached,
	}, ""
}

// GetHealthMonitorOverview returns global health KPIs, collector status, and the sorted group health list.
func GetHealthMonitorOverview(c *gin.Context) {
	params, errMsg := parseHealthMonitorQueryParams(c)
	if errMsg != "" {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": errMsg})
		return
	}

	data, err := healthmonitor.QueryOverview(params)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    data,
	})
}

// GetHealthMonitorDetail returns trend series, channel breakdown, model breakdown, and top errors
// for global, group, or channel scope.
func GetHealthMonitorDetail(c *gin.Context) {
	params, errMsg := parseHealthMonitorQueryParams(c)
	if errMsg != "" {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": errMsg})
		return
	}

	data, err := healthmonitor.QueryDetail(params)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    data,
	})
}

// GetHealthMonitorRecentErrors returns recent raw error/retry logs directly from LOG_DB for drawer drill-down.
func GetHealthMonitorRecentErrors(c *gin.Context) {
	params, errMsg := parseHealthMonitorQueryParams(c)
	if errMsg != "" {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": errMsg})
		return
	}

	limit := healthmonitor.DefaultRecentErrors
	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "invalid limit parameter"})
			return
		}
		limit = parsed
	}

	data, err := healthmonitor.QueryRecentErrors(healthmonitor.RecentErrorsParams{
		Window:         params.Window,
		Group:          params.Group,
		ChannelId:      params.ChannelId,
		Model:          params.Model,
		ErrorKind:      params.ErrorKind,
		IncludeIgnored: params.IncludeIgnored,
		Limit:          limit,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    data,
	})
}
