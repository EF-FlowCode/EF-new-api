package controller

import (
	"bytes"
	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting/ratio_setting"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestSub2APIWorkflow(t *testing.T) {
	old, logs, redis := model.DB, model.LOG_DB, common.RedisEnabled
	db := testdb.OpenMySQL8(t, &model.Channel{}, &model.Sub2APIChange{}, &model.Ability{}, &model.User{}, &model.Log{}, &model.AuditLog{})
	model.DB, model.LOG_DB, common.RedisEnabled = db, db, false
	t.Cleanup(func() { model.DB, model.LOG_DB, common.RedisEnabled = old, logs, redis })
	prices := ratio_setting.ModelPrice2JSONString()
	t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(prices)) })
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"gpt-4o-mini":0.001}`))
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != dto.SubChat || r.Header.Get("Authorization") != "Bearer local-only" {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-1","model":"gpt-4o-mini","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`))
	}))
	defer srv.Close()
	user := model.User{Id: 114, Username: "local", Group: "default"}
	require.NoError(t, db.Create(&user).Error)
	routing := dto.Sub2APIDefaultRouting()
	routing.Routes = []dto.ChannelRoute{dto.Sub2APIRoute(dto.SubChat), dto.Sub2APIRoute(dto.AdvancedCustomModelListPath)}
	settings, err := dto.SetChannelRoutingJSON("{}", routing)
	require.NoError(t, err)
	ch := model.Channel{Id: 42, Type: constant.ChannelTypeCustom, Name: "local", Key: "local-only", BaseURL: &srv.URL, Models: "gpt-4o-mini", Group: "default", OtherSettings: settings}
	require.NoError(t, db.Create(&ch).Error)
	invoke := func(req sub2Request, ok bool, out any) {
		body, err := common.Marshal(req)
		require.NoError(t, err)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: "42"}}
		c.Set("id", user.Id)
		c.Set("role", common.RoleAdminUser)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/channel/42/sub2api", bytes.NewReader(body))
		Sub2APIChannel(c)
		require.NotContains(t, w.Body.String(), "local-only")
		var reply struct {
			Success bool
			Data    json.RawMessage
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &reply))
		require.Equal(t, ok, reply.Success, w.Body.String())
		if out != nil {
			require.NoError(t, common.Unmarshal(reply.Data, out))
		}
	}
	var plan struct {
		Version  string
		Snapshot struct {
			ID        int
			Available bool
		}
	}
	invoke(sub2Request{Action: "preview"}, true, &plan)
	req := sub2Request{Action: "apply", Version: plan.Version, Path: dto.SubChat, Models: map[string]string{dto.SubChat: "gpt-4o-mini"}, Confirm: true}
	invoke(req, false, nil)
	require.Zero(t, calls.Load())
	req.Action = "test"
	var proof sub2Proof
	invoke(req, true, &proof)
	require.Equal(t, int32(1), calls.Load())
	req.Action = "apply"
	req.Proofs = map[string]sub2Proof{dto.SubChat: proof}
	invoke(req, true, nil)
	invoke(req, false, nil)
	invoke(sub2Request{Action: "preview"}, true, &plan)
	require.True(t, plan.Snapshot.Available)
	invoke(sub2Request{Action: "restore", Version: plan.Version, Restore: plan.Snapshot.ID, Confirm: true}, true, nil)
	got, err := model.GetChannelById(42, true)
	require.NoError(t, err)
	require.Equal(t, ch.Type, got.Type)
	require.JSONEq(t, ch.OtherSettings, got.OtherSettings)
	require.Equal(t, int32(1), calls.Load())
}

func TestSub2Balance(t *testing.T) {
	old := model.DB
	model.DB = testdb.OpenMySQL8(t, &model.Channel{})
	t.Cleanup(func() { model.DB = old })
	body := `{"balance":9,"remaining":0}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/usage" || r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(401)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	ch := model.Channel{Type: constant.ChannelTypeSub2API, BaseURL: &srv.URL, Key: "secret", Balance: 4}
	require.NoError(t, model.DB.Create(&ch).Error)
	result, err := updateChannelBalanceResult(&ch)
	require.NoError(t, err)
	require.Equal(t, 0., *result.Balance)
	before, err := model.GetChannelById(ch.Id, true)
	require.NoError(t, err)
	require.Equal(t, 0., before.Balance)
	require.Positive(t, before.BalanceUpdatedTime)
	body = `{"remaining":-1,"subscription":{}}`
	result, err = updateChannelBalanceResult(&ch)
	require.NoError(t, err)
	require.Nil(t, result.Balance)
	for _, body = range []string{`{"isValid":false,"balance":4}`, `{}`, `<html>`} {
		_, err = updateChannelBalanceResult(&ch)
		require.Error(t, err)
		after, err := model.GetChannelById(ch.Id, true)
		require.NoError(t, err)
		require.Equal(t, before.BalanceUpdatedTime, after.BalanceUpdatedTime)
		require.Equal(t, "failed", after.BalanceState)
		require.Equal(t, before.Balance, after.Balance)
	}
	body = `{"balance":-1}`
	result, err = updateChannelBalanceResult(&ch)
	require.NoError(t, err)
	require.Equal(t, -1., *result.Balance)
	ch.ChannelInfo.IsMultiKey = true
	_, err = updateChannelBalanceResult(&ch)
	require.Error(t, err)
}

func TestSub2Receipt(t *testing.T) {
	r := dto.Sub2APIDefaultRouting()
	r.Routes[2].AdvancedCustomRoute = dto.ProtocolChatFallbackRoute(dto.SubMessages, constant.UpstreamProtocolMessages)
	req := sub2Request{Version: "v", Confirm: true, Models: map[string]string{}, Proofs: map[string]sub2Proof{}}
	expires := time.Now().Unix() + 60
	for _, p := range []string{dto.SubChat, dto.SubResponses, dto.SubMessages} {
		req.Models[p] = "demo"
		req.Proofs[p] = sub2Proof{expires, sub2Sign(1, "v", r, p, "demo", expires)}
	}
	require.False(t, sub2Ready(req, 1, r))
	req.Conversions = []string{dto.SubMessages}
	require.True(t, sub2Ready(req, 1, r))
	require.False(t, sub2Ready(req, 2, r))
	req.Version = "other"
	require.False(t, sub2Ready(req, 1, r))
	req.Version = "v"
	req.Models[dto.SubChat] = "other"
	require.False(t, sub2Ready(req, 1, r))
	req.Models[dto.SubChat] = "demo"
	req.Proofs[dto.SubChat] = sub2Proof{10, sub2Sign(1, "v", r, dto.SubChat, "demo", 10)}
	require.False(t, sub2Ready(req, 1, r))
}
