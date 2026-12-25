package gemini

import (
	"strings"
	"testing"

	"eflow.local/new-api/dto"
	"eflow.local/new-api/internal/testconfig"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/stretchr/testify/require"
)

func TestThinkingAdaptorRecordsFinalConfig(t *testing.T) {
	for _, tc := range []struct {
		name, enabled, model, input, wantLevel, wantEffort, wantError string
		budget                                                        int
	}{
		{"native", "false", "gemini-3.7-flash", " HIGH ", " HIGH ", "high", "", 0},
		{"native unknown", "false", "gemini-3.7-flash", "ULTRA", "ULTRA", "ULTRA", "", 0},
		{"level suffix", "true", "gemini-3.7-flash-medium", "", "medium", "medium", "", 0},
		{"matching suffix", "true", "gemini-3.7-flash-medium", " MEDIUM ", "medium", "medium", "", 0},
		// 上游口径（8a11b4305）：原生 HIGH 与模型名后缀 medium 冲突时以模型名为准，不再报错。
		{"conflict uses model name", "true", "gemini-3.7-flash-medium", "HIGH", "medium", "medium", "", 0},
		{"budget suffix", "true", "gemini-2.5-flash-thinking-1024", "", "", "low", "", 1024},
		// 上游口径（8a11b4305）：不能关闭思考的模型改用最小预算，不再本地报错。
		{"cannot disable pro uses minimum budget", "true", "gemini-2.5-pro-nothinking", "", "", "low", "", 128},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testconfig.Set(t, "gemini", map[string]string{"thinking_adapter_enabled": tc.enabled})
			info := &relaycommon.RelayInfo{OriginModelName: tc.model, ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: tc.model}}
			req := &dto.GeminiChatRequest{}
			if tc.input != "" {
				req.GenerationConfig.ThinkingConfig = &dto.GeminiThinkingConfig{ThinkingLevel: tc.input}
			}
			err := ThinkingAdaptor(req, info)
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.model, info.OriginModelName)
			require.Equal(t, tc.wantLevel, req.GenerationConfig.ThinkingConfig.ThinkingLevel)
			require.Equal(t, tc.wantEffort, info.ReasoningEffort)
			if tc.budget != 0 {
				require.Equal(t, tc.budget, *req.GenerationConfig.ThinkingConfig.ThinkingBudget)
			}
			// 冲突消解的标记要同步回 RelayInfo，供日志 admin_info.reasoning_adjustments 使用。
			if strings.HasPrefix(tc.name, "conflict") {
				require.NotEmpty(t, info.ReasoningAdjustments)
			} else {
				require.Empty(t, info.ReasoningAdjustments)
			}
		})
	}
}
