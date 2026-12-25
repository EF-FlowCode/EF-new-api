package openai

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/logger"
	"eflow.local/new-api/relay/channel/openrouter"
	relaycommon "eflow.local/new-api/relay/common"
	relayconstant "eflow.local/new-api/relay/constant"
	"eflow.local/new-api/relay/helper"
	"eflow.local/new-api/service"

	"eflow.local/new-api/types"

	gopool "eflow.local/new-api/internal/drainpool"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func sendStreamData(c *gin.Context, info *relaycommon.RelayInfo, data string, forceFormat bool, thinkToContent bool) error {
	if data == "" {
		return nil
	}

	if !forceFormat && !thinkToContent {
		return helper.StringData(c, data)
	}

	var lastStreamResponse dto.ChatCompletionsStreamResponse
	if err := common.UnmarshalJsonStr(data, &lastStreamResponse); err != nil {
		return err
	}

	if !thinkToContent {
		return helper.ObjectData(c, lastStreamResponse)
	}

	hasThinkingContent := false
	hasContent := false
	var thinkingContent strings.Builder
	for _, choice := range lastStreamResponse.Choices {
		if len(choice.Delta.GetReasoningContent()) > 0 {
			hasThinkingContent = true
			thinkingContent.WriteString(choice.Delta.GetReasoningContent())
		}
		if len(choice.Delta.GetContentString()) > 0 {
			hasContent = true
		}
	}

	// Handle think to content conversion
	if info.ThinkingContentInfo.IsFirstThinkingContent {
		if hasThinkingContent {
			response := lastStreamResponse.Copy()
			for i := range response.Choices {
				// send `think` tag with thinking content
				response.Choices[i].Delta.SetContentString("<think>\n" + thinkingContent.String())
				response.Choices[i].Delta.ReasoningContent = nil
				response.Choices[i].Delta.Reasoning = nil
			}
			info.ThinkingContentInfo.IsFirstThinkingContent = false
			info.ThinkingContentInfo.HasSentThinkingContent = true
			return helper.ObjectData(c, response)
		}
	}

	if lastStreamResponse.Choices == nil || len(lastStreamResponse.Choices) == 0 {
		return helper.ObjectData(c, lastStreamResponse)
	}

	// Process each choice
	for i, choice := range lastStreamResponse.Choices {
		// Handle transition from thinking to content
		// only send `</think>` tag when previous thinking content has been sent
		if hasContent && !info.ThinkingContentInfo.SendLastThinkingContent && info.ThinkingContentInfo.HasSentThinkingContent {
			response := lastStreamResponse.Copy()
			for j := range response.Choices {
				response.Choices[j].Delta.SetContentString("\n</think>\n")
				response.Choices[j].Delta.ReasoningContent = nil
				response.Choices[j].Delta.Reasoning = nil
			}
			info.ThinkingContentInfo.SendLastThinkingContent = true
			helper.ObjectData(c, response)
		}

		// Convert reasoning content to regular content if any
		if len(choice.Delta.GetReasoningContent()) > 0 {
			lastStreamResponse.Choices[i].Delta.SetContentString(choice.Delta.GetReasoningContent())
			lastStreamResponse.Choices[i].Delta.ReasoningContent = nil
			lastStreamResponse.Choices[i].Delta.Reasoning = nil
		} else if !hasThinkingContent && !hasContent {
			// flush thinking content
			lastStreamResponse.Choices[i].Delta.ReasoningContent = nil
			lastStreamResponse.Choices[i].Delta.Reasoning = nil
		}
	}

	return helper.ObjectData(c, lastStreamResponse)
}

func OaiStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		logger.LogError(c, "invalid response or response body")
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	defer service.CloseResponseBodyGracefully(resp)

	model := info.UpstreamModelName
	var responseId string
	var createAt int64 = 0
	var systemFingerprint string
	var containStreamUsage bool
	var responseTextBuilder strings.Builder
	var toolCount int
	var usage = &dto.Usage{}
	var lastStreamData string
	var secondLastStreamData string // 存储倒数第二个stream data，用于音频模型
	var streamUsage streamUsageCollector
	var responseStream *service.RelayResponseStream
	if info.RelayFormat != types.RelayFormatOpenAI {
		var streamErr error
		responseStream, streamErr = service.NewRelayResponseStream(info, types.RelayFormatOpenAI, info.RelayFormat, service.RelayResponseStreamOptions{
			Model:        model,
			IncludeUsage: info.ShouldIncludeUsage,
		})
		if streamErr != nil {
			return nil, types.NewError(streamErr, types.ErrorCodeBadResponseBody)
		}
	}

	// 检查是否为音频模型
	isAudioModel := strings.Contains(strings.ToLower(model), "audio")

	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		if lastStreamData != "" {
			if err := HandleStreamFormat(c, info, responseStream, lastStreamData, info.ChannelSetting.ForceFormat, info.ChannelSetting.ThinkingToContent); err != nil {
				common.SysLog("error handling stream format: " + err.Error())
				sr.Error(err)
			}
		}
		if len(data) > 0 {
			// 对音频模型，保存倒数第二个stream data
			if isAudioModel && lastStreamData != "" {
				secondLastStreamData = lastStreamData
			}

			lastStreamData = data
			streamUsage.observe(data)
			if err := processTokenData(info, data, &responseTextBuilder, &toolCount); err != nil {
				logger.LogError(c, "error processing stream token data: "+err.Error())
				sr.Error(err)
			}
		}
	}, helper.WithFirstResponsePredicate(helper.HasOpenAIChatStreamOutput))

	// 对音频模型，从倒数第二个stream data中提取usage信息
	if isAudioModel && secondLastStreamData != "" {
		var streamResp struct {
			Usage *dto.Usage `json:"usage"`
		}
		err := common.Unmarshal([]byte(secondLastStreamData), &streamResp)
		if err == nil && streamResp.Usage != nil && service.ValidUsage(streamResp.Usage) {
			usage = streamResp.Usage
			containStreamUsage = true

			if common.DebugEnabled {
				logger.LogDebug(c, "Audio model usage extracted from second last SSE: PromptTokens=%d, CompletionTokens=%d, TotalTokens=%d, InputTokens=%d, OutputTokens=%d",
					usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens,
					usage.InputTokens, usage.OutputTokens)
			}
		}
	}

	// 处理最后的响应
	shouldSendLastResp := true
	if err := handleLastResponse(lastStreamData, &responseId, &createAt, &systemFingerprint, &model, &usage,
		&containStreamUsage, info, &shouldSendLastResp); err != nil {
		logger.LogError(c, fmt.Sprintf("error handling last response: %s, lastStreamData: [%s]", err.Error(), lastStreamData))
	}

	if info.RelayFormat == types.RelayFormatOpenAI {
		if shouldSendLastResp {
			_ = sendStreamData(c, info, lastStreamData, info.ChannelSetting.ForceFormat, info.ChannelSetting.ThinkingToContent)
		}
	}

	// eflow: 不只看最后一帧。最后一帧有效时以它为准、用更早的 usage 帧补齐为 0 的
	// 字段（拆帧上报）；最后一帧没有 usage 时用最近一个有效 usage 帧（usage 附在
	// 倒数第二帧）。只拿到输入侧时，输出照旧估算，输入与缓存用上游实际值。
	usageFrame := lastStreamData
	if streamUsage.usage != nil {
		if containStreamUsage || streamUsage.usage.CompletionTokens > 0 {
			usage = streamUsage.usage
			usageFrame = streamUsage.frame
			if !containStreamUsage {
				logger.LogWarn(c, fmt.Sprintf("stream usage taken from an earlier frame, last frame had none: prompt=%d completion=%d", usage.PromptTokens, usage.CompletionTokens))
			}
			containStreamUsage = true
		}
	}

	if !containStreamUsage {
		usage = service.ResponseText2Usage(c, responseTextBuilder.String(), info.UpstreamModelName, info.GetEstimatePromptTokens())
		usage.CompletionTokens += toolCount * 7
		if streamUsage.usage != nil {
			applyPromptSideUsage(usage, streamUsage.usage)
			usageFrame = streamUsage.frame
			logger.LogWarn(c, fmt.Sprintf("stream usage had no completion tokens, completion estimated from text: prompt=%d completion=%d", usage.PromptTokens, usage.CompletionTokens))
		}
	}

	applyUsagePostProcessing(info, usage, common.StringToByteSlice(usageFrame))

	if info.StreamStatus.IsServerSideError() || (info.ChannelMeta != nil && info.ChannelSetting.NoChargeEmptyFailure &&
		(info.StreamStatus.EmptyFailure() || (lastStreamData == "" && info.StreamStatus.EndReason == relaycommon.StreamEndReasonEOF))) {
		// 转换路径的最后一个事件仍在单帧缓冲里，交付它，但不要伪造正常结束。
		if info.RelayFormat != types.RelayFormatOpenAI && lastStreamData != "" {
			if err := HandleStreamFormat(c, info, responseStream, lastStreamData, info.ChannelSetting.ForceFormat, info.ChannelSetting.ThinkingToContent); err != nil {
				info.StreamStatus.RecordError(err.Error())
			}
		}
		return usage, nil
	}
	if err := HandleFinalResponse(c, info, responseStream, lastStreamData, responseId, createAt, model, systemFingerprint, usage, containStreamUsage); err != nil && !relaycommon.ClientRequestDone(c) {
		// 上游在工具调用中途结束：没送达内容则交给外层重试，已送达的按中断结算并提示。
		info.StreamStatus.RecordError(err.Error())
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonHandlerStop, err)
		if !info.ClientReceivedOutput(c) {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
		}
	}

	return usage, nil
}

func OpenaiHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	var simpleResponse dto.OpenAITextResponse
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}
	logger.LogDebug(c, "upstream response body: %s", responseBody)
	// Unmarshal to simpleResponse
	if info.ChannelType == constant.ChannelTypeOpenRouter && info.ChannelOtherSettings.IsOpenRouterEnterprise() {
		// 尝试解析为 openrouter enterprise
		var enterpriseResponse openrouter.OpenRouterEnterpriseResponse
		err = common.Unmarshal(responseBody, &enterpriseResponse)
		if err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
		}
		if enterpriseResponse.Success {
			responseBody = enterpriseResponse.Data
		} else {
			logger.LogError(c, fmt.Sprintf("openrouter enterprise response success=false, data: %s", enterpriseResponse.Data))
			return nil, types.NewOpenAIError(fmt.Errorf("openrouter response success=false"), types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
		}
	}

	err = common.Unmarshal(responseBody, &simpleResponse)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	if oaiError := simpleResponse.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}

	info.ObserveResponseModel(simpleResponse.Model)

	for _, choice := range simpleResponse.Choices {
		if choice.FinishReason == constant.FinishReasonContentFilter {
			common.SetContextKey(c, constant.ContextKeyAdminRejectReason, "openai_finish_reason=content_filter")
			break
		}
	}

	forceFormat := false
	if info.ChannelSetting.ForceFormat {
		forceFormat = true
	}

	usageModified := false
	if info.RelayMode == relayconstant.RelayModeEmbeddings {
		usage, usageErr := service.KnowledgeUsage(c, info, responseBody, false)
		if usageErr != nil {
			return nil, types.NewOpenAIError(usageErr, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
		}
		simpleResponse.Usage = *usage
		usageModified = true
	} else if simpleResponse.Usage.PromptTokens == 0 {
		completionTokens := simpleResponse.Usage.CompletionTokens
		if completionTokens == 0 {
			for _, choice := range simpleResponse.Choices {
				ctkm := service.CountTextToken(choice.Message.StringContent()+choice.Message.GetReasoningContent(), info.UpstreamModelName)
				completionTokens += ctkm
			}
		}
		simpleResponse.Usage = dto.Usage{
			PromptTokens:     info.GetEstimatePromptTokens(),
			CompletionTokens: completionTokens,
			TotalTokens:      info.GetEstimatePromptTokens() + completionTokens,
		}
		usageModified = true
	}

	applyUsagePostProcessing(info, &simpleResponse.Usage, responseBody)

	switch info.RelayFormat {
	case types.RelayFormatOpenAI, types.RelayFormatEmbedding:
		if usageModified {
			var bodyMap map[string]any
			err = common.Unmarshal(responseBody, &bodyMap)
			if err != nil {
				return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
			}
			bodyMap["usage"] = simpleResponse.Usage
			responseBody, _ = common.Marshal(bodyMap)
		}
		if forceFormat && info.RelayMode != relayconstant.RelayModeEmbeddings {
			responseBody, err = common.Marshal(simpleResponse)
			if err != nil {
				return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
			}
		} else {
			break
		}
	case types.RelayFormatClaude:
		claudeResp, convErr := service.ConvertOpenAIResponseToClaude(c, info, &simpleResponse)
		if convErr != nil {
			return nil, types.NewError(convErr, types.ErrorCodeBadResponseBody)
		}
		claudeRespStr, err := common.Marshal(claudeResp)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		responseBody = claudeRespStr
	case types.RelayFormatGemini:
		geminiResp, convErr := service.ConvertOpenAIResponseToGemini(c, info, &simpleResponse)
		if convErr != nil {
			return nil, types.NewError(convErr, types.ErrorCodeBadResponseBody)
		}
		geminiRespStr, err := common.Marshal(geminiResp)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		responseBody = geminiRespStr
	}

	service.IOCopyBytesGracefully(c, resp, responseBody)

	return &simpleResponse.Usage, nil
}

