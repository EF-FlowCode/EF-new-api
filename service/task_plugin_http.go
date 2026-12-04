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
func NewTaskPluginHTTPExecutorForChannel(proxy, baseURL string) (host.Executor, error) {
	origin := channelOriginHostPort(baseURL)
	if origin == "" {
		return NewTaskPluginHTTPExecutorForProxy(proxy)
	}
	getProtection := channelFetchProtection(origin)
	validate := func(rawURL string) error { return validateProtectedFetchURL(getProtection, rawURL) }
	if proxy != "" {
		u, err := parseTaskPluginProxy(proxy)
		if err != nil {
			return host.Executor{}, err
		}
		return host.Executor{Client: newProtectedFetchHTTPClientWithProxy(nil, nil, getProtection, http.ProxyURL(u)), ValidateURL: validate}, nil
	}
	client, ok := channelFetchClients.Load(origin)
	if !ok {
		client, _ = channelFetchClients.LoadOrStore(origin, newProtectedFetchHTTPClientWithDialer(nil, nil, getProtection))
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

func channelFetchProtection(origin string) func() (*common.SSRFProtection, bool, error) {
	return func() (*common.SSRFProtection, bool, error) {
		protection, enabled, err := currentFetchProtection()
		if err != nil || !enabled || protection == nil {
			return protection, enabled, err
		}
		protection.AllowedHostPorts = append(protection.AllowedHostPorts, origin)
		return protection, enabled, nil
	}
}
