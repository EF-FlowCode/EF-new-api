package openai

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// eflow 自加（参照上游 b69778632）：首字口径扩到 Responses 上游流、Responses→Chat 桥接、
// 图片流、语音流与 Realtime——首字在第一个真正带输出的事件记录。

// timedSSEBody 先发 before 里的 data 行，停 80ms 再发 after，模拟首字前的空事件。
func timedSSEBody(before, after []string) io.ReadCloser {
	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		for _, event := range before {
			_, _ = fmt.Fprint(pw, "data: "+event+"\n\n")
		}
		time.Sleep(80 * time.Millisecond)
		for _, event := range after {
			_, _ = fmt.Fprint(pw, "data: "+event+"\n\n")
		}
	}()
	return pr
}

func newPendingStreamInfo(t *testing.T, path string, format types.RelayFormat) (*gin.Context, *httptest.ResponseRecorder, *relaycommon.RelayInfo) {
	t.Helper()
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, path, nil)
	stream := true
	info := relaycommon.GenRelayInfoOpenAI(c, &dto.GeneralOpenAIRequest{Model: "gpt-test", Stream: &stream})
	info.RelayFormat = format
	info.IsStream = true
	info.DisablePing = true
	info.ShouldIncludeUsage = true
	info.ChannelMeta = &relaycommon.ChannelMeta{UpstreamModelName: "gpt-test"}
	require.True(t, info.IsFirstResponsePending())
	return c, recorder, info
}

func assertFirstResponseAfterEmptyEvents(t *testing.T, info *relaycommon.RelayInfo) {
	t.Helper()
	assert.True(t, info.HasSendResponse())
	assert.GreaterOrEqual(t, info.FirstResponseTime.Sub(info.StartTime), 70*time.Millisecond, "首字前的空事件不算首字")
}

func TestOaiResponsesStreamHandler_FirstResponseWaitsForOutput(t *testing.T) {
	c, _, info := newPendingStreamInfo(t, "/v1/responses", types.RelayFormatOpenAIResponses)
	body := timedSSEBody(
		[]string{
			`{"type":"response.created","response":{"id":"resp_1","model":"gpt-test","status":"in_progress"}}`,
			`{"type":"response.output_item.added","output_index":0,"item":{"type":"message","id":"msg_1","content":[]}}`,
			`{"type":"response.content_part.added","part":{"type":"output_text","text":""}}`,
		},
		[]string{
			`{"type":"response.output_text.delta","delta":"Hello"}`,
			`{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":3,"output_tokens":2,"total_tokens":5}}}`,
		},
	)
	usage, apiErr := OaiResponsesStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: body})
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assertFirstResponseAfterEmptyEvents(t, info)
}

func TestOaiResponsesToChatStreamHandler_FirstResponseWaitsForOutput(t *testing.T) {
	c, _, info := newPendingStreamInfo(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	body := timedSSEBody(
		[]string{
			`{"type":"response.created","response":{"id":"resp_1","model":"gpt-test"}}`,
			`{"type":"response.output_item.added","output_index":0,"item":{"type":"reasoning","id":"rs_1","summary":[]}}`,
		},
		[]string{
			`{"type":"response.output_text.delta","delta":"Hello"}`,
			`{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":3,"output_tokens":2,"total_tokens":5}}}`,
		},
	)
	usage, apiErr := OaiResponsesToChatStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: body})
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assertFirstResponseAfterEmptyEvents(t, info)
}

func TestOaiImageStreamHandler_FirstResponseWaitsForImageData(t *testing.T) {
	c, _, info := newPendingStreamInfo(t, "/v1/images/generations", types.RelayFormatOpenAIImage)
	body := timedSSEBody(
		[]string{`{"type":"image_generation.started"}`},
		[]string{
			`{"type":"image_generation.partial_image","b64_json":"iVBO","partial_image_index":0}`,
			`{"type":"image_generation.completed","b64_json":"iVBO","usage":{"input_tokens":5,"output_tokens":10,"total_tokens":15}}`,
		},
	)
	_, apiErr := OaiImageStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Body: body})
	require.Nil(t, apiErr)
	assertFirstResponseAfterEmptyEvents(t, info)
}

func TestOpenaiTTSStream_FirstResponseWaitsForAudio(t *testing.T) {
	c, _, info := newPendingStreamInfo(t, "/v1/audio/speech", types.RelayFormatOpenAIAudio)
	body := timedSSEBody(
		[]string{`{"type":"speech.audio.delta","audio":""}`},
		[]string{
			`{"type":"speech.audio.delta","audio":"SUQz"}`,
			`{"type":"speech.audio.done","usage":{"input_tokens":5,"output_tokens":10,"total_tokens":15}}`,
		},
	)
	usage := OpenaiTTSHandler(c, &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: body}, info)
	require.NotNil(t, usage)
	assertFirstResponseAfterEmptyEvents(t, info)
}

func TestRealtimeEventHasOutput(t *testing.T) {
	for _, tc := range []struct {
		event dto.RealtimeEvent
		want  bool
	}{
		{event: dto.RealtimeEvent{Type: "session.created"}, want: false},
		{event: dto.RealtimeEvent{Type: "response.created"}, want: false},
		{event: dto.RealtimeEvent{Type: "response.done"}, want: false},
		{event: dto.RealtimeEvent{Type: "response.text.delta"}, want: false},
		{event: dto.RealtimeEvent{Type: "response.text.delta", Delta: "Hi"}, want: true},
		{event: dto.RealtimeEvent{Type: "response.audio.delta", Delta: "UklG"}, want: true},
		{event: dto.RealtimeEvent{Type: "response.function_call_arguments.delta", Delta: "{"}, want: true},
	} {
		event := tc.event
		assert.Equal(t, tc.want, realtimeEventHasOutput(&event), event.Type)
	}
	assert.False(t, realtimeEventHasOutput(nil))
}
