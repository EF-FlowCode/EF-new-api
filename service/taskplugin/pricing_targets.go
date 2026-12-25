package taskplugin

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"eflow.local/new-api/pkg/jsplugin"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
	"eflow.local/new-api/setting/billing_setting"
)

// Schema readiness is independent of operational enable switches. This is used
// only to edit explicit task rules, so a paused binding can be priced safely
// before activation; it never authorizes a request or a general u() expression.
func (m *Manager) OfflineTaskPricingUsage(ctx context.Context, channels []model.Channel, state model.TaskPluginSnapshot, sources []model.TaskPluginSourceSnapshot) (map[string]model.BillingUsageInfo, error) {
	handles, failures, err := m.fixedPricingHandles(ctx, state, sources)
	if err != nil {
		return nil, err
	}
	result := map[string]model.BillingUsageInfo{}
	for _, ch := range channels {
		b, found := productionBindingFor(state, ch.Id)
		if !found {
			continue
		}
		for name := range strings.SplitSeq(ch.Models, ",") {
			if name == "" {
				continue
			}
			info := result[name]
			if info.Plugins == nil {
				info.Plugins = map[string]model.BillingUsageInfo{}
			}
			profile := model.BillingUsageInfo{Status: "unavailable", UnresolvedTargets: true}
			if failures[ch.Id] == "" && model.TaskPluginKeyForChannel(ch.Type) == b.Key {
				tail, declared, err := declaredTarget(handles[ch.Id].Meta().Models, name, ch.ModelMapping, editablePriced)
				if err == nil && !declared {
					continue
				}
				if err == nil {
					schema, examples := handles[ch.Id].Meta().UsageForModel(tail)
					profile = model.BillingUsageInfo{Status: "ready", Schema: jsplugin.CloneUsageSchema(schema), Examples: jsplugin.CloneUsageExamples(examples), Sources: []model.BillingUsageSource{{Plugin: b.Key, Version: b.Version, SourceHash: b.SourceHash, Model: tail}}}
				}
			}
			old, exists := info.Plugins[b.Key]
			info.Plugins[b.Key] = mergeBillingUsage(old, profile, exists)
			result[name] = info
		}
	}
	return result, nil
}

// Fixed source identity, not the active registry or channel type, proves a task
// target. This resolver is also usable while a channel or plugin is paused.
// eflow: the source is looked up by the bound hash only: the stored rows the
// caller read, this node's stored-source cache, then the same bytes held
// locally (embedded or uploaded). It never reads storage itself.
func (m *Manager) fixedPricingHandles(ctx context.Context, state model.TaskPluginSnapshot, sources []model.TaskPluginSourceSnapshot) (map[int]*host.Handle, map[int]string, error) {
	handles, failures := map[int]*host.Handle{}, map[int]string{}
	for _, b := range state.Production {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		source := ""
		for _, saved := range sources {
			if saved.SourceHash == b.SourceHash {
				source = saved.Source
				break
			}
		}
		if source == "" {
			if row, ok := m.cachedSource(b.SourceHash); ok {
				source = row.Source
			} else if row, ok := m.localSource(state, b.SourceHash); ok {
				source = row.Source
			}
		}
		if source == "" || sourceHash(source) != b.SourceHash {
			failures[b.ChannelID] = "fixed_source_missing_or_changed"
			continue
		}
		h, err := compileHandle(source)
		if err != nil || h.Identity() != (host.Identity{Key: b.Key, Version: b.Version, SourceHash: b.SourceHash}) {
			failures[b.ChannelID] = "fixed_source_invalid"
			continue
		}
		handles[b.ChannelID] = h
	}
	return handles, failures, nil
}

func declaredPricingTarget(h *host.Handle, name string, mapping *string) (string, bool, error) {
	meta := h.Meta()
	return declaredTarget(meta.Models, name, mapping, livePriced(meta.Key))
}

// pricedFunc reports whether a model name has an explicit task rule for the
// plugin in question. It decides which undeclared names a "*" binding accepts.
type pricedFunc func(name string) bool

func livePriced(plugin string) pricedFunc {
	return func(name string) bool { return billing_setting.HasPluginTaskRule(plugin, name) }
}

