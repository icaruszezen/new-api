package odhub

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	hosttypes "github.com/QuantumNous/new-api/types"

	"gorm.io/gorm"
)

// CatalogRefreshResult summarizes a refresh from GET /api/v1/media/models.
type CatalogRefreshResult struct {
	TotalFetched   int   `json:"total_fetched"`
	AddedCount     int   `json:"added_count"`
	UpdatedCount   int   `json:"updated_count"`
	SupportedCount int   `json:"supported_count"`
	SyncedAt       int64 `json:"synced_at"`
}

// RefreshUpstreamCatalog fetches available models from OpenDesign and merges
// them into od_hub_models without overwriting existing user routing/pricing.
func RefreshUpstreamCatalog(ctx context.Context, db *gorm.DB, clientOverride *Client) (*CatalogRefreshResult, error) {
	if db == nil {
		db = getDB()
	}
	cfg, err := GetOrCreateConfig(db)
	if err != nil {
		return nil, err
	}
	keys := cfg.ParseAPIKeys()
	if len(keys) == 0 {
		return nil, errors.New("未配置 OpenDesign API Key，请先在「基础连接」中保存至少一个 Key")
	}

	client := clientOverride
	if client == nil {
		client, err = NewClient(cfg.BaseURL, cfg.Proxy)
		if err != nil {
			return nil, err
		}
	}

	var upstreamModels []UpstreamMediaModel
	activeKey := keys[0]
	var listErr error
	for _, k := range keys {
		if ctx.Err() != nil {
			listErr = ctx.Err()
			break
		}
		upstreamModels, _, listErr = client.ListMediaModels(ctx, k, true)
		if listErr == nil {
			activeKey = k
			break
		}
	}
	if listErr != nil {
		return nil, fmt.Errorf("拉取 OD 模型目录失败: %w", listErr)
	}

	now := common.GetTimestamp()
	res := &CatalogRefreshResult{
		TotalFetched: len(upstreamModels),
		SyncedAt:     now,
	}

	for _, um := range upstreamModels {
		modelID := um.ModelID()
		if modelID == "" || len(modelID) > 128 {
			continue
		}
		supported := IsProfileSupported(modelID)
		if supported {
			res.SupportedCount++
		}

		caps := make(map[string]any)
		for k, v := range um.Capabilities {
			caps[k] = v
		}
		if um.Description != "" {
			caps["description"] = um.Description
		}
		if len(um.RecommendedCapabilities) > 0 {
			caps["recommended_capabilities"] = um.RecommendedCapabilities
		}
		if supported {
			if profile := GetProfile(modelID); profile != nil {
				for k, v := range profile.DefaultCapabilities() {
					if _, exists := caps[k]; !exists {
						caps[k] = v
					}
				}
			}
			// Best-effort schema enrichment for supported profiles.
			if schema, sErr := client.GetModelSchema(ctx, activeKey, modelID); sErr == nil && len(schema) > 0 {
				caps["schema"] = schema
			}
		}

		displayName := strings.TrimSpace(um.DisplayName)
		if displayName == "" {
			displayName = modelID
		}
		if runes := []rune(displayName); len(runes) > 128 {
			displayName = string(runes[:128])
		}
		mediaKind := string(NormalizeMediaKind(um.Kind))
		if mediaKind == "" {
			mediaKind = string(MediaKindVideo)
		}
		if len(mediaKind) > 32 {
			mediaKind = mediaKind[:32]
		}

		var existing ODHubModel
		err := db.Where("upstream_model = ?", modelID).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			newModel := ODHubModel{
				UpstreamModel:    modelID,
				PublicModel:      modelID,
				DisplayName:      displayName,
				MediaKind:        mediaKind,
				AdapterSupported: supported,
				Enabled:          false,
				BillingMode:      BillingModeMarkup,
				MarkupMultiplier: DefaultMarkupMultiplier,
				UpdatedAt:        now,
			}
			newModel.SetGroups([]string{"default"})
			if profile := GetProfile(modelID); profile != nil {
				newModel.SetSitePricing(profile.DefaultSitePricing())
			} else {
				newModel.SetSitePricing(map[string]float64{})
			}
			newModel.SetCapabilities(caps)
			if createErr := db.Create(&newModel).Error; createErr != nil {
				return nil, createErr
			}
			res.AddedCount++
			continue
		}
		if err != nil {
			return nil, err
		}

		existing.SetCapabilities(caps)
		updates := map[string]any{
			"display_name":      displayName,
			"media_kind":        mediaKind,
			"adapter_supported": supported,
			"capabilities_json": existing.CapabilitiesJSON,
			"updated_at":        now,
		}
		if !supported {
			updates["enabled"] = false
		}
		if saveErr := db.Model(&ODHubModel{}).Where("id = ?", existing.ID).Updates(updates).Error; saveErr != nil {
			return nil, saveErr
		}
		res.UpdatedCount++
	}

	if err := db.Model(&ODHubConfig{}).Where("id = ?", SingletonConfigID).Updates(map[string]any{
		"last_catalog_sync_at": now,
		"updated_at":           now,
	}).Error; err != nil {
		return nil, err
	}
	_ = ReloadCacheWithDB(db)
	return res, nil
}

