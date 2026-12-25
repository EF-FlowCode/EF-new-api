package pluginreplay

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"eflow.local/new-api/plugins"
	"github.com/stretchr/testify/require"
)

const seedanceRule = `v2:u("seconds") * (u("resolution") == "480p" ? 0.5 : u("resolution") == "720p" ? 0.9 : 2)`

func replayInput(t *testing.T, key, old, new string) Input {
	t.Helper()
	raw, err := os.ReadFile("../../plugins/testdata/replay/" + key + ".json")
	require.NoError(t, err)
	var fixture Fixture
	require.NoError(t, json.Unmarshal(raw, &fixture))
	document := map[string]any{"version": 2, "task_priority_version": 1, "models": map[string]any{
		"seedance-2.5": map[string]any{"task_expressions": map[string]any{"doubao": map[string]any{"version": 1, "kind": "amount", "expression": seedanceRule}}},
	}}
	pricing, err := json.Marshal(document)
	require.NoError(t, err)
	return Input{
		Plugins:  []Plugin{{Key: key, Old: old, New: new}},
		Fixtures: map[string]Fixture{key: fixture},
		Pricing:  map[string]string{"ModelPricing": string(pricing), "QuotaPerUnit": "500000"},
		Channels: []Channel{{ID: 1000, Type: 54, Status: 1, Models: "seedance-2.5"}},
		Bindings: []Binding{{ChannelID: 1000, Key: key, Version: "1.0.3-eflow.1"}},
	}
}

func embedded(t *testing.T, key string) string {
	t.Helper()
	source, err := plugins.Source(key)
	require.NoError(t, err)
	return source
}

// Every recorded sample replays on the current embedded plugin, and a
// byte-level change that does not alter behaviour is equivalent.
func TestReplayEquivalentForCosmeticChange(t *testing.T) {
	for _, key := range []string{"doubao", "happyhorse", "alibaba"} {
		t.Run(key, func(t *testing.T) {
			source := embedded(t, key)
			report, err := Run(t.Context(), replayInput(t, key, source, source+"\n// comment only\n"))
			require.NoError(t, err)
			require.Len(t, report.Plugins, 1)
			p := report.Plugins[0]
			require.Equal(t, VerdictEquivalent, p.Verdict, p.Reasons)
			require.NotEqual(t, p.OldHash, p.NewHash)
			require.NotEmpty(t, p.Cases)
			require.Positive(t, p.Samples)
			for _, c := range p.Cases {
				require.True(t, c.Equal, c.Case)
			}
		})
	}
}

// The bound production model of a "*" binding is replayed and priced with
// the current rule; a changed estimate makes the plugin different.
func TestReplayDetectsBillingChange(t *testing.T) {
	source := embedded(t, "doubao")
	report, err := Run(t.Context(), replayInput(t, "doubao", source, source))
	require.NoError(t, err)
	priced := false
	for _, c := range report.Plugins[0].Cases {
		if c.Model == "seedance-2.5" && c.Old.Amount != nil {
			priced = true
			require.Equal(t, "plugin_original", c.Old.RuleSource)
			require.NotNil(t, c.Old.Quota)
			if strings.HasPrefix(c.Case, "Ark-compatible") {
				require.InDelta(t, 8*2.0, *c.Old.Amount, 1e-9, "8 seconds at 1080p")
			}
		}
	}
	require.True(t, priced, "the bound reseller model is priced")

	changed := strings.Replace(source, "seconds = Math.min(seconds, 3600);", "seconds = Math.min(seconds, 3600) + 1;", 1)
	require.NotEqual(t, source, changed)
	report, err = Run(t.Context(), replayInput(t, "doubao", source, changed))
	require.NoError(t, err)
	p := report.Plugins[0]
	require.Equal(t, VerdictDifferent, p.Verdict)
	require.NotEmpty(t, p.Reasons)
	found := false
	for _, c := range p.Cases {
		if !c.Equal && c.Model == "seedance-2.5" {
			found = true
			require.Contains(t, strings.Join(c.Different, ","), "amount")
		}
	}
	require.True(t, found)
}

