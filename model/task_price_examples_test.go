package model

import (
	"testing"

	"eflow.local/new-api/pkg/billingexpr"
	"eflow.local/new-api/pkg/jsplugin"
	"eflow.local/new-api/setting/billing_setting"
	"github.com/stretchr/testify/require"
)

const seedanceTaskExpr = `v2:u("seconds") * (u("resolution") == "480p" ? 0.5 : u("resolution") == "720p" ? 0.9 : 2)`

func seedanceUsage() BillingUsageInfo {
	schema := map[string]jsplugin.UsageFieldSchema{
		"seconds":    {Type: "number", Unit: "second"},
		"resolution": {Enum: []string{"480p", "720p", "1080p"}},
	}
	return BillingUsageInfo{Status: "ready", Plugins: map[string]BillingUsageInfo{"doubao": {
		Status: "ready",
		Schema: schema,
		Examples: []jsplugin.UsageExample{
			{Label: "480p · 5s", Facts: map[string]any{"resolution": "480p", "seconds": float64(5)}},
			{Label: "720p · 10s", Facts: map[string]any{"resolution": "720p", "seconds": float64(10)}},
			{Label: "1080p · 5s", Facts: map[string]any{"resolution": "1080p", "seconds": float64(5)}},
		},
	}}}
}

func amountRule(expr string) billing_setting.TaskBillingRule {
	return billing_setting.TaskBillingRule{Source: "plugin_original", Plugin: "doubao", Model: "seedance-2.5", Expression: expr,
		Rule: &billing_setting.TaskPriceRule{Version: 1, Kind: "amount", Expression: expr}}
}

// A rule linear in seconds is published as a per-second price per resolution;
// resolutions the rule refuses are left out.
func TestTaskUnitPricingPerSecondByResolution(t *testing.T) {
	usage := seedanceUsage()
	profile := usage.Plugins["doubao"]
	profile.Schema["resolution"] = jsplugin.UsageFieldSchema{Enum: []string{"480p", "720p", "1080p", "4k"}}
	profile.Examples = append(profile.Examples, jsplugin.UsageExample{Label: "720p · 5s (+4s 输入视频)",
		Facts: map[string]any{"resolution": "720p", "seconds": float64(5), "video_input": "video"}})
	usage.Plugins["doubao"] = profile
	refuse4k := `v2:u("seconds") * (u("resolution") == "480p" ? 0.5 : u("resolution") == "720p" ? 0.9 : u("resolution") == "1080p" ? 2 : -1)`
	unit := taskUnitPricingForUsage(usage, map[string][]billing_setting.TaskBillingRule{"doubao": {amountRule(refuse4k)}})
	require.NotNil(t, unit)
	require.Equal(t, []TaskUnitPrice{{Key: "480p", Amount: 0.5}, {Key: "720p", Amount: 0.9}, {Key: "1080p", Amount: 2}}, unit.Rows)

	// A rule that does not depend on seconds is published as a per-call price
	// per resolution.
	flat := `v2:(u("resolution") == "480p" ? 3 : 5) + u("seconds") * 0`
	call := taskUnitPricingForUsage(usage, map[string][]billing_setting.TaskBillingRule{"doubao": {amountRule(flat)}})
	require.NotNil(t, call)
	require.Equal(t, "call", call.Unit)
	require.Equal(t, 1, call.SampleQuantity)
	require.Equal(t, []TaskUnitPrice{{Key: "480p", Amount: 3}, {Key: "720p", Amount: 5}, {Key: "1080p", Amount: 5}, {Key: "4k", Amount: 5}}, call.Rows)

	// A rule that mixes a fixed part and a per-second part keeps the examples.
	fixedPart := `v2:1 + u("seconds") * 0.5`
	require.Nil(t, taskUnitPricingForUsage(usage, map[string][]billing_setting.TaskBillingRule{"doubao": {amountRule(fixedPart)}}))
}

// Examples that only differ by duration and evaluate to the same price for
// the same categorical facts are published once; duration-dependent rules
// keep every example.
func TestTaskPriceExamplesDedupeEquivalentDurations(t *testing.T) {
	usage := seedanceUsage()
	profile := usage.Plugins["doubao"]
	profile.Examples = []jsplugin.UsageExample{
		{Label: "480p · 5s", Facts: map[string]any{"resolution": "480p", "seconds": float64(5)}},
		{Label: "720p · 5s", Facts: map[string]any{"resolution": "720p", "seconds": float64(5)}},
		{Label: "720p · 10s", Facts: map[string]any{"resolution": "720p", "seconds": float64(10)}},
		{Label: "1080p · 5s", Facts: map[string]any{"resolution": "1080p", "seconds": float64(5)}},
	}
	usage.Plugins["doubao"] = profile

	flat := `v2:(u("resolution") == "480p" ? 3 : u("resolution") == "720p" ? 5 : 7)`
	examples := taskPriceExamplesForUsage(usage, map[string][]billing_setting.TaskBillingRule{"doubao": {amountRule(flat)}})
	labels := []string{}
	for _, example := range examples["doubao"] {
		labels = append(labels, example.Label)
	}
	require.Equal(t, []string{"480p · 5s", "720p · 5s", "1080p · 5s"}, labels)

	perSecond := taskPriceExamplesForUsage(usage, map[string][]billing_setting.TaskBillingRule{"doubao": {amountRule(seedanceTaskExpr)}})
	require.Len(t, perSecond["doubao"], 4)
}

