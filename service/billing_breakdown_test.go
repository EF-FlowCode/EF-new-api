package service

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/internal/drainpool"
	"eflow.local/new-api/model"
	"eflow.local/new-api/pkg/billingbreakdown"
	"eflow.local/new-api/pkg/billingexpr"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// eflow: 各结算路径写进 other.billing_breakdown 的计费明细，合计必须等于实际扣费额度。

func breakdownTestContext() *gin.Context {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
	return ctx
}

func requireBreakdownMatches(t *testing.T, b *billingbreakdown.Breakdown, quota int) {
	t.Helper()
	require.NotNil(t, b)
	require.Equal(t, billingbreakdown.Version, b.V)
	require.Equal(t, quota, b.Quota)
	require.Truef(t, b.Consistent(quota), "breakdown total %v × %v = %d, charged %d (%s)", b.Total, b.QuotaPerUnit, b.RecomputedQuota(), quota, b.TextZh())
	require.NotEmpty(t, b.TextZh())
}

func TestTextRatioBreakdownMatchesChargedQuota(t *testing.T) {
	ctx := breakdownTestContext()
	ctx.Set("image_generation_call", true)
	ctx.Set("image_generation_call_quality", "low")
	ctx.Set("image_generation_call_size", "1024x1024")
	priceData := types.PriceData{
		ModelRatio:         1.25,
		CompletionRatio:    8,
		CacheRatio:         0.1,
		CacheCreationRatio: 1.25,
		ImageRatio:         2,
		GroupRatioInfo:     types.GroupRatioInfo{GroupRatio: 0.7, GroupSpecialRatio: 0.7, HasSpecialRatio: true},
	}
	priceData.AddOtherRatio("n", 2)
	relayInfo := &relaycommon.RelayInfo{
		OriginModelName: "gpt-5.5",
		PriceData:       priceData,
		StartTime:       time.Now(),
		ResponsesUsageInfo: &relaycommon.ResponsesUsageInfo{BuiltInTools: map[string]*relaycommon.BuildInToolInfo{
			dto.BuildInToolWebSearchPreview: {CallCount: 3},
			dto.BuildInToolFileSearch:       {CallCount: 2},
		}},
	}
	usage := &dto.Usage{
		PromptTokens:     12000,
		CompletionTokens: 345,
		PromptTokensDetails: dto.InputTokenDetails{
			CachedTokens:         4000,
			CachedCreationTokens: 1500,
			ImageTokens:          800,
		},
	}
	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)
	b := summary.Breakdown
	requireBreakdownMatches(t, b, summary.Quota)
	require.Equal(t, billingbreakdown.ModeRatio, b.Mode)
	require.True(t, b.UserGroupRatio)
	require.Len(t, b.Post, 1)
	keys := []string{}
	for _, it := range b.Items {
		keys = append(keys, it.Key)
	}
	require.Equal(t, []string{"p", "c", "cr", "cc", "img"}, keys)
	require.Equal(t, float64(12000-4000-1500-800), b.Items[0].Qty)
	require.InDelta(t, 2.5, b.Items[0].Price, 1e-12) // 模型倍率 1.25 → 每百万 2.5 元
	require.Len(t, b.Extras, 3)
	require.Len(t, b.Normalizations, 1)
}

func TestTextClaudeSplitCacheBreakdownMatchesChargedQuota(t *testing.T) {
	ctx := breakdownTestContext()
	relayInfo := &relaycommon.RelayInfo{
		RelayFormat:             types.RelayFormatClaude,
		FinalRequestRelayFormat: types.RelayFormatClaude,
		OriginModelName:         "claude-sonnet-4.6",
		PriceData: types.PriceData{
			ModelRatio: 1.5, CompletionRatio: 5, CacheRatio: 0.1,
			CacheCreationRatio: 1.25, CacheCreation5mRatio: 1.25, CacheCreation1hRatio: 2,
			GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 0.3},
		},
		StartTime: time.Now(),
	}
	usage := &dto.Usage{
		PromptTokens: 7, CompletionTokens: 513,
		PromptTokensDetails:         dto.InputTokenDetails{CachedTokens: 64000, CachedCreationTokens: 3000},
		ClaudeCacheCreation5mTokens: 1000, ClaudeCacheCreation1hTokens: 1500,
	}
	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)
	requireBreakdownMatches(t, summary.Breakdown, summary.Quota)
	require.Empty(t, summary.Breakdown.Normalizations)
}