func streamTTSResponse(c *gin.Context, resp *http.Response) {
	c.Writer.WriteHeaderNow()

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		logger.LogWarn(c, "streaming not supported")
		_, err := io.Copy(c.Writer, resp.Body)
		if err != nil {
			logger.LogWarn(c, err.Error())
		}
		return
	}

	buffer := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buffer)
		//logger.LogInfo(c, fmt.Sprintf("streamTTSResponse read %d bytes", n))
		if n > 0 {
			if _, writeErr := c.Writer.Write(buffer[:n]); writeErr != nil {
				logger.LogError(c, writeErr.Error())
				break
			}
			flusher.Flush()
		}
		if err != nil {
			if err != io.EOF {
				logger.LogError(c, err.Error())
			}
			break
		}
	}
}

// realtimeEventHasOutput: Realtime 上游的 *.delta 事件（文本、音频、转写、工具参数）带非空
// delta / audio 才算首字（eflow 自加，参照上游 b69778632）。
func realtimeEventHasOutput(event *dto.RealtimeEvent) bool {
	if event == nil || !strings.HasSuffix(event.Type, ".delta") {
		return false
	}
	return event.Delta != "" || event.Audio != ""
}

func OpenaiRealtimeHandler(c *gin.Context, info *relaycommon.RelayInfo) (*types.NewAPIError, *dto.RealtimeUsage) {
	if info == nil || info.ClientWs == nil || info.TargetWs == nil {
		return types.NewError(fmt.Errorf("invalid websocket connection"), types.ErrorCodeBadResponse), nil
	}

	info.IsStream = true
	clientConn := info.ClientWs
	targetConn := info.TargetWs

	clientClosed := make(chan struct{})
	targetClosed := make(chan struct{})
	sendChan := make(chan []byte, 100)
	receiveChan := make(chan []byte, 100)
	errChan := make(chan error, 2)

	var usage realtimeUsageTracker

	gopool.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				errChan <- fmt.Errorf("panic in client reader: %v", r)
			}
		}()
		for {
			select {
			case <-c.Done():
				return
			default:
				_, message, err := clientConn.ReadMessage()
				if err != nil {
					if !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
						errChan <- fmt.Errorf("error reading from client: %v", err)
					}
					close(clientClosed)
					return
				}

				realtimeEvent := &dto.RealtimeEvent{}
				err = common.Unmarshal(message, realtimeEvent)
				if err != nil {
					errChan <- fmt.Errorf("error unmarshalling message: %v", err)
					return
				}

				if realtimeEvent.Type == dto.RealtimeEventTypeSessionUpdate {
					if realtimeEvent.Session != nil {
						if realtimeEvent.Session.Tools != nil {
							usage.update(func() { info.RealtimeTools = realtimeEvent.Session.Tools })
						}
					}
				}

				if err = usage.count(c, info, realtimeEvent, true); err != nil {
					errChan <- fmt.Errorf("error counting text token: %v", err)
					return
				}

				err = helper.WssString(c, targetConn, string(message))
				if err != nil {
					errChan <- fmt.Errorf("error writing to target: %v", err)
					return
				}

				select {
				case sendChan <- message:
				default:
				}
			}
		}
	})

	gopool.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				errChan <- fmt.Errorf("panic in target reader: %v", r)
			}
		}()
		for {
			select {
			case <-c.Done():
				return
			default:
				_, message, err := targetConn.ReadMessage()
				if err != nil {
					if !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
						errChan <- fmt.Errorf("error reading from target: %v", err)
					}
					close(targetClosed)
					return
				}
				realtimeEvent := &dto.RealtimeEvent{}
				err = common.Unmarshal(message, realtimeEvent)
				if err != nil {
					errChan <- fmt.Errorf("error unmarshalling message: %v", err)
					return
				}
				// eflow: 首字按第一个带内容的增量事件记录，session.created 等握手/状态事件不算
				// （参照上游 b69778632）。
				if realtimeEventHasOutput(realtimeEvent) {
					usage.update(info.SetFirstResponseTime)
				}

				if realtimeEvent.Type == dto.RealtimeEventTypeResponseDone {
					if err = usage.chargeResponse(c, info, realtimeEvent); err != nil {
						errChan <- err
						return
					}
				} else if realtimeEvent.Type == dto.RealtimeEventTypeSessionUpdated || realtimeEvent.Type == dto.RealtimeEventTypeSessionCreated {
					realtimeSession := realtimeEvent.Session
					if realtimeSession != nil {
						// update audio format
						usage.update(func() {
							info.InputAudioFormat = common.GetStringIfEmpty(realtimeSession.InputAudioFormat, info.InputAudioFormat)
							info.OutputAudioFormat = common.GetStringIfEmpty(realtimeSession.OutputAudioFormat, info.OutputAudioFormat)
						})
					}
				} else {
					if err = usage.count(c, info, realtimeEvent, false); err != nil {
						errChan <- fmt.Errorf("error counting text token: %v", err)
						return
					}
				}

				err = helper.WssString(c, clientConn, string(message))
				if err != nil {
					errChan <- fmt.Errorf("error writing to client: %v", err)
					return
				}

				select {
				case receiveChan <- message:
				default:
				}
			}
		}
	})

	select {
	case <-clientClosed:
	case <-targetClosed:
	case err := <-errChan:
		//return service.OpenAIErrorWrapper(err, "realtime_error", http.StatusInternalServerError), nil
		logger.LogError(c, "realtime error: "+err.Error())
	case <-c.Done():
	}

	return nil, usage.finish(c, info)
}