// ProbeModelResult represents the live pricing probe outcome for one OD model.
type ProbeModelResult struct {
	UpstreamModel   string                       `json:"upstream_model"`
	PublicModel     string                       `json:"public_model"`
	ProbedAt        int64                        `json:"probed_at"`
	UpstreamPricing map[string]UpstreamSpecPrice `json:"upstream_pricing"`
	SitePricing     map[string]float64           `json:"site_pricing"`
	Diff            map[string]PriceDriftEntry   `json:"diff"`
	HasDrift        bool                         `json:"has_drift"`
}

// ProbePricing probes live upstream prices via POST /api/v1/media/pricing/estimate,
// writes snapshot history, and flags price drift without modifying site prices.
func ProbePricing(ctx context.Context, db *gorm.DB, upstreamModel, source string, onlyEnabled bool, clientOverride *Client) ([]ProbeModelResult, error) {
	if db == nil {
		db = getDB()
	}
	cfg, err := GetOrCreateConfig(db)
	if err != nil {
		return nil, err
	}
	keys := cfg.ParseAPIKeys()
	if len(keys) == 0 {
		return nil, errors.New("未配置 OpenDesign API Key，无法获取实时计费")
	}

	client := clientOverride
	if client == nil {
		client, err = NewClient(cfg.BaseURL, cfg.Proxy)
		if err != nil {
			return nil, err
		}
	}

	var targets []*ODHubModel
	if strings.TrimSpace(upstreamModel) != "" {
		m, err := GetModelByUpstream(db, upstreamModel)
		if err != nil {
			return nil, fmt.Errorf("未找到模型 %q: %w", upstreamModel, err)
		}
		if !m.AdapterSupported {
			return nil, fmt.Errorf("模型 %q 尚未适配，暂不支持实时报价探测", m.UpstreamModel)
		}
		targets = []*ODHubModel{m}
	} else {
		all, err := ListModels(db)
		if err != nil {
			return nil, err
		}
		for _, m := range all {
			if !m.AdapterSupported {
				continue
			}
			if onlyEnabled && !m.Enabled {
				continue
			}
			targets = append(targets, m)
		}
	}

	if source != SnapshotSourceScheduled {
		source = SnapshotSourceManual
	}
	now := common.GetTimestamp()
	results := make([]ProbeModelResult, 0, len(targets))
	updatedAny := false
	defer func() {
		if updatedAny {
			_ = ReloadCacheWithDB(db)
		}
	}()

	for _, m := range targets {
		profile := GetProfile(m.UpstreamModel)
		if profile == nil {
			continue
		}
		specs := profile.EstimateProbeSpecs()
		if len(specs) == 0 {
			continue
		}

		// Load confirmed drift baseline so cumulative gradual upstream hikes cannot
		// bypass the threshold across consecutive snapshots. Fall back to the last
		// saved snapshot or previous upstream pricing for pre-existing rows.
		baseline := m.GetBaselinePricing()
		seedBaselineFromLegacy := false
		if len(baseline) == 0 {
			if prevSnap, sErr := GetLatestPriceSnapshot(db, m.UpstreamModel); sErr == nil && prevSnap != nil && prevSnap.PricingJSON != "" {
				_ = common.UnmarshalJsonStr(prevSnap.PricingJSON, &baseline)
			}
			if len(baseline) == 0 {
				baseline = m.GetUpstreamPricing()
			}
			if len(baseline) > 0 {
				seedBaselineFromLegacy = true
			}
		}

		probed := make(map[string]UpstreamSpecPrice, len(specs))
		for _, spec := range specs {
			var est *UpstreamEstimateResponse
			var estErr error
			for _, k := range keys {
				if ctx.Err() != nil {
					estErr = ctx.Err()
					break
				}
				est, estErr = client.EstimatePricing(ctx, k, spec.Payload)
				if estErr == nil {
					break
				}
			}
			if estErr != nil {
				return nil, fmt.Errorf("探测 %s (%s) 实时报价失败: %w", m.UpstreamModel, spec.SpecKey, estErr)
			}
			resolvedUSD := est.ResolvedUSD()
			if !est.WaiverApplied && !isPositiveFinite(resolvedUSD) {
				return nil, fmt.Errorf("探测 %s (%s) 返回无效报价: usd=%v credits=%d", m.UpstreamModel, spec.SpecKey, est.USD, est.Credits)
			}
			probed[spec.SpecKey] = UpstreamSpecPrice{
				SpecKey:        spec.SpecKey,
				Label:          spec.Label,
				Unit:           spec.Unit,
				USD:            resolvedUSD,
				Credits:        est.Credits,
				WaiverApplied:  est.WaiverApplied,
				PriceVersion:   est.PriceVersion,
				QuoteExpiresAt: est.QuoteExpiresAt,
			}
		}

		diffMap := make(map[string]PriceDriftEntry)
		hasDrift := false
		for specKey, curr := range probed {
			prev, hasPrev := baseline[specKey]
			if !hasPrev {
				continue
			}
			if prev.USD <= 0 {
				if curr.USD > 0 {
					hasDrift = true
					diffMap[specKey] = PriceDriftEntry{
						OldUSD: prev.USD,
						NewUSD: curr.USD,
						Pct:    100.0,
					}
				}
				continue
			}
			pct := ((curr.USD - prev.USD) / prev.USD) * 100.0
			roundedPct := math.Round(pct*100) / 100
			if math.Abs(pct) >= cfg.DriftThresholdPct {
				hasDrift = true
				diffMap[specKey] = PriceDriftEntry{
					OldUSD: prev.USD,
					NewUSD: curr.USD,
					Pct:    roundedPct,
				}
			} else if math.Abs(curr.USD-prev.USD) > 1e-9 {
				diffMap[specKey] = PriceDriftEntry{
					OldUSD: prev.USD,
					NewUSD: curr.USD,
					Pct:    roundedPct,
				}
			}
		}

		pricingBytes, _ := common.Marshal(probed)
		diffBytes, _ := common.Marshal(diffMap)
		snap := &ODHubPriceSnapshot{
			UpstreamModel: m.UpstreamModel,
			ProbedAt:      now,
			Source:        source,
			PricingJSON:   string(pricingBytes),
			DiffJSON:      string(diffBytes),
			HasDrift:      hasDrift,
		}
		if err := CreatePriceSnapshot(db, snap); err != nil {
			return nil, err
		}

		// Update only probed upstream prices and drift columns so concurrent admin
		// edits to site pricing, groups, or routing are never silently overwritten.
		m.SetUpstreamPricing(probed)
		m.LastPriceProbeAt = now
		probeUpdates := map[string]any{
			"upstream_pricing_json": m.UpstreamPricingJSON,
			"last_price_probe_at":   now,
			"updated_at":            now,
		}
		if len(baseline) == 0 {
			// First-ever probe establishes the initial confirmed baseline.
			m.SetBaselinePricing(probed)
			probeUpdates["baseline_pricing_json"] = m.BaselinePricingJSON
		} else if seedBaselineFromLegacy {
			m.SetBaselinePricing(baseline)
			probeUpdates["baseline_pricing_json"] = m.BaselinePricingJSON
		}
		if hasDrift {
			m.HasPriceDrift = true
			m.SetPriceDrift(diffMap)
			probeUpdates["has_price_drift"] = true
			probeUpdates["price_drift_summary"] = m.PriceDriftSummary
		}
		if err := db.Model(&ODHubModel{}).Where("id = ?", m.ID).Updates(probeUpdates).Error; err != nil {
			return nil, err
		}
		updatedAny = true

		latestPublicModel := m.PublicModel
		latestSitePricing := m.GetSitePricing()
		if fresh, fErr := GetModelByUpstream(db, m.UpstreamModel); fErr == nil && fresh != nil {
			latestPublicModel = fresh.PublicModel
			latestSitePricing = fresh.GetSitePricing()
		}

		results = append(results, ProbeModelResult{
			UpstreamModel:   m.UpstreamModel,
			PublicModel:     latestPublicModel,
			ProbedAt:        now,
			UpstreamPricing: probed,
			SitePricing:     latestSitePricing,
			Diff:            diffMap,
			HasDrift:        hasDrift,
		})
	}

	return results, nil
}