// The market price of each example must equal what submission charges before
// the group ratio: the same evaluator and the same amount conversion.
func TestTaskPriceExamplesMatchSubmissionAmount(t *testing.T) {
	usage := seedanceUsage()
	examples := taskPriceExamplesForUsage(usage, map[string][]billing_setting.TaskBillingRule{"doubao": {amountRule(seedanceTaskExpr)}})
	require.Len(t, examples["doubao"], 3)
	want := map[string]float64{"480p · 5s": 2.5, "720p · 10s": 9, "1080p · 5s": 10}
	for _, example := range examples["doubao"] {
		require.InDelta(t, want[example.Label], example.Amount, 1e-9, example.Label)
		raw, _, err := billingexpr.RunExprWithRequest(seedanceTaskExpr, billingexpr.TokenParams{}, billingexpr.RequestInput{Usage: example.Facts, UsageSchema: usage.Plugins["doubao"].Schema})
		require.NoError(t, err)
		quotaPerUnit := 500000.0
		require.InDelta(t, billingexpr.ExpressionQuota(raw, seedanceTaskExpr, quotaPerUnit), example.Amount*quotaPerUnit, 1e-6)
	}
}

// Only a single amount expression shared by every route is published; token
// or unit rules, conflicting routes and missing rules publish nothing, so the
// market falls back instead of showing a price some routes would not charge.
func TestTaskPriceExamplesOmitAmbiguousOrNonExpressionRules(t *testing.T) {
	usage := seedanceUsage()
	ratio, configured := 37.5, true
	for name, rules := range map[string][]billing_setting.TaskBillingRule{
		"no rule":         nil,
		"needs price":     {{Source: "explicit_task_rule_required", Plugin: "doubao", Model: "seedance-2.5"}},
		"token rule":      {{Source: "plugin_original", Plugin: "doubao", Model: "seedance-2.5", Rule: &billing_setting.TaskPriceRule{Version: 1, Kind: "token_completion", ModelRatio: &ratio, RatioConfigured: &configured}}},
		"conflict routes": {amountRule(seedanceTaskExpr), amountRule(`v2:u("seconds") * 3`)},
	} {
		require.Nil(t, taskPriceExamplesForUsage(usage, map[string][]billing_setting.TaskBillingRule{"doubao": rules}), name)
	}

	unready := seedanceUsage()
	profile := unready.Plugins["doubao"]
	profile.Status = "unavailable"
	unready.Plugins["doubao"] = profile
	require.Nil(t, taskPriceExamplesForUsage(unready, map[string][]billing_setting.TaskBillingRule{"doubao": {amountRule(seedanceTaskExpr)}}))
}

// A rule that refuses a dimension (returns a negative amount, which submission
// rejects before reserving quota) hides that example from the market, e.g. 4k
// on a reseller that only serves 480p/720p/1080p.
func TestTaskPriceExamplesSkipRefusedExamples(t *testing.T) {
	usage := seedanceUsage()
	profile := usage.Plugins["doubao"]
	profile.Schema["resolution"] = jsplugin.UsageFieldSchema{Enum: []string{"480p", "720p", "1080p", "4k"}}
	profile.Examples = append(profile.Examples, jsplugin.UsageExample{Label: "4k · 5s", Facts: map[string]any{"resolution": "4k", "seconds": float64(5)}})
	usage.Plugins["doubao"] = profile
	expr := `v2:u("seconds") * (u("resolution") == "480p" ? 0.5 : u("resolution") == "720p" ? 0.9 : u("resolution") == "1080p" ? 2 : -1)`
	examples := taskPriceExamplesForUsage(usage, map[string][]billing_setting.TaskBillingRule{"doubao": {amountRule(expr)}})
	labels := []string{}
	for _, example := range examples["doubao"] {
		labels = append(labels, example.Label)
	}
	require.Equal(t, []string{"480p · 5s", "720p · 10s", "1080p · 5s"}, labels)
}

// PublicPricing strips the rules but keeps the computed prices.
func TestPublicPricingKeepsTaskPriceExamplesOnly(t *testing.T) {
	usage := seedanceUsage()
	rules := map[string][]billing_setting.TaskBillingRule{"doubao": {amountRule(seedanceTaskExpr)}}
	public := PublicPricing(Pricing{ModelName: "seedance-2.5", BillingUsage: &usage, TaskPricing: rules, TaskPriceExamples: taskPriceExamplesForUsage(usage, rules)})
	require.Nil(t, public.TaskPricing)
	require.Len(t, public.TaskPriceExamples["doubao"], 3)
}
