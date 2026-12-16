package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gorilla/websocket"
)

const (
	qqBotOpDispatch       = 0
	qqBotOpHeartbeat      = 1
	qqBotOpIdentify       = 2
	qqBotOpResume         = 6
	qqBotOpReconnect      = 7
	qqBotOpInvalidSession = 9
	qqBotOpHello          = 10
	qqBotOpHeartbeatACK   = 11

	// GROUP_AND_C2C_EVENT (1 << 25): single-chat and group bot events only.
	qqBotIntentGroupAndC2C = 1 << 25

	qqBotLeaseTTLSeconds    = 45
	qqBotLeaseRenewInterval = 15 * time.Second
	qqBotStandbyPollDelay   = 5 * time.Second
	qqBotMinBackoff         = 2 * time.Second
	qqBotMaxBackoff         = 60 * time.Second
)

type qqBotWSPayload struct {
	ID string          `json:"id,omitempty"`
	Op int             `json:"op"`
	D  json.RawMessage `json:"d,omitempty"`
	S  *int64          `json:"s,omitempty"`
	T  string          `json:"t,omitempty"`
}

type qqBotWSOutgoing struct {
	Op int `json:"op"`
	D  any `json:"d"`
}

type qqBotHelloData struct {
	HeartbeatInterval int64 `json:"heartbeat_interval"`
}

type qqBotIdentifyData struct {
	Token      string            `json:"token"`
	Intents    int               `json:"intents"`
	Shard      [2]int            `json:"shard"`
	Properties map[string]string `json:"properties"`
}

type qqBotResumeData struct {
	Token     string `json:"token"`
	SessionID string `json:"session_id"`
	Seq       int64  `json:"seq"`
}

type qqBotReadyData struct {
	Version   int    `json:"version"`
	SessionID string `json:"session_id"`
	User      struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	} `json:"user"`
}

type qqBotC2CMessageEvent struct {
	ID      string `json:"id"`
	Content string `json:"content"`
	Author  struct {
		ID         string `json:"id"`
		UserOpenID string `json:"user_openid"`
	} `json:"author"`
}

type qqBotFriendEvent struct {
	OpenID string `json:"openid"`
}

type qqBotGroupAtMessageEvent struct {
	ID          string `json:"id"`
	Content     string `json:"content"`
	GroupID     string `json:"group_id"`
	GroupOpenID string `json:"group_openid"`
	Author      struct {
		ID           string `json:"id"`
		MemberOpenID string `json:"member_openid"`
	} `json:"author"`
}

type qqBotGroupAddEvent struct {
	GroupID     string `json:"group_id"`
	GroupOpenID string `json:"group_openid"`
}

type qqBotSessionOutcome int

const (
	qqBotOutcomeRetryWithBackoff qqBotSessionOutcome = iota
	qqBotOutcomeReconnectImmediately
	qqBotOutcomeConfigReload
	qqBotOutcomeLeaseLost
	qqBotOutcomeStopped
)

type qqBotGatewayManager struct {
	mu                sync.Mutex
	started           bool
	rootCtx           context.Context
	rootCancel        context.CancelFunc
	done              chan struct{}
	reloadCh          chan struct{}
	forceCh           chan struct{}
	activeCancel      context.CancelFunc
	activeFingerprint string

	holderID       string
	sessionID      string
	sessionFP      string
	lastSeq        int64
	hasSeq         bool
	canResume      bool
	leaseAcquireFn func(holderID string, ttlSeconds int64) (bool, error)
	leaseReleaseFn func(holderID string) error
	dialer         *websocket.Dialer
}

var defaultQQBotGateway = newQQBotGatewayManager()

func init() {
	operation_setting.RegisterQQBotConfigChangeHook(NotifyQQBotGatewayReload)
}

