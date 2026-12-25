package openai

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"
	"github.com/stretchr/testify/require"
)

// eflow: 搜索次数只做对比记录，计费用的 CallCount 保持原口径（参考上游 97eef98d8、bce0802e6）。
func TestResponsesSearchCountsAreRecordedWithoutChangingBilling(t *testing.T) {
	items := []string{
		`{"type":"web_search_call","id":"1","status":"completed","action":{"type":"search"}}`,
		`{"type":"web_search_call","id":"2","status":"completed","action":{"type":"open_page"}}`,
		`{"type":"web_search_call","id":"3","status":"failed","action":{"type":"search"}}`,
		`{"type":"message","id":"4","content":[{"type":"output_text","text":"ok"}]}`,
	}
	const usage = `"usage":{"input_tokens":3,"output_tokens":2,"total_tokens":5}`
	body := `{"id":"r","status":"completed","tool_usage":{"web_search":{"num_requests":1}},"output":[` + strings.Join(items, ",") + `],` + usage + `}`
	stream := `data: {"type":"response.created","response":{"id":"r","tool_usage":{"web_search":{"num_requests":0}}}}` + "\n\n"
	for _, item := range items {
		stream += `data: {"type":"response.output_item.done","item":` + item + "}\n\n"
	}
	stream += `data: {"type":"response.completed","response":` + body + "}\n\n"

	for _, tc := range []struct {
		name       string
		streaming  bool
		viaChat    bool
		localCalls int
	}{
		{"json", false, false, 3}, {"stream", true, false, 3},
		{"chat json", false, true, 0}, {"chat stream", true, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _, info := newPendingStreamInfo(t, "/v1/responses", types.RelayFormatOpenAI)
			info.IsStream = tc.streaming
			info.ResponsesUsageInfo = responsesToolInfo(dto.BuildInToolWebSearch).ResponsesUsageInfo
			payload := body
			if tc.streaming {
				payload = stream
			}
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(payload))}
			var apiErr *types.NewAPIError
			switch {
			case tc.viaChat && tc.streaming:
				_, apiErr = OaiResponsesToChatStreamHandler(c, info, resp)
			case tc.viaChat:
				_, apiErr = OaiResponsesToChatHandler(c, info, resp)
			case tc.streaming:
				_, apiErr = OaiResponsesStreamHandler(c, info, resp)
			default:
				_, apiErr = OaiResponsesHandler(c, info, resp)
			}
			require.Nil(t, apiErr)
			require.Equal(t, tc.localCalls, info.ResponsesUsageInfo.BuiltInTools[dto.BuildInToolWebSearch].CallCount)
			require.Equal(t, map[string]any{"responses_web_search": map[string]any{
				"local_calls": tc.localCalls, "call_items": 3, "search_call_items": 1, "upstream_requests": int64(1),
			}}, info.SearchCountsForLog())
		})
	}
}

func TestResponsesSearchCountsIgnoreUnusableUpstreamValues(t *testing.T) {
	for _, raw := range []string{`-1`, `1.5`, `"2"`, `null`, `1e300`} {
		info := &relaycommon.RelayInfo{}
		info.ObserveResponsesSearch([]byte(`{"tool_usage":{"web_search":{"num_requests":` + raw + `}},"output":[{"type":"web_search_call"}]}`))
		counts := info.SearchCountsForLog()["responses_web_search"].(map[string]any)
		require.NotContains(t, counts, "upstream_requests", raw)
		require.Equal(t, 1, counts["search_call_items"])
	}
	info := &relaycommon.RelayInfo{}
	info.ObserveResponsesSearch([]byte(`{"tool_usage":{"web_search":{"num_requests":0}},"output":[]}`))
	require.Nil(t, info.SearchCountsForLog(), "没有搜索的请求不写对比字段")
}
