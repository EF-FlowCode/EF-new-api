package helper

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"eflow.local/new-api/constant"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// usageGraceBody mimics an upstream stream that is still generating when the
// client leaves: the first event is delivered, the tail (usage + [DONE]) only
// once release is closed. Its reads follow the upstream context, so they fail
// with a truncated line when the usage grace runs out first.
type usageGraceBody struct {
	ctx     context.Context
	release chan struct{}
	step    atomic.Int32
}

func (b *usageGraceBody) Read(p []byte) (int, error) {
	switch b.step.Add(1) {
	case 1:
		return copy(p, "data: {\"id\":1}\n\n"), nil
	case 2:
		select {
		case <-b.release:
			return copy(p, "data: {\"usage\":{\"completion_tokens\":7}}\n\ndata: [DONE]\n\n"), nil
		case <-b.ctx.Done():
			return copy(p, "data: {\"trunc"), b.ctx.Err()
		}
	default:
		return 0, io.EOF
	}
}

func (b *usageGraceBody) Close() error { return nil }

func setUsageGrace(t *testing.T, seconds int) {
	t.Helper()
	old := constant.UpstreamUsageGraceSeconds
	constant.UpstreamUsageGraceSeconds = seconds
	t.Cleanup(func() { constant.UpstreamUsageGraceSeconds = old })
}

// runUsageGraceStream starts a stream whose handler forwards every event to
// the client, cancels the client after the first event and returns what the
// handler saw once it finished.
func runUsageGraceStream(t *testing.T, releaseTail bool) (got []string, writeErrs []error, info *relaycommon.RelayInfo, recorder *httptest.ResponseRecorder, elapsed time.Duration) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	recorder = httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil).WithContext(ctx)
	info = &relaycommon.RelayInfo{DisablePing: true, ChannelMeta: &relaycommon.ChannelMeta{}}
	// The upstream call is made under this context before the stream starts.
	body := &usageGraceBody{ctx: relaycommon.ClientRequestContext(c), release: make(chan struct{})}

	first := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		StreamScannerHandler(c, &http.Response{Body: io.NopCloser(body)}, info, func(data string, sr *StreamResult) {
			got = append(got, data)
			if err := StringData(c, data); err != nil {
				writeErrs = append(writeErrs, err)
			}
			if len(got) == 1 {
				close(first)
			}
		})
	}()
	<-first
	start := time.Now()
	cancel()
	if releaseTail {
		close(body.release)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not return after client cancel")
	}
	return got, writeErrs, info, recorder, time.Since(start)
}

func TestStreamScannerHandler_UsageGraceReadsUpstreamUsage(t *testing.T) {
	setUsageGrace(t, 3)
	for range 20 { // the scanner and the main loop race on the disconnect
		got, writeErrs, info, recorder, elapsed := runUsageGraceStream(t, true)

		require.Equal(t, []string{`{"id":1}`, `{"usage":{"completion_tokens":7}}`}, got,
			"the usage event sent after the client left must still reach the handler")
		require.Empty(t, writeErrs, "writes during the usage grace are skipped, not failed")
		require.Equal(t, relaycommon.StreamEndReasonDone, info.StreamStatus.EndReason, info.StreamStatus.Summary())
		require.False(t, info.StreamStatus.ResponseFailed())
		require.NotContains(t, recorder.Body.String(), "usage", "nothing is written to a client that left")
		require.Less(t, elapsed, 2*time.Second, "a stream that ends must not wait for the whole grace")
	}
}

func TestStreamScannerHandler_UsageGraceExpiresAsClientGone(t *testing.T) {
	setUsageGrace(t, 1)
	got, _, info, _, elapsed := runUsageGraceStream(t, false)

	require.Equal(t, []string{`{"id":1}`}, got, "a truncated event read when the grace ran out must be dropped")
	require.Equal(t, relaycommon.StreamEndReasonClientGone, info.StreamStatus.EndReason, info.StreamStatus.Summary())
	require.False(t, info.StreamStatus.IsServerSideError())
	require.GreaterOrEqual(t, elapsed, 900*time.Millisecond, "the upstream call must stay alive for the grace")
	require.Less(t, elapsed, 3*time.Second)
}
