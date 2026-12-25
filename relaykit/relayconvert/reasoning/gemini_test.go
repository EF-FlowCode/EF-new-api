package reasoning

import (
	"testing"

	"eflow.local/new-api/relaykit/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 跨协议（Chat / Claude / Responses → Gemini）请求按目标模型映射 thinkingLevel / thinkingBudget：
// 只映射、钳制，不在本地拒绝（移植上游 8a11b4305；eflow 没有诊断收集，所以不断言诊断码）。
func TestRenderGeminiMapsAndClampsInsteadOfRejecting(t *testing.T) {
	t.Parallel()

	budget8192 := 8192
	budget100000 := 100000
	budget100 := 100

	tests := []struct {
		name       string
		model      string
		intent     Intent
		wantNil    bool
		wantLevel  string
		wantBudget *int
		wantEffort Effort
	}{
		{name: "budget on gemini 3.1 pro becomes level", model: "gemini-3.1-pro-preview", intent: Intent{BudgetTokens: &budget8192}, wantLevel: "medium", wantEffort: EffortMedium},
		{name: "medium on gemini 3 pro moves to high", model: "gemini-3-pro-preview", intent: Intent{Mode: ModeEnabled, Effort: EffortMedium}, wantLevel: "high", wantEffort: EffortHigh},
		{name: "xhigh on gemini 3 flash moves to high", model: "gemini-3-flash-preview", intent: Intent{Mode: ModeEnabled, Effort: EffortXHigh}, wantLevel: "high", wantEffort: EffortHigh},
		{name: "xhigh on gemini 4 hydrogen is kept", model: "gemini-4-hydrogen", intent: Intent{Mode: ModeEnabled, Effort: EffortXHigh}, wantLevel: "xhigh", wantEffort: EffortXHigh},
		{name: "minimal on gemini 4 hydrogen moves to low", model: "gemini-4-hydrogen", intent: Intent{Mode: ModeEnabled, Effort: EffortMinimal}, wantLevel: "low", wantEffort: EffortLow},
		{name: "max on gemini 4 argon moves to high", model: "gemini-4-argon", intent: Intent{Mode: ModeEnabled, Effort: EffortMax}, wantLevel: "high", wantEffort: EffortHigh},
		{name: "max on gemini 4 neon moves to xhigh", model: "gemini-4-neon", intent: Intent{Mode: ModeEnabled, Effort: EffortMax}, wantLevel: "xhigh", wantEffort: EffortXHigh},
		{name: "xhigh on gemini 4 carbon moves to high", model: "gemini-4-carbon", intent: Intent{Mode: ModeEnabled, Effort: EffortXHigh}, wantLevel: "high", wantEffort: EffortHigh},
		{name: "xhigh on gemini 4 argon moves to high", model: "gemini-4-argon", intent: Intent{Mode: ModeEnabled, Effort: EffortXHigh}, wantLevel: "high", wantEffort: EffortHigh},
		{name: "budget on gemini 4 carbon becomes level", model: "gemini-4-carbon", intent: Intent{BudgetTokens: &budget8192}, wantLevel: "medium", wantEffort: EffortMedium},
		{name: "effort on gemini 2.5 flash becomes budget", model: "gemini-2.5-flash", intent: Intent{Mode: ModeEnabled, Effort: EffortHigh}, wantBudget: intPtr(24576), wantEffort: EffortHigh},
		{name: "oversized budget on gemini 2.5 flash is clamped", model: "gemini-2.5-flash", intent: Intent{BudgetTokens: &budget100000}, wantBudget: intPtr(24576), wantEffort: EffortHigh},
		{name: "native oversized budget on gemini 2.5 flash is clamped too", model: "gemini-2.5-flash", intent: Intent{BudgetTokens: &budget100000, BudgetSource: SourceNative}, wantBudget: intPtr(24576), wantEffort: EffortHigh},
		{name: "undersized budget on gemini 2.5 flash lite is raised", model: "gemini-2.5-flash-lite", intent: Intent{BudgetTokens: &budget100}, wantBudget: intPtr(512), wantEffort: EffortLow},
		{name: "nothinking on gemini 3.1 pro uses lowest level", model: "gemini-3.1-pro-preview", intent: Intent{Mode: ModeDisabled, Effort: EffortNone, Source: SourceSuffix}, wantLevel: "low", wantEffort: EffortLow},
		{name: "nothinking on gemini 4 argon uses lowest level", model: "gemini-4-argon", intent: Intent{Mode: ModeDisabled, Effort: EffortNone, Source: SourceSuffix}, wantLevel: "low", wantEffort: EffortLow},
		{name: "nothinking on gemini 2.5 pro uses minimum budget", model: "gemini-2.5-pro", intent: Intent{Mode: ModeDisabled, Effort: EffortNone, Source: SourceSuffix}, wantBudget: intPtr(128), wantEffort: EffortLow},
		{name: "nothinking on gemini 2.5 flash disables", model: "gemini-2.5-flash", intent: Intent{Mode: ModeDisabled, Effort: EffortNone, Source: SourceSuffix}, wantBudget: intPtr(0), wantEffort: EffortNone},
		{name: "unknown model gets no synthesized config", model: "gemini-2.0-flash-thinking-exp", intent: Intent{Mode: ModeEnabled, Source: SourceSuffix}, wantNil: true},
		{name: "image model drops thinking controls", model: "gemini-2.5-flash-image", intent: Intent{Mode: ModeEnabled, Source: SourceSuffix}, wantNil: true},
		{name: "gemini 3 pro image keeps include thoughts only", model: "gemini-3-pro-image-preview", intent: Intent{Mode: ModeEnabled, Effort: EffortLow, IncludeThoughts: boolPtr(true)}, wantEffort: EffortHigh},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := RenderGemini(tt.model, tt.intent, nil, 0)
			require.NoError(t, err)
			assert.Equal(t, tt.wantEffort, got.EffectiveEffort)
			if tt.wantNil {
				assert.Nil(t, got.Config)
				return
			}
			require.NotNil(t, got.Config)
			assert.Equal(t, tt.wantLevel, got.Config.ThinkingLevel)
			if tt.wantBudget == nil {
				assert.Nil(t, got.Config.ThinkingBudget)
				return
			}
			require.NotNil(t, got.Config.ThinkingBudget)
			assert.Equal(t, *tt.wantBudget, *got.Config.ThinkingBudget)
		})
	}
}

