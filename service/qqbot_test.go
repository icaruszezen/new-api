package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/glebarez/sqlite"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupQQBotServiceTestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousMaster := common.IsMasterNode
	previousRedisEnabled := common.RedisEnabled
	previousServerAddr := system_setting.ServerAddress
	common.RedisEnabled = false

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.Option{},
		&model.SystemTaskLock{},
		&model.User{},
		&model.Ticket{},
		&model.TicketMessage{},
		&model.TicketAttachment{},
	))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	model.DB, model.LOG_DB = db, db
	common.IsMasterNode = true
	model.InitOptionMap()
	InvalidateQQBotAccessToken()
	require.NoError(t, ClearQQBotRecentContacts())

	t.Cleanup(func() {
		StopQQBotGatewayManager()
		InvalidateQQBotAccessToken()
		_ = model.UpdateOptionsBulk(map[string]string{
			operation_setting.QQBotEnabledOptionKey:          "false",
			operation_setting.QQBotAppIDOptionKey:            "",
			operation_setting.QQBotAppSecretOptionKey:        "",
			operation_setting.QQBotAPIBaseURLOptionKey:       "",
			operation_setting.QQBotWSGatewayURLOptionKey:     "",
			operation_setting.QQBotNotifyNewTicketOptionKey:  "true",
			operation_setting.QQBotNotifyUserReplyOptionKey:  "false",
			operation_setting.QQBotIncludeTicketURLOptionKey: "false",
			operation_setting.QQBotTargetsOptionKey:          "[]",
		})
		system_setting.ServerAddress = previousServerAddr
		common.RedisEnabled = previousRedisEnabled
		common.IsMasterNode = previousMaster
		model.DB, model.LOG_DB = previousDB, previousLogDB
		_ = sqlDB.Close()
	})
	return db
}

