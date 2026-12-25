package service

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"eflow.local/new-api/common"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
)

// NewTaskPluginHTTPExecutor provides the existing SSRF policy to the standalone
// host and bound plugin submit/poll paths. Shadow workers never create an
// executor. Production bindings remain disabled until explicitly configured.
func NewTaskPluginHTTPExecutor() host.Executor {
	return host.Executor{Client: GetSSRFProtectedHTTPClient(), ValidateURL: ValidateSSRFProtectedFetchURL}
}

func NewTaskPluginHTTPExecutorForProxy(proxy string) (host.Executor, error) {
	if proxy == "" {
		return NewTaskPluginHTTPExecutor(), nil
	}
	u, err := parseTaskPluginProxy(proxy)
	if err != nil {
		return host.Executor{}, err
	}
	return host.Executor{Client: newProtectedFetchHTTPClientWithProxy(nil, nil, nil, http.ProxyURL(u)), ValidateURL: ValidateSSRFProtectedFetchURL}, nil
}

func parseTaskPluginProxy(proxy string) (*url.URL, error) {
	u, err := url.Parse(proxy)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" && u.Scheme != "socks5h") {
		return nil, errors.New("invalid plugin channel proxy")
	}
	return u, nil
}

// channelFetchClients caches one protected client per admin-configured channel
// origin (a bounded set), so connections are reused like the shared client.
var channelFetchClients sync.Map

// NewTaskPluginHTTPExecutorForChannel is the executor for a task channel. eflow:
// the channel's own base origin (exact host and port, set by an administrator)
// is accepted outside fetch_setting.allowed_ports, e.g. an Ark reseller on
// :8090. Private-network, IP and domain rules still apply to it, and every
// other host — provider download links included — keeps the full policy.
// extraOrigins (eflow) are further administrator-set origins with the same
// port exemption, e.g. the channel's content_host for artifact downloads.
func NewTaskPluginHTTPExecutorForChannel(proxy, baseURL string, extraOrigins ...string) (host.Executor, error) {
	origins := []string{}
	for _, raw := range append([]string{baseURL}, extraOrigins...) {
		if origin := channelOriginHostPort(raw); origin != "" {
			origins = append(origins, origin)
		}
	}
	if len(origins) == 0 {
		return NewTaskPluginHTTPExecutorForProxy(proxy)
	}
	getProtection := channelFetchProtection(origins...)
	validate := func(rawURL string) error { return validateProtectedFetchURL(getProtection, rawURL) }
	if proxy != "" {
		u, err := parseTaskPluginProxy(proxy)
		if err != nil {
			return host.Executor{}, err
		}
		return host.Executor{Client: newProtectedFetchHTTPClientWithProxy(nil, nil, getProtection, http.ProxyURL(u)), ValidateURL: validate}, nil
	}
	key := strings.Join(origins, ",")
	client, ok := channelFetchClients.Load(key)
	if !ok {
		client, _ = channelFetchClients.LoadOrStore(key, newProtectedFetchHTTPClientWithDialer(nil, nil, getProtection))
	}
	return host.Executor{Client: client.(*http.Client), ValidateURL: validate}, nil
}

func channelOriginHostPort(baseURL string) string {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return ""
	}
	return common.SSRFHostPort(u.Hostname(), n)
}

func channelFetchProtection(origins ...string) func() (*common.SSRFProtection, bool, error) {
	return func() (*common.SSRFProtection, bool, error) {
		protection, enabled, err := currentFetchProtection()
		if err != nil || !enabled || protection == nil {
			return protection, enabled, err
		}
		protection.AllowedHostPorts = append(protection.AllowedHostPorts, origins...)
		return protection, enabled, nil
	}
}