// 带思考后缀或跨协议附带的原生 thinkingConfig 改写成目标模型支持的取值后照常发出（移植上游 8a11b4305）。
// 纯原生 Gemini 请求不经过这里，原样透传。
func TestNormalizeGeminiThinkingConfigRewritesNativeConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		model        string
		config       dto.GeminiThinkingConfig
		wantErr      error
		wantNil      bool
		wantLevel    string
		wantBudget   *int
		wantThoughts *bool
		wantEffort   Effort
	}{
		{name: "budget on gemini 3.1 pro becomes level", model: "gemini-3.1-pro-preview", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(8192)}, wantLevel: "medium", wantEffort: EffortMedium},
		{name: "dynamic budget on gemini 3 becomes high", model: "gemini-3-flash-preview", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(-1)}, wantLevel: "high", wantEffort: EffortHigh},
		{name: "level on gemini 2.5 flash becomes budget", model: "gemini-2.5-flash", config: dto.GeminiThinkingConfig{ThinkingLevel: "high"}, wantBudget: intPtr(24576), wantEffort: EffortHigh},
		{name: "medium on gemini 3 pro moves to high", model: "gemini-3-pro-preview", config: dto.GeminiThinkingConfig{ThinkingLevel: "medium"}, wantLevel: "high", wantEffort: EffortHigh},
		{name: "minimal on gemini 3.1 pro moves to low", model: "gemini-3.1-pro-preview", config: dto.GeminiThinkingConfig{ThinkingLevel: "minimal"}, wantLevel: "low", wantEffort: EffortLow},
		{name: "minimal on gemini 3 pro moves to low", model: "gemini-3-pro-preview", config: dto.GeminiThinkingConfig{ThinkingLevel: "minimal"}, wantLevel: "low", wantEffort: EffortLow},
		{name: "supported level is kept", model: "gemini-3.1-pro-preview", config: dto.GeminiThinkingConfig{ThinkingLevel: "low"}, wantLevel: "low", wantEffort: EffortLow},
		{name: "uppercase high is canonicalized", model: "gemini-3.1-pro-preview", config: dto.GeminiThinkingConfig{ThinkingLevel: "HIGH"}, wantLevel: "high", wantEffort: EffortHigh},
		{name: "uppercase enum level is canonicalized", model: "gemini-3.7-flash", config: dto.GeminiThinkingConfig{ThinkingLevel: "MEDIUM"}, wantLevel: "medium", wantEffort: EffortMedium},
		{name: "mixed case level with whitespace is canonicalized", model: "gemini-3.7-flash", config: dto.GeminiThinkingConfig{ThinkingLevel: " Medium "}, wantLevel: "medium", wantEffort: EffortMedium},
		{name: "uppercase minimal on gemini 3 pro moves to low", model: "gemini-3-pro-preview", config: dto.GeminiThinkingConfig{ThinkingLevel: "MINIMAL"}, wantLevel: "low", wantEffort: EffortLow},
		{name: "xhigh on gemini 3 moves to high", model: "gemini-3.7-flash", config: dto.GeminiThinkingConfig{ThinkingLevel: "xhigh"}, wantLevel: "high", wantEffort: EffortHigh},
		{name: "none on gemini 3.1 pro uses lowest level", model: "gemini-3.1-pro-preview", config: dto.GeminiThinkingConfig{ThinkingLevel: "none"}, wantLevel: "low", wantEffort: EffortLow},
		{name: "argon keeps high", model: "gemini-4-argon", config: dto.GeminiThinkingConfig{ThinkingLevel: "high"}, wantLevel: "high", wantEffort: EffortHigh},
		{name: "argon keeps low", model: "gemini-4-argon-preview", config: dto.GeminiThinkingConfig{ThinkingLevel: "low"}, wantLevel: "low", wantEffort: EffortLow},
		{name: "minimal on gemini 4 argon moves to low", model: "gemini-4-argon", config: dto.GeminiThinkingConfig{ThinkingLevel: "minimal"}, wantLevel: "low", wantEffort: EffortLow},
		{name: "max on gemini 4 argon moves to high", model: "gemini-4-argon", config: dto.GeminiThinkingConfig{ThinkingLevel: "max"}, wantLevel: "high", wantEffort: EffortHigh},
		{name: "max on gemini 4 hydrogen moves to xhigh", model: "gemini-4-hydrogen", config: dto.GeminiThinkingConfig{ThinkingLevel: "max"}, wantLevel: "xhigh", wantEffort: EffortXHigh},
		{name: "xhigh on gemini 4 hydrogen is kept", model: "gemini-4-hydrogen", config: dto.GeminiThinkingConfig{ThinkingLevel: "xhigh"}, wantLevel: "xhigh", wantEffort: EffortXHigh},
		{name: "budget on gemini 4 family becomes level", model: "gemini-4-carbon", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(1024)}, wantLevel: "low", wantEffort: EffortLow},
		{name: "zero budget on gemini 4 family uses lowest level", model: "gemini-4-carbon", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(0)}, wantLevel: "low", wantEffort: EffortLow},
		{name: "unknown level is rejected", model: "gemini-3.7-flash", config: dto.GeminiThinkingConfig{ThinkingLevel: "ULTRA"}, wantErr: ErrUnsupportedEffort},
		{name: "oversized budget on gemini 2.5 flash is clamped", model: "gemini-2.5-flash", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(100000)}, wantBudget: intPtr(24576), wantEffort: EffortHigh},
		{name: "undersized budget on gemini 2.5 flash lite is raised", model: "gemini-2.5-flash-lite", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(100)}, wantBudget: intPtr(512), wantEffort: EffortLow},
		{name: "zero budget on gemini 2.5 pro uses minimum budget", model: "gemini-2.5-pro", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(0)}, wantBudget: intPtr(128), wantEffort: EffortLow},
		{name: "zero budget on gemini 2.5 flash stays off", model: "gemini-2.5-flash", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(0)}, wantBudget: intPtr(0), wantEffort: EffortNone},
		{name: "zero budget on gemini 3.1 pro uses lowest level", model: "gemini-3.1-pro-preview", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(0)}, wantLevel: "low", wantEffort: EffortLow},
		{name: "dynamic budget on gemini 2.5 passes through", model: "gemini-2.5-flash", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(-1)}, wantBudget: intPtr(-1), wantEffort: EffortHigh},
		{name: "budget below -1 on gemini 2.5 becomes dynamic", model: "gemini-2.5-flash", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(-5)}, wantBudget: intPtr(-1), wantEffort: EffortHigh},
		{name: "budget below -1 on an unknown model stays verbatim", model: "gemini-2.0-flash-thinking-exp", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(-5)}, wantBudget: intPtr(-5), wantEffort: EffortHigh},
		{name: "tts model drops the config", model: "gemini-2.5-flash-preview-tts", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(1024)}, wantNil: true},
		{name: "gemini 3 pro image keeps include thoughts only", model: "gemini-3-pro-image-preview", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(1024), IncludeThoughts: boolPtr(true)}, wantThoughts: boolPtr(true), wantEffort: EffortHigh},
		{name: "unknown model passes the config through", model: "gemini-2.0-flash-thinking-exp", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(4096)}, wantBudget: intPtr(4096), wantEffort: EffortMedium},
		{name: "budget and level on gemini 3 keeps the level", model: "gemini-3.1-pro-preview", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(8192), ThinkingLevel: "low"}, wantLevel: "low", wantEffort: EffortLow},
		{name: "budget and level on gemini 2.5 keeps the budget", model: "gemini-2.5-flash", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(4096), ThinkingLevel: "high"}, wantBudget: intPtr(4096), wantEffort: EffortMedium},
		{name: "budget and level on an unknown model is rejected", model: "gemini-2.0-flash-thinking-exp", config: dto.GeminiThinkingConfig{ThinkingBudget: intPtr(1024), ThinkingLevel: "high"}, wantErr: ErrEffortConflict},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			config := tt.config
			generation := &dto.GeminiChatGenerationConfig{ThinkingConfig: &config}
			effort, err := NormalizeGeminiThinkingConfig(tt.model, generation)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantEffort, effort)
			if tt.wantNil {
				assert.Nil(t, generation.ThinkingConfig)
				return
			}
			require.NotNil(t, generation.ThinkingConfig)
			assert.Equal(t, tt.wantLevel, generation.ThinkingConfig.ThinkingLevel)
			if tt.wantBudget == nil {
				assert.Nil(t, generation.ThinkingConfig.ThinkingBudget)
			} else {
				require.NotNil(t, generation.ThinkingConfig.ThinkingBudget)
				assert.Equal(t, *tt.wantBudget, *generation.ThinkingConfig.ThinkingBudget)
			}
			if tt.wantThoughts != nil {
				require.NotNil(t, generation.ThinkingConfig.IncludeThoughts)
				assert.Equal(t, *tt.wantThoughts, *generation.ThinkingConfig.IncludeThoughts)
			}
		})
	}
}

func intPtr(v int) *int {
	return &v
}
