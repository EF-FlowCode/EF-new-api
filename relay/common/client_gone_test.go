package common

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eflow.local/new-api/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newClientGoneContext(t *testing.T) (*gin.Context, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil).WithContext(ctx)
	return c, cancel
}

func setUsageGraceSeconds(t *testing.T, seconds int) {
	t.Helper()
	old := constant.UpstreamUsageGraceSeconds
	constant.UpstreamUsageGraceSeconds = seconds
	t.Cleanup(func() { constant.UpstreamUsageGraceSeconds = old })
}

func TestClientRequestContext_NoGraceFollowsClient(t *testing.T) {
	setUsageGraceSeconds(t, 0)
	c, cancel := newClientGoneContext(t)

	upstream := ClientRequestContext(c)
	require.NoError(t, upstream.Err())
	cancel()
	require.ErrorIs(t, upstream.Err(), context.Canceled, "without a grace the upstream call ends with the client")
	require.True(t, ClientRequestDone(c))
	require.False(t, UsageGraceActive(c))
}

func TestClientRequestContext_GraceOutlivesClient(t *testing.T) {
	setUsageGraceSeconds(t, 1)
	c, cancel := newClientGoneContext(t)

	upstream := ClientRequestContext(c)
	require.Same(t, upstream, ClientRequestContext(c), "one upstream context per client request")
	require.False(t, UsageGraceActive(c), "no grace while the client is connected")

	cancel()
	require.True(t, ClientRequestDone(c))
	require.NoError(t, upstream.Err(), "the upstream call survives the disconnect")
	require.True(t, UsageGraceActive(c))
	graceCtx, ok := UsageGraceContext(c)
	require.True(t, ok)
	require.Same(t, upstream, graceCtx)

	select {
	case <-upstream.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("the upstream context did not end after the grace")
	}
	require.False(t, UsageGraceActive(c), "the grace is over once the upstream call was cancelled")
}

func TestUsageGraceActive_NoUpstreamCallMade(t *testing.T) {
	setUsageGraceSeconds(t, 1)
	c, cancel := newClientGoneContext(t)

	// Adaptors that call upstream under the raw request context never create
	// the lingering context; for them a disconnect stays an immediate stop.
	cancel()
	require.False(t, UsageGraceActive(c))
}
