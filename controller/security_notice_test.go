package controller

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/internal/drainpool"
	"eflow.local/new-api/middleware"
	"eflow.local/new-api/model"
	"eflow.local/new-api/oauth"
	"eflow.local/new-api/service"
	"eflow.local/new-api/setting/config"
	"eflow.local/new-api/setting/system_setting"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type securityNotice struct {
	to, subject, body string
}

// noticeInbox is a loopback SMTP server, so no test mail leaves the process.
type noticeInbox struct {
	mu    sync.Mutex
	mails []securityNotice
}

func setTestSMTP(t *testing.T, server string, port int) {
	t.Helper()
	previous := common.GetSMTPSettings()
	require.NoError(t, common.UpdateSMTPSettings(map[string]string{
		"SMTPServer": server, "SMTPPort": strconv.Itoa(port), "SMTPFrom": "sender@example.com",
	}))
	t.Cleanup(func() {
		require.NoError(t, common.UpdateSMTPSettings(map[string]string{
			"SMTPServer": previous.Server, "SMTPPort": strconv.Itoa(previous.Port), "SMTPFrom": previous.From,
		}))
	})
}

func newNoticeInbox(t *testing.T) *noticeInbox {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	setTestSMTP(t, "127.0.0.1", listener.Addr().(*net.TCPAddr).Port)
	inbox := &noticeInbox{}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go inbox.serve(conn)
		}
	}()
	return inbox
}

func (i *noticeInbox) serve(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	client := textproto.NewConn(conn)
	_ = client.PrintfLine("220 test")
	to := ""
	for {
		line, err := client.ReadLine()
		if err != nil {
			return
		}
		switch {
		case strings.HasPrefix(line, "RCPT TO:"):
			to = strings.Trim(strings.TrimPrefix(line, "RCPT TO:"), "<>")
		case line == "DATA":
			_ = client.PrintfLine("354 go")
			raw, err := client.ReadDotBytes()
			if err != nil {
				return
			}
			notice := securityNotice{to: to}
			if message, err := mail.ReadMessage(bytes.NewReader(raw)); err == nil {
				notice.subject, _ = new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
				body, _ := io.ReadAll(base64.NewDecoder(base64.StdEncoding, message.Body))
				notice.body = string(body)
			}
			i.mu.Lock()
			i.mails = append(i.mails, notice)
			i.mu.Unlock()
		case line == "QUIT":
			_ = client.PrintfLine("221 bye")
			return
		}
		_ = client.PrintfLine("250 OK")
	}
}

// take waits for the background senders and returns the mails since the last call.
func (i *noticeInbox) take(t *testing.T) []securityNotice {
	t.Helper()
	require.Eventually(t, func() bool { return drainpool.Pending() == 0 }, 5*time.Second, 5*time.Millisecond)
	i.mu.Lock()
	defer i.mu.Unlock()
	mails := i.mails
	i.mails = nil
	return mails
}

func (i *noticeInbox) requireOne(t *testing.T, to string, contains ...string) securityNotice {
	t.Helper()
	mails := i.take(t)
	require.Len(t, mails, 1)
	assert.Equal(t, to, mails[0].to)
	for _, text := range contains {
		assert.Contains(t, mails[0].body, text)
	}
	return mails[0]
}

// issueProof returns a proof for one operation without running its ceremony.
func (h *stepUpHarness) issueProof(method, scope string, context any) string {
	h.t.Helper()
	var payload json.RawMessage
	if context != nil {
		encoded, err := common.Marshal(context)
		require.NoError(h.t, err)
		payload = encoded
	}
	path := "/issue/" + common.GetRandomString(8)
	token := ""
	h.engine.POST(path, func(c *ginContext) {
		asStepUpUser(h.t, c)
		identity, ok := middleware.GetStepUpIdentity(c)
		require.True(h.t, ok)
		binding, err := service.BindVerificationOperation(service.VerificationOperation{Scope: scope, Context: payload})
		require.NoError(h.t, err)
		proof, err := service.CompleteSecurityVerification(identity, middleware.GetStepUpContext(c), binding, method)
		require.NoError(h.t, err)
		token = proof.ProofToken
		c.JSON(http.StatusOK, map[string]any{"success": true})
	})
	h.do(http.MethodPost, path, "", "")
	return token
}