// PriceSimulateRequest is the input for POST /api/od-hub/pricing/simulate.
type PriceSimulateRequest struct {
	UpstreamModel string             `json:"upstream_model"`
	Resolution    string             `json:"resolution"`
	Duration      int                `json:"duration"`
	Group         string             `json:"group"`
	SitePricing   map[string]float64 `json:"site_pricing,omitempty"` // optional unsaved draft override
}

// PriceSimulateResponse returns exact local cost/revenue/margin projections.
type PriceSimulateResponse struct {
	UpstreamModel   string  `json:"upstream_model"`
	PublicModel     string  `json:"public_model"`
	Resolution      string  `json:"resolution"`
	Duration        int     `json:"duration"`
	Group           string  `json:"group"`
	GroupRatio      float64 `json:"group_ratio"`
	BasePriceUSD    float64 `json:"base_price_usd"`
	ResolutionRatio float64 `json:"resolution_ratio"`
	UpstreamUnitUSD float64 `json:"upstream_unit_usd"`
	UpstreamCostUSD float64 `json:"upstream_cost_usd"`
	SiteUnitUSD     float64 `json:"site_unit_usd"`
	SiteChargeQuota int     `json:"site_charge_quota"`
	SiteChargeUSD   float64 `json:"site_charge_usd"`
	ProfitUSD       float64 `json:"profit_usd"`
	ProfitMarginPct float64 `json:"profit_margin_pct"`
	QuotaPerUnit    float64 `json:"quota_per_unit"`
}

