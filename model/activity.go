package model

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ActivityConfigSingletonId = 1

	ActivityPrizeTypeManual = "manual"
	ActivityPrizeTypeQuota  = "quota"
	ActivityPrizeTypeThanks = "thanks"

	ActivityClaimStatusNone       = 0
	ActivityClaimStatusPending    = 1
	ActivityClaimStatusClaimed    = 2
	ActivityClaimStatusAutoIssued = 3

	ActivityPhaseDisabled = "disabled"
	ActivityPhaseUpcoming = "upcoming"
	ActivityPhaseActive   = "active"
	ActivityPhaseEnded    = "ended"

	ActivityChanceSourceDailyFree   = "daily_free"
	ActivityChanceSourceBonus       = "bonus"
	ActivityChanceSourceInvite      = "invite"
	ActivityChanceSourceTopup       = "topup"
	ActivityChanceSourceRedemption  = "redemption"
	ActivityChanceSourceAdminAdjust = "admin_adjust"

	ActivityRechargeSourceTopup      = "topup"
	ActivityRechargeSourceRedemption = "redemption"

	ActivityInviteStatusPending = "pending"
	ActivityInviteStatusGranted = "granted"

	ActivityFreeIneligibleEmailRequired = "email_required"
	ActivityFreeIneligibleAccountAge    = "account_age"
	ActivityFreeIneligibleTopupRequired = "topup_required"

	ActivityTotalProbabilityBps   = 10000
	ActivityMaxPrizes             = 24
	ActivityMaxAdjustDelta        = 10000
	ActivityMaxDailyFreeDraws     = 1000
	ActivityMaxRewardDraws        = 1000
	ActivityMaxCapDraws           = 100000
	ActivityMaxFreeMinAccountDays = 3650

	activityStatusCacheTTL       = 5 * time.Second
	activityImageCacheMaxEntries = 32
	activityImageCacheMaxBytes   = 32 << 20
)

var (
	ErrActivityDisabled         = errors.New("activity is not enabled")
	ErrActivityNotStarted       = errors.New("activity has not started yet")
	ErrActivityEnded            = errors.New("activity has ended")
	ErrActivityInvalidPrizePool = errors.New("invalid activity prize pool")
	ErrActivityPrizeConflict    = errors.New("activity prize configuration or stock changed")
	ErrActivityNoDrawChances    = errors.New("no draw chances remaining")
	ErrActivityRecordNotFound   = errors.New("activity draw record not found")
	ErrActivityInvalidClaimOp   = errors.New("invalid activity claim operation")
	ErrActivityImageNotFound    = errors.New("activity prize image not found")
	ErrActivityUserNotFound     = errors.New("activity target user not found")
	ErrActivityUserDisabled     = errors.New("activity user is disabled")
	ErrActivityInsufficientDraw = errors.New("user has insufficient bonus draws to deduct")
	ErrActivityInvalidDelta     = errors.New("invalid draw adjustment delta")
)

// ActivityI18nError wraps a sentinel activity error with a backend i18n message
// key and optional template arguments so controllers can return localized copy
// while preserving errors.Is matching on Base.
type ActivityI18nError struct {
	Base error
	Key  string
	Data map[string]any
}

func NewActivityI18nError(base error, key string, data map[string]any) error {
	return &ActivityI18nError{Base: base, Key: key, Data: data}
}

func (e *ActivityI18nError) Error() string {
	if e == nil {
		return ""
	}
	if e.Key != "" {
		return fmt.Sprintf("%v: %s", e.Base, e.Key)
	}
	if e.Base != nil {
		return e.Base.Error()
	}
	return ""
}

func (e *ActivityI18nError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Base
}

const activityRedeemAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

var activityHexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type ActivityConfig struct {
	Id                     int    `json:"id" gorm:"primaryKey"`
	RoundId                int    `json:"round_id" gorm:"type:int;default:1"`
	Visible                bool   `json:"visible"`
	MenuTitle              string `json:"menu_title" gorm:"type:varchar(64)"`
	Title                  string `json:"title" gorm:"type:varchar(128)"`
	RulesMarkdown          string `json:"rules_markdown" gorm:"type:text"`
	StartTime              int64  `json:"start_time" gorm:"bigint;default:0"`
	EndTime                int64  `json:"end_time" gorm:"bigint;default:0"`
	DailyFreeDraws         int    `json:"daily_free_draws" gorm:"type:int;default:0"`
	FreeDrawRequireEmail   bool   `json:"free_draw_require_email"`
	FreeDrawMinAccountDays int    `json:"free_draw_min_account_days" gorm:"type:int;default:0"`
	FreeDrawMinTopupQuota  int    `json:"free_draw_min_topup_quota" gorm:"type:int;default:0"`
	InviteRewardDraws      int    `json:"invite_reward_draws" gorm:"type:int;default:0"`
	InviteRequireTopup     bool   `json:"invite_require_topup"`
	InviteTopupMinQuota    int    `json:"invite_topup_min_quota" gorm:"type:int;default:0"`
	InviteMaxDraws         int    `json:"invite_max_draws" gorm:"type:int;default:0"`
	TopupThresholdQuota    int    `json:"topup_threshold_quota" gorm:"type:int;default:0"`
	TopupRewardDraws       int    `json:"topup_reward_draws" gorm:"type:int;default:0"`
	TopupMaxDraws            int    `json:"topup_max_draws" gorm:"type:int;default:0"`
	CountRedemptionAsTopup   bool   `json:"count_redemption_as_topup"`
	FallbackPrizeEnabled     bool   `json:"fallback_prize_enabled"`
	FallbackPrizeName        string `json:"fallback_prize_name" gorm:"type:varchar(128)"`
	FallbackPrizeDescription string `json:"fallback_prize_description" gorm:"type:varchar(512)"`
	FallbackPrizeMinQuota    int    `json:"fallback_prize_min_quota" gorm:"type:int;default:0"`
	FallbackPrizeMaxQuota    int    `json:"fallback_prize_max_quota" gorm:"type:int;default:0"`
	UpdatedTime              int64  `json:"updated_time" gorm:"bigint;default:0"`
	UpdatedBy                int    `json:"updated_by" gorm:"type:int;default:0"`
}

type ActivityFallbackPrizeConfig struct {
	Enabled     bool   `json:"enabled"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MinQuota    int    `json:"min_quota"`
	MaxQuota    int    `json:"max_quota"`
}

func (c *ActivityConfig) FallbackPrizeConfig() ActivityFallbackPrizeConfig {
	if c == nil {
		return ActivityFallbackPrizeConfig{}
	}
	return ActivityFallbackPrizeConfig{
		Enabled:     c.FallbackPrizeEnabled,
		Name:        c.FallbackPrizeName,
		Description: c.FallbackPrizeDescription,
		MinQuota:    c.FallbackPrizeMinQuota,
		MaxQuota:    c.FallbackPrizeMaxQuota,
	}
}

func (ActivityConfig) TableName() string {
	return "activity_configs"
}

func (c *ActivityConfig) PhaseAt(now int64) string {
	if c == nil || !c.Visible {
		return ActivityPhaseDisabled
	}
	if c.StartTime > 0 && now < c.StartTime {
		return ActivityPhaseUpcoming
	}
	if c.EndTime > 0 && now > c.EndTime {
		return ActivityPhaseEnded
	}
	return ActivityPhaseActive
}

type ActivityPrize struct {
	Id              int     `json:"id" gorm:"primaryKey;autoIncrement"`
	Name            string  `json:"name" gorm:"type:varchar(128);not null"`
	Description     string  `json:"description" gorm:"type:varchar(512)"`
	Type            string  `json:"type" gorm:"type:varchar(32);not null"`
	Quota           int     `json:"quota" gorm:"type:int;default:0"`
	ProbabilityBps  int     `json:"probability_bps" gorm:"type:int;not null"`
	Probability     float64 `json:"probability" gorm:"-"`
	TotalStock      int     `json:"total_stock" gorm:"type:int"`
	RemainingStock  int     `json:"remaining_stock" gorm:"type:int"`
	UnlimitedStock  bool    `json:"unlimited_stock" gorm:"-"`
	ImageId         int     `json:"image_id" gorm:"type:int;default:0"`
	Color           string  `json:"color" gorm:"type:varchar(32)"`
	SortOrder       int     `json:"sort_order" gorm:"type:int;default:0;index"`
	Version         int64   `json:"version" gorm:"bigint;default:1"`
	CreatedTime     int64   `json:"created_time" gorm:"bigint"`
	UpdatedTime     int64   `json:"updated_time" gorm:"bigint"`
	ExpectedVersion *int64  `json:"-" gorm:"-"`
	StockDelta      *int    `json:"-" gorm:"-"`
	StockEdited     bool    `json:"-" gorm:"-"`
}

func (ActivityPrize) TableName() string {
	return "activity_prizes"
}

func (p *ActivityPrize) hydrateDerived() {
	p.Probability = float64(p.ProbabilityBps) / 100.0
	p.UnlimitedStock = p.Type == ActivityPrizeTypeThanks || p.TotalStock < 0
	if p.Version <= 0 {
		p.Version = 1
	}
}

type ActivityPrizeImage struct {
	Id          int    `json:"id" gorm:"primaryKey;autoIncrement"`
	MimeType    string `json:"mime_type" gorm:"type:varchar(32)"`
	Size        int    `json:"size"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Sha256      string `json:"-" gorm:"type:varchar(64);index"`
	Data        []byte `json:"-"`
	CreatedBy   int    `json:"created_by" gorm:"type:int;default:0"`
	CreatedTime int64  `json:"created_time" gorm:"bigint"`
}

func (ActivityPrizeImage) TableName() string {
	return "activity_prize_images"
}

type ActivityUserRoundState struct {
	Id                   int   `json:"id" gorm:"primaryKey;autoIncrement"`
	RoundId              int   `json:"round_id" gorm:"type:int;not null;uniqueIndex:idx_activity_round_user"`
	UserId               int   `json:"user_id" gorm:"type:int;not null;uniqueIndex:idx_activity_round_user;index"`
	BonusDraws           int   `json:"bonus_draws" gorm:"type:int;default:0"`
	InviteDrawsAwarded   int   `json:"invite_draws_awarded" gorm:"type:int;default:0"`
	TopupCumulativeQuota int64 `json:"topup_cumulative_quota" gorm:"bigint;default:0"`
	TopupPendingQuota    int64 `json:"topup_pending_quota" gorm:"bigint;default:0"`
	TopupDrawsAwarded    int   `json:"topup_draws_awarded" gorm:"type:int;default:0"`
	TotalDrawsUsed       int   `json:"total_draws_used" gorm:"type:int;default:0"`
	Version              int64 `json:"-" gorm:"bigint;default:1"`
	UpdatedTime          int64 `json:"updated_time" gorm:"bigint"`
}

func (ActivityUserRoundState) TableName() string {
	return "activity_user_round_states"
}

