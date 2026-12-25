package taskplugin

import (
	"context"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	"github.com/stretchr/testify/require"
)

func driftChannels() []model.Channel {
	return []model.Channel{
		{Id: 58, Type: constant.ChannelTypeAliHappyhorse, Status: common.ChannelStatusEnabled, Models: "happyhorse-1.0-t2v"},
		{Id: 901, Type: constant.ChannelTypeDoubaoVideo, Status: common.ChannelStatusEnabled, Models: "doubao-seedance-1-0-lite-t2v"},
	}
}

func stubTaskEntryChannels(t *testing.T, channels []model.Channel) {
	t.Helper()
	old := listTaskEntryChannels
	listTaskEntryChannels = func(context.Context) ([]model.Channel, error) { return channels, nil }
	t.Cleanup(func() { listTaskEntryChannels = old })
}

// Public, generic and native entries fail closed on a channel whose bound
// source is missing, with the specific error, and keep routing the healthy one.
func TestBindingDriftEntryRoutes(t *testing.T) {
	old, changed := driftSources(t)
	store := bindDriftChannels(t, old)
	delete(store.sources, sourceHash(old["doubao"]))
	m := NewManager(store, changed)
	require.NoError(t, m.Refresh(t.Context()))
	stubPublicChannels(t, driftChannels()[1:], nil)
	stubTaskEntryChannels(t, driftChannels())

	route, err := m.ResolvePublicRoute(t.Context(), "doubao-seedance-1-0-lite-t2v", "/v1/responses")
	require.ErrorIs(t, err, ErrBindingStale, "a stale task model must not fall through to the token relay")
	require.Nil(t, route)
	require.True(t, m.declaresModel("doubao-seedance-1-0-lite-t2v"))

	route, err = m.ResolveGenericRoute(t.Context(), "happyhorse", "happyhorse-1.0-t2v")
	require.NoError(t, err)
	require.Contains(t, route.Targets, 58)
	_, err = m.ResolveGenericRoute(t.Context(), "doubao", "doubao-seedance-1-0-lite-t2v")
	require.ErrorIs(t, err, ErrBindingStale)
	_, err = m.ResolveGenericRoute(t.Context(), "doubao", "not-advertised")
	require.ErrorIs(t, err, ErrNotFound)

	submit := &NativeRequest{Path: "/doubao/api/v3/contents/generations/tasks", Method: "POST", Body: map[string]any{"kind": "json", "value": doubaoInput()["requestBody"]}}
	_, err = m.ResolveNativeRequest(t.Context(), submit)
	require.ErrorIs(t, err, ErrBindingStale)

	// Status queries of tasks already accepted on the stale channel resolve;
	// PublicTask then renders them with each task's own stored source.
	query := &NativeRequest{Path: "/doubao/api/v3/contents/generations/tasks/public-task-1", Method: "GET"}
	route, err = m.ResolveNativeRequest(t.Context(), query)
	require.NoError(t, err)
	require.Nil(t, route)
	require.Equal(t, "doubao", query.Key)
	require.Equal(t, []string{"public-task-1"}, query.TaskIDs)

	// After Root rebinds, submissions route again.
	require.NoError(t, m.BindProduction(t.Context(), 901, ProductionBindingRequest{Key: "doubao", Version: driftDoubaoVersion, Enabled: true}))
	route, err = m.ResolveGenericRoute(t.Context(), "doubao", "doubao-seedance-1-0-lite-t2v")
	require.NoError(t, err)
	require.Contains(t, route.Targets, 901)
	submit = &NativeRequest{Path: "/doubao/api/v3/contents/generations/tasks", Method: "POST", Body: map[string]any{"kind": "json", "value": doubaoInput()["requestBody"]}}
	route, err = m.ResolveNativeRequest(t.Context(), submit)
	require.NoError(t, err)
	require.Contains(t, route.Targets, 901)
}
