package openai

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/logger"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/relay/helper"
	relaydto "eflow.local/new-api/relaykit/dto"
	"eflow.local/new-api/relaykit/relayconvert"
	"eflow.local/new-api/service"
	"eflow.local/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// responsesStreamUpstreamError builds the relay error of an "error",
// "response.error" or "response.failed" event. Providers put the error in the
// response object, in an error field or at the top level of the event.
func responsesStreamUpstreamError(data string, event *dto.ResponsesStreamResponse) *types.NewAPIError {
	var envelope struct {
		Error *types.OpenAIError `json:"error"`
		types.OpenAIError
	}
	_ = common.UnmarshalJsonStr(data, &envelope)
	upstreamErr := envelope.Error
	if event.Response != nil {
		if nestedErr := event.Response.GetOpenAIError(); nestedErr != nil {
			upstreamErr = nestedErr
		}
	}
	if upstreamErr == nil && envelope.Message != "" {
		upstreamErr = &envelope.OpenAIError
	}
	if upstreamErr != nil && upstreamErr.Message != "" {
		return types.WithOpenAIError(*upstreamErr, http.StatusBadGateway)
	}
	return types.NewOpenAIError(fmt.Errorf("responses stream reported %s", event.Type), types.ErrorCodeBadResponseBody, http.StatusBadGateway)
}

// responsesToChatWriter writes Chat chunks in the client's format and keeps the
// text the client actually received, the only text a usage estimate may count.
type responsesToChatWriter struct {
	c         *gin.Context
	info      *relaycommon.RelayInfo
	stream    *service.RelayResponseStream
	delivered strings.Builder
	// held is tool-call text a Gemini client gets only once the stream completes.
	held strings.Builder
}

func (w *responsesToChatWriter) send(chunk *dto.ChatCompletionsStreamResponse) error {
	clientGone := relaycommon.ClientRequestDone(w.c)
	if err := w.write(chunk); err != nil {
		return err
	}
	// Nothing reaches a client that left; the stream is then read for usage only.
	if clientGone || relaycommon.ClientRequestDone(w.c) {
		return nil
	}
	tools := &w.delivered
	if w.info.RelayFormat == types.RelayFormatGemini {
		tools = &w.held
	}
	for i := range chunk.Choices {
		delta := &chunk.Choices[i].Delta
		w.delivered.WriteString(delta.GetContentString())
		w.delivered.WriteString(delta.GetReasoningContent())
		for _, tool := range delta.ToolCalls {
			tools.WriteString(tool.Function.Name)
			tools.WriteString(tool.Function.Arguments)
			if tool.Custom != nil {
				tools.WriteString(tool.Custom.Name)
				tools.WriteString(tool.Custom.Input)
			}
		}
	}
	return nil
}

func (w *responsesToChatWriter) write(chunk *dto.ChatCompletionsStreamResponse) error {
	switch w.info.RelayFormat {
	case types.RelayFormatOpenAI:
		return helper.ObjectData(w.c, chunk)
	case types.RelayFormatGemini:
		responses, err := service.ConvertRelayStreamChunk[relaydto.ChatCompletionsStreamResponse, dto.GeminiChatResponse](w.c, w.info, w.stream, chunk)
		if err != nil {
			return err
		}
		if len(responses) == 0 && hasToolCallDelta(chunk) {
			return helper.GeminiHeldKeepAlive(w.c)
		}
		return w.writeGemini(responses)
	default:
		data, err := common.Marshal(chunk)
		if err != nil {
			return err
		}
		return HandleStreamFormat(w.c, w.info, w.stream, string(data), false, false)
	}
}

// writeGemini goes through helper.ObjectData so that the delivery of content is
// recorded; a stream interrupted after output is settled by that record.
func (w *responsesToChatWriter) writeGemini(responses []*dto.GeminiChatResponse) error {
	for _, response := range responses {
		if err := helper.ObjectData(w.c, response); err != nil {
			return err
		}
	}
	return nil
}

