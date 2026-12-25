package controller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/logger"
	"eflow.local/new-api/model"
	"eflow.local/new-api/pkg/jsplugin"
	"eflow.local/new-api/service"
	management "eflow.local/new-api/service/taskplugin"
	"github.com/gin-gonic/gin"
)

// eflow: content downloads are bounded by inactivity, not by a fixed total.
// The old 60s total deadline also covered copying the body, so a slow
// provider (seedance via a Cloudflare-fronted reseller, ~90 KB/s) was cut off
// mid-file after the 200 header had already gone out: clients received a
// truncated MP4 without its trailing moov box and no way to notice.
var (
	taskPluginContentIdleTimeout  = 60 * time.Second
	taskPluginContentTotalTimeout = 30 * time.Minute
)

// idleDeadlineReader re-arms the inactivity timer whenever bytes arrive.
type idleDeadlineReader struct {
	r     io.Reader
	timer *time.Timer
	idle  time.Duration
}

func (r *idleDeadlineReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 {
		r.timer.Reset(r.idle)
	}
	return n, err
}

// abortTaskPluginContent drops the client connection after a partial body so
// the client sees a failed transfer instead of a short file that looks complete.
// panic(http.ErrAbortHandler) is not an option: PanicRecover (gin 1.9 custom
// recovery) swallows it and the chunked response would still end cleanly.
// gin's Hijack type-asserts the underlying writer and panics when it cannot
// hijack (HTTP/2, test recorders); then only the request is aborted.
func abortTaskPluginContent(c *gin.Context) (closed bool) {
	defer func() {
		if recover() != nil {
			closed = false
		}
		if !closed {
			c.Abort()
		}
	}()
	hijacker, ok := c.Writer.(http.Hijacker)
	if !ok {
		return false
	}
	conn, _, err := hijacker.Hijack()
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// serveCachedTaskContent 发送本机缓存的成片：完整文件交给 http.ServeContent（长度、Range、HEAD）；
// 仍在下载时先发头（总长度来自探测），再边下边发，下载失败或停滞就中断连接。
func serveCachedTaskContent(c *gin.Context, task *model.Task, s *service.TaskContentStream) {
	service.ApplyProxiedMediaContentType(c.Writer.Header(), s.ContentType)
	c.Header("Cache-Control", "private, no-store")
	if s.File != nil {
		defer s.File.Close()
		http.ServeContent(c.Writer, c.Request, "", s.ModTime, s.File)
		return
	}
	if s.Total > 0 {
		c.Header("Content-Length", strconv.FormatInt(s.Total, 10))
	}
	c.Status(http.StatusOK)
	if c.Request.Method == http.MethodHead {
		return
	}
	c.Writer.WriteHeaderNow()
	if err := service.FollowTaskContent(c.Request.Context(), s, c.Writer, c.Writer.Flush); err != nil {
		if c.Request.Context().Err() == nil {
			logger.LogWarn(c.Request.Context(), fmt.Sprintf("Cached content for task %s ended early: %v", task.TaskID, err))
		}
		abortTaskPluginContent(c)
	}
}

// Called only after VideoProxy verifies task ownership and successful status.
func serveTaskPluginContent(c *gin.Context, task *model.Task, channel *model.Channel, artifactKey ...string) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), taskPluginContentTotalTimeout)
	defer cancel()
	// Until the provider answers, this is the previous 60s limit; while the body
	// streams, every received chunk pushes it back (see idleDeadlineReader).
	idleTimer := time.AfterFunc(taskPluginContentIdleTimeout, cancel)
	defer idleTimer.Stop()
	executor, err := service.NewTaskPluginHTTPExecutorForChannel(channel.GetSetting().Proxy, channel.GetBaseURL(), channel.GetSetting().ContentHost)
	if err != nil {
		videoProxyError(c, 502, "plugin_content_failed", "Invalid content transport")
		return
	}
	if channel.GetSetting().Proxy != "" {
		defer executor.Client.CloseIdleConnections()
	}
	if err := management.Default.CheckProductionEnabled(ctx, channel.Id); err != nil {
		videoProxyError(c, 503, "plugin_disabled", "Plugin is unavailable")
		return
	}
	base := channel.GetBaseURL()
	if base == "" {
		base = constant.GetChannelBaseURL(channel.Type)
	}
	if base == "" && task.PrivateData.Plugin.Key == "vertex-ai" {
		base = "https://aiplatform.googleapis.com"
	}
	env := management.TaskQueryEnvironment{BaseURL: base, Auth: map[string]any{}}
	if task.PrivateData.Plugin.Key != "vertex-ai" {
		env, err = service.PrepareTaskPluginAuth(ctx, channel.Type, base, task.PrivateData.Key, channel.Other, executor)
	}
	if err != nil {
		videoProxyError(c, 502, "plugin_auth_failed", "Content authentication failed")
		return
	}
	plan, err := management.Default.PrepareTaskQueries(ctx, []int64{task.ID}, map[int]management.TaskQueryEnvironment{channel.Id: env})
	if err != nil || len(plan.Queries) != 1 {
		videoProxyError(c, 502, "plugin_content_failed", "Content identity is unavailable")
		return
	}
	if err := plan.Queries[0].ValidateContent(ctx); err != nil {
		videoProxyError(c, 503, "plugin_disabled", "Content is unavailable")
		return
	}
	// eflow: 本机成片缓存优先（任务成功时已在后台拉取）；不可用时回退下面的直连代下。
	if stream, ok := service.OpenTaskContentForServe(c.Request.Context(), task, channel, artifactKey...); ok {
		serveCachedTaskContent(c, task, stream)
		return
	}
	if task.PrivateData.Plugin.Key == "vertex-ai" {
		value := extractVertexVideoURLFromTaskData(task)
		if strings.HasPrefix(value, "data:") {
			c.Header("Cache-Control", "private, no-store")
			if err := writeVideoDataURL(c, value); err != nil && !c.Writer.Written() {
				videoProxyError(c, 502, "plugin_content_failed", "Stored video content is unavailable")
			}
			return
		}
	}
	// eflow: 渠道设置 content_host 时下载地址换到该源（与本机成片缓存一致）。
	setting := channel.GetSetting()
	var response *http.Response
	open, err := plan.Queries[0].ContentOpenerWithURL(ctx, executor, setting.ContentURL, artifactKey...)
	if err == nil {
		response, err = open(ctx, "")
	}
	if err != nil {
		// Hook messages are safe to log by contract; transport errors may
		// carry signed download URLs and stay out of the log.
		var hookErr *jsplugin.HookError
		if errors.As(err, &hookErr) {
			logger.LogWarn(c.Request.Context(), fmt.Sprintf("Failed to resolve plugin content for task %s: %s", task.TaskID, hookErr.Message))
		}
		videoProxyError(c, 502, "plugin_content_failed", "Content request failed")
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		videoProxyError(c, 502, "plugin_content_failed", "Content provider rejected the request")
		return
	}
	// 与视频代理同一套规则：只转发内容类型，且只允许音视频和图片。
	service.ApplyProxiedMediaContentType(c.Writer.Header(), response.Header.Get("Content-Type"))
	c.Header("Cache-Control", "private, no-store")
	// Forward the length when the provider states it, so clients can tell a
	// complete file from a cut one.
	if response.ContentLength > 0 && response.Header.Get("Content-Encoding") == "" {
		c.Header("Content-Length", fmt.Sprintf("%d", response.ContentLength))
	}
	c.Status(http.StatusOK)
	// Content is always fetched with GET (signed links such as MiniMax's are
	// signed for GET); a HEAD client receives the headers only.
	if c.Request.Method == http.MethodHead {
		return
	}
	body := &idleDeadlineReader{r: response.Body, timer: idleTimer, idle: taskPluginContentIdleTimeout}
	if _, err := io.Copy(c.Writer, body); err != nil {
		// Client disconnects end here too; only a provider-side failure is worth
		// a log line, and transport errors may carry signed URLs, so log the kind only.
		if c.Request.Context().Err() == nil {
			logger.LogWarn(c.Request.Context(), fmt.Sprintf("Plugin content for task %s ended early (%T)", task.TaskID, err))
		}
		abortTaskPluginContent(c)
	}
}
