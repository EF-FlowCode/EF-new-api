package gemini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/constant"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// eflow: groundingMetadata 的搜索查询跨帧、跨候选去重后记录，只供对比（参考上游 d10f11fff）。
func TestGeminiSearchCountsAreRecorded(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 5
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	frame := func(grounding string) string {
		return `{"candidates":[{"index":0,"finishReason":"STOP","content":{"role":"model","parts":[{"text":"ok"}]}` + grounding + `}],"usageMetadata":{"promptTokenCount":3,"candidatesTokenCount":2,"totalTokenCount":5}}`
	}
	one := frame(`,"groundingMetadata":{"webSearchQueries":["a"," a ","","b"],"imageSearchQueries":["c"]}`)
	two := frame(`,"groundingMetadata":{"webSearchQueries":["b","d"]}`)
	want := func(n int) map[string]any {
		return map[string]any{"gemini_google_search": map[string]any{"unique_queries": n, "grounded_prompts": 1}}
	}
	for _, tc := range []struct {
		name   string
		body   string
		stream bool
		native bool
		want   map[string]any
	}{
		{"native", one, false, true, want(3)},
		{"chat", one, false, false, want(3)},
		{"native stream", "data: " + one + "\n\ndata: " + two + "\n\n", true, true, want(4)},
		{"chat stream", "data: " + one + "\n\ndata: " + two + "\n\n", true, false, want(4)},
		{"no search", frame(""), false, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
			info := &relaycommon.RelayInfo{
				RelayFormat: types.RelayFormatOpenAI, IsStream: tc.stream, DisablePing: true,
				ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-3-flash-preview"},
			}
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tc.body))}
			var apiErr *types.NewAPIError
			switch {
			case tc.native && tc.stream:
				_, apiErr = GeminiTextGenerationStreamHandler(c, info, resp)
			case tc.native:
				_, apiErr = GeminiTextGenerationHandler(c, info, resp)
			case tc.stream:
				_, apiErr = GeminiChatStreamHandler(c, info, resp)
			default:
				_, apiErr = GeminiChatHandler(c, info, resp)
			}
			require.Nil(t, apiErr)
			require.Equal(t, tc.want, info.SearchCountsForLog())
		})
	}
}