// finish writes the end of a completed stream in the client's format.
func (w *responsesToChatWriter) finish(state *relayconvert.ResponsesToChatStreamState, stop *dto.ChatCompletionsStreamResponse, usage *dto.Usage) error {
	if w.info.RelayFormat == types.RelayFormatClaude && w.info.ClaudeConvertInfo != nil {
		w.info.ClaudeConvertInfo.Usage = usage
	}
	if stop != nil {
		if err := w.send(stop); err != nil {
			return err
		}
	}
	if w.stream != nil {
		if err := service.SetRelayResponseStreamUsage(w.stream, usage); err != nil {
			return err
		}
	}
	switch w.info.RelayFormat {
	case types.RelayFormatClaude:
		responses, err := service.FinalizeRelayResponseStream[dto.ClaudeResponse](w.c, w.info, w.stream)
		if err != nil {
			return err
		}
		for _, response := range responses {
			if err = helper.ClaudeData(w.c, *response); err != nil {
				return err
			}
		}
	case types.RelayFormatGemini:
		responses, err := service.FinalizeRelayResponseStream[dto.GeminiChatResponse](w.c, w.info, w.stream)
		if err != nil {
			return err
		}
		return w.writeGemini(responses)
	case types.RelayFormatOpenAI:
		if w.info.ShouldIncludeUsage {
			if err := helper.ObjectData(w.c, helper.GenerateFinalUsageResponse(state.ID, state.Created, state.Model, *usage)); err != nil {
				return err
			}
		}
		helper.Done(w.c)
	}
	return nil
}

// responsesTerminalError reports a terminal event that announces a failure.
func responsesTerminalError(response *dto.OpenAIResponsesResponse) error {
	if response == nil {
		return nil
	}
	if upstreamErr := response.GetOpenAIError(); upstreamErr != nil && (upstreamErr.Type != "" || upstreamErr.Message != "") {
		return types.WithOpenAIError(*upstreamErr, http.StatusBadGateway)
	}
	var status string
	if len(response.Status) > 0 && common.Unmarshal(response.Status, &status) == nil && (status == "failed" || status == "cancelled") {
		return fmt.Errorf("responses stream ended with status %s", status)
	}
	return nil
}

