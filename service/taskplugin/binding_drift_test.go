package taskplugin

import (
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	"eflow.local/new-api/plugins"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
	"github.com/stretchr/testify/require"
)

// eflow: production bindings run the stored source they pin. A release that
// edits an embedded plugin.js must not change what an existing binding runs;
// only a source missing everywhere (or not compiling here) stops one binding.

const driftDoubaoVersion = "1.0.3-eflow.1"

// driftSources returns the embedded happyhorse and doubao plugins; the doubao
// copy is edited by one byte, as a new release of plugin.js would be.
func driftSources(t *testing.T) (map[string]string, map[string]string) {
	t.Helper()
	happyhorse, err := plugins.Source("happyhorse")
	require.NoError(t, err)
	doubao, err := plugins.Source("doubao")
	require.NoError(t, err)
	old := map[string]string{"happyhorse": happyhorse, "doubao": doubao}
	changed := map[string]string{"happyhorse": happyhorse, "doubao": doubao + "\n"}
	return old, changed
}

func bindDrift(t *testing.T, m *Manager) {
	t.Helper()
	require.NoError(t, m.BindProduction(t.Context(), 58, ProductionBindingRequest{Key: "happyhorse", Version: "1.0.0", Enabled: true}))
	require.NoError(t, m.BindProduction(t.Context(), 901, ProductionBindingRequest{Key: "doubao", Version: driftDoubaoVersion, Enabled: true}))
}

// bindDriftChannels binds channel 58 (happyhorse) and 901 (doubao) on the
// previous release and returns the persisted control plane.
func bindDriftChannels(t *testing.T, factories map[string]string) *memoryStore {
	t.Helper()
	store := &memoryStore{state: model.TaskPluginSnapshot{Revision: 1, Enabled: true, FactoryEnabled: true}}
	bindDrift(t, NewManager(store, factories))
	return store
}

func happyhorseInput() map[string]any {
	return map[string]any{"model": "local-video", "upstreamModel": "happyhorse-1.0-t2v", "baseUrl": "https://provider.example", "requestBody": map[string]any{"prompt": "test"}}
}

func doubaoInput() map[string]any {
	return map[string]any{"model": "doubao-seedance-1-0-lite-t2v", "upstreamModel": "doubao-seedance-1-0-lite-t2v", "baseUrl": "https://provider.example", "requestBody": map[string]any{"model": "doubao-seedance-1-0-lite-t2v", "content": []any{map[string]any{"type": "text", "text": "a fox"}}, "duration": 5}}
}

func bindingStatusFor(t *testing.T, status Status, channel int) BindingStatus {
	t.Helper()
	for _, b := range status.ProductionBindings {
		if b.ChannelID == channel {
			return b
		}
	}
	t.Fatalf("binding %d missing from status", channel)
	return BindingStatus{}
}

// A new binary with an edited plugin keeps running the bound (stored) source.
func TestBindingKeepsStoredSourceAcrossRelease(t *testing.T) {
	old, changed := driftSources(t)
	store := bindDriftChannels(t, old)
	bound := store.state.Clone()
	require.Contains(t, store.sources, sourceHash(old["doubao"]), "binding stores its source")
	m := NewManager(store, changed)
	require.NoError(t, m.Refresh(t.Context()))
	status := m.Status()
	require.Empty(t, status.LastError)
	require.Empty(t, status.StaleBindings)

	prepared, err := m.PrepareProductionSubmit(t.Context(), 901, doubaoInput())
	require.NoError(t, err)
	require.Equal(t, sourceHash(old["doubao"]), prepared.Identity.SourceHash, "the binding, not the binary, chooses the source")
	require.Equal(t, old["doubao"], prepared.source.Source)

	doubao := bindingStatusFor(t, status, 901)
	require.Equal(t, BindingStatus{ChannelID: 901, Key: "doubao", Version: driftDoubaoVersion, SourceHash: sourceHash(old["doubao"]), Enabled: true, SourceStored: true, State: "running",
		BuiltinVersion: driftDoubaoVersion, BuiltinSourceHash: sourceHash(changed["doubao"]), UpgradeAvailable: true}, doubao)
	require.False(t, bindingStatusFor(t, status, 58).UpgradeAvailable)
	// Nothing is rebound automatically.
	require.Equal(t, bound, store.state)
}