func TestGetQQBotAccessTokenAndRefresh(t *testing.T) {
	setupQQBotServiceTestEnv(t)

	var tokenCalls atomic.Int32
	var expiresAsString atomic.Bool
	expiresAsString.Store(true)
	var failCode atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			n := tokenCalls.Add(1)
			if code := failCode.Load(); code != 0 {
				w.WriteHeader(http.StatusOK)
				_, _ = fmt.Fprintf(w, `{"code":%d,"message":"invalid appid or secret"}`, code)
				return
			}
			w.WriteHeader(http.StatusOK)
			if expiresAsString.Load() {
				_, _ = fmt.Fprintf(w, `{"access_token":"tok_%d","expires_in":"7200"}`, n)
			} else {
				_, _ = fmt.Fprintf(w, `{"access_token":"tok_%d","expires_in":7200}`, n)
			}
		case "/v2/users/user_1/messages":
			if r.Header.Get("Authorization") == "QQBot tok_1" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"err_code":11244,"message":"token expired"}`))
				return
			}
			assert.Equal(t, "QQBot tok_2", r.Header.Get("Authorization"))
			body, _ := io.ReadAll(r.Body)
			assert.Contains(t, string(body), `"msg_type":0`)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"m1","timestamp":"2026-12-16T14:00:00+08:00"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	snap := &operation_setting.QQBotSettingSnapshot{
		Enabled:    true,
		AppID:      "10001",
		AppSecret:  "secret-abc",
		APIBaseURL: srv.URL,
	}

	// String expires_in cached across calls.
	tok1, err := GetQQBotAccessToken(context.Background(), snap)
	require.NoError(t, err)
	assert.Equal(t, "tok_1", tok1)

	tokCached, err := GetQQBotAccessToken(context.Background(), snap)
	require.NoError(t, err)
	assert.Equal(t, "tok_1", tokCached)
	assert.Equal(t, int32(1), tokenCalls.Load())

	// 401 during SendQQBotTextMessage invalidates token and retries once with numeric expires_in.
	expiresAsString.Store(false)
	err = SendQQBotTextMessage(context.Background(), snap, operation_setting.QQBotTargetTypeC2C, "user_1", "hello", "")
	require.NoError(t, err)
	assert.Equal(t, int32(2), tokenCalls.Load())

	// Business error on HTTP 200 is surfaced as an error.
	InvalidateQQBotAccessToken()
	failCode.Store(100016)
	_, err = GetQQBotAccessToken(context.Background(), snap)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "100016")
}

func TestQQBotGatewayWebSocketLifecycleCommandsAndResume(t *testing.T) {
	setupQQBotServiceTestEnv(t)

	upgrader := websocket.Upgrader{CheckOrigin: func(_ *http.Request) bool { return true }}

	type sentMsg struct {
		Path    string
		Content string
		MsgID   string
		MsgType int
	}
	var (
		mu             sync.Mutex
		connCount      int
		receivedOps    []int
		sentMessages   []sentMsg
		heartbeatCh    = make(chan struct{}, 4)
		resumedCh      = make(chan struct{}, 2)
		replyMsgCh     = make(chan sentMsg, 8)
		identifyDoneCh = make(chan struct{}, 2)
	)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/app/getAppAccessToken":
			_, _ = w.Write([]byte(`{"access_token":"ws_token","expires_in":"7200"}`))
		case r.URL.Path == "/gateway":
			assert.Equal(t, "QQBot ws_token", r.Header.Get("Authorization"))
			wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
			_, _ = fmt.Fprintf(w, `{"url":%q}`, wsURL)
		case r.URL.Path == "/ws":
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()

			mu.Lock()
			connCount++
			curConn := connCount
			mu.Unlock()

			// Send Hello with short heartbeat interval for fast deterministic testing.
			_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"op":10,"d":{"heartbeat_interval":80}}`))

			// Expect Identify (conn 1) or Resume (conn 2).
			_, rawAuth, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var authFrame qqBotWSPayload
			require.NoError(t, common.Unmarshal(rawAuth, &authFrame))

			mu.Lock()
			receivedOps = append(receivedOps, authFrame.Op)
			mu.Unlock()

			if curConn == 1 {
				assert.Equal(t, qqBotOpIdentify, authFrame.Op)
				var idData qqBotIdentifyData
				require.NoError(t, common.Unmarshal(authFrame.D, &idData))
				assert.Equal(t, "QQBot ws_token", idData.Token)
				assert.Equal(t, qqBotIntentGroupAndC2C, idData.Intents)

				// Send READY.
				_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"op":0,"s":1,"t":"READY","d":{"version":1,"session_id":"sess-001","user":{"id":"bot-99","username":"SupportBot"}}}`))
				select {
				case identifyDoneCh <- struct{}{}:
				default:
				}

				// Push C2C /id command, C2C normal chat (must be ignored), and Group @bot /ping.
				_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"op":0,"s":2,"t":"C2C_MESSAGE_CREATE","d":{"id":"msg_c2c_1","content":"/id","author":{"user_openid":"u_open_1"}}}`))
				_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"op":0,"s":3,"t":"C2C_MESSAGE_CREATE","d":{"id":"msg_c2c_2","content":"just chatting","author":{"user_openid":"u_open_1"}}}`))
				_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"op":0,"s":4,"t":"GROUP_AT_MESSAGE_CREATE","d":{"id":"msg_grp_1","content":"<@!bot-99> /ping","group_openid":"g_open_1","author":{"member_openid":"m_open_1"}}}`))

				// Wait for one heartbeat, ACK it, then send OpCode 7 Reconnect.
				for {
					_, frameRaw, readErr := conn.ReadMessage()
					if readErr != nil {
						return
					}
					var f qqBotWSPayload
					if common.Unmarshal(frameRaw, &f) == nil && f.Op == qqBotOpHeartbeat {
						_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"op":11}`))
						select {
						case heartbeatCh <- struct{}{}:
						default:
						}
						_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"op":7}`))
						return
					}
				}
			} else {
				assert.Equal(t, qqBotOpResume, authFrame.Op)
				var resumeData qqBotResumeData
				require.NoError(t, common.Unmarshal(authFrame.D, &resumeData))
				assert.Equal(t, "sess-001", resumeData.SessionID)
				assert.Equal(t, int64(4), resumeData.Seq)

				_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"op":0,"s":5,"t":"RESUMED","d":""}`))
				select {
				case resumedCh <- struct{}{}:
				default:
				}

				for {
					_, frameRaw, readErr := conn.ReadMessage()
					if readErr != nil {
						return
					}
					var f qqBotWSPayload
					if common.Unmarshal(frameRaw, &f) == nil && f.Op == qqBotOpHeartbeat {
						_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"op":11}`))
					}
				}
			}
		case strings.HasPrefix(r.URL.Path, "/v2/"):
			body, _ := io.ReadAll(r.Body)
			var req qqBotSendMessageRequest
			_ = common.Unmarshal(body, &req)
			msg := sentMsg{Path: r.URL.Path, Content: req.Content, MsgID: req.MsgID, MsgType: req.MsgType}
			mu.Lock()
			sentMessages = append(sentMessages, msg)
			mu.Unlock()
			replyMsgCh <- msg
			_, _ = w.Write([]byte(`{"id":"ok"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	require.NoError(t, model.UpdateOptionsBulk(map[string]string{
		operation_setting.QQBotEnabledOptionKey:    "true",
		operation_setting.QQBotAppIDOptionKey:      "app-ws-1",
		operation_setting.QQBotAppSecretOptionKey:  "sec-ws-1",
		operation_setting.QQBotAPIBaseURLOptionKey: srv.URL,
	}))

	StartQQBotGatewayManager()
	t.Cleanup(StopQQBotGatewayManager)

	select {
	case <-identifyDoneCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for QQ Bot WebSocket Identify/READY")
	}

	// Collect the two expected passive replies (/id in C2C and /ping in Group).
	gotReplies := make([]sentMsg, 0, 2)
	for len(gotReplies) < 2 {
		select {
		case m := <-replyMsgCh:
			gotReplies = append(gotReplies, m)
		case <-time.After(3 * time.Second):
			t.Fatalf("expected 2 command replies, got %d", len(gotReplies))
		}
	}

	select {
	case <-heartbeatCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for heartbeat")
	}

	select {
	case <-resumedCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for OpCode 6 Resume after OpCode 7 Reconnect")
	}

	// Triggering reload with unchanged connection fingerprint must NOT open a 3rd WS connection.
	NotifyQQBotGatewayReload()
	select {
	case unexpected := <-replyMsgCh:
		t.Fatalf("unexpected extra message sent: %+v", unexpected)
	case <-time.After(150 * time.Millisecond):
	}

	mu.Lock()
	assert.Equal(t, 2, connCount, "identical config reload should not reconnect live WS")
	assert.Equal(t, []int{qqBotOpIdentify, qqBotOpResume}, receivedOps)
	assert.Len(t, sentMessages, 2, "normal chat message must not trigger a reply")
	mu.Unlock()

	byPath := map[string]sentMsg{}
	for _, r := range gotReplies {
		byPath[r.Path] = r
	}
	assert.Equal(t, "msg_c2c_1", byPath["/v2/users/u_open_1/messages"].MsgID)
	assert.Contains(t, byPath["/v2/users/u_open_1/messages"].Content, "u_open_1")
	assert.Equal(t, "msg_grp_1", byPath["/v2/groups/g_open_1/messages"].MsgID)
	assert.Contains(t, byPath["/v2/groups/g_open_1/messages"].Content, "Pong!")

	contacts := GetQQBotRecentContacts()
	require.Len(t, contacts, 2)
	status := GetQQBotRuntimeStatus()
	assert.True(t, status.Connected)
	assert.Equal(t, "SupportBot", status.BotUsername)
	assert.Equal(t, "sess-001", status.SessionID)
}

func TestTicketCreateAndReplyDispatchQQBotNotifications(t *testing.T) {
	db := setupQQBotServiceTestEnv(t)

	user := &model.User{
		Username: "alice",
		Password: "password",
		Role:     common.RoleCommonUser,
		Status:   common.UserStatusEnabled,
		Group:    "default",
		AffCode:  "aff-alice",
	}
	require.NoError(t, db.Create(user).Error)

	type pushRecord struct {
		Path    string
		Content string
	}
	pushedCh := make(chan pushRecord, 10)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/app/getAppAccessToken":
			_, _ = w.Write([]byte(`{"access_token":"notify_tok","expires_in":7200}`))
		case strings.HasPrefix(r.URL.Path, "/v2/"):
			body, _ := io.ReadAll(r.Body)
			var req struct {
				Content string `json:"content"`
				MsgType int    `json:"msg_type"`
			}
			require.NoError(t, common.Unmarshal(body, &req))
			assert.Equal(t, 0, req.MsgType)
			pushedCh <- pushRecord{Path: r.URL.Path, Content: req.Content}
			_, _ = w.Write([]byte(`{"id":"msg_ok"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	system_setting.ServerAddress = "https://api.example.com"
	targetsJSON, err := operation_setting.MarshalQQBotTargets([]operation_setting.QQBotTarget{
		{Type: operation_setting.QQBotTargetTypeC2C, OpenID: "admin_u1", Remark: "Root", Enabled: true},
		{Type: operation_setting.QQBotTargetTypeGroup, OpenID: "ops_g1", Remark: "Ops", Enabled: true},
		{Type: operation_setting.QQBotTargetTypeC2C, OpenID: "disabled_u2", Remark: "Muted", Enabled: false},
	})
	require.NoError(t, err)

	require.NoError(t, model.UpdateOptionsBulk(map[string]string{
		operation_setting.QQBotEnabledOptionKey:          "true",
		operation_setting.QQBotAppIDOptionKey:            "app-notify",
		operation_setting.QQBotAppSecretOptionKey:        "sec-notify",
		operation_setting.QQBotAPIBaseURLOptionKey:       srv.URL,
		operation_setting.QQBotNotifyNewTicketOptionKey:  "true",
		operation_setting.QQBotNotifyUserReplyOptionKey:  "false",
		operation_setting.QQBotIncludeTicketURLOptionKey: "false",
		operation_setting.QQBotTargetsOptionKey:          targetsJSON,
	}))

	// 1. CreateTicket should push to the 2 enabled targets without ticket URL.
	ticket, err := CreateTicket(context.Background(), user.Id, "Billing question", "Charge looks duplicated on invoice", nil)
	require.NoError(t, err)

	gotCreate := map[string]string{}
	for len(gotCreate) < 2 {
		select {
		case rec := <-pushedCh:
			gotCreate[rec.Path] = rec.Content
		case <-time.After(3 * time.Second):
			t.Fatalf("expected 2 ticket create pushes, got %d", len(gotCreate))
		}
	}
	assert.Contains(t, gotCreate["/v2/users/admin_u1/messages"], fmt.Sprintf("【新工单通知】#%d", ticket.Id))
	assert.Contains(t, gotCreate["/v2/users/admin_u1/messages"], "alice")
	assert.Contains(t, gotCreate["/v2/users/admin_u1/messages"], "Billing question")
	assert.NotContains(t, gotCreate["/v2/users/admin_u1/messages"], "https://api.example.com")
	assert.Contains(t, gotCreate["/v2/groups/ops_g1/messages"], "Charge looks duplicated")

	// 2. ReplyTicketAsUser while NotifyUserReply=false should NOT push.
	_, err = ReplyTicketAsUser(context.Background(), user.Id, ticket.Id, "First follow-up", nil)
	require.NoError(t, err)
	select {
	case unexpected := <-pushedCh:
		t.Fatalf("unexpected push when notify_user_reply is false: %+v", unexpected)
	case <-time.After(150 * time.Millisecond):
	}

	// 3. Enable NotifyUserReply + IncludeTicketURL and verify reply pushes include URL.
	require.NoError(t, model.UpdateOptionsBulk(map[string]string{
		operation_setting.QQBotNotifyUserReplyOptionKey:  "true",
		operation_setting.QQBotIncludeTicketURLOptionKey: "true",
	}))
	_, err = ReplyTicketAsUser(context.Background(), user.Id, ticket.Id, "Second follow-up", nil)
	require.NoError(t, err)

	gotReply := map[string]string{}
	for len(gotReply) < 2 {
		select {
		case rec := <-pushedCh:
			gotReply[rec.Path] = rec.Content
		case <-time.After(3 * time.Second):
			t.Fatalf("expected 2 ticket reply pushes, got %d", len(gotReply))
		}
	}
	assert.Contains(t, gotReply["/v2/users/admin_u1/messages"], fmt.Sprintf("【工单新回复】#%d", ticket.Id))
	assert.Contains(t, gotReply["/v2/users/admin_u1/messages"], "https://api.example.com/ticket-management")
}

func TestFormatQQBotTicketNotificationTruncationAndImages(t *testing.T) {
	longBody := strings.Repeat("测", 250)
	ticket := &model.Ticket{Id: 42, UserId: 7, Subject: "Long content"}
	text := FormatQQBotTicketNotification(qqBotTicketEventNew, ticket, "bob", longBody, 3, 1700000000, false, "https://example.com")

	assert.Contains(t, text, "【新工单通知】#42")
	assert.Contains(t, text, "用户：bob (ID: 7)")
	assert.Contains(t, text, strings.Repeat("测", 200)+"...")
	assert.Contains(t, text, "附件：3 张图片")
	assert.NotContains(t, text, "https://example.com")

	imageOnly := FormatQQBotTicketNotification(qqBotTicketEventReply, ticket, "", "", 2, 1700000000, true, "https://example.com/")
	assert.Contains(t, imageOnly, "【工单新回复】#42")
	assert.Contains(t, imageOnly, "内容：[仅图片消息]")
	assert.Contains(t, imageOnly, "后台处理：https://example.com/ticket-management")
}

func TestParseQQBotExpiresIn(t *testing.T) {
	assert.Equal(t, 7200, parseQQBotExpiresIn(json.RawMessage(`"7200"`)))
	assert.Equal(t, 3600, parseQQBotExpiresIn(json.RawMessage(`3600`)))
	assert.Equal(t, qqBotDefaultTokenTTLSeconds, parseQQBotExpiresIn(json.RawMessage(`""`)))
	assert.Equal(t, qqBotDefaultTokenTTLSeconds, parseQQBotExpiresIn(nil))
}
