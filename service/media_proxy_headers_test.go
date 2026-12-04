package service

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProxiedMediaHeadersForwardAllowlistOnly(t *testing.T) {
	upstream := http.Header{}
	upstream.Set("Content-Type", "video/mp4")
	upstream.Set("Content-Length", "10")
	upstream.Set("Content-Range", "bytes 0-9/10")
	upstream.Set("Accept-Ranges", "bytes")
	upstream.Set("ETag", `"abc"`)
	upstream.Set("Last-Modified", "Mon, 02 Jan 2006 15:04:05 GMT")
	upstream.Add("Set-Cookie", "session=evil; Path=/")
	upstream.Set("Cache-Control", "public, max-age=31536000")
	upstream.Set("Content-Disposition", "inline")
	upstream.Set("Content-Encoding", "identity")
	upstream.Set("Access-Control-Allow-Origin", "*")
	upstream.Set("Location", "https://elsewhere.example")
	upstream.Set("X-Upstream-Internal", "10.0.0.8")

	dst := http.Header{}
	ApplyProxiedMediaHeaders(dst, upstream)

	want := http.Header{}
	want.Set("Content-Type", "video/mp4")
	want.Set("Content-Length", "10")
	want.Set("Content-Range", "bytes 0-9/10")
	want.Set("Accept-Ranges", "bytes")
	want.Set("ETag", `"abc"`)
	want.Set("Last-Modified", "Mon, 02 Jan 2006 15:04:05 GMT")
	want.Set("X-Content-Type-Options", "nosniff")
	want.Set("Content-Security-Policy", "sandbox")
	require.Equal(t, want, dst)
}

func TestProxiedMediaContentTypeAllowsOnlyMedia(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		want        string
		attachment  bool
	}{
		{name: "video", contentType: "video/mp4", want: "video/mp4"},
		{name: "image", contentType: "image/png", want: "image/png"},
		{name: "audio", contentType: "audio/mpeg", want: "audio/mpeg"},
		{name: "parameters kept", contentType: `video/mp4; codecs="avc1.42E01E"`, want: `video/mp4; codecs="avc1.42E01E"`},
		{name: "case insensitive", contentType: "Video/MP4", want: "Video/MP4"},
		{name: "invalid parameter dropped", contentType: "image/png; <script>", want: "image/png"},
		{name: "html", contentType: "text/html; charset=utf-8", want: "application/octet-stream", attachment: true},
		{name: "javascript", contentType: "application/javascript", want: "application/octet-stream", attachment: true},
		{name: "xhtml", contentType: "application/xhtml+xml", want: "application/octet-stream", attachment: true},
		{name: "missing", contentType: "", want: "application/octet-stream", attachment: true},
		{name: "malformed", contentType: "video", want: "application/octet-stream", attachment: true},
		{name: "media prefix inside another type", contentType: "text/html; x=video/mp4", want: "application/octet-stream", attachment: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dst := http.Header{}
			ApplyProxiedMediaContentType(dst, tt.contentType)

			require.Equal(t, tt.want, dst.Get("Content-Type"))
			if tt.attachment {
				require.Equal(t, "attachment", dst.Get("Content-Disposition"))
			} else {
				require.Empty(t, dst.Get("Content-Disposition"))
			}
			require.Equal(t, "nosniff", dst.Get("X-Content-Type-Options"))
			require.Equal(t, "sandbox", dst.Get("Content-Security-Policy"))
		})
	}
}