// realtimeUsageTracker 汇总一次实时会话的用量（参考上游 ecb04deef）。两个读协程和收尾都会改用量
// 和 info 里的实时字段，统一由 mu 保护；收尾后 closed 为真，还没退出的读协程不再改动任何数据。
type realtimeUsageTracker struct {
	mu     sync.Mutex
	closed bool
	// local 是当前这段的本地计数，上游没给用量时才采用。
	local dto.RealtimeUsage
	// total 是会话累计用量，每段只累加一次。
	total dto.RealtimeUsage
}

// update 在锁内修改 info 的实时字段，收尾后不再执行。
func (u *realtimeUsageTracker) update(apply func()) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.closed {
		apply()
	}
}

// count 把一个事件的本地 token 计数记入当前这段。
func (u *realtimeUsageTracker) count(c *gin.Context, info *relaycommon.RelayInfo, event *dto.RealtimeEvent, input bool) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.closed {
		return nil
	}
	return u.countLocked(c, info, event, input)
}

func (u *realtimeUsageTracker) countLocked(c *gin.Context, info *relaycommon.RelayInfo, event *dto.RealtimeEvent, input bool) error {
	textToken, audioToken, err := service.CountTokenRealtime(info, *event, info.UpstreamModelName)
	if err != nil {
		return err
	}
	logger.LogInfo(c, fmt.Sprintf("type: %s, textToken: %d, audioToken: %d", event.Type, textToken, audioToken))
	u.local.TotalTokens += textToken + audioToken
	if input {
		u.local.InputTokens += textToken + audioToken
		u.local.InputTokenDetails.TextTokens += textToken
		u.local.InputTokenDetails.AudioTokens += audioToken
	} else {
		u.local.OutputTokens += textToken + audioToken
		u.local.OutputTokenDetails.TextTokens += textToken
		u.local.OutputTokenDetails.AudioTokens += audioToken
	}
	return nil
}

// chargeResponse 在 response.done 时结束当前这段：有上游用量用上游的，否则用本地计数。
// preConsumeUsage 失败前已经把这段加进 total，所以先清空当前段，收尾不会重复累加。
func (u *realtimeUsageTracker) chargeResponse(c *gin.Context, info *relaycommon.RelayInfo, event *dto.RealtimeEvent) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.closed {
		return nil
	}
	var segment dto.RealtimeUsage
	if event.Response != nil && event.Response.Usage != nil {
		segment = *event.Response.Usage
		segment.InputTokenDetails.VideoTokens = 0 // 沿用原口径：上游报告的视频 token 不单独计
	} else {
		if err := u.countLocked(c, info, event, true); err != nil {
			return fmt.Errorf("error counting text token: %v", err)
		}
		info.IsFirstRequest = false
		segment = u.local
	}
	u.local = dto.RealtimeUsage{}
	if err := preConsumeUsage(c, info, &segment, &u.total); err != nil {
		return fmt.Errorf("error consume usage: %v", err)
	}
	logger.LogInfo(c, fmt.Sprintf("realtime streaming sumUsage: %v", u.total))
	return nil
}

// finish 把没有等到 response.done 的尾段计入总量并返回会话用量。
func (u *realtimeUsageTracker) finish(c *gin.Context, info *relaycommon.RelayInfo) *dto.RealtimeUsage {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.closed = true
	if u.local.TotalTokens != 0 {
		_ = preConsumeUsage(c, info, &u.local, &u.total)
	}
	total := u.total
	return &total
}

