package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
)

const (
	activityDrawLockTTL         = 30 * time.Second
	activityDrawLockReleaseWait = 3 * time.Second
)

const redisReleaseActivityDrawLockScript = `
if redis.call("GET", KEYS[1]) == ARGV[1] then
  return redis.call("DEL", KEYS[1])
end
return 0
`

var (
	ErrActivityDrawInProgress = errors.New("activity draw is already in progress")
	ErrActivityInvalidConfig  = errors.New("invalid activity configuration")
	ErrActivityRemarkRequired = errors.New("remark is required")
)

var activityDrawInFlight sync.Map

// AcquireActivityDrawLock prevents the same user from firing overlapping spin
// requests in parallel across single-instance (sync.Map) or multi-instance (Redis)
// deployments; the database transaction remains the final authority.
func AcquireActivityDrawLock(ctx context.Context, userId int) (func(), error) {
	if common.RedisEnabled && common.RDB != nil {
		tokenBytes := make([]byte, 16)
		if _, err := rand.Read(tokenBytes); err != nil {
			return nil, err
		}
		token := hex.EncodeToString(tokenBytes)
		key := fmt.Sprintf("activity:draw:lock:%d", userId)
		acquired, err := common.RDB.SetNX(ctx, key, token, activityDrawLockTTL).Result()
		if err != nil {
			return nil, err
		}
		if !acquired {
			return nil, ErrActivityDrawInProgress
		}
		return func() {
			releaseCtx, cancel := context.WithTimeout(context.Background(), activityDrawLockReleaseWait)
			defer cancel()
			_ = common.RDB.Eval(releaseCtx, redisReleaseActivityDrawLockScript, []string{key}, token).Err()
		}, nil
	}
	if _, loaded := activityDrawInFlight.LoadOrStore(userId, struct{}{}); loaded {
		return nil, ErrActivityDrawInProgress
	}
	return func() {
		activityDrawInFlight.Delete(userId)
	}, nil
}

type ActivityConfigInput struct {
	Visible                bool   `json:"visible"`
	MenuTitle              string `json:"menu_title"`
	Title                  string `json:"title"`
	RulesMarkdown          string `json:"rules_markdown"`
	StartTime              int64  `json:"start_time"`
	EndTime                int64  `json:"end_time"`
	DailyFreeDraws         int    `json:"daily_free_draws"`
	FreeDrawRequireEmail   bool   `json:"free_draw_require_email"`
	FreeDrawMinAccountDays int    `json:"free_draw_min_account_days"`
	FreeDrawMinTopupQuota  int    `json:"free_draw_min_topup_quota"`
	InviteRewardDraws      int    `json:"invite_reward_draws"`
	InviteRequireTopup     bool   `json:"invite_require_topup"`
	InviteTopupMinQuota    int    `json:"invite_topup_min_quota"`
	InviteMaxDraws         int    `json:"invite_max_draws"`
	TopupThresholdQuota    int    `json:"topup_threshold_quota"`
	TopupRewardDraws       int    `json:"topup_reward_draws"`
	TopupMaxDraws          int    `json:"topup_max_draws"`
	CountRedemptionAsTopup bool   `json:"count_redemption_as_topup"`
}

type ActivityPrizeInput struct {
	Id              int     `json:"id"`
	Name            string  `json:"name"`
	Description     string  `json:"description"`
	Type            string  `json:"type"`
	Quota           int     `json:"quota"`
	Probability     float64 `json:"probability"`
	UnlimitedStock  bool    `json:"unlimited_stock"`
	TotalStock      int     `json:"total_stock"`
	RemainingStock  int     `json:"remaining_stock"`
	ImageId         int     `json:"image_id"`
	Color           string  `json:"color"`
	ExpectedVersion *int64  `json:"expected_version,omitempty"`
	StockDelta      *int    `json:"stock_delta,omitempty"`
	StockEdited     bool    `json:"stock_edited,omitempty"`
}

