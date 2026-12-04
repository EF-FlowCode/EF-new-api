package router

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/internal/testconfig"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"eflow.local/new-api/service"
	"eflow.local/new-api/setting/operation_setting"
	"eflow.local/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const (
	cancelTestUserQuota  = 1_000_000 // below the trust quota, so the relay pre-consumes
	cancelTestTokenQuota = 1_000_000
)

type cancelTestEnv struct {
	engine  *gin.Engine
	userID  int
	tokenID int
	key     string
	chanIDs []int
}

// setupRelayClientCancelTest seeds one user, one token and two enabled
// channels serving the same model at upstreamURL, with retries and automatic
// disabling switched on so that any channel-failure accounting would show.
func setupRelayClientCancelTest(t *testing.T, upstreamURL string) *cancelTestEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := testdb.OpenMySQL8(t, &model.User{}, &model.Token{}, &model.Channel{}, &model.Ability{}, &model.Log{})
	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldRedis, oldMemory, oldBatch := common.RedisEnabled, common.MemoryCacheEnabled, common.BatchUpdateEnabled
	oldFeatures := common.GetFeatureSettings()
	model.DB, model.LOG_DB = db, db
	common.RedisEnabled, common.MemoryCacheEnabled, common.BatchUpdateEnabled = false, false, false
	require.NoError(t, common.UpdateFeatureSettings(map[string]string{"LogConsumeEnabled": "true"}))
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogDB
		common.RedisEnabled, common.MemoryCacheEnabled, common.BatchUpdateEnabled = oldRedis, oldMemory, oldBatch
		_ = common.UpdateFeatureSettings(map[string]string{"LogConsumeEnabled": strconv.FormatBool(oldFeatures.LogConsumeEnabled)})
	})

	ratio_setting.InitRatioSettings()
	service.InitHttpClient()
	t.Cleanup(service.ResetProxyClientCache)
	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })
	testconfig.Set(t, "runtime_limit_setting", map[string]string{"error_log_enabled": "true"})

	oldPolicy := operation_setting.GetChannelFailurePolicy()
	require.NoError(t, operation_setting.UpdateChannelFailurePolicy(map[string]string{
		"RetryTimes":                     "3",
		"AutomaticDisableChannelEnabled": "true",
		"AutomaticDisableStatusCodes":    "400-599",
		"AutomaticRetryStatusCodes":      "400-599",
	}))
	t.Cleanup(func() {
		require.NoError(t, operation_setting.UpdateChannelFailurePolicy(map[string]string{
			"RetryTimes":                     strconv.Itoa(oldPolicy.RetryTimes),
			"AutomaticDisableChannelEnabled": strconv.FormatBool(oldPolicy.AutomaticDisableChannelEnabled),
			"AutomaticDisableStatusCodes":    oldPolicy.AutomaticDisableStatusCodesString(),
			"AutomaticRetryStatusCodes":      oldPolicy.AutomaticRetryStatusCodesString(),
		}))
	})

	user := model.User{Username: "cancel-user", Status: common.UserStatusEnabled, Group: "default", Quota: cancelTestUserQuota}
	require.NoError(t, db.Create(&user).Error)
	token := model.Token{UserId: user.Id, Key: "cancelrelaytestkey", Name: "cancel", Status: common.TokenStatusEnabled,
		ExpiredTime: -1, RemainQuota: cancelTestTokenQuota}
	require.NoError(t, db.Create(&token).Error)

	env := &cancelTestEnv{userID: user.Id, tokenID: token.Id, key: token.Key}
	for i := range 2 {
		baseURL := upstreamURL
		autoBan := 1
		channel := model.Channel{Name: fmt.Sprintf("cancel-%d", i), Type: 1, Key: "sk-upstream", BaseURL: &baseURL,
			Group: "default", Models: "gpt-4o-mini", Status: common.ChannelStatusEnabled, AutoBan: &autoBan}
		require.NoError(t, channel.Insert())
		env.chanIDs = append(env.chanIDs, channel.Id)
	}

	env.engine = gin.New()
	SetRelayRouter(env.engine)
	return env
}

func (env *cancelTestEnv) quotas(t *testing.T) (user int, token int) {
	t.Helper()
	var u model.User
	require.NoError(t, model.DB.Select("quota").First(&u, env.userID).Error)
	var tk model.Token
	require.NoError(t, model.DB.Select("remain_quota").First(&tk, env.tokenID).Error)
	return u.Quota, tk.RemainQuota
}

func (env *cancelTestEnv) requireChannelsHealthy(t *testing.T) {
	t.Helper()
	// Auto-disable runs on a goroutine; give a wrongly scheduled one time to land.
	time.Sleep(300 * time.Millisecond)
	for _, id := range env.chanIDs {
		var channel model.Channel
		require.NoError(t, model.DB.First(&channel, id).Error)
		require.Equal(t, common.ChannelStatusEnabled, channel.Status, "channel %d must not be auto-disabled", id)
	}
	var errorLogs int64
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).Where("type = ?", model.LogTypeError).Count(&errorLogs).Error)
	require.Zero(t, errorLogs, "a client cancellation must not be recorded as a channel error")
}

