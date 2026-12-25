package relayconvert

import (
	"encoding/json"
	"testing"

	"eflow.local/new-api/relaykit/dto"
	"eflow.local/new-api/relaykit/relayconvert/convmeta"
	"eflow.local/new-api/relaykit/types"
	"github.com/stretchr/testify/require"
)

type geminiStreamOutput struct {
	texts, calls, finishes []string
	callChunks             int
}

func runToGeminiStream(t *testing.T, from types.RelayFormat, info *convmeta.Values, chunks ...any) (geminiStreamOutput, error) {
	t.Helper()
	state, err := NewResponseStreamState(from, types.RelayFormatGemini, ResponseStreamOptions{})
	require.NoError(t, err)
	var out geminiStreamOutput
	collect := func(results []ResponseResult) {
		for _, result := range results {
			response, ok := result.Value.(*dto.GeminiChatResponse)
			require.True(t, ok)
			for _, candidate := range response.Candidates {
				hasCall := false
				for _, part := range candidate.Content.Parts {
					if part.Text != "" {
						out.texts = append(out.texts, part.Text)
					}
					if part.FunctionCall != nil {
						hasCall = true
						args, err := json.Marshal(part.FunctionCall.Arguments)
						require.NoError(t, err)
						out.calls = append(out.calls, part.FunctionCall.FunctionName+string(args))
					}
				}
				if hasCall {
					out.callChunks++
				}
				if candidate.FinishReason != nil {
					out.finishes = append(out.finishes, *candidate.FinishReason)
				}
			}
		}
	}
	for _, chunk := range chunks {
		results, err := ConvertStreamResponseChunk(nil, info, state, chunk)
		require.NoError(t, err)
		collect(results)
	}
	results, err := FinalizeStreamResponse(nil, info, state)
	collect(results)
	return out, err
}

func toolDeltaChunk(toolCalls string) any {
	return chatStreamChunk(`{"id":"c1","choices":[{"index":0,"delta":{"tool_calls":` + toolCalls + `}}]}`)
}

func finishChunk(reason string) any {
	return chatStreamChunk(`{"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"` + reason + `"}]}`)
}