// SimulatePricing performs a pure local billing calculation mirroring relay_task.go.
func SimulatePricing(db *gorm.DB, req PriceSimulateRequest) (*PriceSimulateResponse, error) {
	if db == nil {
		db = getDB()
	}
	modelID := strings.TrimSpace(req.UpstreamModel)
	if modelID == "" {
		modelID = Kling45ModelID
	}
	profile := GetProfile(modelID)
	if profile == nil {
		return nil, fmt.Errorf("模型 %q 尚未适配，暂不支持试算", modelID)
	}

	m, err := GetModelByUpstream(db, modelID)
	if err != nil {
		return nil, fmt.Errorf("未找到模型 %q: %w", modelID, err)
	}

	// Copy model and apply optional unsaved draft pricing for live UI preview.
	working := *m
	if len(req.SitePricing) > 0 {
		merged := m.GetSitePricing()
		for k, v := range req.SitePricing {
			specKey := strings.TrimSpace(k)
			if specKey == "" {
				continue
			}
			if !isPositiveFinite(v) || v > 10000 {
				return nil, fmt.Errorf("规格 %q 的站内单价必须为大于 0 且不超过 10000 的有限数字", specKey)
			}
			merged[specKey] = v
		}
		working.SetSitePricing(merged)
	}

	res := strings.ToLower(strings.TrimSpace(req.Resolution))
	if res == "" {
		res = Kling45DefaultResolution
	}
	dur := req.Duration
	if dur == 0 {
		dur = Kling45DefaultDuration
	}
	normReq, taskErr := profile.NormalizeRequest(context.Background(), &UnifiedInput{
		Model:       working.PublicModel,
		Prompt:      "simulator",
		Resolution:  res,
		HasDuration: true,
		DurationRaw: dur,
	})
	if taskErr != nil {
		return nil, errors.New(taskErr.Message)
	}

	ratios, err := profile.ComputeBillingRatios(normReq, &working)
	if err != nil {
		return nil, err
	}

	group := strings.TrimSpace(req.Group)
	if group == "" {
		group = "default"
	}
	groupRatio := ratio_setting.GetGroupRatio(group)

	sitePricing := working.GetSitePricing()
	basePriceUSD := sitePricing[profile.BasePriceSpecKey()]
	siteUnitUSD := sitePricing[normReq.Resolution]
	if !isPositiveFinite(basePriceUSD) {
		basePriceUSD = profile.DefaultSitePricing()[profile.BasePriceSpecKey()]
	}
	if !isPositiveFinite(siteUnitUSD) {
		siteUnitUSD = profile.DefaultSitePricing()[normReq.Resolution]
	}

	qpu := common.QuotaPerUnit
	if qpu <= 0 {
		qpu = 500000
	}

	// Exact same two-stage rounding sequence as ModelPriceHelperPerCall + RelayTaskSubmit.
	baseQuota, err := common.QuotaFromFloatStrict(basePriceUSD * qpu * groupRatio)
	if err != nil {
		return nil, err
	}
	resRatio := ratios["resolution"]
	priceData := hosttypes.PriceData{}
	for k, v := range ratios {
		priceData.AddOtherRatio(k, v)
	}
	chargeQuota, _ := common.QuotaFromFloatChecked(priceData.ApplyOtherRatiosToFloat(float64(baseQuota)))
	siteChargeUSD := float64(chargeQuota) / qpu

	upstreamPricing := working.GetUpstreamPricing()
	upstreamUnitUSD := 0.0
	if upSpec, ok := upstreamPricing[normReq.Resolution]; ok && (upSpec.USD > 0 || upSpec.WaiverApplied) {
		upstreamUnitUSD = upSpec.USD
	} else {
		upstreamUnitUSD = profile.DefaultSitePricing()[normReq.Resolution]
	}
	upstreamCostUSD := upstreamUnitUSD * float64(normReq.Duration)
	profitUSD := siteChargeUSD - upstreamCostUSD
	marginPct := 0.0
	if siteChargeUSD > 0 {
		marginPct = (profitUSD / siteChargeUSD) * 100.0
	}

	return &PriceSimulateResponse{
		UpstreamModel:   working.UpstreamModel,
		PublicModel:     working.PublicModel,
		Resolution:      normReq.Resolution,
		Duration:        normReq.Duration,
		Group:           group,
		GroupRatio:      groupRatio,
		BasePriceUSD:    basePriceUSD,
		ResolutionRatio: resRatio,
		UpstreamUnitUSD: upstreamUnitUSD,
		UpstreamCostUSD: round6(upstreamCostUSD),
		SiteUnitUSD:     siteUnitUSD,
		SiteChargeQuota: chargeQuota,
		SiteChargeUSD:   round6(siteChargeUSD),
		ProfitUSD:       round6(profitUSD),
		ProfitMarginPct: math.Round(marginPct*100) / 100,
		QuotaPerUnit:    qpu,
	}, nil
}

