package helper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	gopool "eflow.local/new-api/internal/drainpool"
	"eflow.local/new-api/logger"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

// streamKeepAliveMaxDuration caps a request keepalive, as the former
// upstream-request pinger did.
const streamKeepAliveMaxDuration = 120 * time.Minute

// streamKeepAliveWriter 在业务写入前保活，业务写入开始时先等心跳退出。
// 心跳提交响应后不再透明重试，但不计作有效输出。
type streamKeepAliveWriter struct {
	gin.ResponseWriter
	mutex       sync.Mutex
	cancel      context.CancelFunc
	done        chan struct{}
	pingContext *gin.Context
}

func (writer *streamKeepAliveWriter) stop() {
	writer.cancel()
	<-writer.done
}

func (writer *streamKeepAliveWriter) Unwrap() http.ResponseWriter {
	return writer.ResponseWriter
}

func (writer *streamKeepAliveWriter) Write(data []byte) (int, error) {
	writer.stop()
	return writer.ResponseWriter.Write(data)
}

func (writer *streamKeepAliveWriter) WriteString(data string) (int, error) {
	writer.stop()
	return writer.ResponseWriter.WriteString(data)
}

func (writer *streamKeepAliveWriter) WriteHeader(status int) {
	writer.stop()
	writer.ResponseWriter.WriteHeader(status)
}

func (writer *streamKeepAliveWriter) WriteHeaderNow() {
	writer.stop()
	writer.ResponseWriter.WriteHeaderNow()
}

func (writer *streamKeepAliveWriter) Flush() {
	writer.stop()
	writer.ResponseWriter.Flush()
}

func (writer *streamKeepAliveWriter) Status() int {
	writer.mutex.Lock()
	defer writer.mutex.Unlock()
	return writer.ResponseWriter.Status()
}

func (writer *streamKeepAliveWriter) Size() int {
	writer.mutex.Lock()
	defer writer.mutex.Unlock()
	return writer.ResponseWriter.Size()
}

func (writer *streamKeepAliveWriter) Written() bool {
	writer.mutex.Lock()
	defer writer.mutex.Unlock()
	return writer.ResponseWriter.Written()
}

func (writer *streamKeepAliveWriter) ping() error {
	writer.mutex.Lock()
	defer writer.mutex.Unlock()
	return PingData(writer.pingContext)
}

// StartStreamKeepAlive 每隔 interval 发送一次心跳，覆盖请求准备、上游等待与重试间隙；
// 第一次心跳在一个间隔之后，短请求不会提前提交响应头。业务写入开始后交给流处理器。
// 已有未结束的保活时直接复用，内层清理不会提前结束外层保活。
func StartStreamKeepAlive(c *gin.Context, interval time.Duration) func() {
	if previous, ok := c.Writer.(*streamKeepAliveWriter); ok {
		select {
		case <-previous.done:
			c.Writer = previous.ResponseWriter
		default:
			return func() {}
		}
	}
	if requestContextDone(c) {
		return func() {}
	}
	if interval <= 0 {
		interval = DefaultPingInterval
	}
	SetEventStreamHeaders(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), streamKeepAliveMaxDuration)
	pingContext := c.Copy()
	// 心跳使用原 writer，业务写入才会触发交接。
	pingContext.Writer = c.Writer
	writer := &streamKeepAliveWriter{ResponseWriter: c.Writer, cancel: cancel, done: make(chan struct{}), pingContext: pingContext}
	c.Writer = writer
	// drainpool keeps the keepalive visible to graceful drain, like the
	// upstream-request pinger it replaced.
	gopool.Go(func() { writer.keepAlive(ctx, interval) })
	return writer.stop
}

