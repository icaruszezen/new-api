package odhub

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"

	"gorm.io/gorm"
)

const (
	DefaultBaseURL           = "https://amr-link.open-design.ai"
	DefaultDriftIntervalMin  = 360
	MinDriftIntervalMin      = 30
	MaxDriftIntervalMin      = 10080
	DefaultDriftThresholdPct = 1.0
	DefaultMarkupMultiplier  = 1.2
	BillingModeMarkup        = "markup"
	BillingModeManual        = "manual"
	SnapshotSourceManual     = "manual"
	SnapshotSourceScheduled  = "scheduled"
	SingletonConfigID        = uint(1)
	MonthlyTopModelBudgetUSD = 1200.0
)

var (
	hubDBMu sync.RWMutex
	hubDB   *gorm.DB
)

func setDB(db *gorm.DB) {
	hubDBMu.Lock()
	hubDB = db
	hubDBMu.Unlock()
}

func getDB() *gorm.DB {
	hubDBMu.RLock()
	db := hubDB
	hubDBMu.RUnlock()
	if db != nil {
		return db
	}
	return model.DB
}

// ODHubConfig stores singleton global configuration for the OpenDesign Hub.
type ODHubConfig struct {
	ID                    uint    `json:"id" gorm:"primaryKey"`
	Enabled               bool    `json:"enabled" gorm:"not null"`
	BaseURL               string  `json:"base_url" gorm:"type:varchar(255);not null"`
	APIKeys               string  `json:"-" gorm:"type:text;not null"`
	Proxy                 string  `json:"proxy" gorm:"type:varchar(255)"`
	ManagedChannelID      int     `json:"managed_channel_id" gorm:"index"`
	ChannelPriority       int64   `json:"channel_priority" gorm:"type:bigint"`
	ChannelWeight         uint    `json:"channel_weight"`
	DriftCheckEnabled     bool    `json:"drift_check_enabled" gorm:"not null"`
	DriftCheckIntervalMin int     `json:"drift_check_interval_min" gorm:"not null"`
	DriftThresholdPct     float64 `json:"drift_threshold_pct" gorm:"not null"`
	LastCatalogSyncAt     int64   `json:"last_catalog_sync_at" gorm:"type:bigint"`
	LastDriftCheckAt      int64   `json:"last_drift_check_at" gorm:"type:bigint"`
	UpdatedAt             int64   `json:"updated_at" gorm:"type:bigint"`
}

func (ODHubConfig) TableName() string {
	return "od_hub_configs"
}

func (c *ODHubConfig) Normalize() {
	if c.ID == 0 {
		c.ID = SingletonConfigID
	}
	c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if c.BaseURL == "" {
		c.BaseURL = DefaultBaseURL
	}
	c.Proxy = strings.TrimSpace(c.Proxy)
	c.APIKeys = strings.Join(NormalizeAPIKeyLines(c.APIKeys), "\n")
	if c.DriftCheckIntervalMin <= 0 {
		c.DriftCheckIntervalMin = DefaultDriftIntervalMin
	}
	if c.DriftCheckIntervalMin < MinDriftIntervalMin {
		c.DriftCheckIntervalMin = MinDriftIntervalMin
	}
	if c.DriftCheckIntervalMin > MaxDriftIntervalMin {
		c.DriftCheckIntervalMin = MaxDriftIntervalMin
	}
	if c.DriftThresholdPct <= 0 || !isPositiveFinite(c.DriftThresholdPct) {
		c.DriftThresholdPct = DefaultDriftThresholdPct
	}
}

func (c *ODHubConfig) ParseAPIKeys() []string {
	if c == nil {
		return nil
	}
	return NormalizeAPIKeyLines(c.APIKeys)
}

func (c *ODHubConfig) MaskAPIKeys() []string {
	keys := c.ParseAPIKeys()
	masked := make([]string, 0, len(keys))
	for _, k := range keys {
		masked = append(masked, MaskAPIKey(k))
	}
	return masked
}