// Two slots built from different sources run the same bound bytes.
func TestBindingSameSourceOnBothSlots(t *testing.T) {
	old, changed := driftSources(t)
	store := bindDriftChannels(t, old)
	blue, green := NewManager(store, old), NewManager(store, changed)
	require.NoError(t, blue.Refresh(t.Context()))
	require.NoError(t, green.Refresh(t.Context()))
	hb, _, ok := blue.ProductionHandle(901)
	require.True(t, ok)
	hg, _, ok := green.ProductionHandle(901)
	require.True(t, ok)
	require.Equal(t, hb.Identity(), hg.Identity())
}

func TestBindingStatusJSON(t *testing.T) {
	old, changed := driftSources(t)
	m := NewManager(bindDriftChannels(t, old), changed)
	require.NoError(t, m.Refresh(t.Context()))
	raw, err := common.Marshal(m.Status())
	require.NoError(t, err)
	text := string(raw)
	require.Contains(t, text, `"stale_bindings":[]`)
	require.Contains(t, text, `{"channel_id":901,"key":"doubao","version":"1.0.3-eflow.1","source_hash":"`+sourceHash(old["doubao"])+`","enabled":true,"source_stored":true,"state":"running","builtin_version":"1.0.3-eflow.1","builtin_source_hash":"`+sourceHash(changed["doubao"])+`","upgrade_available":true}`)
	require.Contains(t, text, `"builtins":[`)
	require.NotContains(t, text, `"factory"`)
}

// Upgrading (or rolling back) is a rebind by hash; a rollback target no
// longer embedded in the binary still runs because it is stored.
func TestBindingUpgradeAndRollbackByHash(t *testing.T) {
	old, changed := driftSources(t)
	store := bindDriftChannels(t, old)
	m := NewManager(store, changed)
	require.NoError(t, m.Refresh(t.Context()))
	require.NoError(t, m.BindProduction(t.Context(), 901, ProductionBindingRequest{Key: "doubao", SourceHash: sourceHash(changed["doubao"]), Enabled: true}))
	_, b, ok := m.ProductionHandle(901)
	require.True(t, ok)
	require.Equal(t, sourceHash(changed["doubao"]), b.SourceHash)
	require.False(t, bindingStatusFor(t, m.Status(), 901).UpgradeAvailable)
	require.Contains(t, store.sources, sourceHash(changed["doubao"]))

	require.NoError(t, m.BindProduction(t.Context(), 901, ProductionBindingRequest{Key: "doubao", SourceHash: sourceHash(old["doubao"]), Enabled: true}))
	prepared, err := m.PrepareProductionSubmit(t.Context(), 901, doubaoInput())
	require.NoError(t, err)
	require.Equal(t, sourceHash(old["doubao"]), prepared.Identity.SourceHash)
	// Another node observing the new revision runs the same source.
	other := NewManager(store, changed)
	require.NoError(t, other.Refresh(t.Context()))
	_, b, ok = other.ProductionHandle(901)
	require.True(t, ok)
	require.Equal(t, sourceHash(old["doubao"]), b.SourceHash)

	// A hash that is stored for another plugin or nowhere is refused.
	require.ErrorIs(t, m.BindProduction(t.Context(), 901, ProductionBindingRequest{Key: "doubao", SourceHash: sourceHash(old["happyhorse"]), Enabled: true}), ErrNotFound)
	require.ErrorIs(t, m.BindProduction(t.Context(), 901, ProductionBindingRequest{Key: "doubao", SourceHash: strings.Repeat("a", 64), Enabled: true}), ErrNotFound)
	require.Error(t, m.BindProduction(t.Context(), 901, ProductionBindingRequest{Key: "doubao", SourceHash: "AB", Enabled: true}))
}

