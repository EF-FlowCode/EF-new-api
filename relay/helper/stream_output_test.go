package helper

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// eflow 自加（参照上游 b69778632）：Responses / 图片 / 语音流的首字判断。
func TestHasResponsesStreamOutput(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		data string
		want bool
	}{
		{name: "created", data: `{"type":"response.created","response":{"id":"resp_1","status":"in_progress","output":[]}}`, want: false},
		{name: "in progress", data: `{"type":"response.in_progress","response":{"id":"resp_1"}}`, want: false},
		{name: "empty message item added", data: `{"type":"response.output_item.added","item":{"type":"message","id":"msg_1","content":[]}}`, want: false},
		{name: "empty reasoning item added", data: `{"type":"response.output_item.added","item":{"type":"reasoning","id":"rs_1","summary":[]}}`, want: false},
		{name: "empty content part added", data: `{"type":"response.content_part.added","part":{"type":"output_text","text":""}}`, want: false},
		{name: "empty text delta", data: `{"type":"response.output_text.delta","delta":""}`, want: false},
		{name: "error", data: `{"type":"error","code":"server_error","message":"boom"}`, want: false},
		{name: "terminal without output", data: `{"type":"response.completed","response":{"id":"resp_1","status":"completed","output":[]}}`, want: false},
		{name: "non-json", data: `oops`, want: false},
		{name: "text delta", data: `{"type":"response.output_text.delta","delta":"Hi"}`, want: true},
		{name: "reasoning summary delta", data: `{"type":"response.reasoning_summary_text.delta","delta":"Thinking"}`, want: true},
		{name: "refusal delta", data: `{"type":"response.refusal.delta","delta":"No"}`, want: true},
		{name: "function arguments delta", data: `{"type":"response.function_call_arguments.delta","delta":"{\"a\""}`, want: true},
		{name: "audio delta", data: `{"type":"response.audio.delta","delta":"UklG"}`, want: true},
		{name: "function call item added", data: `{"type":"response.output_item.added","item":{"type":"function_call","name":"get_weather","arguments":""}}`, want: true},
		{name: "web search call item added", data: `{"type":"response.output_item.added","item":{"type":"web_search_call","status":"in_progress"}}`, want: true},
		{name: "partial image", data: `{"type":"response.image_generation_call.partial_image","partial_image_b64":"iVBO"}`, want: true},
		{name: "annotation", data: `{"type":"response.output_text.annotation.added","annotation":{"type":"url_citation"}}`, want: true},
		{name: "message item done with text", data: `{"type":"response.output_item.done","item":{"type":"message","content":[{"type":"output_text","text":"Hello"}]}}`, want: true},
		{name: "terminal only upstream", data: `{"type":"response.completed","response":{"id":"resp_1","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"Hello"}]}]}}`, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, HasResponsesStreamOutput(tc.data))
		})
	}
}

func TestHasImageStreamOutput(t *testing.T) {
	t.Parallel()
	assert.False(t, HasImageStreamOutput(`{"type":"image_generation.started"}`))
	assert.False(t, HasImageStreamOutput(`{"type":"image_generation.completed","b64_json":"","usage":{"total_tokens":10}}`))
	assert.False(t, HasImageStreamOutput(`oops`))
	assert.True(t, HasImageStreamOutput(`{"type":"image_generation.partial_image","b64_json":"iVBO","partial_image_index":0}`))
	assert.True(t, HasImageStreamOutput(`{"type":"image_edit.completed","url":"https://x/1.png"}`))
}

func TestHasSpeechStreamOutput(t *testing.T) {
	t.Parallel()
	assert.False(t, HasSpeechStreamOutput(`{"type":"speech.audio.done","usage":{"input_tokens":5,"output_tokens":10,"total_tokens":15}}`))
	assert.False(t, HasSpeechStreamOutput(`{"type":"speech.audio.delta","audio":""}`))
	assert.True(t, HasSpeechStreamOutput(`{"type":"speech.audio.delta","audio":"SUQz"}`))
}

func TestHasNonEmptyJSONValue(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]bool{"": false, "null": false, `""`: false, "[]": false, "{ }": false, `" "`: true, "0": true, `{"a":1}`: true, `[1]`: true} {
		assert.Equal(t, want, HasNonEmptyJSONValue([]byte(raw)), raw)
	}
}
