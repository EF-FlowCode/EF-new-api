package relayconvert

import (
	"testing"

	"eflow.local/new-api/relaykit/dto"
	"eflow.local/new-api/relaykit/relayconvert/convmeta"
	"eflow.local/new-api/relaykit/relayconvert/reasoning"
	"eflow.local/new-api/relaykit/types"
	"github.com/stretchr/testify/require"
)

// 原生 thinkingLevel 按来源 Gemini 模型改写成它支持的取值（移植上游 8a11b4305 的口径，不再本地报错），
// 只体现在转换出的 OpenAI 请求里；客户端的原请求不改写（e827f34aa）。未知取值仍然报错。
func TestGeminiLevelConversionUsesSourceModel(t *testing.T) {
	for _, tc := range []struct {
		model, level, want, wantError string
	}{
		{"gemini-3.7-flash", " MeDiUm ", "medium", ""},
		{"gemini-3.7-flash", "MINIMAL", "minimal", ""},
		{"gemini-3.7-flash", "low", "low", ""},
		{"gemini-3.7-flash", "HIGH", "high", ""},
		{"gemini-3.7-flash", "ULTRA", "", "unsupported reasoning effort"},
		{"gemini-3-pro-preview", "MEDIUM", "high", ""},
		{"gemini-3-pro-preview", "LOW", "low", ""},
		{"gemini-3.1-pro-preview", "MINIMAL", "low", ""},
		{"gemini-pro-latest", "MEDIUM", "medium", ""},
		{"gemini-3.1-flash-image-preview", "LOW", "minimal", ""},
		{"gemini-3.1-flash-image-preview", "MINIMAL", "minimal", ""},
		{"gemini-3-pro-image-preview", "HIGH", "", ""},
		{"gemini-2.5-pro", "HIGH", "high", ""},
		{"gemini-2.5-flash-preview-tts", "HIGH", "", ""},
		{"gemini-4-argon", "MAX", "high", ""},
		{"gemini-4-hydrogen", "max", "xhigh", ""},
		{"custom-gemini", "MEDIUM", "medium", ""},
		{"gemini-3.7-flash", " ", "", "unsupported reasoning effort"},
	} {
		t.Run(tc.model+"/"+tc.level, func(t *testing.T) {
			info := &convmeta.Values{OriginModelName: tc.model, UpstreamModelName: "gpt-target", ChannelMetaAttached: true, ReasoningEffort: "existing"}
			req := &dto.GeminiChatRequest{GenerationConfig: dto.GeminiChatGenerationConfig{ThinkingConfig: &dto.GeminiThinkingConfig{ThinkingLevel: tc.level}}}
			out, err := GeminiGenerateContentRequestToOpenAIChat(req, info)
			require.Equal(t, tc.level, req.GenerationConfig.ThinkingConfig.ThinkingLevel)
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				require.Nil(t, out)
				require.Equal(t, "existing", info.ReasoningEffort)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "gpt-target", out.Model)
			require.Equal(t, tc.want, out.ReasoningEffort)
			if tc.want != "" {
				require.Equal(t, tc.want, info.ReasoningEffort)
			}
		})
	}
}

func TestGeminiLevelConversionBoundaries(t *testing.T) {
	budget := 1000
	req := &dto.GeminiChatRequest{GenerationConfig: dto.GeminiChatGenerationConfig{ThinkingConfig: &dto.GeminiThinkingConfig{ThinkingLevel: "HIGH", ThinkingBudget: &budget}}}
	_, err := GeminiGenerateContentRequestToOpenAIChat(req, nil)
	require.ErrorContains(t, err, "cannot both be set")
	req.GenerationConfig.ThinkingConfig.ThinkingBudget = nil
	out, err := GeminiGenerateContentRequestToOpenAIChat(req, nil)
	require.NoError(t, err)
	require.Equal(t, "high", out.ReasoningEffort)
	var nilInfo *convmeta.Values
	out, err = GeminiGenerateContentRequestToOpenAIChat(req, nilInfo)
	require.NoError(t, err)
	require.Equal(t, "high", out.ReasoningEffort)

	info := &convmeta.Values{OriginModelName: "gemini-3.7-flash", UpstreamModelName: "gpt-target", ChannelMetaAttached: true, ConversionChain: []types.RelayFormat{types.RelayFormatGemini}}
	result, err := ConvertRequest(nil, info, types.RelayFormatOpenAIResponses, req)
	require.NoError(t, err)
	responses := result.Value.(*dto.OpenAIResponsesRequest)
	require.NotNil(t, responses.Reasoning)
	require.Equal(t, "high", responses.Reasoning.Effort)
	require.Equal(t, "HIGH", req.GenerationConfig.ThinkingConfig.ThinkingLevel)
}

