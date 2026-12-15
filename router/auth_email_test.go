package router

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type authEmailTransport func(*http.Request) (*http.Response, error)

func (f authEmailTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type mockRouterSMTPServer struct {
	listener   net.Listener
	host       string
	port       int
	mu         sync.Mutex
	recipients []string
	bodies     []string
}

func startMockRouterSMTPServer(t *testing.T) *mockRouterSMTPServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	host, portText, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	srv := &mockRouterSMTPServer{listener: listener, host: host, port: port}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				_, _ = fmt.Fprint(c, "220 localhost ESMTP\r\n")
				var rcpts []string
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					line = strings.TrimRight(line, "\r\n")
					upper := strings.ToUpper(line)
					switch {
					case strings.HasPrefix(upper, "EHLO") || strings.HasPrefix(upper, "HELO"):
						_, _ = fmt.Fprint(c, "250 localhost\r\n")
					case strings.HasPrefix(upper, "RCPT TO:"):
						addr := strings.Trim(strings.TrimSpace(line[len("RCPT TO:"):]), "<>")
						rcpts = append(rcpts, addr)
						_, _ = fmt.Fprint(c, "250 OK\r\n")
					case upper == "DATA":
						_, _ = fmt.Fprint(c, "354 End data\r\n")
						var body strings.Builder
						for {
							dl, err := r.ReadString('\n')
							if err != nil {
								return
							}
							if strings.TrimRight(dl, "\r\n") == "." {
								break
							}
							body.WriteString(dl)
						}
						srv.mu.Lock()
						srv.recipients = append(srv.recipients, rcpts...)
						srv.bodies = append(srv.bodies, body.String())
						srv.mu.Unlock()
						_, _ = fmt.Fprint(c, "250 OK\r\n")
					case upper == "QUIT":
						_, _ = fmt.Fprint(c, "221 Bye\r\n")
						return
					default:
						_, _ = fmt.Fprint(c, "250 OK\r\n")
					}
				}
			}(conn)
		}
	}()
	return srv
}

func (s *mockRouterSMTPServer) takeRecipients() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]string(nil), s.recipients...)
	s.recipients = nil
	return out
}

func (s *mockRouterSMTPServer) takeBodies() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]string(nil), s.bodies...)
	s.bodies = nil
	return out
}

