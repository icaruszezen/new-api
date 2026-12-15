package controller

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type capturedSMTPMessage struct {
	Recipients []string
	Body       string
}

type localMockSMTPServer struct {
	listener net.Listener
	host     string
	port     int

	mu          sync.Mutex
	failNext    bool
	deliveries  []capturedSMTPMessage
}

func startLocalMockSMTPServer(t *testing.T) *localMockSMTPServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	host, portText, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)

	srv := &localMockSMTPServer{listener: listener, host: host, port: port}
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go srv.handle(conn)
		}
	}()
	return srv
}

func (s *localMockSMTPServer) handle(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	writeLine := func(line string) error {
		_, err := fmt.Fprintf(conn, "%s\r\n", line)
		return err
	}
	if err := writeLine("220 localhost ESMTP"); err != nil {
		return
	}
	var recipients []string
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO") || strings.HasPrefix(upper, "HELO"):
			_ = writeLine("250 localhost")
		case strings.HasPrefix(upper, "MAIL FROM:"):
			_ = writeLine("250 OK")
		case strings.HasPrefix(upper, "RCPT TO:"):
			addr := strings.TrimSpace(line[len("RCPT TO:"):])
			addr = strings.Trim(addr, "<>")
			recipients = append(recipients, addr)
			_ = writeLine("250 OK")
		case upper == "DATA":
			s.mu.Lock()
			fail := s.failNext
			s.mu.Unlock()
			if fail {
				_ = writeLine("554 delivery rejected")
				return
			}
			_ = writeLine("354 End data with <CR><LF>.<CR><LF>")
			var bodyLines []string
			for {
				dl, err := reader.ReadString('\n')
				if err != nil {
					return
				}
				dl = strings.TrimRight(dl, "\r\n")
				if dl == "." {
					break
				}
				bodyLines = append(bodyLines, dl)
			}
			s.mu.Lock()
			s.deliveries = append(s.deliveries, capturedSMTPMessage{
				Recipients: append([]string(nil), recipients...),
				Body:       strings.Join(bodyLines, "\n"),
			})
			s.mu.Unlock()
			_ = writeLine("250 OK")
		case upper == "QUIT":
			_ = writeLine("221 Bye")
			return
		default:
			_ = writeLine("250 OK")
		}
	}
}

func (s *localMockSMTPServer) lastMessage() (capturedSMTPMessage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.deliveries) == 0 {
		return capturedSMTPMessage{}, false
	}
	return s.deliveries[len(s.deliveries)-1], true
}

func (s *localMockSMTPServer) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.deliveries)
}

func decodeSMTPBody(raw string) string {
	idx := strings.Index(raw, "\n\n")
	if idx < 0 {
		return raw
	}
	payload := strings.TrimSpace(raw[idx+2:])
	if decoded, err := base64.StdEncoding.DecodeString(payload); err == nil {
		return string(decoded)
	}
	return payload
}

