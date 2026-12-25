package oaichat

import (
	"testing"

	"eflow.local/new-api/relaykit/dto"
	"eflow.local/new-api/relaykit/relayconvert/convmeta"
	"github.com/stretchr/testify/require"
)

// 工具调用被正文隔开时，每个内容块仍要连续编号，且只关闭打开过的块。
func TestStreamOpenAI2ClaudeToolsSplitByText(t *testing.T) {
	info := &convmeta.Values{SendResponseCount: 2}
	text := "between"
	tool := func(index int, id string) dto.ChatCompletionsStreamResponseChoiceDelta {
		call := dto.ToolCallResponse{ID: id, Type: "function", Function: dto.FunctionResponse{Name: "lookup", Arguments: "{}"}}
		call.SetIndex(index)
		return dto.ChatCompletionsStreamResponseChoiceDelta{ToolCalls: []dto.ToolCallResponse{call}}
	}
	open := map[int]bool{}
	started := 0
	check := func(events []*dto.ClaudeResponse) {
		for _, event := range events {
			switch event.Type {
			case "content_block_start":
				require.Equal(t, started, *event.Index)
				open[*event.Index] = true
				started++
			case "content_block_delta":
				require.True(t, open[*event.Index], "delta for closed block %d", *event.Index)
			case "content_block_stop":
				require.True(t, open[*event.Index], "stop for unopened block %d", *event.Index)
				delete(open, *event.Index)
			}
		}
	}
	for _, delta := range []dto.ChatCompletionsStreamResponseChoiceDelta{tool(0, "a"), {Content: &text}, tool(1, "b"), tool(2, "c")} {
		check(StreamResponseOpenAI2Claude(&dto.ChatCompletionsStreamResponse{Choices: []dto.ChatCompletionsStreamResponseChoice{{Delta: delta}}}, info))
	}
	check(FinalizeStreamResponseOpenAI2Claude(info))
	require.Equal(t, 4, started)
	require.Empty(t, open)
}
