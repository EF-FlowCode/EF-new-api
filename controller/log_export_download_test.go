package controller

import (
	"bytes"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"eflow.local/new-api/model"
	"eflow.local/new-api/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// eflow: 离线导出改为下载链接：文件存共享目录、只有发起人能下、过期失效、定时清理。

func useLogExportDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(service.SetLogExportDirForTest(dir, 24*time.Hour))
	return dir
}

func runDownload(t *testing.T, id string, userID int) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/log/export/download/"+id, nil)
	c.Params = gin.Params{{Key: "id", Value: id}}
	c.Set("id", userID)
	DownloadLogExport(c)
	return w
}

func TestLogExportDownloadOnlyForOwner(t *testing.T) {
	useLogExportDir(t)
	// 超过原邮件附件上限 25MB 的文件也能保存并按流式下载。
	data := make([]byte, 26<<20)
	_, err := rand.Read(data)
	require.NoError(t, err)
	meta, err := service.SaveLogExportFile(7, "usage-logs-7-20260101-20260131.zip", data, time.Now())
	require.NoError(t, err)
	require.Regexp(t, regexp.MustCompile(`^[0-9]{10}-[0-9a-f]{32}$`), meta.ID)

	w := runDownload(t, meta.ID, 7)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/zip", w.Header().Get("Content-Type"))
	require.Equal(t, `attachment; filename="usage-logs-7-20260101-20260131.zip"`, w.Header().Get("Content-Disposition"))
	require.True(t, bytes.Equal(data, w.Body.Bytes()))

	// 别人（包括猜到 ID 的人）拿不到，也不暴露文件是否存在。
	w = runDownload(t, meta.ID, 8)
	require.Equal(t, http.StatusNotFound, w.Code)
	require.Contains(t, w.Body.String(), "The export file does not exist or has been deleted")
	for _, bad := range []string{"../../etc/passwd", "1767225600-zzzz", "", strings.Repeat("a", 43)} {
		require.Equal(t, http.StatusNotFound, runDownload(t, bad, 7).Code, bad)
	}
}

func TestLogExportDownloadExpiresAndCleanup(t *testing.T) {
	dir := useLogExportDir(t)
	old, err := service.SaveLogExportFile(7, "old.zip", []byte("old"), time.Now().Add(-25*time.Hour))
	require.NoError(t, err)
	fresh, err := service.SaveLogExportFile(7, "fresh.zip", []byte("fresh"), time.Now())
	require.NoError(t, err)
	stale := filepath.Join(dir, "leftover.zip.abcd.tmp")
	require.NoError(t, os.WriteFile(stale, []byte("x"), 0o600))
	require.NoError(t, os.Chtimes(stale, time.Now().Add(-25*time.Hour), time.Now().Add(-25*time.Hour)))

	w := runDownload(t, old.ID, 7)
	require.Equal(t, http.StatusGone, w.Code)
	require.Contains(t, w.Body.String(), "This download link has expired. Please export again")

	removed, err := service.CleanupLogExportFiles(time.Now())
	require.NoError(t, err)
	require.Equal(t, 3, removed, "expired zip, its metadata and the stale temp file")
	// 重复执行、并发清理时文件已被别人删掉都不报错。
	removed, err = service.CleanupLogExportFiles(time.Now())
	require.NoError(t, err)
	require.Zero(t, removed)

	require.Equal(t, http.StatusGone, runDownload(t, old.ID, 7).Code, "the expiry is in the id, so a cleaned link still says expired")
	require.Equal(t, http.StatusOK, runDownload(t, fresh.ID, 7).Code)

	// 目录还不存在时清理也不报错。
	t.Cleanup(service.SetLogExportDirForTest(filepath.Join(dir, "missing"), 0))
	_, err = service.CleanupLogExportFiles(time.Now())
	require.NoError(t, err)
}

// 离线导出：ZIP 存到共享目录，邮件只带下载链接（不带附件），链接归发起导出的账号。
func TestOfflineExportSendsDownloadLinkMySQL(t *testing.T) {
	useLogExportFixture(t, 300)
	useLogExportDir(t)
	var subject, to, body string
	oldSend := sendOfflineExportEmail
	sendOfflineExportEmail = func(s, r, b string) error {
		subject, to, body = s, r, b
		return nil
	}
	t.Cleanup(func() { sendOfflineExportEmail = oldSend })

	const admin = 1
	runOfflineExport(offlineExportParams{
		recipient:   "me@example.com",
		filter:      model.UserLogExportFilter{Admin: true, UserId: logExportFixtureUser},
		requesterId: admin,
		lang:        "zh-CN",
		linkBase:    "https://example.com",
	})
	require.Equal(t, "me@example.com", to)
	require.Contains(t, subject, "使用日志离线导出")
	require.Contains(t, body, "24 小时内有效")
	m := regexp.MustCompile(`https://example\.com/export-download/([0-9]+-[0-9a-f]{32})`).FindStringSubmatch(body)
	require.NotNil(t, m, body)

	// 管理员替别人导出：链接归发起的管理员，被导出的用户也下不了。
	require.Equal(t, http.StatusNotFound, runDownload(t, m[1], logExportFixtureUser).Code)
	w := runDownload(t, m[1], admin)
	require.Equal(t, http.StatusOK, w.Code)
	readExportSheets(t, w.Body.Bytes())

	// 英文读者收到英文邮件。
	runOfflineExport(offlineExportParams{recipient: "me@example.com", filter: model.UserLogExportFilter{UserId: logExportFixtureUser}, requesterId: logExportFixtureUser, lang: "en", linkBase: "https://example.com"})
	require.Contains(t, subject, "usage log export")
	require.Contains(t, body, "valid for 24 hours")
}