// A bound source missing from storage and from this binary stops only that
// binding with a repair hint; nothing switches to another version.
func TestBindingMissingSourceIsIsolated(t *testing.T) {
	old, changed := driftSources(t)
	store := bindDriftChannels(t, old)
	delete(store.sources, sourceHash(old["doubao"]))
	bound := store.state.Clone()
	m := NewManager(store, changed)
	require.NoError(t, m.Refresh(t.Context()))
	status := m.Status()
	require.Empty(t, status.LastError)
	_, err := m.PrepareProductionSubmit(t.Context(), 58, happyhorseInput())
	require.NoError(t, err)
	_, err = m.PrepareProductionSubmit(t.Context(), 901, doubaoInput())
	require.ErrorIs(t, err, ErrBindingStale)
	require.ErrorIs(t, err, model.ErrTaskPluginDisabled, "existing fail-closed checks still see it as disabled")
	key, boundDoubao := m.BoundProductionKey(901)
	require.True(t, boundDoubao, "a stale binding is not switched off")
	require.Equal(t, "doubao", key)
	require.Equal(t, []StaleBindingStatus{{ChannelID: 901, Key: "doubao", Reason: StaleReasonSourceMissing, BoundVersion: driftDoubaoVersion, BoundSourceHash: sourceHash(old["doubao"]),
		BuiltinVersion: driftDoubaoVersion, BuiltinSourceHash: sourceHash(changed["doubao"]), Hint: staleHint(StaleReasonSourceMissing)}}, status.StaleBindings)
	require.False(t, bindingStatusFor(t, status, 901).SourceStored)
	require.Equal(t, bound, store.state, "never rebound automatically")

	// Once another process stores the source, a later refresh resumes it
	// even though the control revision did not change.
	require.NoError(t, store.storeSources([]model.TaskPluginSourceSnapshot{{SourceHash: sourceHash(old["doubao"]), Key: "doubao", Version: driftDoubaoVersion, APIVersion: 1, Source: old["doubao"]}}))
	require.NoError(t, m.Refresh(t.Context()))
	require.Empty(t, m.Status().StaleBindings)

	// Root can also rebind it explicitly.
	delete(store.sources, sourceHash(old["doubao"]))
	m = NewManager(store, changed)
	require.NoError(t, m.Refresh(t.Context()))
	require.Len(t, m.Status().StaleBindings, 1)
	require.NoError(t, m.BindProduction(t.Context(), 901, ProductionBindingRequest{Key: "doubao", Version: driftDoubaoVersion, Enabled: true}))
	require.Empty(t, m.Status().StaleBindings)
	_, b, _ := m.ProductionHandle(901)
	require.Equal(t, sourceHash(changed["doubao"]), b.SourceHash)
}

// Two unusable bindings never block control-plane writes for each other.
func TestBindingTwoMissingRebindIndependently(t *testing.T) {
	old, changed := driftSources(t)
	store := bindDriftChannels(t, old)
	changed["happyhorse"] += "\n"
	store.sources = nil
	m := NewManager(store, changed)
	require.NoError(t, m.Refresh(t.Context()))
	require.Len(t, m.Status().StaleBindings, 2)
	require.NoError(t, m.BindProduction(t.Context(), 901, ProductionBindingRequest{Key: "doubao", Version: driftDoubaoVersion, Enabled: true}))
	issues := m.Status().StaleBindings
	require.Len(t, issues, 1)
	require.Equal(t, 58, issues[0].ChannelID)
	_, err := m.PrepareProductionSubmit(t.Context(), 901, doubaoInput())
	require.NoError(t, err)
	require.NoError(t, m.BindProduction(t.Context(), 58, ProductionBindingRequest{Key: "happyhorse", Version: "1.0.0", Enabled: true}))
	require.Empty(t, m.Status().StaleBindings)
}

// A stored source this host cannot compile (a newer plugin seen by an older
// slot during a blue-green overlap) is isolated the same way.
func TestBindingCompileFailureIsIsolated(t *testing.T) {
	old, _ := driftSources(t)
	store := bindDriftChannels(t, old)
	broken := "export const meta = {"
	hash := sourceHash(broken)
	store.sources[hash] = model.TaskPluginSourceSnapshot{SourceHash: hash, Key: "happyhorse", Version: "9.0.0", APIVersion: 1, Source: broken}
	store.state.Production[0].Version, store.state.Production[0].SourceHash = "9.0.0", hash
	store.state.Revision++
	m := NewManager(store, old)
	require.NoError(t, m.Refresh(t.Context()))
	require.Equal(t, []StaleBindingStatus{{ChannelID: 58, Key: "happyhorse", Reason: StaleReasonCompileFailed, BoundVersion: "9.0.0", BoundSourceHash: hash,
		BuiltinVersion: "1.0.0", BuiltinSourceHash: sourceHash(old["happyhorse"]), Hint: staleHint(StaleReasonCompileFailed)}}, m.Status().StaleBindings)
	_, err := m.PrepareProductionSubmit(t.Context(), 58, happyhorseInput())
	require.ErrorIs(t, err, ErrBindingStale)
	_, err = m.PrepareProductionSubmit(t.Context(), 901, doubaoInput())
	require.NoError(t, err)
	// A host that cannot compile a source refuses to bind it.
	require.Error(t, m.BindProduction(t.Context(), 901, ProductionBindingRequest{Key: "happyhorse", SourceHash: hash, Enabled: true}))
}

