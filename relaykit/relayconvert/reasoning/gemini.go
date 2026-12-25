package reasoning

import (
	"fmt"
	"math"
	"strings"

	"eflow.local/new-api/relaykit/dto"
)

type GeminiRender struct {
	Config          *dto.GeminiThinkingConfig
	EffectiveEffort Effort
	// Adjustments lists the intent conflicts resolved while rendering
	// (see AdjustmentExplicitFieldsConflict).
	Adjustments []string
}

type geminiThinkingKind int

const (
	geminiThinkingUnknown geminiThinkingKind = iota
	geminiThinkingNotConfigurable
	geminiThinkingBudget
	geminiThinkingLevel
)

type geminiCapabilities struct {
	kind                    geminiThinkingKind
	supportsDisable         bool
	supportsIncludeThoughts bool
	minBudget               int
	maxBudget               int
}

func geminiCapabilitiesFor(model string) geminiCapabilities {
	model = strings.ToLower(model)
	switch {
	case strings.HasPrefix(model, "gemini-2.5-flash-native-audio"),
		strings.HasPrefix(model, "gemini-live-2.5-flash-preview-native-audio"):
		return geminiCapabilities{kind: geminiThinkingBudget, supportsDisable: true, maxBudget: 24576}
	case strings.HasPrefix(model, "gemini-2.5-flash-image"),
		strings.Contains(model, "-tts"),
		strings.Contains(model, "-native-audio"),
		strings.Contains(model, "-live"):
		return geminiCapabilities{kind: geminiThinkingNotConfigurable}
	case strings.HasPrefix(model, "gemini-3-pro-image"),
		strings.HasPrefix(model, "nano-banana-pro"):
		return geminiCapabilities{kind: geminiThinkingNotConfigurable, supportsIncludeThoughts: true}
	case model == "gemini-flash-latest", model == "gemini-flash-lite-latest":
		return geminiCapabilities{kind: geminiThinkingLevel}
	case model == "gemini-pro-latest":
		return geminiCapabilities{kind: geminiThinkingLevel}
	case strings.HasPrefix(model, "gemini-2.5-pro"):
		return geminiCapabilities{kind: geminiThinkingBudget, minBudget: 128, maxBudget: 32768}
	case strings.HasPrefix(model, "gemini-2.5-flash-lite"):
		return geminiCapabilities{kind: geminiThinkingBudget, supportsDisable: true, minBudget: 512, maxBudget: 24576}
	case strings.HasPrefix(model, "gemini-2.5-"):
		return geminiCapabilities{kind: geminiThinkingBudget, supportsDisable: true, maxBudget: 24576}
	case strings.HasPrefix(model, "gemini-3"), strings.HasPrefix(model, "gemini-4-"), strings.HasPrefix(model, "gemini-helium"):
		return geminiCapabilities{kind: geminiThinkingLevel}
	default:
		return geminiCapabilities{}
	}
}

// RenderGemini maps a portable intent onto the target model's thinkingConfig.
// The capability table only maps and clamps (upstream 8a11b4305): budgets
// become levels on Gemini 3/4, efforts become budgets on Gemini 2.5,
// out-of-range values are clamped, models that cannot disable thinking get
// their lowest setting, and models without configurable thinking lose the
// strength. Errors are reserved for unknown effort values and numeric overflow.
// eflow has no conversion-diagnostics collector, so the capability coercions
// are silent; intent conflicts resolved by normalizeIntent are returned in
// Adjustments.
func RenderGemini(model string, intent Intent, maxOutputTokens *uint, adapterBudgetPercentage float64) (GeminiRender, error) {
	intent, adjustments, err := normalizeIntent(intent)
	if err != nil {
		return GeminiRender{}, err
	}
	render, err := renderGemini(model, intent, maxOutputTokens, adapterBudgetPercentage)
	if err != nil {
		return GeminiRender{}, err
	}
	render.Adjustments = adjustments
	return render, nil
}

