package odhub

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/service/authz"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
)

const maxODChannelWeight uint = 100000

var configMu sync.Mutex

// RegisterAdminRoutes mounts all OpenDesign Hub management endpoints under /api/od-hub.
func RegisterAdminRoutes(apiRouter *gin.RouterGroup) {
	odRoute := apiRouter.Group("/od-hub")
	odRoute.Use(middleware.AdminAuth())
	{
		odRoute.GET("/config", middleware.RequirePermission(authz.ChannelRead), handleGetConfig)
		odRoute.PUT("/config", middleware.RequirePermission(authz.ChannelWrite), handleUpdateConfig)
		odRoute.POST("/config/test", middleware.RequirePermission(authz.ChannelOperate), handleTestConfig)
		odRoute.POST("/upstream/models/refresh", middleware.RequirePermission(authz.ChannelOperate), handleRefreshUpstreamModels)
		odRoute.GET("/models", middleware.RequirePermission(authz.ChannelRead), handleListModels)
		odRoute.PUT("/models/:upstream_model", middleware.RequirePermission(authz.ChannelWrite), handleUpdateModel)
		odRoute.POST("/pricing/probe", middleware.RequirePermission(authz.ChannelOperate), handleProbePricing)
		odRoute.GET("/pricing/snapshots", middleware.RequirePermission(authz.ChannelRead), handleListPriceSnapshots)
		odRoute.POST("/pricing/simulate", middleware.RequirePermission(authz.ChannelRead), handleSimulatePricing)
		odRoute.GET("/overview", middleware.RequirePermission(authz.ChannelRead), handleGetOverview)
		odRoute.POST("/sync", middleware.RequirePermission(authz.ChannelOperate), handleManualSync)
	}
}

type configView struct {
	Enabled               bool     `json:"enabled"`
	BaseURL               string   `json:"base_url"`
	KeyCount              int      `json:"key_count"`
	DisabledKeyCount      int      `json:"disabled_key_count"`
	MaskedKeys            []string `json:"masked_keys"`
	Proxy                 string   `json:"proxy"`
	ManagedChannelID      int      `json:"managed_channel_id"`
	ManagedChannelStatus  int      `json:"managed_channel_status"`
	ChannelPriority       int64    `json:"channel_priority"`
	ChannelWeight         uint     `json:"channel_weight"`
	DriftCheckEnabled     bool     `json:"drift_check_enabled"`
	DriftCheckIntervalMin int      `json:"drift_check_interval_min"`
	DriftThresholdPct     float64  `json:"drift_threshold_pct"`
	LastCatalogSyncAt     int64    `json:"last_catalog_sync_at"`
	LastDriftCheckAt      int64    `json:"last_drift_check_at"`
	UpdatedAt             int64    `json:"updated_at"`
	EnabledModelCount     int      `json:"enabled_model_count"`
	DriftedModelCount     int      `json:"drifted_model_count"`
	DriftedModels         []string `json:"drifted_models"`
	VideoProxyWarning     string   `json:"video_proxy_warning,omitempty"`
}

func buildConfigView(cfg *ODHubConfig) configView {
	db := getDB()
	chStatus := 0
	disabledKeys := 0
	if cfg.ManagedChannelID > 0 && db != nil {
		var ch model.Channel
		if err := db.Select("id", "status", "channel_info").Where("id = ?", cfg.ManagedChannelID).First(&ch).Error; err == nil {
			chStatus = ch.Status
			if ch.ChannelInfo.IsMultiKey {
				for _, st := range ch.ChannelInfo.MultiKeyStatusList {
					if st != common.ChannelStatusEnabled {
						disabledKeys++
					}
				}
			}
		}
	}
	models, _ := ListModels(db)
	enabledCount := 0
	drifted := make([]string, 0)
	for _, m := range models {
		if m.Enabled && m.AdapterSupported {
			enabledCount++
		}
		if m.HasPriceDrift {
			drifted = append(drifted, m.UpstreamModel)
		}
	}
	masked := cfg.MaskAPIKeys()
	return configView{
		Enabled:               cfg.Enabled,
		BaseURL:               cfg.BaseURL,
		KeyCount:              len(masked),
		DisabledKeyCount:      disabledKeys,
		MaskedKeys:            masked,
		Proxy:                 cfg.Proxy,
		ManagedChannelID:      cfg.ManagedChannelID,
		ManagedChannelStatus:  chStatus,
		ChannelPriority:       cfg.ChannelPriority,
		ChannelWeight:         cfg.ChannelWeight,
		DriftCheckEnabled:     cfg.DriftCheckEnabled,
		DriftCheckIntervalMin: cfg.DriftCheckIntervalMin,
		DriftThresholdPct:     cfg.DriftThresholdPct,
		LastCatalogSyncAt:     cfg.LastCatalogSyncAt,
		LastDriftCheckAt:      cfg.LastDriftCheckAt,
		UpdatedAt:             cfg.UpdatedAt,
		EnabledModelCount:     enabledCount,
		DriftedModelCount:     len(drifted),
		DriftedModels:         drifted,
		VideoProxyWarning:     checkVideoProxyFetchWarning(cfg.BaseURL, cfg.Proxy),
	}
}

