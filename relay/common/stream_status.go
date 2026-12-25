package common

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

type StreamEndReason string

const (
	StreamEndReasonNone        StreamEndReason = ""
	StreamEndReasonDone        StreamEndReason = "done"
	StreamEndReasonTimeout     StreamEndReason = "timeout"
	StreamEndReasonClientGone  StreamEndReason = "client_gone"
	StreamEndReasonScannerErr  StreamEndReason = "scanner_error"
	StreamEndReasonHandlerStop StreamEndReason = "handler_stop"
	StreamEndReasonEOF         StreamEndReason = "eof"
	StreamEndReasonPanic       StreamEndReason = "panic"
	StreamEndReasonPingFail    StreamEndReason = "ping_fail"
)

const maxStreamErrorEntries = 20

type StreamErrorEntry struct {
	Message   string
	Timestamp time.Time
}

type ResponseOutcome string

const (
	ResponseOutcomeUnknown   ResponseOutcome = ""
	ResponseOutcomeCompleted ResponseOutcome = "completed"
)

// StreamTerminal 只描述上游协议事件，不参与连接状态、限流、重试或结算判断。
// 由单个事件处理协程收集，扫描结束后才发布到 StreamStatus。
type StreamTerminal struct {
	Response   ResponseOutcome
	LastEvent  string
	StopReason string
	LastOutput time.Time
}

func (t *StreamTerminal) MarkCompleted() {
	t.Response = ResponseOutcomeCompleted
}

type StreamStatus struct {
	EndReason StreamEndReason
	EndError  error
	endOnce   sync.Once

	mu             sync.Mutex
	Errors         []StreamErrorEntry
	ErrorCount     int
	responseFailed bool
	// cancelOnlyFailure reports that responseFailed was set only by a client
	// cancellation, which ReconcileDeliveredCompletion may still undo.
	cancelOnlyFailure bool
	// handlerStoppedWithError records that a data handler stopped the stream
	// with an error (an upstream error event, an unparsable event), even when
	// the scanner's EOF won the first-end race: upstreams usually close the
	// connection right after an error event, so EndReason alone often reads
	// "eof" for such a stream. eflow 自加，供「已送达后中断」计数使用。
	handlerStoppedWithError bool
	terminal                *StreamTerminal
	// 写出响应决定能否重试，写出有效内容才决定是否已交付。
	deliveryObserved  bool
	delivered         bool
	errorSent         bool
	cancelled         bool
	completionWritten bool
}

func (s *StreamStatus) ObserveDelivery(output bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deliveryObserved = true
	s.delivered = s.delivered || output
}

func (s *StreamStatus) Delivery() (bool, bool) {
	if s == nil {
		return false, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.delivered, s.deliveryObserved
}

func (s *StreamStatus) BeginErrorEvent() bool {
	if s == nil {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.errorSent {
		return false
	}
	s.errorSent = true
	return true
}

// 客户端取消后仍可等待上游 usage，保持原有结算路径。
func (s *StreamStatus) MarkCancelled() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.completionWritten {
		s.cancelled = true
	}
}

// 仅在客户端连接仍有效且终态数据已经写出时调用。
func (s *StreamStatus) MarkCompletionWritten() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.cancelled {
		s.completionWritten = true
	}
}

func (s *StreamStatus) CompletionWritten() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.completionWritten
}

func (s *StreamStatus) ClientCancelled() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.completionWritten && (s.cancelled || s.EndReason == StreamEndReasonClientGone)
}

func (s *StreamStatus) MissingTerminal() bool {
	t, ok := s.TerminalSnapshot()
	return ok && t.Response == ResponseOutcomeUnknown && s.EndReason == StreamEndReasonEOF && !s.ClientCancelled()
}

func (s *StreamStatus) EmptyFailure() bool {
	if s == nil || s.ClientCancelled() || s.CompletionWritten() {
		return false
	}
	output, observed := s.Delivery()
	return !output && (s.IsServerSideError() || s.HandlerStoppedWithError() || s.MissingTerminal() ||
		(s.EndReason == StreamEndReasonEOF && observed))
}

