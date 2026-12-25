package model

import (
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/internal/testdb"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSub2MigrationRoundTrip(t *testing.T) {
	old := DB
	DB = testdb.OpenMySQL8(t, &Channel{}, &Sub2APIChange{})
	t.Cleanup(func() { DB = old })
	addr := "https://sub.example"
	for _, typ := range []int{constant.ChannelTypeOpenAI, constant.ChannelTypeAnthropic, constant.ChannelTypeCustom} {
		ch := Channel{Name: "trial", Type: typ, BaseURL: &addr, Models: "gpt-local", Key: "secret1\nsecret2", Group: "groupA", UsedQuota: 70, OtherSettings: `{"unrelated":42}`, ChannelInfo: ChannelInfo{IsMultiKey: true, MultiKeySize: 2}}
		if typ == constant.ChannelTypeCustom {
			raw, err := dto.SetChannelRoutingJSON(ch.OtherSettings, dto.Sub2APIDefaultRouting())
			require.NoError(t, err)
			ch.OtherSettings = raw
		}
		require.NoError(t, DB.Create(&ch).Error)
		before, err := GetChannelById(ch.Id, true)
		require.NoError(t, err)
		routes, err := Sub2MigrationRoutes(before)
		require.NoError(t, err)
		version := Sub2Version(*before)
		require.NoError(t, ApplySub2Change(ch.Id, 10, version, routes, 0))
		require.ErrorIs(t, ApplySub2Change(ch.Id, 10, version, routes, 0), ErrSub2Conflict)
		record, err := LastSub2Change(ch.Id)
		require.NoError(t, err)
		require.NotContains(t, record.Before+record.After, "secret")
		require.Equal(t, typ, record.FromType)
		changed, err := GetChannelById(ch.Id, true)
		require.NoError(t, err)
		require.Equal(t, constant.ChannelTypeSub2API, changed.Type)
		require.Equal(t, record.Version, Sub2Version(*changed))
		require.NoError(t, DB.Model(&ch).Updates(map[string]any{"name": "later", "used_quota": 88}).Error)
		require.ErrorIs(t, ApplySub2Change(ch.Id, 11, record.Version, nil, record.ID), ErrSub2Conflict)
		require.NoError(t, DB.Model(&ch).Update("name", "trial").Error)
		require.NoError(t, ApplySub2Change(ch.Id, 11, record.Version, nil, record.ID))
		restored, err := GetChannelById(ch.Id, true)
		require.NoError(t, err)
		require.Equal(t, before.Type, restored.Type)
		require.Equal(t, ch.Key, restored.Key)
		require.True(t, restored.ChannelInfo.IsMultiKey)
		require.Equal(t, int64(88), restored.UsedQuota)
		require.JSONEq(t, before.OtherSettings, restored.OtherSettings)
	}
}

func TestSub2RoutingAndConflicts(t *testing.T) {
	ch := &Channel{Type: constant.ChannelTypeSub2API}
	for _, p := range []string{dto.SubMessages, dto.SubResponses, dto.SubChat} {
		require.True(t, ChannelSupportsRequestPath(ch, p, "model"))
	}
	for _, p := range []string{dto.SubCompact, dto.SubGemini, "/v1/images/generations", "/v1/embeddings"} {
		require.False(t, ChannelSupportsRequestPath(ch, p, "model"))
	}
	r := dto.Sub2APIDefaultRouting()
	r.Routes = append(r.Routes, dto.Sub2APIRoute(dto.SubGemini), dto.Sub2APIRoute(dto.SubCompact))
	require.NoError(t, dto.ValidateSub2API(r))
	ch.OtherSettings, _ = dto.SetChannelRoutingJSON("", r)
	require.True(t, ChannelSupportsRequestPath(ch, "/v1beta/models/model:streamGenerateContent", "model"))
	require.True(t, ChannelSupportsRequestPath(ch, dto.SubCompact, "model"))
	r.Routes[0].UpstreamPath = "https://other.example"
	require.Error(t, dto.ValidateSub2API(r))
	addr := "https://sub.example"
	ch.Type = constant.ChannelTypeCustom
	ch.BaseURL = &addr
	ch.OtherSettings, _ = dto.SetChannelRoutingJSON("", r)
	_, err := Sub2MigrationRoutes(ch)
	require.Error(t, err)
}
