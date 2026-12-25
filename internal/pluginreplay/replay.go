// Package pluginreplay compares two versions of a task plugin by replaying
// recorded upstream samples through both and pricing the facts each one
// extracts with the current pricing document (eflow).
//
// It never performs network I/O or touches a database: plugin hooks run in the
// sandboxed runtime, pricing comes from the supplied option snapshot. A release
// uses it to decide whether a production binding may follow a changed embedded
// plugin automatically (scripts/release, task_plugin_equivalence).
package pluginreplay

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"eflow.local/new-api/model"
	"eflow.local/new-api/pkg/billingexpr"
	"eflow.local/new-api/pkg/jsplugin"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
	"eflow.local/new-api/service"
)

// Case is one recorded interaction. Input is the host context given to
// extractUsage (requestBody, model, upstreamModel); Task is a provider task
// body given to parseTaskResult and extractUsageOnComplete.
type Case struct {
	Name  string         `json:"name"`
	Model string         `json:"model"`
	Input map[string]any `json:"input,omitempty"`
	Task  map[string]any `json:"task,omitempty"`
}

type Fixture struct {
	Cases []Case `json:"cases"`
}

type Channel struct {
	ID           int     `json:"id"`
	Type         int     `json:"type"`
	Status       int     `json:"status"`
	Models       string  `json:"models"`
	ModelMapping *string `json:"model_mapping"`
}

type Binding struct {
	ChannelID  int    `json:"channel_id"`
	Key        string `json:"key"`
	Version    string `json:"version"`
	SourceHash string `json:"source_hash"`
	Enabled    any    `json:"enabled"`
}

// Plugin is one changed plugin: the bound (old) source and the candidate
// (new) one. Either may be empty for an added or removed plugin.
type Plugin struct {
	Key string `json:"key"`
	Old string `json:"old"`
	New string `json:"new"`
}

type Input struct {
	Plugins  []Plugin           `json:"plugins"`
	Fixtures map[string]Fixture `json:"fixtures"`
	Pricing  map[string]string  `json:"pricing"`
	Channels []Channel          `json:"channels"`
	Bindings []Binding          `json:"bindings"`
}

// Outcome is what one plugin version produced for one case and model.
type Outcome struct {
	Usage           any                `json:"usage,omitempty"`
	UsageError      string             `json:"usage_error,omitempty"`
	Result          any                `json:"result,omitempty"`
	ResultError     string             `json:"result_error,omitempty"`
	Completion      any                `json:"completion,omitempty"`
	CompletionError string             `json:"completion_error,omitempty"`
	Ratios          map[string]float64 `json:"ratios,omitempty"`
	RatiosError     string             `json:"ratios_error,omitempty"`
	RuleSource      string             `json:"rule_source,omitempty"`
	Amount          *float64           `json:"amount,omitempty"`
	Quota           *int               `json:"quota,omitempty"`
	PriceError      string             `json:"price_error,omitempty"`
}

type CaseReport struct {
	Case      string   `json:"case"`
	Model     string   `json:"model"`
	Upstream  string   `json:"upstream_model"`
	Old       Outcome  `json:"old"`
	New       Outcome  `json:"new"`
	Equal     bool     `json:"equal"`
	Different []string `json:"different,omitempty"`
}

type MetaDiff struct {
	Field string `json:"field"`
	Old   any    `json:"old"`
	New   any    `json:"new"`
}

type PluginReport struct {
	Key        string `json:"key"`
	OldVersion string `json:"old_version,omitempty"`
	OldHash    string `json:"old_hash,omitempty"`
	NewVersion string `json:"new_version,omitempty"`
	NewHash    string `json:"new_hash,omitempty"`
	// Verdict: equivalent (billing replay identical), different (needs an
	// explicit acceptance) or blocked (cannot be upgraded at all).
	Verdict string   `json:"verdict"`
	Reasons []string `json:"reasons,omitempty"`
	// Notes are pre-existing conditions that do not affect the verdict.
	Notes    []string     `json:"notes,omitempty"`
	Meta     []MetaDiff   `json:"meta,omitempty"`
	Cases    []CaseReport `json:"cases"`
	Samples  int          `json:"samples"`
	Bindings []int        `json:"bindings,omitempty"`
}