// NormalizeAPIKeyLines trims whitespace, removes empty lines, and deduplicates
// keys while preserving their order.
func NormalizeAPIKeyLines(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	seen := make(map[string]struct{}, len(lines))
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		k := strings.TrimSpace(line)
		if k == "" {
			continue
		}
		if _, exists := seen[k]; exists {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, k)
	}
	return out
}

// MaskAPIKey masks an API key so plaintext secrets are never exposed over admin APIs.
func MaskAPIKey(key string) string {
	k := strings.TrimSpace(key)
	n := len(k)
	if n == 0 {
		return ""
	}
	if n <= 8 {
		return strings.Repeat("*", n)
	}
	prefixLen := 10
	if n < 18 {
		prefixLen = 4
	}
	return k[:prefixLen] + "..." + k[n-4:]
}

// UpstreamSpecPrice stores one probed upstream pricing tier.
type UpstreamSpecPrice struct {
	SpecKey        string  `json:"spec_key"`
	Label          string  `json:"label"`
	Unit           string  `json:"unit"`
	USD            float64 `json:"usd"`
	Credits        int64   `json:"credits"`
	WaiverApplied  bool    `json:"waiver_applied"`
	PriceVersion   string  `json:"price_version,omitempty"`
	QuoteExpiresAt string  `json:"quote_expires_at,omitempty"`
}

// PriceDriftEntry records the difference between previous and current upstream prices.
type PriceDriftEntry struct {
	OldUSD float64 `json:"old"`
	NewUSD float64 `json:"new"`
	Pct    float64 `json:"pct"`
}

// ODHubModel stores per-model routing, groups, and site/upstream pricing.
type ODHubModel struct {
	ID                  uint    `json:"id" gorm:"primaryKey"`
	UpstreamModel       string  `json:"upstream_model" gorm:"type:varchar(128);uniqueIndex;not null"`
	PublicModel         string  `json:"public_model" gorm:"type:varchar(128);index;not null"`
	DisplayName         string  `json:"display_name" gorm:"type:varchar(128)"`
	MediaKind           string  `json:"media_kind" gorm:"type:varchar(32);not null"`
	AdapterSupported    bool    `json:"adapter_supported" gorm:"not null"`
	Enabled             bool    `json:"enabled" gorm:"not null"`
	GroupsJSON          string  `json:"-" gorm:"type:text;not null"`
	BillingMode         string  `json:"billing_mode" gorm:"type:varchar(32);not null"`
	MarkupMultiplier    float64 `json:"markup_multiplier" gorm:"not null"`
	SitePricingJSON     string  `json:"-" gorm:"type:text;not null"`
	UpstreamPricingJSON string  `json:"-" gorm:"type:text"`
	BaselinePricingJSON string  `json:"-" gorm:"type:text"`
	CapabilitiesJSON    string  `json:"-" gorm:"type:text"`
	HasPriceDrift       bool    `json:"has_price_drift" gorm:"not null"`
	PriceDriftSummary   string  `json:"-" gorm:"type:text"`
	LastPriceProbeAt    int64   `json:"last_price_probe_at" gorm:"type:bigint"`
	UpdatedAt           int64   `json:"updated_at" gorm:"type:bigint"`
}

func (ODHubModel) TableName() string {
	return "od_hub_models"
}

func (m *ODHubModel) GetGroups() []string {
	var groups []string
	if strings.TrimSpace(m.GroupsJSON) != "" {
		_ = common.UnmarshalJsonStr(m.GroupsJSON, &groups)
	}
	return normalizeStringSlice(groups)
}

func (m *ODHubModel) SetGroups(groups []string) {
	cleaned := normalizeStringSlice(groups)
	b, err := common.Marshal(cleaned)
	if err != nil {
		m.GroupsJSON = "[]"
		return
	}
	m.GroupsJSON = string(b)
}

func (m *ODHubModel) GetSitePricing() map[string]float64 {
	out := make(map[string]float64)
	if strings.TrimSpace(m.SitePricingJSON) != "" {
		_ = common.UnmarshalJsonStr(m.SitePricingJSON, &out)
	}
	return out
}