// ActivityDailyUsage tracks daily free spins per (user_id, draw_date) globally across rounds
// so starting a new activity round on the same day does not double-grant free spins.
type ActivityDailyUsage struct {
	Id          int    `json:"id" gorm:"primaryKey;autoIncrement"`
	RoundId     int    `json:"round_id" gorm:"type:int;not null;index"`
	UserId      int    `json:"user_id" gorm:"type:int;not null;uniqueIndex:idx_activity_daily_usage_user_date"`
	DrawDate    string `json:"draw_date" gorm:"type:varchar(10);not null;uniqueIndex:idx_activity_daily_usage_user_date"`
	FreeUsed    int    `json:"free_used" gorm:"type:int;default:0"`
	UpdatedTime int64  `json:"updated_time" gorm:"bigint"`
}

func (ActivityDailyUsage) TableName() string {
	return "activity_daily_usages"
}

type ActivityInviteGrant struct {
	Id              int    `json:"id" gorm:"primaryKey;autoIncrement"`
	RoundId         int    `json:"round_id" gorm:"type:int;not null;uniqueIndex:idx_activity_invite_grant"`
	InviterId       int    `json:"inviter_id" gorm:"type:int;not null;index"`
	InviteeId       int    `json:"invitee_id" gorm:"type:int;not null;uniqueIndex:idx_activity_invite_grant"`
	Status          string `json:"status" gorm:"type:varchar(16);not null;index"`
	QualifyingQuota int64  `json:"qualifying_quota" gorm:"bigint;default:0"`
	DrawsAwarded    int    `json:"draws_awarded" gorm:"type:int;default:0"`
	TriggerType     string `json:"trigger_type" gorm:"type:varchar(16)"`
	CreatedTime     int64  `json:"created_time" gorm:"bigint"`
	UpdatedTime     int64  `json:"updated_time" gorm:"bigint"`
}

func (ActivityInviteGrant) TableName() string {
	return "activity_invite_grants"
}

type ActivityTopupGrant struct {
	Id           int    `json:"id" gorm:"primaryKey;autoIncrement"`
	RoundId      int    `json:"round_id" gorm:"type:int;not null;uniqueIndex:idx_activity_topup_grant"`
	UserId       int    `json:"user_id" gorm:"type:int;not null;index"`
	SourceType   string `json:"source_type" gorm:"type:varchar(16);not null;uniqueIndex:idx_activity_topup_grant"`
	SourceRef    string `json:"source_ref" gorm:"type:varchar(255);not null;uniqueIndex:idx_activity_topup_grant"`
	Quota        int64  `json:"quota" gorm:"bigint;not null"`
	DrawsAwarded int    `json:"draws_awarded" gorm:"type:int;default:0"`
	CreatedTime  int64  `json:"created_time" gorm:"bigint"`
}

func (ActivityTopupGrant) TableName() string {
	return "activity_topup_grants"
}

type ActivityChanceLog struct {
	Id           int    `json:"id" gorm:"primaryKey;autoIncrement"`
	RoundId      int    `json:"round_id" gorm:"type:int;not null;index"`
	UserId       int    `json:"user_id" gorm:"type:int;not null;index"`
	Delta        int    `json:"delta" gorm:"type:int;not null"`
	Source       string `json:"source" gorm:"type:varchar(32);not null;index"`
	Remark       string `json:"remark" gorm:"type:varchar(255)"`
	OperatorId   int    `json:"operator_id" gorm:"type:int;default:0"`
	CreatedTime  int64  `json:"created_time" gorm:"bigint;index"`
	Username     string `json:"username,omitempty" gorm:"-"`
	OperatorName string `json:"operator_name,omitempty" gorm:"-"`
}

func (ActivityChanceLog) TableName() string {
	return "activity_chance_logs"
}

type ActivityDrawRecord struct {
	Id              int     `json:"id" gorm:"primaryKey;autoIncrement"`
	RoundId         int     `json:"round_id" gorm:"type:int;not null;index"`
	UserId          int     `json:"user_id" gorm:"type:int;not null;index"`
	PrizeId         int     `json:"prize_id" gorm:"type:int;not null;index"`
	OriginalPrizeId int     `json:"original_prize_id" gorm:"type:int;default:0"`
	PrizeName       string  `json:"prize_name" gorm:"type:varchar(128);not null"`
	PrizeType       string  `json:"prize_type" gorm:"type:varchar(32);not null;index"`
	PrizeQuota      int     `json:"prize_quota" gorm:"type:int;default:0"`
	PrizeImageId    int     `json:"prize_image_id" gorm:"type:int;default:0"`
	IsFallback      bool    `json:"is_fallback"`
	RedeemCode      *string `json:"redeem_code" gorm:"type:varchar(32);uniqueIndex"`
	ClaimStatus     int     `json:"claim_status" gorm:"type:int;default:0;index"`
	ClaimedBy       int     `json:"claimed_by" gorm:"type:int;default:0"`
	ClaimedTime     int64   `json:"claimed_time" gorm:"bigint;default:0"`
	ClaimRemark     string  `json:"claim_remark" gorm:"type:varchar(500)"`
	RevokedBy       int     `json:"revoked_by" gorm:"type:int;default:0"`
	RevokedTime     int64   `json:"revoked_time" gorm:"bigint;default:0"`
	RevokeRemark    string  `json:"revoke_remark" gorm:"type:varchar(500)"`
	ChanceSource    string  `json:"chance_source" gorm:"type:varchar(24)"`
	CreatedTime     int64   `json:"created_time" gorm:"bigint;index"`
	Username        string  `json:"username,omitempty" gorm:"-"`
	DisplayName     string  `json:"display_name,omitempty" gorm:"-"`
	ClaimedByName   string  `json:"claimed_by_name,omitempty" gorm:"-"`
	RevokedByName   string  `json:"revoked_by_name,omitempty" gorm:"-"`
}

func (ActivityDrawRecord) TableName() string {
	return "activity_draw_records"
}

type ActivityUserDrawSummary struct {
	RoundId                    int      `json:"round_id"`
	DailyFreeTotal             int      `json:"daily_free_total"`
	DailyFreeUsed              int      `json:"daily_free_used"`
	DailyFreeRemaining         int      `json:"daily_free_remaining"`
	DailyFreeEligible          bool     `json:"daily_free_eligible"`
	DailyFreeIneligibleReasons []string `json:"daily_free_ineligible_reasons,omitempty"`
	BonusDraws                 int      `json:"bonus_draws"`
	TotalAvailableDraws        int      `json:"total_available_draws"`
	InviteDrawsAwarded         int      `json:"invite_draws_awarded"`
	TopupCumulativeQuota       int64    `json:"topup_cumulative_quota"`
	TopupPendingQuota          int64    `json:"topup_pending_quota"`
	TopupDrawsAwarded          int      `json:"topup_draws_awarded"`
	NextTopupRemainingQuota    int64    `json:"next_topup_remaining_quota"`
	TotalDrawsUsed             int      `json:"total_draws_used"`
}

type ActivityDrawResult struct {
	Record      *ActivityDrawRecord     `json:"record"`
	Prize       *ActivityPrize          `json:"prize"`
	Degraded    bool                    `json:"degraded"`
	DrawSummary ActivityUserDrawSummary `json:"draw_summary"`
}

type ActivityAdminRecordFilter struct {
	Keyword     string
	RedeemCode  string
	PrizeId     int
	PrizeType   string
	ClaimStatus *int
	RoundId     int
	StartTime   int64
	EndTime     int64
	OnlyWinners bool
}

type ActivityChanceLogFilter struct {
	Keyword string
	RoundId int
	Source  string
}

type ActivityStatusSummary struct {
	Visible   bool
	MenuTitle string
}

type activityFreeDrawEligibility struct {
	Eligible bool
	Reasons  []string
}

// activityNowFunc allows deterministic time control in tests.
var (
	activityNowMu   sync.RWMutex
	activityNowFunc = time.Now
)

// activitySQLiteWriteMu serializes activity write transactions on SQLite where
// SELECT ... FOR UPDATE is intentionally unsupported.
var activitySQLiteWriteMu sync.Mutex

// Short-TTL in-memory cache for GetActivityStatusSummary so unauthenticated
// /api/status traffic cannot flood the database.
var (
	activityStatusCacheMu      sync.RWMutex
	activityStatusCacheDB      *gorm.DB
	activityStatusCacheValue   ActivityStatusSummary
	activityStatusCacheExpires time.Time
)

// Bounded in-memory cache for immutable prize images to avoid repeated BLOB reads.
type activityImageCacheEntry struct {
	img  ActivityPrizeImage
	size int
}

var (
	activityImageCacheMu    sync.RWMutex
	activityImageCacheDB    *gorm.DB
	activityImageCacheMap   = make(map[int]*activityImageCacheEntry)
	activityImageCacheOrder []int
	activityImageCacheBytes int
)

func activityNow() time.Time {
	activityNowMu.RLock()
	fn := activityNowFunc
	activityNowMu.RUnlock()
	return fn()
}

func ActivityNowUnix() int64 {
	return activityNow().Unix()
}

func SetActivityNowFuncForTest(fn func() time.Time) {
	activityNowMu.Lock()
	if fn == nil {
		activityNowFunc = time.Now
	} else {
		activityNowFunc = fn
	}
	activityNowMu.Unlock()
	InvalidateActivityCaches()
}

func InvalidateActivityCaches() {
	activityStatusCacheMu.Lock()
	activityStatusCacheDB = nil
	activityStatusCacheExpires = time.Time{}
	activityStatusCacheMu.Unlock()

	activityImageCacheMu.Lock()
	activityImageCacheDB = nil
	activityImageCacheMap = make(map[int]*activityImageCacheEntry)
	activityImageCacheOrder = nil
	activityImageCacheBytes = 0
	activityImageCacheMu.Unlock()
}

func invalidateActivityStatusCache() {
	activityStatusCacheMu.Lock()
	activityStatusCacheDB = nil
	activityStatusCacheExpires = time.Time{}
	activityStatusCacheMu.Unlock()
}

func runActivityWriteTx(fn func(tx *gorm.DB) error) error {
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		activitySQLiteWriteMu.Lock()
		defer activitySQLiteWriteMu.Unlock()
	}
	return DB.Transaction(fn)
}

func addInt64Saturated(a, b int64) int64 {
	if b > 0 && a > math.MaxInt64-b {
		return math.MaxInt64
	}
	if b < 0 && a < math.MinInt64-b {
		return math.MinInt64
	}
	return a + b
}

func escapeActivityLikePattern(input string) string {
	escaped := strings.ReplaceAll(input, "!", "!!")
	escaped = strings.ReplaceAll(escaped, "%", "!%")
	escaped = strings.ReplaceAll(escaped, "_", "!_")
	return "%" + escaped + "%"
}

func defaultActivityConfig() *ActivityConfig {
	return &ActivityConfig{
		Id:      ActivityConfigSingletonId,
		RoundId: 1,
		Visible: false,
	}
}

func GetActivityConfig() (*ActivityConfig, error) {
	if DB == nil {
		return defaultActivityConfig(), nil
	}
	var cfg ActivityConfig
	err := DB.Where("id = ?", ActivityConfigSingletonId).First(&cfg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return defaultActivityConfig(), nil
	}
	if err != nil {
		return nil, err
	}
	if cfg.RoundId <= 0 {
		cfg.RoundId = 1
	}
	return &cfg, nil
}