func (writer *streamKeepAliveWriter) keepAlive(ctx context.Context, interval time.Duration) {
	defer close(writer.done)
	defer writer.cancel()
	defer func() {
		if recovered := recover(); recovered != nil {
			logger.LogDebug(writer.pingContext, "SSE ping goroutine panic recovered: %v", recovered)
		}
	}()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if ctx.Err() != nil {
				return
			}
			if err := writer.ping(); err != nil {
				logger.LogDebug(writer.pingContext, "SSE ping error, stopping keepalive: %s", err.Error())
				return
			}
		}
	}
}

// keepAliveTarget finds the stream writer that can write a ping without
// counting it as client output. It is installed by SetEventStreamHeaders.
func keepAliveTarget(writer http.ResponseWriter) *streamResponseWriter {
	for writer != nil {
		if target, ok := writer.(*streamResponseWriter); ok {
			return target
		}
		unwrapper, ok := writer.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return nil
		}
		writer = unwrapper.Unwrap()
	}
	return nil
}

func FlushWriter(c *gin.Context) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("flush panic recovered: %v", r)
		}
	}()

	if c == nil || c.Writer == nil {
		return nil
	}

	if requestContextDone(c) {
		if relaycommon.UsageGraceActive(c) {
			return nil
		}
		return fmt.Errorf("request context done: %w", c.Request.Context().Err())
	}

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		return errors.New("streaming error: flusher not found")
	}

	flusher.Flush()
	// Gin's http.Flusher wrapper discards the underlying FlushError result.
	// Flush wrappers first so their buffers are preserved, then surface any
	// stored write error from an error-aware writer underneath them.
	var writer http.ResponseWriter = c.Writer
	for {
		if flusher, ok := writer.(interface{ FlushError() error }); ok {
			return flusher.FlushError()
		}
		unwrapper, ok := writer.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		writer = unwrapper.Unwrap()
	}
	return nil
}

func requestContextDone(c *gin.Context) bool {
	return c != nil && c.Request != nil && c.Request.Context().Err() != nil
}

// clientWriteClosed reports whether a write to the client must not happen
// because the client is gone. skip is true during the usage grace: the stream
// is then read for billing only and the write counts as done, so the handler
// keeps parsing instead of failing the response.
func clientWriteClosed(c *gin.Context) (closed bool, skip bool) {
	if !requestContextDone(c) {
		return false, false
	}
	return true, relaycommon.UsageGraceActive(c)
}

func SetEventStreamHeaders(c *gin.Context) {
	// 检查是否已经设置过头部
	if _, exists := c.Get("event_stream_headers_set"); exists {
		return
	}

	// 设置标志，表示头部已经设置过
	c.Set("event_stream_headers_set", true)

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("Transfer-Encoding", "chunked")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	writer := &streamResponseWriter{ResponseWriter: c.Writer, request: c}
	writer.lastWrite.Store(time.Now().UnixNano())
	c.Writer = writer
}

func deliveryStatus(c *gin.Context) *relaycommon.StreamStatus {
	status, _ := common.GetContextKeyType[*relaycommon.StreamStatus](c, constant.ContextKeyRelayStreamStatus)
	return status
}

// 先完成下游写入再标记有效内容。用量宽限期只读上游，不能把丢弃的帧算成交付。
func writeEvent(c *gin.Context, event, data string, output func(string) bool) error {
	if closed, skip := clientWriteClosed(c); closed {
		if skip {
			return nil
		}
		return c.Request.Context().Err()
	}
	payload := "data: " + strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(data, "\r\n", "\n"), "\r", "\n"), "\n", "\ndata: ") + "\n\n"
	if event != "" {
		payload = "event: " + strings.ReplaceAll(strings.ReplaceAll(event, "\r", ""), "\n", "") + "\n" + payload
	}
	// Use Write so middleware overriding Write on an embedded gin.ResponseWriter
	// sees the frame and its failure cannot be mistaken for successful delivery.
	n, err := c.Writer.Write([]byte(payload))
	if err == nil && n != len(payload) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = FlushWriter(c)
	}
	status := deliveryStatus(c)
	if err != nil {
		status.ObserveDelivery(false)
		status.MarkCancelled()
		return err
	}
	if status != nil && !relaycommon.UsageGraceActive(c) {
		if delivered, _ := status.Delivery(); !delivered {
			status.ObserveDelivery(output(data))
		}
		if event == "message_stop" || event == "response.completed" || event == "response.incomplete" {
			status.MarkCompletionWritten()
		}
	}
	return nil
}

