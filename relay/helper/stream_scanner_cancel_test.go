package helper

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	relaycommon "eflow.local/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// transportCancelBody mimics an upstream body whose request runs under the
// client context: once the client leaves, a blocked Read fails with the
// context error (and may hand back a truncated line first).
type transportCancelBody struct {
	ctx  context.Context
	sent atomic.Bool
}

func (b *transportCancelBody) Read(p []byte) (int, error) {
	if b.sent.CompareAndSwap(false, true) {
		return copy(p, "data: {\"id\":1}\n\n"), nil
	}
	<-b.ctx.Done()
	return copy(p, "data: {\"trunc"), b.ctx.Err()
}

func (b *transportCancelBody) Close() error { return nil }

func TestStreamScannerHandler_TransportCancelIsClientGone(t *testing.T) {
	for range 20 { // the scanner and the main loop race for the end reason
		ctx, cancel := context.WithCancel(context.Background())
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil).WithContext(ctx)
		info := &relaycommon.RelayInfo{DisablePing: true, ChannelMeta: &relaycommon.ChannelMeta{}}
		body := &transportCancelBody{ctx: ctx}

		var got []string
		first := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			StreamScannerHandler(c, &http.Response{Body: io.NopCloser(body)}, info, func(data string, sr *StreamResult) {
				got = append(got, data)
				if len(got) == 1 {
					close(first)
				}
			})
		}()
		<-first
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("handler did not return after client cancel")
		}
		require.Equal(t, []string{`{"id":1}`}, got, "a truncated event read after the disconnect must be dropped")
		require.Equal(t, relaycommon.StreamEndReasonClientGone, info.StreamStatus.EndReason, info.StreamStatus.Summary())
		require.False(t, info.StreamStatus.IsServerSideError())
	}
}
