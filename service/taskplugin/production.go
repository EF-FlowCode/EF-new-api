package taskplugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"eflow.local/new-api/model"
	"eflow.local/new-api/pkg/jsplugin"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
)

type ProductionPrepared struct {
	manager       *Manager
	Handle        *host.Handle
	Identity      host.Identity
	Binding       model.TaskPluginProductionBinding
	UpstreamModel string
	Input         map[string]any
	Descriptor    host.Descriptor
	Facts         map[string]any
	// source is the stored source Handle was compiled from (eflow); it is
	// written with the accepted task.
	source model.TaskPluginSourceSnapshot
}

func (m *Manager) CheckProductionEnabled(ctx context.Context, channelID int) error {
	s, err := m.read(ctx)
	if err != nil {
		return err
	}
	b, found := productionBindingFor(s, channelID)
	if !found {
		return model.ErrTaskPluginDisabled
	}
	return productionEnabled(s, b)
}

func productionBindingFor(s model.TaskPluginSnapshot, channelID int) (model.TaskPluginProductionBinding, bool) {
	for _, b := range s.Production {
		if b.ChannelID == channelID {
			return b, true
		}
	}
	return model.TaskPluginProductionBinding{}, false
}

func productionEnabled(s model.TaskPluginSnapshot, b model.TaskPluginProductionBinding) error {
	if !b.Enabled {
		return model.ErrTaskPluginDisabled
	}
	return model.CheckTaskPluginEnabled(s, model.TaskPluginIdentity{IdentityVersion: 1, APIVersion: 1, Key: b.Key, Version: b.Version, SourceHash: b.SourceHash, Factory: b.Factory})
}

// Execute rechecks the exact binding and switches after preparation/usage and
// immediately before invoking HTTP. It does not retry or select Go fallback.
func (p *ProductionPrepared) Execute(ctx context.Context, executor host.Executor, base string, files map[string]host.File) (host.Response, error) {
	if p == nil || p.manager == nil || p.Handle == nil {
		return host.Response{}, ErrTaskQueryHook
	}
	if err := ctx.Err(); err != nil {
		return host.Response{}, err
	}
	s, err := p.manager.read(ctx)
	if err != nil {
		return host.Response{}, err
	}
	b, found := productionBindingFor(s, p.Binding.ChannelID)
	if !found || b != p.Binding {
		return host.Response{}, model.ErrTaskPluginDisabled
	}
	if err := productionEnabled(s, b); err != nil {
		return host.Response{}, err
	}
	return executor.Execute(ctx, p.Handle, base, p.Descriptor, files)
}

// Preflight applies the executor's local URL policy to the prepared request
// before the send claim (eflow), so a policy rejection can release the
// reservation as unsent instead of waiting for a Root review.
func (p *ProductionPrepared) Preflight(executor host.Executor, base string) error {
	if p == nil || p.Handle == nil {
		return ErrTaskQueryHook
	}
	return executor.Preflight(p.Handle, base, p.Descriptor)
}

func (m *Manager) PrepareProductionSubmit(ctx context.Context, channelID int, input map[string]any) (*ProductionPrepared, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	state, err := m.read(ctx)
	if err != nil {
		return nil, err
	}
	var binding model.TaskPluginProductionBinding
	found := false
	for _, b := range state.Production {
		if b.ChannelID == channelID {
			binding = b
			found = true
			break
		}
	}
	if !found || !binding.Enabled {
		return nil, model.ErrTaskPluginDisabled
	}
	identity := model.TaskPluginIdentity{IdentityVersion: 1, APIVersion: 1, Key: binding.Key, Version: binding.Version, SourceHash: binding.SourceHash, Factory: binding.Factory}
	if err := model.CheckTaskPluginEnabled(state, identity); err != nil {
		return nil, err
	}
	entry := m.view.Load().production[channelID]
	if entry == nil || entry.binding != binding {
		if stale := m.view.Load().staleFor(channelID); stale != nil && stale.binding == binding {
			return nil, ErrBindingStale
		}
		return nil, model.ErrTaskPluginDisabled
	}
	handle := entry.handle
	upstream := stringValue(input["upstreamModel"])
	name, declared, targetErr := declaredPricingTarget(handle, upstream, nil)
	if targetErr != nil {
		return nil, targetErr
	}
	// The route was resolved from the advertised name; its task rule may be
	// keyed by that client name rather than the mapped upstream name.
	if meta := handle.Meta(); !declared && anyModelTarget(meta.Models, upstream, livePriced(meta.Key), stringValue(input["model"])) {
		name, declared = upstream, true
	}
	if !declared {
		return nil, errors.New("model is not declared by the bound plugin")
	}
	// Resolve only against the fixed binding, not the active/global registry.
	// Keep model and requestBody untouched: they identify the client's request.
	input = maps.Clone(input)
	input["upstreamModel"] = name
	if protocol := stringValue(input["publicProtocol"]); protocol != "" {
		if err := decodePublicSubmit(ctx, handle, input, protocol); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrPublicProtocolRequest, err)
		}
	}
	descriptor, err := handle.Build(ctx, "buildSubmitRequest", input)
	if err != nil {
		return nil, ErrTaskQueryHook
	}
	return &ProductionPrepared{manager: m, Handle: handle, Identity: handle.Identity(), Binding: binding, UpstreamModel: name, Input: cloneJSONMap(input), Descriptor: descriptor, source: entry.source}, nil
}