func TestPasswordResetUsesStoredEmailAndSingleUseToken(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.UserSession{}))

	smtpSrv := startLocalMockSMTPServer(t)

	previousDB, previousRedis, previousServerAddress, previousValidMinutes := model.DB, common.RedisEnabled, system_setting.ServerAddress, common.VerificationValidMinutes
	oldPasswordLogin := common.PasswordLoginEnabled
	oldSMTPServer, oldSMTPPort, oldSMTPAccount, oldSMTPToken, oldSMTPFrom, oldSMTPSSL, oldSMTPStartTLS := common.SMTPServer, common.SMTPPort, common.SMTPAccount, common.SMTPToken, common.SMTPFrom, common.SMTPSSLEnabled, common.SMTPStartTLSEnabled
	model.DB, common.RedisEnabled, system_setting.ServerAddress = db, false, "https://gateway.example"
	common.PasswordLoginEnabled = true
	common.SMTPServer = smtpSrv.host
	common.SMTPPort = smtpSrv.port
	common.SMTPAccount = ""
	common.SMTPToken = ""
	common.SMTPFrom = "noreply@gateway.example"
	common.SMTPSSLEnabled = false
	common.SMTPStartTLSEnabled = false

	t.Cleanup(func() {
		model.DB = previousDB
		common.RedisEnabled = previousRedis
		system_setting.ServerAddress = previousServerAddress
		common.VerificationValidMinutes = previousValidMinutes
		common.PasswordLoginEnabled = oldPasswordLogin
		common.SMTPServer, common.SMTPPort = oldSMTPServer, oldSMTPPort
		common.SMTPAccount, common.SMTPToken, common.SMTPFrom = oldSMTPAccount, oldSMTPToken, oldSMTPFrom
		common.SMTPSSLEnabled, common.SMTPStartTLSEnabled = oldSMTPSSL, oldSMTPStartTLS
		common.DeleteKey("victim+tag@example.com", common.PasswordResetPurpose)
		common.DeleteKey("victim+tag@exámple.com", common.PasswordResetPurpose)
	})

	originalHash, err := common.Password2Hash("OriginalPass123!")
	require.NoError(t, err)
	victim := model.User{
		Username:    "victim",
		Password:    originalHash,
		Email:       "Victim+Tag@Example.com",
		AffCode:     "vic1",
		Status:      common.UserStatusEnabled,
		AuthVersion: 1,
	}
	require.NoError(t, db.Create(&victim).Error)
	require.NoError(t, db.Create(&model.User{
		Username: "other",
		Password: originalHash,
		Email:    "victim+tag@exàmple.com",
		AffCode:  "oth1",
		Status:   common.UserStatusEnabled,
	}).Error)

	// Look-alike email must not match victim or send mail.
	resp := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/reset_password?email="+url.QueryEscape("victim+tag@exámple.com"), nil)
	SendPasswordResetEmail(ctx)
	require.NoError(t, WaitForAccountEmails(t.Context()))
	assert.Contains(t, resp.Body.String(), `"success":true`)
	assert.Equal(t, 0, smtpSrv.count())

	// Valid email sends to the stored email spelling with query-escaped link.
	resp = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/reset_password?email="+url.QueryEscape("victim+tag@example.com"), nil)
	SendPasswordResetEmail(ctx)
	require.NoError(t, WaitForAccountEmails(t.Context()))
	assert.Contains(t, resp.Body.String(), `"success":true`)
	require.Equal(t, 1, smtpSrv.count())
	delivered, ok := smtpSrv.lastMessage()
	require.True(t, ok)
	assert.Equal(t, []string{"Victim+Tag@Example.com"}, delivered.Recipients)
	html := decodeSMTPBody(delivered.Body)
	linkMatch := regexp.MustCompile(`https://gateway\.example/user/reset\?[^'"\s<]+`).FindString(html)
	require.NotEmpty(t, linkMatch)
	parsedURL, err := url.Parse(linkMatch)
	require.NoError(t, err)
	assert.Equal(t, "victim+tag@example.com", parsedURL.Query().Get("email"))
	token := parsedURL.Query().Get("token")
	require.NotEmpty(t, token)

	// Single-use token succeeds once, then replay is rejected.
	resetBody := fmt.Sprintf(`{"email":%q,"token":%q}`, "victim+tag@example.com", token)
	resp = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(resetBody))
	ResetPassword(ctx)
	assert.Contains(t, resp.Body.String(), `"success":true`)

	resp = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(resetBody))
	ResetPassword(ctx)
	assert.Contains(t, resp.Body.String(), `"success":false`)

	// Failed delivery revokes the generated reset code.
	smtpSrv.mu.Lock()
	smtpSrv.failNext = true
	smtpSrv.mu.Unlock()
	resp = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/reset_password?email="+url.QueryEscape("victim+tag@example.com"), nil)
	SendPasswordResetEmail(ctx)
	require.NoError(t, WaitForAccountEmails(t.Context()))
	assert.Contains(t, resp.Body.String(), `"success":true`)
	assert.Equal(t, 1, smtpSrv.count())

	// Expired token is rejected.
	smtpSrv.mu.Lock()
	smtpSrv.failNext = false
	smtpSrv.mu.Unlock()
	common.VerificationValidMinutes = 0
	common.RegisterVerificationCodeWithKey("victim+tag@example.com", "expired-token-value", common.PasswordResetPurpose)
	resp = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(`{"email":"victim+tag@example.com","token":"expired-token-value"}`))
	ResetPassword(ctx)
	assert.Contains(t, resp.Body.String(), `"success":false`)
}
