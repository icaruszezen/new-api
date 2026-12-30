package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

var (
	ErrActivityDrawInProgress = errors.New("activity draw is already in progress")
	ErrActivityInvalidConfig  = errors.New("invalid activity configuration")
	ErrActivityRemarkRequired = errors.New("remark is required")
)

var activityDrawInFlight sync.Map

// AcquireActivityDrawLock prevents the same user from firing overlapping spin
// requests in parallel; the database transaction remains the final authority.
func AcquireActivityDrawLock(userId int) (func(), error) {
	if _, loaded := activityDrawInFlight.LoadOrStore(userId, struct{}{}); loaded {
		return nil, ErrActivityDrawInProgress
	}
	return func() {
		activityDrawInFlight.Delete(userId)
	}, nil
}

type ActivityConfigInput struct {
	Visible             bool   `json:"visible"`
	MenuTitle           string `json:"menu_title"`
	Title               string `json:"title"`
	RulesMarkdown       string `json:"rules_markdown"`
	StartTime           int64  `json:"start_time"`
	EndTime             int64  `json:"end_time"`
	DailyFreeDraws      int    `json:"daily_free_draws"`
	InviteRewardDraws   int    `json:"invite_reward_draws"`
	InviteRequireTopup  bool   `json:"invite_require_topup"`
	InviteMaxDraws      int    `json:"invite_max_draws"`
	TopupThresholdQuota int    `json:"topup_threshold_quota"`
	TopupRewardDraws    int    `json:"topup_reward_draws"`
	TopupMaxDraws       int    `json:"topup_max_draws"`
}

type ActivityPrizeInput struct {
	Id             int     `json:"id"`
	Name           string  `json:"name"`
	Description    string  `json:"description"`
	Type           string  `json:"type"`
	Quota          int     `json:"quota"`
	Probability    float64 `json:"probability"`
	UnlimitedStock bool    `json:"unlimited_stock"`
	TotalStock     int     `json:"total_stock"`
	RemainingStock int     `json:"remaining_stock"`
	ImageId        int     `json:"image_id"`
	Color          string  `json:"color"`
}

func SaveActivityConfig(input ActivityConfigInput, operatorId int) (*model.ActivityConfig, error) {
	if len([]rune(strings.TrimSpace(input.MenuTitle))) > 64 {
		return nil, errors.New("菜单标题不能超过 64 个字符")
	}
	if len([]rune(strings.TrimSpace(input.Title))) > 128 {
		return nil, errors.New("活动标题不能超过 128 个字符")
	}
	if len([]rune(input.RulesMarkdown)) > 20000 {
		return nil, errors.New("活动规则说明过长")
	}
	if input.StartTime < 0 || input.EndTime < 0 {
		return nil, errors.New("活动时间不能为负数")
	}
	if input.StartTime > 0 && input.EndTime > 0 && input.EndTime <= input.StartTime {
		return nil, errors.New("活动结束时间必须晚于开始时间")
	}
	if input.DailyFreeDraws < 0 || input.DailyFreeDraws > model.ActivityMaxDailyFreeDraws {
		return nil, errors.New("每日免费抽奖次数超出允许范围")
	}
	if input.InviteRewardDraws < 0 || input.InviteRewardDraws > model.ActivityMaxRewardDraws {
		return nil, errors.New("邀请赠送抽奖次数超出允许范围")
	}
	if input.InviteMaxDraws < 0 || input.InviteMaxDraws > model.ActivityMaxCapDraws {
		return nil, errors.New("邀请获次上限超出允许范围")
	}
	if input.TopupThresholdQuota < 0 || input.TopupThresholdQuota >= common.MaxWalletQuota {
		return nil, errors.New("充值门槛额度超出允许范围")
	}
	if input.TopupRewardDraws < 0 || input.TopupRewardDraws > model.ActivityMaxRewardDraws {
		return nil, errors.New("充值赠送抽奖次数超出允许范围")
	}
	if input.TopupMaxDraws < 0 || input.TopupMaxDraws > model.ActivityMaxCapDraws {
		return nil, errors.New("充值获次上限超出允许范围")
	}

	cfg := &model.ActivityConfig{
		Visible:             input.Visible,
		MenuTitle:           strings.TrimSpace(input.MenuTitle),
		Title:               strings.TrimSpace(input.Title),
		RulesMarkdown:       input.RulesMarkdown,
		StartTime:           input.StartTime,
		EndTime:             input.EndTime,
		DailyFreeDraws:      input.DailyFreeDraws,
		InviteRewardDraws:   input.InviteRewardDraws,
		InviteRequireTopup:  input.InviteRequireTopup,
		InviteMaxDraws:      input.InviteMaxDraws,
		TopupThresholdQuota: input.TopupThresholdQuota,
		TopupRewardDraws:    input.TopupRewardDraws,
		TopupMaxDraws:       input.TopupMaxDraws,
		UpdatedBy:           operatorId,
	}
	return model.SaveActivityConfig(cfg)
}

func SaveActivityPrizes(inputs []ActivityPrizeInput) ([]model.ActivityPrize, error) {
	prizes := make([]model.ActivityPrize, 0, len(inputs))
	for _, in := range inputs {
		if math.IsNaN(in.Probability) || math.IsInf(in.Probability, 0) || in.Probability < 0 || in.Probability > 100 {
			return nil, model.ErrActivityInvalidPrizePool
		}
		bps := int(math.Round(in.Probability * 100))
		totalStock := in.TotalStock
		remainingStock := in.RemainingStock
		if in.Type == model.ActivityPrizeTypeThanks || in.UnlimitedStock || totalStock < 0 {
			totalStock = -1
			remainingStock = -1
		}
		prizes = append(prizes, model.ActivityPrize{
			Id:             in.Id,
			Name:           strings.TrimSpace(in.Name),
			Description:    strings.TrimSpace(in.Description),
			Type:           strings.TrimSpace(in.Type),
			Quota:          in.Quota,
			ProbabilityBps: bps,
			TotalStock:     totalStock,
			RemainingStock: remainingStock,
			UnlimitedStock: totalStock < 0,
			ImageId:        in.ImageId,
			Color:          strings.TrimSpace(in.Color),
		})
	}
	return model.ReplaceActivityPrizes(prizes)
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
