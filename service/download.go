package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/setting/operation_setting"
	"eflow.local/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
)

// WorkerRequest Worker请求的数据结构。Redirect 字段用于协商逐跳重定向合同，详见
// docs/development/worker-outbound-contract.md。
type WorkerRequest struct {
	URL           string               `json:"url"`
	Key           string               `json:"key"`
	Method        string               `json:"method,omitempty"`
	Headers       map[string]string    `json:"headers,omitempty"`
	Body          json.RawMessage      `json:"body,omitempty"`
	Redirect      string               `json:"redirect,omitempty"`
	RedirectToken string               `json:"redirect_token,omitempty"`
	Target        *WorkerTargetBinding `json:"target,omitempty"`
}

// WorkerTargetBinding pins one URL host to the complete IP set validated by
// new-api. A compliant Worker must connect to one of IPs without resolving Host
// again, while preserving Host for HTTP Host and TLS SNI/certificate checks.
type WorkerTargetBinding struct {
	Version string   `json:"version"`
	Scheme  string   `json:"scheme"`
	Host    string   `json:"host"`
	Port    int      `json:"port"`
	IPs     []string `json:"ips"`
}

func doWorkerRequest(ctx context.Context, settings system_setting.WorkerSettings, req *WorkerRequest) (*http.Response, error) {
	if !settings.Enabled() {
		return nil, fmt.Errorf("worker not enabled")
	}
	if !settings.AllowHTTPImageRequest && !strings.HasPrefix(req.URL, "https") {
		return nil, fmt.Errorf("only support https url")
	}

	workerUrl := settings.URL
	if !strings.HasSuffix(workerUrl, "/") {
		workerUrl += "/"
	}

	// 序列化worker请求数据
	workerPayload, err := common.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal worker payload: %v", err)
	}

	workerRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, workerUrl, bytes.NewBuffer(workerPayload))
	if err != nil {
		return nil, fmt.Errorf("failed to create worker request: %v", err)
	}
	workerRequest.Header.Set("Content-Type", "application/json")

	client := GetHttpClient()
	if client == nil {
		return nil, fmt.Errorf("worker HTTP client is not initialized")
	}
	redirectlessClient := *client
	redirectlessClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return redirectlessClient.Do(workerRequest)
}

// DoDownloadRequest 下载一个 URL，供拿不到请求上下文的调用方使用：下载只受总超时
// （DOWNLOAD_TIMEOUT_SECONDS）约束。能拿到请求上下文时用 DoDownloadRequestWithContext。
func DoDownloadRequest(originUrl string, reason ...string) (resp *http.Response, err error) {
	return DoDownloadRequestWithContext(context.Background(), originUrl, reason...)
}

// DoDownloadRequestWithContext 下载一个 URL。ctx 取消（例如客户端断开）或总超时到期时下载终止；
// 总超时从发起请求算起，覆盖等待响应头和读取响应体，调用方关闭响应体时释放。
func DoDownloadRequestWithContext(ctx context.Context, originUrl string, reason ...string) (resp *http.Response, err error) {
	adapter, throughWorker := configuredOutboundHTTPAdapter()
	return doDownloadRequest(ctx, adapter, throughWorker, originUrl, reason...)
}

func doDownloadRequest(ctx context.Context, adapter outboundHTTPAdapter, throughWorker bool, originUrl string, reason ...string) (*http.Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	request := outboundRequest{URL: originUrl}

	if throughWorker {
		common.SysLog(fmt.Sprintf("downloading file from worker: %s, reason: %s", common.MaskSensitiveInfo(originUrl), strings.Join(reason, ", ")))
	} else {
		common.SysLog(fmt.Sprintf("downloading from origin: %s, reason: %s", common.MaskSensitiveInfo(originUrl), strings.Join(reason, ", ")))
	}

	cancel := context.CancelFunc(func() {})
	if seconds := operation_setting.DownloadTimeoutSeconds(); seconds > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	}
	resp, err := doOutboundHTTPRequest(ctx, adapter, request, downloadOutboundPolicy())
	if err != nil {
		cancel()
		return nil, err
	}
	if resp.Body == nil {
		cancel()
		return resp, nil
	}
	resp.Body = &downloadResponseBody{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

// downloadResponseBody 让下载的超时上下文活到响应体读完，关闭时一并释放。
type downloadResponseBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *downloadResponseBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

// downloadRequestContext 返回下载应跟随的请求上下文：客户端断开时取消。
// 没有 gin 上下文时退回 Background，下载只受总超时约束。
func downloadRequestContext(c *gin.Context) context.Context {
	if c == nil || c.Request == nil {
		return context.Background()
	}
	return c.Request.Context()
}
