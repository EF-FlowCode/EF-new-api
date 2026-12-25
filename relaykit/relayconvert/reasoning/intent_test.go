package reasoning

import (
	"testing"

	"eflow.local/new-api/relaykit/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 模型名后缀与请求字段冲突时以模型名为准、记 suffix_overrode_request，不再报错（移植上游 8a11b4305）。
func TestMergeExplicitAndSuffix(t *testing.T) {
	t.Parallel()

	budget1024 := 1024
	budget2048 := 2048
	budget4096 := 4096

	tests := []struct {
		name         string
		explicit     Intent
		suffix       Intent
		wantMode     Mode
		wantEffort   Effort
		wantBudget   *int
		wantNoBudget bool
		wantThoughts *bool
		wantCodes    []string
	}{
		{
			name:       "enabled plus matching effort merges",
			explicit:   Intent{Mode: ModeEnabled, Effort: EffortHigh},
			suffix:     Intent{Mode: ModeEnabled, Effort: EffortHigh, Source: SourceSuffix},
			wantMode:   ModeEnabled,
			wantEffort: EffortHigh,
		},
		{
			name:       "suffix disable wins over explicit enable",
			explicit:   Intent{Mode: ModeEnabled, Effort: EffortHigh},
			suffix:     Intent{Mode: ModeDisabled, Effort: EffortNone, Source: SourceSuffix},
			wantMode:   ModeDisabled,
			wantEffort: EffortNone,
			wantCodes:  []string{AdjustmentSuffixOverrodeRequest},
		},
		{
			name:       "bare suffix enable wins over explicit disable",
			explicit:   Intent{Mode: ModeDisabled, Effort: EffortNone},
			suffix:     Intent{Mode: ModeEnabled, Source: SourceSuffix},
			wantMode:   ModeEnabled,
			wantEffort: "",
			wantCodes:  []string{AdjustmentSuffixOverrodeRequest},
		},
		{
			name:       "suffix effort wins over explicit effort",
			explicit:   Intent{Mode: ModeEnabled, Effort: EffortLow},
			suffix:     Intent{Mode: ModeEnabled, Effort: EffortHigh, Source: SourceSuffix},
			wantMode:   ModeEnabled,
			wantEffort: EffortHigh,
			wantCodes:  []string{AdjustmentSuffixOverrodeRequest},
		},
		{
			name:       "suffix budget wins over explicit budget",
			explicit:   Intent{BudgetTokens: &budget1024},
			suffix:     Intent{BudgetTokens: &budget2048, Source: SourceSuffix, BudgetSource: SourceSuffix},
			wantMode:   ModeEnabled,
			wantBudget: &budget2048,
			wantCodes:  []string{AdjustmentSuffixOverrodeRequest},
		},
		{
			name:       "suffix budget drops explicit effort",
			explicit:   Intent{Mode: ModeEnabled, Effort: EffortHigh},
			suffix:     Intent{BudgetTokens: &budget1024, Source: SourceSuffix, BudgetSource: SourceSuffix},
			wantMode:   ModeEnabled,
			wantEffort: "",
			wantBudget: &budget1024,
			wantCodes:  []string{AdjustmentSuffixOverrodeRequest},
		},
		{
			name:         "suffix effort drops explicit budget",
			explicit:     Intent{BudgetTokens: &budget4096},
			suffix:       Intent{Mode: ModeEnabled, Effort: EffortHigh, Source: SourceSuffix},
			wantMode:     ModeEnabled,
			wantEffort:   EffortHigh,
			wantNoBudget: true,
			wantCodes:    []string{AdjustmentSuffixOverrodeRequest},
		},
		{
			name:       "bare suffix enable keeps explicit strength",
			explicit:   Intent{Mode: ModeEnabled, Effort: EffortLow, BudgetTokens: &budget4096},
			suffix:     Intent{Mode: ModeEnabled, Source: SourceSuffix},
			wantMode:   ModeEnabled,
			wantEffort: EffortLow,
			wantBudget: &budget4096,
		},
		{
			name:         "suffix only is adopted",
			suffix:       Intent{Mode: ModeEnabled, Effort: EffortMedium, Source: SourceSuffix},
			wantMode:     ModeEnabled,
			wantEffort:   EffortMedium,
			wantThoughts: nil,
		},
		{
			name:         "explicit include thoughts overlays empty suffix strength",
			explicit:     Intent{IncludeThoughts: boolPtr(false)},
			suffix:       Intent{Mode: ModeEnabled, Effort: EffortLow, Source: SourceSuffix},
			wantMode:     ModeEnabled,
			wantEffort:   EffortLow,
			wantThoughts: boolPtr(false),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, adjustments, err := MergeExplicitAndSuffix(tt.explicit, tt.suffix, "claude-opus-4-8")
			require.NoError(t, err)
			assert.Equal(t, tt.wantMode, got.Mode)
			assert.Equal(t, tt.wantEffort, got.Effort)
			if tt.wantBudget != nil {
				require.NotNil(t, got.BudgetTokens)
				assert.Equal(t, *tt.wantBudget, *got.BudgetTokens)
			}
			if tt.wantNoBudget {
				assert.Nil(t, got.BudgetTokens)
			}
			if tt.wantThoughts != nil {
				require.NotNil(t, got.IncludeThoughts)
				assert.Equal(t, *tt.wantThoughts, *got.IncludeThoughts)
			}
			assert.Equal(t, tt.wantCodes, adjustments)
		})
	}
}