func createNoticeUser(t *testing.T, db *gorm.DB, name, language string, role int) *model.User {
	t.Helper()
	hash, err := common.Password2Hash("old-password-1")
	require.NoError(t, err)
	user := &model.User{Username: name, Password: hash, Email: name + "@example.com", AffCode: name, Role: role, Status: common.UserStatusEnabled}
	user.SetSetting(dto.UserSetting{Language: language, NotifyType: dto.NotifyTypeWebhook})
	require.NoError(t, db.Create(user).Error)
	return user
}

func enableTestPasskey(t *testing.T) {
	t.Helper()
	previous := *system_setting.GetPasskeySettings()
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"passkey.enabled": "true", "passkey.rp_id": "example.com", "passkey.origins": "https://example.com",
	}))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
			"passkey.enabled": strconv.FormatBool(previous.Enabled), "passkey.rp_id": "", "passkey.origins": "",
		}))
	})
}

func TestSecurityNoticeForOwnPasswordAndTwoFactorChanges(t *testing.T) {
	db := useStepUpTestDB(t)
	inbox := newNoticeInbox(t)
	user := createNoticeUser(t, db, "notice-self", "zhCN", common.RoleCommonUser)
	h := newStepUpHarness(t, user)
	h.engine.PUT("/self", func(c *ginContext) { asStepUpUser(t, c); UpdateSelf(c) })
	h.engine.POST("/2fa/setup", func(c *ginContext) { asStepUpUser(t, c); Setup2FA(c) })
	h.engine.POST("/2fa/enable", func(c *ginContext) { asStepUpUser(t, c); Enable2FA(c) })
	h.engine.POST("/2fa/disable", func(c *ginContext) { asStepUpUser(t, c); Disable2FA(c) })

	change := `{"username":"notice-self","original_password":"old-password-1","password":"new-password-2"}`
	h.do(http.MethodPut, "/self", change, "")
	require.Empty(t, inbox.take(t), "a refused change must not send mail")
	_, result := h.do(http.MethodPut, "/self", change, h.issueProof("password", "account.password.change", nil))
	require.Equal(t, true, result["success"], result)
	// The webhook notification setting does not redirect or silence it.
	notice := inbox.requireOne(t, user.Email, "密码已修改", "如果不是本人操作")
	assert.Contains(t, notice.subject, "账号安全提醒")
	assert.NotContains(t, notice.body, "new-password-2")

	_, result = h.do(http.MethodPut, "/self", `{"username":"notice-self","display_name":"Renamed"}`, "")
	require.Equal(t, true, result["success"], result)
	require.Empty(t, inbox.take(t), "a profile edit is not a security change")

	_, result = h.do(http.MethodPost, "/2fa/setup", "", h.issueProof("password", "2fa.setup", nil))
	require.Equal(t, true, result["success"], result)
	secret := result["data"].(map[string]any)["secret"].(string)
	h.do(http.MethodPost, "/2fa/enable", `{"code":"12345"}`, "")
	require.Empty(t, inbox.take(t), "setup and a wrong code change nothing yet")
	code, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)
	_, result = h.do(http.MethodPost, "/2fa/enable", `{"code":"`+code+`"}`, "")
	require.Equal(t, true, result["success"], result)
	notice = inbox.requireOne(t, user.Email, "两步验证已启用")
	assert.NotContains(t, notice.body, secret)

	_, result = h.do(http.MethodPost, "/2fa/disable", "", h.issueProof("2fa", "2fa.disable", nil))
	require.Equal(t, true, result["success"], result)
	inbox.requireOne(t, user.Email, "两步验证已停用")
}

// newTestAttestation answers a registration challenge with a "none" attestation.
func newTestAttestation(t *testing.T, challenge string) json.RawMessage {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	point, err := key.PublicKey.Bytes()
	require.NoError(t, err)
	publicKey, err := webauthncbor.Marshal(webauthncose.EC2PublicKeyData{
		PublicKeyData: webauthncose.PublicKeyData{KeyType: int64(webauthncose.EllipticKey), Algorithm: int64(webauthncose.AlgES256)},
		Curve:         int64(webauthncose.P256), XCoord: point[1:33], YCoord: point[33:],
	})
	require.NoError(t, err)
	id := []byte("notice-credential")
	rpHash := sha256.Sum256([]byte("example.com"))
	authData := append(rpHash[:], 0x45, 0, 0, 0, 0)
	authData = append(authData, make([]byte, 16)...)
	authData = binary.BigEndian.AppendUint16(authData, uint16(len(id)))
	authData = append(append(authData, id...), publicKey...)
	attestation, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": authData})
	require.NoError(t, err)
	encode := base64.RawURLEncoding.EncodeToString
	credential, err := json.Marshal(map[string]any{
		"id": encode(id), "rawId": encode(id), "type": "public-key",
		"response": map[string]any{
			"clientDataJSON":    encode([]byte(`{"type":"webauthn.create","challenge":"` + challenge + `","origin":"https://example.com"}`)),
			"attestationObject": encode(attestation),
		},
	})
	require.NoError(t, err)
	return credential
}