func newQQBotGatewayManager() *qqBotGatewayManager {
	host, _ := os.Hostname()
	holderID := fmt.Sprintf("qqbot-%s-%d-%d", host, os.Getpid(), time.Now().UnixNano())
	return &qqBotGatewayManager{
		reloadCh:       make(chan struct{}, 1),
		forceCh:        make(chan struct{}, 1),
		holderID:       holderID,
		leaseAcquireFn: model.AcquireOrRenewQQBotGatewayLease,
		leaseReleaseFn: model.ReleaseQQBotGatewayLease,
		dialer:         websocket.DefaultDialer,
	}
}

func StartQQBotGatewayManager() {
	if !common.IsMasterNode {
		return
	}
	defaultQQBotGateway.start()
}

func StopQQBotGatewayManager() {
	defaultQQBotGateway.stop()
}

func NotifyQQBotGatewayReload() {
	defaultQQBotGateway.notifyReload()
}

func ForceReconnectQQBot() {
	defaultQQBotGateway.forceReconnect()
}

func (m *qqBotGatewayManager) start() {
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.rootCtx, m.rootCancel = context.WithCancel(context.Background())
	m.done = make(chan struct{})
	m.started = true
	m.mu.Unlock()

	go m.runLoop()
}

func (m *qqBotGatewayManager) stop() {
	m.mu.Lock()
	if !m.started {
		m.mu.Unlock()
		return
	}
	cancel := m.rootCancel
	activeCancel := m.activeCancel
	done := m.done
	m.started = false
	m.mu.Unlock()

	if activeCancel != nil {
		activeCancel()
	}
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (m *qqBotGatewayManager) notifyReload() {
	snap := operation_setting.GetQQBotSettingSnapshot()
	newFP := snap.ConnectionFingerprint()

	m.mu.Lock()
	if !m.started {
		m.mu.Unlock()
		return
	}
	// Periodic model.SyncOptions fires this hook with identical settings.
	// Keep healthy connections intact when connection parameters did not change.
	if m.activeCancel != nil && snap.Enabled && m.activeFingerprint == newFP {
		m.mu.Unlock()
		return
	}
	activeCancel := m.activeCancel
	m.mu.Unlock()

	if activeCancel != nil {
		activeCancel()
	}
	select {
	case m.reloadCh <- struct{}{}:
	default:
	}
}

func (m *qqBotGatewayManager) forceReconnect() {
	m.mu.Lock()
	m.canResume = false
	m.sessionID = ""
	m.hasSeq = false
	m.lastSeq = 0
	activeCancel := m.activeCancel
	m.mu.Unlock()

	InvalidateQQBotAccessToken()
	if activeCancel != nil {
		activeCancel()
	}
	select {
	case m.forceCh <- struct{}{}:
	default:
	}
}

func (m *qqBotGatewayManager) runLoop() {
	defer func() {
		_ = m.leaseReleaseFn(m.holderID)
		close(m.done)
	}()

	backoff := qqBotMinBackoff
	hasLease := false

	for {
		if m.rootCtx.Err() != nil {
			return
		}

		snap := operation_setting.GetQQBotSettingSnapshot()
		if !snap.Enabled || !snap.HasCredentials() {
			if hasLease {
				_ = m.leaseReleaseFn(m.holderID)
				hasLease = false
			}
			m.clearSessionState()
			setQQBotRuntimeStatus(QQBotRuntimeStatus{
				State:     QQBotStateDisabled,
				Connected: false,
			}, true)
			backoff = qqBotMinBackoff
			if !m.waitUntilSignal(30 * time.Second) {
				return
			}
			continue
		}

		acquired, err := m.leaseAcquireFn(m.holderID, qqBotLeaseTTLSeconds)
		if err != nil {
			common.SysLog(fmt.Sprintf("QQ Bot gateway lease check failed: %v", err))
			if !m.waitUntilSignal(qqBotStandbyPollDelay) {
				return
			}
			continue
		}
		if !acquired {
			hasLease = false
			setQQBotRuntimeStatus(QQBotRuntimeStatus{
				State:     QQBotStateStandby,
				Connected: false,
			}, false)
			if !m.waitUntilSignal(qqBotStandbyPollDelay) {
				return
			}
			continue
		}
		hasLease = true

		outcome, runErr := m.runSingleSession(snap)
		switch outcome {
		case qqBotOutcomeStopped:
			return
		case qqBotOutcomeConfigReload:
			backoff = qqBotMinBackoff
			continue
		case qqBotOutcomeReconnectImmediately:
			backoff = qqBotMinBackoff
			continue
		case qqBotOutcomeLeaseLost:
			hasLease = false
			backoff = qqBotMinBackoff
			continue
		default:
			if runErr != nil {
				common.SysLog(fmt.Sprintf("QQ Bot WebSocket disconnected: %v (retrying in %s)", runErr, backoff))
				updateQQBotRuntimeStatus(true, func(st *QQBotRuntimeStatus) {
					st.State = QQBotStateError
					st.Connected = false
					st.LastError = runErr.Error()
					st.LastErrorAt = common.GetTimestamp()
				})
			} else {
				updateQQBotRuntimeStatus(true, func(st *QQBotRuntimeStatus) {
					st.State = QQBotStateReconnecting
					st.Connected = false
				})
			}
			if !m.waitUntilSignal(backoff) {
				return
			}
			backoff *= 2
			if backoff > qqBotMaxBackoff {
				backoff = qqBotMaxBackoff
			}
		}
	}
}

func (m *qqBotGatewayManager) clearSessionState() {
	m.mu.Lock()
	m.sessionID = ""
	m.sessionFP = ""
	m.lastSeq = 0
	m.hasSeq = false
	m.canResume = false
	m.mu.Unlock()
}

func (m *qqBotGatewayManager) waitUntilSignal(delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-m.rootCtx.Done():
		return false
	case <-m.reloadCh:
		return true
	case <-m.forceCh:
		return true
	case <-timer.C:
		return true
	}
}