func (m *ODHubModel) SetSitePricing(prices map[string]float64) {
	if prices == nil {
		prices = map[string]float64{}
	}
	b, err := common.Marshal(prices)
	if err != nil {
		m.SitePricingJSON = "{}"
		return
	}
	m.SitePricingJSON = string(b)
}

func (m *ODHubModel) GetUpstreamPricing() map[string]UpstreamSpecPrice {
	out := make(map[string]UpstreamSpecPrice)
	if strings.TrimSpace(m.UpstreamPricingJSON) != "" {
		_ = common.UnmarshalJsonStr(m.UpstreamPricingJSON, &out)
	}
	return out
}

func (m *ODHubModel) SetUpstreamPricing(prices map[string]UpstreamSpecPrice) {
	if prices == nil {
		prices = map[string]UpstreamSpecPrice{}
	}
	b, err := common.Marshal(prices)
	if err != nil {
		m.UpstreamPricingJSON = "{}"
		return
	}
	m.UpstreamPricingJSON = string(b)
}

func (m *ODHubModel) GetBaselinePricing() map[string]UpstreamSpecPrice {
	out := make(map[string]UpstreamSpecPrice)
	if strings.TrimSpace(m.BaselinePricingJSON) != "" {
		_ = common.UnmarshalJsonStr(m.BaselinePricingJSON, &out)
	}
	return out
}

func (m *ODHubModel) SetBaselinePricing(prices map[string]UpstreamSpecPrice) {
	if prices == nil {
		prices = map[string]UpstreamSpecPrice{}
	}
	b, err := common.Marshal(prices)
	if err != nil {
		m.BaselinePricingJSON = "{}"
		return
	}
	m.BaselinePricingJSON = string(b)
}

func (m *ODHubModel) GetPriceDrift() map[string]PriceDriftEntry {
	out := make(map[string]PriceDriftEntry)
	if strings.TrimSpace(m.PriceDriftSummary) != "" {
		_ = common.UnmarshalJsonStr(m.PriceDriftSummary, &out)
	}
	return out
}

func (m *ODHubModel) SetPriceDrift(drift map[string]PriceDriftEntry) {
	if len(drift) == 0 {
		m.PriceDriftSummary = ""
		return
	}
	b, err := common.Marshal(drift)
	if err != nil {
		m.PriceDriftSummary = ""
		return
	}
	m.PriceDriftSummary = string(b)
}

func (m *ODHubModel) GetCapabilities() map[string]any {
	out := make(map[string]any)
	if strings.TrimSpace(m.CapabilitiesJSON) != "" {
		_ = common.UnmarshalJsonStr(m.CapabilitiesJSON, &out)
	}
	return out
}

func (m *ODHubModel) SetCapabilities(caps map[string]any) {
	if caps == nil {
		m.CapabilitiesJSON = "{}"
		return
	}
	b, err := common.Marshal(caps)
	if err != nil {
		m.CapabilitiesJSON = "{}"
		return
	}
	m.CapabilitiesJSON = string(b)
}

// ODHubPriceSnapshot stores historical upstream price probe records.
type ODHubPriceSnapshot struct {
	ID            uint   `json:"id" gorm:"primaryKey"`
	UpstreamModel string `json:"upstream_model" gorm:"type:varchar(128);index;not null"`
	ProbedAt      int64  `json:"probed_at" gorm:"type:bigint;index;not null"`
	Source        string `json:"source" gorm:"type:varchar(32);not null"`
	PricingJSON   string `json:"-" gorm:"type:text;not null"`
	DiffJSON      string `json:"-" gorm:"type:text"`
	HasDrift      bool   `json:"has_drift" gorm:"not null"`
}

func (ODHubPriceSnapshot) TableName() string {
	return "od_hub_price_snapshots"
}

func AutoMigrate(db *gorm.DB) error {
	if db == nil {
		return errors.New("database is nil")
	}
	return db.AutoMigrate(&ODHubConfig{}, &ODHubModel{}, &ODHubPriceSnapshot{})
}

