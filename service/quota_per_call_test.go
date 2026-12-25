package service

import (
	"encoding/json"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/pkg/billingbreakdown"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"

	"github.com/stretchr/testify/require"
)

// eflow: 音频、实时会话按次计费（UsePrice）以前组装 QuotaInfo 时漏填 ModelPrice（上游同样），
// 一直按 0 扣费。现在扣费 = 按次单价 × 每元额度 × 分组倍率（取整），billing_breakdown 合计与之一致。
func TestAudioAndRealtimePerCallChargeModelPrice(t *testing.T) {
	truncate(t)
	seedUser(t, 41, 10_000_000)
	qpu := common.GetQuotaPerUnit()
	newInfo := func() *relaycommon.RelayInfo {
		return &relaycommon.RelayInfo{
			UserId:          41,
			OriginModelName: "per-call-audio",
			PriceData:       types.PriceData{ModelPrice: 0.05, UsePrice: true, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 0.8}},
			StartTime:       time.Now(),
			ChannelMeta:     &relaycommon.ChannelMeta{ChannelId: 5},
		}
	}
	want := int(0.05 * qpu * 0.8)
	check := func(name string) {
		log := getLastLog(t)
		require.Equal(t, want, log.Quota, name)
		var other billingbreakdown.Other
		require.NoError(t, json.Unmarshal([]byte(log.Other), &other))
		b := billingbreakdown.FromOther(other)
		requireBreakdownMatches(t, b, log.Quota)
		require.Equal(t, billingbreakdown.ModePerCall, b.Mode)
		require.InDelta(t, 0.05, b.ModelPrice, 1e-12)
	}

	info := newInfo()
	info.FinalPreConsumedQuota = want
	PostAudioConsumeQuota(breakdownTestContext(), info, &dto.Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15}, "")
	check("audio")

	info = newInfo()
	info.FinalPreConsumedQuota = want
	PostWssConsumeQuota(breakdownTestContext(), info, info.OriginModelName, &dto.RealtimeUsage{InputTokens: 10, OutputTokens: 5, TotalTokens: 15}, "")
	check("realtime")
}