// DriftCheckSummary is persisted as the system task result for od_price_drift_check.
type DriftCheckSummary struct {
	CheckedModels int      `json:"checked_models"`
	DriftedModels []string `json:"drifted_models"`
	SkippedReason string   `json:"skipped_reason,omitempty"`
}

func ShouldRunDriftCheck() bool {
	snap := GetSnapshot()
	if !snap.Config.Enabled || !snap.Config.DriftCheckEnabled {
		return false
	}
	if len(snap.Config.ParseAPIKeys()) == 0 {
		return false
	}
	return len(snap.EnabledModels) > 0
}

func DriftCheckInterval() time.Duration {
	snap := GetSnapshot()
	mins := snap.Config.DriftCheckIntervalMin
	if mins < MinDriftIntervalMin {
		mins = DefaultDriftIntervalMin
	}
	return time.Duration(mins) * time.Minute
}

// RunScheduledDriftCheck probes enabled supported models if the configured interval has elapsed.
func RunScheduledDriftCheck(ctx context.Context, db *gorm.DB, clientOverride *Client) (*DriftCheckSummary, error) {
	if db == nil {
		db = getDB()
	}
	cfg, err := GetOrCreateConfig(db)
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled || !cfg.DriftCheckEnabled {
		return &DriftCheckSummary{SkippedReason: "disabled"}, nil
	}
	if len(cfg.ParseAPIKeys()) == 0 {
		return &DriftCheckSummary{SkippedReason: "no_api_keys"}, nil
	}
	now := common.GetTimestamp()
	intervalSec := int64(cfg.DriftCheckIntervalMin) * 60
	if cfg.LastDriftCheckAt > 0 && now-cfg.LastDriftCheckAt < intervalSec {
		return &DriftCheckSummary{SkippedReason: "within_interval"}, nil
	}

	results, err := ProbePricing(ctx, db, "", SnapshotSourceScheduled, true, clientOverride)
	if err != nil {
		return nil, err
	}
	if err := db.Model(&ODHubConfig{}).Where("id = ?", SingletonConfigID).Updates(map[string]any{
		"last_drift_check_at": now,
		"updated_at":          now,
	}).Error; err != nil {
		return nil, err
	}
	_ = ReloadCacheWithDB(db)

	summary := &DriftCheckSummary{
		CheckedModels: len(results),
		DriftedModels: make([]string, 0),
	}
	for _, r := range results {
		if r.HasDrift {
			summary.DriftedModels = append(summary.DriftedModels, r.UpstreamModel)
		}
	}
	return summary, nil
}