func TestReplayMetaChanges(t *testing.T) {
	source := embedded(t, "doubao")
	// A new version string alone is listed but does not change billing.
	versioned := strings.Replace(source, `version: "1.0.3-eflow.1"`, `version: "1.0.4-eflow.1"`, 1)
	report, err := Run(t.Context(), replayInput(t, "doubao", source, versioned))
	require.NoError(t, err)
	p := report.Plugins[0]
	require.Equal(t, VerdictEquivalent, p.Verdict, p.Reasons)
	require.Equal(t, "version", p.Meta[0].Field)
	// A model list change requires acceptance.
	models := strings.Replace(source, `"doubao-seedance-2-5-260628",`, `"doubao-seedance-2-5-260628", "doubao-seedance-3-0",`, 1)
	report, err = Run(t.Context(), replayInput(t, "doubao", source, models))
	require.NoError(t, err)
	require.Equal(t, VerdictDifferent, report.Plugins[0].Verdict)
	require.Contains(t, report.Plugins[0].Reasons, "meta.models changed")
}

func TestReplayBlocksUnsafeUpgrades(t *testing.T) {
	source := embedded(t, "doubao")
	// A current rule that validates with the bound schema but not with the
	// candidate's would break submissions after the upgrade.
	in := replayInput(t, "doubao", source, "")
	in.Pricing["ModelPricing"] = strings.Replace(in.Pricing["ModelPricing"], `u(\"seconds\") *`, `u(\"seconds\") * (u(\"video_input\") == \"video\" ? 1 : 1) *`, 1)
	schema := regexp.MustCompile(`(?s)\n    video_input: \{.*?\n    \},`)
	candidate := schema.ReplaceAllString(source, "")
	candidate = strings.NewReplacer(`, video_input: "none" }`, ` }`, `, video_input: "video" }`, ` }`).Replace(candidate)
	require.NotEqual(t, source, candidate)
	in.Plugins[0].New = candidate
	report, err := Run(t.Context(), in)
	require.NoError(t, err)
	require.Equal(t, VerdictBlocked, report.Plugins[0].Verdict, report.Plugins[0].Reasons)
	require.Contains(t, strings.Join(report.Plugins[0].Reasons, "\n"), "does not validate against the candidate")

	// A rule that already fails with the bound version is only noted.
	in = replayInput(t, "doubao", source, source+"\n")
	in.Pricing["ModelPricing"] = strings.Replace(in.Pricing["ModelPricing"], `u(\"seconds\")`, `u(\"frames\")`, 1)
	report, err = Run(t.Context(), in)
	require.NoError(t, err)
	require.NotEqual(t, VerdictBlocked, report.Plugins[0].Verdict)
	require.Contains(t, strings.Join(report.Plugins[0].Notes, "\n"), "already fails with the bound version")

	report, err = Run(t.Context(), replayInput(t, "doubao", source, ""))
	require.NoError(t, err)
	require.Equal(t, VerdictBlocked, report.Plugins[0].Verdict)
	report, err = Run(t.Context(), replayInput(t, "doubao", source, "export const meta = {"))
	require.NoError(t, err)
	require.Equal(t, VerdictBlocked, report.Plugins[0].Verdict)
}

func TestReplayWithoutSamplesNeedsAcceptance(t *testing.T) {
	source := embedded(t, "kling")
	in := replayInput(t, "doubao", source, source+"\n")
	in.Plugins[0].Key = "kling"
	in.Fixtures = nil
	report, err := Run(t.Context(), in)
	require.NoError(t, err)
	require.Equal(t, VerdictDifferent, report.Plugins[0].Verdict)
	require.Contains(t, report.Plugins[0].Reasons[0], "no recorded samples")
	// A new plugin has nothing bound to upgrade.
	in.Plugins[0].Old = ""
	report, err = Run(t.Context(), in)
	require.NoError(t, err)
	require.Equal(t, VerdictEquivalent, report.Plugins[0].Verdict)
}