func preConsumeUsage(ctx *gin.Context, info *relaycommon.RelayInfo, usage *dto.RealtimeUsage, totalUsage *dto.RealtimeUsage) error {
	if usage == nil || totalUsage == nil {
		return fmt.Errorf("invalid usage pointer")
	}

	totalUsage.TotalTokens += usage.TotalTokens
	totalUsage.InputTokens += usage.InputTokens
	totalUsage.OutputTokens += usage.OutputTokens
	totalUsage.InputTokenDetails.CachedTokens += usage.InputTokenDetails.CachedTokens
	totalUsage.InputTokenDetails.TextTokens += usage.InputTokenDetails.TextTokens
	totalUsage.InputTokenDetails.AudioTokens += usage.InputTokenDetails.AudioTokens
	totalUsage.InputTokenDetails.VideoTokens += usage.InputTokenDetails.VideoTokens
	totalUsage.OutputTokenDetails.TextTokens += usage.OutputTokenDetails.TextTokens
	totalUsage.OutputTokenDetails.AudioTokens += usage.OutputTokenDetails.AudioTokens
	return service.PreWssConsumeQuota(ctx, info, totalUsage)
}

func OpenaiHandlerWithUsage(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}

	var usageResp dto.SimpleResponse
	err = common.Unmarshal(responseBody, &usageResp)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	if info != nil && info.PriceData.UsePrice && info.TieredBillingSnapshot == nil &&
		(info.RelayMode == relayconstant.RelayModeImagesGenerations || info.RelayMode == relayconstant.RelayModeImagesEdits) {
		if count, ok := imageResponseCount(responseBody); ok {
			info.ReconcileImageCount(count, c.Request.Context().Err() == nil)
		}
	}
	service.IOCopyBytesGracefully(c, resp, responseBody)

	// Once we've written to the client, we should not return errors anymore
	// because the upstream has already consumed resources and returned content
	// We should still perform billing even if parsing fails
	// format: image APIs report input_tokens/output_tokens; compatible upstreams
	// may also echo prompt_tokens/completion_tokens for the same usage. Fill the
	// chat-style fields only when they are absent so the two are never summed.
	if usageResp.PromptTokens == 0 {
		usageResp.PromptTokens = usageResp.InputTokens
	}
	if usageResp.CompletionTokens == 0 {
		usageResp.CompletionTokens = usageResp.OutputTokens
	}
	if details := usageResp.InputTokensDetails; details != nil {
		fillZero := func(target *int, value int) {
			if *target == 0 {
				*target = value
			}
		}
		fillZero(&usageResp.PromptTokensDetails.CachedTokens, details.CachedTokens)
		fillZero(&usageResp.PromptTokensDetails.CachedCreationTokens, details.CachedCreationTokens)
		fillZero(&usageResp.PromptTokensDetails.CacheWriteTokens, details.CacheWriteTokens)
		fillZero(&usageResp.PromptTokensDetails.CacheCreationInputTokens, details.CacheCreationInputTokens)
		fillZero(&usageResp.PromptTokensDetails.ImageTokens, details.ImageTokens)
		fillZero(&usageResp.PromptTokensDetails.TextTokens, details.TextTokens)
		if usageResp.PromptTokensDetails.CachedTokensDetails == nil && details.CachedTokensDetails != nil {
			// Per-modality cache counts, used only by expressions pricing img_cr.
			usageResp.PromptTokensDetails.CachedTokensDetails = details.Clone().CachedTokensDetails
		}
	}
	fillOutputTokenDetailsFromImageUsage(&usageResp.Usage)
	applyUsagePostProcessing(info, &usageResp.Usage, responseBody)
	return &usageResp.Usage, nil
}

// fillOutputTokenDetailsFromImageUsage 把 Images API 的 output_tokens_details 并入
// completion_tokens_details，只补未给出的字段，避免兼容上游同时回显两套字段时被覆盖。
// 图片输出 token 由此进入 img_o，分层表达式才能按图片输出价计费。
func fillOutputTokenDetailsFromImageUsage(usage *dto.Usage) {
	if usage == nil || usage.OutputTokensDetails == nil {
		return
	}
	details := usage.OutputTokensDetails
	target := &usage.CompletionTokenDetails
	if target.TextTokens == 0 {
		target.TextTokens = details.TextTokens
	}
	if target.AudioTokens == 0 {
		target.AudioTokens = details.AudioTokens
	}
	if target.ImageTokens == 0 {
		target.ImageTokens = details.ImageTokens
	}
	if target.ReasoningTokens == 0 {
		target.ReasoningTokens = details.ReasoningTokens
	}
}