func GetOrCreateConfig(db *gorm.DB) (*ODHubConfig, error) {
	if db == nil {
		db = getDB()
	}
	if db == nil {
		return nil, errors.New("database is nil")
	}
	var cfg ODHubConfig
	err := db.Where("id = ?", SingletonConfigID).First(&cfg).Error
	if err == nil {
		cfg.Normalize()
		return &cfg, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	cfg = ODHubConfig{
		ID:                    SingletonConfigID,
		Enabled:               false,
		BaseURL:               DefaultBaseURL,
		APIKeys:               "",
		DriftCheckEnabled:     false,
		DriftCheckIntervalMin: DefaultDriftIntervalMin,
		DriftThresholdPct:     DefaultDriftThresholdPct,
		UpdatedAt:             common.GetTimestamp(),
	}
	cfg.Normalize()
	if err := db.Create(&cfg).Error; err != nil {
		// Handle concurrent creation race gracefully.
		if retryErr := db.Where("id = ?", SingletonConfigID).First(&cfg).Error; retryErr == nil {
			cfg.Normalize()
			return &cfg, nil
		}
		return nil, err
	}
	return &cfg, nil
}

func SaveConfig(db *gorm.DB, cfg *ODHubConfig) error {
	if db == nil {
		db = getDB()
	}
	cfg.Normalize()
	cfg.UpdatedAt = common.GetTimestamp()
	return db.Save(cfg).Error
}

func SeedBuiltInProfiles(db *gorm.DB) error {
	if db == nil {
		db = getDB()
	}
	if db == nil {
		return errors.New("database is nil")
	}

	profiles := ListProfiles()
	for _, p := range profiles {
		var existing ODHubModel
		err := db.Where("upstream_model = ?", p.UpstreamModelID()).First(&existing).Error
		if err == nil {
			changed := false
			if !existing.AdapterSupported {
				existing.AdapterSupported = true
				changed = true
			}
			if existing.MediaKind == "" {
				existing.MediaKind = string(p.MediaKind())
				changed = true
			}
			if existing.DisplayName == "" {
				existing.DisplayName = p.DisplayName()
				changed = true
			}
			if len(existing.GetSitePricing()) == 0 {
				existing.SetSitePricing(p.DefaultSitePricing())
				changed = true
			}
			if len(existing.GetCapabilities()) == 0 {
				existing.SetCapabilities(p.DefaultCapabilities())
				changed = true
			}
			if changed {
				existing.UpdatedAt = common.GetTimestamp()
				if saveErr := db.Save(&existing).Error; saveErr != nil {
					return saveErr
				}
			}
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		m := ODHubModel{
			UpstreamModel:    p.UpstreamModelID(),
			PublicModel:      p.UpstreamModelID(),
			DisplayName:      p.DisplayName(),
			MediaKind:        string(p.MediaKind()),
			AdapterSupported: true,
			Enabled:          false,
			BillingMode:      BillingModeMarkup,
			MarkupMultiplier: DefaultMarkupMultiplier,
			UpdatedAt:        common.GetTimestamp(),
		}
		m.SetGroups([]string{"default"})
		m.SetSitePricing(p.DefaultSitePricing())
		m.SetCapabilities(p.DefaultCapabilities())
		if err := db.Create(&m).Error; err != nil {
			// Handle concurrent startup race across multi-node replicas gracefully.
			if retryErr := db.Where("upstream_model = ?", p.UpstreamModelID()).First(&existing).Error; retryErr == nil {
				continue
			}
			return err
		}
	}
	return nil
}

func ListModels(db *gorm.DB) ([]*ODHubModel, error) {
	if db == nil {
		db = getDB()
	}
	var models []*ODHubModel
	err := db.Order("adapter_supported desc, enabled desc, upstream_model asc").Find(&models).Error
	if err != nil {
		return nil, err
	}
	for _, m := range models {
		m.AdapterSupported = IsProfileSupported(m.UpstreamModel)
	}
	return models, nil
}

func GetModelByUpstream(db *gorm.DB, upstreamModel string) (*ODHubModel, error) {
	if db == nil {
		db = getDB()
	}
	var m ODHubModel
	if err := db.Where("upstream_model = ?", strings.TrimSpace(upstreamModel)).First(&m).Error; err != nil {
		return nil, err
	}
	m.AdapterSupported = IsProfileSupported(m.UpstreamModel)
	return &m, nil
}

func SaveModel(db *gorm.DB, m *ODHubModel) error {
	if db == nil {
		db = getDB()
	}
	m.AdapterSupported = IsProfileSupported(m.UpstreamModel)
	if !m.AdapterSupported {
		m.Enabled = false
	}
	if m.BillingMode != BillingModeManual && m.BillingMode != BillingModeMarkup {
		m.BillingMode = BillingModeMarkup
	}
	if !isPositiveFinite(m.MarkupMultiplier) {
		m.MarkupMultiplier = DefaultMarkupMultiplier
	}
	m.UpdatedAt = common.GetTimestamp()
	return db.Save(m).Error
}

func CreatePriceSnapshot(db *gorm.DB, snap *ODHubPriceSnapshot) error {
	if db == nil {
		db = getDB()
	}
	if snap.ProbedAt == 0 {
		snap.ProbedAt = common.GetTimestamp()
	}
	return db.Create(snap).Error
}

func GetLatestPriceSnapshot(db *gorm.DB, upstreamModel string) (*ODHubPriceSnapshot, error) {
	if db == nil {
		db = getDB()
	}
	var snap ODHubPriceSnapshot
	err := db.Where("upstream_model = ?", upstreamModel).Order("probed_at desc, id desc").First(&snap).Error
	if err != nil {
		return nil, err
	}
	return &snap, nil
}

func ListPriceSnapshots(db *gorm.DB, upstreamModel string, limit int) ([]*ODHubPriceSnapshot, error) {
	if db == nil {
		db = getDB()
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	query := db.Model(&ODHubPriceSnapshot{}).Order("probed_at desc, id desc").Limit(limit)
	if strings.TrimSpace(upstreamModel) != "" {
		query = query.Where("upstream_model = ?", strings.TrimSpace(upstreamModel))
	}
	var snaps []*ODHubPriceSnapshot
	if err := query.Find(&snaps).Error; err != nil {
		return nil, err
	}
	return snaps, nil
}

// GetCacheVersion returns the latest modification timestamp across od_hub_configs and od_hub_models.
func GetCacheVersion(db *gorm.DB) (int64, error) {
	if db == nil {
		db = getDB()
	}
	var cfgMax int64
	if err := db.Model(&ODHubConfig{}).Select("COALESCE(MAX(updated_at), 0)").Scan(&cfgMax).Error; err != nil {
		return 0, err
	}
	var modelMax int64
	if err := db.Model(&ODHubModel{}).Select("COALESCE(MAX(updated_at), 0)").Scan(&modelMax).Error; err != nil {
		return 0, err
	}
	if modelMax > cfgMax {
		return modelMax, nil
	}
	return cfgMax, nil
}

// FindConflictingChannels finds other enabled channels (excluding managedChannelID)
// that also advertise any of the given public model names.
func FindConflictingChannels(db *gorm.DB, managedChannelID int, publicModels []string) (map[string][]string, error) {
	if db == nil {
		db = getDB()
	}
	result := make(map[string][]string)
	if len(publicModels) == 0 {
		return result, nil
	}
	modelSet := make(map[string]struct{}, len(publicModels))
	for _, m := range publicModels {
		if trimmed := strings.TrimSpace(m); trimmed != "" {
			modelSet[trimmed] = struct{}{}
		}
	}
	var channels []*model.Channel
	query := db.Select("id", "name", "models", "status", "type").Where("status = ?", common.ChannelStatusEnabled)
	if managedChannelID > 0 {
		query = query.Where("id <> ?", managedChannelID)
	}
	if err := query.Find(&channels).Error; err != nil {
		return nil, err
	}
	for _, ch := range channels {
		for _, cm := range ch.GetModels() {
			cm = strings.TrimSpace(cm)
			if _, ok := modelSet[cm]; ok {
				label := fmt.Sprintf("#%d %s (%s)", ch.Id, ch.Name, constant.GetChannelTypeName(ch.Type))
				result[cm] = append(result[cm], label)
			}
		}
	}
	return result, nil
}

func normalizeStringSlice(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}