func normalizeActivityTitles(title, menuTitle string) (string, string) {
	synced := strings.TrimSpace(title)
	if synced == "" {
		synced = strings.TrimSpace(menuTitle)
	}
	menuRunes := []rune(synced)
	if len(menuRunes) > 64 {
		return synced, string(menuRunes[:64])
	}
	return synced, synced
}

func GetActivityStatusSummary() ActivityStatusSummary {
	db := DB
	if db == nil {
		return ActivityStatusSummary{}
	}
	now := time.Now()
	activityStatusCacheMu.RLock()
	if activityStatusCacheDB == db && now.Before(activityStatusCacheExpires) {
		cached := activityStatusCacheValue
		activityStatusCacheMu.RUnlock()
		return cached
	}
	activityStatusCacheMu.RUnlock()

	var cfg ActivityConfig
	summary := ActivityStatusSummary{}
	if err := db.Select("visible", "title", "menu_title").Where("id = ?", ActivityConfigSingletonId).First(&cfg).Error; err == nil {
		_, syncedMenuTitle := normalizeActivityTitles(cfg.Title, cfg.MenuTitle)
		summary = ActivityStatusSummary{
			Visible:   cfg.Visible,
			MenuTitle: syncedMenuTitle,
		}
	}

	activityStatusCacheMu.Lock()
	if DB == db {
		activityStatusCacheDB = db
		activityStatusCacheValue = summary
		activityStatusCacheExpires = time.Now().Add(activityStatusCacheTTL)
	}
	activityStatusCacheMu.Unlock()
	return summary
}

func SaveActivityConfig(cfg *ActivityConfig) (*ActivityConfig, error) {
	if cfg == nil {
		return nil, errors.New("activity config is required")
	}
	var saved ActivityConfig
	err := runActivityWriteTx(func(tx *gorm.DB) error {
		var existing ActivityConfig
		err := lockForUpdate(tx).Where("id = ?", ActivityConfigSingletonId).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			existing = *defaultActivityConfig()
		} else if err != nil {
			return err
		}
		if existing.RoundId <= 0 {
			existing.RoundId = 1
		}

		syncedTitle, syncedMenuTitle := normalizeActivityTitles(cfg.Title, cfg.MenuTitle)
		existing.Visible = cfg.Visible
		existing.MenuTitle = syncedMenuTitle
		existing.Title = syncedTitle
		existing.RulesMarkdown = cfg.RulesMarkdown
		existing.StartTime = cfg.StartTime
		existing.EndTime = cfg.EndTime
		existing.DailyFreeDraws = cfg.DailyFreeDraws
		existing.FreeDrawRequireEmail = cfg.FreeDrawRequireEmail
		existing.FreeDrawMinAccountDays = cfg.FreeDrawMinAccountDays
		existing.FreeDrawMinTopupQuota = cfg.FreeDrawMinTopupQuota
		existing.InviteRewardDraws = cfg.InviteRewardDraws
		existing.InviteRequireTopup = cfg.InviteRequireTopup
		existing.InviteTopupMinQuota = cfg.InviteTopupMinQuota
		existing.InviteMaxDraws = cfg.InviteMaxDraws
		existing.TopupThresholdQuota = cfg.TopupThresholdQuota
		existing.TopupRewardDraws = cfg.TopupRewardDraws
		existing.TopupMaxDraws = cfg.TopupMaxDraws
		existing.CountRedemptionAsTopup = cfg.CountRedemptionAsTopup
		existing.UpdatedTime = activityNow().Unix()
		existing.UpdatedBy = cfg.UpdatedBy

		if existing.Visible {
			prizes, err := getActivityPrizesTx(tx)
			if err != nil {
				return err
			}
			if err := ValidateActivityPrizePool(prizes); err != nil {
				return err
			}
			if err := ValidateActivityFallbackPrize(existing.FallbackPrizeConfig(), prizes); err != nil {
				return err
			}
		}

		if err := tx.Save(&existing).Error; err != nil {
			return err
		}
		saved = existing
		return nil
	})
	if err != nil {
		return nil, err
	}
	invalidateActivityStatusCache()
	return &saved, nil
}

func ResetActivityRound(operatorId int, restoreStock bool) (*ActivityConfig, error) {
	var saved ActivityConfig
	now := activityNow().Unix()
	err := runActivityWriteTx(func(tx *gorm.DB) error {
		var existing ActivityConfig
		err := lockForUpdate(tx).Where("id = ?", ActivityConfigSingletonId).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			existing = *defaultActivityConfig()
		} else if err != nil {
			return err
		}
		if existing.RoundId <= 0 {
			existing.RoundId = 1
		}
		existing.RoundId++
		existing.UpdatedTime = now
		existing.UpdatedBy = operatorId
		if err := tx.Save(&existing).Error; err != nil {
			return err
		}
		if restoreStock {
			if err := tx.Model(&ActivityPrize{}).
				Where("type <> ? AND total_stock >= 0", ActivityPrizeTypeThanks).
				Updates(map[string]any{
					"remaining_stock": gorm.Expr("total_stock"),
					"version":         gorm.Expr("version + 1"),
					"updated_time":    now,
				}).Error; err != nil {
				return err
			}
		}
		saved = existing
		return nil
	})
	if err != nil {
		return nil, err
	}
	invalidateActivityStatusCache()
	return &saved, nil
}

func ValidateActivityPrizePool(prizes []ActivityPrize) error {
	if len(prizes) == 0 || len(prizes) > ActivityMaxPrizes {
		return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeCountRange, map[string]any{"Max": ActivityMaxPrizes})
	}
	totalBps := 0
	hasFiniteStock := false
	hasThanks := false
	for i := range prizes {
		p := prizes[i]
		name := strings.TrimSpace(p.Name)
		if name == "" || len([]rune(name)) > 128 {
			return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeNameInvalid, nil)
		}
		if len([]rune(p.Description)) > 512 {
			return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeDescTooLong, nil)
		}
		color := strings.TrimSpace(p.Color)
		if color != "" && !activityHexColorPattern.MatchString(color) {
			return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeColorInvalid, nil)
		}
		if p.ProbabilityBps < 0 || p.ProbabilityBps > ActivityTotalProbabilityBps {
			return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeProbRange, nil)
		}
		totalBps += p.ProbabilityBps
		switch p.Type {
		case ActivityPrizeTypeThanks:
			hasThanks = true
		case ActivityPrizeTypeManual:
			if !p.UnlimitedStock && p.TotalStock >= 0 {
				hasFiniteStock = true
				if p.RemainingStock < 0 || p.RemainingStock > p.TotalStock {
					return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeStockInvalid, nil)
				}
			}
		case ActivityPrizeTypeQuota:
			if p.Quota <= 0 || p.Quota >= common.MaxWalletQuota {
				return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeQuotaOutOfRange, nil)
			}
			if !p.UnlimitedStock && p.TotalStock >= 0 {
				hasFiniteStock = true
				if p.RemainingStock < 0 || p.RemainingStock > p.TotalStock {
					return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeStockInvalid, nil)
				}
			}
		default:
			return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeTypeUnsupported, nil)
		}
	}
	if totalBps != ActivityTotalProbabilityBps {
		return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeProbSumExact, nil)
	}
	if hasFiniteStock && !hasThanks {
		return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeFiniteNeedsThanks, nil)
	}
	return nil
}

func ValidateActivityFallbackPrize(fallback ActivityFallbackPrizeConfig, prizes []ActivityPrize) error {
	name := strings.TrimSpace(fallback.Name)
	if len([]rune(name)) > 128 {
		return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityFallbackNameTooLong, nil)
	}
	desc := strings.TrimSpace(fallback.Description)
	if len([]rune(desc)) > 512 {
		return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityFallbackDescTooLong, nil)
	}
	if fallback.MinQuota < 0 || fallback.MaxQuota < 0 ||
		fallback.MinQuota >= common.MaxWalletQuota || fallback.MaxQuota >= common.MaxWalletQuota {
		return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityFallbackQuotaOutOfRange, nil)
	}
	if !fallback.Enabled {
		return nil
	}
	if fallback.MinQuota <= 0 || fallback.MaxQuota <= 0 || fallback.MaxQuota < fallback.MinQuota {
		return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityFallbackQuotaRangeInvalid, nil)
	}
	hasThanks := false
	for i := range prizes {
		if prizes[i].Type == ActivityPrizeTypeThanks {
			hasThanks = true
			break
		}
	}
	if !hasThanks {
		return NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityFallbackNeedsThanks, nil)
	}
	return nil
}

func getActivityPrizesTx(tx *gorm.DB) ([]ActivityPrize, error) {
	var prizes []ActivityPrize
	if err := tx.Order("sort_order ASC, id ASC").Find(&prizes).Error; err != nil {
		return nil, err
	}
	for i := range prizes {
		prizes[i].hydrateDerived()
	}
	return prizes, nil
}

func GetActivityPrizes() ([]ActivityPrize, error) {
	if DB == nil {
		return []ActivityPrize{}, nil
	}
	return getActivityPrizesTx(DB)
}

// resolveUpdatedPrizeStock computes the updated (totalStock, remainingStock, changed)
// for an existing prize without clobbering concurrent draw deductions.
func resolveUpdatedPrizeStock(prev ActivityPrize, item ActivityPrize) (int, int, bool, error) {
	if item.Type == ActivityPrizeTypeThanks || item.UnlimitedStock || item.TotalStock < 0 {
		if prev.TotalStock >= 0 && item.ExpectedVersion != nil && *item.ExpectedVersion != prev.Version {
			return 0, 0, false, ErrActivityPrizeConflict
		}
		changed := prev.TotalStock != -1 || prev.RemainingStock != -1
		return -1, -1, changed, nil
	}

	// Previously unlimited (or thanks) -> switching to limited stock.
	if prev.TotalStock < 0 {
		if item.ExpectedVersion != nil && *item.ExpectedVersion != prev.Version {
			return 0, 0, false, ErrActivityPrizeConflict
		}
		if item.RemainingStock < 0 || item.RemainingStock > item.TotalStock {
			return 0, 0, false, NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeStockInvalid, nil)
		}
		return item.TotalStock, item.RemainingStock, true, nil
	}

	// Existing limited-stock prize:
	// 1. Explicit stock delta (restock/deduct applied to live remaining & total stock).
	if item.StockDelta != nil && *item.StockDelta != 0 {
		if item.ExpectedVersion != nil && *item.ExpectedVersion != prev.Version {
			return 0, 0, false, ErrActivityPrizeConflict
		}
		delta := *item.StockDelta
		newTotal := prev.TotalStock + delta
		newRemaining := prev.RemainingStock + delta
		if newTotal < 0 || newRemaining < 0 || newRemaining > newTotal {
			return 0, 0, false, NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeStockDeltaInvalid, nil)
		}
		return newTotal, newRemaining, true, nil
	}

	// 2. Non-stock edit: preserve live DB remaining_stock so concurrent draws are never resurrected.
	if !item.StockEdited && item.TotalStock == prev.TotalStock {
		return prev.TotalStock, prev.RemainingStock, false, nil
	}

	// 3. Explicit stock edit: require matching optimistic lock version when supplied.
	if item.ExpectedVersion != nil && *item.ExpectedVersion != prev.Version {
		return 0, 0, false, ErrActivityPrizeConflict
	}

	if item.StockEdited {
		if item.TotalStock < 0 || item.RemainingStock < 0 || item.RemainingStock > item.TotalStock {
			return 0, 0, false, NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeStockInvalid, nil)
		}
		return item.TotalStock, item.RemainingStock, true, nil
	}

	// 4. Total stock changed without explicit remaining override: apply total delta to live remaining stock.
	totalDiff := item.TotalStock - prev.TotalStock
	newRemaining := prev.RemainingStock + totalDiff
	if newRemaining < 0 || newRemaining > item.TotalStock {
		return 0, 0, false, NewActivityI18nError(ErrActivityInvalidPrizePool, i18n.MsgActivityPrizeStockShrinkInsufficient, nil)
	}
	return item.TotalStock, newRemaining, true, nil
}