type Report struct {
	Plugins []PluginReport `json:"plugins"`
}

const (
	VerdictEquivalent = "equivalent"
	VerdictDifferent  = "different"
	VerdictBlocked    = "blocked"
)

type pricing struct {
	document     model.ModelPricingConfig
	selfUse      bool
	quotaPerUnit float64
}

func loadPricing(options map[string]string) (pricing, error) {
	p := pricing{quotaPerUnit: 500000, document: model.ModelPricingConfig{Models: map[string]map[string]json.RawMessage{}}}
	if raw := options["ModelPricing"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &p.document); err != nil {
			return p, fmt.Errorf("decode ModelPricing: %w", err)
		}
	}
	if raw := options["QuotaPerUnit"]; raw != "" {
		if value, err := strconv.ParseFloat(raw, 64); err == nil && value > 0 {
			p.quotaPerUnit = value
		}
	}
	p.selfUse = options["SelfUseModeEnabled"] == "true"
	return p, nil
}

// Run compares every plugin in the input.
func Run(ctx context.Context, in Input) (Report, error) {
	prices, err := loadPricing(in.Pricing)
	if err != nil {
		return Report{}, err
	}
	report := Report{Plugins: []PluginReport{}}
	plugins := append([]Plugin(nil), in.Plugins...)
	sort.Slice(plugins, func(i, j int) bool { return plugins[i].Key < plugins[j].Key })
	for _, p := range plugins {
		report.Plugins = append(report.Plugins, comparePlugin(ctx, p, in, prices))
	}
	return report, nil
}

func comparePlugin(ctx context.Context, p Plugin, in Input, prices pricing) PluginReport {
	r := PluginReport{Key: p.Key, Cases: []CaseReport{}}
	for _, b := range in.Bindings {
		if b.Key == p.Key {
			r.Bindings = append(r.Bindings, b.ChannelID)
		}
	}
	sort.Ints(r.Bindings)
	block := func(reason string) PluginReport {
		r.Verdict = VerdictBlocked
		r.Reasons = append(r.Reasons, reason)
		return r
	}
	var oldH, newH *host.Handle
	var err error
	if p.Old != "" {
		if oldH, err = host.Compile(p.Old); err != nil {
			return block("bound source does not compile: " + err.Error())
		}
		r.OldVersion, r.OldHash = oldH.Identity().Version, oldH.Identity().SourceHash
	}
	if p.New == "" {
		return block("candidate removes the plugin")
	}
	if newH, err = host.Compile(p.New); err != nil {
		return block("candidate source does not compile: " + err.Error())
	}
	r.NewVersion, r.NewHash = newH.Identity().Version, newH.Identity().SourceHash
	if newH.Identity().Key != p.Key || oldH != nil && oldH.Identity().Key != p.Key {
		return block("plugin key changed")
	}
	if oldH == nil {
		r.Verdict = VerdictEquivalent
		r.Reasons = append(r.Reasons, "new plugin; no binding to upgrade")
		return r
	}
	oldMeta, newMeta := oldH.Meta(), newH.Meta()
	r.Meta = metaDiff(oldMeta, newMeta)
	fixture := in.Fixtures[p.Key]
	r.Samples = len(fixture.Cases)
	different := false
	for _, d := range r.Meta {
		switch d.Field {
		case "models", "usageSchema", "usageProfiles", "apiVersion", "fetchMode":
			different = true
			r.Reasons = append(r.Reasons, "meta."+d.Field+" changed")
		}
	}
	if len(fixture.Cases) == 0 && oldH.Identity().SourceHash != newH.Identity().SourceHash {
		different = true
		r.Reasons = append(r.Reasons, "no recorded samples for this plugin; billing replay impossible")
	}
	for _, target := range replayTargets(p.Key, fixture, in, oldMeta, newMeta, prices) {
		cr := CaseReport{Case: target.c.Name, Model: target.model, Upstream: target.upstream}
		cr.Old = replay(ctx, oldH, p.Key, target, prices)
		cr.New = replay(ctx, newH, p.Key, target, prices)
		cr.Different = outcomeDiff(cr.Old, cr.New)
		cr.Equal = len(cr.Different) == 0
		if !cr.Equal {
			different = true
			r.Reasons = append(r.Reasons, fmt.Sprintf("case %q (%s) differs: %s", cr.Case, cr.Model, strings.Join(cr.Different, ", ")))
		}
		r.Cases = append(r.Cases, cr)
	}
	// Current pricing must still validate against the candidate schema for
	// every bound model; otherwise the upgrade would break submissions.
	problems, notes := pricingProblems(p.Key, in, oldMeta, newMeta, prices)
	r.Notes = notes
	for _, problem := range problems {
		r.Reasons = append(r.Reasons, problem)
		r.Verdict = VerdictBlocked
	}
	if r.Verdict == VerdictBlocked {
		return r
	}
	r.Verdict = VerdictEquivalent
	if different {
		r.Verdict = VerdictDifferent
	}
	return r
}

