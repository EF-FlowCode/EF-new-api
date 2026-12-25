package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type actionTurnstileTransport struct{ calls int }

func (tr *actionTurnstileTransport) RoundTrip(_ *http.Request) (*http.Response, error) {
	tr.calls++
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"success":true}`))}, nil
}

func TestTurnstileActionCheckDoesNotShareSessionPass(t *testing.T) {
	prev, original := turnstileVerifyClient, common.GetAuthSettings()
	t.Cleanup(func() {
		turnstileVerifyClient = prev
		require.NoError(t, common.UpdateAuthSettings(authSettingsValues(original)))
	})
	settings := original
	settings.TurnstileCheckEnabled = true
	settings.TurnstileSecretKey = "test-key"
	settings.TurnstileSiteKey = "test-site"
	require.NoError(t, common.UpdateAuthSettings(authSettingsValues(settings)))
	tr := &actionTurnstileTransport{}
	turnstileVerifyClient = &http.Client{Transport: tr}
	router := gin.New()
	router.Use(sessions.Sessions("session", cookie.NewStore([]byte("test-secret"))))
	handler := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	router.GET("/other", TurnstileCheck(), handler)
	router.GET("/action", TurnstileActionCheck(), handler)
	do := func(path string, cookie *http.Cookie) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		router.ServeHTTP(w, r)
		return w
	}
	session := do("/other?turnstile=test", nil).Result().Cookies()[0]
	require.Equal(t, http.StatusNoContent, do("/other", session).Code)
	require.NotEqual(t, http.StatusNoContent, do("/action", session).Code)
	for range 3 {
		response := do("/action?turnstile=test", session)
		require.Equal(t, http.StatusNoContent, response.Code)
		require.Empty(t, response.Result().Cookies())
	}
	require.Equal(t, 4, tr.calls)
}

func TestTurnstileCheckPinsAuthSettingsForDownstreamRegistrationAndVerification(t *testing.T) {
	original := common.GetAuthSettings()
	t.Cleanup(func() {
		require.NoError(t, common.UpdateAuthSettings(authSettingsValues(original)))
	})

	before := original
	before.RegistrationEnabled = false
	before.PasswordRegisterEnabled = true
	before.TurnstileCheckEnabled = false
	before.EmailDomainRestrictionEnabled = true
	before.EmailDomainWhitelist = []string{"before.example"}

	after := before
	after.RegistrationEnabled = true
	after.TurnstileCheckEnabled = true
	after.TurnstileSecretKey = "after-secret"
	after.EmailDomainRestrictionEnabled = false
	after.EmailDomainWhitelist = []string{"after.example"}

	require.NoError(t, common.UpdateAuthSettings(authSettingsValues(before)))

	var downstream common.AuthSettings
	router := gin.New()
	router.GET("/", TurnstileCheck(), func(c *gin.Context) {
		require.NoError(t, common.UpdateAuthSettings(authSettingsValues(after)))
		downstream = common.GetRequestAuthSettings(c)
		c.Status(http.StatusNoContent)
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusNoContent, recorder.Code)
	require.Equal(t, before, downstream)
	require.False(t, downstream.RegistrationEnabled, "registration must not switch to the post-Turnstile version")
	require.True(t, downstream.EmailDomainRestrictionEnabled, "verification must retain the pre-Turnstile email policy")
}

func authSettingsValues(settings common.AuthSettings) map[string]string {
	return map[string]string{
		"PasswordLoginEnabled":              strconv.FormatBool(settings.PasswordLoginEnabled),
		"PasswordRegisterEnabled":           strconv.FormatBool(settings.PasswordRegisterEnabled),
		"EmailVerificationEnabled":          strconv.FormatBool(settings.EmailVerificationEnabled),
		"RegisterEnabled":                   strconv.FormatBool(settings.RegistrationEnabled),
		"TurnstileCheckEnabled":             strconv.FormatBool(settings.TurnstileCheckEnabled),
		"TurnstileSiteKey":                  settings.TurnstileSiteKey,
		"TurnstileSecretKey":                settings.TurnstileSecretKey,
		"InvitationCodeEnabled":             strconv.FormatBool(settings.InvitationCodeEnabled),
		"InvitationCodeOAuthRequired":       strconv.FormatBool(settings.InvitationCodeOAuthRequired),
		"InvitationCodeUserGenerateEnabled": strconv.FormatBool(settings.InvitationCodeUserGenerateEnabled),
		"EmailDomainRestrictionEnabled":     strconv.FormatBool(settings.EmailDomainRestrictionEnabled),
		"EmailAliasRestrictionEnabled":      strconv.FormatBool(settings.EmailAliasRestrictionEnabled),
		"EmailDomainWhitelist":              strings.Join(settings.EmailDomainWhitelist, ","),
	}
}