func TestPublicEmailDeliveryRequiresEnabledFlowAndTurnstile(t *testing.T) {
	prevTranslate := common.TranslateMessage
	require.NoError(t, i18n.Init())
	common.TranslateMessage = i18n.T
	t.Cleanup(func() { common.TranslateMessage = prevTranslate })

	previousDB, previousLogDB := model.DB, model.LOG_DB
	t.Cleanup(func() { model.DB, model.LOG_DB = previousDB, previousLogDB })
	setupRelayRouterTestDB(t)
	const newEmail, existingEmail = "new@example.org", "existing@example.org"
	require.NoError(t, model.DB.Create(&model.User{
		Username: "existing", Email: existingEmail, Status: common.UserStatusEnabled,
	}).Error)

	smtpSrv := startMockRouterSMTPServer(t)

	previousRegister, previousPasswordRegister := common.RegisterEnabled, common.PasswordRegisterEnabled
	previousEmail, previousLogin := common.EmailVerificationEnabled, common.PasswordLoginEnabled
	previousTurnstile, previousSecret := common.TurnstileCheckEnabled, common.TurnstileSecretKey
	previousTransport := http.DefaultTransport
	previousRedis, previousRDB := common.RedisEnabled, common.RDB
	oldSMTPServer, oldSMTPPort, oldSMTPAccount, oldSMTPToken, oldSMTPFrom, oldSMTPSSL, oldSMTPStartTLS := common.SMTPServer, common.SMTPPort, common.SMTPAccount, common.SMTPToken, common.SMTPFrom, common.SMTPSSLEnabled, common.SMTPStartTLSEnabled
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		common.RegisterEnabled, common.PasswordRegisterEnabled = previousRegister, previousPasswordRegister
		common.EmailVerificationEnabled, common.PasswordLoginEnabled = previousEmail, previousLogin
		common.TurnstileCheckEnabled, common.TurnstileSecretKey = previousTurnstile, previousSecret
		http.DefaultTransport = previousTransport
		common.RedisEnabled, common.RDB = previousRedis, previousRDB
		common.SMTPServer, common.SMTPPort = oldSMTPServer, oldSMTPPort
		common.SMTPAccount, common.SMTPToken, common.SMTPFrom = oldSMTPAccount, oldSMTPToken, oldSMTPFrom
		common.SMTPSSLEnabled, common.SMTPStartTLSEnabled = oldSMTPSSL, oldSMTPStartTLS
		_ = client.Close()
	})
	common.RedisEnabled, common.RDB = true, client
	common.SMTPServer, common.SMTPPort = smtpSrv.host, smtpSrv.port
	common.SMTPAccount, common.SMTPToken, common.SMTPFrom = "", "", "sender@example.org"
	common.SMTPSSLEnabled, common.SMTPStartTLSEnabled = false, false

	engine := gin.New()
	SetApiRouter(engine)

	for _, tc := range []struct {
		name, path string
		disable    *bool
		turnstile  bool
		token      string
		send       bool
	}{
		{name: "registration disabled", path: "/api/verification", disable: &common.RegisterEnabled},
		{name: "password registration disabled", path: "/api/verification", disable: &common.PasswordRegisterEnabled},
		{name: "email verification disabled", path: "/api/verification", disable: &common.EmailVerificationEnabled},
		{name: "password login disabled", path: "/api/reset_password", disable: &common.PasswordLoginEnabled},
		{name: "registration without challenge", path: "/api/verification", turnstile: true},
		{name: "reset without challenge", path: "/api/reset_password", turnstile: true},
		{name: "expired challenge", path: "/api/verification", turnstile: true, token: "expired"},
		{name: "replayed challenge", path: "/api/reset_password", turnstile: true, token: "duplicate"},
		{name: "malformed verification", path: "/api/reset_password", turnstile: true, token: "malformed"},
		{name: "missing secret", path: "/api/verification", turnstile: true, token: "unconfigured"},
		{name: "verification service unavailable", path: "/api/verification", turnstile: true, token: "unavailable"},
		{name: "verified registration", path: "/api/verification", turnstile: true, token: "valid", send: true},
		{name: "verified reset", path: "/api/reset_password", turnstile: true, token: "valid", send: true},
		{name: "registration without password login", path: "/api/verification", disable: &common.PasswordLoginEnabled, send: true},
		{name: "reset with registration closed", path: "/api/reset_password", disable: &common.RegisterEnabled, send: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server.FlushAll()
			smtpSrv.takeRecipients()
			common.RegisterEnabled, common.PasswordRegisterEnabled = true, true
			common.EmailVerificationEnabled, common.PasswordLoginEnabled = true, true
			if tc.disable != nil {
				*tc.disable = false
			}
			common.TurnstileCheckEnabled = tc.turnstile
			common.TurnstileSecretKey = "test-secret"
			if tc.token == "unconfigured" {
				common.TurnstileSecretKey = ""
			}
			email, purpose := newEmail, common.EmailVerificationPurpose
			if tc.path == "/api/reset_password" {
				email, purpose = existingEmail, common.PasswordResetPurpose
			}
			common.RegisterVerificationCodeWithKey(email, "previous", purpose)
			t.Cleanup(func() { common.DeleteKey(email, purpose) })
			http.DefaultTransport = authEmailTransport(func(req *http.Request) (*http.Response, error) {
				status, body := http.StatusOK, `{"success":true}`
				switch req.URL.Host {
				case "challenges.cloudflare.com":
					require.True(t, tc.turnstile)
					require.NotEmpty(t, tc.token)
					require.NoError(t, req.ParseForm())
					assert.Equal(t, tc.token, req.PostForm.Get("response"))
					assert.Equal(t, "test-secret", req.PostForm.Get("secret"))
					switch tc.token {
					case "expired", "duplicate":
						body = `{"success":false,"error-codes":["timeout-or-duplicate"]}`
					case "unavailable":
						status = http.StatusServiceUnavailable
					case "malformed":
						body = `{"success":true}invalid`
					}
				default:
					t.Fatalf("unexpected request to %s", req.URL.Host)
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			})

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tc.path+"?email="+email+"&turnstile="+tc.token, nil)
			engine.ServeHTTP(rec, req)
			require.NoError(t, controller.WaitForAccountEmails(t.Context()))
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Contains(t, rec.Header().Get("Cache-Control"), "no-store")
			var result struct{ Success bool }
			require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &result))
			assert.Equal(t, tc.send, result.Success, rec.Body.String())
			recipients := smtpSrv.takeRecipients()
			if tc.send {
				assert.Equal(t, []string{email}, recipients)
			} else {
				assert.Empty(t, recipients)
				assert.True(t, common.VerifyCodeWithKey(email, "previous", purpose), "a rejected request must not replace an existing code")
			}
		})
	}

	t.Run("reset requests share the email cooldown even for unknown addresses", func(t *testing.T) {
		server.FlushAll()
		smtpSrv.takeRecipients()
		common.PasswordLoginEnabled, common.TurnstileCheckEnabled = true, false
		http.DefaultTransport = authEmailTransport(func(req *http.Request) (*http.Response, error) {
			t.Errorf("unexpected request to %s for unknown address", req.URL.Host)
			return nil, assert.AnError
		})
		for _, want := range []int{http.StatusOK, http.StatusOK, http.StatusTooManyRequests} {
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/reset_password?email="+newEmail, nil))
			require.NoError(t, controller.WaitForAccountEmails(t.Context()))
			require.Equal(t, want, rec.Code)
			if want == http.StatusOK {
				assert.JSONEq(t, `{"success":true,"message":""}`, rec.Body.String())
			}
		}
		assert.Empty(t, smtpSrv.takeRecipients())
	})
}

