package controller

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting/system_setting"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type capturedResetMail struct {
	to      string
	content string
}

// 回归：找回密码不能被不区分重音的排序规则（生产 users.email 为 utf8mb4_general_ci）
// 引向相似邮箱；邮件只发往库里存的地址；token 只能用一次；发信失败作废本次 token。
// Redis 与内存两种验证码存储都要覆盖。
func TestPasswordResetUsesStoredEmailAndSingleUseToken(t *testing.T) {
	for _, store := range []string{"memory", "redis"} {
		t.Run(store, func(t *testing.T) {
			require.NoError(t, i18n.Init())
			db := testdb.OpenMySQL8(t, &model.User{})
			require.NoError(t, db.Exec("ALTER TABLE users MODIFY email varchar(191) CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci").Error)

			previousDB, previousRedisEnabled, previousRDB := model.DB, common.RedisEnabled, common.RDB
			previousMemoryCache, previousSend := common.MemoryCacheEnabled, sendPasswordResetMail
			model.DB, common.MemoryCacheEnabled = db, false
			if store == "redis" {
				server := miniredis.RunT(t)
				client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
				t.Cleanup(func() { _ = client.Close() })
				common.RDB, common.RedisEnabled = client, true
			} else {
				common.RedisEnabled = false
			}
			t.Cleanup(func() {
				_ = common.DeleteKey("victim+tag@example.com", common.PasswordResetPurpose)
				_ = common.DeleteKey("victim+tag@exámple.com", common.PasswordResetPurpose)
				model.DB, common.RedisEnabled, common.RDB = previousDB, previousRedisEnabled, previousRDB
				common.MemoryCacheEnabled, sendPasswordResetMail = previousMemoryCache, previousSend
			})

			originalHash, err := common.Password2Hash("OriginalPass123")
			require.NoError(t, err)
			victim := model.User{Username: "victim", Password: originalHash, Email: "Victim+Tag@Example.com",
				AffCode: "vic1", Status: common.UserStatusEnabled}
			require.NoError(t, db.Create(&victim).Error)

			var delivered []capturedResetMail
			var deliveryErr error
			var onDeliver func()
			sendPasswordResetMail = func(subject, receiver, content string) error {
				delivered = append(delivered, capturedResetMail{to: receiver, content: content})
				if onDeliver != nil {
					onDeliver()
				}
				return deliveryErr
			}
			tokenRe := regexp.MustCompile(regexp.QuoteMeta(system_setting.GetServerAddress()) +
				`/user/reset\?email=([^&'"<\s]+)&(?:amp;)?token=([0-9a-f]+)`)

			requestReset := func(email string) {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(http.MethodGet, "/api/reset_password?email="+url.QueryEscape(email), nil)
				SendPasswordResetEmail(c)
				waitAccountEmails(t)
				require.Equal(t, http.StatusOK, w.Code)
				require.Contains(t, w.Body.String(), `"success":true`)
			}
			redeem := func(email, token string) (bool, string) {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(http.MethodPost, "/api/user/reset",
					strings.NewReader(`{"email":"`+email+`","token":"`+token+`"}`))
				ResetPassword(c)
				var resp struct {
					Success bool   `json:"success"`
					Data    string `json:"data"`
				}
				require.NoError(t, common.Unmarshal(w.Body.Bytes(), &resp))
				return resp.Success, resp.Data
			}

			// 1. 只有一个账号时，相似地址在 general_ci 下会被 SQL 判为相等，但不得命中受害者、不得发信。
			requestReset("victim+tag@exámple.com")
			assert.Empty(t, delivered)

			// 2. 发往库里存的原样地址，链接里用规范化地址。
			requestReset("VICTIM+TAG@EXAMPLE.COM")
			require.Len(t, delivered, 1)
			assert.Equal(t, victim.Email, delivered[0].to)
			matches := tokenRe.FindStringSubmatch(delivered[0].content)
			require.Len(t, matches, 3, delivered[0].content)
			assert.Equal(t, url.QueryEscape("victim+tag@example.com"), matches[1])
			token := matches[2]

			// 3. 真 token 配相似地址兑换失败。
			ok, _ := redeem("victim+tag@exámple.com", token)
			assert.False(t, ok)

			// 4. 用真实地址兑换一次成功，密码被改。
			ok, newPassword := redeem("Victim+Tag@Example.com", token)
			require.True(t, ok)
			require.NotEmpty(t, newPassword)
			var updated model.User
			require.NoError(t, db.First(&updated, victim.Id).Error)
			assert.True(t, common.ValidatePasswordAndHash(newPassword, updated.Password))
			assert.False(t, common.ValidatePasswordAndHash("OriginalPass123", updated.Password))

			// 5. 同一 token 不能再用。
			ok, _ = redeem("victim+tag@example.com", token)
			assert.False(t, ok)

			// 6. 发信失败作废本次生成的 token。
			deliveryErr = errors.New("smtp down")
			requestReset("victim+tag@example.com")
			require.Len(t, delivered, 2)
			failed := tokenRe.FindStringSubmatch(delivered[1].content)
			require.Len(t, failed, 3)
			valid, err := common.VerifyCodeWithKey("victim+tag@example.com", failed[2], common.PasswordResetPurpose)
			require.NoError(t, err)
			assert.False(t, valid)

			// 7. 迟到的发信失败不能作废更新一次请求写入的新 token。
			replacement := common.GenerateVerificationCode(0)
			onDeliver = func() {
				require.NoError(t, common.RegisterVerificationCodeWithKey("victim+tag@example.com", replacement, common.PasswordResetPurpose))
			}
			requestReset(victim.Email)
			require.Len(t, delivered, 3)
			valid, err = common.ConsumeVerificationCodeWithKey("victim+tag@example.com", replacement, common.PasswordResetPurpose)
			require.NoError(t, err)
			assert.True(t, valid)
		})
	}
}
