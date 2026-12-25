package relayconvert

import (
	"encoding/json"
	"testing"

	"eflow.local/new-api/relaykit/dto"
	"github.com/stretchr/testify/require"
)

// 工具调用 ID 在整段历史内唯一，结果与调用配对（参考上游 0ed497f06）。
func TestGeminiToolCallIDsPairAcrossHistory(t *testing.T) {
	for _, tc := range []struct {
		name, contents string
		calls, results []string
	}{
		{
			name: "multi turn without ids",
			contents: `[{"role":"model","parts":[{"functionCall":{"name":"a","args":{}}}]},
				{"role":"user","parts":[{"functionResponse":{"name":"a","response":{"n":1}}}]},
				{"role":"model","parts":[{"functionCall":{"name":"a","args":{}}}]},
				{"role":"user","parts":[{"functionResponse":{"name":"a","response":{"n":2}}}]}]`,
			calls: []string{"call_1", "call_2"}, results: []string{"call_1", "call_2"},
		},
		{
			name: "parallel results out of order",
			contents: `[{"role":"model","parts":[{"functionCall":{"name":"a","args":{}}},{"functionCall":{"name":"b","args":{}}}]},
				{"role":"user","parts":[{"functionResponse":{"name":"b","response":{}}},{"functionResponse":{"name":"a","response":{}}}]}]`,
			calls: []string{"call_1", "call_2"}, results: []string{"call_2", "call_1"},
		},
		{
			name: "parallel same name keeps call order",
			contents: `[{"role":"model","parts":[{"functionCall":{"name":"a","args":{"x":1}}},{"functionCall":{"name":"a","args":{"x":2}}}]},
				{"role":"user","parts":[{"functionResponse":{"name":"a","response":{}}},{"functionResponse":{"name":"a","response":{}}}]}]`,
			calls: []string{"call_1", "call_2"}, results: []string{"call_1", "call_2"},
		},
		{
			name: "client ids win and generated ids avoid them",
			contents: `[{"role":"model","parts":[{"functionCall":{"id":"call_1","name":"a","args":{}}},{"functionCall":{"id":"x","name":"a","args":{}}},{"functionCall":{"name":"b","args":{}}}]},
				{"role":"user","parts":[{"functionResponse":{"id":"x","name":"a","response":{}}},{"functionResponse":{"name":"b","response":{}}},{"functionResponse":{"id":"call_1","name":"a","response":{}}}]}]`,
			calls: []string{"call_1", "x", "call_2"}, results: []string{"x", "call_2", "call_1"},
		},
		{
			name: "id only on one side",
			contents: `[{"role":"model","parts":[{"functionCall":{"id":"x","name":"a","args":{}}},{"functionCall":{"name":"b","args":{}}}]},
				{"role":"user","parts":[{"functionResponse":{"id":"y","name":"b","response":{}}},{"functionResponse":{"name":"a","response":{}}}]}]`,
			calls: []string{"x", "call_1"}, results: []string{"call_1", "x"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := &dto.GeminiChatRequest{}
			require.NoError(t, json.Unmarshal([]byte(`{"contents":`+tc.contents+`}`), req))
			out, err := GeminiGenerateContentRequestToOpenAIChat(req, nil)
			require.NoError(t, err)
			var calls, results []string
			for _, message := range out.Messages {
				for _, call := range message.ParseToolCalls() {
					calls = append(calls, call.ID)
				}
				if message.Role == "tool" {
					results = append(results, message.ToolCallId)
				}
			}
			require.Equal(t, tc.calls, calls)
			require.Equal(t, tc.results, results)
		})
	}
}