// A paused or switched-off binding is never reported as stale.
func TestBindingIgnoresDisabledBinding(t *testing.T) {
	old, changed := driftSources(t)
	store := bindDriftChannels(t, old)
	store.sources = nil
	store.state.Production[1].Enabled = false
	m := NewManager(store, changed)
	require.NoError(t, m.Refresh(t.Context()))
	require.Empty(t, m.Status().StaleBindings)
	require.Equal(t, "paused", bindingStatusFor(t, m.Status(), 901).State)
	_, err := m.PrepareProductionSubmit(t.Context(), 901, doubaoInput())
	require.ErrorIs(t, err, model.ErrTaskPluginDisabled)
	require.NotErrorIs(t, err, ErrBindingStale)
}

// Legacy bindings made before the source store: the bound bytes are stored
// from wherever this process holds them (embedded or uploaded); a hash found
// nowhere stays stale. Repeating the migration changes nothing.
func TestBindingLegacyMigration(t *testing.T) {
	old, changed := driftSources(t)
	uploaded := strings.Replace(old["happyhorse"], `version: "1.0.0"`, `version: "2.0.0"`, 1)
	h, err := host.Compile(uploaded)
	require.NoError(t, err)
	store := &memoryStore{state: model.TaskPluginSnapshot{Revision: 5, Enabled: true, FactoryEnabled: true,
		Plugins: []model.TaskPlugin{{Id: 1, Key: "happyhorse", APIVersion: 1, Version: "2.0.0", Source: uploaded, SourceHash: h.Identity().SourceHash, Enabled: true}},
		Production: []model.TaskPluginProductionBinding{
			{ChannelID: 58, Key: "happyhorse", Version: "2.0.0", SourceHash: h.Identity().SourceHash, Factory: false, Enabled: true},
			{ChannelID: 901, Key: "doubao", Version: driftDoubaoVersion, SourceHash: sourceHash(old["doubao"]), Factory: true, Enabled: true},
			{ChannelID: 902, Key: "doubao", Version: driftDoubaoVersion, SourceHash: strings.Repeat("b", 64), Factory: true, Enabled: true},
		}}}
	bound := store.state.Clone()
	m := NewManager(store, old)
	inserted, err := m.SeedBuiltins(t.Context())
	require.NoError(t, err)
	require.Equal(t, len(m.Builtins()), inserted)
	require.NoError(t, m.Refresh(t.Context()))
	require.Contains(t, store.sources, sourceHash(old["doubao"]))
	require.Contains(t, store.sources, h.Identity().SourceHash, "uploaded bound source is stored")
	require.Equal(t, uploaded, store.sources[h.Identity().SourceHash].Source)
	issues := m.Status().StaleBindings
	require.Len(t, issues, 1)
	require.Equal(t, 902, issues[0].ChannelID)
	require.Equal(t, StaleReasonSourceMissing, issues[0].Reason)
	require.Contains(t, issues[0].Hint, "never switched automatically")
	require.Equal(t, bound.Production, store.state.Production, "bindings are not rewritten")

	// Idempotent: a second node, or a restart, adds nothing; a newer binary
	// still runs what was migrated.
	sources := len(store.sources)
	again := NewManager(store, changed)
	inserted, err = again.SeedBuiltins(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, inserted, "only the newer embedded doubao is new")
	require.NoError(t, again.Refresh(t.Context()))
	require.Len(t, store.sources, sources+1)
	_, b, ok := again.ProductionHandle(901)
	require.True(t, ok)
	require.Equal(t, sourceHash(old["doubao"]), b.SourceHash)
	inserted, err = again.SeedBuiltins(t.Context())
	require.NoError(t, err)
	require.Zero(t, inserted)
}

