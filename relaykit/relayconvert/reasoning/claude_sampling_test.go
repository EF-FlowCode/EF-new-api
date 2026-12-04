package reasoning

import "testing"

func TestClaudeRejectsSampling(t *testing.T) {
	cases := map[string]bool{
		"claude-opus-4-7":                true,
		"claude-opus-4-8-high":           true,
		"claude-opus-5-5":                true,
		"claude-opus-5":                  true,
		"claude-sonnet-5-5-thinking":     true,
		"claude-haiku-5-5":               true,
		"claude-fable-5-1":               true,
		"claude-mythos-5-1":              true,
		"anthropic.claude-opus-5-5":      true,
		"us.anthropic.claude-sonnet-5-5": true,
		"claude-opus-5-20260101":         true,
		// 未来版本与新系列名无需改代码
		"claude-sonnet-6":            true,
		"claude-sonnet-6-0":          true,
		"claude-opus-7-2-xhigh":      true,
		"claude-newfamily-6-1":       true,
		"claude-opus-4-10":           true,
		"claude-opus-4-6":            false,
		"claude-opus-4-20250514":     false,
		"claude-sonnet-4-6":          false,
		"claude-sonnet-4-5":          false,
		"claude-haiku-4-5":           false,
		"claude-mythos-preview":      false,
		"claude-3-5-sonnet":          false,
		"claude-3-7-sonnet-20250219": false,
		"gpt-5.5":                    false,
		"qwen-plus":                  false,
	}
	for model, want := range cases {
		if got := ClaudeRejectsSampling(model); got != want {
			t.Errorf("ClaudeRejectsSampling(%q) = %v, want %v", model, got, want)
		}
	}
}
