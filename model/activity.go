package model

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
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

	ActivityTotalProbabilityBps = 10000
	ActivityMaxPrizes           = 24
	ActivityMaxAdjustDelta      = 10000
	ActivityMaxDailyFreeDraws   = 1000
	ActivityMaxRewardDraws      = 1000
	ActivityMaxCapDraws         = 100000
)

var (
	ErrActivityDisabled         = errors.New("activity is not enabled")
	ErrActivityNotStarted       = errors.New("activity has not started yet")
	ErrActivityEnded            = errors.New("activity has ended")
	ErrActivityInvalidPrizePool = errors.New("奖池配置无效")
	ErrActivityNoDrawChances    = errors.New("no draw chances remaining")
	ErrActivityRecordNotFound   = errors.New("activity draw record not found")
	ErrActivityInvalidClaimOp   = errors.New("invalid activity claim operation")
	ErrActivityImageNotFound    = errors.New("activity prize image not found")
	ErrActivityUserNotFound     = errors.New("activity target user not found")
	ErrActivityInsufficientDraw = errors.New("user has insufficient bonus draws to deduct")
)

const activityRedeemAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

type ActivityConfig struct {
	Id                  int    `json:"id" gorm:"primaryKey"`
	RoundId             int    `json:"round_id" gorm:"type:int;default:1"`
	Visible             bool   `json:"visible"`
	MenuTitle           string `json:"menu_title" gorm:"type:varchar(64)"`
	Title               string `json:"title" gorm:"type:varchar(128)"`
	RulesMarkdown       string `json:"rules_markdown" gorm:"type:text"`
	StartTime           int64  `json:"start_time" gorm:"bigint;default:0"`
	EndTime             int64  `json:"end_time" gorm:"bigint;default:0"`
	DailyFreeDraws      int    `json:"daily_free_draws" gorm:"type:int;default:0"`
	InviteRewardDraws   int    `json:"invite_reward_draws" gorm:"type:int;default:0"`
	InviteRequireTopup  bool   `json:"invite_require_topup"`
	InviteMaxDraws      int    `json:"invite_max_draws" gorm:"type:int;default:0"`
	TopupThresholdQuota int    `json:"topup_threshold_quota" gorm:"type:int;default:0"`
	TopupRewardDraws    int    `json:"topup_reward_draws" gorm:"type:int;default:0"`
	TopupMaxDraws       int    `json:"topup_max_draws" gorm:"type:int;default:0"`
	UpdatedTime         int64  `json:"updated_time" gorm:"bigint;default:0"`
	UpdatedBy           int    `json:"updated_by" gorm:"type:int;default:0"`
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
	Id             int     `json:"id" gorm:"primaryKey;autoIncrement"`
	Name           string  `json:"name" gorm:"type:varchar(128);not null"`
	Description    string  `json:"description" gorm:"type:varchar(512)"`
	Type           string  `json:"type" gorm:"type:varchar(32);not null"`
	Quota          int     `json:"quota" gorm:"type:int;default:0"`
	ProbabilityBps int     `json:"probability_bps" gorm:"type:int;not null"`
	Probability    float64 `json:"probability" gorm:"-"`
	TotalStock     int     `json:"total_stock" gorm:"type:int;default:-1"`
	RemainingStock int     `json:"remaining_stock" gorm:"type:int;default:-1"`
	UnlimitedStock bool    `json:"unlimited_stock" gorm:"-"`
	ImageId        int     `json:"image_id" gorm:"type:int;default:0"`
	Color          string  `json:"color" gorm:"type:varchar(32)"`
	SortOrder      int     `json:"sort_order" gorm:"type:int;default:0;index"`
	CreatedTime    int64   `json:"created_time" gorm:"bigint"`
	UpdatedTime    int64   `json:"updated_time" gorm:"bigint"`
}

func (ActivityPrize) TableName() string {
	return "activity_prizes"
}

func (p *ActivityPrize) hydrateDerived() {
	p.Probability = float64(p.ProbabilityBps) / 100.0
	p.UnlimitedStock = p.Type == ActivityPrizeTypeThanks || p.TotalStock < 0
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
	TopupDrawsAwarded    int   `json:"topup_draws_awarded" gorm:"type:int;default:0"`
	TotalDrawsUsed       int   `json:"total_draws_used" gorm:"type:int;default:0"`
	UpdatedTime          int64 `json:"updated_time" gorm:"bigint"`
}

