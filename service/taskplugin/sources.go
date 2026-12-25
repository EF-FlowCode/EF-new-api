package taskplugin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"

	"eflow.local/new-api/model"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
)

// eflow: production bindings run stored source by hash.
//
// The binary's embedded plugins are only a seed: a serving process stores them
// in task_plugin_source_snapshots at startup, and a production binding names
// one stored hash. Every node compiles that stored source, so a release that
// edits plugins/tasks/<key>/plugin.js keeps existing bindings on their old
// bytes, both blue-green slots run the same version, and a rollback is just the
// binding pointing at the previous hash. A release upgrades bindings only after
// its traffic switch (scripts/release, task_plugin_equivalence).

// SourceStore is implemented by stores that persist the content-addressed
// source table. Stores without it (tests, unauthenticated route probes) see
// every bound source as missing.
type SourceStore interface {
	ReadTaskPluginSources(context.Context, []string) (map[string]model.TaskPluginSourceSnapshot, error)
	SeedTaskPluginSources(context.Context, []model.TaskPluginSourceSnapshot) (int, error)
}

// BuiltinPlugin is one plugin embedded in this binary.
type BuiltinPlugin struct {
	Key        string `json:"key"`
	Version    string `json:"version"`
	SourceHash string `json:"source_hash"`
}

type builtinSet struct {
	byKey   map[string]model.TaskPluginSourceSnapshot
	byHash  map[string]model.TaskPluginSourceSnapshot
	handles map[string]*host.Handle
}

func snapshotOf(source string) (model.TaskPluginSourceSnapshot, *host.Handle, error) {
	h, err := compileHandle(source)
	if err != nil {
		return model.TaskPluginSourceSnapshot{}, nil, err
	}
	id := h.Identity()
	s := model.TaskPluginSourceSnapshot{SourceHash: id.SourceHash, Key: id.Key, Version: id.Version, APIVersion: h.Meta().APIVersion, Source: source}
	if !s.Valid() {
		return model.TaskPluginSourceSnapshot{}, nil, model.ErrTaskPluginIdentity
	}
	return s, h, nil
}

// builtins compiles the embedded plugins once. A plugin that does not compile
// is left out; the embedded registry already refuses to start with one.
func (m *Manager) builtins() builtinSet {
	m.builtinOnce.Do(func() {
		set := builtinSet{byKey: map[string]model.TaskPluginSourceSnapshot{}, byHash: map[string]model.TaskPluginSourceSnapshot{}, handles: map[string]*host.Handle{}}
		for key, source := range m.factories {
			s, h, err := snapshotOf(source)
			if err != nil || s.Key != key {
				continue
			}
			set.byKey[key] = s
			set.byHash[s.SourceHash] = s
			set.handles[key] = h
		}
		m.builtin = set
	})
	return m.builtin
}

// builtinHandle is only used to recognise a stale binding's native status
// routes; each task re-validates them with its own stored source.
func (m *Manager) builtinHandle(key string) *host.Handle {
	return m.builtins().handles[key]
}

// Builtins lists the embedded plugins of this binary by key.
func (m *Manager) Builtins() []BuiltinPlugin {
	set := m.builtins()
	out := make([]BuiltinPlugin, 0, len(set.byKey))
	for _, s := range set.byKey {
		out = append(out, BuiltinPlugin{Key: s.Key, Version: s.Version, SourceHash: s.SourceHash})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func (m *Manager) builtinFor(key string) (model.TaskPluginSourceSnapshot, bool) {
	s, ok := m.builtins().byKey[key]
	return s, ok
}

// SeedBuiltins stores every embedded plugin's source. Idempotent and safe for
// several processes starting at once; it changes no binding.
func (m *Manager) SeedBuiltins(ctx context.Context) (int, error) {
	store, ok := m.store.(SourceStore)
	if !ok {
		return 0, nil
	}
	set := m.builtins()
	rows := make([]model.TaskPluginSourceSnapshot, 0, len(set.byHash))
	for _, s := range set.byHash {
		rows = append(rows, s)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].SourceHash < rows[j].SourceHash })
	inserted, err := store.SeedTaskPluginSources(ctx, rows)
	if err != nil {
		return 0, err
	}
	for _, s := range rows {
		m.sourceCache.Store(s.SourceHash, s)
	}
	return inserted, nil
}

// localSource finds bytes with this hash that this process already holds: an
// embedded plugin, an uploaded version or a shadow binding's copy. Only used to
// store a source that is missing, never instead of the stored one.
func (m *Manager) localSource(s model.TaskPluginSnapshot, hash string) (model.TaskPluginSourceSnapshot, bool) {
	if row, ok := m.builtins().byHash[hash]; ok {
		return row, true
	}
	candidates := []string{}
	for _, p := range s.Plugins {
		if p.SourceHash == hash {
			candidates = append(candidates, p.Source)
		}
	}
	for _, b := range s.Bindings {
		if b.SourceHash == hash && b.FactorySource != "" {
			candidates = append(candidates, b.FactorySource)
		}
	}
	for _, source := range candidates {
		if sourceHash(source) != hash {
			continue
		}
		if row, _, err := snapshotOf(source); err == nil {
			return row, true
		}
	}
	return model.TaskPluginSourceSnapshot{}, false
}