// OverviewBreakdownRow summarizes tasks grouped by model and resolution.
type OverviewBreakdownRow struct {
	Model             string  `json:"model"`
	Resolution        string  `json:"resolution"`
	TaskCount         int     `json:"task_count"`
	SucceededCount    int     `json:"succeeded_count"`
	FailedCount       int     `json:"failed_count"`
	TotalSeconds      int     `json:"total_seconds"`
	SuccessRatePct    float64 `json:"success_rate_pct"`
	AvgLatencySeconds float64 `json:"avg_latency_seconds"`
	RevenueUSD        float64 `json:"revenue_usd"`
	EstimatedCostUSD  float64 `json:"estimated_cost_usd"`
	EstimatedProfit   float64 `json:"estimated_profit_usd"`
}

// OverviewStats aggregates runtime KPIs for Tab 4 ("OD 运行概览").
type OverviewStats struct {
	ManagedChannelID       int                    `json:"managed_channel_id"`
	StartTimestamp         int64                  `json:"start_timestamp"`
	EndTimestamp           int64                  `json:"end_timestamp"`
	TotalTasks             int                    `json:"total_tasks"`
	SucceededTasks         int                    `json:"succeeded_tasks"`
	FailedTasks            int                    `json:"failed_tasks"`
	InProgressTasks        int                    `json:"in_progress_tasks"`
	SuccessRatePct         float64                `json:"success_rate_pct"`
	TotalRevenueQuota      int64                  `json:"total_revenue_quota"`
	TotalRevenueUSD        float64                `json:"total_revenue_usd"`
	EstimatedUpstreamCost  float64                `json:"estimated_upstream_cost_usd"`
	EstimatedProfitUSD     float64                `json:"estimated_profit_usd"`
	EstimatedMarginPct     float64                `json:"estimated_margin_pct"`
	MonthEstimatedCostUSD  float64                `json:"month_estimated_cost_usd"`
	MonthlyBudgetReference float64                `json:"monthly_budget_reference_usd"`
	Breakdown              []OverviewBreakdownRow `json:"breakdown"`
	ConflictingModels      map[string][]string    `json:"conflicting_models,omitempty"`
}