// Tasks keep polling, settling, recovering and downloading with the source
// stored at submission, before and after a binding upgrade.
func TestBindingInFlightTasksKeepStoredSource(t *testing.T) {
	old, changed := driftSources(t)
	s := taskQuerySQLStore(t)
	require.NoError(t, s.DB().AutoMigrate(&model.Channel{}))
	require.NoError(t, s.DB().Create(&model.Channel{Id: 58, Type: constant.ChannelTypeAliHappyhorse, Name: "happyhorse"}).Error)
	require.NoError(t, s.DB().Create(&model.Channel{Id: 901, Type: constant.ChannelTypeDoubaoVideo, Name: "doubao"}).Error)
	creator := NewManager(s, old)
	bindDrift(t, creator)
	h, err := host.Compile(old["doubao"])
	require.NoError(t, err)
	task := queryTask("upstream-doubao", "doubao-seedance-1-0-lite-t2v")
	task.ChannelId = 901
	task.Action = "text_to_video"
	saved, err := creator.CreatePluginTask(t.Context(), task, TaskVersion{Key: "doubao", Version: driftDoubaoVersion, Factory: true, SourceHash: h.Identity().SourceHash})
	require.NoError(t, err)

	m := NewManager(s, changed)
	_, err = m.SeedBuiltins(t.Context())
	require.NoError(t, err)
	require.NoError(t, m.Refresh(t.Context()))
	require.Empty(t, m.Status().StaleBindings)
	require.NoError(t, m.CheckProductionEnabled(t.Context(), 901))
	plan, err := m.PrepareTaskQueries(t.Context(), []int64{saved.ID}, map[int]TaskQueryEnvironment{901: {BaseURL: "https://provider.example"}})
	require.NoError(t, err)
	require.Equal(t, sourceHash(old["doubao"]), plan.Queries[0].handle.Identity().SourceHash)
	stored, _, err := m.StoredSubmitHandle(t.Context(), saved.ID)
	require.NoError(t, err)
	require.Equal(t, sourceHash(old["doubao"]), stored.Identity().SourceHash)
	// Upgrade the binding to the newly stored embedded source.
	require.NoError(t, m.BindProduction(t.Context(), 901, ProductionBindingRequest{Key: "doubao", SourceHash: sourceHash(changed["doubao"]), Enabled: true}))
	prepared, err := m.PrepareProductionSubmit(t.Context(), 901, doubaoInput())
	require.NoError(t, err)
	require.Equal(t, sourceHash(changed["doubao"]), prepared.Identity.SourceHash)
	plan, err = m.PrepareTaskQueries(t.Context(), []int64{saved.ID}, map[int]TaskQueryEnvironment{901: {BaseURL: "https://provider.example"}})
	require.NoError(t, err)
	require.Equal(t, sourceHash(old["doubao"]), plan.Queries[0].handle.Identity().SourceHash)
	// The old slot (older binary) still finds its rollback target stored.
	rollback := NewManager(s, old)
	require.NoError(t, rollback.BindProduction(t.Context(), 901, ProductionBindingRequest{Key: "doubao", SourceHash: sourceHash(old["doubao"]), Enabled: true}))
	_, b, ok := rollback.ProductionHandle(901)
	require.True(t, ok)
	require.Equal(t, sourceHash(old["doubao"]), b.SourceHash)
}

// A binding write must pin a stored source of the same plugin (SQL store).
func TestBindingWriteRequiresStoredSourceMySQL(t *testing.T) {
	old, _ := driftSources(t)
	s := taskQuerySQLStore(t)
	require.NoError(t, s.DB().AutoMigrate(&model.Channel{}))
	require.NoError(t, s.DB().Create(&model.Channel{Id: 901, Type: constant.ChannelTypeDoubaoVideo, Name: "doubao"}).Error)
	_, err := s.Update(t.Context(), func(state *model.TaskPluginSnapshot) error {
		state.Production = append(state.Production, model.TaskPluginProductionBinding{ChannelID: 901, Key: "doubao", Version: driftDoubaoVersion, SourceHash: sourceHash(old["doubao"]), Factory: true, Enabled: true})
		return nil
	})
	require.ErrorContains(t, err, "source is not stored")
	m := NewManager(s, old)
	require.NoError(t, m.BindProduction(t.Context(), 901, ProductionBindingRequest{Key: "doubao", Version: driftDoubaoVersion, Enabled: true}))
	rows, err := s.ReadTaskPluginSources(t.Context(), []string{sourceHash(old["doubao"])})
	require.NoError(t, err)
	require.Equal(t, old["doubao"], rows[sourceHash(old["doubao"])].Source)
	// Seeding is idempotent and tolerates concurrent writers.
	done := make(chan error, 4)
	for range 4 {
		go func() { _, err := NewManager(s, old).SeedBuiltins(t.Context()); done <- err }()
	}
	for range 4 {
		require.NoError(t, <-done)
	}
	var count int64
	require.NoError(t, s.DB().Model(&model.TaskPluginSourceSnapshot{}).Count(&count).Error)
	require.EqualValues(t, 2, count, "happyhorse and doubao, once each")
}