func renderGemini(model string, intent Intent, maxOutputTokens *uint, adapterBudgetPercentage float64) (GeminiRender, error) {
	if intent.IsEmpty() {
		return GeminiRender{}, nil
	}

	capabilities := geminiCapabilitiesFor(model)
	if capabilities.kind == geminiThinkingNotConfigurable {
		render := GeminiRender{}
		if capabilities.supportsIncludeThoughts {
			render.EffectiveEffort = EffortHigh
			if intent.IncludeThoughts != nil {
				render.Config = &dto.GeminiThinkingConfig{IncludeThoughts: intent.IncludeThoughts}
			}
		}
		return render, nil
	}
	if capabilities.kind == geminiThinkingUnknown {
		// Without a capability entry there is no way to know whether the model
		// takes a budget or a level, so no strength is synthesized. Provider-
		// native controls the client sent stay untouched by the caller.
		render := GeminiRender{}
		if intent.IncludeThoughts != nil {
			render.Config = &dto.GeminiThinkingConfig{IncludeThoughts: intent.IncludeThoughts}
		}
		return render, nil
	}

	config := &dto.GeminiThinkingConfig{IncludeThoughts: intent.IncludeThoughts}
	if capabilities.kind == geminiThinkingBudget {
		if intent.Mode == ModeDisabled || intent.Effort == EffortNone {
			budget := 0
			effort := EffortNone
			if !capabilities.supportsDisable {
				budget = capabilities.minBudget
				effort = EffortFromBudget(budget)
			}
			config.ThinkingBudget = &budget
			return GeminiRender{Config: config, EffectiveEffort: effort}, nil
		}

		budget := 0
		hasBudget := false
		if intent.BudgetTokens != nil {
			budget = *intent.BudgetTokens
			if budget != -1 {
				budget = clampGeminiBudget(budget, capabilities)
			}
			hasBudget = true
		} else if intent.Effort != "" {
			budget = gemini25BudgetForEffort(intent.Effort, capabilities.maxBudget)
			hasBudget = true
		} else if intent.Mode != ModeUnset && maxOutputTokens != nil && *maxOutputTokens > 0 {
			if uint64(*maxOutputTokens) > uint64(math.MaxInt) {
				return GeminiRender{}, fmt.Errorf("max_output_tokens is too large for a thinking budget")
			}
			percentage := adapterBudgetPercentage
			if percentage <= 0 {
				percentage = 0.6
			} else if percentage > 1 {
				percentage = 1
			}
			budget = int(math.Round(float64(*maxOutputTokens) * percentage))
			budget = clampGeminiBudget(budget, capabilities)
			hasBudget = true
		}
		if hasBudget {
			config.ThinkingBudget = &budget
		}
		effort := intent.Effort
		if hasBudget {
			effort = EffortFromBudget(budget)
		} else if intent.Mode == ModeEnabled || intent.Mode == ModeAdaptive {
			effort = geminiDefaultEffort(model)
		}
		return GeminiRender{Config: config, EffectiveEffort: effort}, nil
	}

	if intent.Mode == ModeDisabled || intent.Effort == EffortNone {
		// Level models cannot disable thinking; use the lowest level instead.
		level, err := geminiLevelForEffort(model, EffortMinimal)
		if err != nil {
			return GeminiRender{}, err
		}
		config.ThinkingLevel = level
		return GeminiRender{Config: config, EffectiveEffort: Effort(level)}, nil
	}
	effort := intent.Effort
	if effort == "" && intent.BudgetTokens != nil {
		effort = EffortFromBudget(*intent.BudgetTokens)
	}
	if effort != "" {
		level, err := geminiLevelForEffort(model, effort)
		if err != nil {
			return GeminiRender{}, err
		}
		config.ThinkingLevel = level
		effort = Effort(level)
	} else if intent.Mode == ModeEnabled || intent.Mode == ModeAdaptive {
		effort = geminiDefaultEffort(model)
	}
	return GeminiRender{Config: config, EffectiveEffort: effort}, nil
}

func geminiDefaultEffort(model string) Effort {
	model = strings.ToLower(model)
	switch {
	case strings.HasPrefix(model, "gemini-4-argon-cyber-permissive"):
		return EffortHigh
	case strings.HasPrefix(model, "gemini-4-argon"):
		return EffortMedium
	case model == "gemini-flash-latest",
		strings.HasPrefix(model, "gemini-3.5-flash") && !strings.HasPrefix(model, "gemini-3.5-flash-lite"),
		strings.HasPrefix(model, "gemini-3.6-flash"):
		return EffortMedium
	case model == "gemini-flash-lite-latest",
		strings.HasPrefix(model, "gemini-3.5-flash-lite"),
		strings.HasPrefix(model, "gemini-3.1-flash-lite"):
		return EffortMinimal
	case model == "gemini-pro-latest",
		strings.HasPrefix(model, "gemini-3.1-pro"),
		strings.HasPrefix(model, "gemini-3-pro"),
		strings.HasPrefix(model, "gemini-3-flash"):
		return EffortHigh
	default:
		return ""
	}
}