func ReplaceActivityPrizes(prizes []ActivityPrize) ([]ActivityPrize, error) {
	result, _, err := ReplaceActivityPrizesWithFallback(prizes, nil, 0)
	return result, err
}

func ReplaceActivityPrizesWithFallback(prizes []ActivityPrize, fallback *ActivityFallbackPrizeConfig, operatorId int) ([]ActivityPrize, *ActivityConfig, error) {
	if err := ValidateActivityPrizePool(prizes); err != nil {
		return nil, nil, err
	}
	if fallback != nil {
		if err := ValidateActivityFallbackPrize(*fallback, prizes); err != nil {
			return nil, nil, err
		}
	}
	now := activityNow().Unix()
	var result []ActivityPrize
	var savedConfig ActivityConfig
	err := runActivityWriteTx(func(tx *gorm.DB) error {
		var cfg ActivityConfig
		cfgErr := lockForUpdate(tx).Where("id = ?", ActivityConfigSingletonId).First(&cfg).Error
		if errors.Is(cfgErr, gorm.ErrRecordNotFound) {
			cfg = *defaultActivityConfig()
		} else if cfgErr != nil {
			return cfgErr
		}
		if cfg.RoundId <= 0 {
			cfg.RoundId = 1
		}

		if fallback != nil {
			cfg.FallbackPrizeEnabled = fallback.Enabled
			cfg.FallbackPrizeName = strings.TrimSpace(fallback.Name)
			cfg.FallbackPrizeDescription = strings.TrimSpace(fallback.Description)
			cfg.FallbackPrizeMinQuota = fallback.MinQuota
			cfg.FallbackPrizeMaxQuota = fallback.MaxQuota
			cfg.UpdatedTime = now
			cfg.UpdatedBy = operatorId
			if err := tx.Save(&cfg).Error; err != nil {
				return err
			}
		} else if err := ValidateActivityFallbackPrize(cfg.FallbackPrizeConfig(), prizes); err != nil {
			return err
		}
		savedConfig = cfg

		imageIds := make(map[int]struct{})
		for _, p := range prizes {
			if p.ImageId > 0 {
				imageIds[p.ImageId] = struct{}{}
			}
		}
		if len(imageIds) > 0 {
			ids := make([]int, 0, len(imageIds))
			for id := range imageIds {
				ids = append(ids, id)
			}
			var count int64
			if err := tx.Model(&ActivityPrizeImage{}).Where("id IN ?", ids).Count(&count).Error; err != nil {
				return err
			}
			if int(count) != len(ids) {
				return ErrActivityImageNotFound
			}
		}

		var existing []ActivityPrize
		if err := lockForUpdate(tx).Find(&existing).Error; err != nil {
			return err
		}
		existingMap := make(map[int]ActivityPrize, len(existing))
		for _, item := range existing {
			item.hydrateDerived()
			existingMap[item.Id] = item
		}

		keepIds := make([]int, 0, len(prizes))
		for idx, item := range prizes {
			quota := item.Quota
			if item.Type != ActivityPrizeTypeQuota {
				quota = 0
			}

			if item.Id > 0 {
				if prev, ok := existingMap[item.Id]; ok {
					newTotal, newRemaining, stockChanged, err := resolveUpdatedPrizeStock(prev, item)
					if err != nil {
						return err
					}
					if prev.Type != item.Type && item.ExpectedVersion != nil && *item.ExpectedVersion != prev.Version {
						return ErrActivityPrizeConflict
					}
					prev.Name = strings.TrimSpace(item.Name)
					prev.Description = strings.TrimSpace(item.Description)
					prev.Type = item.Type
					prev.Quota = quota
					prev.ProbabilityBps = item.ProbabilityBps
					prev.TotalStock = newTotal
					prev.RemainingStock = newRemaining
					prev.ImageId = item.ImageId
					prev.Color = strings.TrimSpace(item.Color)
					prev.SortOrder = idx
					if stockChanged || prev.Version <= 0 {
						prev.Version++
					}
					prev.UpdatedTime = now
					if err := tx.Save(&prev).Error; err != nil {
						return err
					}
					keepIds = append(keepIds, prev.Id)
					continue
				}
			}

			totalStock := item.TotalStock
			remainingStock := item.RemainingStock
			if item.Type == ActivityPrizeTypeThanks || item.UnlimitedStock || totalStock < 0 {
				totalStock = -1
				remainingStock = -1
			}
			created := ActivityPrize{
				Name:           strings.TrimSpace(item.Name),
				Description:    strings.TrimSpace(item.Description),
				Type:           item.Type,
				Quota:          quota,
				ProbabilityBps: item.ProbabilityBps,
				TotalStock:     totalStock,
				RemainingStock: remainingStock,
				ImageId:        item.ImageId,
				Color:          strings.TrimSpace(item.Color),
				SortOrder:      idx,
				Version:        1,
				CreatedTime:    now,
				UpdatedTime:    now,
			}
			if err := tx.Create(&created).Error; err != nil {
				return err
			}
			keepIds = append(keepIds, created.Id)
		}

		if len(keepIds) > 0 {
			if err := tx.Where("id NOT IN ?", keepIds).Delete(&ActivityPrize{}).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Where("1 = 1").Delete(&ActivityPrize{}).Error; err != nil {
				return err
			}
		}

		var err error
		result, err = getActivityPrizesTx(tx)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return result, &savedConfig, nil
}

func CreateActivityPrizeImage(img *ActivityPrizeImage) (*ActivityPrizeImage, error) {
	if img == nil || len(img.Data) == 0 {
		return nil, errors.New("image data is empty")
	}
	if img.Sha256 != "" {
		var existing ActivityPrizeImage
		err := DB.Select("id", "mime_type", "size", "width", "height", "sha256", "created_by", "created_time").
			Where("sha256 = ? AND mime_type = ?", img.Sha256, img.MimeType).
			First(&existing).Error
		if err == nil {
			return &existing, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	img.CreatedTime = activityNow().Unix()
	if err := DB.Create(img).Error; err != nil {
		return nil, err
	}
	return img, nil
}

func getCachedActivityPrizeImage(db *gorm.DB, id int) (*ActivityPrizeImage, bool) {
	activityImageCacheMu.RLock()
	defer activityImageCacheMu.RUnlock()
	if activityImageCacheDB != db {
		return nil, false
	}
	entry, ok := activityImageCacheMap[id]
	if !ok {
		return nil, false
	}
	cp := entry.img
	return &cp, true
}

func putCachedActivityPrizeImage(db *gorm.DB, img *ActivityPrizeImage) {
	if img == nil || len(img.Data) == 0 || len(img.Data) > activityImageCacheMaxBytes {
		return
	}
	activityImageCacheMu.Lock()
	defer activityImageCacheMu.Unlock()
	if activityImageCacheDB != db {
		activityImageCacheDB = db
		activityImageCacheMap = make(map[int]*activityImageCacheEntry)
		activityImageCacheOrder = nil
		activityImageCacheBytes = 0
	}
	if _, exists := activityImageCacheMap[img.Id]; exists {
		return
	}
	size := len(img.Data)
	for len(activityImageCacheOrder) >= activityImageCacheMaxEntries ||
		(activityImageCacheBytes+size > activityImageCacheMaxBytes && len(activityImageCacheOrder) > 0) {
		evictId := activityImageCacheOrder[0]
		activityImageCacheOrder = activityImageCacheOrder[1:]
		if old, ok := activityImageCacheMap[evictId]; ok {
			activityImageCacheBytes -= old.size
			delete(activityImageCacheMap, evictId)
		}
	}
	cp := *img
	activityImageCacheMap[img.Id] = &activityImageCacheEntry{img: cp, size: size}
	activityImageCacheOrder = append(activityImageCacheOrder, img.Id)
	activityImageCacheBytes += size
}

// CanUserAccessActivityPrizeImage enforces reference-scoped image access:
// Admins/Roots can view any image; regular users can view an image only if the
// activity is visible and the image is referenced by the active prize pool, or
// if it belongs to one of the user's own draw records.
func CanUserAccessActivityPrizeImage(userId int, role int, imageId int) (bool, error) {
	if imageId <= 0 {
		return false, nil
	}
	if role >= common.RoleAdminUser {
		return true, nil
	}
	if userId <= 0 {
		return false, nil
	}

	status := GetActivityStatusSummary()
	if status.Visible {
		var prizeCount int64
		if err := DB.Model(&ActivityPrize{}).Where("image_id = ?", imageId).Count(&prizeCount).Error; err != nil {
			return false, err
		}
		if prizeCount > 0 {
			return true, nil
		}
	}

	var recordCount int64
	if err := DB.Model(&ActivityDrawRecord{}).
		Where("user_id = ? AND prize_image_id = ?", userId, imageId).
		Count(&recordCount).Error; err != nil {
		return false, err
	}
	return recordCount > 0, nil
}

func GetActivityPrizeImage(id int) (*ActivityPrizeImage, error) {
	if id <= 0 || DB == nil {
		return nil, ErrActivityImageNotFound
	}
	db := DB
	if cached, ok := getCachedActivityPrizeImage(db, id); ok {
		return cached, nil
	}
	var img ActivityPrizeImage
	err := db.Where("id = ?", id).First(&img).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrActivityImageNotFound
	}
	if err != nil {
		return nil, err
	}
	putCachedActivityPrizeImage(db, &img)
	return &img, nil
}

func ensureActivityUserRoundStateTx(tx *gorm.DB, roundId int, userId int, now int64) (*ActivityUserRoundState, error) {
	row := ActivityUserRoundState{
		RoundId:     roundId,
		UserId:      userId,
		Version:     1,
		UpdatedTime: now,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		return nil, err
	}
	var state ActivityUserRoundState
	if err := lockForUpdate(tx).Where("round_id = ? AND user_id = ?", roundId, userId).First(&state).Error; err != nil {
		return nil, err
	}
	if state.Version <= 0 {
		state.Version = 1
	}
	return &state, nil
}

func ensureActivityDailyUsageTx(tx *gorm.DB, roundId int, userId int, drawDate string, now int64) (*ActivityDailyUsage, error) {
	row := ActivityDailyUsage{
		RoundId:     roundId,
		UserId:      userId,
		DrawDate:    drawDate,
		UpdatedTime: now,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		return nil, err
	}
	var usage ActivityDailyUsage
	if err := lockForUpdate(tx).Where("user_id = ? AND draw_date = ?", userId, drawDate).First(&usage).Error; err != nil {
		return nil, err
	}
	return &usage, nil
}

func sumHistoricalQualifyingTopupTx(tx *gorm.DB, userId int, includeRedemption bool) (int64, error) {
	var topupTotal int64
	if err := tx.Model(&TopUp{}).
		Where("user_id = ? AND status = ?", userId, common.TopUpStatusSuccess).
		Select("COALESCE(SUM(credited_quota), 0)").
		Scan(&topupTotal).Error; err != nil {
		return 0, err
	}
	if !includeRedemption {
		return topupTotal, nil
	}
	var redeemTotal int64
	if err := tx.Model(&Redemption{}).
		Where("used_user_id = ? AND status = ?", userId, common.RedemptionCodeStatusUsed).
		Select("COALESCE(SUM(quota), 0)").
		Scan(&redeemTotal).Error; err != nil {
		return 0, err
	}
	return addInt64Saturated(topupTotal, redeemTotal), nil
}

func evaluateFreeDrawEligibilityTx(tx *gorm.DB, user *User, cfg *ActivityConfig, now int64) (activityFreeDrawEligibility, error) {
	res := activityFreeDrawEligibility{Eligible: true}
	if cfg == nil || cfg.DailyFreeDraws <= 0 {
		return res, nil
	}
	if user == nil || user.Status != common.UserStatusEnabled {
		res.Eligible = false
		return res, nil
	}
	if cfg.FreeDrawRequireEmail && strings.TrimSpace(user.Email) == "" {
		res.Eligible = false
		res.Reasons = append(res.Reasons, ActivityFreeIneligibleEmailRequired)
	}
	if cfg.FreeDrawMinAccountDays > 0 && user.CreatedAt > 0 {
		minAge := int64(cfg.FreeDrawMinAccountDays) * 86400
		if now-user.CreatedAt < minAge {
			res.Eligible = false
			res.Reasons = append(res.Reasons, ActivityFreeIneligibleAccountAge)
		}
	}
	if cfg.FreeDrawMinTopupQuota > 0 {
		total, err := sumHistoricalQualifyingTopupTx(tx, user.Id, cfg.CountRedemptionAsTopup)
		if err != nil {
			return res, err
		}
		if total < int64(cfg.FreeDrawMinTopupQuota) {
			res.Eligible = false
			res.Reasons = append(res.Reasons, ActivityFreeIneligibleTopupRequired)
		}
	}
	return res, nil
}

func buildActivityUserDrawSummary(cfg *ActivityConfig, state *ActivityUserRoundState, freeUsed int, eligibility activityFreeDrawEligibility) ActivityUserDrawSummary {
	dailyTotal := cfg.DailyFreeDraws
	if dailyTotal < 0 {
		dailyTotal = 0
	}
	if freeUsed < 0 {
		freeUsed = 0
	}
	dailyRemaining := dailyTotal - freeUsed
	if dailyRemaining < 0 || !eligibility.Eligible {
		dailyRemaining = 0
	}
	bonus := 0
	inviteAwarded := 0
	topupCumulative := int64(0)
	topupPending := int64(0)
	topupAwarded := 0
	totalUsed := 0
	if state != nil {
		if state.BonusDraws > 0 {
			bonus = state.BonusDraws
		}
		inviteAwarded = state.InviteDrawsAwarded
		topupCumulative = state.TopupCumulativeQuota
		if state.TopupPendingQuota > 0 {
			topupPending = state.TopupPendingQuota
		}
		topupAwarded = state.TopupDrawsAwarded
		totalUsed = state.TotalDrawsUsed
	}

	nextTopupRemaining := int64(0)
	if cfg.TopupThresholdQuota > 0 && cfg.TopupRewardDraws > 0 {
		if cfg.TopupMaxDraws == 0 || topupAwarded < cfg.TopupMaxDraws {
			threshold := int64(cfg.TopupThresholdQuota)
			if topupPending < threshold {
				nextTopupRemaining = threshold - topupPending
			}
		}
	}

	return ActivityUserDrawSummary{
		RoundId:                    cfg.RoundId,
		DailyFreeTotal:             dailyTotal,
		DailyFreeUsed:              freeUsed,
		DailyFreeRemaining:         dailyRemaining,
		DailyFreeEligible:          eligibility.Eligible,
		DailyFreeIneligibleReasons: eligibility.Reasons,
		BonusDraws:                 bonus,
		TotalAvailableDraws:        dailyRemaining + bonus,
		InviteDrawsAwarded:         inviteAwarded,
		TopupCumulativeQuota:       topupCumulative,
		TopupPendingQuota:          topupPending,
		TopupDrawsAwarded:          topupAwarded,
		NextTopupRemainingQuota:    nextTopupRemaining,
		TotalDrawsUsed:             totalUsed,
	}
}

func GetActivityUserDrawSummary(userId int, cfg *ActivityConfig) (ActivityUserDrawSummary, error) {
	if cfg == nil {
		var err error
		cfg, err = GetActivityConfig()
		if err != nil {
			return ActivityUserDrawSummary{}, err
		}
	}
	nowTime := activityNow()
	today := nowTime.Format("2006-01-02")

	var user User
	if err := DB.Select("id", "status", "email", "created_at").Where("id = ?", userId).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ActivityUserDrawSummary{}, ErrActivityUserNotFound
		}
		return ActivityUserDrawSummary{}, err
	}
	eligibility, err := evaluateFreeDrawEligibilityTx(DB, &user, cfg, nowTime.Unix())
	if err != nil {
		return ActivityUserDrawSummary{}, err
	}

	var state ActivityUserRoundState
	err = DB.Where("round_id = ? AND user_id = ?", cfg.RoundId, userId).First(&state).Error
	var statePtr *ActivityUserRoundState
	if err == nil {
		statePtr = &state
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return ActivityUserDrawSummary{}, err
	}

	var usage ActivityDailyUsage
	freeUsed := 0
	err = DB.Where("user_id = ? AND draw_date = ?", userId, today).First(&usage).Error
	if err == nil {
		freeUsed = usage.FreeUsed
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return ActivityUserDrawSummary{}, err
	}

	return buildActivityUserDrawSummary(cfg, statePtr, freeUsed, eligibility), nil
}

func generateActivityRedeemCode() (string, error) {
	alphabetLen := big.NewInt(int64(len(activityRedeemAlphabet)))
	chars := make([]byte, 8)
	for i := range chars {
		n, err := rand.Int(rand.Reader, alphabetLen)
		if err != nil {
			return "", err
		}
		chars[i] = activityRedeemAlphabet[n.Int64()]
	}
	return fmt.Sprintf("ACT-%s-%s", string(chars[:4]), string(chars[4:])), nil
}

func rollActivityBps() (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(ActivityTotalProbabilityBps))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()), nil
}