// checkVideoProxyFetchWarning mirrors controller/video_proxy.go's SSRF/Fetch Settings
// pre-flight check against the OpenDesign /content endpoint so admins immediately see
// when TUN/Fake-IP or private-gateway resolution would block video playback/download.
func checkVideoProxyFetchWarning(baseURL, proxy string) string {
	trimmedBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmedBase == "" {
		trimmedBase = DefaultBaseURL
	}
	probeURL := trimmedBase + "/api/v1/media/videos/tasks/probe/content"
	var err error
	if strings.TrimSpace(proxy) == "" {
		err = service.ValidateSSRFProtectedFetchURL(probeURL)
	} else {
		fs := system_setting.GetFetchSetting()
		err = common.ValidateURLWithFetchSetting(
			probeURL,
			fs.EnableSSRFProtection,
			fs.AllowPrivateIp,
			fs.DomainFilterMode,
			fs.IpFilterMode,
			fs.DomainList,
			fs.IpList,
			fs.AllowedPorts,
			fs.ApplyIPFilterForDomain,
		)
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

func handleGetConfig(c *gin.Context) {
	cfg, err := GetOrCreateConfig(getDB())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    buildConfigView(cfg),
	})
}

type updateConfigRequest struct {
	Enabled               *bool    `json:"enabled"`
	BaseURL               *string  `json:"base_url"`
	APIKeys               *string  `json:"api_keys"`
	KeyMode               string   `json:"key_mode"` // "replace" (default) or "append"
	ResetKeyStatus        bool     `json:"reset_key_status"`
	Proxy                 *string  `json:"proxy"`
	ChannelPriority       *int64   `json:"channel_priority"`
	ChannelWeight         *uint    `json:"channel_weight"`
	DriftCheckEnabled     *bool    `json:"drift_check_enabled"`
	DriftCheckIntervalMin *int     `json:"drift_check_interval_min"`
	DriftThresholdPct     *float64 `json:"drift_threshold_pct"`
}

