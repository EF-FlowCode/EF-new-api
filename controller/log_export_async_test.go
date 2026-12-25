package controller

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOfflineExportRecipient(t *testing.T) {
	tests := []struct {
		name      string
		requested string
		bound     string
		want      string
		rejected  bool
	}{
		{name: "no email param uses bound email", bound: "me@example.com", want: "me@example.com"},
		{name: "bound email sent back", requested: "me@example.com", bound: "me@example.com", want: "me@example.com"},
		{name: "another mailbox is allowed", requested: "finance@example.com", bound: "me@example.com", want: "finance@example.com"},
		{name: "another mailbox without bound email", requested: "finance@example.com", want: "finance@example.com"},
		{name: "surrounding spaces are trimmed", requested: " finance@example.com ", bound: "me@example.com", want: "finance@example.com"},
		{name: "no email at all", rejected: true},
		{name: "two addresses", requested: "a@example.com;b@example.com", bound: "me@example.com", rejected: true},
		{name: "comma separated", requested: "a@example.com,b@example.com", bound: "me@example.com", rejected: true},
		{name: "quoted local part hiding a separator", requested: `"a@example.com;b"@example.com`, bound: "me@example.com", rejected: true},
		{name: "display name", requested: "Alice <a@example.com>", bound: "me@example.com", rejected: true},
		{name: "header injection", requested: "a@example.com\r\nBcc: b@example.com", bound: "me@example.com", rejected: true},
		{name: "malformed", requested: "not-an-email@", bound: "me@example.com", rejected: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recipient, message := resolveOfflineExportRecipient(tt.requested, tt.bound)
			if tt.rejected {
				require.Empty(t, recipient)
				require.NotEmpty(t, message)
				return
			}
			require.Empty(t, message)
			require.Equal(t, tt.want, recipient)
		})
	}
}

// 被拒绝的请求不占名额、不起后台任务（也就不会发信）。
func TestOfflineExportRejectsInvalidRecipientMySQL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.OpenMySQL8(t, &model.User{})
	oldDB := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = oldDB })

	user := model.User{Username: "export-user", Password: "hash", AffCode: "expusr", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Email: "me@example.com"}
	require.NoError(t, db.Create(&user).Error)
	unbound := model.User{Username: "export-unbound", Password: "hash", AffCode: "expunb", Role: common.RoleCommonUser, Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&unbound).Error)
	request := func(userID, role int, email string) string {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/log/self/export-async?email="+url.QueryEscape(email), nil)
		c.Set("id", userID)
		c.Set("role", role)
		startOfflineExport(c, model.UserLogExportFilter{UserId: userID})

		offlineExportMu.Lock()
		_, running := offlineExportJobs[userID]
		offlineExportMu.Unlock()
		require.False(t, running, "a rejected request must not start an export job")
		return w.Body.String()
	}

	// 一个参数里塞多个收件人：任何角色都拒绝。
	multiple := request(user.Id, common.RoleCommonUser, "a@example.com;b@example.com")
	require.Contains(t, multiple, `"success":false`)
	require.Contains(t, multiple, "Enter a single email address")
	require.Contains(t, request(user.Id, common.RoleRootUser, `"a@example.com;b"@example.com`), "Enter a single email address")
	// 没绑定邮箱又没填收件邮箱：无处可发。
	require.Contains(t, request(unbound.Id, common.RoleCommonUser, ""), "You have not bound an email address")
}