func rollActivityFallbackQuota(minQuota int, maxQuota int) (int, error) {
	if maxQuota <= minQuota {
		return minQuota, nil
	}
	span := int64(maxQuota) - int64(minQuota) + 1
	n, err := rand.Int(rand.Reader, big.NewInt(span))
	if err != nil {
		return 0, err
	}
	return minQuota + int(n.Int64()), nil
}

// ExecuteActivityDraw performs one atomic lottery spin for userId.
// Priority: eligible daily free draws first, then round bonus draws.
// Stock deduction and quota crediting happen atomically inside the transaction.
func ExecuteActivityDraw(userId int) (*ActivityDrawResult, error) {
	return executeActivityDrawWithFuncs(userId, rollActivityBps, rollActivityFallbackQuota)
}

func executeActivityDrawWithRoll(userId int, rollFn func() (int, error)) (*ActivityDrawResult, error) {
	return executeActivityDrawWithFuncs(userId, rollFn, rollActivityFallbackQuota)
}

func executeActivityDrawWithFuncs(userId int, rollFn func() (int, error), fallbackQuotaFn func(int, int) (int, error)) (*ActivityDrawResult, error) {
	nowTime := activityNow()
	now := nowTime.Unix()
	today := nowTime.Format("2006-01-02")

	var (
		createdRecord     *ActivityDrawRecord
		awardedPrize      ActivityPrize
		awardedIsFallback bool
		degraded          bool
		drawSummary       ActivityUserDrawSummary
		creditedQuota     int
	)

	err := runActivityWriteTx(func(tx *gorm.DB) error {
		var user User
		if err := tx.Select("id", "status", "email", "created_at").Where("id = ?", userId).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrActivityUserNotFound
			}
			return err
		}
		if user.Status != common.UserStatusEnabled {
			return ErrActivityUserDisabled
		}

		var cfg ActivityConfig
		err := tx.Where("id = ?", ActivityConfigSingletonId).First(&cfg).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrActivityDisabled
		}
		if err != nil {
			return err
		}
		if cfg.RoundId <= 0 {
			cfg.RoundId = 1
		}

		switch cfg.PhaseAt(now) {
		case ActivityPhaseDisabled:
			return ErrActivityDisabled
		case ActivityPhaseUpcoming:
			return ErrActivityNotStarted
		case ActivityPhaseEnded:
			return ErrActivityEnded
		}

		prizes, err := getActivityPrizesTx(tx)
		if err != nil {
			return err
		}
		if err := ValidateActivityPrizePool(prizes); err != nil {
			return err
		}
		if err := ValidateActivityFallbackPrize(cfg.FallbackPrizeConfig(), prizes); err != nil {
			return err
		}

		eligibility, err := evaluateFreeDrawEligibilityTx(tx, &user, &cfg, now)
		if err != nil {
			return err
		}

		// Ensure user round state and consume 1 draw chance atomically.
		state, err := ensureActivityUserRoundStateTx(tx, cfg.RoundId, userId, now)
		if err != nil {
			return err
		}

		chanceSource := ""
		freeUsedAfter := 0
		if cfg.DailyFreeDraws > 0 && eligibility.Eligible {
			usage, err := ensureActivityDailyUsageTx(tx, cfg.RoundId, userId, today, now)
			if err != nil {
				return err
			}
			freeUsedAfter = usage.FreeUsed
			res := tx.Model(&ActivityDailyUsage{}).
				Where("id = ? AND free_used < ?", usage.Id, cfg.DailyFreeDraws).
				Updates(map[string]any{
					"free_used":    gorm.Expr("free_used + 1"),
					"updated_time": now,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 1 {
				chanceSource = ActivityChanceSourceDailyFree
				freeUsedAfter = usage.FreeUsed + 1
				if err := tx.Model(&ActivityUserRoundState{}).
					Where("id = ?", state.Id).
					Updates(map[string]any{
						"total_draws_used": gorm.Expr("total_draws_used + 1"),
						"version":          gorm.Expr("version + 1"),
						"updated_time":     now,
					}).Error; err != nil {
					return err
				}
				state.TotalDrawsUsed++
			}
		} else if cfg.DailyFreeDraws > 0 {
			var usage ActivityDailyUsage
			if err := tx.Where("user_id = ? AND draw_date = ?", userId, today).First(&usage).Error; err == nil {
				freeUsedAfter = usage.FreeUsed
			}
		}

		if chanceSource == "" {
			res := tx.Model(&ActivityUserRoundState{}).
				Where("id = ? AND bonus_draws > 0", state.Id).
				Updates(map[string]any{
					"bonus_draws":      gorm.Expr("bonus_draws - 1"),
					"total_draws_used": gorm.Expr("total_draws_used + 1"),
					"version":          gorm.Expr("version + 1"),
					"updated_time":     now,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return ErrActivityNoDrawChances
			}
			chanceSource = ActivityChanceSourceBonus
			state.BonusDraws--
			state.TotalDrawsUsed++
		}

		roll, err := rollFn()
		if err != nil {
			return err
		}
		if roll < 0 {
			roll = 0
		}
		if roll >= ActivityTotalProbabilityBps {
			roll = ActivityTotalProbabilityBps - 1
		}

		var rolledPrize *ActivityPrize
		acc := 0
		for i := range prizes {
			acc += prizes[i].ProbabilityBps
			if roll < acc {
				rolledPrize = &prizes[i]
				break
			}
		}
		if rolledPrize == nil {
			rolledPrize = &prizes[len(prizes)-1]
		}

		// Lock and re-verify the rolled prize row to avoid dirty writes during concurrent pool edits.
		var livePrize ActivityPrize
		if err := lockForUpdate(tx).Where("id = ?", rolledPrize.Id).First(&livePrize).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrActivityPrizeConflict
			}
			return err
		}
		livePrize.hydrateDerived()
		if livePrize.Type != rolledPrize.Type || livePrize.Quota != rolledPrize.Quota {
			return ErrActivityPrizeConflict
		}

		selected := livePrize
		originalPrizeId := 0
		if selected.Type != ActivityPrizeTypeThanks && selected.TotalStock >= 0 {
			res := tx.Model(&ActivityPrize{}).
				Where("id = ? AND type = ? AND total_stock >= 0 AND remaining_stock > 0", selected.Id, selected.Type).
				Updates(map[string]any{
					"remaining_stock": gorm.Expr("remaining_stock - 1"),
					"version":         gorm.Expr("version + 1"),
					"updated_time":    now,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 1 {
				selected.RemainingStock--
				selected.Version++
			} else {
				// Out of stock: degrade to the first live "thanks" prize in the pool.
				var fallback ActivityPrize
				if err := lockForUpdate(tx).
					Where("type = ?", ActivityPrizeTypeThanks).
					Order("sort_order ASC, id ASC").
					First(&fallback).Error; err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						return ErrActivityInvalidPrizePool
					}
					return err
				}
				originalPrizeId = selected.Id
				selected = fallback
				degraded = true
			}
		}
		selected.hydrateDerived()

		isFallback := selected.Type == ActivityPrizeTypeThanks && cfg.FallbackPrizeEnabled
		recordName := selected.Name
		recordQuota := selected.Quota
		if isFallback {
			rolledQuota, err := fallbackQuotaFn(cfg.FallbackPrizeMinQuota, cfg.FallbackPrizeMaxQuota)
			if err != nil {
				return err
			}
			if rolledQuota < cfg.FallbackPrizeMinQuota {
				rolledQuota = cfg.FallbackPrizeMinQuota
			}
			if rolledQuota > cfg.FallbackPrizeMaxQuota {
				rolledQuota = cfg.FallbackPrizeMaxQuota
			}
			if rolledQuota <= 0 || rolledQuota >= common.MaxWalletQuota {
				return ErrActivityInvalidPrizePool
			}
			recordQuota = rolledQuota
			recordName = strings.TrimSpace(cfg.FallbackPrizeName)
			selected.Name = recordName
			selected.Quota = recordQuota
			if customDesc := strings.TrimSpace(cfg.FallbackPrizeDescription); customDesc != "" {
				selected.Description = customDesc
			}
		}
		awardedPrize = selected
		awardedIsFallback = isFallback

		record := &ActivityDrawRecord{
			RoundId:         cfg.RoundId,
			UserId:          userId,
			PrizeId:         selected.Id,
			OriginalPrizeId: originalPrizeId,
			PrizeName:       recordName,
			PrizeType:       selected.Type,
			PrizeQuota:      recordQuota,
			PrizeImageId:    selected.ImageId,
			IsFallback:      isFallback,
			ChanceSource:    chanceSource,
			CreatedTime:     now,
		}

		switch {
		case isFallback:
			if err := creditTopUpQuota(tx, userId, recordQuota, nil); err != nil {
				return err
			}
			creditedQuota = recordQuota
			record.ClaimStatus = ActivityClaimStatusAutoIssued
			record.ClaimedTime = now
		case selected.Type == ActivityPrizeTypeThanks:
			record.ClaimStatus = ActivityClaimStatusNone
		case selected.Type == ActivityPrizeTypeQuota:
			if err := creditTopUpQuota(tx, userId, selected.Quota, nil); err != nil {
				return err
			}
			creditedQuota = selected.Quota
			record.ClaimStatus = ActivityClaimStatusAutoIssued
			record.ClaimedTime = now
		case selected.Type == ActivityPrizeTypeManual:
			record.ClaimStatus = ActivityClaimStatusPending
		}

		// Insert draw record; for manual prizes retry code generation on rare unique collision.
		if selected.Type == ActivityPrizeTypeManual {
			var createErr error
			for attempt := 0; attempt < 5; attempt++ {
				code, genErr := generateActivityRedeemCode()
				if genErr != nil {
					return genErr
				}
				record.Id = 0
				record.RedeemCode = &code
				createErr = tx.Transaction(func(subTx *gorm.DB) error {
					return subTx.Create(record).Error
				})
				if createErr == nil {
					break
				}
			}
			if createErr != nil {
				return createErr
			}
		} else {
			if err := tx.Create(record).Error; err != nil {
				return err
			}
		}

		logSource := "draw_daily_free"
		if chanceSource == ActivityChanceSourceBonus {
			logSource = "draw_bonus"
		}
		chanceLog := &ActivityChanceLog{
			RoundId:     cfg.RoundId,
			UserId:      userId,
			Delta:       -1,
			Source:      logSource,
			Remark:      selected.Name,
			CreatedTime: now,
		}
		if err := tx.Create(chanceLog).Error; err != nil {
			return err
		}

		createdRecord = record
		drawSummary = buildActivityUserDrawSummary(&cfg, state, freeUsedAfter, eligibility)
		return nil
	})
	if err != nil {
		return nil, err
	}

	if creditedQuota > 0 {
		if awardedIsFallback {
			syncCreditUserQuotaCache(userId, creditedQuota, "activity fallback prize")
			if awardedPrize.Name != "" {
				RecordLog(userId, LogTypeSystem, fmt.Sprintf("活动抽奖获得保底额度奖励 %s（奖品：%s）", logger.LogQuota(creditedQuota), awardedPrize.Name))
			} else {
				RecordLog(userId, LogTypeSystem, fmt.Sprintf("活动抽奖获得保底额度奖励 %s", logger.LogQuota(creditedQuota)))
			}
		} else {
			syncCreditUserQuotaCache(userId, creditedQuota, "activity prize")
			RecordLog(userId, LogTypeSystem, fmt.Sprintf("活动抽奖获得额度奖励 %s（奖品：%s）", logger.LogQuota(creditedQuota), awardedPrize.Name))
		}
	}

	return &ActivityDrawResult{
		Record:      createdRecord,
		Prize:       &awardedPrize,
		Degraded:    degraded,
		DrawSummary: drawSummary,
	}, nil
}