func TestTextPerCallBreakdownMatchesChargedQuota(t *testing.T) {
	ctx := breakdownTestContext()
	priceData := types.PriceData{ModelPrice: 0.12, UsePrice: true, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 0.8}}
	priceData.AddOtherRatio("n", 3)
	relayInfo := &relaycommon.RelayInfo{OriginModelName: "dall-e-3", PriceData: priceData, StartTime: time.Now()}
	summary := calculateTextQuotaSummary(ctx, relayInfo, &dto.Usage{PromptTokens: 1, TotalTokens: 1})
	requireBreakdownMatches(t, summary.Breakdown, summary.Quota)
	require.Equal(t, billingbreakdown.ModePerCall, summary.Breakdown.Mode)
	require.Equal(t, 144000, summary.Quota)
}

func TestImageSettlementWalletAndBreakdown(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		requested, returned, billed int
	}{
		{"fewer", 4, 2, 2}, {"extra", 2, 3, 2}, {"empty", 2, 0, 0}, {"unchanged", 2, 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncate(t)
			require.NoError(t, model.DB.AutoMigrate(&model.QuotaData{}))
			id := 460
			seedUser(t, id, 1000000)
			seedChannel(t, id)
			ctx := breakdownTestContext()
			ctx.Request.URL.Path = "/v1/images/generations"
			info := &relaycommon.RelayInfo{
				UserId: id, IsPlayground: true, ForcePreConsume: true,
				OriginModelName: "image-test", StartTime: time.Now(), ChannelMeta: &relaycommon.ChannelMeta{ChannelId: id},
				PriceData: types.PriceData{ModelPrice: 0.12, ModelRatio: 1, UsePrice: true, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 0.8}, OtherRatios: map[string]float64{"n": float64(tc.requested)}},
			}
			const unit = 48000
			reserved := unit * tc.requested
			session, apiErr := NewBillingSession(ctx, info, reserved)
			require.Nil(t, apiErr)
			info.Billing = session
			require.Equal(t, 1000000-reserved, getUserQuota(t, id))
			info.ReconcileImageCount(tc.returned, true)
			PostTextConsumeQuota(ctx, info, &dto.Usage{PromptTokens: 12, TotalTokens: 12}, nil)
			require.Eventually(t, func() bool { return drainpool.Pending() == 0 }, 3*time.Second, 10*time.Millisecond)
			expected := unit * tc.billed
			require.Equal(t, 1000000-expected, getUserQuota(t, id))
			log := getLastLog(t)
			require.Equal(t, expected, log.Quota)
			var other billingbreakdown.Other
			require.NoError(t, json.Unmarshal([]byte(log.Other), &other))
			require.EqualValues(t, tc.requested, other["image_requested_count"])
			require.EqualValues(t, tc.returned, other["image_returned_count"])
			require.EqualValues(t, tc.billed, other["image_billed_count"])
			requireBreakdownMatches(t, billingbreakdown.FromOther(other), expected)
		})
	}
}

func TestTextNoUsageAndMinimumBreakdown(t *testing.T) {
	ctx := breakdownTestContext()
	relayInfo := &relaycommon.RelayInfo{
		OriginModelName: "gpt-x",
		PriceData:       types.PriceData{ModelRatio: 1, CompletionRatio: 1, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 1}},
		StartTime:       time.Now(),
	}
	summary := calculateTextQuotaSummary(ctx, relayInfo, &dto.Usage{})
	requireBreakdownMatches(t, summary.Breakdown, 0)
	require.Equal(t, billingbreakdown.AdjustNoUsage, summary.Breakdown.Adjust)

	relayInfo.PriceData.ModelRatio = 0.000001
	summary = calculateTextQuotaSummary(ctx, relayInfo, &dto.Usage{PromptTokens: 1, TotalTokens: 1})
	require.Equal(t, 1, summary.Quota)
	requireBreakdownMatches(t, summary.Breakdown, 1)
	require.Equal(t, billingbreakdown.AdjustMinOne, summary.Breakdown.Adjust)
}

func tieredRelayInfo(expr string, group float64) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		OriginModelName: "gpt-5.5",
		PriceData:       types.PriceData{GroupRatioInfo: types.GroupRatioInfo{GroupRatio: group}},
		TieredBillingSnapshot: &billingexpr.BillingSnapshot{
			BillingMode:  "tiered_expr",
			ExprString:   expr,
			ExprHash:     billingexpr.ExprHashString(expr),
			GroupRatio:   group,
			QuotaPerUnit: common.GetQuotaPerUnit(),
		},
		StartTime: time.Now(),
	}
}

