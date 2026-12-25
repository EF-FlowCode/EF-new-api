package oaichat

import (
	"eflow.local/new-api/relaykit/dto"
	"encoding/json"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"testing"
)

func TestNativeCustomRequestAndResponse(t *testing.T) {
	var chat dto.GeneralOpenAIRequest
	require.NoError(t, json.Unmarshal([]byte(`{"model":"m","tools":[{"type":"custom","custom":{"name":"edit","format":{"type":"text"}}}],"tool_choice":{"type":"custom","custom":{"name":"edit"}},"messages":[{"role":"assistant","tool_calls":[{"id":"ca","type":"custom","custom":{"name":"edit","input":"a b"}}]},{"role":"tool","tool_call_id":"ca","content":"done"}]}`), &chat))
	data, err := json.Marshal(chat.Tools)
	require.NoError(t, err)
	require.NotContains(t, string(data), "function")
	converted, err := ChatCompletionsRequestToResponsesRequest(&chat)
	require.NoError(t, err)
	require.JSONEq(t, `[{"type":"custom","name":"edit","format":{"type":"text"}}]`, string(converted.Tools))
	require.JSONEq(t, `{"type":"custom","name":"edit"}`, string(converted.ToolChoice))
	require.Equal(t, "custom_tool_call", gjson.GetBytes(converted.Input, "1.type").String())
	require.Equal(t, "a b", gjson.GetBytes(converted.Input, "1.input").String())
	require.Equal(t, "custom_tool_call_output", gjson.GetBytes(converted.Input, "2.type").String())
	response, _, err := ChatCompletionsResponseToResponsesResponse(&dto.OpenAITextResponse{Choices: []dto.OpenAITextResponseChoice{{Message: chat.Messages[0]}}}, "r")
	require.NoError(t, err)
	require.Len(t, response.Output, 1)
	require.Equal(t, "custom_tool_call", response.Output[0].Type)
	require.Equal(t, "a b", response.Output[0].ArgumentsString())
}

func TestNativeCustomStreamUnmodifiedInput(t *testing.T) {
	state := NewChatToResponsesStreamState("r", "m")
	var events []ChatToResponsesStreamEvent
	for _, call := range []dto.ToolCallResponse{{Type: dto.CustomType, ID: "ca", Custom: &dto.CustomToolCallResponse{Name: "edit", Input: `{"input":`}}, {Custom: &dto.CustomToolCallResponse{Input: `"raw"}`}}} {
		events = append(events, state.appendToolCallDelta(call)...)
	}
	events = append(events, FinalizeChatCompletionsStreamToResponses(state)...)
	var raw string
	done := 0
	for _, e := range events {
		switch e.Type {
		case responsesEventCustomToolInputDelta:
			raw += e.Payload.Delta
		case responsesEventCustomToolInputDone:
			done++
			require.Equal(t, raw, *e.Payload.Input)
		case responsesEventFunctionArgsDelta:
			t.Fatal("native tool became a function")
		}
	}
	require.Equal(t, `{"input":"raw"}`, raw)
	require.Equal(t, 1, done)
}