// insertActivityInviteGrantIdempotent inserts an ActivityInviteGrant without
// relying on OnConflict RowsAffected (which varies under MySQL clientFoundRows).
func insertActivityInviteGrantIdempotent(tx *gorm.DB, grant *ActivityInviteGrant) (bool, error) {
	var existing ActivityInviteGrant
	err := tx.Select("id").Where("round_id = ? AND invitee_id = ?", grant.RoundId, grant.InviteeId).First(&existing).Error
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, err
	}
	createErr := tx.Transaction(func(subTx *gorm.DB) error {
		return subTx.Create(grant).Error
	})
	if createErr == nil {
		return true, nil
	}
	// Verify whether a concurrent transaction won the unique index race.
	if checkErr := tx.Select("id").Where("round_id = ? AND invitee_id = ?", grant.RoundId, grant.InviteeId).First(&existing).Error; checkErr == nil {
		return false, nil
	}
	return false, createErr
}

// insertActivityTopupGrantIdempotent inserts an ActivityTopupGrant without
// relying on OnConflict RowsAffected (which varies under MySQL clientFoundRows).
func insertActivityTopupGrantIdempotent(tx *gorm.DB, grant *ActivityTopupGrant) (bool, error) {
	var existing ActivityTopupGrant
	err := tx.Select("id").
		Where("round_id = ? AND source_type = ? AND source_ref = ?", grant.RoundId, grant.SourceType, grant.SourceRef).
		First(&existing).Error
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, err
	}
	createErr := tx.Transaction(func(subTx *gorm.DB) error {
		return subTx.Create(grant).Error
	})
	if createErr == nil {
		return true, nil
	}
	if checkErr := tx.Select("id").
		Where("round_id = ? AND source_type = ? AND source_ref = ?", grant.RoundId, grant.SourceType, grant.SourceRef).
		First(&existing).Error; checkErr == nil {
		return false, nil
	}
	return false, createErr
}