// Gemini 的 functionCall 不可拆分：OpenAI 的参数分片必须合成一个完整调用再发出。
func TestChatToGeminiStreamAssemblesToolCalls(t *testing.T) {
	text := chatStreamChunk(`{"id":"c1","choices":[{"index":0,"delta":{"content":"Checking."}}]}`)
	for _, tc := range []struct {
		name     string
		chunks   []any
		texts    []string
		calls    []string
		finishes []string
	}{
		{
			name: "fragments after text",
			chunks: []any{text,
				toolDeltaChunk(`[{"index":0,"id":"a","type":"function","function":{"name":"lookup","arguments":""}}]`),
				toolDeltaChunk(`[{"index":0,"function":{"arguments":"{\"q\":"}}]`),
				toolDeltaChunk(`[{"index":0,"function":{"arguments":"\"x\"}"}}]`),
				finishChunk("tool_calls")},
			texts: []string{"Checking."}, calls: []string{`lookup{"q":"x"}`}, finishes: []string{"STOP"},
		},
		{
			name: "interleaved parallel calls",
			chunks: []any{
				toolDeltaChunk(`[{"index":0,"id":"a","function":{"name":"one","arguments":"{\"n\""}},{"index":1,"id":"b","function":{"name":"two","arguments":"{\"n\""}}]`),
				toolDeltaChunk(`[{"index":1,"function":{"arguments":":2}"}}]`),
				toolDeltaChunk(`[{"index":0,"function":{"arguments":":1}"}}]`),
				finishChunk("tool_calls")},
			calls: []string{`one{"n":1}`, `two{"n":2}`}, finishes: []string{"STOP"},
		},
		{
			name: "index reused by calls with their own ids",
			chunks: []any{
				toolDeltaChunk(`[{"index":0,"id":"a","function":{"name":"one","arguments":"{\"n\":1}"}}]`),
				toolDeltaChunk(`[{"index":0,"id":"b","function":{"name":"one","arguments":"{\"n\""}}]`),
				toolDeltaChunk(`[{"index":0,"function":{"arguments":":2}"}}]`),
				finishChunk("tool_calls")},
			calls: []string{`one{"n":1}`, `one{"n":2}`}, finishes: []string{"STOP"},
		},
		{
			name: "whole calls without index or id",
			chunks: []any{
				toolDeltaChunk(`[{"function":{"name":"one","arguments":"{\"n\":1}"}}]`),
				toolDeltaChunk(`[{"function":{"name":"one","arguments":"{\"n\":2}"}}]`),
				toolDeltaChunk(`[{"function":{"name":"two","arguments":"{}"}}]`),
				finishChunk("tool_calls")},
			calls: []string{`one{"n":1}`, `one{"n":2}`, `two{}`}, finishes: []string{"STOP"},
		},
		{
			name: "name repeated on every fragment",
			chunks: []any{
				toolDeltaChunk(`[{"index":0,"id":"a","function":{"name":"one","arguments":"{\"n\""}}]`),
				toolDeltaChunk(`[{"index":0,"id":"a","function":{"name":"one","arguments":":1}"}}]`),
				finishChunk("tool_calls")},
			calls: []string{`one{"n":1}`}, finishes: []string{"STOP"},
		},
		{
			name: "empty finish reason is not the end",
			chunks: []any{
				chatStreamChunk(`{"id":"c1","choices":[{"index":0,"finish_reason":"","delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"one","arguments":"{\"n\""}}]}}]}`),
				chatStreamChunk(`{"id":"c1","choices":[{"index":0,"finish_reason":"","delta":{"tool_calls":[{"index":0,"function":{"arguments":":1}"}}]}}]}`),
				finishChunk("tool_calls")},
			calls: []string{`one{"n":1}`}, finishes: []string{"STOP"},
		},
		{
			name: "call cut off by the token limit is dropped",
			chunks: []any{text,
				toolDeltaChunk(`[{"index":0,"id":"a","function":{"name":"one","arguments":"{\"n\""}}]`),
				finishChunk("length")},
			texts: []string{"Checking."}, finishes: []string{"MAX_TOKENS"},
		},
		{
			name: "new id on every fragment",
			chunks: []any{
				toolDeltaChunk(`[{"index":0,"id":"a","function":{"name":"one","arguments":"{\"n\""}}]`),
				toolDeltaChunk(`[{"index":0,"id":"b","function":{"arguments":":1}"}}]`),
				finishChunk("tool_calls")},
			calls: []string{`one{"n":1}`}, finishes: []string{"STOP"},
		},
		{
			name:   "no arguments",
			chunks: []any{toolDeltaChunk(`[{"index":0,"id":"a","function":{"name":"one","arguments":""}}]`), finishChunk("tool_calls")},
			calls:  []string{`one{}`}, finishes: []string{"STOP"},
		},
		{
			name:     "a call that never got a name is dropped",
			chunks:   []any{text, toolDeltaChunk(`[{"index":0,"function":{"arguments":"{}"}}]`), finishChunk("tool_calls")},
			texts:    []string{"Checking."},
			finishes: []string{"STOP"},
		},
		{
			name:   "complete call without a finish reason",
			chunks: []any{toolDeltaChunk(`[{"index":0,"id":"a","function":{"name":"one","arguments":"{\"n\""}}]`), toolDeltaChunk(`[{"index":0,"function":{"arguments":":1}"}}]`)},
			calls:  []string{`one{"n":1}`},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runToGeminiStream(t, types.RelayFormatOpenAI, &convmeta.Values{}, tc.chunks...)
			require.NoError(t, err)
			require.Equal(t, tc.texts, out.texts)
			require.Equal(t, tc.calls, out.calls)
			require.Equal(t, tc.finishes, out.finishes)
			require.LessOrEqual(t, out.callChunks, 1)
		})
	}
}

// 流在参数中途结束：不能把半截参数当成调用发出，也不能伪造正常结束。
func TestChatToGeminiStreamRejectsUnfinishedToolCall(t *testing.T) {
	out, err := runToGeminiStream(t, types.RelayFormatOpenAI, &convmeta.Values{},
		toolDeltaChunk(`[{"index":0,"id":"a","function":{"name":"one","arguments":"{\"n\""}}]`))
	require.Error(t, err)
	require.Empty(t, out.calls)
	require.Empty(t, out.finishes)
}

// 攒着的调用没有送达客户端，不能计入已发送，否则中断时不重试还照常收费。
func TestChatToGeminiStreamCountsOnlyEmittedChunks(t *testing.T) {
	info := &convmeta.Values{}
	state, err := NewResponseStreamState(types.RelayFormatOpenAI, types.RelayFormatGemini, ResponseStreamOptions{})
	require.NoError(t, err)
	results, err := ConvertStreamResponseChunk(nil, info, state, toolDeltaChunk(`[{"index":0,"id":"a","function":{"name":"one","arguments":"{}"}}]`))
	require.NoError(t, err)
	require.Empty(t, results)
	require.Zero(t, info.GetSendResponseCount())
	results, err = ConvertStreamResponseChunk(nil, info, state, finishChunk("tool_calls"))
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Equal(t, 1, info.GetSendResponseCount())
}

