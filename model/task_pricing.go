package model

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"

	"eflow.local/new-api/pkg/billingexpr"
	"eflow.local/new-api/pkg/jsplugin"
	"eflow.local/new-api/setting/billing_setting"
	"gorm.io/gorm"
)

func validateChangedTaskExpressions(tx *gorm.DB, next map[string]string) error {
	raw := next[billing_setting.TaskExpressionsOption]
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	if err := billing_setting.ValidateTaskExpressions(raw); err != nil {
		return err
	}
	var rules map[string]map[string]billing_setting.TaskPriceRule
	_ = json.Unmarshal([]byte(raw), &rules)
	if len(rules) == 0 {
		return nil
	}
	current, err := optionValuesForUpdate(tx)
	if err != nil {
		return err
	}
	current, err = expandModelPricing(current)
	if err != nil {
		return err
	}
	var old map[string]map[string]billing_setting.TaskPriceRule
	_ = json.Unmarshal([]byte(current[billing_setting.TaskExpressionsOption]), &old)
	for name, plugins := range rules {
		for plugin, expression := range plugins {
			if reflect.DeepEqual(old[name][plugin], expression) {
				delete(plugins, plugin)
			}
		}
		if len(plugins) == 0 {
			delete(rules, name)
		}
	}
	if len(rules) == 0 {
		return nil
	}
	var infos map[string]BillingUsageInfo
	if current[billing_setting.TaskPriorityOption] == "1" {
		infos, err = getOfflineTaskPricingUsage(tx)
	} else {
		infos, err = GetBillingUsageInfo(tx.Statement.Context, tx)
	}
	if err != nil {
		return err
	}
	for name, plugins := range rules {
		for plugin, expression := range plugins {
			matched := false
			for publicName, info := range infos {
				profile, exists := info.Plugins[plugin]
				if !exists {
					continue
				}
				if profile.UnresolvedTargets || (profile.Status != "ready" && len(profile.Sources) == 0) {
					return fmt.Errorf("task pricing %s/%s cannot resolve binding targets for %s", plugin, name, publicName)
				}
				applies := publicName == name
				for _, source := range profile.Sources {
					applies = applies || source.Model == name
				}
				if !applies {
					continue
				}
				matched = true
				if profile.Status != "ready" {
					return fmt.Errorf("task pricing %s/%s has no unambiguous enabled binding", plugin, name)
				}
				if expression.Kind != "amount" {
					for _, source := range profile.Sources {
						if err := expression.ValidateFor(plugin, source.Model); err != nil {
							return err
						}
					}
				}
				if expression.Kind == "amount" {
					if err := billingexpr.ValidateUsageExpression(expression.Expression, profile.Schema); err != nil {
						return fmt.Errorf("task pricing %s/%s: %w", plugin, name, err)
					}
				}
			}
			if !matched {
				return fmt.Errorf("task pricing %s/%s has no enabled bound model", plugin, name)
			}
		}
	}
	return nil
}

// Display all distinct selected rules when a public model maps to several tails.
// Actual execution resolves against the channel that was selected for the request.
func taskPricingForUsage(name string, info BillingUsageInfo) map[string][]billing_setting.TaskBillingRule {
	result := map[string][]billing_setting.TaskBillingRule{}
	for plugin, profile := range info.Plugins {
		if profile.Status != "ready" {
			continue
		}
		seen := map[string]bool{}
		for _, source := range profile.Sources {
			if seen[source.Model] {
				continue
			}
			seen[source.Model] = true
			result[plugin] = append(result[plugin], billing_setting.ResolveTaskBillingRule(plugin, name, source.Model))
		}
	}
	return result
}

// TaskPriceExample is one plugin usage example priced by the effective task
// rule. Amount is the pre-group price in quota units (USD before currency
// conversion); the model market multiplies it by the group ratio, exactly as
// submission does. Rules themselves stay private.
type TaskPriceExample struct {
	Label  string         `json:"label"`
	Facts  map[string]any `json:"facts"`
	Amount float64        `json:"amount"`
}

// taskPriceExamplesForUsage prices each ready plugin's usage examples (eflow).
// Only amount expressions are priced, and only when every channel route of the
// model resolves to the same expression; otherwise the plugin is omitted so the
// market never shows a price some routes would not charge. An example the rule
// cannot evaluate is skipped.
// taskExamplePriceKey identifies an example by the facts that are not plain
// quantities (resolution, video input, product, ...) plus its evaluated
// amount. Numeric facts such as duration or tokens are left out so a rule
// whose price does not change with them publishes only one example per tier
// (e.g. 720p·5s and 720p·10s at the same price keep only the first).
func taskExamplePriceKey(facts map[string]any, amount float64) string {
	parts := make([]string, 0, len(facts)+1)
	for key, value := range facts {
		switch value.(type) {
		case string, bool:
			parts = append(parts, fmt.Sprintf("%s=%v", key, value))
		}
	}
	sort.Strings(parts)
	parts = append(parts, fmt.Sprintf("amount=%.9f", amount))
	return strings.Join(parts, "|")
}

