package taskplugin

import (
	"fmt"
	"sort"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
)

// eflow: production binding health.
//
// A production binding pins one stored source hash (see sources.go). It stops
// routing new submissions only when that source is missing from storage and
// from this process, or does not compile on this host (a plugin needing a host
// capability this binary lacks, possible while an older slot overlaps a newer
// one). Other bindings keep running and nothing is rebound automatically.
//
// Tasks already accepted are unaffected: polling, settlement, recovery and
// content download use the source snapshot stored with each task.

const (
	StaleReasonSourceMissing    = "source_missing"
	StaleReasonCompileFailed    = "compile_failed"
	StaleReasonIdentityMismatch = "identity_mismatch"
)

// ErrBindingStale wraps ErrTaskPluginDisabled so every existing fail-closed
// check (public route fencing, local poll errors) keeps treating it as off.
var ErrBindingStale = fmt.Errorf("%w: the bound plugin source cannot run on this node; an administrator must check the channel binding", model.ErrTaskPluginDisabled)

// BindingStaleMessage is the API client error for a stale binding.
const BindingStaleMessage = "Task plugin binding cannot run on this node; an administrator must check the channel binding"

type staleBinding struct {
	binding model.TaskPluginProductionBinding
	reason  string
	// handle only selects native status-query routes: the stored source when
	// it compiled, otherwise this binary's embedded plugin. Each task's own
	// stored source re-validates and renders the route.
	handle *host.Handle
}

// BindingStatus describes one production binding as this node applies it.
type BindingStatus struct {
	ChannelID  int    `json:"channel_id"`
	Key        string `json:"key"`
	Version    string `json:"version"`
	SourceHash string `json:"source_hash"`
	Enabled    bool   `json:"enabled"`
	// SourceStored is whether the bound hash is in the source store.
	SourceStored bool `json:"source_stored"`
	// State is "running", "paused" (binding, plugin or master switch off) or
	// "stale" (see Reason).
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// Builtin* is this binary's embedded plugin of the same key, if any.
	BuiltinVersion    string `json:"builtin_version,omitempty"`
	BuiltinSourceHash string `json:"builtin_source_hash,omitempty"`
	// UpgradeAvailable means the embedded plugin differs from the bound one.
	// Bindings never follow it on their own; a release upgrades them after its
	// traffic switch once billing replay passed or the change was accepted.
	UpgradeAvailable bool   `json:"upgrade_available"`
	Hint             string `json:"hint,omitempty"`
}

// StaleBindingStatus tells Root which channel cannot run and how to fix it.
type StaleBindingStatus struct {
	ChannelID         int    `json:"channel_id"`
	Key               string `json:"key"`
	Reason            string `json:"reason"`
	BoundVersion      string `json:"bound_version"`
	BoundSourceHash   string `json:"bound_source_hash"`
	BuiltinVersion    string `json:"builtin_version,omitempty"`
	BuiltinSourceHash string `json:"builtin_source_hash,omitempty"`
	Hint              string `json:"hint"`
}

func staleHint(reason string) string {
	switch reason {
	case StaleReasonSourceMissing:
		return "the bound source is neither stored nor embedded in this binary; rebind the channel with PUT /api/plugin/task/runtime/production/bindings/:channel_id to a stored source_hash (see builtin_source_hash), it is never switched automatically"
	case StaleReasonCompileFailed:
		return "the bound source does not compile on this binary (it needs a newer host); finish the release that introduced it, or rebind the channel to a source this binary runs"
	default:
		return "the stored source does not match the binding's key/version; rebind the channel by source_hash"
	}
}

// bindingStatuses reports every snapshot binding. sources holds the stored
// (or just stored) sources found for their hashes.
func (m *Manager) bindingStatuses(s model.TaskPluginSnapshot, sources map[string]model.TaskPluginSourceSnapshot) []BindingStatus {
	out := make([]BindingStatus, 0, len(s.Production))
	for _, b := range s.Production {
		_, stored := sources[b.SourceHash]
		status := BindingStatus{ChannelID: b.ChannelID, Key: b.Key, Version: b.Version, SourceHash: b.SourceHash, Enabled: b.Enabled, SourceStored: stored, State: "running"}
		if builtin, ok := m.builtinFor(b.Key); ok {
			status.BuiltinVersion, status.BuiltinSourceHash = builtin.Version, builtin.SourceHash
			status.UpgradeAvailable = builtin.SourceHash != b.SourceHash
		}
		out = append(out, status)
	}
	return out
}

// finishBindingStatuses fills the applied state once routing is decided.
func (v *runtimeView) finishBindingStatuses() {
	for i := range v.bindings {
		b := &v.bindings[i]
		switch {
		case v.stale[b.ChannelID] != nil:
			b.State, b.Reason = "stale", v.stale[b.ChannelID].reason
			b.Hint = staleHint(b.Reason)
		case v.production[b.ChannelID] == nil:
			b.State = "paused"
		}
	}
}

func (v *runtimeView) bindingStatus() []BindingStatus {
	out := append([]BindingStatus{}, v.bindings...)
	sort.Slice(out, func(i, j int) bool { return out[i].ChannelID < out[j].ChannelID })
	return out
}

func (v *runtimeView) staleStatus() []StaleBindingStatus {
	out := make([]StaleBindingStatus, 0, len(v.stale))
	for _, b := range v.bindings {
		if b.State != "stale" {
			continue
		}
		out = append(out, StaleBindingStatus{ChannelID: b.ChannelID, Key: b.Key, Reason: b.Reason, BoundVersion: b.Version, BoundSourceHash: b.SourceHash, BuiltinVersion: b.BuiltinVersion, BuiltinSourceHash: b.BuiltinSourceHash, Hint: b.Hint})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ChannelID < out[j].ChannelID })
	return out
}

// staleFor reports whether channelID's enabled binding is held back.
func (v *runtimeView) staleFor(channelID int) *staleBinding {
	if v == nil {
		return nil
	}
	return v.stale[channelID]
}

func logStaleBindings(v *runtimeView) {
	issues := v.staleStatus()
	if len(issues) == 0 {
		return
	}
	parts := make([]string, 0, len(issues))
	for _, s := range issues {
		parts = append(parts, fmt.Sprintf("channel %d %s bound %s@%s (%s)", s.ChannelID, s.Key, s.BoundVersion, shortHash(s.BoundSourceHash), s.Reason))
	}
	common.SysError("task plugin production bindings cannot run on this node: " + strings.Join(parts, "; "))
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

// BoundProductionKey reports the plugin key of channelID's enabled production
// binding in the applied view, including a stale one. Stale bindings stop new
// submissions but are not "turned off": stored results stay current records.
func (m *Manager) BoundProductionKey(channelID int) (string, bool) {
	v := m.view.Load()
	if v == nil {
		return "", false
	}
	if b := v.production[channelID]; b != nil {
		return b.binding.Key, true
	}
	if s := v.stale[channelID]; s != nil {
		return s.binding.Key, true
	}
	return "", false
}
