package router

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting/ratio_setting"

	"github.com/stretchr/testify/require"
)

const (
	defaultOutputTestTokens = 2048
	// Reported by the fake upstream; settlement is on these, not on the estimate.
	defaultOutputTestPromptTokens     = 11
	defaultOutputTestCompletionTokens = 500
	defaultOutputTestBody             = `{"model":"gpt-4o-mini","messages":[{"role":"user","content":"hi"}]}`
)

func setRelayPreConsumeDefaultOutputTokens(t *testing.T, tokens int) {
	t.Helper()
	old := constant.PreConsumeDefaultOutputTokens
	constant.PreConsumeDefaultOutputTokens = tokens
	t.Cleanup(func() { constant.PreConsumeDefaultOutputTokens = old })
}

// defaultOutputTestQuotas returns what a chat request without max_tokens
// pre-consumes for the seeded model and group: floor is the amount without an
// output estimate, withOutput adds the default output tokens the same way
// max_tokens is added. The short prompt stays below the PreConsumedQuota token
// base, so that base decides both amounts.
func defaultOutputTestQuotas(t *testing.T) (floor int, withOutput int) {
	t.Helper()
	modelRatio, ok, _ := ratio_setting.GetModelRatio("gpt-4o-mini")
	require.True(t, ok)
	ratio := modelRatio * ratio_setting.GetGroupRatio("default")
	baseTokens := common.GetUserQuotaSettings().PreConsumedQuota
	floor, err := common.QuotaFromFloatStrict(float64(baseTokens) * ratio)
	require.NoError(t, err)
	withOutput, err = common.QuotaFromFloatStrict(float64(baseTokens+defaultOutputTestTokens) * ratio)
	require.NoError(t, err)
	require.Positive(t, floor)
	require.Greater(t, withOutput, floor+10, "the output estimate must be visible above the floor")
	return floor, withOutput
}

// blockingChatUpstream answers every chat completion with the fixed usage, but
// only after release is closed. arrived counts the requests it is holding.
type blockingChatUpstream struct {
	server  *httptest.Server
	arrived atomic.Int32
	release chan struct{}
}