// HandleActivityInviteRegistration records or awards invite draw chances when a new user registers.
// Failures are logged and never block registration.
func HandleActivityInviteRegistration(inviterId int, inviteeId int) {
	if DB == nil || inviterId <= 0 || inviteeId <= 0 || inviterId == inviteeId {
		return
	}
	now := activityNow().Unix()
	err := runActivityWriteTx(func(tx *gorm.DB) error {
		var cfg ActivityConfig
		err := tx.Where("id = ?", ActivityConfigSingletonId).First(&cfg).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if cfg.PhaseAt(now) != ActivityPhaseActive || cfg.InviteRewardDraws <= 0 {
			return nil
		}
		if cfg.RoundId <= 0 {
			cfg.RoundId = 1
		}

		// Verify invitee relationship & active inviter status.
		var invitee User
		if err := tx.Select("id", "inviter_id").Where("id = ?", inviteeId).First(&invitee).Error; err != nil {
			return nil
		}
		if invitee.InviterId != inviterId {
			return nil
		}
		var inviter User
		if err := tx.Select("id", "status").Where("id = ?", inviterId).First(&inviter).Error; err != nil {
			return nil
		}
		if inviter.Status != common.UserStatusEnabled {
			return nil
		}

		if cfg.InviteRequireTopup {
			pending := ActivityInviteGrant{
				RoundId:         cfg.RoundId,
				InviterId:       inviterId,
				InviteeId:       inviteeId,
				Status:          ActivityInviteStatusPending,
				QualifyingQuota: 0,
				DrawsAwarded:    0,
				TriggerType:     "topup",
				CreatedTime:     now,
				UpdatedTime:     now,
			}
			_, err := insertActivityInviteGrantIdempotent(tx, &pending)
			return err
		}

		state, err := ensureActivityUserRoundStateTx(tx, cfg.RoundId, inviterId, now)
		if err != nil {
			return err
		}
		award := cfg.InviteRewardDraws
		if cfg.InviteMaxDraws > 0 {
			remainingCap := cfg.InviteMaxDraws - state.InviteDrawsAwarded
			if remainingCap <= 0 {
				award = 0
			} else if award > remainingCap {
				award = remainingCap
			}
		}

		grant := ActivityInviteGrant{
			RoundId:      cfg.RoundId,
			InviterId:    inviterId,
			InviteeId:    inviteeId,
			Status:       ActivityInviteStatusGranted,
			DrawsAwarded: award,
			TriggerType:  "register",
			CreatedTime:  now,
			UpdatedTime:  now,
		}
		inserted, err := insertActivityInviteGrantIdempotent(tx, &grant)
		if err != nil || !inserted || award <= 0 {
			return err
		}

		if err := tx.Model(&ActivityUserRoundState{}).
			Where("id = ?", state.Id).
			Updates(map[string]any{
				"bonus_draws":          gorm.Expr("bonus_draws + ?", award),
				"invite_draws_awarded": gorm.Expr("invite_draws_awarded + ?", award),
				"version":              gorm.Expr("version + 1"),
				"updated_time":         now,
			}).Error; err != nil {
			return err
		}
		return tx.Create(&ActivityChanceLog{
			RoundId:     cfg.RoundId,
			UserId:      inviterId,
			Delta:       award,
			Source:      ActivityChanceSourceInvite,
			Remark:      fmt.Sprintf("invitee:%d", inviteeId),
			CreatedTime: now,
		}).Error
	})
	if err != nil {
		common.SysError(fmt.Sprintf("failed to handle activity invite registration (inviter=%d, invitee=%d): %v", inviterId, inviteeId, err))
	}
}