type target struct {
	c        Case
	model    string
	upstream string
}

// replayTargets runs every sample as recorded and, for each model a bound
// channel advertises, every request sample again under that model name so the
// priced names of production are replayed too.
func replayTargets(key string, fixture Fixture, in Input, oldMeta, newMeta jsplugin.Meta, prices pricing) []target {
	out := []target{}
	for _, c := range fixture.Cases {
		upstream := c.Model
		if v, ok := c.Input["upstreamModel"].(string); ok && v != "" {
			upstream = v
		}
		out = append(out, target{c: c, model: c.Model, upstream: upstream})
	}
	seen := map[string]bool{}
	for _, name := range boundModels(key, in) {
		if seen[name[0]+"\x00"+name[1]] {
			continue
		}
		seen[name[0]+"\x00"+name[1]] = true
		if !declares(oldMeta, key, name, prices) && !declares(newMeta, key, name, prices) {
			continue
		}
		for _, c := range fixture.Cases {
			if c.Input == nil || c.Model == name[0] {
				continue
			}
			out = append(out, target{c: c, model: name[0], upstream: name[1]})
		}
	}
	return out
}

// boundModels lists (advertised, mapped tail) pairs of channels bound to key.
func boundModels(key string, in Input) [][2]string {
	bound := map[int]bool{}
	for _, b := range in.Bindings {
		if b.Key == key {
			bound[b.ChannelID] = true
		}
	}
	out := [][2]string{}
	for _, ch := range in.Channels {
		if !bound[ch.ID] {
			continue
		}
		for _, name := range strings.Split(ch.Models, ",") {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			out = append(out, [2]string{name, mappedTail(name, ch.ModelMapping)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0]+out[i][1] < out[j][0]+out[j][1] })
	return out
}

func mappedTail(name string, raw *string) string {
	if raw == nil || *raw == "" {
		return name
	}
	var mapping map[string]string
	if json.Unmarshal([]byte(*raw), &mapping) != nil {
		return name
	}
	seen := map[string]bool{name: true}
	for {
		next := mapping[name]
		if next == "" || next == name || seen[next] {
			return name
		}
		seen[next] = true
		name = next
	}
}

func declares(meta jsplugin.Meta, key string, name [2]string, prices pricing) bool {
	for _, declared := range meta.Models {
		if jsplugin.ASCIIFold(declared) == jsplugin.ASCIIFold(name[1]) {
			return true
		}
	}
	for _, declared := range meta.Models {
		if declared == jsplugin.AnyModel {
			return hasTaskRule(prices.document, key, name[0]) || hasTaskRule(prices.document, key, name[1])
		}
	}
	return false
}

func hasTaskRule(document model.ModelPricingConfig, plugin, name string) bool {
	raw := document.Models[name]["task_expressions"]
	if len(raw) == 0 {
		return false
	}
	var rules map[string]json.RawMessage
	return json.Unmarshal(raw, &rules) == nil && len(rules[plugin]) > 0
}

func replay(ctx context.Context, h *host.Handle, key string, t target, prices pricing) Outcome {
	var o Outcome
	schema, _ := h.Meta().UsageForModel(t.upstream)
	var facts map[string]any
	if t.c.Input != nil {
		input := cloneMap(t.c.Input)
		input["model"], input["upstreamModel"] = t.model, t.upstream
		if body, ok := input["requestBody"].(map[string]any); ok && body["model"] != nil {
			body = cloneMap(body)
			body["model"] = t.upstream
			input["requestBody"] = body
		}
		var err error
		facts, err = h.Usage(ctx, t.upstream, "extractUsage", input)
		if err != nil {
			o.UsageError = errorClass(h, err)
		} else {
			o.Usage = facts
			o.Ratios, err = service.TaskPluginProviderRatios(key, t.upstream, facts)
			if err != nil {
				o.Ratios, o.RatiosError = nil, err.Error()
			}
			o.RuleSource, o.Amount, o.Quota, o.PriceError = price(prices, key, t.model, t.upstream, schema, facts, o.Ratios)
		}
	}
	if t.c.Task != nil {
		query := map[string]any{"model": t.model, "upstreamModel": t.upstream, "taskId": "replay-task"}
		if t.c.Input != nil {
			if body, ok := t.c.Input["requestBody"]; ok {
				query["requestBody"] = body
			}
		}
		row, err := h.ParseTask(ctx, query, host.Response{Status: 200, Body: t.c.Task})
		if err != nil {
			o.ResultError = errorClass(h, err)
		} else {
			o.Result = row
			completion, err := h.Usage(ctx, t.upstream, "extractUsageOnComplete", query, row, t.c.Task)
			if err != nil {
				o.CompletionError = errorClass(h, err)
			} else {
				o.Completion = completion
			}
		}
	}
	return o
}

// price selects the rule exactly like submission does for an advertised name
// and its mapped tail and evaluates it at group ratio 1. Legacy model prices
// are not re-derived here; their ratios and facts are still compared.
func price(prices pricing, key, name, tail string, schema map[string]jsplugin.UsageFieldSchema, facts map[string]any, ratios map[string]float64) (string, *float64, *int, string) {
	rule, err := model.SelectConfiguredTaskRule(prices.document, key, name, tail, prices.selfUse)
	if err != nil {
		return "", nil, nil, err.Error()
	}
	if err := rule.Validate(schema); err != nil {
		return rule.Source, nil, nil, err.Error()
	}
	if rule.IsExpression() {
		raw, _, err := billingexpr.RunExprWithRequest(rule.Expression, billingexpr.TokenParams{}, billingexpr.RequestInput{Usage: cloneMap(facts), UsageSchema: jsplugin.CloneUsageSchema(schema)})
		if err != nil {
			return rule.Source, nil, nil, err.Error()
		}
		amount := billingexpr.ExpressionQuota(raw, rule.Expression, 1)
		if amount < 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
			return rule.Source, nil, nil, "invalid amount"
		}
		base := billingexpr.ExpressionQuota(raw, rule.Expression, prices.quotaPerUnit)
		quota, err := service.TaskPluginQuota(int(base), ratios)
		if err != nil {
			return rule.Source, &amount, nil, err.Error()
		}
		return rule.Source, &amount, &quota, ""
	}
	if rule.Rule != nil {
		base, err := rule.Rule.BaseQuota(prices.quotaPerUnit, 1)
		if err != nil {
			return rule.Source, nil, nil, err.Error()
		}
		quota := base
		if rule.Rule.Dimensions != "none" {
			if quota, err = service.TaskPluginQuota(base, ratios); err != nil {
				return rule.Source, nil, nil, err.Error()
			}
		}
		return rule.Source, nil, &quota, ""
	}
	return rule.Source, nil, nil, ""
}

