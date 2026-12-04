package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUpdateInvitationCodeExpiredCodeMySQL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	db := testdb.OpenMySQL8(t, &model.InvitationCode{})
	oldDB := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = oldDB })

	now := common.GetTimestamp()
	expiredAt := now - 3600
	code := model.InvitationCode{
		Code: "EXPIREDCODE1", Name: "expired", Status: model.InvitationCodeStatusEnabled,
		MaxUses: 1, CreatedTime: now - 7200, ExpiredTime: expiredAt,
	}
	require.NoError(t, db.Create(&code).Error)

	update := func(status int, expiredTime int64) string {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		body := fmt.Sprintf(`{"id":%d,"name":"expired","status":%d,"max_uses":1,"expired_time":%d,"owner_user_id":0}`, code.Id, status, expiredTime)
		c.Request = httptest.NewRequest(http.MethodPut, "/api/invitation_code/", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		UpdateInvitationCode(c)
		require.Equal(t, http.StatusOK, w.Code)
		return w.Body.String()
	}
	stored := func() model.InvitationCode {
		var got model.InvitationCode
		require.NoError(t, db.First(&got, code.Id).Error)
		return got
	}

	// 前端切换状态时把原过期时间一起回传：已过期的码可以禁用，也可以再启用。
	require.Contains(t, update(model.InvitationCodeStatusDisabled, expiredAt), `"success":true`)
	require.Equal(t, model.InvitationCodeStatusDisabled, stored().Status)
	require.Equal(t, expiredAt, stored().ExpiredTime)
	require.Contains(t, update(model.InvitationCodeStatusEnabled, expiredAt), `"success":true`)
	require.Equal(t, model.InvitationCodeStatusEnabled, stored().Status)

	// 把过期时间改成另一个过去的时间仍然拒绝，库里不变。
	require.Contains(t, update(model.InvitationCodeStatusDisabled, expiredAt-60), `"success":false`)
	require.Equal(t, model.InvitationCodeStatusEnabled, stored().Status)
	require.Equal(t, expiredAt, stored().ExpiredTime)

	// 改成未来的时间或永不过期仍然允许。
	future := now + 86400
	require.Contains(t, update(model.InvitationCodeStatusEnabled, future), `"success":true`)
	require.Equal(t, future, stored().ExpiredTime)
	require.Contains(t, update(model.InvitationCodeStatusEnabled, 0), `"success":true`)
	require.EqualValues(t, 0, stored().ExpiredTime)

	// 未过期的码改成过去的时间同样拒绝。
	require.Contains(t, update(model.InvitationCodeStatusEnabled, expiredAt), `"success":false`)
	require.EqualValues(t, 0, stored().ExpiredTime)
}