// HandleActivityRecharge processes cumulative recharge draw rewards for userId
// and completes any pending invite-requires-topup grant for userId's inviter.
// Failures are logged and never roll back the completed recharge.
func HandleActivityRecharge(userId int, quota int64, sourceType string, sourceRef string) {
	sourceRef = strings.TrimSpace(sourceRef)
	if DB == nil || userId <= 0 || quota <= 0 || sourceRef == "" {
		return
	}
	if len(sourceRef) > 255 {
		sourceRef = sourceRef[:255]
	}
	now := activityNow().Unix()
	err := runActivityWriteTx(func(tx *gorm.DB) error {
		var cfg ActivityConfig
		err := tx.Where("id = ?", ActivityConfigSingletonId).First(&cfg).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if cfg.PhaseAt(now) != ActivityPhaseActive {
			return nil
		}
		if sourceType == ActivityRechargeSourceRedemption && !cfg.CountRedemptionAsTopup {
			return nil
		}
		if cfg.RoundId <= 0 {
			cfg.RoundId = 1
		}

		topupRewardEnabled := cfg.TopupThresholdQuota > 0 && cfg.TopupRewardDraws > 0
		var pendingInvite ActivityInviteGrant
		hasPendingInvite := false
		if cfg.InviteRewardDraws > 0 {
			err := lockForUpdate(tx).
				Where("round_id = ? AND invitee_id = ? AND status = ?", cfg.RoundId, userId, ActivityInviteStatusPending).
				First(&pendingInvite).Error
			if err == nil {
				hasPendingInvite = true
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		if !topupRewardEnabled && !hasPendingInvite {
			return nil
		}

		// Record the idempotency gate FIRST so duplicate callbacks never double-count
		// either invite qualifying recharge or cumulative recharge progress.
		topupGrant := ActivityTopupGrant{
			RoundId:      cfg.RoundId,
			UserId:       userId,
			SourceType:   sourceType,
			SourceRef:    sourceRef,
			Quota:        quota,
			DrawsAwarded: 0,
			CreatedTime:  now,
		}
		inserted, err := insertActivityTopupGrantIdempotent(tx, &topupGrant)
		if err != nil {
			return err
		}
		if !inserted {
			return nil
		}

		// 1. Advance or complete pending invite-requires-topup grant if invitee registered during this round.
		if hasPendingInvite {
			pending := pendingInvite
			newQualifying := addInt64Saturated(pending.QualifyingQuota, quota)
			minQuota := int64(cfg.InviteTopupMinQuota)
			thresholdMet := (minQuota <= 0 && newQualifying > 0) || (minQuota > 0 && newQualifying >= minQuota)
			if !thresholdMet {
				if err := tx.Model(&ActivityInviteGrant{}).
					Where("id = ? AND status = ?", pending.Id, ActivityInviteStatusPending).
					Updates(map[string]any{
						"qualifying_quota": newQualifying,
						"updated_time":     now,
					}).Error; err != nil {
					return err
				}
			} else {
				var inviter User
				inviterEnabled := tx.Select("id", "status").Where("id = ?", pending.InviterId).First(&inviter).Error == nil &&
					inviter.Status == common.UserStatusEnabled

				award := 0
				var inviterState *ActivityUserRoundState
				if inviterEnabled {
					inviterState, err = ensureActivityUserRoundStateTx(tx, cfg.RoundId, pending.InviterId, now)
					if err != nil {
						return err
					}
					award = cfg.InviteRewardDraws
					if cfg.InviteMaxDraws > 0 {
						remainingCap := cfg.InviteMaxDraws - inviterState.InviteDrawsAwarded
						if remainingCap <= 0 {
							award = 0
						} else if award > remainingCap {
							award = remainingCap
						}
					}
				}

				flipRes := tx.Model(&ActivityInviteGrant{}).
					Where("id = ? AND status = ?", pending.Id, ActivityInviteStatusPending).
					Updates(map[string]any{
						"status":           ActivityInviteStatusGranted,
						"qualifying_quota": newQualifying,
						"draws_awarded":    award,
						"updated_time":     now,
					})
				if flipRes.Error != nil {
					return flipRes.Error
				}
				if flipRes.RowsAffected == 1 && award > 0 && inviterState != nil {
					if err := tx.Model(&ActivityUserRoundState{}).
						Where("id = ?", inviterState.Id).
						Updates(map[string]any{
							"bonus_draws":          gorm.Expr("bonus_draws + ?", award),
							"invite_draws_awarded": gorm.Expr("invite_draws_awarded + ?", award),
							"version":              gorm.Expr("version + 1"),
							"updated_time":         now,
						}).Error; err != nil {
						return err
					}
					if err := tx.Create(&ActivityChanceLog{
						RoundId:     cfg.RoundId,
						UserId:      pending.InviterId,
						Delta:       award,
						Source:      ActivityChanceSourceInvite,
						Remark:      fmt.Sprintf("invitee_topup:%d", userId),
						CreatedTime: now,
					}).Error; err != nil {
						return err
					}
				}
			}
		}

		// 2. Process incremental pending-quota recharge reward for userId.
		if !topupRewardEnabled {
			return nil
		}

		state, err := ensureActivityUserRoundStateTx(tx, cfg.RoundId, userId, now)
		if err != nil {
			return err
		}
		newCumulative := addInt64Saturated(state.TopupCumulativeQuota, quota)
		newPending := addInt64Saturated(state.TopupPendingQuota, quota)

		maxCap := ActivityMaxCapDraws
		if cfg.TopupMaxDraws > 0 && cfg.TopupMaxDraws < maxCap {
			maxCap = cfg.TopupMaxDraws
		}
		remainingCap := maxCap - state.TopupDrawsAwarded
		if remainingCap < 0 {
			remainingCap = 0
		}

		deltaDraws := 0
		threshold := int64(cfg.TopupThresholdQuota)
		if remainingCap > 0 && newPending >= threshold {
			steps := newPending / threshold
			maxStepsForCap := int64((remainingCap + cfg.TopupRewardDraws - 1) / cfg.TopupRewardDraws)
			consumedSteps := steps
			if consumedSteps > maxStepsForCap {
				consumedSteps = maxStepsForCap
			}
			award64 := consumedSteps * int64(cfg.TopupRewardDraws)
			if award64 > int64(remainingCap) {
				award64 = int64(remainingCap)
			}
			deltaDraws = int(award64)
			newPending -= consumedSteps * threshold
			if newPending < 0 {
				newPending = 0
			}
		}

		if err := tx.Model(&ActivityUserRoundState{}).
			Where("id = ?", state.Id).
			Updates(map[string]any{
				"topup_cumulative_quota": newCumulative,
				"topup_pending_quota":    newPending,
				"topup_draws_awarded":    state.TopupDrawsAwarded + deltaDraws,
				"bonus_draws":            gorm.Expr("bonus_draws + ?", deltaDraws),
				"version":                gorm.Expr("version + 1"),
				"updated_time":           now,
			}).Error; err != nil {
			return err
		}

		if deltaDraws > 0 {
			if err := tx.Model(&ActivityTopupGrant{}).
				Where("id = ?", topupGrant.Id).
				Update("draws_awarded", deltaDraws).Error; err != nil {
				return err
			}
			logSource := ActivityChanceSourceTopup
			if sourceType == ActivityRechargeSourceRedemption {
				logSource = ActivityChanceSourceRedemption
			}
			if err := tx.Create(&ActivityChanceLog{
				RoundId:     cfg.RoundId,
				UserId:      userId,
				Delta:       deltaDraws,
				Source:      logSource,
				Remark:      fmt.Sprintf("%s:%s", sourceType, sourceRef),
				CreatedTime: now,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		common.SysError(fmt.Sprintf("failed to handle activity recharge (user=%d, source=%s:%s): %v", userId, sourceType, sourceRef, err))
	}
}

func AdjustActivityUserBonusDraws(targetUserId int, delta int, remark string, operatorId int) (*ActivityUserRoundState, error) {
	if targetUserId <= 0 {
		return nil, ErrActivityUserNotFound
	}
	if delta == 0 || delta > ActivityMaxAdjustDelta || delta < -ActivityMaxAdjustDelta {
		return nil, ErrActivityInvalidDelta
	}

	var user User
	if err := DB.Select("id").Where("id = ?", targetUserId).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrActivityUserNotFound
		}
		return nil, err
	}

	now := activityNow().Unix()
	var updated ActivityUserRoundState
	err := runActivityWriteTx(func(tx *gorm.DB) error {
		var cfg ActivityConfig
		err := tx.Where("id = ?", ActivityConfigSingletonId).First(&cfg).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			cfg = *defaultActivityConfig()
		} else if err != nil {
			return err
		}
		if cfg.RoundId <= 0 {
			cfg.RoundId = 1
		}

		state, err := ensureActivityUserRoundStateTx(tx, cfg.RoundId, targetUserId, now)
		if err != nil {
			return err
		}

		if delta < 0 {
			deduct := -delta
			res := tx.Model(&ActivityUserRoundState{}).
				Where("id = ? AND bonus_draws >= ?", state.Id, deduct).
				Updates(map[string]any{
					"bonus_draws":  gorm.Expr("bonus_draws - ?", deduct),
					"version":      gorm.Expr("version + 1"),
					"updated_time": now,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return ErrActivityInsufficientDraw
			}
			state.BonusDraws -= deduct
		} else {
			if err := tx.Model(&ActivityUserRoundState{}).
				Where("id = ?", state.Id).
				Updates(map[string]any{
					"bonus_draws":  gorm.Expr("bonus_draws + ?", delta),
					"version":      gorm.Expr("version + 1"),
					"updated_time": now,
				}).Error; err != nil {
				return err
			}
			state.BonusDraws += delta
		}
		state.UpdatedTime = now

		if err := tx.Create(&ActivityChanceLog{
			RoundId:     cfg.RoundId,
			UserId:      targetUserId,
			Delta:       delta,
			Source:      ActivityChanceSourceAdminAdjust,
			Remark:      strings.TrimSpace(remark),
			OperatorId:  operatorId,
			CreatedTime: now,
		}).Error; err != nil {
			return err
		}
		updated = *state
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func hydrateActivityRecordUsers(records []ActivityDrawRecord) error {
	if len(records) == 0 {
		return nil
	}
	idSet := make(map[int]struct{})
	for _, r := range records {
		if r.UserId > 0 {
			idSet[r.UserId] = struct{}{}
		}
		if r.ClaimedBy > 0 {
			idSet[r.ClaimedBy] = struct{}{}
		}
		if r.RevokedBy > 0 {
			idSet[r.RevokedBy] = struct{}{}
		}
	}
	if len(idSet) == 0 {
		return nil
	}
	ids := make([]int, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	var users []User
	if err := DB.Select("id", "username", "display_name").Where("id IN ?", ids).Find(&users).Error; err != nil {
		return err
	}
	userMap := make(map[int]User, len(users))
	for _, u := range users {
		userMap[u.Id] = u
	}
	for i := range records {
		if u, ok := userMap[records[i].UserId]; ok {
			records[i].Username = u.Username
			records[i].DisplayName = u.DisplayName
		}
		if u, ok := userMap[records[i].ClaimedBy]; ok {
			records[i].ClaimedByName = u.Username
		}
		if u, ok := userMap[records[i].RevokedBy]; ok {
			records[i].RevokedByName = u.Username
		}
	}
	return nil
}

func GetUserActivityRecords(userId int, onlyWinners bool, pageInfo *common.PageInfo) ([]ActivityDrawRecord, int64, error) {
	query := DB.Model(&ActivityDrawRecord{}).Where("user_id = ?", userId)
	if onlyWinners {
		query = query.Where("(prize_type <> ? OR claim_status <> ?)", ActivityPrizeTypeThanks, ActivityClaimStatusNone)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var records []ActivityDrawRecord
	if err := query.Order("id DESC").
		Offset(pageInfo.GetStartIdx()).
		Limit(pageInfo.GetPageSize()).
		Find(&records).Error; err != nil {
		return nil, 0, err
	}
	return records, total, nil
}

func GetAdminActivityRecords(filter ActivityAdminRecordFilter, pageInfo *common.PageInfo) ([]ActivityDrawRecord, int64, error) {
	query := DB.Model(&ActivityDrawRecord{})

	if filter.OnlyWinners && (filter.ClaimStatus == nil || *filter.ClaimStatus != ActivityClaimStatusNone) {
		query = query.Where("(prize_type <> ? OR claim_status <> ?)", ActivityPrizeTypeThanks, ActivityClaimStatusNone)
	}
	if filter.RoundId > 0 {
		query = query.Where("round_id = ?", filter.RoundId)
	}
	if filter.PrizeId > 0 {
		query = query.Where("prize_id = ?", filter.PrizeId)
	}
	if strings.TrimSpace(filter.PrizeType) != "" {
		query = query.Where("prize_type = ?", strings.TrimSpace(filter.PrizeType))
	}
	if filter.ClaimStatus != nil {
		query = query.Where("claim_status = ?", *filter.ClaimStatus)
	}
	if filter.StartTime > 0 {
		query = query.Where("created_time >= ?", filter.StartTime)
	}
	if filter.EndTime > 0 {
		query = query.Where("created_time <= ?", filter.EndTime)
	}
	if code := strings.TrimSpace(filter.RedeemCode); code != "" {
		query = query.Where("redeem_code = ?", strings.ToUpper(code))
	}
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		pattern := escapeActivityLikePattern(kw)
		userSubquery := DB.Model(&User{}).
			Select("id").
			Where("LOWER(username) LIKE LOWER(?) ESCAPE '!' OR LOWER(display_name) LIKE LOWER(?) ESCAPE '!'", pattern, pattern)
		query = query.Where(
			"LOWER(redeem_code) LIKE LOWER(?) ESCAPE '!' OR LOWER(prize_name) LIKE LOWER(?) ESCAPE '!' OR user_id IN (?)",
			pattern,
			pattern,
			userSubquery,
		)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var records []ActivityDrawRecord
	if err := query.Order("id DESC").
		Offset(pageInfo.GetStartIdx()).
		Limit(pageInfo.GetPageSize()).
		Find(&records).Error; err != nil {
		return nil, 0, err
	}
	if err := hydrateActivityRecordUsers(records); err != nil {
		return nil, 0, err
	}
	return records, total, nil
}

func GetActivityRecordByRedeemCode(code string) (*ActivityDrawRecord, error) {
	normalized := strings.ToUpper(strings.TrimSpace(code))
	if normalized == "" {
		return nil, ErrActivityRecordNotFound
	}
	var record ActivityDrawRecord
	err := DB.Where("redeem_code = ?", normalized).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrActivityRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	slice := []ActivityDrawRecord{record}
	if err := hydrateActivityRecordUsers(slice); err != nil {
		return nil, err
	}
	return &slice[0], nil
}

func ClaimActivityDrawRecord(recordId int, operatorId int, remark string) (*ActivityDrawRecord, error) {
	if recordId <= 0 {
		return nil, ErrActivityRecordNotFound
	}
	now := activityNow().Unix()
	var updated ActivityDrawRecord
	err := runActivityWriteTx(func(tx *gorm.DB) error {
		var record ActivityDrawRecord
		err := lockForUpdate(tx).Where("id = ?", recordId).First(&record).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrActivityRecordNotFound
		}
		if err != nil {
			return err
		}
		if record.PrizeType != ActivityPrizeTypeManual || record.ClaimStatus != ActivityClaimStatusPending {
			return ErrActivityInvalidClaimOp
		}
		res := tx.Model(&ActivityDrawRecord{}).
			Where("id = ? AND claim_status = ?", recordId, ActivityClaimStatusPending).
			Updates(map[string]any{
				"claim_status": ActivityClaimStatusClaimed,
				"claimed_by":   operatorId,
				"claimed_time": now,
				"claim_remark": strings.TrimSpace(remark),
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrActivityInvalidClaimOp
		}
		record.ClaimStatus = ActivityClaimStatusClaimed
		record.ClaimedBy = operatorId
		record.ClaimedTime = now
		record.ClaimRemark = strings.TrimSpace(remark)
		updated = record
		return nil
	})
	if err != nil {
		return nil, err
	}
	slice := []ActivityDrawRecord{updated}
	if err := hydrateActivityRecordUsers(slice); err != nil {
		return nil, err
	}
	return &slice[0], nil
}

func RevokeActivityDrawRecordClaim(recordId int, operatorId int, remark string) (*ActivityDrawRecord, error) {
	if recordId <= 0 {
		return nil, ErrActivityRecordNotFound
	}
	now := activityNow().Unix()
	var updated ActivityDrawRecord
	err := runActivityWriteTx(func(tx *gorm.DB) error {
		var record ActivityDrawRecord
		err := lockForUpdate(tx).Where("id = ?", recordId).First(&record).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrActivityRecordNotFound
		}
		if err != nil {
			return err
		}
		if record.PrizeType != ActivityPrizeTypeManual || record.ClaimStatus != ActivityClaimStatusClaimed {
			return ErrActivityInvalidClaimOp
		}
		res := tx.Model(&ActivityDrawRecord{}).
			Where("id = ? AND claim_status = ?", recordId, ActivityClaimStatusClaimed).
			Updates(map[string]any{
				"claim_status":  ActivityClaimStatusPending,
				"revoked_by":    operatorId,
				"revoked_time":  now,
				"revoke_remark": strings.TrimSpace(remark),
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrActivityInvalidClaimOp
		}
		record.ClaimStatus = ActivityClaimStatusPending
		record.RevokedBy = operatorId
		record.RevokedTime = now
		record.RevokeRemark = strings.TrimSpace(remark)
		updated = record
		return nil
	})
	if err != nil {
		return nil, err
	}
	slice := []ActivityDrawRecord{updated}
	if err := hydrateActivityRecordUsers(slice); err != nil {
		return nil, err
	}
	return &slice[0], nil
}

func GetAdminActivityChanceLogs(filter ActivityChanceLogFilter, pageInfo *common.PageInfo) ([]ActivityChanceLog, int64, error) {
	query := DB.Model(&ActivityChanceLog{})
	if filter.RoundId > 0 {
		query = query.Where("round_id = ?", filter.RoundId)
	}
	if strings.TrimSpace(filter.Source) != "" {
		query = query.Where("source = ?", strings.TrimSpace(filter.Source))
	}
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		pattern := escapeActivityLikePattern(kw)
		userSubquery := DB.Model(&User{}).
			Select("id").
			Where("LOWER(username) LIKE LOWER(?) ESCAPE '!' OR LOWER(display_name) LIKE LOWER(?) ESCAPE '!'", pattern, pattern)
		query = query.Where("LOWER(remark) LIKE LOWER(?) ESCAPE '!' OR user_id IN (?)", pattern, userSubquery)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var logs []ActivityChanceLog
	if err := query.Order("id DESC").
		Offset(pageInfo.GetStartIdx()).
		Limit(pageInfo.GetPageSize()).
		Find(&logs).Error; err != nil {
		return nil, 0, err
	}

	if len(logs) > 0 {
		idSet := make(map[int]struct{})
		for _, l := range logs {
			if l.UserId > 0 {
				idSet[l.UserId] = struct{}{}
			}
			if l.OperatorId > 0 {
				idSet[l.OperatorId] = struct{}{}
			}
		}
		ids := make([]int, 0, len(idSet))
		for id := range idSet {
			ids = append(ids, id)
		}
		var users []User
		if err := DB.Select("id", "username").Where("id IN ?", ids).Find(&users).Error; err == nil {
			userMap := make(map[int]string, len(users))
			for _, u := range users {
				userMap[u.Id] = u.Username
			}
			for i := range logs {
				logs[i].Username = userMap[logs[i].UserId]
				if logs[i].OperatorId > 0 {
					logs[i].OperatorName = userMap[logs[i].OperatorId]
				}
			}
		}
	}
	return logs, total, nil
}