func applyUsagePostProcessing(info *relaycommon.RelayInfo, usage *dto.Usage, responseBody []byte) {
	if info == nil || usage == nil {
		return
	}

	switch info.ChannelType {
	case constant.ChannelTypeDeepSeek:
		if usage.PromptTokensDetails.CachedTokens == 0 && usage.PromptCacheHitTokens != 0 {
			usage.PromptTokensDetails.CachedTokens = usage.PromptCacheHitTokens
		}
	case constant.ChannelTypeZhipu_v4:
		// 智普的cached_tokens在标准位置: usage.prompt_tokens_details.cached_tokens
		if usage.PromptTokensDetails.CachedTokens == 0 {
			if usage.InputTokensDetails != nil && usage.InputTokensDetails.CachedTokens > 0 {
				usage.PromptTokensDetails.CachedTokens = usage.InputTokensDetails.CachedTokens
			} else if cachedTokens, ok := extractCachedTokensFromBody(responseBody); ok {
				usage.PromptTokensDetails.CachedTokens = cachedTokens
			} else if usage.PromptCacheHitTokens > 0 {
				usage.PromptTokensDetails.CachedTokens = usage.PromptCacheHitTokens
			}
		}
	case constant.ChannelTypeMoonshot:
		// Moonshot的cached_tokens在非标准位置: choices[].usage.cached_tokens
		if usage.PromptTokensDetails.CachedTokens == 0 {
			if usage.InputTokensDetails != nil && usage.InputTokensDetails.CachedTokens > 0 {
				usage.PromptTokensDetails.CachedTokens = usage.InputTokensDetails.CachedTokens
			} else if cachedTokens, ok := extractMoonshotCachedTokensFromBody(responseBody); ok {
				usage.PromptTokensDetails.CachedTokens = cachedTokens
			} else if cachedTokens, ok := extractCachedTokensFromBody(responseBody); ok {
				usage.PromptTokensDetails.CachedTokens = cachedTokens
			} else if usage.PromptCacheHitTokens > 0 {
				usage.PromptTokensDetails.CachedTokens = usage.PromptCacheHitTokens
			}
		}
	case constant.ChannelTypeOpenAI:
		if usage.PromptTokensDetails.CachedTokens == 0 {
			if cachedTokens, ok := extractLlamaCachedTokensFromBody(responseBody); ok {
				usage.PromptTokensDetails.CachedTokens = cachedTokens
			}
		}
	}
}