func TestAuthenticatedEmailBindWorksWhenPublicRegistrationDisabledAndTurnstileEnabled(t *testing.T) {
	prevTranslate := common.TranslateMessage
	require.NoError(t, i18n.Init())
	common.TranslateMessage = i18n.T
	t.Cleanup(func() { common.TranslateMessage = prevTranslate })

	previousDB, previousLogDB := model.DB, model.LOG_DB
	t.Cleanup(func() { model.DB, model.LOG_DB = previousDB, previousLogDB })
	setupRelayRouterTestDB(t)

	takenEmail := "already-taken@example.org"
	targetEmail := "bind-target@example.org"
	ownerToken := "pat-email-bind-owner"
	otherToken := "pat-email-bind-other"
	owner := model.User{
		Username:    "bind-owner",
		Role:        common.RoleCommonUser,
		Status:      common.UserStatusEnabled,
		AccessToken: &ownerToken,
		Group:       "default",
		AuthVersion: 1,
		AffCode:     "bind-owner-aff",
	}
	other := model.User{
		Username:    "bind-other",
		Email:       takenEmail,
		Role:        common.RoleCommonUser,
		Status:      common.UserStatusEnabled,
		AccessToken: &otherToken,
		Group:       "default",
		AuthVersion: 1,
		AffCode:     "bind-other-aff",
	}
	require.NoError(t, model.DB.Create(&owner).Error)
	require.NoError(t, model.DB.Create(&other).Error)

	smtpSrv := startMockRouterSMTPServer(t)

	previousRegister, previousPasswordRegister := common.RegisterEnabled, common.PasswordRegisterEnabled
	previousEmail, previousTurnstile, previousSecret := common.EmailVerificationEnabled, common.TurnstileCheckEnabled, common.TurnstileSecretKey
	previousRedis, previousRDB := common.RedisEnabled, common.RDB
	oldSMTPServer, oldSMTPPort, oldSMTPAccount, oldSMTPToken, oldSMTPFrom, oldSMTPSSL, oldSMTPStartTLS := common.SMTPServer, common.SMTPPort, common.SMTPAccount, common.SMTPToken, common.SMTPFrom, common.SMTPSSLEnabled, common.SMTPStartTLSEnabled
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		common.RegisterEnabled, common.PasswordRegisterEnabled = previousRegister, previousPasswordRegister
		common.EmailVerificationEnabled, common.TurnstileCheckEnabled, common.TurnstileSecretKey = previousEmail, previousTurnstile, previousSecret
		common.RedisEnabled, common.RDB = previousRedis, previousRDB
		common.SMTPServer, common.SMTPPort = oldSMTPServer, oldSMTPPort
		common.SMTPAccount, common.SMTPToken, common.SMTPFrom = oldSMTPAccount, oldSMTPToken, oldSMTPFrom
		common.SMTPSSLEnabled, common.SMTPStartTLSEnabled = oldSMTPSSL, oldSMTPStartTLS
		common.DeleteKey(common.EmailBindVerificationKey(owner.Id, targetEmail), common.EmailBindPurpose)
		_ = client.Close()
	})
	common.RegisterEnabled = false
	common.PasswordRegisterEnabled = false
	common.EmailVerificationEnabled = false
	common.TurnstileCheckEnabled = true
	common.TurnstileSecretKey = "test-secret"
	common.RedisEnabled, common.RDB = true, client
	common.SMTPServer, common.SMTPPort = smtpSrv.host, smtpSrv.port
	common.SMTPAccount, common.SMTPToken, common.SMTPFrom = "", "", "sender@example.org"
	common.SMTPSSLEnabled, common.SMTPStartTLSEnabled = false, false

	engine := gin.New()
	SetApiRouter(engine)

	// 1. Unauthenticated caller must be rejected with 401.
	unauthRec := httptest.NewRecorder()
	unauthReq := httptest.NewRequest(http.MethodPost, "/api/oauth/email/bind/verification", strings.NewReader(`{"email":"`+targetEmail+`"}`))
	engine.ServeHTTP(unauthRec, unauthReq)
	assert.Equal(t, http.StatusUnauthorized, unauthRec.Code)

	// 2. Authenticated user sends bind verification without Turnstile even when registration & email verification are disabled.
	sendRec := httptest.NewRecorder()
	sendReq := httptest.NewRequest(http.MethodPost, "/api/oauth/email/bind/verification", strings.NewReader(`{"email":"`+targetEmail+`"}`))
	sendReq.Header.Set("Authorization", "Bearer "+ownerToken)
	engine.ServeHTTP(sendRec, sendReq)
	require.NoError(t, controller.WaitForAccountEmails(t.Context()))
	require.Equal(t, http.StatusOK, sendRec.Code)
	assert.Contains(t, sendRec.Header().Get("Cache-Control"), "no-store")
	assert.JSONEq(t, `{"success":true,"message":""}`, sendRec.Body.String())

	recipients := smtpSrv.takeRecipients()
	bodies := smtpSrv.takeBodies()
	require.Equal(t, []string{targetEmail}, recipients)
	require.Len(t, bodies, 1)
	start := strings.Index(bodies[0], "<strong>")
	end := strings.Index(bodies[0], "</strong>")
	require.True(t, start >= 0 && end > start+len("<strong>"), "verification code missing from email body: %s", bodies[0])
	code := bodies[0][start+len("<strong>") : end]
	require.Len(t, code, 6)

	// 3. Anti-enumeration: already-taken email returns identical success response but sends no SMTP email.
	server.FlushAll()
	takenRec := httptest.NewRecorder()
	takenReq := httptest.NewRequest(http.MethodPost, "/api/oauth/email/bind/verification", strings.NewReader(`{"email":"`+takenEmail+`"}`))
	takenReq.Header.Set("Authorization", "Bearer "+ownerToken)
	engine.ServeHTTP(takenRec, takenReq)
	require.NoError(t, controller.WaitForAccountEmails(t.Context()))
	require.Equal(t, http.StatusOK, takenRec.Code)
	assert.JSONEq(t, `{"success":true,"message":""}`, takenRec.Body.String())
	assert.Empty(t, smtpSrv.takeRecipients())

	// 4. A different user cannot redeem owner's verification code.
	otherBindRec := httptest.NewRecorder()
	otherBindReq := httptest.NewRequest(http.MethodPost, "/api/oauth/email/bind", strings.NewReader(`{"email":"`+targetEmail+`","code":"`+code+`"}`))
	otherBindReq.Header.Set("Authorization", "Bearer "+otherToken)
	engine.ServeHTTP(otherBindRec, otherBindReq)
	require.Equal(t, http.StatusOK, otherBindRec.Code)
	assert.Contains(t, otherBindRec.Header().Get("Cache-Control"), "no-store")
	var otherResp struct{ Success bool }
	require.NoError(t, common.Unmarshal(otherBindRec.Body.Bytes(), &otherResp))
	assert.False(t, otherResp.Success)

	// 5. Requesting user binds email with the delivered code.
	bindRec := httptest.NewRecorder()
	bindReq := httptest.NewRequest(http.MethodPost, "/api/oauth/email/bind", strings.NewReader(`{"email":"`+targetEmail+`","code":"`+code+`"}`))
	bindReq.Header.Set("Authorization", "Bearer "+ownerToken)
	engine.ServeHTTP(bindRec, bindReq)
	require.Equal(t, http.StatusOK, bindRec.Code)
	assert.Contains(t, bindRec.Header().Get("Cache-Control"), "no-store")
	assert.JSONEq(t, `{"success":true,"message":""}`, bindRec.Body.String())

	var reloaded model.User
	require.NoError(t, model.DB.First(&reloaded, owner.Id).Error)
	assert.Equal(t, targetEmail, reloaded.Email)

	// 6. Code is single-use: replaying it fails.
	replayRec := httptest.NewRecorder()
	replayReq := httptest.NewRequest(http.MethodPost, "/api/oauth/email/bind", strings.NewReader(`{"email":"`+targetEmail+`","code":"`+code+`"}`))
	replayReq.Header.Set("Authorization", "Bearer "+ownerToken)
	engine.ServeHTTP(replayRec, replayReq)
	require.Equal(t, http.StatusOK, replayRec.Code)
	var replayResp struct{ Success bool }
	require.NoError(t, common.Unmarshal(replayRec.Body.Bytes(), &replayResp))
	assert.False(t, replayResp.Success, "bind code must be single-use")
}
