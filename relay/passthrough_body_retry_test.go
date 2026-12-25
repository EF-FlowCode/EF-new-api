package relay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/relay/channel"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// passThroughTestAdaptor implements only what DoApiRequest uses.
type passThroughTestAdaptor struct {
	channel.Adaptor
	url string
}

func (a passThroughTestAdaptor) GetRequestURL(*relaycommon.RelayInfo) (string, error) {
	return a.url, nil
}

func (a passThroughTestAdaptor) SetupRequestHeader(*gin.Context, *http.Header, *relaycommon.RelayInfo) error {
	return nil
}

type receivedBody struct {
	size int64
	sum  [sha256.Size]byte
	err  error
}

func readReceivedBody(r io.Reader) receivedBody {
	h := sha256.New()
	n, err := io.Copy(h, r)
	var got receivedBody
	got.size, got.err = n, err
	copy(got.sum[:], h.Sum(nil))
	return got
}

// largePassThroughBody stores a body well above the 1 MB disk cache threshold
// and larger than loopback socket buffers, so an attempt whose upstream stops
// reading is still sending it when the next attempt starts.
func largePassThroughBody(t *testing.T) (*gin.Context, common.BodyStorage, []byte) {
	t.Helper()
	previous := common.GetDiskCacheConfig()
	t.Cleanup(func() { common.SetDiskCacheConfig(previous) })
	common.SetDiskCacheConfig(common.DiskCacheConfig{Enabled: true, ThresholdMB: 1, MaxSizeMB: 128, Path: t.TempDir()})

	payload := []byte(`{"model":"gpt-test","input":"` + string(bytes.Repeat([]byte("0123456789abcdef"), 2<<20)) + `"}`)
	storage, err := common.CreateBodyStorage(payload)
	require.NoError(t, err)
	require.True(t, storage.IsDisk())

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(common.KeyBodyStorage, storage)
	t.Cleanup(func() { common.CleanupBodyStorage(c) })
	return c, storage, payload
}

func passThroughTestInfo() *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{OriginModelName: "gpt-test", ChannelMeta: &relaycommon.ChannelMeta{}}
}

// A pass-through retry builds its body from the same storage while the
// transport of the failed attempt may still be writing. Each attempt must send
// the whole body, and an early upstream response must not abort the body that
// is still being written.
func TestPassThroughRetrySendsCompleteBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	t.Cleanup(service.ResetProxyClientCache)
	c, _, payload := largePassThroughBody(t)
	want := sha256.Sum256(payload)

	release := make(chan struct{})
	firstStarted := make(chan struct{})
	firstGot := make(chan receivedBody, 1)
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Answer before reading the body, as an upstream rejecting a request
		// early does, then read the rest once the retry has been sent.
		if err := http.NewResponseController(w).EnableFullDuplex(); err != nil {
			firstGot <- receivedBody{err: err}
			return
		}
		head := make([]byte, 64<<10)
		if _, err := io.ReadFull(r.Body, head); err != nil {
			firstGot <- receivedBody{err: err}
			return
		}
		w.WriteHeader(http.StatusBadGateway)
		_ = http.NewResponseController(w).Flush()
		close(firstStarted)
		<-release
		rest := readReceivedBody(io.MultiReader(bytes.NewReader(head), r.Body))
		firstGot <- rest
		_, _ = w.Write([]byte(`{"error":"retry"}`))
	}))
	t.Cleanup(first.Close)
	// Runs before first.Close so a failed assertion cannot leave the handler
	// blocked and hang the cleanup.
	var releaseOnce sync.Once
	releaseFirst := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseFirst)
	secondGot := make(chan receivedBody, 1)
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondGot <- readReceivedBody(r.Body)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(second.Close)

	info := passThroughTestInfo()
	storage, err := common.GetBodyStorage(c)
	require.NoError(t, err)
	body, closer, err := passThroughRequestBody(info, storage)
	require.NoError(t, err)
	require.Nil(t, closer, "pass-through without edits reuses the stored body")
	firstResp, err := channel.DoApiRequest(passThroughTestAdaptor{url: first.URL}, c, info, body)
	require.NoError(t, err)
	defer firstResp.Body.Close()
	require.Equal(t, http.StatusBadGateway, firstResp.StatusCode)
	select {
	case <-firstStarted:
	case got := <-firstGot:
		t.Fatalf("the first upstream failed before answering: %v", got.err)
	case <-time.After(10 * time.Second):
		t.Fatal("the first upstream did not answer")
	}

	// The retry loop reads the stored body again, which rewinds the shared
	// storage cursor, and forwards it to the next channel.
	storage, err = common.GetBodyStorage(c)
	require.NoError(t, err)
	retryBody, closer, err := passThroughRequestBody(info, storage)
	require.NoError(t, err)
	require.Nil(t, closer)
	secondResp, err := channel.DoApiRequest(passThroughTestAdaptor{url: second.URL}, c, info, retryBody)
	require.NoError(t, err)
	defer secondResp.Body.Close()
	require.Equal(t, http.StatusOK, secondResp.StatusCode)
	got := <-secondGot
	require.NoError(t, got.err)
	require.EqualValues(t, len(payload), got.size)
	require.Equal(t, want, got.sum, "the retry must send the complete body")

	releaseFirst()
	select {
	case got = <-firstGot:
	case <-time.After(10 * time.Second):
		t.Fatal("the first upstream did not receive its body")
	}
	require.NoError(t, got.err)
	require.EqualValues(t, len(payload), got.size)
	require.Equal(t, want, got.sum, "the first attempt must keep sending its complete body after the early response")
	respBody, err := io.ReadAll(firstResp.Body)
	require.NoError(t, err, "the connection carrying the early response must stay usable")
	require.JSONEq(t, `{"error":"retry"}`, string(respBody))
}