// NormalizeGeminiThinkingConfig rewrites a provider-native thinkingConfig in
// place into the dialect the target model accepts (upstream 8a11b4305):
// budgets become levels on Gemini 3/4, levels become budgets on Gemini 2.5,
// out-of-range budgets are clamped, unsupported levels move to the nearest
// supported one, and models without configurable thinking lose the config
// entirely. Models missing from the capability table keep their config
// verbatim. The returned effort is the accounting label for whatever is now in
// the config.
//
// The only errors are an unknown thinkingLevel and a config that sets both
// thinkingBudget and thinkingLevel on a model whose dialect is unknown; when the
// dialect is known the field the model does not use is dropped.
func NormalizeGeminiThinkingConfig(model string, generation *dto.GeminiChatGenerationConfig) (Effort, error) {
	if generation == nil || generation.ThinkingConfig == nil {
		return "", nil
	}
	config := generation.ThinkingConfig
	capabilities := geminiCapabilitiesFor(model)
	if config.ThinkingBudget != nil && config.ThinkingLevel != "" {
		switch capabilities.kind {
		case geminiThinkingBudget:
			config.ThinkingLevel = ""
		case geminiThinkingLevel:
			config.ThinkingBudget = nil
		}
	}
	if capabilities.kind == geminiThinkingNotConfigurable {
		if !capabilities.supportsIncludeThoughts || config.IncludeThoughts == nil {
			generation.ThinkingConfig = nil
			return "", nil
		}
		config.ThinkingBudget = nil
		config.ThinkingLevel = ""
		return EffortHigh, nil
	}

	// normalizeIntent maps budgets below -1 to the dynamic budget for the
	// intent; the config itself is only rewritten for models with a known
	// dialect.
	intent, _, err := FromGemini(&dto.GeminiChatRequest{GenerationConfig: *generation})
	if err != nil {
		return "", err
	}
	if capabilities.kind == geminiThinkingUnknown {
		return EffectiveEffort(intent), nil
	}

	if capabilities.kind == geminiThinkingBudget {
		if config.ThinkingLevel != "" {
			budget := gemini25BudgetForEffort(intent.Effort, capabilities.maxBudget)
			config.ThinkingLevel = ""
			config.ThinkingBudget = &budget
		}
		if config.ThinkingBudget == nil {
			return EffectiveEffort(intent), nil
		}
		budget := *config.ThinkingBudget
		switch {
		case budget < -1:
			budget = -1
		case budget == 0 && !capabilities.supportsDisable:
			budget = capabilities.minBudget
		case budget != 0 && budget != -1:
			budget = clampGeminiBudget(budget, capabilities)
		}
		config.ThinkingBudget = &budget
		return EffortFromBudget(budget), nil
	}

	if config.ThinkingBudget != nil {
		budget := *config.ThinkingBudget
		config.ThinkingBudget = nil
		effort := EffortMinimal
		if budget != 0 {
			effort = EffortFromBudget(budget)
		}
		level, err := geminiLevelForEffort(model, effort)
		if err != nil {
			return "", err
		}
		config.ThinkingLevel = level
		return Effort(level), nil
	}
	if config.ThinkingLevel == "" {
		return "", nil
	}
	effort := intent.Effort
	if effort == EffortNone {
		effort = EffortMinimal
	}
	level, err := geminiLevelForEffort(model, effort)
	if err != nil {
		return "", err
	}
	config.ThinkingLevel = level
	return Effort(level), nil
}

// ResolveGeminiDefault materializes documented family defaults when a
// conversion targets another protocol. Dynamic 2.5 defaults retain their -1
// budget in the in-process pivot; Flash-Lite's default is explicitly off.
func ResolveGeminiDefault(model string, intent Intent) Intent {
	if intent.HasStrength() {
		return intent
	}
	capabilities := geminiCapabilitiesFor(model)
	if capabilities.kind == geminiThinkingBudget {
		if strings.HasPrefix(strings.ToLower(model), "gemini-2.5-flash-lite") {
			budget := 0
			intent.Mode = ModeDisabled
			intent.Effort = EffortNone
			intent.BudgetTokens = &budget
			intent.BudgetSource = SourceNative
			return intent
		}
		budget := -1
		intent.Mode = ModeEnabled
		intent.BudgetTokens = &budget
		intent.BudgetSource = SourceNative
		return intent
	}
	if capabilities.kind != geminiThinkingLevel {
		return intent
	}
	effort := geminiDefaultEffort(model)
	if effort == "" {
		return intent
	}
	intent.Mode = ModeEnabled
	intent.Effort = effort
	return intent
}

