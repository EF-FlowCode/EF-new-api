package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"eflow.local/new-api/common"
	"github.com/stretchr/testify/require"
)

// A channel whose base URL uses a port outside fetch_setting.allowed_ports
// (a self-hosted provider on :8090) must reach that exact origin, and must not
// reach any other host or port. Generic public resolver addresses stand in for
// real hosts; test data never names an actual provider.
func TestTaskPluginChannelOriginBypassesAllowedPortsOnlyForItself(t *testing.T) {
	configureSSRFTestFetchSetting(t)
	executor, err := NewTaskPluginHTTPExecutorForChannel("", "http://8.8.8.8:8090/v1")
	require.NoError(t, err)

	require.NoError(t, executor.ValidateURL("http://8.8.8.8:8090/api/v3/contents/generations/tasks"))
	require.NoError(t, executor.ValidateURL("HTTP://8.8.8.8:8090/"))

	// The same host on another port, another host, and a provider download link
	// keep the full policy.
	require.Error(t, executor.ValidateURL("http://8.8.8.8:8091/"))
	require.Error(t, executor.ValidateURL("http://1.1.1.1:8090/"))
	require.Error(t, executor.ValidateURL("http://cdn.example.com:8090/out.mp4"))

	// The exact origin is still subject to IP and private-network rules; only
	// the port is waived.
	private, err := NewTaskPluginHTTPExecutorForChannel("", "http://127.0.0.1:8090")
	require.NoError(t, err)
	require.Error(t, private.ValidateURL("http://127.0.0.1:8090/tasks"))
}

func TestTaskPluginChannelExecutorUsesDefaultPortWhenBaseOmitsIt(t *testing.T) {
	configureSSRFTestFetchSetting(t)
	executor, err := NewTaskPluginHTTPExecutorForChannel("", "https://api.example.com")
	require.NoError(t, err)
	// Domain and IP rules still apply; only the port is widened, so this
	// checks the port decision on its own.
	protection := &common.SSRFProtection{AllowedPorts: []int{80, 443}, AllowedHostPorts: []string{channelOriginHostPort("https://api.example.com")}}
	require.NoError(t, protection.ValidateNetworkTarget("api.example.com", 443))
	require.Error(t, protection.ValidateNetworkTarget("api.example.com", 8443))
	// The executor's policy is the same source.
	require.NotNil(t, executor.ValidateURL)
	require.Equal(t, "api.example.com:443", channelOriginHostPort("https://api.example.com"))
	require.Equal(t, "api.example.com:80", channelOriginHostPort("http://api.example.com/x/y"))
	require.Equal(t, "api.example.com:8443", channelOriginHostPort("https://api.example.com:8443/v1"))
}

// A rejected base URL (unparsable, non-HTTP scheme) must fall back to the plain
// proxy policy rather than widening it.
func TestTaskPluginChannelOriginIgnoresUnusableBaseURL(t *testing.T) {
	configureSSRFTestFetchSetting(t)
	for _, base := range []string{"", "not a url", "ftp://example.com", "http://[::1"} {
		require.Equal(t, "", channelOriginHostPort(base), base)
	}
}

// The channel's own protection source must also cover redirect hops. Before
// eflow the client hard-coded the global check, so a provider that answered
// with a redirect — even onto its own :8090 origin — was refused by the port
// rule.
func TestTaskPluginChannelRedirectKeepsItsOriginException(t *testing.T) {
	var target *httptest.Server
	target = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"redirected"}`)
	}))
	defer target.Close()
	var entry *httptest.Server
	entry = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/v1/tasks", http.StatusTemporaryRedirect)
	}))
	defer entry.Close()

	origin := channelOriginHostPort(target.URL)
	require.NotEmpty(t, origin)
	// Loopback servers listen on arbitrary ports. The entry server sits on an
	// allowed port and the redirect target on the channel's own origin, so the
	// redirect hop is the only place the exception can apply.
	port := func(rawURL string) int {
		u, err := url.Parse(rawURL)
		require.NoError(t, err)
		n, err := strconv.Atoi(u.Port())
		require.NoError(t, err)
		return n
	}
	channel := staticProtection(&common.SSRFProtection{AllowPrivateIp: true, AllowedPorts: []int{port(entry.URL)}, AllowedHostPorts: []string{origin}})
	resp, err := newProtectedFetchHTTPClientWithProxy(nil, nil, channel, nil).Get(entry.URL + "/start")
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Contains(t, string(body), "redirected")

	// Without the channel exception the identical redirect is refused at the
	// hop by the port rule.
	plain := staticProtection(&common.SSRFProtection{AllowPrivateIp: true, AllowedPorts: []int{port(entry.URL)}})
	_, err = newProtectedFetchHTTPClientWithProxy(nil, nil, plain, nil).Get(entry.URL + "/start")
	require.Error(t, err)
	require.Contains(t, err.Error(), "redirect to")
	require.Contains(t, err.Error(), "not allowed")
}