// documentPriced reads a candidate pricing document, so a rule being saved is
// schema-checked against the binding it opts into.
func documentPriced(document model.ModelPricingConfig, plugin string) pricedFunc {
	return func(name string) bool {
		raw := document.Models[name]["task_expressions"]
		if len(raw) == 0 {
			return false
		}
		var rules map[string]json.RawMessage
		return json.Unmarshal(raw, &rules) == nil && len(rules[plugin]) > 0
	}
}

// editablePriced lets the pricing editor offer a task rule for any name of a
// "*" binding; it never authorizes a request.
func editablePriced(string) bool { return true }

func declaredTarget(models []string, name string, mapping *string, priced pricedFunc) (string, bool, error) {
	tail, ok := mappedUsageModel(name, mapping)
	if !ok {
		return "", false, fmt.Errorf("invalid_model_mapping")
	}
	if tail == jsplugin.AnyModel {
		return "", false, nil
	}
	canonical, found := boundModelName(models, tail)
	if !found && anyModelTarget(models, tail, priced, name) {
		return tail, true, nil
	}
	return canonical, found, nil
}

// anyModelTarget accepts an undeclared tail through a "*" declaration only when
// the advertised or mapped name has an explicit task rule for the plugin. The
// rule is the opt-in: other names on the same channel (chat models on a shared
// VolcEngine channel) stay ordinary models, and an unpriced name never becomes
// a task that could not be billed.
func anyModelTarget(models []string, tail string, priced pricedFunc, pricingNames ...string) bool {
	if tail == "" || tail == jsplugin.AnyModel || priced == nil || !slices.Contains(models, jsplugin.AnyModel) {
		return false
	}
	for _, name := range append(pricingNames, tail) {
		if name != "" && priced(name) {
			return true
		}
	}
	return false
}

// Config validation uses exactly the same explicit-rule selection as requests.
// Paused bindings can be staged, priced, then enabled; enabling is the gate.
func (m *Manager) ValidatePricingTargets(ctx context.Context, document model.ModelPricingConfig, channels []model.Channel, state model.TaskPluginSnapshot, sources []model.TaskPluginSourceSnapshot, selfUse bool) error {
	if document.TaskPriorityVersion != 1 {
		return nil
	}
	// Compile only the bindings of the enabled channels being checked; a single
	// channel write must not recompile every production plugin.
	checked := map[int]bool{}
	for _, ch := range channels {
		checked[ch.Id] = ch.Status == common.ChannelStatusEnabled
	}
	scoped := state
	scoped.Production = nil
	for _, b := range state.Production {
		if checked[b.ChannelID] {
			scoped.Production = append(scoped.Production, b)
		}
	}
	handles, failures, err := m.fixedPricingHandles(ctx, scoped, sources)
	if err != nil {
		return err
	}
	for _, ch := range channels {
		b, bound := productionBindingFor(state, ch.Id)
		if !bound || ch.Status != common.ChannelStatusEnabled || productionEnabled(state, b) != nil {
			continue
		}
		if model.TaskPluginKeyForChannel(ch.Type) != b.Key {
			return fmt.Errorf("binding_channel_type_mismatch: %d", ch.Id)
		}
		if reason := failures[ch.Id]; reason != "" {
			return fmt.Errorf("%s: %d", reason, ch.Id)
		}
		for name := range strings.SplitSeq(ch.Models, ",") {
			if name == "" {
				continue
			}
			tail, found, err := declaredTarget(handles[ch.Id].Meta().Models, name, ch.ModelMapping, documentPriced(document, b.Key))
			if err != nil {
				return err
			}
			if !found {
				continue
			} // Mixed channels retain ordinary models.
			rule, err := model.SelectConfiguredTaskRule(document, b.Key, name, tail, selfUse)
			if err != nil {
				return err
			}
			schema, _ := handles[ch.Id].Meta().UsageForModel(tail)
			if err := rule.Validate(schema); err != nil {
				return fmt.Errorf("channel %d: %w", ch.Id, err)
			}
		}
	}
	return nil
}