func handleUpdateConfig(c *gin.Context) {
	var req updateConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "参数解析失败: " + err.Error()})
		return
	}

	db := getDB()
	configMu.Lock()
	configLocked := true
	defer func() {
		if configLocked {
			configMu.Unlock()
		}
	}()

	cfg, err := GetOrCreateConfig(db)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	updates := make(map[string]any)
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
		updates["enabled"] = cfg.Enabled
	}

	sensitiveChanged := false
	if req.BaseURL != nil {
		trimmed := strings.TrimRight(strings.TrimSpace(*req.BaseURL), "/")
		if trimmed != "" {
			if err := validateODBaseURL(trimmed); err != nil {
				c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
				return
			}
		}
		effectiveBaseURL := trimmed
		if effectiveBaseURL == "" {
			effectiveBaseURL = DefaultBaseURL
		}
		if effectiveBaseURL != cfg.BaseURL {
			sensitiveChanged = true
		}
		cfg.BaseURL = effectiveBaseURL
		updates["base_url"] = cfg.BaseURL
	}
	if req.Proxy != nil {
		trimmedProxy := strings.TrimSpace(*req.Proxy)
		if len(trimmedProxy) > 255 {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "代理地址长度不能超过 255 个字符"})
			return
		}
		if trimmedProxy != "" {
			if _, err := common.ParseProxyURLStrict(trimmedProxy); err != nil {
				c.JSON(http.StatusOK, gin.H{"success": false, "message": "代理地址格式无效: " + err.Error()})
				return
			}
		}
		if trimmedProxy != cfg.Proxy {
			sensitiveChanged = true
		}
		cfg.Proxy = trimmedProxy
		updates["proxy"] = cfg.Proxy
	}
	resetKeyStatuses := req.ResetKeyStatus
	if req.APIKeys != nil {
		keyMode := strings.ToLower(strings.TrimSpace(req.KeyMode))
		if keyMode != "" && keyMode != "replace" && keyMode != "append" {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "key_mode 必须为 replace 或 append"})
			return
		}
		incomingKeys := NormalizeAPIKeyLines(*req.APIKeys)
		if len(incomingKeys) > 0 {
			sensitiveChanged = true
			if keyMode == "append" {
				combined := append(cfg.ParseAPIKeys(), incomingKeys...)
				cfg.APIKeys = strings.Join(NormalizeAPIKeyLines(strings.Join(combined, "\n")), "\n")
			} else {
				cfg.APIKeys = strings.Join(incomingKeys, "\n")
				// Explicit key-pool replacement re-enables keys so admins can recover
				// previously auto-disabled keys after fixing/recharging them.
				resetKeyStatuses = true
			}
			updates["api_keys"] = cfg.APIKeys
		}
	}
	if sensitiveChanged && !authz.Can(c.GetInt("id"), c.GetInt("role"), authz.ChannelSensitiveWrite) {
		common.ApiErrorI18n(c, i18n.MsgAuthInsufficientPrivilege)
		return
	}
	if req.ChannelPriority != nil {
		cfg.ChannelPriority = *req.ChannelPriority
		updates["channel_priority"] = cfg.ChannelPriority
	}
	if req.ChannelWeight != nil {
		if *req.ChannelWeight > maxODChannelWeight {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "渠道权重不能超过 100000",
			})
			return
		}
		cfg.ChannelWeight = *req.ChannelWeight
		updates["channel_weight"] = cfg.ChannelWeight
	}
	if req.DriftCheckEnabled != nil {
		cfg.DriftCheckEnabled = *req.DriftCheckEnabled
		updates["drift_check_enabled"] = cfg.DriftCheckEnabled
	}
	if req.DriftCheckIntervalMin != nil {
		if *req.DriftCheckIntervalMin < MinDriftIntervalMin || *req.DriftCheckIntervalMin > MaxDriftIntervalMin {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "巡检周期必须在 30 到 10080 分钟之间",
			})
			return
		}
		cfg.DriftCheckIntervalMin = *req.DriftCheckIntervalMin
		updates["drift_check_interval_min"] = cfg.DriftCheckIntervalMin
	}
	if req.DriftThresholdPct != nil {
		if !isPositiveFinite(*req.DriftThresholdPct) || *req.DriftThresholdPct > 1000 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "漂移阈值百分比必须大于 0 且不超过 1000",
			})
			return
		}
		cfg.DriftThresholdPct = *req.DriftThresholdPct
		updates["drift_threshold_pct"] = cfg.DriftThresholdPct
	}

	// Update only fields explicitly provided in this request so concurrent partial
	// updates (such as reset_key_status or key append) and background sync/drift
	// timestamps are never clobbered.
	if len(updates) > 0 {
		updates["updated_at"] = common.GetTimestamp()
		if err := db.Model(&ODHubConfig{}).Where("id = ?", SingletonConfigID).Updates(updates).Error; err != nil {
			common.ApiError(c, err)
			return
		}
	}
	configLocked = false
	configMu.Unlock()

	syncResult, err := SyncManagedResourcesWithOptions(db, resetKeyStatuses)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	updatedCfg, _ := GetOrCreateConfig(db)
	if updatedCfg != nil {
		cfg = updatedCfg
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"config": buildConfigView(cfg),
			"sync":   syncResult,
		},
	})
}