// pricingProblems checks every bound model's selected rule against the
// candidate's usage schema, as the control plane does when a binding moves.
// Only a regression blocks: a rule that already fails with the bound version
// (an unpriced model the channel advertises) is a pre-existing note.
func pricingProblems(key string, in Input, old, new jsplugin.Meta, prices pricing) (problems, notes []string) {
	if prices.document.TaskPriorityVersion != 1 {
		return nil, nil
	}
	validate := func(meta jsplugin.Meta, name [2]string) error {
		rule, err := model.SelectConfiguredTaskRule(prices.document, key, name[0], name[1], prices.selfUse)
		if err == nil {
			schema, _ := meta.UsageForModel(name[1])
			err = rule.Validate(schema)
		}
		return err
	}
	for _, name := range boundModels(key, in) {
		if !declares(new, key, name, prices) {
			continue
		}
		err := validate(new, name)
		if err == nil {
			continue
		}
		if declares(old, key, name, prices) && validate(old, name) != nil {
			notes = append(notes, fmt.Sprintf("pricing for %s (%s) already fails with the bound version: %v", name[0], name[1], err))
			continue
		}
		problems = append(problems, fmt.Sprintf("pricing for %s (%s) does not validate against the candidate: %v", name[0], name[1], err))
	}
	return problems, notes
}

