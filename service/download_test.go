package service

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const downloadTestURL = "http://8.8.8.8/files/report.pdf?token=secret-token"

func setDownloadTimeoutSeconds(t *testing.T, seconds int) {
	t.Helper()
	old := constant.DownloadTimeoutSeconds
	constant.DownloadTimeoutSeconds = seconds
	t.Cleanup(func() { constant.DownloadTimeoutSeconds = old })
}

// downloadBlockingBody 模拟一个迟迟不给数据的响应体：只有请求上下文结束时读取才返回。
type downloadBlockingBody struct {
	ctx    context.Context
	closed atomic.Bool
}

func (b *downloadBlockingBody) Read([]byte) (int, error) {
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func (b *downloadBlockingBody) Close() error {
	b.closed.Store(true)
	return nil
}

func downloadBlockingBodyAdapter(body **downloadBlockingBody) outboundHTTPAdapter {
	return outboundHTTPAdapterFunc(func(ctx context.Context, _ outboundRequest) (*http.Response, error) {
		*body = &downloadBlockingBody{ctx: ctx}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: *body}, nil
	})
}

func TestDownloadRequestTotalTimeoutCoversHeadersAndBody(t *testing.T) {
	configureOutboundPolicySSRF(t)
	setDownloadTimeoutSeconds(t, 1)

	t.Run("waiting for response headers", func(t *testing.T) {
		adapter := outboundHTTPAdapterFunc(func(ctx context.Context, _ outboundRequest) (*http.Response, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		})
		started := time.Now()
		resp, err := doDownloadRequest(context.Background(), adapter, false, downloadTestURL)
		require.Nil(t, resp)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Less(t, time.Since(started), 10*time.Second)
	})

	t.Run("reading the response body", func(t *testing.T) {
		var body *downloadBlockingBody
		started := time.Now()
		resp, err := doDownloadRequest(context.Background(), downloadBlockingBodyAdapter(&body), false, downloadTestURL)
		require.NoError(t, err)
		_, err = io.ReadAll(resp.Body)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Less(t, time.Since(started), 10*time.Second)
		require.NoError(t, resp.Body.Close())
		require.True(t, body.closed.Load())
	})
}

func TestDownloadRequestFollowsCallerContext(t *testing.T) {
	configureOutboundPolicySSRF(t)
	setDownloadTimeoutSeconds(t, 60)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var body *downloadBlockingBody
	resp, err := doDownloadRequest(ctx, downloadBlockingBodyAdapter(&body), false, downloadTestURL)
	require.NoError(t, err)
	defer resp.Body.Close()

	cancel()
	_, err = io.ReadAll(resp.Body)
	require.ErrorIs(t, err, context.Canceled)
}

func TestDownloadRequestReleasesTimeoutOnClose(t *testing.T) {
	configureOutboundPolicySSRF(t)
	setDownloadTimeoutSeconds(t, 60)

	var requestCtx context.Context
	upstreamBody := &outboundTrackingBody{Reader: bytes.NewReader([]byte("file"))}
	adapter := outboundHTTPAdapterFunc(func(ctx context.Context, _ outboundRequest) (*http.Response, error) {
		requestCtx = ctx
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: upstreamBody}, nil
	})

	resp, err := doDownloadRequest(context.Background(), adapter, false, downloadTestURL)
	require.NoError(t, err)
	_, hasDeadline := requestCtx.Deadline()
	require.True(t, hasDeadline)
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, "file", string(data))
	require.NoError(t, requestCtx.Err(), "the timeout context must stay alive until the body is closed")

	require.NoError(t, resp.Body.Close())
	require.True(t, upstreamBody.closed)
	require.ErrorIs(t, requestCtx.Err(), context.Canceled)
}

func TestDownloadRequestTimeoutCanBeDisabled(t *testing.T) {
	configureOutboundPolicySSRF(t)
	setDownloadTimeoutSeconds(t, 0)

	var requestCtx context.Context
	adapter := outboundHTTPAdapterFunc(func(ctx context.Context, _ outboundRequest) (*http.Response, error) {
		requestCtx = ctx
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(nil))}, nil
	})

	resp, err := doDownloadRequest(context.Background(), adapter, false, downloadTestURL)
	require.NoError(t, err)
	defer resp.Body.Close()
	_, hasDeadline := requestCtx.Deadline()
	require.False(t, hasDeadline)
}

type downloadLogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *downloadLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *downloadLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestDownloadRequestLogMasksURL(t *testing.T) {
	configureOutboundPolicySSRF(t)
	setDownloadTimeoutSeconds(t, 60)

	for _, throughWorker := range []bool{false, true} {
		logs := &downloadLogBuffer{}
		common.LogWriterMu.Lock()
		oldWriter := gin.DefaultWriter
		gin.DefaultWriter = logs
		common.LogWriterMu.Unlock()

		adapter := outboundHTTPAdapterFunc(func(context.Context, outboundRequest) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(nil))}, nil
		})
		resp, err := doDownloadRequest(context.Background(), adapter, throughWorker, downloadTestURL, "test")

		common.LogWriterMu.Lock()
		gin.DefaultWriter = oldWriter
		common.LogWriterMu.Unlock()

		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		output := logs.String()
		require.Contains(t, output, "reason: test", "throughWorker=%v", throughWorker)
		require.NotContains(t, output, "secret-token", "throughWorker=%v", throughWorker)
		require.NotContains(t, output, "8.8.8.8", "throughWorker=%v", throughWorker)
		require.NotContains(t, output, "report.pdf", "throughWorker=%v", throughWorker)
	}
}

func TestDownloadRequestContextFollowsGinRequest(t *testing.T) {
	require.Equal(t, context.Background(), downloadRequestContext(nil))
	require.Equal(t, context.Background(), downloadRequestContext(&gin.Context{}))

	ctx, cancel := context.WithCancel(context.Background())
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil).WithContext(ctx)
	require.NoError(t, downloadRequestContext(c).Err())
	cancel()
	require.ErrorIs(t, downloadRequestContext(c).Err(), context.Canceled)
}

// 客户端已断开时，按 URL 加载文件不再发起下载。
func TestLoadFromURLStopsWhenClientGone(t *testing.T) {
	configureOutboundPolicySSRF(t)
	setDownloadTimeoutSeconds(t, 60)
	InitHttpClient()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil).WithContext(ctx)

	started := time.Now()
	_, err := loadFromURL(c, downloadTestURL, "test")
	require.ErrorIs(t, err, context.Canceled)
	require.Less(t, time.Since(started), 10*time.Second)

	_, err = GetFileTypeFromUrl(c, downloadTestURL, "test")
	require.ErrorIs(t, err, context.Canceled)
}