// 同一请求里多个思考字段互相矛盾时，按更具体的字段消解并记 explicit_fields_conflict；
// 未知取值仍然报错（移植上游 8a11b4305）。
func TestFromOpenAIChatResolvesFieldConflictsWithAdjustments(t *testing.T) {
	t.Parallel()

	t.Run("reasoning_effort wins over nested effort", func(t *testing.T) {
		t.Parallel()
		got, adjustments, err := FromOpenAIChat(&dto.GeneralOpenAIRequest{
			ReasoningEffort: "low",
			Reasoning:       []byte(`{"effort":"high"}`),
		})
		require.NoError(t, err)
		assert.Equal(t, ModeEnabled, got.Mode)
		assert.Equal(t, EffortLow, got.Effort)
		assert.Equal(t, []string{AdjustmentExplicitFieldsConflict}, adjustments)
	})

	t.Run("zero nested budget disables despite enabled flag", func(t *testing.T) {
		t.Parallel()
		got, adjustments, err := FromOpenAIChat(&dto.GeneralOpenAIRequest{
			Reasoning: []byte(`{"enabled":true,"max_tokens":0}`),
		})
		require.NoError(t, err)
		assert.Equal(t, ModeDisabled, got.Mode)
		assert.Equal(t, EffortNone, got.Effort)
		assert.Equal(t, []string{AdjustmentExplicitFieldsConflict}, adjustments)
	})

	t.Run("non-zero budget enables despite effort none", func(t *testing.T) {
		t.Parallel()
		got, adjustments, err := FromOpenAIChat(&dto.GeneralOpenAIRequest{
			ReasoningEffort: "none",
			Reasoning:       []byte(`{"max_tokens":2048}`),
		})
		require.NoError(t, err)
		assert.Equal(t, ModeDisabled, got.Mode, "reasoning_effort none is the primary field")
		assert.Equal(t, []string{AdjustmentExplicitFieldsConflict}, adjustments)
	})

	t.Run("budget below -1 becomes dynamic", func(t *testing.T) {
		t.Parallel()
		got, adjustments, err := FromOpenAIChat(&dto.GeneralOpenAIRequest{Reasoning: []byte(`{"max_tokens":-5}`)})
		require.NoError(t, err)
		require.NotNil(t, got.BudgetTokens)
		assert.Equal(t, -1, *got.BudgetTokens)
		assert.Equal(t, []string{AdjustmentBudgetAdjusted}, adjustments)
	})

	t.Run("unknown effort value is still rejected", func(t *testing.T) {
		t.Parallel()
		_, _, err := FromOpenAIChat(&dto.GeneralOpenAIRequest{ReasoningEffort: "ultra"})
		require.ErrorIs(t, err, ErrUnsupportedEffort)
	})

	t.Run("invalid reasoning object is still rejected", func(t *testing.T) {
		t.Parallel()
		_, _, err := FromOpenAIChat(&dto.GeneralOpenAIRequest{Reasoning: []byte(`{"effort":1}`)})
		require.Error(t, err)
	})

	t.Run("unknown mode is still rejected", func(t *testing.T) {
		t.Parallel()
		_, _, err := normalizeIntent(Intent{Mode: "sometimes"})
		require.Error(t, err)
	})
}

func TestIntentStateRoundTrip(t *testing.T) {
	t.Parallel()

	budget := 4096
	include := true
	intent := Intent{
		Mode:            ModeEnabled,
		Effort:          EffortHigh,
		BudgetTokens:    &budget,
		IncludeThoughts: &include,
	}

	state := StateFromIntent(intent)
	require.NotNil(t, state)
	got := IntentFromState(state)
	assert.Equal(t, intent.Mode, got.Mode)
	assert.Equal(t, intent.Effort, got.Effort)
	require.NotNil(t, got.BudgetTokens)
	assert.Equal(t, budget, *got.BudgetTokens)
	require.NotNil(t, got.IncludeThoughts)
	assert.True(t, *got.IncludeThoughts)
	assert.True(t, IntentFromState(nil).IsEmpty())
	assert.Nil(t, StateFromIntent(Intent{}))
}

