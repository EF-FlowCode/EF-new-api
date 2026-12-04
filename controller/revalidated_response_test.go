package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServeRevalidatedJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	serve := func(content, ifNoneMatch string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/notice", nil)
		if ifNoneMatch != "" {
			c.Request.Header.Set("If-None-Match", ifNoneMatch)
		}
		serveRevalidatedJSON(c, content)
		c.Writer.WriteHeaderNow()
		return w
	}

	first := serve("hello", "")
	require.Equal(t, http.StatusOK, first.Code)
	assert.JSONEq(t, `{"success":true,"message":"","data":"hello"}`, first.Body.String())
	etag := first.Header().Get("ETag")
	assert.Regexp(t, `^W/"[0-9a-f]{64}"$`, etag)
	assert.Equal(t, "no-cache", first.Header().Get("Cache-Control"))
	assert.Equal(t, "Accept-Encoding", first.Header().Get("Vary"))

	for _, header := range []string{etag, etag[2:], `"other", ` + etag, "*"} {
		notModified := serve("hello", header)
		assert.Equal(t, http.StatusNotModified, notModified.Code, header)
		assert.Empty(t, notModified.Body.String())
	}

	changed := serve("edited", etag)
	require.Equal(t, http.StatusOK, changed.Code)
	assert.NotEqual(t, etag, changed.Header().Get("ETag"))
	assert.JSONEq(t, `{"success":true,"message":"","data":"edited"}`, changed.Body.String())
}

func TestETagForNamespacesContent(t *testing.T) {
	assert.Equal(t, common.ETagFor("ns", "x"), common.ETagFor("ns", "x"))
	assert.NotEqual(t, common.ETagFor("ns", "x"), common.ETagFor("other", "x"))
	assert.False(t, common.ETagMatches("", common.ETagFor("ns", "x")))
}