// RequireTerminal 仅由需要明确结束事件的协议在所有流协程退出后调用。
func (s *StreamStatus) RequireTerminal(observed StreamTerminal) {
	if s != nil {
		s.terminal = &observed
	}
}

// TerminalSnapshot 的第二个返回值区分未启用诊断和启用后未收到任何事件。
func (s *StreamStatus) TerminalSnapshot() (StreamTerminal, bool) {
	if s == nil || s.terminal == nil {
		return StreamTerminal{}, false
	}
	return *s.terminal, true
}

func NewStreamStatus() *StreamStatus {
	return &StreamStatus{}
}

func (s *StreamStatus) SetEndReason(reason StreamEndReason, err error) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if reason == StreamEndReasonHandlerStop && err != nil {
		s.handlerStoppedWithError = true
	}
	// Keep late failures even if a scanner's EOF/DONE won the first-end race.
	if err != nil || (reason != StreamEndReasonDone && reason != StreamEndReasonEOF && reason != StreamEndReasonHandlerStop) {
		cancelled := reason == StreamEndReasonClientGone && errors.Is(err, context.Canceled)
		s.cancelOnlyFailure = cancelled && (!s.responseFailed || s.cancelOnlyFailure)
		s.responseFailed = true
	}
	s.endOnce.Do(func() {
		s.EndReason = reason
		s.EndError = err
	})
}

// ResponseFailed is read after stream workers have joined. Soft parsing errors,
// abnormal termination and late errors all prevent success-limit accounting.
func (s *StreamStatus) ResponseFailed() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.responseFailed || s.ErrorCount > 0 || !s.IsNormalEnd()
}

// ReconcileDeliveredCompletion turns a client cancellation into a normal end
// when the handler had already delivered the protocol's completion. It is only
// called after every stream goroutine has joined, and leaves any other failure
// untouched.
func (s *StreamStatus) ReconcileDeliveredCompletion() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.EndReason != StreamEndReasonClientGone || !errors.Is(s.EndError, context.Canceled) ||
		s.ErrorCount > 0 || (s.responseFailed && !s.cancelOnlyFailure) {
		return
	}
	s.EndReason = StreamEndReasonDone
	s.cancelled = false
	s.EndError = nil
	s.responseFailed = false
	s.cancelOnlyFailure = false
}

func (s *StreamStatus) RecordError(msg string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ErrorCount++
	if len(s.Errors) < maxStreamErrorEntries {
		s.Errors = append(s.Errors, StreamErrorEntry{
			Message:   msg,
			Timestamp: time.Now(),
		})
	}
}

func (s *StreamStatus) HasErrors() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ErrorCount > 0
}

// HandlerStoppedWithError reports whether a data handler stopped the stream
// with an error, regardless of which end reason was recorded first.
func (s *StreamStatus) HandlerStoppedWithError() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.handlerStoppedWithError
}

func (s *StreamStatus) TotalErrorCount() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ErrorCount
}

func (s *StreamStatus) IsNormalEnd() bool {
	if s == nil {
		return true
	}
	return s.EndReason == StreamEndReasonDone ||
		s.EndReason == StreamEndReasonEOF ||
		s.EndReason == StreamEndReasonHandlerStop
}

// IsServerSideError returns true when the stream ended abnormally due to
// server-side causes (timeout, scanner error, ping failure, panic).
// Client-initiated disconnects return false — the user chose to stop.
func (s *StreamStatus) IsServerSideError() bool {
	if s == nil {
		return false
	}
	return !s.IsNormalEnd() && s.EndReason != StreamEndReasonClientGone
}

func (s *StreamStatus) Summary() string {
	if s == nil {
		return "StreamStatus<nil>"
	}
	b := &strings.Builder{}
	fmt.Fprintf(b, "reason=%s", s.EndReason)
	if s.EndError != nil {
		fmt.Fprintf(b, " end_error=%q", s.EndError.Error())
	}
	s.mu.Lock()
	if s.ErrorCount > 0 {
		fmt.Fprintf(b, " soft_errors=%d", s.ErrorCount)
	}
	s.mu.Unlock()
	return b.String()
}