func TestClaudeToGeminiStreamAssemblesToolCalls(t *testing.T) {
	out, err := runToGeminiStream(t, types.RelayFormatClaude, &convmeta.Values{},
		claudeStreamChunk(`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-test","content":[],"usage":{"input_tokens":4,"output_tokens":0}}}`),
		claudeStreamChunk(`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"lookup","input":{}}}`),
		claudeStreamChunk(`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"q\":"}}`),
		claudeStreamChunk(`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"1}"}}`),
		claudeStreamChunk(`{"type":"content_block_stop","index":0}`),
		claudeStreamChunk(`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":2}}`),
		claudeStreamChunk(`{"type":"message_stop"}`))
	require.NoError(t, err)
	require.Equal(t, []string{`lookup{"q":1}`}, out.calls)
}

// 修复前的流会在客户端历史里留下没有名字的调用；转换时去掉它们和对应结果，会话才能继续。
func TestGeminiHistoryDropsNamelessCalls(t *testing.T) {
	for _, tc := range []struct {
		name, contents string
		want           []string
	}{
		{
			name: "results in call order",
			contents: `[{"role":"user","parts":[{"text":"go"}]},
				{"role":"model","parts":[{"functionCall":{"name":"a","args":{}}},{"functionCall":{"name":"","args":{"arguments":"{\"q\":"}}},{"functionCall":{"name":"","args":{"arguments":"1}"}}}]},
				{"role":"user","parts":[{"functionResponse":{"name":"a","response":{"n":1}}},{"functionResponse":{"name":"","response":{"n":2}}},{"functionResponse":{"name":"","response":{"n":3}}}]}]`,
			want: []string{"user", "call a call_1", `tool call_1 {"n":1}`},
		},
		{
			name: "nameless result first",
			contents: `[{"role":"model","parts":[{"functionCall":{"name":"a","args":{}}},{"functionCall":{"name":"","args":{}}}]},
				{"role":"user","parts":[{"functionResponse":{"name":"","response":{"n":2}}},{"functionResponse":{"name":"a","response":{"n":1}}}]}]`,
			want: []string{"call a call_1", `tool call_1 {"n":1}`},
		},
		{
			name: "results paired by id",
			contents: `[{"role":"model","parts":[{"functionCall":{"id":"x","name":"a","args":{}}},{"functionCall":{"id":"y","name":"","args":{}}}]},
				{"role":"user","parts":[{"functionResponse":{"id":"y","name":"unknown","response":{"n":2}}},{"functionResponse":{"id":"x","name":"a","response":{"n":1}}}]}]`,
			want: []string{"call a x", `tool x {"n":1}`},
		},
		{
			name: "only nameless calls",
			contents: `[{"role":"user","parts":[{"text":"go"}]},
				{"role":"model","parts":[{"functionCall":{"name":"","args":{}}}]},
				{"role":"user","parts":[{"functionResponse":{"name":"","response":{}}}]},
				{"role":"user","parts":[{"text":"again"}]}]`,
			want: []string{"user", "user"},
		},
		{
			name: "a result without a name still answers a named call",
			contents: `[{"role":"model","parts":[{"functionCall":{"name":"a","args":{}}}]},
				{"role":"user","parts":[{"functionResponse":{"response":{"n":1}}}]}]`,
			want: []string{"call a call_1", `tool call_1 {"n":1}`},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := &dto.GeminiChatRequest{}
			require.NoError(t, json.Unmarshal([]byte(`{"contents":`+tc.contents+`}`), request))
			converted, err := GeminiGenerateContentRequestToOpenAIChat(request, nil)
			require.NoError(t, err)
			var got []string
			for _, message := range converted.Messages {
				calls := message.ParseToolCalls()
				for _, call := range calls {
					got = append(got, "call "+call.Function.Name+" "+call.ID)
				}
				if message.Role == "tool" {
					got = append(got, "tool "+message.ToolCallId+" "+message.StringContent())
				} else if len(calls) == 0 {
					got = append(got, message.Role)
				}
			}
			require.Equal(t, tc.want, got)
		})
	}
}
