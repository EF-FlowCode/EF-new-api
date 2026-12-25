package relayconvert

import (
	"testing"

	"eflow.local/new-api/relaykit/dto"
	"eflow.local/new-api/relaykit/relayconvert/convmeta"
	"github.com/stretchr/testify/require"
)

// gemini-helium 是思考档位模型：minimal 保留，xhigh/max 用 xhigh（参考上游 bd900c868）。
func TestGeminiHeliumReasoningEffort(t *testing.T) {
	for effort, want := range map[string]string{"none": "minimal", "minimal": "minimal", "low": "low", "medium": "medium", "high": "high", "xhigh": "xhigh", "max": "xhigh"} {
		t.Run(effort, func(t *testing.T) {
			meta := &convmeta.Values{OriginModelName: "gemini-helium", UpstreamModelName: "gemini-helium", ChannelMetaAttached: true}
			out, err := OpenAIChatRequestToGeminiGenerateContent(t.Context(), dto.GeneralOpenAIRequest{Model: "gemini-helium", ReasoningEffort: effort}, meta)
			require.NoError(t, err)
			require.NotNil(t, out.GenerationConfig.ThinkingConfig)
			require.Equal(t, want, out.GenerationConfig.ThinkingConfig.ThinkingLevel)
			require.Nil(t, out.GenerationConfig.ThinkingConfig.ThinkingBudget)
		})
	}
	budget := 100
	meta := &convmeta.Values{OriginModelName: "gemini-helium", UpstreamModelName: "gpt-target", ChannelMetaAttached: true}
	out, err := GeminiGenerateContentRequestToOpenAIChat(&dto.GeminiChatRequest{GenerationConfig: dto.GeminiChatGenerationConfig{ThinkingConfig: &dto.GeminiThinkingConfig{ThinkingBudget: &budget}}}, meta)
	require.NoError(t, err)
	require.Equal(t, "low", out.ReasoningEffort)
}