func extractCachedTokensFromBody(body []byte) (int, bool) {
	if len(body) == 0 {
		return 0, false
	}

	var payload struct {
		Usage struct {
			PromptTokensDetails struct {
				CachedTokens *int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
			CachedTokens         *int `json:"cached_tokens"`
			PromptCacheHitTokens *int `json:"prompt_cache_hit_tokens"`
		} `json:"usage"`
	}

	if err := common.Unmarshal(body, &payload); err != nil {
		return 0, false
	}

	if payload.Usage.PromptTokensDetails.CachedTokens != nil {
		return *payload.Usage.PromptTokensDetails.CachedTokens, true
	}
	if payload.Usage.CachedTokens != nil {
		return *payload.Usage.CachedTokens, true
	}
	if payload.Usage.PromptCacheHitTokens != nil {
		return *payload.Usage.PromptCacheHitTokens, true
	}
	return 0, false
}

// extractMoonshotCachedTokensFromBody 从Moonshot的非标准位置提取cached_tokens
// Moonshot的流式响应格式: {"choices":[{"usage":{"cached_tokens":111}}]}
func extractMoonshotCachedTokensFromBody(body []byte) (int, bool) {
	if len(body) == 0 {
		return 0, false
	}

	var payload struct {
		Choices []struct {
			Usage struct {
				CachedTokens *int `json:"cached_tokens"`
			} `json:"usage"`
		} `json:"choices"`
	}

	if err := common.Unmarshal(body, &payload); err != nil {
		return 0, false
	}

	// 遍历choices查找cached_tokens
	for _, choice := range payload.Choices {
		if choice.Usage.CachedTokens != nil && *choice.Usage.CachedTokens > 0 {
			return *choice.Usage.CachedTokens, true
		}
	}

	return 0, false
}

// extractLlamaCachedTokensFromBody 从llama.cpp的非标准位置提取cache_n
func extractLlamaCachedTokensFromBody(body []byte) (int, bool) {
	if len(body) == 0 {
		return 0, false
	}

	var payload struct {
		Timings struct {
			CachedTokens *int `json:"cache_n"`
		} `json:"timings"`
	}

	if err := common.Unmarshal(body, &payload); err != nil {
		return 0, false
	}

	if payload.Timings.CachedTokens == nil {
		return 0, false
	}
	return *payload.Timings.CachedTokens, true
}

// OaiImageStreamHandler 透传 /v1/images/generations 与 /v1/images/edits 的
// SSE 流（OpenAI 的 image_generation stream:true + partial_images 协议）。
//
// 设计原则：
//   - 直接把每条 `data:` 事件原样转发给客户端，不重写、不插队。
//     SSE 注释行（`:` 心跳）、`event:` 行 StreamScannerHandler 已经过滤掉，对
//     我们的 image_generation 协议不重要——客户端通过 data 里的 `type` 字段
//     即可区分 partial_image / completed。
//   - 强制启用 StreamScannerHandler 自带的 ping ticker（10s 间隔），不依赖
//     全局 PingIntervalEnabled 开关。image gen 4K medium/high 在上游两次
//     partial_image 之间会沉默 200s+；如果新-api → 客户端这条链路在沉默期
//     不主动吐 `: PING`，CF / 中间链路 60s idle 必把客户端切掉、整个流失败。
//   - 从 image_generation.completed 事件里提取 usage（input_tokens /
//     output_tokens 等），保证流式调用也能正常计费；解析失败兜底为最小值
//     防止 0-quota 写表异常。
func OaiImageStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		logger.LogError(c, "invalid response or response body")
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	// 强制开 ping：StreamScannerHandler 默认走 generalSettings.PingIntervalEnabled
	// （默认 false）。image gen 在 partial 之间沉默几百秒，没 ping 必死。用
	// info.ForcePing 给本次请求局部开启，避免污染全局设置。
	info.ForcePing = true

	usage := &dto.Usage{}
	completedImages := 0
	sawCompletion, invalidStream := false, false
	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		// 尝试从事件里抽 usage——image_generation.completed 事件附带；
		// partial_image 事件没有 usage 字段，Unmarshal 不到就跳过。
		var ev struct {
			Type  string     `json:"type"`
			Usage *dto.Usage `json:"usage"`
		}
		if err := common.Unmarshal([]byte(data), &ev); err != nil {
			invalidStream = true
			return
		}
		if ev.Usage != nil && service.ValidUsage(ev.Usage) {
			usage = ev.Usage
		}
		switch ev.Type {
		case "image_generation.completed", "image_edit.completed":
			sawCompletion = true
			if hasImagePayload(data) {
				completedImages++
			}
		case "error", "upstream_error", "image_generation.failed", "image_edit.failed":
			invalidStream = true
		}

		// 透传：data 已经被 StreamScannerHandler 去掉 "data:" 前缀，这里
		// 用 StringData 写回时会自动加回去，恢复成完整 SSE 事件。
		if err := helper.StringData(c, data); err != nil {
			common.SysLog("error forwarding image stream data: " + err.Error())
			sr.Stop(err)
		}
	}, helper.WithFirstResponsePredicate(helper.HasImageStreamOutput))

	upstreamFinished := info.StreamStatus != nil &&
		(info.StreamStatus.EndReason == relaycommon.StreamEndReasonDone ||
			info.StreamStatus.EndReason == relaycommon.StreamEndReasonEOF)
	if sawCompletion && !invalidStream {
		info.ReconcileImageCount(completedImages, upstreamFinished &&
			!info.StreamStatus.ResponseFailed() && !info.StreamStatus.ClientCancelled() &&
			c.Request.Context().Err() == nil)
	}

	// 上游计费字段对齐（OpenAI image gen 用 input_tokens / output_tokens）。
	if usage.InputTokens > 0 {
		usage.PromptTokens += usage.InputTokens
	}
	if usage.OutputTokens > 0 {
		usage.CompletionTokens += usage.OutputTokens
	}
	fillOutputTokenDetailsFromImageUsage(usage)
	if usage.TotalTokens == 0 {
		usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	}
	// 兜底：上游没给 usage 时不让计费写 0
	if usage.TotalTokens == 0 {
		usage.TotalTokens = 1
	}
	if usage.PromptTokens == 0 {
		usage.PromptTokens = 1
	}

	// [DONE] 收尾，让 OpenAI 标准客户端 EventSource 知道流结束
	if upstreamFinished {
		helper.Done(c)
	}
	return usage, nil
}
