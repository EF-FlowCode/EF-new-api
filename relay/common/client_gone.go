package common

import (
	"context"
	"time"

	"eflow.local/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

// eflow: upstream calls made on behalf of a client request follow the client's
// request context, so a client (or gateway) disconnect cancels them. The
// cancellation is delayed by a short usage grace: a response that is about to
// finish then still delivers its real usage, and the request is settled on
// what the upstream charged instead of an estimate (or a full refund).
// Background work (channel tests, task polling, probes) builds its own gin
// context whose Request carries no cancellation, so it is not affected.

const upstreamRequestContextKey = "eflow_upstream_request_context"

// upstreamRequestContext is the context of one client request's upstream
// calls. It ends usageGrace after the client context does.
type upstreamRequestContext struct {
	client context.Context
	ctx    context.Context
}

func usageGrace() time.Duration {
	seconds := operation_setting.UpstreamUsageGraceSeconds()
	if seconds <= 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

// ClientRequestContext returns the context upstream calls for this client
// request must derive from. It falls back to context.Background() when there
// is no request (synthetic contexts).
//
// With a usage grace configured the returned context outlives the client
// context by that grace. It must first be called from the request goroutine
// (every upstream call starts there); stream workers only look it up.
func ClientRequestContext(c *gin.Context) context.Context {
	if c == nil || c.Request == nil {
		return context.Background()
	}
	client := c.Request.Context()
	grace := usageGrace()
	if grace <= 0 {
		return client
	}
	if upstream := lookupUpstreamRequestContext(c); upstream != nil {
		return upstream.ctx
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(client))
	// net/http cancels the request context when the handler returns as well,
	// so the upstream context never outlives the request by more than grace.
	context.AfterFunc(client, func() {
		time.AfterFunc(grace, cancel)
	})
	c.Set(upstreamRequestContextKey, &upstreamRequestContext{client: client, ctx: ctx})
	return ctx
}

// lookupUpstreamRequestContext returns the upstream context created for the
// current client request context, or nil. It never creates one.
func lookupUpstreamRequestContext(c *gin.Context) *upstreamRequestContext {
	if c == nil || c.Request == nil {
		return nil
	}
	value, ok := c.Get(upstreamRequestContextKey)
	if !ok {
		return nil
	}
	upstream, ok := value.(*upstreamRequestContext)
	if !ok || upstream.client != c.Request.Context() {
		return nil
	}
	return upstream
}

// ClientRequestDone reports whether the client request context has ended,
// i.e. the client disconnected (or the server already gave up on it). A
// failure observed in that state is a client cancellation, not a channel
// failure.
func ClientRequestDone(c *gin.Context) bool {
	return c != nil && c.Request != nil && c.Request.Context().Err() != nil
}

// UsageGraceContext returns the upstream context while the usage grace is
// running: the client is gone, the upstream call is still alive and whatever
// it returns is read for billing only. ok is false outside that window.
func UsageGraceContext(c *gin.Context) (ctx context.Context, ok bool) {
	if !ClientRequestDone(c) {
		return nil, false
	}
	upstream := lookupUpstreamRequestContext(c)
	if upstream == nil || upstream.ctx.Err() != nil {
		return nil, false
	}
	return upstream.ctx, true
}

// UsageGraceActive reports whether the client is gone while its upstream call
// is still being read for usage. Writes to the client are pointless then and
// must be skipped instead of failing the response.
func UsageGraceActive(c *gin.Context) bool {
	_, ok := UsageGraceContext(c)
	return ok
}