// With a usage grace, a client that disconnects while a large pass-through
// body is still being sent leaves the upstream call running: the upstream
// receives the whole body and its answer is still returned for settlement.
func TestPassThroughBodyCompletesDuringUsageGrace(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	t.Cleanup(service.ResetProxyClientCache)
	old := constant.UpstreamUsageGraceSeconds
	constant.UpstreamUsageGraceSeconds = 5
	t.Cleanup(func() { constant.UpstreamUsageGraceSeconds = old })
	c, _, payload := largePassThroughBody(t)
	clientCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.Request = c.Request.WithContext(clientCtx)

	arrived := make(chan struct{})
	release := make(chan struct{})
	got := make(chan receivedBody, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		head := make([]byte, 64<<10)
		if _, err := io.ReadFull(r.Body, head); err != nil {
			got <- receivedBody{err: err}
			return
		}
		close(arrived)
		<-release
		got <- readReceivedBody(io.MultiReader(bytes.NewReader(head), r.Body))
		_, _ = w.Write([]byte(`{"usage":{"total_tokens":1}}`))
	}))
	t.Cleanup(server.Close)
	var releaseOnce sync.Once
	releaseUpstream := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseUpstream)

	info := passThroughTestInfo()
	storage, err := common.GetBodyStorage(c)
	require.NoError(t, err)
	body, _, err := passThroughRequestBody(info, storage)
	require.NoError(t, err)
	type result struct {
		resp *http.Response
		err  error
	}
	done := make(chan result, 1)
	go func() {
		resp, err := channel.DoApiRequest(passThroughTestAdaptor{url: server.URL}, c, info, body)
		done <- result{resp, err}
	}()
	select {
	case <-arrived:
	case received := <-got:
		t.Fatalf("the upstream failed reading the body: %v", received.err)
	case <-time.After(10 * time.Second):
		t.Fatal("the request did not reach the upstream")
	}
	cancel()
	require.True(t, relaycommon.ClientRequestDone(c))
	require.True(t, relaycommon.UsageGraceActive(c), "the upstream call outlives the client during the grace")
	releaseUpstream()

	var res result
	select {
	case res = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("DoApiRequest did not return during the grace")
	}
	require.NoError(t, res.err)
	defer res.resp.Body.Close()
	require.Equal(t, http.StatusOK, res.resp.StatusCode)
	received := <-got
	require.NoError(t, received.err)
	require.EqualValues(t, len(payload), received.size)
	require.Equal(t, sha256.Sum256(payload), received.sum)
	respBody, err := io.ReadAll(res.resp.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"usage":{"total_tokens":1}}`, string(respBody))
}

// Without a grace the upstream call still ends with the client, even while
// the body is being sent.
func TestPassThroughBodyCancelledWithClientWithoutGrace(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	t.Cleanup(service.ResetProxyClientCache)
	old := constant.UpstreamUsageGraceSeconds
	constant.UpstreamUsageGraceSeconds = 0
	t.Cleanup(func() { constant.UpstreamUsageGraceSeconds = old })
	c, _, _ := largePassThroughBody(t)
	clientCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.Request = c.Request.WithContext(clientCtx)

	arrived := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadFull(r.Body, make([]byte, 64<<10))
		close(arrived)
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})

	info := passThroughTestInfo()
	storage, err := common.GetBodyStorage(c)
	require.NoError(t, err)
	body, _, err := passThroughRequestBody(info, storage)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() {
		resp, err := channel.DoApiRequest(passThroughTestAdaptor{url: server.URL}, c, info, body)
		if resp != nil {
			_ = resp.Body.Close()
		}
		done <- err
	}()
	<-arrived
	cancel()
	select {
	case err := <-done:
		require.Error(t, err)
		require.False(t, relaycommon.UsageGraceActive(c))
	case <-time.After(5 * time.Second):
		t.Fatal("DoApiRequest did not return after the client left")
	}
}
