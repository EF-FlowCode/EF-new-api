package router

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"

	"github.com/stretchr/testify/require"
)

func setRelayUsageGrace(t *testing.T, seconds int) {
	t.Helper()
	old := constant.UpstreamUsageGraceSeconds
	constant.UpstreamUsageGraceSeconds = seconds
	t.Cleanup(func() { constant.UpstreamUsageGraceSeconds = old })
}

func (env *cancelTestEnv) requireOneConsumeLog(t *testing.T) model.Log {
	t.Helper()
	var logs []model.Log
	require.Eventually(t, func() bool {
		logs = nil
		return model.LOG_DB.Where("type = ?", model.LogTypeConsume).Find(&logs).Error == nil && len(logs) == 1
	}, 3*time.Second, 50*time.Millisecond, "the request must be settled with one consume log")
	return logs[0]
}

// A client that leaves as soon as it has the answer, just before the upstream
// sends its final usage, must still be billed on that usage: the visible text
// alone misses whatever the upstream charged without streaming it.
func TestRelayUsageGraceMidStreamSettlesUpstreamUsage(t *testing.T) {
	setRelayUsageGrace(t, 5)
	var hits atomic.Int32
	answerSent := make(chan struct{}, 4)
	clientLeft := make(chan struct{})
	upstreamCancelled := make(chan struct{}, 4)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		hits.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, "data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"gpt-4o-mini\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"42\"}}]}\n\n")
		w.(http.Flusher).Flush()
		answerSent <- struct{}{}
		select {
		case <-clientLeft:
		case <-r.Context().Done():
			upstreamCancelled <- struct{}{}
			return
		}
		// The upstream is still connected after the client left and finishes.
		time.Sleep(300 * time.Millisecond)
		if r.Context().Err() != nil {
			upstreamCancelled <- struct{}{}
			return
		}
		_, _ = fmt.Fprint(w, "data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"gpt-4o-mini\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"gpt-4o-mini\",\"choices\":[],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":4321,\"total_tokens\":4332}}\n\n")
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		w.(http.Flusher).Flush()
	}))
	defer upstream.Close()
	env := setupRelayClientCancelTest(t, upstream.URL)

	cancel, done := env.serve(`{"model":"gpt-4o-mini","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	defer cancel()
	waitFor(t, answerSent, 10*time.Second, "the answer chunk")
	time.Sleep(300 * time.Millisecond) // let the relay forward it

	cancel()
	close(clientLeft)
	waitFor(t, done, 4*time.Second, "relay handler to return once the upstream finished")
	require.Empty(t, upstreamCancelled, "the upstream call must survive the disconnect for the grace")

	log := env.requireOneConsumeLog(t)
	require.Equal(t, 11, log.PromptTokens, "billed on the upstream usage")
	require.Equal(t, 4321, log.CompletionTokens, "billed on the upstream usage, not on the visible text")
	userAfter, tokenAfter := env.quotas(t)
	require.Equal(t, cancelTestUserQuota-log.Quota, userAfter, "user charged exactly the settled quota")
	require.Equal(t, cancelTestTokenQuota-log.Quota, tokenAfter, "token charged exactly the settled quota")
	require.EqualValues(t, 1, hits.Load())
	env.requireChannelsHealthy(t)
}

// An upstream that is still generating when the grace runs out is cancelled,
// and the request is settled on what was streamed, as without a grace.
func TestRelayUsageGraceExpiresMidStream(t *testing.T) {
	setRelayUsageGrace(t, 1)
	answerSent := make(chan struct{}, 4)
	upstreamCancelled := make(chan struct{}, 4)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, "data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"gpt-4o-mini\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello streaming world\"}}]}\n\n")
		w.(http.Flusher).Flush()
		answerSent <- struct{}{}
		select {
		case <-r.Context().Done():
			upstreamCancelled <- struct{}{}
		case <-time.After(20 * time.Second):
		}
	}))
	defer upstream.Close()
	env := setupRelayClientCancelTest(t, upstream.URL)

	cancel, done := env.serve(`{"model":"gpt-4o-mini","stream":true,"max_tokens":100000,"messages":[{"role":"user","content":"hi"}]}`)
	defer cancel()
	waitFor(t, answerSent, 10*time.Second, "the first chunk")
	userDuring, _ := env.quotas(t)
	preConsumed := cancelTestUserQuota - userDuring
	time.Sleep(300 * time.Millisecond)

	cancelledAt := time.Now()
	cancel()
	waitFor(t, upstreamCancelled, 4*time.Second, "upstream to be cancelled after the grace")
	require.GreaterOrEqual(t, time.Since(cancelledAt), 900*time.Millisecond, "the upstream call stays alive for the grace")
	waitFor(t, done, 5*time.Second, "relay handler to return")

	log := env.requireOneConsumeLog(t)
	require.Positive(t, log.CompletionTokens, "usage is counted from what was streamed")
	require.Less(t, log.Quota, preConsumed, "not charged for the full max_tokens estimate")
	env.requireChannelsHealthy(t)
}

// A non-stream response that arrives within the grace is settled on its usage
// instead of being refunded in full.
func TestRelayUsageGraceNonStreamSettlesUpstreamUsage(t *testing.T) {
	setRelayUsageGrace(t, 5)
	var hits atomic.Int32
	arrived := make(chan struct{}, 4)
	clientLeft := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		hits.Add(1)
		arrived <- struct{}{}
		select {
		case <-clientLeft:
		case <-r.Context().Done():
			return
		}
		time.Sleep(300 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"id":"c1","object":"chat.completion","created":1,"model":"gpt-4o-mini","choices":[{"index":0,"message":{"role":"assistant","content":"42"},"finish_reason":"stop"}],"usage":{"prompt_tokens":11,"completion_tokens":4321,"total_tokens":4332}}`)
	}))
	defer upstream.Close()
	env := setupRelayClientCancelTest(t, upstream.URL)

	cancel, done := env.serve(`{"model":"gpt-4o-mini","messages":[{"role":"user","content":"hi"}]}`)
	defer cancel()
	waitFor(t, arrived, 10*time.Second, "upstream request")

	cancel()
	close(clientLeft)
	waitFor(t, done, 4*time.Second, "relay handler to return once the upstream answered")

	log := env.requireOneConsumeLog(t)
	require.Equal(t, 11, log.PromptTokens)
	require.Equal(t, 4321, log.CompletionTokens, "billed on what the upstream generated and charged")
	userAfter, tokenAfter := env.quotas(t)
	require.Equal(t, cancelTestUserQuota-log.Quota, userAfter)
	require.Equal(t, cancelTestTokenQuota-log.Quota, tokenAfter)
	require.EqualValues(t, 1, hits.Load(), "no other channel may be tried after the client left")
	env.requireChannelsHealthy(t)
}
