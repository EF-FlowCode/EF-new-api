package relay

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testconfig"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"eflow.local/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRelayMidjourneyImageRestrictsResponseMySQL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.OpenMySQL8(t, &model.Midjourney{}, &model.Channel{})
	oldDB, oldCache := model.DB, common.MemoryCacheEnabled
	model.DB = db
	common.MemoryCacheEnabled = false
	t.Cleanup(func() { model.DB, common.MemoryCacheEnabled = oldDB, oldCache })

	upstreamDetail := "internal upstream detail " + strings.Repeat("x", 4096)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Set-Cookie", "session=evil; Path=/")
		switch r.URL.Path {
		case "/image.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("png!image!"))
		case "/untyped":
			w.Header()["Content-Type"] = nil
			_, _ = w.Write([]byte("jpeg!image!"))
		case "/page.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<script>alert(1)</script>"))
		case "/error":
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(upstreamDetail))
		default:
			t.Errorf("unexpected upstream request %s", r.URL.Path)
		}
	}))
	defer upstream.Close()
	u, err := url.Parse(upstream.URL)
	require.NoError(t, err)
	testconfig.Set(t, "fetch_setting", map[string]string{"enable_ssrf_protection": "true", "allow_private_ip": "true", "ip_filter_mode": "true", "ip_list": `["127.0.0.1/32"]`, "allowed_ports": fmt.Sprintf(`[%q]`, u.Port())})
	service.InitHttpClient()

	for mjID, imageURL := range map[string]string{
		"mj-image":   upstream.URL + "/image.png",
		"mj-untyped": upstream.URL + "/untyped",
		"mj-html":    upstream.URL + "/page.html",
		"mj-error":   upstream.URL + "/error",
		"mj-blocked": "http://127.0.0.1:1/image.png",
	} {
		require.NoError(t, db.Create(&model.Midjourney{MjId: mjID, ImageUrl: imageURL}).Error)
	}
	request := func(mjID string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/mj/image/"+mjID, nil)
		c.Params = gin.Params{{Key: "id", Value: mjID}}
		RelayMidjourneyImage(c)
		return w
	}

	image := request("mj-image")
	require.Equal(t, http.StatusOK, image.Code, image.Body.String())
	require.Equal(t, "png!image!", image.Body.String())
	require.Equal(t, "image/png", image.Header().Get("Content-Type"))
	require.Equal(t, "nosniff", image.Header().Get("X-Content-Type-Options"))
	require.Equal(t, "sandbox", image.Header().Get("Content-Security-Policy"))
	require.Empty(t, image.Header().Get("Content-Disposition"))
	require.Empty(t, image.Header().Values("Set-Cookie"))

	untyped := request("mj-untyped")
	require.Equal(t, http.StatusOK, untyped.Code, untyped.Body.String())
	require.Equal(t, "image/jpeg", untyped.Header().Get("Content-Type"))
	require.Equal(t, "nosniff", untyped.Header().Get("X-Content-Type-Options"))

	page := request("mj-html")
	require.Equal(t, http.StatusOK, page.Code, page.Body.String())
	require.Equal(t, "application/octet-stream", page.Header().Get("Content-Type"))
	require.Equal(t, "attachment", page.Header().Get("Content-Disposition"))
	require.Equal(t, "nosniff", page.Header().Get("X-Content-Type-Options"))
	require.Equal(t, "sandbox", page.Header().Get("Content-Security-Policy"))

	failed := request("mj-error")
	require.Equal(t, http.StatusBadGateway, failed.Code)
	require.JSONEq(t, `{"error":"upstream_image_request_failed"}`, failed.Body.String())

	blocked := request("mj-blocked")
	require.Equal(t, http.StatusForbidden, blocked.Code)
	require.JSONEq(t, `{"error":"image_url_not_allowed"}`, blocked.Body.String())
}
