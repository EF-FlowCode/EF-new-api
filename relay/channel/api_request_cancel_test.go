package channel

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// cancelTestAdaptor implements only what DoApiRequest uses.
type cancelTestAdaptor struct {
	Adaptor
	url string
}

func (a cancelTestAdaptor) GetRequestURL(*relaycommon.RelayInfo) (string, error) { return a.url, nil }
func (a cancelTestAdaptor) SetupRequestHeader(*gin.Context, *http.Header, *relaycommon.RelayInfo) error {
	return nil
}

func newBlockingUpstream(t *testing.T) (*httptest.Server, <-chan struct{}, <-chan struct{}) {
	t.Helper()
	arrived := make(chan struct{}, 1)
	cancelled := make(chan struct{}, 1)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// net/http only notices a client disconnect once the body is consumed.
		_, _ = io.Copy(io.Discard, r.Body)
		arrived <- struct{}{}
		select {
		case <-r.Context().Done():
			cancelled <- struct{}{}
		case <-release:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})
	return server, arrived, cancelled
}

func TestDoApiRequestCancelledWithClient(t *testing.T) {
	service.InitHttpClient()
	t.Cleanup(service.ResetProxyClientCache)
	server, arrived, cancelled := newBlockingUpstream(t)

	gin.SetMode(gin.TestMode)
	clientCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{}`)).WithContext(clientCtx)
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{}}

	errCh := make(chan error, 1)
	go func() {
		_, err := DoApiRequest(cancelTestAdaptor{url: server.URL}, c, info, strings.NewReader(`{}`))
		errCh <- err
	}()
	<-arrived
	cancel()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("upstream request was not cancelled with the client")
	}
	select {
	case err := <-errCh:
		require.Error(t, err)
		require.True(t, relaycommon.ClientRequestDone(c))
	case <-time.After(time.Second):
		t.Fatal("DoApiRequest did not return after the client left")
	}
}

// Channel tests and other background callers build their own gin context
// around a bare http.Request (see controller/channel-test.go); its context
// is Background, so an unrelated client disconnect never reaches them.
func TestDoApiRequestSyntheticContextNotCancelled(t *testing.T) {
	service.InitHttpClient()
	t.Cleanup(service.ResetProxyClientCache)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = &http.Request{Method: http.MethodPost, URL: &url.URL{Path: "/v1/chat/completions"}, Header: make(http.Header), Body: http.NoBody}
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{}, IsChannelTest: true}

	resp, err := DoApiRequest(cancelTestAdaptor{url: server.URL}, c, info, strings.NewReader(`{}`))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.False(t, relaycommon.ClientRequestDone(c))
}