func BuildOverviewStats(db *gorm.DB, startTS, endTS int64) (*OverviewStats, error) {
	if db == nil {
		db = getDB()
	}
	cfg, err := GetOrCreateConfig(db)
	if err != nil {
		return nil, err
	}
	models, err := ListModels(db)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	if endTS <= 0 {
		endTS = now.Unix()
	}
	if startTS <= 0 {
		startTS = endTS - 7*86400
		if startTS < 0 {
			startTS = 0
		}
	}
	if startTS > endTS {
		startTS, endTS = endTS, startTS
	}

	enabledPublicModels := make([]string, 0)
	modelByName := make(map[string]*ODHubModel)
	upstreamPricingCache := make(map[*ODHubModel]map[string]UpstreamSpecPrice, len(models))
	for _, m := range models {
		upstreamPricingCache[m] = m.GetUpstreamPricing()
		modelByName[m.UpstreamModel] = m
		if m.PublicModel != "" {
			existing, ok := modelByName[m.PublicModel]
			if !ok || (m.Enabled && m.AdapterSupported && !(existing.Enabled && existing.AdapterSupported)) {
				modelByName[m.PublicModel] = m
			}
		}
		if m.Enabled && m.AdapterSupported {
			enabledPublicModels = append(enabledPublicModels, m.PublicModel)
		}
	}

	conflicts, _ := FindConflictingChannels(db, cfg.ManagedChannelID, enabledPublicModels)

	stats := &OverviewStats{
		ManagedChannelID:       cfg.ManagedChannelID,
		StartTimestamp:         startTS,
		EndTimestamp:           endTS,
		MonthlyBudgetReference: MonthlyTopModelBudgetUSD,
		Breakdown:              []OverviewBreakdownRow{},
		ConflictingModels:      conflicts,
	}

	if cfg.ManagedChannelID <= 0 {
		return stats, nil
	}

	qpu := common.QuotaPerUnit
	if qpu <= 0 {
		qpu = 500000
	}

	var tasks []*model.Task
	if err := db.Select("id", "status", "quota", "submit_time", "finish_time", "properties", "private_data").
		Where("channel_id = ? AND submit_time >= ? AND submit_time <= ?", cfg.ManagedChannelID, startTS, endTS).
		Find(&tasks).Error; err != nil {
		return nil, err
	}

	type groupAcc struct {
		row          OverviewBreakdownRow
		latencySum   int64
		latencyCount int
	}
	accMap := make(map[string]*groupAcc)

	for _, t := range tasks {
		stats.TotalTasks++
		modelName := t.Properties.OriginModelName
		if modelName == "" {
			modelName = t.Properties.UpstreamModelName
		}
		if modelName == "" {
			modelName = Kling45ModelID
		}

		resolution, seconds := inferTaskSpec(t)
		key := modelName + "|" + resolution
		acc, ok := accMap[key]
		if !ok {
			acc = &groupAcc{
				row: OverviewBreakdownRow{
					Model:      modelName,
					Resolution: resolution,
				},
			}
			accMap[key] = acc
		}
		acc.row.TaskCount++

		switch t.Status {
		case model.TaskStatusSuccess:
			stats.SucceededTasks++
			acc.row.SucceededCount++
			acc.row.TotalSeconds += seconds
			stats.TotalRevenueQuota += int64(t.Quota)
			revUSD := float64(t.Quota) / qpu
			hubModel := modelByName[t.Properties.UpstreamModelName]
			if hubModel == nil {
				hubModel = modelByName[modelName]
			}
			costUSD := estimateTaskUpstreamCost(upstreamPricingCache[hubModel], resolution, seconds)
			acc.row.RevenueUSD += revUSD
			acc.row.EstimatedCostUSD += costUSD
			stats.EstimatedUpstreamCost += costUSD
			if t.FinishTime > 0 && t.SubmitTime > 0 && t.FinishTime >= t.SubmitTime {
				acc.latencySum += t.FinishTime - t.SubmitTime
				acc.latencyCount++
			}
		case model.TaskStatusFailure:
			stats.FailedTasks++
			acc.row.FailedCount++
		default:
			stats.InProgressTasks++
		}
	}

	stats.TotalRevenueUSD = round6(float64(stats.TotalRevenueQuota) / qpu)
	stats.EstimatedUpstreamCost = round6(stats.EstimatedUpstreamCost)
	stats.EstimatedProfitUSD = round6(stats.TotalRevenueUSD - stats.EstimatedUpstreamCost)
	if finished := stats.SucceededTasks + stats.FailedTasks; finished > 0 {
		stats.SuccessRatePct = math.Round((float64(stats.SucceededTasks)/float64(finished))*10000) / 100
	}
	if stats.TotalRevenueUSD > 0 {
		stats.EstimatedMarginPct = math.Round((stats.EstimatedProfitUSD/stats.TotalRevenueUSD)*10000) / 100
	}

	rows := make([]OverviewBreakdownRow, 0, len(accMap))
	for _, acc := range accMap {
		r := acc.row
		if rowFinished := r.SucceededCount + r.FailedCount; rowFinished > 0 {
			r.SuccessRatePct = math.Round((float64(r.SucceededCount)/float64(rowFinished))*10000) / 100
		}
		if acc.latencyCount > 0 {
			r.AvgLatencySeconds = math.Round((float64(acc.latencySum)/float64(acc.latencyCount))*10) / 10
		}
		r.RevenueUSD = round6(r.RevenueUSD)
		r.EstimatedCostUSD = round6(r.EstimatedCostUSD)
		r.EstimatedProfit = round6(r.RevenueUSD - r.EstimatedCostUSD)
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Model != rows[j].Model {
			return rows[i].Model < rows[j].Model
		}
		return rows[i].Resolution < rows[j].Resolution
	})
	stats.Breakdown = rows

	// Compute current calendar month estimated upstream spend for budget awareness ($1,200 Top Model pool).
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Unix()
	var monthTasks []*model.Task
	if err := db.Select("id", "status", "quota", "submit_time", "finish_time", "properties", "private_data").
		Where("channel_id = ? AND status = ? AND submit_time >= ?", cfg.ManagedChannelID, model.TaskStatusSuccess, monthStart).
		Find(&monthTasks).Error; err == nil {
		monthCost := 0.0
		for _, t := range monthTasks {
			modelName := t.Properties.OriginModelName
			if modelName == "" {
				modelName = t.Properties.UpstreamModelName
			}
			hubModel := modelByName[t.Properties.UpstreamModelName]
			if hubModel == nil {
				hubModel = modelByName[modelName]
			}
			resolution, seconds := inferTaskSpec(t)
			monthCost += estimateTaskUpstreamCost(upstreamPricingCache[hubModel], resolution, seconds)
		}
		stats.MonthEstimatedCostUSD = round6(monthCost)
	}

	return stats, nil
}