func metaDiff(old, new jsplugin.Meta) []MetaDiff {
	fields := []struct {
		name     string
		old, new any
	}{
		{"version", old.Version, new.Version},
		{"apiVersion", old.APIVersion, new.APIVersion},
		{"models", old.Models, new.Models},
		{"usageSchema", old.UsageSchema, new.UsageSchema},
		{"usageProfiles", old.UsageProfiles, new.UsageProfiles},
		{"usageExamples", old.UsageExamples, new.UsageExamples},
		{"fetchMode", old.FetchMode, new.FetchMode},
		{"protocols", old.Protocols, new.Protocols},
		{"routes", old.Routes, new.Routes},
		{"channelTypes", old.ChannelTypes, new.ChannelTypes},
		{"allowedHosts", old.AllowedHosts, new.AllowedHosts},
		{"auth", old.Auth, new.Auth},
	}
	out := []MetaDiff{}
	for _, f := range fields {
		a, b := normalize(f.old), normalize(f.new)
		if !reflect.DeepEqual(a, b) {
			out = append(out, MetaDiff{Field: f.name, Old: a, New: b})
		}
	}
	return out
}

// outcomeDiff names the outcome fields (usage, result, ratios, amount, ...)
// that differ, plus the differing keys inside usage/result/completion/ratios.
func outcomeDiff(a, b Outcome) []string {
	left, _ := normalize(a).(map[string]any)
	right, _ := normalize(b).(map[string]any)
	fields := map[string]bool{}
	for k := range left {
		fields[k] = true
	}
	for k := range right {
		fields[k] = true
	}
	out := []string{}
	for field := range fields {
		if reflect.DeepEqual(left[field], right[field]) {
			continue
		}
		l, lok := left[field].(map[string]any)
		r, rok := right[field].(map[string]any)
		if !lok || !rok {
			out = append(out, field)
			continue
		}
		keys := map[string]bool{}
		for k := range l {
			keys[k] = true
		}
		for k := range r {
			keys[k] = true
		}
		for k := range keys {
			if !reflect.DeepEqual(l[k], r[k]) {
				out = append(out, field+"."+k)
			}
		}
	}
	sort.Strings(out)
	return out
}

func normalize(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out any
	_ = json.Unmarshal(raw, &out)
	return out
}

func cloneMap(in map[string]any) map[string]any {
	out, _ := normalize(in).(map[string]any)
	if out == nil {
		out = map[string]any{}
	}
	return out
}

// errorClass keeps a hook error comparable across versions: the runtime
// prefixes "plugin key@version" and JS positions shift with any edit, so both
// are masked; the plugin's own message is compared. Samples hold no user data.
func errorClass(h *host.Handle, err error) string {
	message := strings.ReplaceAll(err.Error(), "@"+h.Identity().Version+" ", "@{version} ")
	return sourcePosition.ReplaceAllString(message, ":{pos}")
}

var sourcePosition = regexp.MustCompile(`:\d+:\d+`)

// Equivalence rule summary used by documentation and the release tool.
const Rule = "equivalent when every replayed sample yields identical usage facts, task results, completion facts, provider ratios and priced amount/quota, and models/usageSchema/usageProfiles/apiVersion/fetchMode are unchanged; blocked when the candidate removes, fails to compile or invalidates current pricing of a bound model"
