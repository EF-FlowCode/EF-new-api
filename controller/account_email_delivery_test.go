package controller

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func waitAccountEmails(t *testing.T) {
	t.Helper()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for range cap(accountEmailSlots) {
		select {
		case accountEmailSlots <- struct{}{}:
			defer func() { <-accountEmailSlots }()
		case <-timer.C:
			t.Fatal("account email worker did not drain")
		}
	}
}

func TestAccountEmailRegistrationNeutral(t *testing.T) {
	db := testdb.OpenMySQL8(t, &model.User{})
	prevDB, prevSend, prevRedis := model.DB, sendRegistrationMail, common.RedisEnabled
	prevSettings := common.GetAuthSettings()
	model.DB, common.RedisEnabled = db, false
	t.Cleanup(func() {
		waitAccountEmails(t)
		model.DB, sendRegistrationMail, common.RedisEnabled = prevDB, prevSend, prevRedis
		_ = common.UpdateAuthSettings(map[string]string{"EmailVerificationEnabled": strconv.FormatBool(prevSettings.EmailVerificationEnabled)})
	})
	require.NoError(t, common.UpdateAuthSettings(map[string]string{"EmailVerificationEnabled": "true"}))
	require.NoError(t, db.Create(&model.User{Username: "used", Email: "used@example.com", AffCode: "used"}).Error)
	calls := 0
	sendRegistrationMail = func(_, recipient, _ string) error {
		calls++
		return errors.New("smtp failed")
	}
	run := func(email string) string {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/verification?email="+email, nil)
		SendEmailVerification(c)
		waitAccountEmails(t)
		require.Equal(t, http.StatusOK, w.Code)
		require.Contains(t, w.Body.String(), `"success":true`)
		return w.Body.String()
	}
	taken := run("used@example.com")
	require.Zero(t, calls)
	require.Equal(t, taken, run("free@example.com"))
	require.Equal(t, 1, calls)
	deliverAccountCode("free@example.com", "free@example.com", common.EmailVerificationPurpose, "493826", "subject", "content", sendRegistrationMail)
	valid, err := common.VerifyCodeWithKey("free@example.com", "493826", common.EmailVerificationPurpose)
	require.NoError(t, err)
	require.False(t, valid)
}

func TestAccountEmailCapacity(t *testing.T) {
	for range cap(accountEmailSlots) {
		accountEmailSlots <- struct{}{}
		defer func() { <-accountEmailSlots }()
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/verification", nil)
	dispatchAccountEmail(c, func() { panic("must not be scheduled") })
	require.Equal(t, http.StatusTooManyRequests, w.Code)
}