func TestGeminiNativeLevelAndSuffixMetadata(t *testing.T) {
	info := &convmeta.Values{UpstreamModelName: "gemini-3.7-flash", ChannelMetaAttached: true, ReasoningConversion: &dto.ReasoningConversionState{Mode: "enabled", Effort: "medium"}}
	req := &dto.GeminiChatRequest{GenerationConfig: dto.GeminiChatGenerationConfig{ThinkingConfig: &dto.GeminiThinkingConfig{ThinkingLevel: "HIGH"}}}
	// 上游 8a11b4305：原生 HIGH 与模型名后缀 medium 冲突时以模型名为准，不再报错，记 suffix_overrode_request。
	require.NoError(t, ApplyGeminiThinkingConfigChecked(req, info))
	require.Equal(t, "medium", req.GenerationConfig.ThinkingConfig.ThinkingLevel)
	require.Equal(t, "medium", info.ReasoningEffort)
	require.Equal(t, []string{reasoning.AdjustmentSuffixOverrodeRequest}, info.ReasoningAdjustments)
	info.ReasoningAdjustments = nil
	req.GenerationConfig.ThinkingConfig.ThinkingLevel = "MEDIUM"
	require.NoError(t, ApplyGeminiThinkingConfigChecked(req, info))
	require.Equal(t, "medium", req.GenerationConfig.ThinkingConfig.ThinkingLevel, "suffix path sends the normalized native level")
	require.Equal(t, "medium", info.ReasoningEffort)
	require.NoError(t, ApplyGeminiThinkingConfigChecked(nil, info))
	require.NoError(t, ApplyGeminiThinkingConfigChecked(req, nil))
	var nilInfo *convmeta.Values
	require.NoError(t, ApplyGeminiThinkingConfigChecked(req, nilInfo))
}

// 上游 8a11b4305：原生 thinkingConfig 与通用字段（reasoning_effort 等）冲突时以原生为准，
// 不再报错，记 native_overrode_standard；只表示开启的通用字段不算冲突。
func TestGeminiNativeConfigOverridesStandardReasoningFields(t *testing.T) {
	newInfo := func() *convmeta.Values {
		return &convmeta.Values{UpstreamModelName: "gemini-3.7-flash", ChannelMetaAttached: true}
	}
	newRequest := func() *dto.GeminiChatRequest {
		return &dto.GeminiChatRequest{GenerationConfig: dto.GeminiChatGenerationConfig{ThinkingConfig: &dto.GeminiThinkingConfig{ThinkingLevel: "high"}}}
	}

	info, req := newInfo(), newRequest()
	require.NoError(t, ApplyGeminiThinkingConfigChecked(req, info, dto.GeneralOpenAIRequest{Model: "gemini-3.7-flash", ReasoningEffort: "low"}))
	require.Equal(t, "high", req.GenerationConfig.ThinkingConfig.ThinkingLevel)
	require.Equal(t, "high", info.ReasoningEffort)
	require.Equal(t, []string{reasoning.AdjustmentNativeOverrodeStandard}, info.ReasoningAdjustments)

	info, req = newInfo(), newRequest()
	require.NoError(t, ApplyGeminiThinkingConfigChecked(req, info, dto.GeneralOpenAIRequest{Model: "gemini-3.7-flash", Reasoning: []byte(`{"enabled":true}`)}))
	require.Equal(t, "high", req.GenerationConfig.ThinkingConfig.ThinkingLevel)
	require.Empty(t, info.ReasoningAdjustments, "a bare enable states no strength")

	info, req = newInfo(), newRequest()
	require.ErrorIs(t, ApplyGeminiThinkingConfigChecked(req, info, dto.GeneralOpenAIRequest{Model: "gemini-3.7-flash", ReasoningEffort: "ultra"}), reasoning.ErrUnsupportedEffort)
}