// serve runs one relay request whose client context is cancelled by the
// returned function, and returns a channel closed when the handler returns.
func (env *cancelTestEnv) serve(body string) (context.CancelFunc, <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body)).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+env.key)
	req.Header.Set("Content-Type", "application/json")
	done := make(chan struct{})
	go func() {
		defer close(done)
		env.engine.ServeHTTP(httptest.NewRecorder(), req)
	}()
	return cancel, done
}

func waitFor(t *testing.T, ch <-chan struct{}, d time.Duration, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(d):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func TestRelayClientCancelNonStreamCancelsUpstreamAndRefunds(t *testing.T) {
	var hits atomic.Int32
	arrived := make(chan struct{}, 4)
	upstreamCancelled := make(chan struct{}, 4)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// net/http only notices a client disconnect once the body is consumed.
		_, _ = io.Copy(io.Discard, r.Body)
		hits.Add(1)
		arrived <- struct{}{}
		select {
		case <-r.Context().Done():
			upstreamCancelled <- struct{}{}
		case <-time.After(20 * time.Second):
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer upstream.Close()
	env := setupRelayClientCancelTest(t, upstream.URL)

	cancel, done := env.serve(`{"model":"gpt-4o-mini","max_tokens":1000,"messages":[{"role":"user","content":"hi"}]}`)
	defer cancel()
	waitFor(t, arrived, 10*time.Second, "upstream request")
	userDuring, tokenDuring := env.quotas(t)
	require.Less(t, userDuring, cancelTestUserQuota, "quota must be pre-consumed while upstream works")
	require.Less(t, tokenDuring, cancelTestTokenQuota)

	cancelledAt := time.Now()
	cancel()
	waitFor(t, upstreamCancelled, 2*time.Second, "upstream to see the cancellation")
	require.Less(t, time.Since(cancelledAt), time.Second, "upstream must be cancelled promptly")
	waitFor(t, done, 5*time.Second, "relay handler to return")

	userAfter, tokenAfter := env.quotas(t)
	require.Equal(t, cancelTestUserQuota, userAfter, "user pre-consume refunded exactly once")
	require.Equal(t, cancelTestTokenQuota, tokenAfter, "token pre-consume refunded exactly once")
	require.EqualValues(t, 1, hits.Load(), "no other channel may be tried after the client left")
	env.requireChannelsHealthy(t)
}

func TestRelayClientCancelMidStreamSettlesDeliveredUsage(t *testing.T) {
	var hits atomic.Int32
	firstSent := make(chan struct{}, 4)
	upstreamClosed := make(chan struct{}, 4)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		hits.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		for _, word := range []string{"hello", " streaming", " world"} {
			_, _ = fmt.Fprintf(w, "data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"gpt-4o-mini\",\"choices\":[{\"index\":0,\"delta\":{\"content\":%q}}]}\n\n", word)
		}
		w.(http.Flusher).Flush()
		firstSent <- struct{}{}
		select {
		case <-r.Context().Done():
			upstreamClosed <- struct{}{}
		case <-time.After(20 * time.Second):
		}
	}))
	defer upstream.Close()
	env := setupRelayClientCancelTest(t, upstream.URL)

	cancel, done := env.serve(`{"model":"gpt-4o-mini","stream":true,"max_tokens":100000,"messages":[{"role":"user","content":"hi"}]}`)
	defer cancel()
	waitFor(t, firstSent, 10*time.Second, "first upstream chunks")
	userDuring, _ := env.quotas(t)
	preConsumed := cancelTestUserQuota - userDuring
	require.Positive(t, preConsumed)
	// Let the relay forward what it received before the client leaves.
	time.Sleep(300 * time.Millisecond)

	cancel()
	waitFor(t, upstreamClosed, 2*time.Second, "upstream connection to close")
	waitFor(t, done, 5*time.Second, "relay handler to return")

	var logs []model.Log
	require.Eventually(t, func() bool {
		logs = nil
		return model.LOG_DB.Where("type = ?", model.LogTypeConsume).Find(&logs).Error == nil && len(logs) == 1
	}, 3*time.Second, 50*time.Millisecond, "the delivered part must be settled with one consume log")
	require.Positive(t, logs[0].CompletionTokens, "usage is counted from what was streamed")
	require.Less(t, logs[0].Quota, preConsumed, "not charged for the full max_tokens estimate")

	userAfter, tokenAfter := env.quotas(t)
	require.Equal(t, cancelTestUserQuota-logs[0].Quota, userAfter, "user charged exactly the settled quota")
	require.Equal(t, cancelTestTokenQuota-logs[0].Quota, tokenAfter, "token charged exactly the settled quota")
	require.EqualValues(t, 1, hits.Load())
	env.requireChannelsHealthy(t)
}