// ResolveGeminiEnabledDefault fills the strength implied by an explicit
// enable-only control such as the legacy -thinking model alias.
func ResolveGeminiEnabledDefault(model string, intent Intent, maxOutputTokens *uint) Intent {
	if intent.Mode != ModeEnabled || intent.Effort != "" || intent.BudgetTokens != nil {
		return intent
	}
	capabilities := geminiCapabilitiesFor(model)
	if capabilities.kind == geminiThinkingBudget {
		if intent.Source == SourceSuffix && maxOutputTokens != nil && *maxOutputTokens > 0 {
			return intent
		}
		budget := -1
		intent.BudgetTokens = &budget
		intent.BudgetSource = SourceSuffix
		return intent
	}
	if capabilities.kind == geminiThinkingLevel {
		intent.Effort = geminiDefaultEffort(model)
	}
	return intent
}

// EquivalentGeminiStrength compares two controls after applying the target
// model's budget/level mapping. This accepts distinct canonical labels that
// are identical on the Gemini wire (for example minimal and low on 2.5).
func EquivalentGeminiStrength(model string, left Intent, right Intent) (bool, error) {
	leftRendered, err := RenderGemini(model, left, nil, 0)
	if err != nil {
		return false, err
	}
	rightRendered, err := RenderGemini(model, right, nil, 0)
	if err != nil {
		return false, err
	}
	if leftRendered.Config == nil || rightRendered.Config == nil {
		return leftRendered.Config == nil && rightRendered.Config == nil, nil
	}
	leftConfig, rightConfig := leftRendered.Config, rightRendered.Config
	if leftConfig.ThinkingLevel != rightConfig.ThinkingLevel {
		return false, nil
	}
	if (leftConfig.ThinkingBudget == nil) != (rightConfig.ThinkingBudget == nil) {
		return false, nil
	}
	return leftConfig.ThinkingBudget == nil || *leftConfig.ThinkingBudget == *rightConfig.ThinkingBudget, nil
}

// gemini25BudgetForEffort follows Google's OpenAI-compatible mapping, where
// high is 24576; xhigh and max, which that mapping lacks, take the model's
// largest budget (32768 on 2.5 Pro, 24576 on 2.5 Flash and Flash-Lite).
func gemini25BudgetForEffort(effort Effort, maxBudget int) int {
	switch effort {
	case EffortMinimal, EffortLow:
		return 1024
	case EffortMedium:
		return 8192
	case EffortHigh:
		return 24576
	case EffortXHigh, EffortMax:
		return maxBudget
	default:
		return 0
	}
}

func geminiLevelForEffort(model string, effort Effort) (string, error) {
	model = strings.ToLower(model)
	switch {
	case strings.HasPrefix(model, "gemini-3.1-flash-image"),
		strings.HasPrefix(model, "gemini-3.1-flash-lite-image"):
		if effort == EffortMinimal || effort == EffortLow {
			return string(EffortMinimal), nil
		}
		return string(EffortHigh), nil
	case (strings.HasPrefix(model, "gemini-3-pro") && !strings.HasPrefix(model, "gemini-3.1-pro")):
		if effort == EffortMinimal || effort == EffortLow {
			return string(EffortLow), nil
		}
		return string(EffortHigh), nil
	case strings.HasPrefix(model, "gemini-4-"):
		switch effort {
		case EffortMinimal:
			return string(EffortLow), nil
		case EffortXHigh, EffortMax:
			if strings.HasPrefix(model, "gemini-4-neon") || strings.HasPrefix(model, "gemini-4-hydrogen") {
				return string(EffortXHigh), nil
			}
			return string(EffortHigh), nil
		}
	case strings.HasPrefix(model, "gemini-helium"):
		if effort == EffortXHigh || effort == EffortMax {
			return string(EffortXHigh), nil
		}
	case strings.HasPrefix(model, "gemini-3.1-pro"), model == "gemini-pro-latest":
		if effort == EffortMinimal {
			return string(EffortLow), nil
		}
	}
	switch effort {
	case EffortMinimal, EffortLow, EffortMedium, EffortHigh:
		return string(effort), nil
	case EffortXHigh, EffortMax:
		return string(EffortHigh), nil
	case EffortNone:
		return "", fmt.Errorf("%w for model %q", ErrThinkingNotDisabled, model)
	default:
		return "", fmt.Errorf("%w %q for model %q", ErrUnsupportedEffort, effort, model)
	}
}

func clampGeminiBudget(budget int, capabilities geminiCapabilities) int {
	if budget < capabilities.minBudget {
		return capabilities.minBudget
	}
	if budget > capabilities.maxBudget {
		return capabilities.maxBudget
	}
	return budget
}
