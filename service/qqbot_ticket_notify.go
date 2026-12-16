package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/bytedance/gopkg/util/gopool"
)

const (
	qqBotTicketEventNew         = "new"
	qqBotTicketEventReply       = "reply"
	qqBotTicketContentMaxRunes  = 200
	qqBotTicketNotifyTimeout    = 20 * time.Second
)

func FormatQQBotTicketNotification(
	eventType string,
	ticket *model.Ticket,
	username string,
	content string,
	imageCount int,
	createdTime int64,
	includeURL bool,
	serverAddress string,
) string {
	header := fmt.Sprintf("【新工单通知】#%d", ticket.Id)
	if eventType == qqBotTicketEventReply {
		header = fmt.Sprintf("【工单新回复】#%d", ticket.Id)
	}

	userDisplay := fmt.Sprintf("ID: %d", ticket.UserId)
	if trimmedUser := strings.TrimSpace(username); trimmedUser != "" {
		userDisplay = fmt.Sprintf("%s (ID: %d)", trimmedUser, ticket.UserId)
	}

	summary := formatQQBotTicketSummary(content, imageCount)
	ts := createdTime
	if ts <= 0 {
		ts = time.Now().Unix()
	}

	lines := []string{
		header,
		fmt.Sprintf("标题：%s", ticket.Subject),
		fmt.Sprintf("用户：%s", userDisplay),
		fmt.Sprintf("内容：%s", summary),
	}
	if imageCount > 0 {
		lines = append(lines, fmt.Sprintf("附件：%d 张图片", imageCount))
	}
	lines = append(lines, fmt.Sprintf("时间：%s", time.Unix(ts, 0).Format("2006-01-02 15:04:05")))

	if includeURL {
		baseURL := strings.TrimRight(strings.TrimSpace(serverAddress), "/")
		if baseURL != "" {
			lines = append(lines, fmt.Sprintf("后台处理：%s/ticket-management", baseURL))
		}
	}
	return strings.Join(lines, "\n")
}

func formatQQBotTicketSummary(raw string, imageCount int) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if imageCount > 0 {
			return "[仅图片消息]"
		}
		return "[无正文]"
	}

	rawLines := strings.Split(trimmed, "\n")
	compactLines := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		clean := strings.TrimSpace(line)
		if clean == "" {
			continue
		}
		compactLines = append(compactLines, clean)
	}
	summary := strings.Join(compactLines, "\n")
	if utf8.RuneCountInString(summary) > qqBotTicketContentMaxRunes {
		runes := []rune(summary)
		summary = string(runes[:qqBotTicketContentMaxRunes]) + "..."
	}
	return summary
}

func DispatchQQBotNewTicketNotify(ticket *model.Ticket, content string, imageCount int) {
	if ticket == nil {
		return
	}
	snap := operation_setting.GetQQBotSettingSnapshot()
	if !snap.Enabled || !snap.NotifyNewTicket || !snap.HasCredentials() {
		return
	}
	targets := snap.EnabledTargets()
	if len(targets) == 0 {
		return
	}

	ticketCopy := *ticket
	dispatchQQBotTicketNotifyAsync(snap, targets, qqBotTicketEventNew, &ticketCopy, content, imageCount, ticketCopy.CreatedTime)
}

func DispatchQQBotTicketReplyNotify(ticket *model.Ticket, message *model.TicketMessage, imageCount int) {
	if ticket == nil || message == nil {
		return
	}
	snap := operation_setting.GetQQBotSettingSnapshot()
	if !snap.Enabled || !snap.NotifyUserReply || !snap.HasCredentials() {
		return
	}
	targets := snap.EnabledTargets()
	if len(targets) == 0 {
		return
	}

	ticketCopy := *ticket
	content := message.Content
	createdTime := message.CreatedTime
	dispatchQQBotTicketNotifyAsync(snap, targets, qqBotTicketEventReply, &ticketCopy, content, imageCount, createdTime)
}

func dispatchQQBotTicketNotifyAsync(
	snap *operation_setting.QQBotSettingSnapshot,
	targets []operation_setting.QQBotTarget,
	eventType string,
	ticket *model.Ticket,
	content string,
	imageCount int,
	createdTime int64,
) {
	gopool.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), qqBotTicketNotifyTimeout)
		defer cancel()

		username := ticket.Username
		if username == "" && model.DB != nil {
			if name, err := model.GetUsernameById(ticket.UserId, false); err == nil {
				username = name
			}
		}

		body := FormatQQBotTicketNotification(
			eventType,
			ticket,
			username,
			content,
			imageCount,
			createdTime,
			snap.IncludeTicketURL,
			system_setting.ServerAddress,
		)

		for _, target := range targets {
			if err := SendQQBotTextMessage(ctx, snap, target.Type, target.OpenID, body, ""); err != nil {
				common.SysError(fmt.Sprintf("QQ Bot ticket notification failed (ticket=#%d target=%s:%s): %v", ticket.Id, target.Type, target.OpenID, err))
			}
		}
	})
}
