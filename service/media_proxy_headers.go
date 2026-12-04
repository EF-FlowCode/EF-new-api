package service

import (
	"errors"
	"mime"
	"net/http"
	"strings"
)

// 主站同源的媒体代理（视频、任务插件内容、MJ 图片）把上游内容回给浏览器时共用的响应头规则：
// 上游响应头只转发白名单，内容类型只允许音视频和图片，其余一律按附件下载处理。

// proxiedMediaPassthroughHeaders 是除 Content-Type 外允许原样转发的上游响应头。
var proxiedMediaPassthroughHeaders = []string{
	"Content-Length",
	"Content-Range",
	"Accept-Ranges",
	"ETag",
	"Last-Modified",
}

// ApplyProxiedMediaHeaders 把上游响应头中白名单内的部分写入 dst，其余（包括 Set-Cookie）一律不转发，
// 并按 ApplyProxiedMediaContentType 的规则处理内容类型。
func ApplyProxiedMediaHeaders(dst, upstream http.Header) {
	for _, key := range proxiedMediaPassthroughHeaders {
		for _, value := range upstream.Values(key) {
			dst.Add(key, value)
		}
	}
	ApplyProxiedMediaContentType(dst, upstream.Get("Content-Type"))
}

// ApplyProxiedMediaContentType 写入代理媒体的 Content-Type：只允许 video/*、image/*、audio/*，
// 其余（含缺失或无法解析的值）改为 application/octet-stream 并要求浏览器按附件下载。
// 同时统一加上禁止内容嗅探和沙箱化的响应头。
func ApplyProxiedMediaContentType(dst http.Header, contentType string) {
	if value, ok := proxiedMediaContentType(contentType); ok {
		dst.Set("Content-Type", value)
	} else {
		dst.Set("Content-Type", "application/octet-stream")
		dst.Set("Content-Disposition", "attachment")
	}
	dst.Set("X-Content-Type-Options", "nosniff")
	dst.Set("Content-Security-Policy", "sandbox")
}

func proxiedMediaContentType(contentType string) (string, bool) {
	contentType = strings.TrimSpace(contentType)
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil && !errors.Is(err, mime.ErrInvalidMediaParameter) {
		return "", false
	}
	if !strings.HasPrefix(mediaType, "video/") &&
		!strings.HasPrefix(mediaType, "image/") &&
		!strings.HasPrefix(mediaType, "audio/") {
		return "", false
	}
	if err != nil {
		// 参数部分不合法时只保留已校验的类型本身。
		return mediaType, true
	}
	return contentType, true
}