func (ActivityUserRoundState) TableName() string {
	return "activity_user_round_states"
}

type ActivityDailyUsage struct {
	Id          int    `json:"id" gorm:"primaryKey;autoIncrement"`
	RoundId     int    `json:"round_id" gorm:"type:int;not null;uniqueIndex:idx_activity_daily_usage"`
	UserId      int    `json:"user_id" gorm:"type:int;not null;uniqueIndex:idx_activity_daily_usage"`
	DrawDate    string `json:"draw_date" gorm:"type:varchar(10);not null;uniqueIndex:idx_activity_daily_usage"`
	FreeUsed    int    `json:"free_used" gorm:"type:int;default:0"`
	UpdatedTime int64  `json:"updated_time" gorm:"bigint"`
}

func (ActivityDailyUsage) TableName() string {
	return "activity_daily_usages"
}

type ActivityInviteGrant struct {
	Id           int    `json:"id" gorm:"primaryKey;autoIncrement"`
	RoundId      int    `json:"round_id" gorm:"type:int;not null;uniqueIndex:idx_activity_invite_grant"`
	InviterId    int    `json:"inviter_id" gorm:"type:int;not null;index"`
	InviteeId    int    `json:"invitee_id" gorm:"type:int;not null;uniqueIndex:idx_activity_invite_grant"`
	Status       string `json:"status" gorm:"type:varchar(16);not null;index"`
	DrawsAwarded int    `json:"draws_awarded" gorm:"type:int;default:0"`
	TriggerType  string `json:"trigger_type" gorm:"type:varchar(16)"`
	CreatedTime  int64  `json:"created_time" gorm:"bigint"`
	UpdatedTime  int64  `json:"updated_time" gorm:"bigint"`
}

func (ActivityInviteGrant) TableName() string {
	return "activity_invite_grants"
}