func boolPtr(v bool) *bool {
	return &v
}

func TestOpenAIPivotRetainsExactStrengthAndBudget(t *testing.T) {
	budget, include := 16384, false
	for _, effort := range []Effort{EffortMax, EffortXHigh} {
		t.Run(string(effort), func(t *testing.T) {
			intent := Intent{Mode: ModeEnabled, Effort: effort, BudgetTokens: &budget, IncludeThoughts: &include}
			chat := &dto.GeneralOpenAIRequest{}
			require.NoError(t, ApplyToOpenAIChat(chat, intent))
			assert.Equal(t, string(effort), chat.ReasoningEffort)
			restored, _, err := FromOpenAIChat(chat)
			require.NoError(t, err)
			assert.Equal(t, effort, restored.Effort)
			require.NotNil(t, restored.BudgetTokens)
			assert.Equal(t, budget, *restored.BudgetTokens)
			require.NotNil(t, restored.IncludeThoughts)
			assert.False(t, *restored.IncludeThoughts)

			responses := &dto.OpenAIResponsesRequest{}
			require.NoError(t, ApplyToOpenAIResponses(responses, restored))
			require.NotNil(t, responses.Reasoning)
			assert.Equal(t, string(effort), responses.Reasoning.Effort)
			restored, _, err = FromOpenAIResponses(responses)
			require.NoError(t, err)
			assert.Equal(t, effort, restored.Effort)
			require.NotNil(t, restored.BudgetTokens)
			assert.Equal(t, budget, *restored.BudgetTokens)
			require.NotNil(t, restored.IncludeThoughts)
			assert.False(t, *restored.IncludeThoughts)
		})
	}
}

// 显式 effort 与内部 pivot 状态不一致时以显式字段为准并记 explicit_fields_conflict（上游 8a11b4305，原先报错）。
func TestOpenAIPivotExplicitEffortOverridesPivotWithAdjustment(t *testing.T) {
	intent := Intent{Mode: ModeEnabled, Effort: EffortMax}
	chat := &dto.GeneralOpenAIRequest{}
	require.NoError(t, ApplyToOpenAIChat(chat, intent))
	chat.ReasoningEffort = "xhigh"
	got, adjustments, err := FromOpenAIChat(chat)
	require.NoError(t, err)
	assert.Equal(t, EffortXHigh, got.Effort)
	assert.Equal(t, []string{AdjustmentExplicitFieldsConflict}, adjustments)

	responses := &dto.OpenAIResponsesRequest{}
	require.NoError(t, ApplyToOpenAIResponses(responses, intent))
	responses.Reasoning.Effort = "xhigh"
	got, adjustments, err = FromOpenAIResponses(responses)
	require.NoError(t, err)
	assert.Equal(t, EffortXHigh, got.Effort)
	assert.Equal(t, []string{AdjustmentExplicitFieldsConflict}, adjustments)
}

// TestRenderGemini25BudgetUsesModelMaximumForTopEfforts covers the 2.5
// family budgets: high stays at Google's OpenAI-compatible 24576, while xhigh
// and max take the model's largest budget (32768 on 2.5 Pro).
func TestRenderGemini25BudgetUsesModelMaximumForTopEfforts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		model  string
		effort Effort
		want   int
	}{
		{model: "gemini-2.5-pro", effort: EffortHigh, want: 24576},
		{model: "gemini-2.5-pro", effort: EffortXHigh, want: 32768},
		{model: "gemini-2.5-pro", effort: EffortMax, want: 32768},
		{model: "gemini-2.5-flash", effort: EffortXHigh, want: 24576},
		{model: "gemini-2.5-flash", effort: EffortMax, want: 24576},
		{model: "gemini-2.5-flash-lite", effort: EffortMax, want: 24576},
		{model: "gemini-2.5-flash", effort: EffortMedium, want: 8192},
	}
	for _, tt := range tests {
		t.Run(tt.model+"/"+string(tt.effort), func(t *testing.T) {
			t.Parallel()
			rendered, err := RenderGemini(tt.model, Intent{Mode: ModeEnabled, Effort: tt.effort}, nil, 0)
			require.NoError(t, err)
			require.NotNil(t, rendered.Config)
			require.NotNil(t, rendered.Config.ThinkingBudget)
			assert.Equal(t, tt.want, *rendered.Config.ThinkingBudget)
		})
	}
}
