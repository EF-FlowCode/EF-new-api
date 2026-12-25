package router

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/i18n"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestTurnstilePublicActionsRequireSeparateVerification(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	previous := common.GetAuthSettings()
	redisEnabled := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() {
		common.RedisEnabled = redisEnabled
		require.NoError(t, common.UpdateAuthSettings(map[string]string{
			"TurnstileCheckEnabled": strconv.FormatBool(previous.TurnstileCheckEnabled),
			"TurnstileSiteKey":      previous.TurnstileSiteKey,
			"TurnstileSecretKey":    previous.TurnstileSecretKey,
		}))
	})
	require.NoError(t, common.UpdateAuthSettings(map[string]string{
		"TurnstileCheckEnabled": "true",
		"TurnstileSiteKey":      "test-site",
		"TurnstileSecretKey":    "test-secret",
	}))
	router := gin.New()
	router.Use(sessions.Sessions("session", cookie.NewStore([]byte("account-action-test"))))
	router.Use(func(c *gin.Context) {
		sessions.Default(c).Set("turnstile", time.Now().Unix())
	})
	SetApiRouter(router)
	for _, action := range []struct{ method, path string }{
		{http.MethodGet, "/api/verification"},
		{http.MethodGet, "/api/reset_password"},
		{http.MethodPost, "/api/user/register"},
	} {
		r := httptest.NewRequest(action.method, action.path, strings.NewReader("{}"))
		r.RemoteAddr = "192.0.2.234:1111"
		r.Header.Set("Accept-Language", "en")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		require.Contains(t, w.Body.String(), "Turnstile token is empty", action.path)
	}
}