type testConfigRequest struct {
	BaseURL string  `json:"base_url"`
	APIKeys string  `json:"api_keys"`
	Proxy   *string `json:"proxy"`
}

func handleTestConfig(c *gin.Context) {
	var req testConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "参数解析失败: " + err.Error()})
		return
	}

	cfg, err := GetOrCreateConfig(getDB())
	if err != nil {
		common.ApiError(c, err)
		return
	}

	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL == "" {
		baseURL = cfg.BaseURL
	} else if err := validateODBaseURL(baseURL); err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	var proxy string
	if req.Proxy != nil {
		proxy = strings.TrimSpace(*req.Proxy)
	} else {
		proxy = cfg.Proxy
	}
	if proxy != "" {
		if len(proxy) > 255 {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "代理地址长度不能超过 255 个字符"})
			return
		}
		if _, err := common.ParseProxyURLStrict(proxy); err != nil {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "代理地址格式无效: " + err.Error()})
			return
		}
	}
	if baseURL != cfg.BaseURL || proxy != cfg.Proxy {
		// Outbound connectivity tests use the unrestricted provider HTTP client, so
		// probing unsaved custom endpoints or proxies requires ChannelSensitiveWrite
		// (matching PUT /config and POST /api/channel/fetch_models).
		if !authz.Can(c.GetInt("id"), c.GetInt("role"), authz.ChannelSensitiveWrite) {
			common.ApiErrorI18n(c, i18n.MsgAuthInsufficientPrivilege)
			return
		}
	}
	keys := NormalizeAPIKeyLines(req.APIKeys)
	if len(keys) == 0 {
		// Never forward saved plaintext API keys to an unsaved custom Base URL or proxy,
		// preventing credential exfiltration via the connectivity test endpoint.
		if baseURL != cfg.BaseURL || proxy != cfg.Proxy {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "使用未保存的 Base URL 或代理地址测试时，请显式填写待测试的 API Key，或先保存配置",
			})
			return
		}
		keys = cfg.ParseAPIKeys()
	}
	if len(keys) == 0 {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "请先输入或保存至少一个 OpenDesign API Key"})
		return
	}

	client, err := NewClient(baseURL, proxy)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}

	results := make([]KeyTestResult, 0, len(keys))
	okCount := 0
	for i, k := range keys {
		if c.Request.Context().Err() != nil {
			break
		}
		r := client.TestKey(c.Request.Context(), i, k)
		if r.OK {
			okCount++
		}
		results = append(results, r)
	}

	testData := gin.H{
		"total":   len(results),
		"ok":      okCount,
		"failed":  len(results) - okCount,
		"results": results,
	}
	if warning := checkVideoProxyFetchWarning(baseURL, proxy); warning != "" {
		testData["video_proxy_warning"] = warning
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    testData,
	})
}

func handleRefreshUpstreamModels(c *gin.Context) {
	res, err := RefreshUpstreamCatalog(c.Request.Context(), getDB(), nil)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    res,
	})
}

type modelView struct {
	ID                uint                         `json:"id"`
	UpstreamModel     string                       `json:"upstream_model"`
	PublicModel       string                       `json:"public_model"`
	DisplayName       string                       `json:"display_name"`
	MediaKind         string                       `json:"media_kind"`
	AdapterSupported  bool                         `json:"adapter_supported"`
	Enabled           bool                         `json:"enabled"`
	Groups            []string                     `json:"groups"`
	BillingMode       string                       `json:"billing_mode"`
	MarkupMultiplier  float64                      `json:"markup_multiplier"`
	SitePricing       map[string]float64           `json:"site_pricing"`
	UpstreamPricing   map[string]UpstreamSpecPrice `json:"upstream_pricing"`
	Capabilities      map[string]any               `json:"capabilities"`
	ProbeSpecs        []EstimateProbeSpec          `json:"probe_specs,omitempty"`
	BasePriceSpecKey  string                       `json:"base_price_spec_key,omitempty"`
	HasPriceDrift     bool                         `json:"has_price_drift"`
	PriceDrift        map[string]PriceDriftEntry   `json:"price_drift"`
	LastPriceProbeAt  int64                        `json:"last_price_probe_at"`
	UpdatedAt         int64                        `json:"updated_at"`
	ConflictingSource []string                     `json:"conflicting_channels,omitempty"`
}