func TestTieredBreakdownMatchesChargedQuota(t *testing.T) {
	usage := &dto.Usage{
		PromptTokens: 300000, CompletionTokens: 1234,
		PromptTokensDetails: dto.InputTokenDetails{CachedTokens: 120000, CachedCreationTokens: 5000},
	}
	for _, tc := range []struct {
		name, expr  string
		headers     map[string]string
		wantItems   int
		wantFactor  string
		wantSummary string
	}{
		{name: "multi tier v1", expr: `len <= 200000 ? tier("standard", p * 3 + c * 15 + cr * 0.3 + cc * 3.75) : tier("long_context", p * 6 + c * 22.5 + cr * 0.6 + cc * 7.5)`, wantItems: 4},
		{name: "v2 per-million wrapper", expr: "v2:(tier(\"base\", p * 1.25 + c * 10 + cr * 0.125)\n) / 1000000", wantItems: 3},
		{name: "v2 amount coefficients", expr: `v2:tier("base", p * 0.00000125 + 0.00001 * c)`, wantItems: 2},
		{name: "request rule multiplier", expr: "v2:((tier(\"base\", p * 2 + c * 8)) * (header(\"x-fast\") != \"\" ? 3 : 1)\n) / 1000000", headers: map[string]string{"x-fast": "1"}, wantItems: 2, wantFactor: "rule"},
		{name: "non linear tier keeps the tier amount", expr: `tier("base", max(p, 100) * 2 + c * 8)`, wantItems: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			relayInfo := tieredRelayInfo(tc.expr, 0.6)
			if tc.headers != nil {
				relayInfo.BillingRequestInput = &billingexpr.RequestInput{Headers: tc.headers}
			}
			used := billingexpr.UsedVars(tc.expr)
			params, norms := BuildTieredTokenParamsWithNormalization(usage, false, used)
			ok, quota, res := TryTieredSettle(relayInfo, params)
			require.True(t, ok)
			require.NotNil(t, res)
			b := tieredBreakdown(relayInfo.TieredBillingSnapshot, relayInfo.OriginModelName, params, norms, res, nil, time.Now().Unix())
			require.NotNil(t, b)
			b.Finish(quota, common.GetQuotaPerUnit())
			requireBreakdownMatches(t, b, quota)
			require.Len(t, b.Items, tc.wantItems)
			if tc.wantFactor != "" {
				require.Len(t, b.Multipliers, 1)
				require.Equal(t, tc.wantFactor, b.Multipliers[0].Key)
				require.InDelta(t, 3, b.Multipliers[0].Value, 1e-9)
			}
		})
	}
}

func TestTieredBreakdownWithToolSurchargeMatchesComposedQuota(t *testing.T) {
	ctx := breakdownTestContext()
	expr := `tier("base", p * 2 + c * 8)`
	relayInfo := tieredRelayInfo(expr, 1)
	relayInfo.PriceData.ModelRatio = 1
	relayInfo.ResponsesUsageInfo = &relaycommon.ResponsesUsageInfo{BuiltInTools: map[string]*relaycommon.BuildInToolInfo{
		dto.BuildInToolFileSearch: {CallCount: 2},
	}}
	usage := &dto.Usage{PromptTokens: 1000, CompletionTokens: 50, TotalTokens: 1050}
	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)
	params, norms := BuildTieredTokenParamsWithNormalization(usage, false, billingexpr.UsedVars(expr))
	ok, tieredQuota, res := TryTieredSettle(relayInfo, params)
	require.True(t, ok)
	quota := composeTieredTextQuota(relayInfo, summary, tieredQuota, res)
	b := tieredBreakdown(relayInfo.TieredBillingSnapshot, relayInfo.OriginModelName, params, norms, res, summary.ToolCallItems, time.Now().Unix())
	b.Finish(quota, common.GetQuotaPerUnit())
	requireBreakdownMatches(t, b, quota)
	require.Len(t, b.Extras, 1)
}

func TestAudioBreakdownMatchesChargedQuota(t *testing.T) {
	for _, info := range []QuotaInfo{
		{InputDetails: TokenDetails{TextTokens: 100, AudioTokens: 2000, VideoTokens: 30}, OutputDetails: TokenDetails{TextTokens: 50, AudioTokens: 700}, ModelName: "gpt-4o-audio-preview", ModelRatio: 1.25, GroupRatio: 0.5},
		{ModelName: "x", UsePrice: true, ModelPrice: 0.3, GroupRatio: 0.9},
	} {
		quota, b := calculateAudioQuotaWithBreakdown(info)
		requireBreakdownMatches(t, b, quota)
	}
}

