package helper

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/pkg/billingexpr"
	relaycommon "eflow.local/new-api/relay/common"
	relayconstant "eflow.local/new-api/relay/constant"
	"eflow.local/new-api/setting/config"
	"eflow.local/new-api/setting/ratio_setting"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func setPreConsumeDefaultOutputTokens(t *testing.T, tokens int) {
	t.Helper()
	old := constant.PreConsumeDefaultOutputTokens
	constant.PreConsumeDefaultOutputTokens = tokens
	t.Cleanup(func() { constant.PreConsumeDefaultOutputTokens = old })
}

// Ratio billing: model ratio 2, group ratio 1, 1000 prompt tokens.
//   - floor (the amount before this feature): 1000 * 2 = 2000
//   - with the 2048 default output tokens: (1000 + 2048) * 2 = 6096
//   - with max_tokens = 300: (1000 + 300) * 2 = 2600, no default on top
func TestModelPriceHelperRatioDefaultOutputTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	savedRatios := ratio_setting.ModelRatio2JSONString()
	savedPrices := ratio_setting.ModelPrice2JSONString()
	savedGroups := ratio_setting.GroupRatio2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(savedRatios))
		require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(savedPrices))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(savedGroups))
	})
	require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{"default-output-ratio":2,"default-output-huge":2000000}`))
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"default-output-price":0.04}`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"free":0}`))
	require.LessOrEqual(t, common.GetUserQuotaSettings().PreConsumedQuota, 1000, "the prompt must decide the token base")

	const (
		floor      = 2000
		withOutput = 6096
	)
	tests := []struct {
		name          string
		format        types.RelayFormat
		mode          int
		request       dto.Request
		maxTokens     int
		defaultTokens int
		channelTest   bool
		wantQuota     int
		wantFloor     int
	}{
		{name: "chat completions without max_tokens", format: types.RelayFormatOpenAI, mode: relayconstant.RelayModeChatCompletions, defaultTokens: 2048, wantQuota: withOutput, wantFloor: floor},
		{name: "completions without max_tokens", format: types.RelayFormatOpenAI, mode: relayconstant.RelayModeCompletions, defaultTokens: 2048, wantQuota: withOutput, wantFloor: floor},
		{name: "responses without max_output_tokens", format: types.RelayFormatOpenAIResponses, mode: relayconstant.RelayModeResponses, defaultTokens: 2048, wantQuota: withOutput, wantFloor: floor},
		{name: "responses compact", format: types.RelayFormatOpenAIResponsesCompaction, mode: relayconstant.RelayModeResponsesCompact, defaultTokens: 2048, wantQuota: withOutput, wantFloor: floor},
		{name: "claude messages without max_tokens", format: types.RelayFormatClaude, defaultTokens: 2048, wantQuota: withOutput, wantFloor: floor},
		{name: "gemini generateContent without maxOutputTokens", format: types.RelayFormatGemini, mode: relayconstant.RelayModeGemini, request: &dto.GeminiChatRequest{}, defaultTokens: 2048, wantQuota: withOutput, wantFloor: floor},
		{name: "another default value", format: types.RelayFormatOpenAI, mode: relayconstant.RelayModeChatCompletions, defaultTokens: 100, wantQuota: 2200, wantFloor: floor},

		{name: "max_tokens replaces the default", format: types.RelayFormatOpenAI, mode: relayconstant.RelayModeChatCompletions, maxTokens: 300, defaultTokens: 2048, wantQuota: 2600, wantFloor: 2600},
		{name: "max_tokens above the default", format: types.RelayFormatClaude, maxTokens: 8000, defaultTokens: 2048, wantQuota: 18000, wantFloor: 18000},
		{name: "default off", format: types.RelayFormatOpenAI, mode: relayconstant.RelayModeChatCompletions, defaultTokens: 0, wantQuota: floor, wantFloor: floor},
		{name: "negative default is off", format: types.RelayFormatOpenAI, mode: relayconstant.RelayModeChatCompletions, defaultTokens: -1, wantQuota: floor, wantFloor: floor},

		{name: "moderations", format: types.RelayFormatOpenAI, mode: relayconstant.RelayModeModerations, defaultTokens: 2048, wantQuota: floor, wantFloor: floor},
		{name: "embeddings", format: types.RelayFormatEmbedding, mode: relayconstant.RelayModeEmbeddings, defaultTokens: 2048, wantQuota: floor, wantFloor: floor},
		{name: "rerank", format: types.RelayFormatRerank, mode: relayconstant.RelayModeRerank, defaultTokens: 2048, wantQuota: floor, wantFloor: floor},
		{name: "audio", format: types.RelayFormatOpenAIAudio, mode: relayconstant.RelayModeAudioSpeech, defaultTokens: 2048, wantQuota: floor, wantFloor: floor},
		{name: "image", format: types.RelayFormatOpenAIImage, mode: relayconstant.RelayModeImagesGenerations, defaultTokens: 2048, wantQuota: floor, wantFloor: floor},
		{name: "realtime", format: types.RelayFormatOpenAIRealtime, mode: relayconstant.RelayModeRealtime, defaultTokens: 2048, wantQuota: floor, wantFloor: floor},
		{name: "gemini embedContent", format: types.RelayFormatGemini, mode: relayconstant.RelayModeGemini, request: &dto.GeminiEmbeddingRequest{}, defaultTokens: 2048, wantQuota: floor, wantFloor: floor},
		{name: "gemini engines embeddings", format: types.RelayFormatGemini, mode: relayconstant.RelayModeEmbeddings, request: &dto.GeminiChatRequest{}, defaultTokens: 2048, wantQuota: floor, wantFloor: floor},
		{name: "channel test", format: types.RelayFormatOpenAI, mode: relayconstant.RelayModeChatCompletions, channelTest: true, defaultTokens: 2048, wantQuota: floor, wantFloor: floor},
		{name: "no relay format", defaultTokens: 2048, wantQuota: floor, wantFloor: floor},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setPreConsumeDefaultOutputTokens(t, tt.defaultTokens)
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			info := &relaycommon.RelayInfo{
				OriginModelName: "default-output-ratio",
				UserGroup:       "default",
				UsingGroup:      "default",
				RelayFormat:     tt.format,
				RelayMode:       tt.mode,
				Request:         tt.request,
				IsChannelTest:   tt.channelTest,
			}

			priceData, err := ModelPriceHelper(ctx, info, 1000, &types.TokenCountMeta{MaxTokens: tt.maxTokens})

			require.NoError(t, err)
			require.Equal(t, tt.wantQuota, priceData.QuotaToPreConsume)
			require.Equal(t, tt.wantFloor, priceData.QuotaToPreConsumeFloor)
			require.Equal(t, priceData, info.PriceData)
			require.False(t, priceData.FreeModel)
		})
	}

	chat := func(model, group string) (types.PriceData, error) {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		info := &relaycommon.RelayInfo{
			OriginModelName: model,
			UserGroup:       group,
			UsingGroup:      group,
			RelayFormat:     types.RelayFormatOpenAI,
			RelayMode:       relayconstant.RelayModeChatCompletions,
		}
		return ModelPriceHelper(ctx, info, 1000, &types.TokenCountMeta{})
	}

	t.Run("per-call priced model has no output estimate", func(t *testing.T) {
		setPreConsumeDefaultOutputTokens(t, 2048)
		priceData, err := chat("default-output-price", "default")
		require.NoError(t, err)
		require.True(t, priceData.UsePrice)
		want := int(0.04 * common.GetQuotaPerUnit())
		require.Equal(t, want, priceData.QuotaToPreConsume)
		require.Equal(t, want, priceData.QuotaToPreConsumeFloor)
	})

	t.Run("free group reserves nothing", func(t *testing.T) {
		setPreConsumeDefaultOutputTokens(t, 2048)
		priceData, err := chat("default-output-ratio", "free")
		require.NoError(t, err)
		require.Zero(t, priceData.QuotaToPreConsume)
		require.Zero(t, priceData.QuotaToPreConsumeFloor)
	})

	t.Run("an estimate that overflows falls back to the floor", func(t *testing.T) {
		setPreConsumeDefaultOutputTokens(t, 2048)
		// 1000 * 2,000,000 fits the quota range; (1000 + 2048) * 2,000,000 does not.
		priceData, err := chat("default-output-huge", "default")
		require.NoError(t, err, "the estimate must not reject a request the floor accepts")
		require.Equal(t, 2_000_000_000, priceData.QuotaToPreConsume)
		require.Equal(t, 2_000_000_000, priceData.QuotaToPreConsumeFloor)
	})
}

// Expression billing with tier("base", p * 2 + c * 10), group ratio 1 and 1000
// prompt tokens (legacy expressions are priced per million tokens at 500,000
// quota per unit):
//   - floor, c = 0:        (1000*2) / 1e6 * 5e5              = 1000
//   - default, c = 2048:   (1000*2 + 2048*10) / 1e6 * 5e5    = 11240
//   - max_tokens, c = 100: (1000*2 + 100*10) / 1e6 * 5e5     = 1500
func TestModelPriceHelperTieredDefaultOutputTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	saved := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error { saved[key] = value; return nil }))
	savedGroups := ratio_setting.GroupRatio2JSONString()
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(saved))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(savedGroups))
	})
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode": `{"tiered-output":"tiered_expr","tiered-input-only":"tiered_expr","flat-output":"flat_price"}`,
		"billing_setting.billing_expr": `{"tiered-output":"tier(\"base\", p * 2 + c * 10)","tiered-input-only":"tier(\"base\", p * 2)","flat-output":"tier(\"default\", p * 3 + c * 15)"}`,
	}))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"double":2,"free":0}`))
	require.Equal(t, 500000.0, common.GetQuotaPerUnit())

	price := func(t *testing.T, model, group string, format types.RelayFormat, mode int, maxTokens int) (types.PriceData, *billingexpr.BillingSnapshot) {
		t.Helper()
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		ctx.Set("group", group)
		info := &relaycommon.RelayInfo{
			OriginModelName:     model,
			UserGroup:           group,
			UsingGroup:          group,
			RelayFormat:         format,
			RelayMode:           mode,
			BillingRequestInput: &billingexpr.RequestInput{Body: []byte(`{}`)},
		}
		priceData, err := ModelPriceHelper(ctx, info, 1000, &types.TokenCountMeta{MaxTokens: maxTokens})
		require.NoError(t, err)
		require.Equal(t, priceData, info.PriceData)
		require.NotNil(t, info.TieredBillingSnapshot)
		return priceData, info.TieredBillingSnapshot
	}
	chat, chatMode := types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions

	t.Run("without max_tokens the target carries the default output", func(t *testing.T) {
		setPreConsumeDefaultOutputTokens(t, 2048)
		priceData, snap := price(t, "tiered-output", "default", chat, chatMode, 0)
		require.Equal(t, 11240, priceData.QuotaToPreConsume)
		require.Equal(t, 1000, priceData.QuotaToPreConsumeFloor)
		// The snapshot estimate keeps its meaning; the target sits beside it.
		require.Zero(t, snap.EstimatedCompletionTokens)
		require.Equal(t, 1000.0, snap.EstimatedQuotaBeforeGroup)
		require.Equal(t, 1000, snap.EstimatedQuotaAfterGroup)
		require.Equal(t, 11240.0, snap.ReserveQuotaBeforeGroup)
		require.Equal(t, 11240, snap.ReserveQuotaAfterGroup)
	})

	t.Run("group ratio applies to both amounts", func(t *testing.T) {
		setPreConsumeDefaultOutputTokens(t, 2048)
		priceData, snap := price(t, "tiered-output", "double", chat, chatMode, 0)
		require.Equal(t, 22480, priceData.QuotaToPreConsume)
		require.Equal(t, 2000, priceData.QuotaToPreConsumeFloor)
		require.Equal(t, 2000, snap.EstimatedQuotaAfterGroup)
		require.Equal(t, 11240.0, snap.ReserveQuotaBeforeGroup)
		require.Equal(t, 22480, snap.ReserveQuotaAfterGroup)
	})

	t.Run("flat price expression", func(t *testing.T) {
		setPreConsumeDefaultOutputTokens(t, 2048)
		priceData, snap := price(t, "flat-output", "default", types.RelayFormatClaude, 0, 0)
		// (1000*3 + 2048*15) / 1e6 * 5e5 = 16860; floor (1000*3) / 1e6 * 5e5 = 1500.
		require.Equal(t, 16860, priceData.QuotaToPreConsume)
		require.Equal(t, 1500, priceData.QuotaToPreConsumeFloor)
		require.Equal(t, 1500, snap.EstimatedQuotaAfterGroup)
	})

	t.Run("max_tokens replaces the default", func(t *testing.T) {
		setPreConsumeDefaultOutputTokens(t, 2048)
		priceData, snap := price(t, "tiered-output", "default", chat, chatMode, 100)
		require.Equal(t, 1500, priceData.QuotaToPreConsume)
		require.Equal(t, 1500, priceData.QuotaToPreConsumeFloor)
		require.Equal(t, 100, snap.EstimatedCompletionTokens)
		require.Equal(t, 1500, snap.EstimatedQuotaAfterGroup)
		require.Zero(t, snap.ReserveQuotaBeforeGroup)
		require.Zero(t, snap.ReserveQuotaAfterGroup)
	})

	t.Run("default off", func(t *testing.T) {
		setPreConsumeDefaultOutputTokens(t, 0)
		priceData, snap := price(t, "tiered-output", "default", chat, chatMode, 0)
		require.Equal(t, 1000, priceData.QuotaToPreConsume)
		require.Equal(t, 1000, priceData.QuotaToPreConsumeFloor)
		require.Zero(t, snap.EstimatedCompletionTokens)
		require.Equal(t, 1000, snap.EstimatedQuotaAfterGroup)
		require.Zero(t, snap.ReserveQuotaBeforeGroup)
		require.Zero(t, snap.ReserveQuotaAfterGroup)
	})

	t.Run("request types without token output", func(t *testing.T) {
		setPreConsumeDefaultOutputTokens(t, 2048)
		for _, tc := range []struct {
			format types.RelayFormat
			mode   int
		}{
			{types.RelayFormatEmbedding, relayconstant.RelayModeEmbeddings},
			{types.RelayFormatRerank, relayconstant.RelayModeRerank},
			{types.RelayFormatOpenAIAudio, relayconstant.RelayModeAudioTranscription},
			{types.RelayFormatOpenAIImage, relayconstant.RelayModeImagesGenerations},
			{types.RelayFormatOpenAIRealtime, relayconstant.RelayModeRealtime},
			{types.RelayFormatOpenAI, relayconstant.RelayModeModerations},
		} {
			priceData, snap := price(t, "tiered-output", "default", tc.format, tc.mode, 0)
			require.Equal(t, 1000, priceData.QuotaToPreConsume, "%s", tc.format)
			require.Equal(t, 1000, priceData.QuotaToPreConsumeFloor, "%s", tc.format)
			require.Zero(t, snap.ReserveQuotaAfterGroup, "%s", tc.format)
		}
	})

	t.Run("expression that does not price output", func(t *testing.T) {
		setPreConsumeDefaultOutputTokens(t, 2048)
		priceData, snap := price(t, "tiered-input-only", "default", chat, chatMode, 0)
		require.Equal(t, 1000, priceData.QuotaToPreConsume)
		require.Equal(t, 1000, priceData.QuotaToPreConsumeFloor)
		require.Zero(t, snap.ReserveQuotaBeforeGroup)
		require.Zero(t, snap.ReserveQuotaAfterGroup)
	})

	t.Run("free group reserves nothing but keeps the target for a paid retry", func(t *testing.T) {
		setPreConsumeDefaultOutputTokens(t, 2048)
		priceData, snap := price(t, "tiered-output", "free", chat, chatMode, 0)
		require.Zero(t, priceData.QuotaToPreConsume)
		require.Zero(t, priceData.QuotaToPreConsumeFloor)
		require.Zero(t, snap.EstimatedQuotaAfterGroup)
		require.Zero(t, snap.ReserveQuotaAfterGroup)
		require.Equal(t, 11240.0, snap.ReserveQuotaBeforeGroup)
	})
}