func boundModelName(models []string, name string) (string, bool) {
	if name == "" {
		return "", false
	}
	if slices.Contains(models, name) {
		return name, true
	}
	folded := jsplugin.ASCIIFold(name)
	var match string
	for _, declared := range models {
		if jsplugin.ASCIIFold(declared) == folded {
			if match != "" {
				return "", false
			}
			match = declared
		}
	}
	return match, match != ""
}

func (p *ProductionPrepared) ParseSubmit(ctx context.Context, response host.Response) (map[string]any, error) {
	if p == nil || p.Handle == nil {
		return nil, ErrTaskQueryHook
	}
	result, err := p.Handle.ParseSubmit(ctx, p.Input, response)
	if err != nil {
		return nil, ErrTaskQueryHook
	}
	return result, nil
}

func (p *ProductionPrepared) Usage(ctx context.Context) (map[string]any, error) {
	if p == nil || p.Handle == nil {
		return nil, ErrTaskQueryHook
	}
	facts, err := p.Handle.Usage(ctx, p.UpstreamModel, "extractUsage", p.Input)
	if err == nil {
		p.Facts = facts
	}
	return facts, err
}

func cloneJSONMap(input map[string]any) map[string]any {
	raw, _ := json.Marshal(input)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

func stringValue(v any) string { s, _ := v.(string); return s }

// ProductionBindingRequest pins a channel to one source. eflow: there is no
// built-in/uploaded distinction; source_hash names any stored, embedded or
// uploaded source of the key, version alone resolves the embedded or uploaded
// source with that version (ambiguity requires the hash).
type ProductionBindingRequest struct {
	Key        string `json:"key"`
	Version    string `json:"version,omitempty"`
	SourceHash string `json:"source_hash,omitempty"`
	Enabled    bool   `json:"enabled"`
}

func (r *ProductionBindingRequest) UnmarshalJSON(data []byte) error {
	type request ProductionBindingRequest
	var value request
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	*r = ProductionBindingRequest(value)
	return nil
}

func (m *Manager) BindProduction(ctx context.Context, channelID int, req ProductionBindingRequest) error {
	if channelID <= 0 || model.TaskPluginChannelType(req.Key) == 0 || req.Version == "" && req.SourceHash == "" {
		return errors.New("production binding requires a supported provider, channel and version or source_hash")
	}
	return m.update(ctx, func(s *model.TaskPluginSnapshot) error {
		source, err := m.resolveBindingSource(ctx, s, req.Key, req.Version, req.SourceHash)
		if err != nil {
			return err
		}
		// The source must run on this host before anyone is bound to it.
		h, err := compileHandle(source.Source)
		if err != nil {
			return err
		}
		if h.Identity() != (host.Identity{Key: req.Key, Version: source.Version, SourceHash: source.SourceHash}) {
			return ErrNotFound
		}
		b := model.TaskPluginProductionBinding{ChannelID: channelID, Key: req.Key, Version: source.Version, SourceHash: source.SourceHash, Enabled: req.Enabled,
			Factory: legacyFactory(*s, req.Key, source.Version, source.SourceHash)}
		for i, old := range s.Production {
			if old.ChannelID == channelID {
				s.Production[i] = b
				return nil
			}
		}
		if len(s.Production) >= 64 {
			return errors.New("at most 64 production bindings")
		}
		s.Production = append(s.Production, b)
		return nil
	})
}

func (m *Manager) UnbindProduction(ctx context.Context, channelID int) error {
	return m.update(ctx, func(s *model.TaskPluginSnapshot) error {
		for i, b := range s.Production {
			if b.ChannelID == channelID {
				s.Production = append(s.Production[:i], s.Production[i+1:]...)
				return nil
			}
		}
		return ErrNotFound
	})
}

// ProductionBindings reads every binding with what this node knows about it:
// whether its hash is stored, the embedded plugin of the same key and the
// state this node applies. A binding this node has not refreshed to yet is
// reported as "not_applied".
func (m *Manager) ProductionBindings(ctx context.Context) ([]BindingStatus, error) {
	s, err := m.read(ctx)
	if err != nil {
		return nil, err
	}
	stored := map[string]model.TaskPluginSourceSnapshot{}
	if store, ok := m.store.(SourceStore); ok && len(s.Production) > 0 {
		hashes := make([]string, 0, len(s.Production))
		for _, b := range s.Production {
			hashes = append(hashes, b.SourceHash)
		}
		if stored, err = store.ReadTaskPluginSources(ctx, hashes); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
	}
	out := m.bindingStatuses(s, stored)
	v := m.view.Load()
	for i := range out {
		b := s.Production[i]
		switch {
		case v.production[b.ChannelID] != nil && v.production[b.ChannelID].binding == b:
			out[i].State = "running"
		case v.stale[b.ChannelID] != nil && v.stale[b.ChannelID].binding == b:
			out[i].State, out[i].Reason = "stale", v.stale[b.ChannelID].reason
			out[i].Hint = staleHint(out[i].Reason)
		case v.revision == s.Revision:
			out[i].State = "paused"
		default:
			out[i].State = "not_applied"
		}
	}
	return out, nil
}

func (m *Manager) ProductionHandle(channelID int) (*host.Handle, model.TaskPluginProductionBinding, bool) {
	v := m.view.Load()
	if v == nil {
		return nil, model.TaskPluginProductionBinding{}, false
	}
	b, ok := v.production[channelID]
	if !ok {
		return nil, model.TaskPluginProductionBinding{}, false
	}
	return b.handle, b.binding, true
}