func inferTaskSpec(t *model.Task) (resolution string, seconds int) {
	resolution = "1080p"
	seconds = Kling45DefaultDuration
	if t == nil || t.PrivateData.BillingContext == nil {
		return resolution, seconds
	}
	ratios := t.PrivateData.BillingContext.OtherRatios
	if sec, ok := ratios["seconds"]; ok && isPositiveFinite(sec) && sec <= float64(relaycommon.MaxTaskDurationSeconds) {
		seconds = int(math.Round(sec))
	}
	if spec := strings.TrimSpace(t.PrivateData.BillingContext.BillingSpec); spec != "" {
		resolution = spec
	} else if resRatio, ok := ratios["resolution"]; ok && resRatio > 0 {
		if math.Abs(resRatio-1.0) < 0.0001 {
			resolution = "1080p"
		} else {
			resolution = "480p"
		}
	}
	return resolution, seconds
}

func estimateTaskUpstreamCost(up map[string]UpstreamSpecPrice, resolution string, seconds int) float64 {
	if len(up) > 0 {
		if spec, ok := up[resolution]; ok && (spec.USD > 0 || spec.WaiverApplied) {
			return spec.USD * float64(seconds)
		}
	}
	unitUSD := Kling45Default1080pUSD
	if resolution == "480p" {
		unitUSD = Kling45Default480pUSD
	}
	return unitUSD * float64(seconds)
}

func round6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