// OaiResponsesToChatStreamHandler 把上游 Responses 流转成 Chat 流（再按需转成 Claude / Gemini）。
//
// 正文之后的工具调用照常转发（参考上游 3a506f50f）。中断时按 eflow 的结算口径处理：
// 已送达内容则发一次明确的错误并按已送达部分结算，不补正常结束帧；没有内容则返回可重试的错误。
func OaiResponsesToChatStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	defer service.CloseResponseBodyGracefully(resp)

	state := relayconvert.NewResponsesToChatStreamState(info.UpstreamModelName, false)
	state.ID = helper.GetResponseID(c)
	state.Created = time.Now().Unix()

	writer := &responsesToChatWriter{c: c, info: info}
	if info.RelayFormat != types.RelayFormatOpenAI {
		var err error
		writer.stream, err = service.NewRelayResponseStream(info, types.RelayFormatOpenAI, info.RelayFormat, service.RelayResponseStreamOptions{
			ID:           state.ID,
			Model:        state.Model,
			Created:      state.Created,
			IncludeUsage: info.ShouldIncludeUsage,
		})
		if err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
		}
	}
	if info.RelayFormat == types.RelayFormatClaude && info.ClaudeConvertInfo == nil {
		info.ClaudeConvertInfo = &relaycommon.ClaudeConvertInfo{LastMessagesType: relaycommon.LastMessageTypeNone}
	}

	var (
		usage                         = &dto.Usage{}
		terminal, hasInput, hasOutput bool
		stopChunk                     *dto.ChatCompletionsStreamResponse
		streamErr                     *types.NewAPIError
	)
	fail := func(err error, sr *helper.StreamResult) {
		if !errors.As(err, &streamErr) {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
		}
		sr.Stop(streamErr)
	}

	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		var event dto.ResponsesStreamResponse
		if err := common.UnmarshalJsonStr(data, &event); err != nil {
			logger.LogError(c, "failed to unmarshal responses stream event: "+err.Error())
			sr.Error(err)
			return
		}
		info.ObserveResponsesStreamEvent(event.Type, data)
		isTerminal := event.Type == "response.completed" || event.Type == "response.done" || event.Type == "response.incomplete"
		if event.Response != nil {
			info.ObserveResponseModel(event.Response.Model)
			// A failed stream can still carry authoritative usage. All-zero counts
			// are placeholders; an explicit zero on one side only counts at the end.
			if src := event.Response.Usage; src != nil && src.InputTokens >= 0 && src.OutputTokens >= 0 && (src.InputTokens > 0 || src.OutputTokens > 0) {
				mergeResponsesUsage(usage, src)
				counts := gjson.Get(data, "response.usage")
				hasInput = hasInput || src.InputTokens > 0 || (isTerminal && counts.Get("input_tokens").Type == gjson.Number)
				hasOutput = hasOutput || src.OutputTokens > 0 || (isTerminal && counts.Get("output_tokens").Type == gjson.Number)
			}
		}

		switch event.Type {
		case "error", "response.error", "response.failed":
			fail(responsesStreamUpstreamError(data, &event), sr)
			return
		case "response.created":
			// Only remember the metadata: a failure before any content must leave
			// the response unwritten so that another channel can be tried.
			if event.Response != nil {
				if event.Response.Model != "" {
					state.Model = event.Response.Model
				}
				if event.Response.CreatedAt != 0 {
					state.Created = int64(event.Response.CreatedAt)
				}
			}
			return
		case "response.reasoning_text.delta", "response.reasoning_text.done":
			// Raw reasoning is not forwarded; only its summary is.
			return
		}
		if isTerminal {
			if err := responsesTerminalError(event.Response); err != nil {
				fail(err, sr)
				return
			}
			if event.Response != nil {
				output := make([]dto.ResponsesOutput, 0, len(event.Response.Output))
				for _, item := range event.Response.Output {
					if item.Type != "reasoning" {
						output = append(output, item)
					}
				}
				event.Response.Output = output
			}
		}

		chunks, err := relayconvert.ResponsesStreamEventToChatChunks(&event, state)
		if err != nil {
			fail(err, sr)
			return
		}
		for i := range chunks {
			if len(chunks[i].Choices) > 0 && chunks[i].Choices[0].FinishReason != nil {
				// Sent after the stream, once the usage is settled.
				stopChunk = &chunks[i]
				continue
			}
			if err := writer.send(&chunks[i]); err != nil {
				if relaycommon.ClientRequestDone(c) {
					sr.Stop(nil)
				} else {
					fail(fmt.Errorf("write chat stream: %w", err), sr)
				}
				return
			}
		}
		if isTerminal {
			terminal = true
			sr.Done()
		}
	}, helper.WithFirstResponsePredicate(helper.HasResponsesStreamOutput))

	if streamErr == nil && !terminal && !relaycommon.ClientRequestDone(c) {
		err := fmt.Errorf("responses stream ended without a terminal event (%s)", info.StreamStatus.EndReason)
		info.StreamStatus.RecordError(err.Error())
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonHandlerStop, err)
		streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}

	// Counts the upstream did not report are estimated from what the client got.
	// A completed stream sends the held tool calls in finish below.
	if streamErr == nil && terminal {
		writer.delivered.WriteString(writer.held.String())
	}
	if !hasOutput && writer.delivered.Len() > 0 {
		usage.CompletionTokens = service.CountTextToken(writer.delivered.String(), info.UpstreamModelName)
		usage.OutputTokens = usage.CompletionTokens
		common.SetContextKey(c, constant.ContextKeyLocalCountTokens, true)
		common.SetContextKey(c, constant.ContextKeyBillingAnomaly, constant.BillingAnomalyOutputEstimated)
	}
	if !hasInput && usage.CompletionTokens != 0 {
		usage.PromptTokens = info.GetEstimatePromptTokens()
		usage.InputTokens = usage.PromptTokens
		common.SetContextKey(c, constant.ContextKeyLocalCountTokens, true)
		common.SetContextKey(c, constant.ContextKeyBillingAnomaly, constant.BillingAnomalyInputEstimated)
	}
	usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens

	if streamErr == nil && terminal && !relaycommon.ClientRequestDone(c) {
		if err := writer.finish(state, stopChunk, usage); err != nil && !relaycommon.ClientRequestDone(c) {
			info.StreamStatus.RecordError(err.Error())
			info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonHandlerStop, err)
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusBadGateway)
		}
	}
	if streamErr == nil {
		return usage, nil
	}
	if delivered, _ := info.StreamStatus.Delivery(); !delivered {
		streamErr.SetSkipRetry(relaycommon.ResponseOutputWritten(c) || relaycommon.ClientRequestDone(c))
		return nil, streamErr
	}
	if !info.StreamStatus.ClientCancelled() {
		helper.StreamErrorData(c, info.RelayFormat, streamErr)
	}
	return usage, nil
}