func TestSecurityNoticeForPasskeyChanges(t *testing.T) {
	db := useStepUpTestDB(t)
	enableTestPasskey(t)
	inbox := newNoticeInbox(t)
	user := createNoticeUser(t, db, "notice-passkey", "en", common.RoleCommonUser)
	h := newStepUpHarness(t, user)
	h.engine.POST("/passkey/begin", func(c *ginContext) { asStepUpUser(t, c); PasskeyRegisterBegin(c) })
	h.engine.POST("/passkey/finish", func(c *ginContext) { asStepUpUser(t, c); PasskeyRegisterFinish(c) })
	h.engine.DELETE("/passkey", func(c *ginContext) { asStepUpUser(t, c); PasskeyDelete(c) })

	_, result := h.do(http.MethodPost, "/passkey/begin", "", h.issueProof("password", "passkey.register", nil))
	require.Equal(t, true, result["success"], result)
	require.Empty(t, inbox.take(t))
	data := result["data"].(map[string]any)
	challenge := data["options"].(map[string]any)["publicKey"].(map[string]any)["challenge"].(string)
	body, err := json.Marshal(map[string]any{"flow_token": data["flow_token"], "credential": newTestAttestation(t, challenge)})
	require.NoError(t, err)
	_, result = h.do(http.MethodPost, "/passkey/finish", string(body), "")
	require.Equal(t, true, result["success"], result)
	inbox.requireOne(t, user.Email, "Passkey added")

	_, result = h.do(http.MethodDelete, "/passkey", "", h.issueProof("passkey", "passkey.delete", nil))
	require.Equal(t, true, result["success"], result)
	inbox.requireOne(t, user.Email, "Passkey removed")
}

