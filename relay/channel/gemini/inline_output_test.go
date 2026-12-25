package gemini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// geminiInlineFrame is one stream frame carrying a single inlineData part.
func geminiInlineFrame(mimeType, data string) string {
	return `{"candidates":[{"content":{"role":"model","parts":[{"inlineData":{"mimeType":"` + mimeType + `","data":"` + data + `"}}]},"index":0}],"modelVersion":"gemini-3.8-flash-lite-tts"}`
}

// pcm100ms is 4800 bytes of base64 PCM: 100 ms of 16-bit mono audio at 24 kHz.
var pcm100ms = strings.Repeat("A", 6400)

// 移植上游 3333fc676：完全没有 usageMetadata 时按内联媒体估算——图片每张 1400，PCM 音频
// 按时长 25 token/秒记为音频输出；测不出时长的音频与非图片媒体不计。
func TestGeminiStreamHandlerWithoutUsageMetadataEstimatesInlineOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 300
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })

	l16Chunk := geminiInlineFrame("audio/l16; rate=24000; channels=1", pcm100ms)
	for _, tc := range []struct {
		name                 string
		frames               []string
		wantCompletionTokens int
		wantAudioTokens      int
	}{
		// 0.3 s of audio: ceil(0.3 * 25) = 8.
		{name: "pcm audio chunks then in-stream error", frames: []string{l16Chunk, l16Chunk, l16Chunk, `{"error":{"code":504,"message":"context deadline exceeded","status":"DEADLINE_EXCEEDED"}}`}, wantCompletionTokens: 8, wantAudioTokens: 8},
		// 1 s of audio in the Gemini API's own mimeType form.
		{name: "pcm audio with codec parameter", frames: []string{geminiInlineFrame("audio/L16;codec=pcm;rate=24000", strings.Repeat(pcm100ms, 10))}, wantCompletionTokens: 25, wantAudioTokens: 25},
		{name: "audio without a measurable length", frames: []string{geminiInlineFrame("audio/mpeg", pcm100ms), geminiInlineFrame("audio/l16; rate=1", pcm100ms)}, wantCompletionTokens: 0},
		// One byte is not a whole 16-bit sample.
		{name: "pcm audio with a partial sample", frames: []string{geminiInlineFrame("audio/l16; rate=24000; channels=1", "AA==")}, wantCompletionTokens: 0},
		{name: "pcm audio with invalid base64", frames: []string{geminiInlineFrame("audio/l16; rate=24000; channels=1", strings.Repeat("A!", 3200))}, wantCompletionTokens: 0},
		{name: "image chunks", frames: []string{geminiInlineFrame("image/png", "iVBORw0KGgo="), geminiInlineFrame("image/png", "iVBORw0KGgo=")}, wantCompletionTokens: 2 * 1400},
		// MIME types are case-insensitive (RFC 2045).
		{name: "uppercase image mimeType", frames: []string{geminiInlineFrame("IMAGE/PNG", "iVBORw0KGgo=")}, wantCompletionTokens: 1400},
		{name: "image chunk without payload", frames: []string{geminiInlineFrame("image/png", "")}, wantCompletionTokens: 0},
		{name: "video media is not an image", frames: []string{geminiInlineFrame("video/mp4", "AAAA")}, wantCompletionTokens: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
			info := &relaycommon.RelayInfo{
				OriginModelName: "gemini-3.8-flash",
				ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "gemini-3.8-flash"},
			}
			info.SetEstimatePromptTokens(20)

			var streamBody strings.Builder
			for _, frame := range tc.frames {
				streamBody.WriteString("data: " + frame + "\n")
			}
			usage, newAPIError := geminiStreamHandler(c, info, &http.Response{Body: io.NopCloser(strings.NewReader(streamBody.String()))}, func(_ string, _ *dto.GeminiChatResponse) bool {
				return true
			})
			require.Nil(t, newAPIError)
			require.NotNil(t, usage)
			assert.Equal(t, tc.wantCompletionTokens, usage.CompletionTokens)
			assert.Equal(t, tc.wantAudioTokens, usage.CompletionTokenDetails.AudioTokens)
			assert.Equal(t, usage.PromptTokens+usage.CompletionTokens, usage.TotalTokens)
			// eflow 自加：没有 usage 时无论按媒体还是按文本估算，输入都按本地估算补上，不再是 0。
			assert.Equal(t, 20, usage.PromptTokens)
			assert.True(t, common.GetContextKeyBool(c, constant.ContextKeyLocalCountTokens))
		})
	}
}

// eflow 口径：只要收到过 usageMetadata（即使全 0）就不按内联媒体估算。
func TestGeminiStreamHandlerUsageMetadataSuppressesInlineEstimate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 300
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info := &relaycommon.RelayInfo{
		OriginModelName: "gemini-3.8-flash",
		ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "gemini-3.8-flash"},
	}
	body := "data: " + geminiInlineFrame("image/png", "iVBORw0KGgo=") + "\n" +
		`data: {"candidates":[{"content":{"role":"model","parts":[]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":12,"candidatesTokenCount":0,"totalTokenCount":12}}` + "\n"
	usage, newAPIError := geminiStreamHandler(c, info, &http.Response{Body: io.NopCloser(strings.NewReader(body))}, func(_ string, _ *dto.GeminiChatResponse) bool {
		return true
	})
	require.Nil(t, newAPIError)
	require.NotNil(t, usage)
	assert.Zero(t, usage.CompletionTokens)
	assert.Equal(t, 12, usage.PromptTokens)
	assert.False(t, common.GetContextKeyBool(c, constant.ContextKeyLocalCountTokens), "有 usageMetadata 时不做任何本地估算")

	// 全 0 的 usageMetadata 同样以上游为准：不按内联媒体估算输出（输入由 UsageFromGeminiMetadata
	// 现有的回退规则处理，本改动不涉及）。
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info2 := &relaycommon.RelayInfo{
		OriginModelName: "gemini-3.8-flash",
		ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "gemini-3.8-flash"},
	}
	info2.SetEstimatePromptTokens(20)
	zeroBody := "data: " + geminiInlineFrame("image/png", "iVBORw0KGgo=") + "\n" +
		`data: {"candidates":[],"usageMetadata":{"promptTokenCount":0,"candidatesTokenCount":0,"totalTokenCount":0}}` + "\n"
	usage, newAPIError = geminiStreamHandler(c2, info2, &http.Response{Body: io.NopCloser(strings.NewReader(zeroBody))}, func(_ string, _ *dto.GeminiChatResponse) bool {
		return true
	})
	require.Nil(t, newAPIError)
	require.NotNil(t, usage)
	assert.Zero(t, usage.CompletionTokens)
	assert.Zero(t, usage.CompletionTokenDetails.AudioTokens)
}

func TestStdBase64DecodedLen(t *testing.T) {
	for _, tc := range []struct {
		in   string
		n    int
		want bool
	}{
		{in: "AAAA", n: 3, want: true},
		{in: "AA==", n: 1, want: true},
		{in: "AAA=", n: 2, want: true},
		{in: "", want: false},
		{in: "AAA", want: false},
		{in: "A!AA", want: false},
		{in: "A=AA", want: false},
		{in: "AA-_", want: false},
	} {
		n, ok := stdBase64DecodedLen(tc.in)
		assert.Equal(t, tc.want, ok, tc.in)
		if ok {
			assert.Equal(t, tc.n, n, tc.in)
		}
	}
}