func buildModelView(m *ODHubModel, conflicts map[string][]string) modelView {
	view := modelView{
		ID:               m.ID,
		UpstreamModel:    m.UpstreamModel,
		PublicModel:      m.PublicModel,
		DisplayName:      m.DisplayName,
		MediaKind:        m.MediaKind,
		AdapterSupported: m.AdapterSupported,
		Enabled:          m.Enabled,
		Groups:           m.GetGroups(),
		BillingMode:      m.BillingMode,
		MarkupMultiplier: m.MarkupMultiplier,
		SitePricing:      m.GetSitePricing(),
		UpstreamPricing:  m.GetUpstreamPricing(),
		Capabilities:     m.GetCapabilities(),
		HasPriceDrift:    m.HasPriceDrift,
		PriceDrift:       m.GetPriceDrift(),
		LastPriceProbeAt: m.LastPriceProbeAt,
		UpdatedAt:        m.UpdatedAt,
	}
	if profile := GetProfile(m.UpstreamModel); profile != nil {
		view.ProbeSpecs = profile.EstimateProbeSpecs()
		view.BasePriceSpecKey = profile.BasePriceSpecKey()
	}
	if conflicts != nil {
		view.ConflictingSource = conflicts[m.PublicModel]
	}
	return view
}

func handleListModels(c *gin.Context) {
	db := getDB()
	models, err := ListModels(db)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	cfg, _ := GetOrCreateConfig(db)

	mediaKindFilter := strings.ToLower(strings.TrimSpace(c.Query("media_kind")))
	supportedFilter := strings.ToLower(strings.TrimSpace(c.Query("adapter_supported")))
	enabledFilter := strings.ToLower(strings.TrimSpace(c.Query("enabled")))

	publicModels := make([]string, 0, len(models))
	for _, m := range models {
		if m.Enabled && m.AdapterSupported {
			publicModels = append(publicModels, m.PublicModel)
		}
	}
	managedID := 0
	if cfg != nil {
		managedID = cfg.ManagedChannelID
	}
	conflicts, _ := FindConflictingChannels(db, managedID, publicModels)

	items := make([]modelView, 0, len(models))
	for _, m := range models {
		if mediaKindFilter != "" && mediaKindFilter != "all" && strings.ToLower(m.MediaKind) != mediaKindFilter {
			continue
		}
		if supportedFilter == "true" && !m.AdapterSupported {
			continue
		}
		if supportedFilter == "false" && m.AdapterSupported {
			continue
		}
		if enabledFilter == "true" && !m.Enabled {
			continue
		}
		if enabledFilter == "false" && m.Enabled {
			continue
		}
		items = append(items, buildModelView(m, conflicts))
	}

	groupRatios := ratio_setting.GetGroupRatioCopy()
	availableGroups := make([]string, 0, len(groupRatios))
	for g := range groupRatios {
		availableGroups = append(availableGroups, g)
	}
	sort.Strings(availableGroups)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"models":           items,
			"available_groups": availableGroups,
			"group_ratios":     groupRatios,
		},
	})
}

type updateModelRequest struct {
	PublicModel      *string            `json:"public_model"`
	Enabled          *bool              `json:"enabled"`
	Groups           []string           `json:"groups"`
	BillingMode      *string            `json:"billing_mode"`
	MarkupMultiplier *float64           `json:"markup_multiplier"`
	SitePricing      map[string]float64 `json:"site_pricing"`
	ClearPriceDrift  bool               `json:"clear_price_drift"`
}