type ActivityFallbackPrizeInput struct {
	Enabled     bool   `json:"enabled"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MinQuota    int    `json:"min_quota"`
	MaxQuota    int    `json:"max_quota"`
}

func SaveActivityConfig(input ActivityConfigInput, operatorId int) (*model.ActivityConfig, error) {
	trimmedTitle := strings.TrimSpace(input.Title)
	trimmedMenuTitle := strings.TrimSpace(input.MenuTitle)
	if len([]rune(trimmedMenuTitle)) > 64 {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityMenuTitleTooLong, nil)
	}
	if len([]rune(trimmedTitle)) > 128 {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityTitleTooLong, nil)
	}
	syncedTitle := trimmedTitle
	if syncedTitle == "" {
		syncedTitle = trimmedMenuTitle
	}
	syncedMenuTitle := syncedTitle
	if menuRunes := []rune(syncedMenuTitle); len(menuRunes) > 64 {
		syncedMenuTitle = string(menuRunes[:64])
	}
	if len([]rune(input.RulesMarkdown)) > 20000 {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityRulesTooLong, nil)
	}
	if input.StartTime < 0 || input.EndTime < 0 {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityTimeNegative, nil)
	}
	if input.StartTime > 0 && input.EndTime > 0 && input.EndTime <= input.StartTime {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityEndBeforeStart, nil)
	}
	if input.DailyFreeDraws < 0 || input.DailyFreeDraws > model.ActivityMaxDailyFreeDraws {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityDailyFreeOutOfRange, nil)
	}
	if input.FreeDrawMinAccountDays < 0 || input.FreeDrawMinAccountDays > model.ActivityMaxFreeMinAccountDays {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityFreeMinDaysOutOfRange, nil)
	}
	if input.FreeDrawMinTopupQuota < 0 || input.FreeDrawMinTopupQuota >= common.MaxWalletQuota {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityFreeMinTopupOutOfRange, nil)
	}
	if input.InviteRewardDraws < 0 || input.InviteRewardDraws > model.ActivityMaxRewardDraws {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityInviteRewardOutOfRange, nil)
	}
	if input.InviteTopupMinQuota < 0 || input.InviteTopupMinQuota >= common.MaxWalletQuota {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityInviteTopupOutOfRange, nil)
	}
	if input.InviteMaxDraws < 0 || input.InviteMaxDraws > model.ActivityMaxCapDraws {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityInviteMaxOutOfRange, nil)
	}
	if input.TopupThresholdQuota < 0 || input.TopupThresholdQuota >= common.MaxWalletQuota {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityTopupThresholdOutOfRange, nil)
	}
	if input.TopupRewardDraws < 0 || input.TopupRewardDraws > model.ActivityMaxRewardDraws {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityTopupRewardOutOfRange, nil)
	}
	if input.TopupMaxDraws < 0 || input.TopupMaxDraws > model.ActivityMaxCapDraws {
		return nil, model.NewActivityI18nError(ErrActivityInvalidConfig, i18n.MsgActivityTopupMaxOutOfRange, nil)
	}

	cfg := &model.ActivityConfig{
		Visible:                input.Visible,
		MenuTitle:              syncedMenuTitle,
		Title:                  syncedTitle,
		RulesMarkdown:          input.RulesMarkdown,
		StartTime:              input.StartTime,
		EndTime:                input.EndTime,
		DailyFreeDraws:         input.DailyFreeDraws,
		FreeDrawRequireEmail:   input.FreeDrawRequireEmail,
		FreeDrawMinAccountDays: input.FreeDrawMinAccountDays,
		FreeDrawMinTopupQuota:  input.FreeDrawMinTopupQuota,
		InviteRewardDraws:      input.InviteRewardDraws,
		InviteRequireTopup:     input.InviteRequireTopup,
		InviteTopupMinQuota:    input.InviteTopupMinQuota,
		InviteMaxDraws:         input.InviteMaxDraws,
		TopupThresholdQuota:    input.TopupThresholdQuota,
		TopupRewardDraws:       input.TopupRewardDraws,
		TopupMaxDraws:          input.TopupMaxDraws,
		CountRedemptionAsTopup: input.CountRedemptionAsTopup,
		UpdatedBy:              operatorId,
	}
	return model.SaveActivityConfig(cfg)
}

func SaveActivityPrizes(inputs []ActivityPrizeInput) ([]model.ActivityPrize, error) {
	prizes, _, err := SaveActivityPrizesWithFallback(inputs, nil, 0)
	return prizes, err
}

func SaveActivityPrizesWithFallback(inputs []ActivityPrizeInput, fallback *ActivityFallbackPrizeInput, operatorId int) ([]model.ActivityPrize, *model.ActivityConfig, error) {
	prizes := make([]model.ActivityPrize, 0, len(inputs))
	for _, in := range inputs {
		if math.IsNaN(in.Probability) || math.IsInf(in.Probability, 0) || in.Probability < 0 || in.Probability > 100 {
			return nil, nil, model.ErrActivityInvalidPrizePool
		}
		bps := int(math.Round(in.Probability * 100))
		totalStock := in.TotalStock
		remainingStock := in.RemainingStock
		if in.Type == model.ActivityPrizeTypeThanks || in.UnlimitedStock || totalStock < 0 {
			totalStock = -1
			remainingStock = -1
		}
		prizes = append(prizes, model.ActivityPrize{
			Id:              in.Id,
			Name:            strings.TrimSpace(in.Name),
			Description:     strings.TrimSpace(in.Description),
			Type:            strings.TrimSpace(in.Type),
			Quota:           in.Quota,
			ProbabilityBps:  bps,
			TotalStock:      totalStock,
			RemainingStock:  remainingStock,
			UnlimitedStock:  totalStock < 0,
			ImageId:         in.ImageId,
			Color:           strings.TrimSpace(in.Color),
			ExpectedVersion: in.ExpectedVersion,
			StockDelta:      in.StockDelta,
			StockEdited:     in.StockEdited,
		})
	}
	var fallbackCfg *model.ActivityFallbackPrizeConfig
	if fallback != nil {
		fallbackCfg = &model.ActivityFallbackPrizeConfig{
			Enabled:     fallback.Enabled,
			Name:        strings.TrimSpace(fallback.Name),
			Description: strings.TrimSpace(fallback.Description),
			MinQuota:    fallback.MinQuota,
			MaxQuota:    fallback.MaxQuota,
		}
	}
	return model.ReplaceActivityPrizesWithFallback(prizes, fallbackCfg, operatorId)
}

func UploadActivityPrizeImage(ctx context.Context, operatorId int, raw []byte) (*model.ActivityPrizeImage, error) {
	sanitized, err := SanitizeTicketImage(ctx, raw)
	if err != nil {
		return nil, err
	}
	return model.CreateActivityPrizeImage(&model.ActivityPrizeImage{
		MimeType:  sanitized.MimeType,
		Size:      len(sanitized.Data),
		Width:     sanitized.Width,
		Height:    sanitized.Height,
		Sha256:    sanitized.Sha256,
		Data:      sanitized.Data,
		CreatedBy: operatorId,
	})
}
