package common

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// eflow 自加：分组监控单独计数的「已送达后中断」口径。
func TestStreamInterruptedAfterOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	newCtx := func(written bool) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		if written {
			_, _ = c.Writer.WriteString("data: {}\n\n")
		}
		return c
	}
	withStatus := func(reason StreamEndReason, err error) *RelayInfo {
		status := NewStreamStatus()
		status.SetEndReason(reason, err)
		return &RelayInfo{IsStream: true, StreamStatus: status}
	}
	upstreamErr := errors.New("overloaded_error")

	for _, tc := range []struct {
		name    string
		info    *RelayInfo
		written bool
		want    bool
	}{
		{name: "handler stopped by an upstream error after output", info: withStatus(StreamEndReasonHandlerStop, upstreamErr), written: true, want: true},
		{name: "timeout after output", info: withStatus(StreamEndReasonTimeout, errors.New("idle")), written: true, want: true},
		{name: "scanner error after output", info: withStatus(StreamEndReasonScannerErr, errors.New("unexpected EOF")), written: true, want: true},
		{name: "upstream error before output", info: withStatus(StreamEndReasonHandlerStop, upstreamErr), written: false, want: false},
		{name: "client left", info: withStatus(StreamEndReasonClientGone, context.Canceled), written: true, want: false},
		{name: "normal end", info: withStatus(StreamEndReasonDone, nil), written: true, want: false},
		{name: "handler finished without error", info: withStatus(StreamEndReasonHandlerStop, nil), written: true, want: false},
		{name: "not a stream", info: &RelayInfo{StreamStatus: NewStreamStatus()}, written: true, want: false},
		{name: "no stream status", info: &RelayInfo{IsStream: true}, written: true, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.info.StreamInterruptedAfterOutput(newCtx(tc.written)))
		})
	}
	var nilInfo *RelayInfo
	assert.False(t, nilInfo.StreamInterruptedAfterOutput(newCtx(true)))

	// 上游发完 error 事件通常立刻关连接：扫描器的 EOF 可能先于处理函数的 Stop 记下结束原因，
	// 这时 EndReason 是 eof，但仍是「已送达后中断」。
	eofFirst := NewStreamStatus()
	eofFirst.SetEndReason(StreamEndReasonEOF, nil)
	eofFirst.SetEndReason(StreamEndReasonHandlerStop, upstreamErr)
	raced := &RelayInfo{IsStream: true, StreamStatus: eofFirst}
	assert.Equal(t, StreamEndReasonEOF, eofFirst.EndReason)
	assert.True(t, raced.StreamInterruptedAfterOutput(newCtx(true)), "EOF 先到也要计入")
	assert.False(t, raced.StreamInterruptedAfterOutput(newCtx(false)), "没送达内容不计")

	// 软错误（记一下继续处理）不是中断。
	soft := NewStreamStatus()
	soft.RecordError("bad chunk")
	soft.SetEndReason(StreamEndReasonEOF, nil)
	assert.False(t, (&RelayInfo{IsStream: true, StreamStatus: soft}).StreamInterruptedAfterOutput(newCtx(true)))
}