func handleUpdateModel(c *gin.Context) {
	upstreamModel := strings.TrimSpace(c.Param("upstream_model"))
	if upstreamModel == "" {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "upstream_model 不能为空"})
		return
	}

	var req updateModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "参数解析失败: " + err.Error()})
		return
	}

	db := getDB()
	configMu.Lock()
	configLocked := true
	defer func() {
		if configLocked {
			configMu.Unlock()
		}
	}()

	m, err := GetModelByUpstream(db, upstreamModel)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "未找到模型: " + upstreamModel})
		return
	}

	if req.Enabled != nil && *req.Enabled && !m.AdapterSupported {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "该模型尚未支持适配，暂不能启用"})
		return
	}

	modelUpdates := make(map[string]any)
	if req.PublicModel != nil {
		pub := strings.TrimSpace(*req.PublicModel)
		if pub == "" {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "对外模型名不能为空"})
			return
		}
		if strings.Contains(pub, ",") {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "对外模型名不能包含逗号"})
			return
		}
		if len(pub) > 128 {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "对外模型名长度不能超过 128 个字符"})
			return
		}
		m.PublicModel = pub
		modelUpdates["public_model"] = pub
	}
	if req.Enabled != nil {
		m.Enabled = *req.Enabled
		modelUpdates["enabled"] = m.Enabled
	}
	if req.Groups != nil {
		cleaned := normalizeStringSlice(req.Groups)
		for _, g := range cleaned {
			if strings.Contains(g, ",") {
				c.JSON(http.StatusOK, gin.H{"success": false, "message": "分组名不能包含逗号"})
				return
			}
			if len(g) > 64 {
				c.JSON(http.StatusOK, gin.H{"success": false, "message": "分组名长度不能超过 64 个字符"})
				return
			}
		}
		m.SetGroups(cleaned)
		modelUpdates["groups_json"] = m.GroupsJSON
	}
	if m.Enabled && len(m.GetGroups()) == 0 {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "启用模型时至少需要选择一个站内分组"})
		return
	}

	// Ensure no public_model collision among enabled OD models (serialized under configMu).
	if m.Enabled {
		allModels, err := ListModels(db)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		for _, other := range allModels {
			if other.UpstreamModel != m.UpstreamModel && other.Enabled && other.PublicModel == m.PublicModel {
				c.JSON(http.StatusOK, gin.H{
					"success": false,
					"message": "对外模型名 \"" + m.PublicModel + "\" 已被其他已启用 OD 模型占用",
				})
				return
			}
		}
	}

	if req.BillingMode != nil {
		bm := strings.ToLower(strings.TrimSpace(*req.BillingMode))
		if bm != BillingModeMarkup && bm != BillingModeManual {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "billing_mode 必须为 markup 或 manual"})
			return
		}
		m.BillingMode = bm
		modelUpdates["billing_mode"] = bm
	}
	if req.MarkupMultiplier != nil {
		if !isPositiveFinite(*req.MarkupMultiplier) || *req.MarkupMultiplier > 1000 {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "加价系数必须为大于 0 且不超过 1000 的有限数值"})
			return
		}
		m.MarkupMultiplier = *req.MarkupMultiplier
		modelUpdates["markup_multiplier"] = m.MarkupMultiplier
	}
	if req.SitePricing != nil {
		validated := make(map[string]float64, len(req.SitePricing))
		for k, v := range req.SitePricing {
			specKey := strings.TrimSpace(k)
			if specKey == "" {
				continue
			}
			if !isPositiveFinite(v) || v > 10000 {
				c.JSON(http.StatusOK, gin.H{
					"success": false,
					"message": "规格 \"" + specKey + "\" 的站内单价必须为大于 0 且不超过 10000 的有限数字",
				})
				return
			}
			validated[specKey] = v
		}
		if profile := GetProfile(m.UpstreamModel); profile != nil {
			for _, spec := range profile.EstimateProbeSpecs() {
				if v, ok := validated[spec.SpecKey]; !ok || !isPositiveFinite(v) {
					c.JSON(http.StatusOK, gin.H{
						"success": false,
						"message": "缺少必需规格 \"" + spec.SpecKey + "\" 的有效站内单价",
					})
					return
				}
			}
		}
		m.SetSitePricing(validated)
		modelUpdates["site_pricing_json"] = m.SitePricingJSON
		// Saving updated site pricing acknowledges any prior upstream drift warning
		// and resets the confirmed drift baseline to the latest upstream pricing.
		modelUpdates["has_price_drift"] = false
		modelUpdates["price_drift_summary"] = ""
		if strings.TrimSpace(m.UpstreamPricingJSON) != "" {
			modelUpdates["baseline_pricing_json"] = m.UpstreamPricingJSON
		}
	}
	if req.ClearPriceDrift {
		modelUpdates["has_price_drift"] = false
		modelUpdates["price_drift_summary"] = ""
		if strings.TrimSpace(m.UpstreamPricingJSON) != "" {
			modelUpdates["baseline_pricing_json"] = m.UpstreamPricingJSON
		}
	}

	m.AdapterSupported = IsProfileSupported(m.UpstreamModel)
	if !m.AdapterSupported {
		modelUpdates["adapter_supported"] = false
		modelUpdates["enabled"] = false
	}

	// Update only fields present in this request so concurrent partial edits
	// (e.g. Tab 2 routing vs Tab 3 pricing) and background price drift alerts
	// or upstream catalog refreshes are never clobbered.
	if len(modelUpdates) > 0 {
		modelUpdates["updated_at"] = common.GetTimestamp()
		if err := db.Model(&ODHubModel{}).Where("id = ?", m.ID).Updates(modelUpdates).Error; err != nil {
			common.ApiError(c, err)
			return
		}
	}
	configLocked = false
	configMu.Unlock()

	syncResult, err := SyncManagedResources(db)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if fresh, fErr := GetModelByUpstream(db, m.UpstreamModel); fErr == nil && fresh != nil {
		m = fresh
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"model": buildModelView(m, syncResult.ConflictingModels),
			"sync":  syncResult,
		},
	})
}