type ActivityTopupGrant struct {
	Id           int    `json:"id" gorm:"primaryKey;autoIncrement"`
	RoundId      int    `json:"round_id" gorm:"type:int;not null;uniqueIndex:idx_activity_topup_grant"`
	UserId       int    `json:"user_id" gorm:"type:int;not null;index"`
	SourceType   string `json:"source_type" gorm:"type:varchar(16);not null;uniqueIndex:idx_activity_topup_grant"`
	SourceRef    string `json:"source_ref" gorm:"type:varchar(128);not null;uniqueIndex:idx_activity_topup_grant"`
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
	RoundId                 int   `json:"round_id"`
	DailyFreeTotal          int   `json:"daily_free_total"`
	DailyFreeUsed           int   `json:"daily_free_used"`
	DailyFreeRemaining      int   `json:"daily_free_remaining"`
	BonusDraws              int   `json:"bonus_draws"`
	TotalAvailableDraws     int   `json:"total_available_draws"`
	InviteDrawsAwarded      int   `json:"invite_draws_awarded"`
	TopupCumulativeQuota    int64 `json:"topup_cumulative_quota"`
	TopupDrawsAwarded       int   `json:"topup_draws_awarded"`
	NextTopupRemainingQuota int64 `json:"next_topup_remaining_quota"`
	TotalDrawsUsed          int   `json:"total_draws_used"`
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

// activityNowFunc allows deterministic time control in tests.
var (
	activityNowMu   sync.RWMutex
	activityNowFunc = time.Now
)

func activityNow() time.Time {
	activityNowMu.RLock()
	fn := activityNowFunc
	activityNowMu.RUnlock()
	return fn()
}

func SetActivityNowFuncForTest(fn func() time.Time) {
	activityNowMu.Lock()
	if fn == nil {
		activityNowFunc = time.Now
	} else {
		activityNowFunc = fn
	}
	activityNowMu.Unlock()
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

func GetActivityStatusSummary() ActivityStatusSummary {
	if DB == nil {
		return ActivityStatusSummary{}
	}
	var cfg ActivityConfig
	err := DB.Select("visible", "menu_title").Where("id = ?", ActivityConfigSingletonId).First(&cfg).Error
	if err != nil {
		return ActivityStatusSummary{}
	}
	return ActivityStatusSummary{
		Visible:   cfg.Visible,
		MenuTitle: strings.TrimSpace(cfg.MenuTitle),
	}
}

func SaveActivityConfig(cfg *ActivityConfig) (*ActivityConfig, error) {
	if cfg == nil {
		return nil, errors.New("activity config is required")
	}
	var saved ActivityConfig
	err := DB.Transaction(func(tx *gorm.DB) error {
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

		existing.Visible = cfg.Visible
		existing.MenuTitle = strings.TrimSpace(cfg.MenuTitle)
		existing.Title = strings.TrimSpace(cfg.Title)
		existing.RulesMarkdown = cfg.RulesMarkdown
		existing.StartTime = cfg.StartTime
		existing.EndTime = cfg.EndTime
		existing.DailyFreeDraws = cfg.DailyFreeDraws
		existing.InviteRewardDraws = cfg.InviteRewardDraws
		existing.InviteRequireTopup = cfg.InviteRequireTopup
		existing.InviteMaxDraws = cfg.InviteMaxDraws
		existing.TopupThresholdQuota = cfg.TopupThresholdQuota
		existing.TopupRewardDraws = cfg.TopupRewardDraws
		existing.TopupMaxDraws = cfg.TopupMaxDraws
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
	return &saved, nil
}

func ResetActivityRound(operatorId int) (*ActivityConfig, error) {
	var saved ActivityConfig
	err := DB.Transaction(func(tx *gorm.DB) error {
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
		existing.UpdatedTime = activityNow().Unix()
		existing.UpdatedBy = operatorId
		if err := tx.Save(&existing).Error; err != nil {
			return err
		}
		saved = existing
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

func ValidateActivityPrizePool(prizes []ActivityPrize) error {
	if len(prizes) == 0 || len(prizes) > ActivityMaxPrizes {
		return fmt.Errorf("%w：奖品数量须在 1 到 %d 个之间", ErrActivityInvalidPrizePool, ActivityMaxPrizes)
	}
	totalBps := 0
	hasFiniteStock := false
	hasThanks := false
	for i := range prizes {
		p := prizes[i]
		name := strings.TrimSpace(p.Name)
		if name == "" || len([]rune(name)) > 128 {
			return fmt.Errorf("%w：请填写有效的奖品名称（不超过 128 字）", ErrActivityInvalidPrizePool)
		}
		if len([]rune(p.Description)) > 512 {
			return fmt.Errorf("%w：奖品说明不能超过 512 字", ErrActivityInvalidPrizePool)
		}
		if p.ProbabilityBps < 0 || p.ProbabilityBps > ActivityTotalProbabilityBps {
			return fmt.Errorf("%w：奖品爆率必须在 0%%~100%% 之间", ErrActivityInvalidPrizePool)
		}
		totalBps += p.ProbabilityBps
		switch p.Type {
		case ActivityPrizeTypeThanks:
			hasThanks = true
		case ActivityPrizeTypeManual:
			if p.TotalStock >= 0 {
				hasFiniteStock = true
				if p.RemainingStock < 0 || p.RemainingStock > p.TotalStock {
					return fmt.Errorf("%w：剩余库存不能大于总库存或小于 0", ErrActivityInvalidPrizePool)
				}
			}
		case ActivityPrizeTypeQuota:
			if p.Quota <= 0 || p.Quota >= common.MaxWalletQuota {
				return fmt.Errorf("%w：额度奖品的奖励额度超出允许范围", ErrActivityInvalidPrizePool)
			}
			if p.TotalStock >= 0 {
				hasFiniteStock = true
				if p.RemainingStock < 0 || p.RemainingStock > p.TotalStock {
					return fmt.Errorf("%w：剩余库存不能大于总库存或小于 0", ErrActivityInvalidPrizePool)
				}
			}
		default:
			return fmt.Errorf("%w：不支持的奖品类型", ErrActivityInvalidPrizePool)
		}
	}
	if totalBps != ActivityTotalProbabilityBps {
		return fmt.Errorf("%w：所有奖品爆率总和必须严格等于 100.00%%", ErrActivityInvalidPrizePool)
	}
	if hasFiniteStock && !hasThanks {
		return fmt.Errorf("%w：配置限量库存奖品时至少需包含 1 个「谢谢参与」扇区", ErrActivityInvalidPrizePool)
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

func ReplaceActivityPrizes(prizes []ActivityPrize) ([]ActivityPrize, error) {
	if err := ValidateActivityPrizePool(prizes); err != nil {
		return nil, err
	}
	now := activityNow().Unix()
	var result []ActivityPrize
	err := DB.Transaction(func(tx *gorm.DB) error {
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
			existingMap[item.Id] = item
		}

		keepIds := make([]int, 0, len(prizes))
		for idx, item := range prizes {
			totalStock := item.TotalStock
			remainingStock := item.RemainingStock
			quota := item.Quota
			if item.Type == ActivityPrizeTypeThanks {
				totalStock = -1
				remainingStock = -1
				quota = 0
			} else if item.UnlimitedStock || totalStock < 0 {
				totalStock = -1
				remainingStock = -1
			}
			if item.Type != ActivityPrizeTypeQuota {
				quota = 0
			}

			if item.Id > 0 {
				if prev, ok := existingMap[item.Id]; ok {
					prev.Name = strings.TrimSpace(item.Name)
					prev.Description = strings.TrimSpace(item.Description)
					prev.Type = item.Type
					prev.Quota = quota
					prev.ProbabilityBps = item.ProbabilityBps
					prev.TotalStock = totalStock
					prev.RemainingStock = remainingStock
					prev.ImageId = item.ImageId
					prev.Color = strings.TrimSpace(item.Color)
					prev.SortOrder = idx
					prev.UpdatedTime = now
					if err := tx.Save(&prev).Error; err != nil {
						return err
					}
					keepIds = append(keepIds, prev.Id)
					continue
				}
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
		return nil, err
	}
	return result, nil
}

func CreateActivityPrizeImage(img *ActivityPrizeImage) (*ActivityPrizeImage, error) {
	if img == nil || len(img.Data) == 0 {
		return nil, errors.New("image data is empty")
	}
	img.CreatedTime = activityNow().Unix()
	if err := DB.Create(img).Error; err != nil {
		return nil, err
	}
	return img, nil
}

func GetActivityPrizeImage(id int) (*ActivityPrizeImage, error) {
	if id <= 0 {
		return nil, ErrActivityImageNotFound
	}
	var img ActivityPrizeImage
	err := DB.Where("id = ?", id).First(&img).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrActivityImageNotFound
	}
	if err != nil {
		return nil, err
	}
	return &img, nil
}

func ensureActivityUserRoundStateTx(tx *gorm.DB, roundId int, userId int, now int64) (*ActivityUserRoundState, error) {
	row := ActivityUserRoundState{
		RoundId:     roundId,
		UserId:      userId,
		UpdatedTime: now,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		return nil, err
	}
	var state ActivityUserRoundState
	if err := lockForUpdate(tx).Where("round_id = ? AND user_id = ?", roundId, userId).First(&state).Error; err != nil {
		return nil, err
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
	if err := lockForUpdate(tx).Where("round_id = ? AND user_id = ? AND draw_date = ?", roundId, userId, drawDate).First(&usage).Error; err != nil {
		return nil, err
	}
	return &usage, nil
}

func buildActivityUserDrawSummary(cfg *ActivityConfig, state *ActivityUserRoundState, freeUsed int) ActivityUserDrawSummary {
	dailyTotal := cfg.DailyFreeDraws
	if dailyTotal < 0 {
		dailyTotal = 0
	}
	if freeUsed < 0 {
		freeUsed = 0
	}
	dailyRemaining := dailyTotal - freeUsed
	if dailyRemaining < 0 {
		dailyRemaining = 0
	}
	bonus := 0
	inviteAwarded := 0
	topupCumulative := int64(0)
	topupAwarded := 0
	totalUsed := 0
	if state != nil {
		if state.BonusDraws > 0 {
			bonus = state.BonusDraws
		}
		inviteAwarded = state.InviteDrawsAwarded
		topupCumulative = state.TopupCumulativeQuota
		topupAwarded = state.TopupDrawsAwarded
		totalUsed = state.TotalDrawsUsed
	}

	nextTopupRemaining := int64(0)
	if cfg.TopupThresholdQuota > 0 && cfg.TopupRewardDraws > 0 {
		if cfg.TopupMaxDraws == 0 || topupAwarded < cfg.TopupMaxDraws {
			threshold := int64(cfg.TopupThresholdQuota)
			rem := topupCumulative % threshold
			nextTopupRemaining = threshold - rem
		}
	}

	return ActivityUserDrawSummary{
		RoundId:                 cfg.RoundId,
		DailyFreeTotal:          dailyTotal,
		DailyFreeUsed:           freeUsed,
		DailyFreeRemaining:      dailyRemaining,
		BonusDraws:              bonus,
		TotalAvailableDraws:     dailyRemaining + bonus,
		InviteDrawsAwarded:      inviteAwarded,
		TopupCumulativeQuota:    topupCumulative,
		TopupDrawsAwarded:       topupAwarded,
		NextTopupRemainingQuota: nextTopupRemaining,
		TotalDrawsUsed:          totalUsed,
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
	today := activityNow().Format("2006-01-02")

	var state ActivityUserRoundState
	err := DB.Where("round_id = ? AND user_id = ?", cfg.RoundId, userId).First(&state).Error
	var statePtr *ActivityUserRoundState
	if err == nil {
		statePtr = &state
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return ActivityUserDrawSummary{}, err
	}

	var usage ActivityDailyUsage
	freeUsed := 0
	err = DB.Where("round_id = ? AND user_id = ? AND draw_date = ?", cfg.RoundId, userId, today).First(&usage).Error
	if err == nil {
		freeUsed = usage.FreeUsed
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return ActivityUserDrawSummary{}, err
	}

	return buildActivityUserDrawSummary(cfg, statePtr, freeUsed), nil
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

// ExecuteActivityDraw performs one atomic lottery spin for userId.
// Priority: daily free draws first, then round bonus draws.
// Stock deduction and quota crediting happen atomically inside the transaction.
func ExecuteActivityDraw(userId int) (*ActivityDrawResult, error) {
	return executeActivityDrawWithRoll(userId, rollActivityBps)
}

func executeActivityDrawWithRoll(userId int, rollFn func() (int, error)) (*ActivityDrawResult, error) {
	nowTime := activityNow()
	now := nowTime.Unix()
	today := nowTime.Format("2006-01-02")

	var (
		createdRecord *ActivityDrawRecord
		awardedPrize  ActivityPrize
		degraded      bool
		drawSummary   ActivityUserDrawSummary
		creditedQuota int
	)

	err := DB.Transaction(func(tx *gorm.DB) error {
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

		// Ensure user round state and consume 1 draw chance atomically.
		state, err := ensureActivityUserRoundStateTx(tx, cfg.RoundId, userId, now)
		if err != nil {
			return err
		}

		chanceSource := ""
		freeUsedAfter := 0
		if cfg.DailyFreeDraws > 0 {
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
						"updated_time":     now,
					}).Error; err != nil {
					return err
				}
				state.TotalDrawsUsed++
			}
		}

		if chanceSource == "" {
			res := tx.Model(&ActivityUserRoundState{}).
				Where("id = ? AND bonus_draws > 0", state.Id).
				Updates(map[string]any{
					"bonus_draws":      gorm.Expr("bonus_draws - 1"),
					"total_draws_used": gorm.Expr("total_draws_used + 1"),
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

		selected := *rolledPrize
		originalPrizeId := 0
		if selected.Type != ActivityPrizeTypeThanks && selected.TotalStock >= 0 {
			res := tx.Model(&ActivityPrize{}).
				Where("id = ? AND remaining_stock > 0", selected.Id).
				Updates(map[string]any{
					"remaining_stock": gorm.Expr("remaining_stock - 1"),
					"updated_time":    now,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 1 {
				selected.RemainingStock--
			} else {
				// Out of stock: degrade to the first "thanks" prize in the pool.
				var fallback *ActivityPrize
				for i := range prizes {
					if prizes[i].Type == ActivityPrizeTypeThanks {
						fallback = &prizes[i]
						break
					}
				}
				if fallback == nil {
					return ErrActivityInvalidPrizePool
				}
				originalPrizeId = selected.Id
				selected = *fallback
				degraded = true
			}
		}
		selected.hydrateDerived()
		awardedPrize = selected

		record := &ActivityDrawRecord{
			RoundId:         cfg.RoundId,
			UserId:          userId,
			PrizeId:         selected.Id,
			OriginalPrizeId: originalPrizeId,
			PrizeName:       selected.Name,
			PrizeType:       selected.Type,
			PrizeQuota:      selected.Quota,
			PrizeImageId:    selected.ImageId,
			ChanceSource:    chanceSource,
			CreatedTime:     now,
		}

		switch selected.Type {
		case ActivityPrizeTypeThanks:
			record.ClaimStatus = ActivityClaimStatusNone
		case ActivityPrizeTypeQuota:
			if err := creditTopUpQuota(tx, userId, selected.Quota, nil); err != nil {
				return err
			}
			creditedQuota = selected.Quota
			record.ClaimStatus = ActivityClaimStatusAutoIssued
			record.ClaimedTime = now
		case ActivityPrizeTypeManual:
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
		drawSummary = buildActivityUserDrawSummary(&cfg, state, freeUsedAfter)
		return nil
	})
	if err != nil {
		return nil, err
	}

	if creditedQuota > 0 {
		syncCreditUserQuotaCache(userId, creditedQuota, "activity prize")
		RecordLog(userId, LogTypeSystem, fmt.Sprintf("活动抽奖获得额度奖励 %s（奖品：%s）", logger.LogQuota(creditedQuota), awardedPrize.Name))
	}

	return &ActivityDrawResult{
		Record:      createdRecord,
		Prize:       &awardedPrize,
		Degraded:    degraded,
		DrawSummary: drawSummary,
	}, nil
}

// HandleActivityInviteRegistration records or awards invite draw chances when a new user registers.
// Failures are logged and never block registration.
func HandleActivityInviteRegistration(inviterId int, inviteeId int) {
	if DB == nil || inviterId <= 0 || inviteeId <= 0 || inviterId == inviteeId {
		return
	}
	now := activityNow().Unix()
	err := DB.Transaction(func(tx *gorm.DB) error {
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

		if cfg.InviteRequireTopup {
			pending := ActivityInviteGrant{
				RoundId:      cfg.RoundId,
				InviterId:    inviterId,
				InviteeId:    inviteeId,
				Status:       ActivityInviteStatusPending,
				DrawsAwarded: 0,
				TriggerType:  "topup",
				CreatedTime:  now,
				UpdatedTime:  now,
			}
			return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&pending).Error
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
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&grant)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 || award <= 0 {
			return nil
		}

		if err := tx.Model(&ActivityUserRoundState{}).
			Where("id = ?", state.Id).
			Updates(map[string]any{
				"bonus_draws":          gorm.Expr("bonus_draws + ?", award),
				"invite_draws_awarded": gorm.Expr("invite_draws_awarded + ?", award),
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
// (for both online top-ups and redemption code recharges) and completes any
// pending invite-requires-topup grant for userId's inviter.
// Failures are logged and never roll back the completed recharge.
func HandleActivityRecharge(userId int, quota int64, sourceType string, sourceRef string) {
	if DB == nil || userId <= 0 || quota <= 0 || strings.TrimSpace(sourceRef) == "" {
		return
	}
	now := activityNow().Unix()
	err := DB.Transaction(func(tx *gorm.DB) error {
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
		if cfg.RoundId <= 0 {
			cfg.RoundId = 1
		}

		// 1. Complete pending invite-requires-topup grant if invitee registered during this round.
		if cfg.InviteRewardDraws > 0 {
			var pending ActivityInviteGrant
			err := lockForUpdate(tx).
				Where("round_id = ? AND invitee_id = ? AND status = ?", cfg.RoundId, userId, ActivityInviteStatusPending).
				First(&pending).Error
			if err == nil {
				state, err := ensureActivityUserRoundStateTx(tx, cfg.RoundId, pending.InviterId, now)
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
				flipRes := tx.Model(&ActivityInviteGrant{}).
					Where("id = ? AND status = ?", pending.Id, ActivityInviteStatusPending).
					Updates(map[string]any{
						"status":        ActivityInviteStatusGranted,
						"draws_awarded": award,
						"updated_time":  now,
					})
				if flipRes.Error != nil {
					return flipRes.Error
				}
				if flipRes.RowsAffected == 1 && award > 0 {
					if err := tx.Model(&ActivityUserRoundState{}).
						Where("id = ?", state.Id).
						Updates(map[string]any{
							"bonus_draws":          gorm.Expr("bonus_draws + ?", award),
							"invite_draws_awarded": gorm.Expr("invite_draws_awarded + ?", award),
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
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}

		// 2. Process cumulative top-up reward for userId.
		if cfg.TopupThresholdQuota <= 0 || cfg.TopupRewardDraws <= 0 {
			return nil
		}

		topupGrant := ActivityTopupGrant{
			RoundId:      cfg.RoundId,
			UserId:       userId,
			SourceType:   sourceType,
			SourceRef:    sourceRef,
			Quota:        quota,
			DrawsAwarded: 0,
			CreatedTime:  now,
		}
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&topupGrant)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			// Idempotent retry: this sourceRef was already counted.
			return nil
		}

		state, err := ensureActivityUserRoundStateTx(tx, cfg.RoundId, userId, now)
		if err != nil {
			return err
		}
		newCumulative := state.TopupCumulativeQuota + quota
		steps := newCumulative / int64(cfg.TopupThresholdQuota)
		maxCap := int64(ActivityMaxCapDraws)
		if cfg.TopupMaxDraws > 0 && int64(cfg.TopupMaxDraws) < maxCap {
			maxCap = int64(cfg.TopupMaxDraws)
		}
		var targetAwarded int
		if steps > maxCap/int64(cfg.TopupRewardDraws) {
			targetAwarded = int(maxCap)
		} else {
			targetAwarded = int(steps * int64(cfg.TopupRewardDraws))
			if int64(targetAwarded) > maxCap {
				targetAwarded = int(maxCap)
			}
		}
		deltaDraws := targetAwarded - state.TopupDrawsAwarded
		if deltaDraws < 0 {
			deltaDraws = 0
		}

		if err := tx.Model(&ActivityUserRoundState{}).
			Where("id = ?", state.Id).
			Updates(map[string]any{
				"topup_cumulative_quota": newCumulative,
				"topup_draws_awarded":    state.TopupDrawsAwarded + deltaDraws,
				"bonus_draws":            gorm.Expr("bonus_draws + ?", deltaDraws),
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
		return nil, errors.New("invalid draw adjustment delta")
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
	err := DB.Transaction(func(tx *gorm.DB) error {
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
		query = query.Where("prize_type <> ?", ActivityPrizeTypeThanks)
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

	if filter.OnlyWinners {
		query = query.Where("prize_type <> ?", ActivityPrizeTypeThanks)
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
		var matchedUserIds []int
		like := "%" + kw + "%"
		_ = DB.Model(&User{}).Where("username LIKE ? OR display_name LIKE ?", like, like).Pluck("id", &matchedUserIds).Error
		upperLike := "%" + strings.ToUpper(kw) + "%"
		if len(matchedUserIds) > 0 {
			query = query.Where("redeem_code LIKE ? OR prize_name LIKE ? OR user_id IN ?", upperLike, like, matchedUserIds)
		} else {
			query = query.Where("redeem_code LIKE ? OR prize_name LIKE ?", upperLike, like)
		}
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
	err := DB.Transaction(func(tx *gorm.DB) error {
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
	err := DB.Transaction(func(tx *gorm.DB) error {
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
		var matchedUserIds []int
		like := "%" + kw + "%"
		_ = DB.Model(&User{}).Where("username LIKE ? OR display_name LIKE ?", like, like).Pluck("id", &matchedUserIds).Error
		if len(matchedUserIds) > 0 {
			query = query.Where("remark LIKE ? OR user_id IN ?", like, matchedUserIds)
		} else {
			query = query.Where("remark LIKE ?", like)
		}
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
