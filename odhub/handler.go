package odhub

import (
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

// RegisterAdminRoutes mounts all OpenDesign Hub management endpoints under /api/od-hub.
func RegisterAdminRoutes(apiRouter *gin.RouterGroup) {
	odRoute := apiRouter.Group("/od-hub")
	odRoute.Use(middleware.AdminAuth())
	{
		odRoute.GET("/config", handleGetConfig)
		odRoute.PUT("/config", handleUpdateConfig)
		odRoute.POST("/config/test", handleTestConfig)
		odRoute.POST("/upstream/models/refresh", handleRefreshUpstreamModels)
		odRoute.GET("/models", handleListModels)
		odRoute.PUT("/models/:upstream_model", handleUpdateModel)
		odRoute.POST("/pricing/probe", handleProbePricing)
		odRoute.GET("/pricing/snapshots", handleListPriceSnapshots)
		odRoute.POST("/pricing/simulate", handleSimulatePricing)
		odRoute.GET("/overview", handleGetOverview)
		odRoute.POST("/sync", handleManualSync)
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
	}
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
	cfg, err := GetOrCreateConfig(db)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
	if req.BaseURL != nil {
		trimmed := strings.TrimRight(strings.TrimSpace(*req.BaseURL), "/")
		if trimmed != "" {
			if err := validateODBaseURL(trimmed); err != nil {
				c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
				return
			}
		}
		cfg.BaseURL = trimmed
	}
	if req.Proxy != nil {
		trimmedProxy := strings.TrimSpace(*req.Proxy)
		if trimmedProxy != "" {
			if _, err := common.ParseProxyURLStrict(trimmedProxy); err != nil {
				c.JSON(http.StatusOK, gin.H{"success": false, "message": "代理地址格式无效: " + err.Error()})
				return
			}
		}
		cfg.Proxy = trimmedProxy
	}
	resetKeyStatuses := req.ResetKeyStatus
	if req.APIKeys != nil {
		incomingKeys := NormalizeAPIKeyLines(*req.APIKeys)
		if len(incomingKeys) > 0 {
			if strings.EqualFold(strings.TrimSpace(req.KeyMode), "append") {
				combined := append(cfg.ParseAPIKeys(), incomingKeys...)
				cfg.APIKeys = strings.Join(NormalizeAPIKeyLines(strings.Join(combined, "\n")), "\n")
			} else {
				cfg.APIKeys = strings.Join(incomingKeys, "\n")
				// Explicit key-pool replacement re-enables keys so admins can recover
				// previously auto-disabled keys after fixing/recharging them.
				resetKeyStatuses = true
			}
		}
	}
	if req.ChannelPriority != nil {
		cfg.ChannelPriority = *req.ChannelPriority
	}
	if req.ChannelWeight != nil {
		cfg.ChannelWeight = *req.ChannelWeight
	}
	if req.DriftCheckEnabled != nil {
		cfg.DriftCheckEnabled = *req.DriftCheckEnabled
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
	}

	if err := SaveConfig(db, cfg); err != nil {
		common.ApiError(c, err)
		return
	}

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
	_ = c.ShouldBindJSON(&req)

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
		if _, err := common.ParseProxyURLStrict(proxy); err != nil {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "代理地址格式无效: " + err.Error()})
			return
		}
	}
	keys := NormalizeAPIKeyLines(req.APIKeys)
	if len(keys) == 0 {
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
		r := client.TestKey(c.Request.Context(), i, k)
		if r.OK {
			okCount++
		}
		results = append(results, r)
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"total":   len(results),
			"ok":      okCount,
			"failed":  len(results) - okCount,
			"results": results,
		},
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
	m, err := GetModelByUpstream(db, upstreamModel)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "未找到模型: " + upstreamModel})
		return
	}

	if req.Enabled != nil && *req.Enabled && !m.AdapterSupported {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "该模型尚未支持适配，暂不能启用"})
		return
	}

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
		m.PublicModel = pub
	}
	if req.Enabled != nil {
		m.Enabled = *req.Enabled
	}
	if req.Groups != nil {
		cleaned := normalizeStringSlice(req.Groups)
		m.SetGroups(cleaned)
	}
	if m.Enabled && len(m.GetGroups()) == 0 {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "启用模型时至少需要选择一个站内分组"})
		return
	}

	// Ensure no public_model collision among enabled OD models.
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
	}
	if req.MarkupMultiplier != nil {
		if !isPositiveFinite(*req.MarkupMultiplier) || *req.MarkupMultiplier > 1000 {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "加价系数必须为大于 0 的有限数值"})
			return
		}
		m.MarkupMultiplier = *req.MarkupMultiplier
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
		// Saving updated site pricing acknowledges any prior upstream drift warning.
		m.HasPriceDrift = false
		m.PriceDriftSummary = ""
	}
	if req.ClearPriceDrift {
		m.HasPriceDrift = false
		m.PriceDriftSummary = ""
	}

	if err := SaveModel(db, m); err != nil {
		common.ApiError(c, err)
		return
	}

	syncResult, err := SyncManagedResources(db)
	if err != nil {
		common.ApiError(c, err)
		return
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
	_ = c.ShouldBindJSON(&req)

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
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || strings.TrimSpace(parsed.Host) == "" {
		return errors.New("Base URL 必须为有效的 http:// 或 https:// 地址")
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