func ClaudeData(c *gin.Context, resp dto.ClaudeResponse) error {
	if requestContextDone(c) {
		return nil
	}
	data, err := common.Marshal(resp)
	if err != nil {
		return err
	}
	return ClaudeChunkData(c, resp, string(data))
}

func ClaudeChunkData(c *gin.Context, resp dto.ClaudeResponse, data string) error {
	return writeEvent(c, resp.Type, data, HasClaudeStreamOutput)
}

func ResponseChunkData(c *gin.Context, resp dto.ResponsesStreamResponse, data string) error {
	return writeEvent(c, resp.Type, data, HasResponsesStreamOutput)
}

func StringData(c *gin.Context, str string) error {
	if c == nil || c.Writer == nil {
		return errors.New("context or writer is nil")
	}

	if closed, skip := clientWriteClosed(c); closed {
		if skip {
			return nil
		}
		return fmt.Errorf("request context done: %w", c.Request.Context().Err())
	}

	return writeEvent(c, "", str, func(data string) bool {
		return HasOpenAIChatStreamOutput(data) || HasGeminiStreamOutput(data) || HasResponsesStreamOutput(data)
	})
}

func PingData(c *gin.Context) error {
	if c == nil || c.Writer == nil {
		return errors.New("context or writer is nil")
	}

	if requestContextDone(c) {
		return fmt.Errorf("request context done: %w", c.Request.Context().Err())
	}

	ping := []byte(": PING\n\n")
	var err error
	if target := keepAliveTarget(c.Writer); target != nil {
		_, err = target.writeKeepAlive(ping)
	} else {
		_, err = c.Writer.Write(ping)
	}
	if err != nil {
		return fmt.Errorf("write ping data failed: %w", err)
	}
	return FlushWriter(c)
}

// GeminiHeldKeepAliveInterval is how long a Gemini client may get nothing while
// the fragments of a tool call are collected.
var GeminiHeldKeepAliveInterval = 15 * time.Second

// GeminiHeldKeepAlive 在攒工具调用参数、客户端久未收到数据时发一个空的 Gemini 帧，避免中间链路
// 因空闲断开连接。不用 ": PING"：部分 Gemini SDK 解析不了 SSE 注释，原生 Gemini 渠道也因此
// 关掉了心跳。它和心跳一样不计作有效输出。由流处理器在写锁内调用。
func GeminiHeldKeepAlive(c *gin.Context) error {
	if requestContextDone(c) {
		return nil
	}
	target := keepAliveTarget(c.Writer)
	if target == nil || time.Since(time.Unix(0, target.lastWrite.Load())) < GeminiHeldKeepAliveInterval {
		return nil
	}
	if _, err := target.writeKeepAlive([]byte(`data: {"candidates":[{"content":{"role":"model","parts":[]},"index":0}]}` + "\n\n")); err != nil {
		return fmt.Errorf("write gemini keepalive failed: %w", err)
	}
	return FlushWriter(c)
}

func ObjectData(c *gin.Context, object any) error {
	if object == nil {
		return errors.New("object is nil")
	}
	jsonData, err := common.Marshal(object)
	if err != nil {
		return fmt.Errorf("error marshalling object: %w", err)
	}
	return StringData(c, string(jsonData))
}

func Done(c *gin.Context) {
	_ = StringData(c, "[DONE]")
}

