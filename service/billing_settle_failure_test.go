package service

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/model"
	"eflow.local/new-api/pkg/billingbreakdown"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// eflow: 结算事务失败时整体回滚，只扣了预扣额度；日志、已用额度都按这个数记（参考上游 ecb04deef）。
func TestFailedSettlementLogsActualCharge(t *testing.T) {
	const wallet, reserved, expected = 1_000_000, 5000, 40000
	consume := map[string]func(*gin.Context, *relaycommon.RelayInfo, int){
		"text": func(c *gin.Context, info *relaycommon.RelayInfo, tokens int) {
			PostTextConsumeQuota(c, info, &dto.Usage{PromptTokens: tokens, TotalTokens: tokens}, nil)
		},
		"audio": func(c *gin.Context, info *relaycommon.RelayInfo, tokens int) {
			PostAudioConsumeQuota(c, info, &dto.Usage{PromptTokens: tokens, TotalTokens: tokens}, "")
		},
		"realtime": func(c *gin.Context, info *relaycommon.RelayInfo, tokens int) {
			PostWssConsumeQuota(c, info, info.OriginModelName, &dto.RealtimeUsage{InputTokens: tokens, TotalTokens: tokens}, "")
		},
	}
	for name, post := range consume {
		for _, tc := range []struct {
			name                        string
			tokens                      int
			fail                        string
			charged, want, usedRequests int
		}{
			{"settled", 10, "", expected, expected, 1},
			{"settled no usage", 0, "", 0, 0, 0},
			{"rolled back", 10, "rollback", reserved, reserved, 1},
			{"rolled back no usage", 0, "rollback", reserved, reserved, 1},
			// 提交时断线：结果未知，日志保留应扣额度并标明待核对。
			{"commit lost", 10, "commit", reserved, expected, 1},
		} {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				truncate(t)
				require.NoError(t, model.DB.AutoMigrate(&model.QuotaData{}, &model.UsageRefundReceipt{}))
				seedUser(t, 71, wallet)
				seedToken(t, 71, 71, "settle-failure", wallet)
				seedChannel(t, 71)
				ctx := breakdownTestContext()
				info := &relaycommon.RelayInfo{
					UserId: 71, TokenId: 71, TokenKey: "settle-failure", ForcePreConsume: true,
					OriginModelName: "settle-failure-model", StartTime: time.Now(),
					ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 71},
					PriceData:   types.PriceData{ModelPrice: expected / common.GetQuotaPerUnit(), UsePrice: true, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 1}},
				}
				session, apiErr := NewBillingSession(ctx, info, reserved)
				require.Nil(t, apiErr)
				info.Billing = session

				if tc.fail != "" {
					// 令牌更新是结算事务的最后一步，此时钱包已经改过。
					const hook = "test:settle_failure"
					callback := func(tx *gorm.DB) {
						fields, _ := tx.Statement.Dest.(map[string]any)
						if _, ok := fields["remain_quota"]; !ok {
							return
						}
						if tc.fail == "rollback" {
							_ = tx.AddError(errors.New("token update failed"))
							return
						}
						_, _ = tx.Statement.ConnPool.ExecContext(tx.Statement.Context, "KILL CONNECTION_ID()")
					}
					if tc.fail == "rollback" {
						require.NoError(t, model.DB.Callback().Update().Before("gorm:update").Register(hook, callback))
					} else {
						require.NoError(t, model.DB.Callback().Update().After("gorm:commit_or_rollback_transaction").Register(hook, callback))
					}
				}
				post(ctx, info, tc.tokens)

				require.Equal(t, wallet-tc.charged, getUserQuota(t, 71))
				require.Equal(t, wallet-tc.charged, getTokenRemainQuota(t, 71))
				log := getLastLog(t)
				require.Equal(t, tc.want, log.Quota)
				var user model.User
				require.NoError(t, model.DB.First(&user, 71).Error)
				require.Equal(t, tc.want, user.UsedQuota)
				require.Equal(t, tc.usedRequests, user.RequestCount)
				var channel model.Channel
				require.NoError(t, model.DB.First(&channel, 71).Error)
				require.EqualValues(t, tc.want, channel.UsedQuota)

				var other billingbreakdown.Other
				require.NoError(t, json.Unmarshal([]byte(log.Other), &other))
				requireBreakdownMatches(t, billingbreakdown.FromOther(other), log.Quota)
				admin, _ := other["admin_info"].(map[string]any)
				if tc.fail == "" {
					require.NotContains(t, admin, "settlement_failure")
					require.NotContains(t, log.Content, "结算失败")
					return
				}
				wantExpected := expected
				if tc.tokens == 0 {
					wantExpected = 0
				}
				require.Equal(t, map[string]any{
					"expected_quota": float64(wantExpected), "pre_consumed_quota": float64(reserved), "commit_unknown": tc.fail == "commit",
				}, admin["settlement_failure"])
				require.Contains(t, log.Content, "结算失败")

				logs, _, err := model.GetUserLogs(71, model.LogTypeConsume, 0, 0, "", "", 0, 10, "", "", "", model.LogSortOptions{})
				require.NoError(t, err)
				require.Len(t, logs, 1)
				require.NotContains(t, logs[0].Other, "settlement_failure")
			})
		}
	}
}