func (m *qqBotGatewayManager) runSingleSession(snap *operation_setting.QQBotSettingSnapshot) (qqBotSessionOutcome, error) {
	fingerprint := snap.ConnectionFingerprint()
	sessionCtx, sessionCancel := context.WithCancel(m.rootCtx)

	m.mu.Lock()
	m.activeCancel = sessionCancel
	m.activeFingerprint = fingerprint
	m.mu.Unlock()

	defer func() {
		sessionCancel()
		m.mu.Lock()
		m.activeCancel = nil
		m.activeFingerprint = ""
		m.mu.Unlock()
	}()

	updateQQBotRuntimeStatus(true, func(st *QQBotRuntimeStatus) {
		st.State = QQBotStateConnecting
		st.Connected = false
	})

	token, err := GetQQBotAccessToken(sessionCtx, snap)
	if err != nil {
		return m.classifyCancelOrError(sessionCtx, err)
	}

	gatewayURL, err := FetchQQBotGatewayURL(sessionCtx, snap)
	if err != nil {
		return m.classifyCancelOrError(sessionCtx, err)
	}

	updateQQBotRuntimeStatus(true, func(st *QQBotRuntimeStatus) {
		st.GatewayURL = gatewayURL
	})

	dialer := m.dialer
	if dialer == nil {
		dialer = websocket.DefaultDialer
	}
	conn, _, err := dialer.DialContext(sessionCtx, gatewayURL, nil)
	if err != nil {
		return m.classifyCancelOrError(sessionCtx, fmt.Errorf("dial QQ Bot WebSocket %s: %w", gatewayURL, err))
	}

	var writeMu sync.Mutex
	writeJSON := func(v any) error {
		data, marshalErr := common.Marshal(v)
		if marshalErr != nil {
			return marshalErr
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteMessage(websocket.TextMessage, data)
	}

	closeConn := func() {
		_ = conn.Close()
	}

	// Ensure context cancellation immediately unblocks conn.ReadMessage.
	stopWatch := make(chan struct{})
	defer close(stopWatch)
	go func() {
		select {
		case <-sessionCtx.Done():
			closeConn()
		case <-stopWatch:
		}
	}()

	// First gateway frame must be OpCode 10 Hello with heartbeat_interval.
	_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	_, helloRaw, err := conn.ReadMessage()
	if err != nil {
		closeConn()
		return m.classifyCancelOrError(sessionCtx, fmt.Errorf("read QQ Bot Hello frame: %w", err))
	}
	_ = conn.SetReadDeadline(time.Time{})

	var helloPayload qqBotWSPayload
	if err := common.Unmarshal(helloRaw, &helloPayload); err != nil {
		closeConn()
		return qqBotOutcomeRetryWithBackoff, fmt.Errorf("decode QQ Bot Hello frame: %w", err)
	}
	if helloPayload.Op != qqBotOpHello {
		closeConn()
		return qqBotOutcomeRetryWithBackoff, fmt.Errorf("expected QQ Bot Hello (op=10), got op=%d", helloPayload.Op)
	}

	var helloData qqBotHelloData
	_ = common.Unmarshal(helloPayload.D, &helloData)
	heartbeatInterval := time.Duration(helloData.HeartbeatInterval) * time.Millisecond
	if heartbeatInterval <= 0 {
		heartbeatInterval = 45 * time.Second
	}

	// Send OpCode 6 Resume if we have a valid session for the same config, else OpCode 2 Identify.
	m.mu.Lock()
	shouldResume := m.canResume && m.sessionID != "" && m.sessionFP == fingerprint
	resumeSessionID := m.sessionID
	resumeSeq := m.lastSeq
	m.mu.Unlock()

	if shouldResume {
		err = writeJSON(qqBotWSOutgoing{
			Op: qqBotOpResume,
			D: qqBotResumeData{
				Token:     "QQBot " + token,
				SessionID: resumeSessionID,
				Seq:       resumeSeq,
			},
		})
	} else {
		err = writeJSON(qqBotWSOutgoing{
			Op: qqBotOpIdentify,
			D: qqBotIdentifyData{
				Token:   "QQBot " + token,
				Intents: qqBotIntentGroupAndC2C,
				Shard:   [2]int{0, 1},
				Properties: map[string]string{
					"$os":      "linux",
					"$browser": "new-api",
					"$device":  "new-api",
				},
			},
		})
	}
	if err != nil {
		closeConn()
		return m.classifyCancelOrError(sessionCtx, fmt.Errorf("send QQ Bot auth payload: %w", err))
	}

	var missedAcks atomic.Int32
	var leaseLost atomic.Bool

	sendHeartbeat := func() error {
		m.mu.Lock()
		var seq any
		if m.hasSeq {
			seq = m.lastSeq
		}
		m.mu.Unlock()
		return writeJSON(qqBotWSOutgoing{
			Op: qqBotOpHeartbeat,
			D:  seq,
		})
	}

	// Heartbeat and lease renewal goroutine.
	loopDone := make(chan struct{})
	defer close(loopDone)
	go func() {
		hbTicker := time.NewTicker(heartbeatInterval)
		leaseTicker := time.NewTicker(qqBotLeaseRenewInterval)
		defer hbTicker.Stop()
		defer leaseTicker.Stop()

		for {
			select {
			case <-sessionCtx.Done():
				return
			case <-loopDone:
				return
			case <-hbTicker.C:
				if missedAcks.Load() >= 2 {
					common.SysLog("QQ Bot WebSocket heartbeat ACK timeout, closing connection")
					closeConn()
					return
				}
				missedAcks.Add(1)
				if hbErr := sendHeartbeat(); hbErr != nil {
					closeConn()
					return
				}
			case <-leaseTicker.C:
				ok, leaseErr := m.leaseAcquireFn(m.holderID, qqBotLeaseTTLSeconds)
				if leaseErr == nil && !ok {
					leaseLost.Store(true)
					closeConn()
					return
				}
				updateQQBotRuntimeStatus(true, func(_ *QQBotRuntimeStatus) {})
			}
		}
	}()

	// Main WebSocket read loop.
	for {
		_, rawMsg, readErr := conn.ReadMessage()
		if readErr != nil {
			closeConn()
			if leaseLost.Load() {
				return qqBotOutcomeLeaseLost, nil
			}
			return m.classifyCancelOrError(sessionCtx, readErr)
		}

		var payload qqBotWSPayload
		if err := common.Unmarshal(rawMsg, &payload); err != nil {
			common.SysLog(fmt.Sprintf("failed to decode QQ Bot WS frame: %v", err))
			continue
		}

		if payload.S != nil {
			m.mu.Lock()
			m.lastSeq = *payload.S
			m.hasSeq = true
			m.mu.Unlock()
		}

		switch payload.Op {
		case qqBotOpDispatch:
			m.handleDispatchEvent(snap, fingerprint, payload)
		case qqBotOpHeartbeat:
			if err := sendHeartbeat(); err != nil {
				closeConn()
				return qqBotOutcomeRetryWithBackoff, err
			}
		case qqBotOpHeartbeatACK:
			missedAcks.Store(0)
			updateQQBotRuntimeStatus(false, func(st *QQBotRuntimeStatus) {
				st.LastHeartbeatAt = common.GetTimestamp()
			})
		case qqBotOpReconnect:
			closeConn()
			m.mu.Lock()
			m.canResume = m.sessionID != ""
			m.mu.Unlock()
			updateQQBotRuntimeStatus(true, func(st *QQBotRuntimeStatus) {
				st.State = QQBotStateReconnecting
				st.Connected = false
			})
			return qqBotOutcomeReconnectImmediately, nil
		case qqBotOpInvalidSession:
			closeConn()
			m.clearSessionState()
			InvalidateQQBotAccessToken()
			return qqBotOutcomeRetryWithBackoff, errors.New("QQ Bot gateway returned Invalid Session (op=9)")
		}
	}
}

func (m *qqBotGatewayManager) classifyCancelOrError(sessionCtx context.Context, err error) (qqBotSessionOutcome, error) {
	if m.rootCtx.Err() != nil {
		return qqBotOutcomeStopped, nil
	}
	if sessionCtx.Err() != nil {
		return qqBotOutcomeConfigReload, nil
	}
	return qqBotOutcomeRetryWithBackoff, err
}

func (m *qqBotGatewayManager) handleDispatchEvent(snap *operation_setting.QQBotSettingSnapshot, fingerprint string, payload qqBotWSPayload) {
	switch payload.T {
	case "READY":
		var ready qqBotReadyData
		if err := common.Unmarshal(payload.D, &ready); err != nil {
			return
		}
		m.mu.Lock()
		m.sessionID = ready.SessionID
		m.sessionFP = fingerprint
		m.canResume = ready.SessionID != ""
		m.mu.Unlock()

		now := common.GetTimestamp()
		updateQQBotRuntimeStatus(true, func(st *QQBotRuntimeStatus) {
			st.State = QQBotStateConnected
			st.Connected = true
			st.SessionID = ready.SessionID
			st.BotID = ready.User.ID
			st.BotUsername = ready.User.Username
			st.ConnectedAt = now
			st.LastHeartbeatAt = now
			st.LastError = ""
		})

	case "RESUMED":
		now := common.GetTimestamp()
		updateQQBotRuntimeStatus(true, func(st *QQBotRuntimeStatus) {
			st.State = QQBotStateConnected
			st.Connected = true
			st.LastHeartbeatAt = now
			st.LastError = ""
		})

	case "C2C_MESSAGE_CREATE":
		var ev qqBotC2CMessageEvent
		if err := common.Unmarshal(payload.D, &ev); err != nil {
			return
		}
		openID := strings.TrimSpace(ev.Author.UserOpenID)
		if openID == "" {
			openID = strings.TrimSpace(ev.Author.ID)
		}
		if openID == "" {
			return
		}
		RecordQQBotRecentContact(operation_setting.QQBotTargetTypeC2C, openID, payload.T, ev.Content)
		handleQQBotInboundCommand(snap, operation_setting.QQBotTargetTypeC2C, openID, openID, ev.ID, ev.Content)

	case "FRIEND_ADD":
		var ev qqBotFriendEvent
		if err := common.Unmarshal(payload.D, &ev); err != nil {
			return
		}
		if strings.TrimSpace(ev.OpenID) != "" {
			RecordQQBotRecentContact(operation_setting.QQBotTargetTypeC2C, ev.OpenID, payload.T, "")
		}

	case "GROUP_AT_MESSAGE_CREATE":
		var ev qqBotGroupAtMessageEvent
		if err := common.Unmarshal(payload.D, &ev); err != nil {
			return
		}
		groupOpenID := strings.TrimSpace(ev.GroupOpenID)
		if groupOpenID == "" {
			groupOpenID = strings.TrimSpace(ev.GroupID)
		}
		if groupOpenID == "" {
			return
		}
		memberOpenID := strings.TrimSpace(ev.Author.MemberOpenID)
		if memberOpenID == "" {
			memberOpenID = strings.TrimSpace(ev.Author.ID)
		}
		RecordQQBotRecentContact(operation_setting.QQBotTargetTypeGroup, groupOpenID, payload.T, ev.Content)
		handleQQBotInboundCommand(snap, operation_setting.QQBotTargetTypeGroup, groupOpenID, memberOpenID, ev.ID, ev.Content)

	case "GROUP_ADD_ROBOT":
		var ev qqBotGroupAddEvent
		if err := common.Unmarshal(payload.D, &ev); err != nil {
			return
		}
		groupOpenID := strings.TrimSpace(ev.GroupOpenID)
		if groupOpenID == "" {
			groupOpenID = strings.TrimSpace(ev.GroupID)
		}
		if groupOpenID != "" {
			RecordQQBotRecentContact(operation_setting.QQBotTargetTypeGroup, groupOpenID, payload.T, "")
		}
	}
}

// parseQQBotCommand extracts an explicit lightweight command (/ping or /id)
// after stripping optional leading QQ bot mention tags like <@!123456>.
func parseQQBotCommand(raw string) string {
	text := strings.TrimSpace(raw)
	for strings.HasPrefix(text, "<@") {
		endIdx := strings.Index(text, ">")
		if endIdx < 0 {
			break
		}
		text = strings.TrimSpace(text[endIdx+1:])
	}
	cmd := strings.ToLower(strings.TrimSpace(text))
	if cmd == "/ping" || cmd == "/id" {
		return cmd
	}
	return ""
}

func handleQQBotInboundCommand(snap *operation_setting.QQBotSettingSnapshot, targetType string, targetOpenID string, senderOpenID string, msgID string, rawContent string) {
	cmd := parseQQBotCommand(rawContent)
	if cmd == "" || strings.TrimSpace(msgID) == "" {
		return
	}

	var reply string
	switch cmd {
	case "/ping":
		reply = "Pong! QQ Bot WebSocket 连接正常。"
	case "/id":
		if targetType == operation_setting.QQBotTargetTypeGroup {
			reply = fmt.Sprintf("当前群聊 group_openid: %s", targetOpenID)
			if senderOpenID != "" {
				reply += fmt.Sprintf("\n发送者 member_openid: %s", senderOpenID)
			}
		} else {
			reply = fmt.Sprintf("当前单聊 user_openid: %s", targetOpenID)
		}
	default:
		return
	}

	gopool.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := SendQQBotTextMessage(ctx, snap, targetType, targetOpenID, reply, msgID); err != nil {
			common.SysLog(fmt.Sprintf("QQ Bot command reply (%s) failed: %v", cmd, err))
		}
	})
}