type probePricingRequest struct {
	UpstreamModel string `json:"upstream_model"`
}

func handleProbePricing(c *gin.Context) {
	var req probePricingRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "参数解析失败: " + err.Error()})
		return
	}

	results, err := ProbePricing(c.Request.Context(), getDB(), req.UpstreamModel, SnapshotSourceManual, false, nil)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    results,
	})
}

type snapshotView struct {
	ID            uint                         `json:"id"`
	UpstreamModel string                       `json:"upstream_model"`
	ProbedAt      int64                        `json:"probed_at"`
	Source        string                       `json:"source"`
	Pricing       map[string]UpstreamSpecPrice `json:"pricing"`
	Diff          map[string]PriceDriftEntry   `json:"diff"`
	HasDrift      bool                         `json:"has_drift"`
}

func handleListPriceSnapshots(c *gin.Context) {
	upstreamModel := strings.TrimSpace(c.Query("upstream_model"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	snaps, err := ListPriceSnapshots(getDB(), upstreamModel, limit)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	items := make([]snapshotView, 0, len(snaps))
	for _, s := range snaps {
		pricing := make(map[string]UpstreamSpecPrice)
		if s.PricingJSON != "" {
			_ = common.UnmarshalJsonStr(s.PricingJSON, &pricing)
		}
		diff := make(map[string]PriceDriftEntry)
		if s.DiffJSON != "" {
			_ = common.UnmarshalJsonStr(s.DiffJSON, &diff)
		}
		items = append(items, snapshotView{
			ID:            s.ID,
			UpstreamModel: s.UpstreamModel,
			ProbedAt:      s.ProbedAt,
			Source:        s.Source,
			Pricing:       pricing,
			Diff:          diff,
			HasDrift:      s.HasDrift,
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    items,
	})
}

func handleSimulatePricing(c *gin.Context) {
	var req PriceSimulateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "参数解析失败: " + err.Error()})
		return
	}
	res, err := SimulatePricing(getDB(), req)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    res,
	})
}

func handleGetOverview(c *gin.Context) {
	startTS, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTS, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	stats, err := BuildOverviewStats(getDB(), startTS, endTS)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    stats,
	})
}

func validateODBaseURL(raw string) error {
	if len(raw) > 255 {
		return errors.New("Base URL 长度不能超过 255 个字符")
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || strings.TrimSpace(parsed.Hostname()) == "" {
		return errors.New("Base URL 必须为有效的 http:// 或 https:// 地址")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("Base URL 不能包含查询参数或锚点")
	}
	return nil
}

func handleManualSync(c *gin.Context) {
	syncResult, err := SyncManagedResources(getDB())
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    syncResult,
	})
}