func TestTaskSubmitBreakdownUsesQuotaInputs(t *testing.T) {
	info := &relaycommon.RelayInfo{PriceData: types.PriceData{
		ModelPrice: 0.5, UsePrice: true, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 0.8},
		TaskBaseQuota: 200000, TaskBaseQuotaSet: true, TaskQuotaRatios: map[string]float64{"seconds": 5, "resolution": 1.5},
	}}
	quota, err := TaskPluginQuota(200000, info.PriceData.TaskQuotaRatios)
	require.NoError(t, err)
	b := taskSubmitBreakdown(info, quota)
	requireBreakdownMatches(t, b, quota)
	require.Len(t, b.Post, 2)
	require.Empty(t, b.Flags)

	// 普通按次任务：单价 × 分组倍率 × 参数倍率。
	legacy := &relaycommon.RelayInfo{PriceData: types.PriceData{ModelPrice: 0.2, UsePrice: true, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 1}, OtherRatios: map[string]float64{"seconds": 4}}}
	b = taskSubmitBreakdown(legacy, 400000)
	requireBreakdownMatches(t, b, 400000)
	require.Empty(t, b.Flags)

	// 对不上时不硬凑，只记实际扣费并标注没有逐项明细。
	b = taskSubmitBreakdown(legacy, 123456)
	requireBreakdownMatches(t, b, 123456)
	require.Contains(t, b.Flags, billingbreakdown.FlagUnitemized)
}

func TestSettleAndRefundBreakdowns(t *testing.T) {
	qpu := common.GetQuotaPerUnit()
	b := billingbreakdown.NewTaskSettle(400, 1000, 600, 0.5, qpu)
	requireBreakdownMatches(t, b, 600)
	require.Contains(t, b.TextZh(), "差额")
	b = billingbreakdown.NewRefund(12345, qpu)
	requireBreakdownMatches(t, b, 12345)
}

func TestChannelAffinitySessionOnlyKeepsFingerprint(t *testing.T) {
	ctx := breakdownTestContext()
	ctx.Set(ginKeyChannelAffinityLogInfo, map[string]any{
		"rule_name": "codex cli trace", "using_group": "vip", "key_source": "gjson", "key_path": "prompt_cache_key",
		"key_key": "", "key_hint": "abcd...wxyz", "key_fp": "1a2b3c4d", "override_template": map[string]any{"x": 1}, "channel_id": 69,
	})
	session := channelAffinitySession(ctx)
	require.Equal(t, &billingbreakdown.Session{Fingerprint: "1a2b3c4d", Source: "prompt_cache_key"}, session)
	raw, err := json.Marshal(session)
	require.NoError(t, err)
	for _, secret := range []string{"codex", "vip", "abcd", "wxyz", "69", "override"} {
		require.NotContains(t, string(raw), secret)
	}
}

// 端到端：普通 relay 结算写出的消费日志带 billing_breakdown，合计等于日志额度，且不含上游信息。
func TestPostTextConsumeQuotaWritesBreakdown(t *testing.T) {
	truncate(t)
	seedUser(t, 31, 10_000_000)
	ctx := breakdownTestContext()
	ctx.Set(ginKeyChannelAffinityLogInfo, map[string]any{"rule_name": "secret-rule", "key_source": "gjson", "key_path": "metadata.user_id", "key_fp": "deadbeef"})
	relayInfo := &relaycommon.RelayInfo{
		UserId:          31,
		OriginModelName: "gpt-5.5",
		PriceData:       types.PriceData{ModelRatio: 1.25, CompletionRatio: 8, CacheRatio: 0.1, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 0.5}},
		StartTime:       time.Now(),
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelId: 777, UpstreamModelName: "upstream-secret-model", IsModelMapped: true},
	}
	usage := &dto.Usage{PromptTokens: 5000, CompletionTokens: 200, TotalTokens: 5200, PromptTokensDetails: dto.InputTokenDetails{CachedTokens: 3000}}
	expected := calculateTextQuotaSummary(breakdownTestContext(), relayInfo, usage).Quota
	relayInfo.FinalPreConsumedQuota = expected
	PostTextConsumeQuota(ctx, relayInfo, usage, nil)

	log := getLastLog(t)
	require.Equal(t, expected, log.Quota)
	var other billingbreakdown.Other
	require.NoError(t, json.Unmarshal([]byte(log.Other), &other))
	b := billingbreakdown.FromOther(other)
	requireBreakdownMatches(t, b, log.Quota)
	require.Equal(t, "deadbeef", b.Session.Fingerprint)
	require.Equal(t, "metadata.user_id", b.Session.Source, "a well-known client session field is kept as a source code")
	raw, err := json.Marshal(other[billingbreakdown.OtherKey])
	require.NoError(t, err)
	for _, secret := range []string{"777", "upstream-secret-model", "secret-rule", "channel"} {
		require.NotContains(t, string(raw), secret)
	}
	_ = model.LogTypeConsume
}