// loadSources returns stored source for each hash. A hash the store lacks but
// this process holds the same bytes for is stored first, which is how bindings
// made before the source store are migrated: pending=true queues it on the
// snapshot for the caller's control-plane transaction, otherwise it is written
// at once. Hashes found nowhere are absent from the result.
func (m *Manager) loadSources(ctx context.Context, s *model.TaskPluginSnapshot, hashes []string, pending bool) (map[string]model.TaskPluginSourceSnapshot, error) {
	out := map[string]model.TaskPluginSourceSnapshot{}
	for _, row := range s.NewSources {
		out[row.SourceHash] = row
	}
	missing := []string{}
	for _, hash := range hashes {
		if _, ok := out[hash]; ok {
			continue
		}
		if cached, ok := m.sourceCache.Load(hash); ok {
			out[hash] = cached.(model.TaskPluginSourceSnapshot)
			continue
		}
		if !slices.Contains(missing, hash) {
			missing = append(missing, hash)
		}
	}
	if len(missing) == 0 {
		return out, nil
	}
	store, hasStore := m.store.(SourceStore)
	stored := map[string]model.TaskPluginSourceSnapshot{}
	if hasStore {
		var err error
		if stored, err = store.ReadTaskPluginSources(ctx, missing); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
	}
	seed := []model.TaskPluginSourceSnapshot{}
	for _, hash := range missing {
		if row, ok := stored[hash]; ok {
			m.sourceCache.Store(hash, row)
			out[hash] = row
			continue
		}
		if row, ok := m.localSource(*s, hash); ok {
			seed = append(seed, row)
			out[hash] = row
		}
	}
	if len(seed) == 0 {
		return out, nil
	}
	if pending {
		s.NewSources = append(s.NewSources, seed...)
		return out, nil
	}
	if !hasStore {
		return out, nil
	}
	if _, err := store.SeedTaskPluginSources(ctx, seed); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	for _, row := range seed {
		m.sourceCache.Store(row.SourceHash, row)
	}
	return out, nil
}

// cachedSource is the process-local view used by paths that must not read
// storage (public routing, fencing). It never invents a missing source.
func (m *Manager) cachedSource(hash string) (model.TaskPluginSourceSnapshot, bool) {
	if row, ok := m.sourceCache.Load(hash); ok {
		return row.(model.TaskPluginSourceSnapshot), true
	}
	if row, ok := m.builtins().byHash[hash]; ok {
		return row, true
	}
	return model.TaskPluginSourceSnapshot{}, false
}

// legacyFactory is the provenance written for older binaries: false only when
// an uploaded version carries these exact bytes.
func legacyFactory(s model.TaskPluginSnapshot, key, version, hash string) bool {
	for _, p := range s.Plugins {
		if p.Key == key && p.Version == version && p.SourceHash == hash {
			return false
		}
	}
	return true
}

// resolveBindingSource picks the source a bind request names: an explicit
// hash (stored, embedded or uploaded), otherwise the embedded or uploaded
// version with that version string. Several different sources for one version
// require the hash.
func (m *Manager) resolveBindingSource(ctx context.Context, s *model.TaskPluginSnapshot, key, version, hash string) (model.TaskPluginSourceSnapshot, error) {
	if hash != "" {
		if !validHash(hash) {
			return model.TaskPluginSourceSnapshot{}, errors.New("source_hash must be 64 lowercase hex characters")
		}
		sources, err := m.loadSources(ctx, s, []string{hash}, true)
		if err != nil {
			return model.TaskPluginSourceSnapshot{}, err
		}
		row, ok := sources[hash]
		if !ok || row.Key != key || version != "" && row.Version != version {
			return model.TaskPluginSourceSnapshot{}, fmt.Errorf("%w: no stored %s source with this hash", ErrNotFound, key)
		}
		return row, nil
	}
	if version == "" {
		return model.TaskPluginSourceSnapshot{}, errors.New("version or source_hash is required")
	}
	found := map[string]model.TaskPluginSourceSnapshot{}
	if row, ok := m.builtinFor(key); ok && row.Version == version {
		found[row.SourceHash] = row
	}
	for _, p := range s.Plugins {
		if p.Key == key && p.Version == version && sourceHash(p.Source) == p.SourceHash {
			if row, _, err := snapshotOf(p.Source); err == nil {
				found[row.SourceHash] = row
			}
		}
	}
	if len(found) == 0 {
		return model.TaskPluginSourceSnapshot{}, ErrNotFound
	}
	if len(found) > 1 {
		return model.TaskPluginSourceSnapshot{}, fmt.Errorf("%w: several sources have version %s; pass source_hash", ErrConflict, version)
	}
	var row model.TaskPluginSourceSnapshot
	for _, candidate := range found {
		row = candidate
	}
	// Store it with the binding when it is not stored yet.
	if _, err := m.loadSources(ctx, s, []string{row.SourceHash}, true); err != nil {
		return model.TaskPluginSourceSnapshot{}, err
	}
	return row, nil
}

func validHash(hash string) bool {
	if len(hash) != 64 {
		return false
	}
	for _, c := range hash {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