// StreamErrorData sends a relay error on an SSE response that is already
// committed, in the client's protocol: a Claude error event, or an OpenAI
// error frame followed by [DONE]. Nothing is written once the client left.
// The relay controller and stream handlers that settle a stream interrupted
// after output share it (对应上游 080997bf2 的 helper.StreamErrorData).
func StreamErrorData(c *gin.Context, format types.RelayFormat, apiError *types.NewAPIError) {
	if apiError == nil || c.Request == nil || c.Request.Context().Err() != nil {
		return
	}
	if !deliveryStatus(c).BeginErrorEvent() {
		return
	}
	apiError = apiError.ForClient(c.GetString(common.RequestIdKey))
	if format == types.RelayFormatClaude {
		_ = ClaudeData(c, dto.ClaudeResponse{Type: "error", Error: apiError.ToClaudeError()})
		return
	}
	_ = ObjectData(c, gin.H{"error": apiError.ToOpenAIError()})
	Done(c)
}

func WssString(c *gin.Context, ws *websocket.Conn, str string) error {
	if ws == nil {
		logger.LogError(c, "websocket connection is nil")
		return errors.New("websocket connection is nil")
	}
	//common.LogInfo(c, fmt.Sprintf("sending message: %s", str))
	return ws.WriteMessage(1, []byte(str))
}

func WssObject(c *gin.Context, ws *websocket.Conn, object any) error {
	jsonData, err := common.Marshal(object)
	if err != nil {
		return fmt.Errorf("error marshalling object: %w", err)
	}
	if ws == nil {
		logger.LogError(c, "websocket connection is nil")
		return errors.New("websocket connection is nil")
	}
	//common.LogInfo(c, fmt.Sprintf("sending message: %s", jsonData))
	return ws.WriteMessage(1, jsonData)
}

func WssError(c *gin.Context, ws *websocket.Conn, openaiError types.OpenAIError) {
	if ws == nil {
		return
	}
	errorObj := &dto.RealtimeEvent{
		Type:    "error",
		EventId: GetLocalRealtimeID(c),
		Error:   &openaiError,
	}
	_ = WssObject(c, ws, errorObj)
}

func GetResponseID(c *gin.Context) string {
	logID := c.GetString(common.RequestIdKey)
	return fmt.Sprintf("chatcmpl-%s", logID)
}

func GetLocalRealtimeID(c *gin.Context) string {
	logID := c.GetString(common.RequestIdKey)
	return fmt.Sprintf("evt_%s", logID)
}

func GenerateStartEmptyResponse(id string, createAt int64, model string, systemFingerprint *string) *dto.ChatCompletionsStreamResponse {
	return &dto.ChatCompletionsStreamResponse{
		Id:                id,
		Object:            "chat.completion.chunk",
		Created:           createAt,
		Model:             model,
		SystemFingerprint: systemFingerprint,
		Choices: []dto.ChatCompletionsStreamResponseChoice{
			{
				Delta: dto.ChatCompletionsStreamResponseChoiceDelta{
					Role:    "assistant",
					Content: common.GetPointer(""),
				},
			},
		},
	}
}

func GenerateStopResponse(id string, createAt int64, model string, finishReason string) *dto.ChatCompletionsStreamResponse {
	return &dto.ChatCompletionsStreamResponse{
		Id:                id,
		Object:            "chat.completion.chunk",
		Created:           createAt,
		Model:             model,
		SystemFingerprint: nil,
		Choices: []dto.ChatCompletionsStreamResponseChoice{
			{
				FinishReason: &finishReason,
			},
		},
	}
}

func GenerateFinalUsageResponse(id string, createAt int64, model string, usage dto.Usage) *dto.ChatCompletionsStreamResponse {
	return &dto.ChatCompletionsStreamResponse{
		Id:                id,
		Object:            "chat.completion.chunk",
		Created:           createAt,
		Model:             model,
		SystemFingerprint: nil,
		Choices:           make([]dto.ChatCompletionsStreamResponseChoice, 0),
		Usage:             &usage,
	}
}