func newBlockingChatUpstream(t *testing.T) *blockingChatUpstream {
	t.Helper()
	upstream := &blockingChatUpstream{release: make(chan struct{})}
	upstream.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		upstream.arrived.Add(1)
		select {
		case <-upstream.release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"id":"c1","object":"chat.completion","created":1,"model":"gpt-4o-mini","choices":[{"index":0,"message":{"role":"assistant","content":"42"},"finish_reason":"stop"}],"usage":{"prompt_tokens":%d,"completion_tokens":%d,"total_tokens":%d}}`,
			defaultOutputTestPromptTokens, defaultOutputTestCompletionTokens, defaultOutputTestPromptTokens+defaultOutputTestCompletionTokens)
	}))
	t.Cleanup(upstream.server.Close)
	return upstream
}

func (env *cancelTestEnv) setUserQuota(t *testing.T, quota int) {
	t.Helper()
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", env.userID).Update("quota", quota).Error)
}

// relayBatch runs chat requests concurrently and tracks which have returned.
type relayBatch struct {
	recorders []*httptest.ResponseRecorder
	finished  atomic.Int32
	done      chan struct{}
}

func (env *cancelTestEnv) serveBatch(count int, body string) *relayBatch {
	batch := &relayBatch{done: make(chan struct{})}
	start := make(chan struct{})
	for range count {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+env.key)
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		batch.recorders = append(batch.recorders, recorder)
		go func() {
			<-start
			env.engine.ServeHTTP(recorder, req)
			if int(batch.finished.Add(1)) == count {
				close(batch.done)
			}
		}()
	}
	close(start)
	return batch
}

// waitSettled waits until every request is either held by the upstream
// (accepted) or has returned (rejected), and returns the accepted count.
func (batch *relayBatch) waitSettled(t *testing.T, upstream *blockingChatUpstream) int {
	t.Helper()
	total := int32(len(batch.recorders))
	require.Eventually(t, func() bool {
		return upstream.arrived.Load()+batch.finished.Load() == total
	}, 20*time.Second, 20*time.Millisecond, "every request must reach the upstream or be rejected")
	return int(upstream.arrived.Load())
}

func (batch *relayBatch) statusCounts() map[int]int {
	counts := map[int]int{}
	for _, recorder := range batch.recorders {
		counts[recorder.Code]++
	}
	return counts
}

func (env *cancelTestEnv) requireConsumeLogs(t *testing.T, count int) []model.Log {
	t.Helper()
	var logs []model.Log
	require.Eventually(t, func() bool {
		logs = nil
		return model.LOG_DB.Where("type = ?", model.LogTypeConsume).Find(&logs).Error == nil && len(logs) == count
	}, 5*time.Second, 50*time.Millisecond, "every accepted request must be settled with one consume log")
	return logs
}

// A request without max_tokens holds the default output estimate while the
// upstream works, and is settled on the actual usage once it answers.
func TestRelayPreConsumeDefaultOutputReservedThenSettledOnUsage(t *testing.T) {
	upstream := newBlockingChatUpstream(t)
	env := setupRelayClientCancelTest(t, upstream.server.URL)
	setRelayPreConsumeDefaultOutputTokens(t, defaultOutputTestTokens)
	_, withOutput := defaultOutputTestQuotas(t)

	batch := env.serveBatch(1, defaultOutputTestBody)
	require.Equal(t, 1, batch.waitSettled(t, upstream))
	userDuring, tokenDuring := env.quotas(t)
	require.Equal(t, cancelTestUserQuota-withOutput, userDuring, "the reservation includes the default output tokens")
	require.Equal(t, cancelTestTokenQuota-withOutput, tokenDuring)

	close(upstream.release)
	waitFor(t, batch.done, 10*time.Second, "relay handler to return")
	require.Equal(t, http.StatusOK, batch.recorders[0].Code)

	log := env.requireOneConsumeLog(t)
	require.Equal(t, defaultOutputTestPromptTokens, log.PromptTokens)
	require.Equal(t, defaultOutputTestCompletionTokens, log.CompletionTokens)
	require.Positive(t, log.Quota)
	require.NotEqual(t, withOutput, log.Quota, "the charge is the actual usage, not the estimate")
	userAfter, tokenAfter := env.quotas(t)
	require.Equal(t, cancelTestUserQuota-log.Quota, userAfter, "only the actual cost is charged")
	require.Equal(t, cancelTestTokenQuota-log.Quota, tokenAfter)
	env.requireChannelsHealthy(t)
}

// The same request with max_tokens is reserved on max_tokens alone: the default
// is not added on top.
func TestRelayPreConsumeDefaultOutputNotAddedToMaxTokens(t *testing.T) {
	upstream := newBlockingChatUpstream(t)
	env := setupRelayClientCancelTest(t, upstream.server.URL)
	setRelayPreConsumeDefaultOutputTokens(t, defaultOutputTestTokens)
	modelRatio, _, _ := ratio_setting.GetModelRatio("gpt-4o-mini")
	want, err := common.QuotaFromFloatStrict(float64(common.GetUserQuotaSettings().PreConsumedQuota+1000) * modelRatio * ratio_setting.GetGroupRatio("default"))
	require.NoError(t, err)

	batch := env.serveBatch(1, `{"model":"gpt-4o-mini","max_tokens":1000,"messages":[{"role":"user","content":"hi"}]}`)
	require.Equal(t, 1, batch.waitSettled(t, upstream))
	userDuring, tokenDuring := env.quotas(t)
	require.Equal(t, cancelTestUserQuota-want, userDuring)
	require.Equal(t, cancelTestTokenQuota-want, tokenDuring)

	close(upstream.release)
	waitFor(t, batch.done, 10*time.Second, "relay handler to return")
	log := env.requireOneConsumeLog(t)
	userAfter, _ := env.quotas(t)
	require.Equal(t, cancelTestUserQuota-log.Quota, userAfter)
}

// With the default set to 0 the reservation is the amount from before this
// feature.
func TestRelayPreConsumeDefaultOutputDisabled(t *testing.T) {
	upstream := newBlockingChatUpstream(t)
	env := setupRelayClientCancelTest(t, upstream.server.URL)
	setRelayPreConsumeDefaultOutputTokens(t, 0)
	floor, _ := defaultOutputTestQuotas(t)

	batch := env.serveBatch(1, defaultOutputTestBody)
	require.Equal(t, 1, batch.waitSettled(t, upstream))
	userDuring, tokenDuring := env.quotas(t)
	require.Equal(t, cancelTestUserQuota-floor, userDuring, "no output estimate when the default is off")
	require.Equal(t, cancelTestTokenQuota-floor, tokenDuring)

	close(upstream.release)
	waitFor(t, batch.done, 10*time.Second, "relay handler to return")
	require.Equal(t, http.StatusOK, batch.recorders[0].Code)
	log := env.requireOneConsumeLog(t)
	userAfter, tokenAfter := env.quotas(t)
	require.Equal(t, cancelTestUserQuota-log.Quota, userAfter)
	require.Equal(t, cancelTestTokenQuota-log.Quota, tokenAfter)
}

// A request sent alone is accepted whenever it was accepted before: a balance
// that covers the floor but not the estimate reserves the whole balance.
// Below the floor it is rejected, as before.
func TestRelayPreConsumeDefaultOutputSingleRequestKeepsFloor(t *testing.T) {
	upstream := newBlockingChatUpstream(t)
	env := setupRelayClientCancelTest(t, upstream.server.URL)
	setRelayPreConsumeDefaultOutputTokens(t, defaultOutputTestTokens)
	floor, withOutput := defaultOutputTestQuotas(t)

	belowFloor := floor - 1
	env.setUserQuota(t, belowFloor)
	rejected := env.serveBatch(1, defaultOutputTestBody)
	waitFor(t, rejected.done, 10*time.Second, "the rejected request to return")
	require.Equal(t, http.StatusForbidden, rejected.recorders[0].Code)
	require.Contains(t, rejected.recorders[0].Body.String(), "insufficient_user_quota")
	require.Zero(t, upstream.arrived.Load(), "a rejected request never reaches the upstream")
	userQuota, tokenQuota := env.quotas(t)
	require.Equal(t, belowFloor, userQuota)
	require.Equal(t, cancelTestTokenQuota, tokenQuota)

	between := floor + 10
	require.Less(t, between, withOutput)
	env.setUserQuota(t, between)
	batch := env.serveBatch(1, defaultOutputTestBody)
	require.Equal(t, 1, batch.waitSettled(t, upstream), "a balance above the floor must still be accepted")
	userDuring, tokenDuring := env.quotas(t)
	require.Zero(t, userDuring, "the whole balance is held, not just the floor")
	require.Equal(t, cancelTestTokenQuota-between, tokenDuring)

	close(upstream.release)
	waitFor(t, batch.done, 10*time.Second, "relay handler to return")
	require.Equal(t, http.StatusOK, batch.recorders[0].Code)
	log := env.requireOneConsumeLog(t)
	userAfter, tokenAfter := env.quotas(t)
	require.Equal(t, between-log.Quota, userAfter)
	require.Equal(t, cancelTestTokenQuota-log.Quota, tokenAfter)
}

// Eight requests without max_tokens race for a balance of two full
// reservations plus a remainder above the floor. Two hold the full estimate,
// one holds the remainder, and the balance is then empty: the other five are
// rejected. After settlement the balance is short by less than the cost of one
// request.
func TestRelayPreConsumeDefaultOutputBoundsConcurrentRequests(t *testing.T) {
	upstream := newBlockingChatUpstream(t)
	env := setupRelayClientCancelTest(t, upstream.server.URL)
	setRelayPreConsumeDefaultOutputTokens(t, defaultOutputTestTokens)
	floor, withOutput := defaultOutputTestQuotas(t)

	const requests = 8
	remainder := floor + 10
	require.Less(t, remainder, withOutput)
	balance := 2*withOutput + remainder
	require.GreaterOrEqual(t, balance, requests*floor, "reserving the floor alone would admit every request")
	env.setUserQuota(t, balance)

	batch := env.serveBatch(requests, defaultOutputTestBody)
	accepted := batch.waitSettled(t, upstream)
	require.Equal(t, 3, accepted, "two full reservations and one of the remainder")
	require.EqualValues(t, requests-3, batch.finished.Load())
	userDuring, tokenDuring := env.quotas(t)
	require.Zero(t, userDuring, "the accepted requests hold the whole balance and nothing beyond it")
	require.Equal(t, cancelTestTokenQuota-balance, tokenDuring, "rejected requests hold nothing on the token")

	close(upstream.release)
	waitFor(t, batch.done, 15*time.Second, "relay handlers to return")
	require.Equal(t, map[int]int{http.StatusOK: 3, http.StatusForbidden: requests - 3}, batch.statusCounts())
	for _, recorder := range batch.recorders {
		if recorder.Code == http.StatusForbidden {
			require.Contains(t, recorder.Body.String(), "insufficient_user_quota")
		}
	}

	logs := env.requireConsumeLogs(t, 3)
	cost := logs[0].Quota
	require.Positive(t, cost)
	for _, log := range logs {
		require.Equal(t, cost, log.Quota, "every request used the same tokens")
	}
	userAfter, tokenAfter := env.quotas(t)
	require.Equal(t, balance-3*cost, userAfter, "each accepted request is charged its actual cost once")
	require.Equal(t, cancelTestTokenQuota-3*cost, tokenAfter)
	require.Greater(t, userAfter, -cost, "the overdraft stays below the cost of one request")
	env.requireChannelsHealthy(t)
}

// The same race with the default set to 0 behaves as before this feature:
// every request only holds the floor, all eight are accepted, and settlement
// leaves the balance short by several requests' cost.
func TestRelayPreConsumeDefaultOutputDisabledAdmitsConcurrentRequests(t *testing.T) {
	upstream := newBlockingChatUpstream(t)
	env := setupRelayClientCancelTest(t, upstream.server.URL)
	floor, withOutput := defaultOutputTestQuotas(t)
	setRelayPreConsumeDefaultOutputTokens(t, 0)

	const requests = 8
	balance := 2*withOutput + floor + 10
	require.GreaterOrEqual(t, balance, requests*floor)
	env.setUserQuota(t, balance)

	batch := env.serveBatch(requests, defaultOutputTestBody)
	require.Equal(t, requests, batch.waitSettled(t, upstream), "the floor alone admits every request")
	userDuring, tokenDuring := env.quotas(t)
	require.Equal(t, balance-requests*floor, userDuring)
	require.Equal(t, cancelTestTokenQuota-requests*floor, tokenDuring)

	close(upstream.release)
	waitFor(t, batch.done, 15*time.Second, "relay handlers to return")
	require.Equal(t, map[int]int{http.StatusOK: requests}, batch.statusCounts())

	logs := env.requireConsumeLogs(t, requests)
	cost := logs[0].Quota
	userAfter, _ := env.quotas(t)
	require.Equal(t, balance-requests*cost, userAfter)
	require.Less(t, userAfter, -5*cost, "without the estimate the overdraft is several requests deep")
}