func TestSecurityNoticeForLoginAccountChanges(t *testing.T) {
	db := useStepUpTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.UserOAuthBinding{}, &model.CustomOAuthProvider{}))
	enableRegistrationForOAuthTest(t)
	inbox := newNoticeInbox(t)

	original := oauth.GetProvider("github")
	t.Cleanup(func() { oauth.Register("github", original) })
	provider := &oauthContractProvider{name: "GitHub", prefix: "github_", column: "github_id",
		providerUser: &oauth.OAuthUser{ProviderUserID: "notice-new", Email: "notice-new@example.com"}}
	oauth.Register("github", provider)
	registered := performOAuthContractRequest(t, "github", map[string]any{"oauth_state": "contract-state"})
	require.True(t, decodeOAuthContractResponse(t, registered).Success, registered.Body.String())
	require.Empty(t, inbox.take(t), "signing up binds the provider without a notice")

	user := createNoticeUser(t, db, "notice-oauth", "", common.RoleCommonUser)
	provider.providerUser = &oauth.OAuthUser{ProviderUserID: "notice-bind"}
	bound := performOAuthContractRequest(t, "github", withOAuthBindAuthorization(t, user.Id, "github", map[string]any{
		"oauth_state": "contract-state", "id": user.Id,
	}))
	require.True(t, decodeOAuthContractResponse(t, bound).Success, bound.Body.String())
	inbox.requireOne(t, user.Email, "GitHub")

	telegram := newTelegramBindHarness(t, user.Id)
	token := telegram.start(t)
	res := telegram.do(t, http.MethodGet, telegramBindURL(token, signedTelegramAuthorization(telegramBindTestToken, time.Now())))
	require.Equal(t, http.StatusFound, res.Code, res.Body.String())
	inbox.requireOne(t, user.Email, "Telegram")

	wechat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"data":"wx-notice"}`))
	}))
	defer wechat.Close()
	previous := system_setting.GetLegacyOAuthSettings()
	require.NoError(t, system_setting.UpdateLegacyOAuthSettings(map[string]string{"WeChatAuthEnabled": "true", "WeChatServerAddress": wechat.URL}))
	defer func() {
		require.NoError(t, system_setting.UpdateLegacyOAuthSettings(map[string]string{
			"WeChatAuthEnabled": strconv.FormatBool(previous.WeChatAuthEnabled), "WeChatServerAddress": previous.WeChatServerAddress,
		}))
	}()
	h := newStepUpHarness(t, user)
	h.engine.POST("/wechat", func(c *ginContext) { asStepUpUser(t, c); WeChatBind(c) })
	h.engine.DELETE("/bindings/:provider_id", func(c *ginContext) { asStepUpUser(t, c); UnbindCustomOAuth(c) })
	_, result := h.do(http.MethodPost, "/wechat", `{"code":"wx-code"}`,
		h.issueProof("password", "account.binding.bind", service.AccountBindingContext{Provider: "wechat", Code: "wx-code"}))
	require.Equal(t, true, result["success"], result)
	notice := inbox.requireOne(t, user.Email, "WeChat")
	assert.NotContains(t, notice.body, "wx-notice")

	custom := model.CustomOAuthProvider{Name: "Corp <SSO>", Slug: "corp-sso"}
	require.NoError(t, db.Create(&custom).Error)
	require.NoError(t, db.Create(&model.UserOAuthBinding{UserId: user.Id, ProviderId: custom.Id, ProviderUserId: "corp-1"}).Error)
	unbind := func() {
		_, result := h.do(http.MethodDelete, fmt.Sprintf("/bindings/%d", custom.Id), "",
			h.issueProof("password", "account.binding.unbind", service.AccountUnbindingContext{ProviderID: custom.Id}))
		require.Equal(t, true, result["success"], result)
	}
	unbind()
	inbox.requireOne(t, user.Email, "Corp &lt;SSO&gt;")
	unbind()
	require.Empty(t, inbox.take(t), "nothing was bound any more")
}

func TestSecurityNoticeForPasswordReset(t *testing.T) {
	db := useStepUpTestDB(t)
	inbox := newNoticeInbox(t)
	user := createNoticeUser(t, db, "notice-reset", "zh", common.RoleCommonUser)
	h := newStepUpHarness(t, user)
	h.engine.POST("/reset", ResetPassword)
	require.NoError(t, common.RegisterVerificationCodeWithKey(user.Email, "reset-token", common.PasswordResetPurpose))
	h.do(http.MethodPost, "/reset", `{"email":"`+user.Email+`","token":"wrong"}`, "")
	require.Empty(t, inbox.take(t))
	_, result := h.do(http.MethodPost, "/reset", `{"email":"`+user.Email+`","token":"reset-token"}`, "")
	require.Equal(t, true, result["success"], result)
	notice := inbox.requireOne(t, user.Email, "密码已重置")
	assert.NotContains(t, notice.body, result["data"].(string))
	assert.NotContains(t, notice.body, "reset-token")
}

// Administrator changes reach the owner, in the owner's language.
func TestSecurityNoticeForAdministratorChanges(t *testing.T) {
	db := useStepUpTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.UserOAuthBinding{}, &model.CustomOAuthProvider{}))
	inbox := newNoticeInbox(t)
	root := createNoticeUser(t, db, "notice-root", "en", common.RoleRootUser)
	user := createNoticeUser(t, db, "notice-owner", "zh", common.RoleCommonUser)
	h := newStepUpHarness(t, root)
	h.engine.PUT("/user", func(c *ginContext) { asStepUpUser(t, c); UpdateUser(c) })
	h.engine.DELETE("/user/:id/2fa", func(c *ginContext) { asStepUpUser(t, c); AdminDisable2FA(c) })
	h.engine.DELETE("/user/:id/passkey", func(c *ginContext) { asStepUpUser(t, c); AdminResetPasskey(c) })
	// The harness engine already served a request, so gin only has room for one route parameter.
	withUser := func(c *ginContext) { asStepUpUser(t, c); c.AddParam("id", strconv.Itoa(user.Id)) }
	h.engine.DELETE("/bindings/:binding_type", func(c *ginContext) { withUser(c); AdminClearUserBinding(c) })
	h.engine.DELETE("/oauth/:provider_id", func(c *ginContext) { withUser(c); UnbindCustomOAuthByAdmin(c) })
	run := func(method, path, body, scope string, context any) {
		t.Helper()
		proof := ""
		if scope != "" {
			proof = h.issueProof("password", scope, context)
		}
		_, result := h.do(method, path, body, proof)
		require.Equal(t, true, result["success"], result)
	}
	base := fmt.Sprintf("/user/%d", user.Id)
	target := service.AdminUserContext{UserID: user.Id}
	fields := fmt.Sprintf(`{"id":%d,"username":"notice-owner","role":1`, user.Id)

	run(http.MethodPut, "/user", fields+`,"display_name":"Owner"}`, "", nil)
	require.Empty(t, inbox.take(t))
	run(http.MethodPut, "/user", fields+`,"password":"admin-password-3"}`, "admin.user.update", target)
	notice := inbox.requireOne(t, user.Email, "管理员", "密码已重置")
	assert.NotContains(t, notice.body, "admin-password-3")

	// A setup that was never finished is not an enabled second factor.
	twoFA := &model.TwoFA{UserId: user.Id, Secret: "unfinished"}
	require.NoError(t, db.Create(twoFA).Error)
	run(http.MethodDelete, base+"/2fa", "", "admin.user.2fa.disable", target)
	require.Empty(t, inbox.take(t))
	require.NoError(t, db.Create(&model.TwoFA{UserId: user.Id, Secret: "finished", IsEnabled: true}).Error)
	run(http.MethodDelete, base+"/2fa", "", "admin.user.2fa.disable", target)
	inbox.requireOne(t, user.Email, "管理员", "两步验证已停用")

	require.NoError(t, db.Create(&model.PasskeyCredential{UserID: user.Id, CredentialID: "Y3JlZA==", PublicKey: "a2V5"}).Error)
	run(http.MethodDelete, base+"/passkey", "", "admin.user.passkey.reset", target)
	inbox.requireOne(t, user.Email, "管理员", "Passkey 已删除")

	custom := model.CustomOAuthProvider{Name: "Corp SSO", Slug: "corp-admin"}
	require.NoError(t, db.Create(&custom).Error)
	require.NoError(t, db.Create(&model.UserOAuthBinding{UserId: user.Id, ProviderId: custom.Id, ProviderUserId: "corp-2"}).Error)
	run(http.MethodDelete, fmt.Sprintf("/oauth/%d", custom.Id), "", "admin.user.binding.clear",
		service.AdminUserBindingContext{UserID: user.Id, ProviderID: custom.Id})
	inbox.requireOne(t, user.Email, "管理员", "Corp SSO")

	clearBinding := func(kind string) {
		t.Helper()
		run(http.MethodDelete, "/bindings/"+kind, "", "admin.user.binding.clear", service.AdminUserBindingContext{UserID: user.Id, BindingType: kind})
	}
	clearBinding("github")
	require.Empty(t, inbox.take(t), "GitHub was not bound")
	require.NoError(t, db.Model(user).Updates(map[string]any{"github_id": "gh-1", "wechat_id": "wx-1"}).Error)
	clearBinding("github")
	inbox.requireOne(t, user.Email, "GitHub")
	clearBinding("wechat")
	inbox.requireOne(t, user.Email, "微信")

	// Email changes are told to the address that loses the account.
	run(http.MethodPut, "/user", fields+`,"email":"moved@example.com"}`, "admin.user.update", target)
	inbox.requireOne(t, "notice-owner@example.com", "管理员", "邮箱已更换")
	clearBinding("email")
	inbox.requireOne(t, "moved@example.com", "管理员", "邮箱已解绑")
	run(http.MethodPut, "/user", fields+`,"password":"admin-password-4"}`, "admin.user.update", target)
	require.Empty(t, inbox.take(t), "the account has no email")
}

// Mail problems never fail the change itself.
func TestSecurityNoticeMailProblemsKeepTheChange(t *testing.T) {
	db := useStepUpTestDB(t)
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := closed.Addr().(*net.TCPAddr).Port
	require.NoError(t, closed.Close())
	for name, server := range map[string]string{"smtp-off": "", "smtp-down": "127.0.0.1"} {
		t.Run(name, func(t *testing.T) {
			setTestSMTP(t, server, port)
			user := createNoticeUser(t, db, name, "en", common.RoleCommonUser)
			h := newStepUpHarness(t, user)
			h.engine.PUT("/self", func(c *ginContext) { asStepUpUser(t, c); UpdateSelf(c) })
			_, result := h.do(http.MethodPut, "/self", `{"username":"`+name+`","original_password":"old-password-1","password":"new-password-2"}`,
				h.issueProof("password", "account.password.change", nil))
			require.Equal(t, true, result["success"], result)
			require.Eventually(t, func() bool { return drainpool.Pending() == 0 }, 5*time.Second, 5*time.Millisecond)
			var stored model.User
			require.NoError(t, db.First(&stored, user.Id).Error)
			assert.True(t, common.ValidatePasswordAndHash("new-password-2", stored.Password))
		})
	}
}