func taskPriceExamplesForUsage(info BillingUsageInfo, rules map[string][]billing_setting.TaskBillingRule) map[string][]TaskPriceExample {
	result := map[string][]TaskPriceExample{}
	for plugin, profile := range info.Plugins {
		if profile.Status != "ready" || len(profile.Examples) == 0 {
			continue
		}
		expression, ok := singleTaskExpression(rules[plugin], profile)
		if !ok {
			continue
		}
		seen := map[string]bool{}
		for _, example := range profile.Examples {
			facts := make(map[string]any, len(example.Facts))
			for key, value := range example.Facts {
				facts[key] = value
			}
			amount, err := evalTaskAmount(expression, profile.Schema, facts)
			if err != nil {
				continue
			}
			key := taskExamplePriceKey(facts, amount)
			if seen[key] {
				continue
			}
			seen[key] = true
			result[plugin] = append(result[plugin], TaskPriceExample{Label: example.Label, Facts: example.Facts, Amount: amount})
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func evalTaskAmount(expression string, schema map[string]jsplugin.UsageFieldSchema, facts map[string]any) (float64, error) {
	raw, _, err := billingexpr.RunExprWithRequest(expression, billingexpr.TokenParams{}, billingexpr.RequestInput{Usage: facts, UsageSchema: schema})
	if err != nil {
		return 0, err
	}
	amount := billingexpr.ExpressionQuota(raw, expression, 1)
	if amount < 0 || amount != amount {
		return 0, fmt.Errorf("invalid task amount")
	}
	return amount, nil
}

// TaskUnitPricing (eflow) is a price per resolution derived from a task rule
// that depends only on resolution and is either exactly linear in the
// requested seconds ("second") or constant in seconds ("call"). Amounts are
// pre-group, like TaskPriceExample.
type TaskUnitPricing struct {
	Unit           string          `json:"unit"`
	Dimension      string          `json:"dimension"`
	SampleQuantity int             `json:"sample_quantity"`
	Rows           []TaskUnitPrice `json:"rows"`
}

type TaskUnitPrice struct {
	Key    string  `json:"key"`
	Amount float64 `json:"amount"`
}

// taskUnitPricingForUsage publishes "price per resolution" when the rule is
// either proportional to `seconds` for every resolution it accepts (checked at
// 1 s and 10 s, unit "second") or does not depend on `seconds` at all
// (unit "call"). Resolutions the rule refuses (e.g. 4k) are left out; a rule
// that also depends on other usage (tokens, input video) or mixes both modes
// keeps the example list instead. Facts other than seconds/resolution come
// from an example without input video, since only text-to-video is offered.
func taskUnitPricingForUsage(info BillingUsageInfo, rules map[string][]billing_setting.TaskBillingRule) *TaskUnitPricing {
	result := []TaskUnitPricing{}
	for plugin, profile := range info.Plugins {
		if profile.Status != "ready" {
			continue
		}
		seconds, okSeconds := profile.Schema["seconds"]
		resolution, okResolution := profile.Schema["resolution"]
		if !okSeconds || seconds.Type != "number" || !okResolution || len(resolution.Enum) == 0 {
			continue
		}
		expression, ok := singleTaskExpression(rules[plugin], profile)
		if !ok {
			continue
		}
		var base map[string]any
		for _, example := range profile.Examples {
			if input, has := example.Facts["video_input"]; has && input != "none" {
				continue
			}
			base = example.Facts
			break
		}
		if base == nil {
			continue
		}
		with := func(key string, value float64) map[string]any {
			facts := make(map[string]any, len(base))
			for name, fact := range base {
				facts[name] = fact
			}
			facts["resolution"], facts["seconds"] = key, value
			return facts
		}
		pricing := TaskUnitPricing{Dimension: "resolution"}
		mode := ""
		valid := true
		for _, key := range resolution.Enum {
			one, err := evalTaskAmount(expression, profile.Schema, with(key, 1))
			if err != nil {
				continue // refused by the rule
			}
			ten, err := evalTaskAmount(expression, profile.Schema, with(key, 10))
			if err != nil || one <= 0 {
				valid = false
				break
			}
			current := ""
			switch {
			case math.Abs(ten-10*one) <= 1e-9*math.Max(1, ten):
				current = "second"
			case math.Abs(ten-one) <= 1e-9*math.Max(1, math.Max(one, ten)):
				current = "call"
			}
			if current == "" || (mode != "" && mode != current) {
				valid = false
				break
			}
			mode = current
			pricing.Rows = append(pricing.Rows, TaskUnitPrice{Key: key, Amount: one})
		}
		if valid && len(pricing.Rows) > 0 {
			if mode == "call" {
				pricing.Unit = "call"
				pricing.SampleQuantity = 1
			} else {
				pricing.Unit = "second"
				pricing.SampleQuantity = 5
			}
			result = append(result, pricing)
		}
	}
	if len(result) != 1 {
		return nil // one plugin per model is the only unambiguous case
	}
	return &result[0]
}

func singleTaskExpression(rules []billing_setting.TaskBillingRule, profile BillingUsageInfo) (string, bool) {
	expression := ""
	for _, rule := range rules {
		if !rule.IsExpression() || rule.ExpressionBillingMode() == billing_setting.BillingModeFlatPrice || strings.TrimSpace(rule.Expression) == "" {
			return "", false
		}
		if rule.Validate(profile.Schema) != nil {
			return "", false
		}
		if expression != "" && expression != rule.Expression {
			return "", false
		}
		expression = rule.Expression
	}
	return expression, expression != ""
}
