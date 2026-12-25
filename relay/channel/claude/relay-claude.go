package claude

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/logger"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/relay/helper"
	relaydto "eflow.local/new-api/relaykit/dto"
	"eflow.local/new-api/service"
	"eflow.local/new-api/setting/model_setting"
	"eflow.local/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func maybeMarkClaudeRefusal(c *gin.Context, stopReason string) {
	if c == nil {
		return
	}
	if strings.EqualFold(stopReason, "refusal") {
		common.SetContextKey(c, constant.ContextKeyAdminRejectReason, "claude_stop_reason=refusal")
	}
}

// MarkClaudeRefusal records a refusal stop reason the way the Claude handlers
// do, for bridges that render Claude responses in another protocol.
func MarkClaudeRefusal(c *gin.Context, stopReason string) {
	maybeMarkClaudeRefusal(c, stopReason)
}

// ApplyClaudeResponseUsage copies a non-stream Claude response's usage into
// usage with Anthropic semantics (input tokens exclude cache reads and writes).
func ApplyClaudeResponseUsage(usage *dto.Usage, claudeUsage *dto.ClaudeUsage) {
	if usage == nil || claudeUsage == nil {
		return
	}
	usage.PromptTokens = claudeUsage.InputTokens
	usage.CompletionTokens = claudeUsage.OutputTokens
	usage.TotalTokens = claudeUsage.InputTokens + claudeUsage.OutputTokens
	usage.UsageSemantic = "anthropic"
	usage.PromptTokensDetails.CachedTokens = claudeUsage.CacheReadInputTokens
	usage.PromptTokensDetails.CachedCreationTokens = claudeUsage.CacheCreationInputTokens
	usage.ClaudeCacheCreation5mTokens = claudeUsage.GetCacheCreation5mTokens()
	usage.ClaudeCacheCreation1hTokens = claudeUsage.GetCacheCreation1hTokens()
	usage.CompletionTokenDetails.ReasoningTokens = claudeUsage.GetThinkingTokens()
}

// OpenAIStyleUsageFromClaudeUsage returns usage whose input tokens include
// cache reads and writes, as OpenAI-protocol clients expect.
func OpenAIStyleUsageFromClaudeUsage(usage *dto.Usage) dto.Usage {
	return buildOpenAIStyleUsageFromClaudeUsage(usage)
}

type ClaudeResponseInfo struct {
	ResponseId   string
	Created      int64
	Model        string
	ResponseText strings.Builder
	Usage        *dto.Usage
	Done         bool
	// GotUpstreamEvent 表示上游已交付至少一个有效事件（message_start / content_block_* / message_delta）；
	// 为 false 时说明上游一个 token 都没给，不应再用本地估算补 usage。
	GotUpstreamEvent bool
	terminal         *relaycommon.StreamTerminal
}

func cacheCreationTokensForOpenAIUsage(usage *dto.Usage) int {
	if usage == nil {
		return 0
	}
	// eflow: the reported total is authoritative; a split above it is clamped
	// (see NormalizeCacheCreationSplit), so only a missing total falls back to
	// the split sum.
	if usage.PromptTokensDetails.CachedCreationTokens > 0 {
		return usage.PromptTokensDetails.CachedCreationTokens
	}
	return usage.ClaudeCacheCreation5mTokens + usage.ClaudeCacheCreation1hTokens
}

func buildOpenAIStyleUsageFromClaudeUsage(usage *dto.Usage) dto.Usage {
	if usage == nil {
		return dto.Usage{}
	}
	clone := *usage
	clone.ClaudeCacheCreation5mTokens, clone.ClaudeCacheCreation1hTokens = service.NormalizeCacheCreationSplit(
		usage.PromptTokensDetails.CachedCreationTokens,
		usage.ClaudeCacheCreation5mTokens,
		usage.ClaudeCacheCreation1hTokens,
	)
	cacheCreationTokens := cacheCreationTokensForOpenAIUsage(usage)
	totalInputTokens := usage.PromptTokens + usage.PromptTokensDetails.CachedTokens + cacheCreationTokens
	clone.PromptTokens = totalInputTokens
	clone.InputTokens = totalInputTokens
	clone.TotalTokens = totalInputTokens + usage.CompletionTokens
	clone.UsageSemantic = "openai"
	clone.UsageSource = "anthropic"
	return clone
}

func buildMessageDeltaPatchUsage(claudeResponse *dto.ClaudeResponse, claudeInfo *ClaudeResponseInfo) *dto.ClaudeUsage {
	usage := &dto.ClaudeUsage{}
	if claudeResponse != nil && claudeResponse.Usage != nil {
		*usage = *claudeResponse.Usage
	}

	if claudeInfo == nil || claudeInfo.Usage == nil {
		return usage
	}

	if usage.InputTokens == 0 && claudeInfo.Usage.PromptTokens > 0 {
		usage.InputTokens = claudeInfo.Usage.PromptTokens
	}
	if usage.CacheReadInputTokens == 0 && claudeInfo.Usage.PromptTokensDetails.CachedTokens > 0 {
		usage.CacheReadInputTokens = claudeInfo.Usage.PromptTokensDetails.CachedTokens
	}
	if usage.CacheCreationInputTokens == 0 && claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens > 0 {
		usage.CacheCreationInputTokens = claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens
	}
	cacheCreation5m := 0
	cacheCreation1h := 0
	if usage.CacheCreation != nil {
		cacheCreation5m = usage.CacheCreation.Ephemeral5mInputTokens
		cacheCreation1h = usage.CacheCreation.Ephemeral1hInputTokens
	} else {
		cacheCreation5m = claudeInfo.Usage.ClaudeCacheCreation5mTokens
		cacheCreation1h = claudeInfo.Usage.ClaudeCacheCreation1hTokens
	}
	cacheCreation5m, cacheCreation1h = service.NormalizeCacheCreationSplit(
		usage.CacheCreationInputTokens,
		cacheCreation5m,
		cacheCreation1h,
	)
	if usage.CacheCreation == nil && (cacheCreation5m > 0 || cacheCreation1h > 0) {
		usage.CacheCreation = &dto.ClaudeCacheCreationUsage{}
	}
	if usage.CacheCreation != nil {
		usage.CacheCreation.Ephemeral5mInputTokens = cacheCreation5m
		usage.CacheCreation.Ephemeral1hInputTokens = cacheCreation1h
	}
	return usage
}

func shouldSkipClaudeMessageDeltaUsagePatch(info *relaycommon.RelayInfo) bool {
	if model_setting.GetGlobalSettings().PassThroughRequestEnabled {
		return true
	}
	if info == nil {
		return false
	}
	return info.ChannelSetting.PassThroughBodyEnabled
}

func patchClaudeMessageDeltaUsageData(data string, usage *dto.ClaudeUsage) string {
	if data == "" || usage == nil {
		return data
	}

	data = setMessageDeltaUsageInt(data, "usage.input_tokens", usage.InputTokens)
	data = setMessageDeltaUsageInt(data, "usage.cache_read_input_tokens", usage.CacheReadInputTokens)
	data = setMessageDeltaUsageInt(data, "usage.cache_creation_input_tokens", usage.CacheCreationInputTokens)

	if usage.CacheCreation != nil {
		data = setMessageDeltaUsageInt(data, "usage.cache_creation.ephemeral_5m_input_tokens", usage.CacheCreation.Ephemeral5mInputTokens)
		data = setMessageDeltaUsageInt(data, "usage.cache_creation.ephemeral_1h_input_tokens", usage.CacheCreation.Ephemeral1hInputTokens)
	}

	return data
}

func setMessageDeltaUsageInt(data string, path string, localValue int) string {
	if localValue <= 0 {
		return data
	}

	upstreamValue := gjson.Get(data, path)
	if upstreamValue.Exists() && upstreamValue.Int() > 0 {
		return data
	}

	patchedData, err := sjson.Set(data, path, localValue)
	if err != nil {
		return data
	}
	return patchedData
}

func FormatClaudeResponseInfo(claudeResponse *dto.ClaudeResponse, oaiResponse *dto.ChatCompletionsStreamResponse, claudeInfo *ClaudeResponseInfo) bool {
	if claudeInfo == nil {
		return false
	}
	if claudeInfo.Usage == nil {
		claudeInfo.Usage = &dto.Usage{}
	}
	if claudeResponse.Type == "message_start" {
		if claudeResponse.Message != nil {
			claudeInfo.ResponseId = claudeResponse.Message.Id
			claudeInfo.Model = claudeResponse.Message.Model
		}

		// message_start, 获取usage
		if claudeResponse.Message != nil && claudeResponse.Message.Usage != nil {
			claudeInfo.Usage.PromptTokens = claudeResponse.Message.Usage.InputTokens
			claudeInfo.Usage.UsageSemantic = "anthropic"
			claudeInfo.Usage.PromptTokensDetails.CachedTokens = claudeResponse.Message.Usage.CacheReadInputTokens
			claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens = claudeResponse.Message.Usage.CacheCreationInputTokens
			claudeInfo.Usage.ClaudeCacheCreation5mTokens = claudeResponse.Message.Usage.GetCacheCreation5mTokens()
			claudeInfo.Usage.ClaudeCacheCreation1hTokens = claudeResponse.Message.Usage.GetCacheCreation1hTokens()
			claudeInfo.Usage.CompletionTokens = claudeResponse.Message.Usage.OutputTokens
			claudeInfo.Usage.CompletionTokenDetails.ReasoningTokens = claudeResponse.Message.Usage.GetThinkingTokens()
		}
	} else if claudeResponse.Type == "content_block_delta" {
		if claudeResponse.Delta != nil {
			if claudeResponse.Delta.Text != nil {
				claudeInfo.ResponseText.WriteString(*claudeResponse.Delta.Text)
			}
			if claudeResponse.Delta.Thinking != nil {
				claudeInfo.ResponseText.WriteString(*claudeResponse.Delta.Thinking)
			}
			if claudeResponse.Delta.PartialJson != nil {
				claudeInfo.ResponseText.WriteString(*claudeResponse.Delta.PartialJson)
			}
		}
	} else if claudeResponse.Type == "message_delta" {
		// 最终的usage获取
		if claudeResponse.Usage != nil {
			claudeInfo.Usage.UsageSemantic = "anthropic"
			if claudeResponse.Usage.InputTokens > 0 {
				// 不叠加，只取最新的
				claudeInfo.Usage.PromptTokens = claudeResponse.Usage.InputTokens
			}
			if claudeResponse.Usage.CacheReadInputTokens > 0 {
				claudeInfo.Usage.PromptTokensDetails.CachedTokens = claudeResponse.Usage.CacheReadInputTokens
			}
			if claudeResponse.Usage.CacheCreationInputTokens > 0 {
				claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens = claudeResponse.Usage.CacheCreationInputTokens
			}
			// eflow: the 5m/1h split is replaced as a unit. Merging field by
			// field kept message_start's 5m next to message_delta's 1h when an
			// upstream relabelled the same writes, billing them twice.
			if cacheCreation5m, cacheCreation1h := claudeResponse.Usage.GetCacheCreation5mTokens(), claudeResponse.Usage.GetCacheCreation1hTokens(); cacheCreation5m > 0 || cacheCreation1h > 0 {
				claudeInfo.Usage.ClaudeCacheCreation5mTokens = cacheCreation5m
				claudeInfo.Usage.ClaudeCacheCreation1hTokens = cacheCreation1h
			}
			if claudeResponse.Usage.OutputTokens > 0 {
				claudeInfo.Usage.CompletionTokens = claudeResponse.Usage.OutputTokens
			}
			// message_delta usage is cumulative: a reported breakdown (even 0)
			// replaces the earlier count; an absent one keeps it.
			if claudeResponse.Usage.OutputTokensDetails != nil {
				claudeInfo.Usage.CompletionTokenDetails.ReasoningTokens = min(
					max(claudeResponse.Usage.OutputTokensDetails.ThinkingTokens, 0),
					max(claudeInfo.Usage.CompletionTokens, 0),
				)
			}
			claudeInfo.Usage.TotalTokens = claudeInfo.Usage.PromptTokens + claudeInfo.Usage.CompletionTokens
		}

		// 判断是否完整
		claudeInfo.Done = true
	} else if claudeResponse.Type == "content_block_start" {
	} else {
		return false
	}
	claudeInfo.GotUpstreamEvent = true
	if oaiResponse != nil {
		oaiResponse.Id = claudeInfo.ResponseId
		oaiResponse.Created = claudeInfo.Created
		oaiResponse.Model = claudeInfo.Model
	}
	return true
}

func HandleStreamResponseData(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo, responseStream *service.RelayResponseStream, data string) *types.NewAPIError {
	var claudeResponse dto.ClaudeResponse
	err := common.UnmarshalJsonStr(data, &claudeResponse)
	if err != nil {
		common.SysLog("error unmarshalling stream response: " + err.Error())
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if claudeInfo.terminal != nil {
		observeClaudeEvent(claudeInfo.terminal, &claudeResponse, data)
	}
	if claudeError := claudeResponse.GetClaudeError(); claudeError != nil && claudeError.Type != "" {
		return types.WithClaudeError(*claudeError, http.StatusInternalServerError)
	}
	if claudeResponse.Type == "message_start" && claudeResponse.Message != nil {
		info.ObserveResponseModel(claudeResponse.Message.Model)
	}
	if claudeResponse.StopReason != "" {
		maybeMarkClaudeRefusal(c, claudeResponse.StopReason)
	}
	if claudeResponse.Delta != nil && claudeResponse.Delta.StopReason != nil {
		maybeMarkClaudeRefusal(c, *claudeResponse.Delta.StopReason)
	}
	// message_delta carries the cumulative server tool usage; overwrite rather
	// than add so the final value is billed once (non-stream sets the same key).
	if claudeResponse.Type == "message_delta" && claudeResponse.Usage != nil &&
		claudeResponse.Usage.ServerToolUse != nil && claudeResponse.Usage.ServerToolUse.WebSearchRequests > 0 {
		c.Set("claude_web_search_requests", claudeResponse.Usage.ServerToolUse.WebSearchRequests)
	}
	if info.RelayFormat == types.RelayFormatClaude {
		if claudeResponse.Type != "content_block_delta" {
			FormatClaudeResponseInfo(&claudeResponse, nil, claudeInfo)
		}

		if claudeResponse.Type == "message_start" {
			// message_start, 获取usage
			if claudeResponse.Message != nil {
				info.UpstreamModelName = claudeResponse.Message.Model
			}
		} else if claudeResponse.Type == "message_delta" {
			// 确保 message_delta 的 usage 包含完整的 input_tokens 和 cache 相关字段
			// 解决 AWS Bedrock 等上游返回的 message_delta 缺少这些字段的问题
			if !shouldSkipClaudeMessageDeltaUsagePatch(info) {
				data = patchClaudeMessageDeltaUsageData(data, buildMessageDeltaPatchUsage(&claudeResponse, claudeInfo))
			}
		}
		if err := helper.ClaudeChunkData(c, claudeResponse, data); err != nil {
			return types.NewError(err, types.ErrorCodeBadResponse, types.ErrOptionWithSkipRetry())
		}
		if claudeResponse.Type == "content_block_delta" && !relaycommon.UsageGraceActive(c) {
			FormatClaudeResponseInfo(&claudeResponse, nil, claudeInfo)
		}
	} else if info.RelayFormat == types.RelayFormatOpenAI {
		responses, convErr := service.ConvertRelayStreamChunk[relaydto.ClaudeResponse, dto.ChatCompletionsStreamResponse](c, info, responseStream, &claudeResponse)
		if convErr != nil {
			return types.NewError(convErr, types.ErrorCodeBadResponseBody)
		}
		if claudeResponse.Type != "content_block_delta" && !FormatClaudeResponseInfo(&claudeResponse, nil, claudeInfo) {
			return nil
		}
		for _, response := range responses {
			response.Id = claudeInfo.ResponseId
			response.Created = claudeInfo.Created
			response.Model = claudeInfo.Model
			if err = helper.ObjectData(c, response); err != nil {
				return types.NewError(err, types.ErrorCodeBadResponse, types.ErrOptionWithSkipRetry())
			}
		}
		if claudeResponse.Type == "content_block_delta" && len(responses) > 0 && !relaycommon.UsageGraceActive(c) {
			FormatClaudeResponseInfo(&claudeResponse, nil, claudeInfo)
		}
	}
	return nil
}

// claudeStreamUsageMissing 判断流式结束时哪些 usage 是上游没给、需要本地估算的。
// Claude 的 input_tokens 不含缓存读写，全缓存命中时它就是 0，只有连同缓存读写都为 0
// 才算输入缺失；输出为 0 只有在确实流出了内容时才算缺失，在任何输出前拒答
// （如 refusal）保留上游的 0，不打本地计数标记。
func claudeStreamUsageMissing(claudeInfo *ClaudeResponseInfo) (missingInput, missingOutput bool) {
	missingInput = buildOpenAIStyleUsageFromClaudeUsage(claudeInfo.Usage).PromptTokens == 0
	missingOutput = claudeInfo.Usage.CompletionTokens == 0 && claudeInfo.ResponseText.Len() > 0
	return missingInput, missingOutput
}

func HandleStreamFinalResponse(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo) {
	completeClaudeStreamUsage(c, info, claudeInfo)

	if info.RelayFormat == types.RelayFormatClaude {
		//
	} else if info.RelayFormat == types.RelayFormatOpenAI {
		if info.ShouldIncludeUsage {
			openAIUsage := buildOpenAIStyleUsageFromClaudeUsage(claudeInfo.Usage)
			response := helper.GenerateFinalUsageResponse(claudeInfo.ResponseId, claudeInfo.Created, info.UpstreamModelName, openAIUsage)
			err := helper.ObjectData(c, response)
			if err != nil {
				common.SysLog("send final response failed: " + err.Error())
			}
		}
		helper.Done(c)
	}
}

// SettleStreamErrorAfterOutput handles an error that stops a Claude stream
// (an upstream error event, an unparsable or unconvertible event). Before any
// content reached the client the error goes back to the relay, which retries
// or reports it and refunds, as before. Once content was delivered the stream
// cannot be replaced: the client gets the error event on this stream and the
// delivered part is settled — upstream usage when reported, otherwise
// estimated from the delivered content — instead of refunding everything,
// the same as other streams interrupted after output (service/stream_abort.go).
// eflow 按站长决定移植上游 080997bf2 的计费部分；重试部分 eflow 已等价。
func SettleStreamErrorAfterOutput(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo, outputDelivered bool, streamErr *types.NewAPIError) (*dto.Usage, *types.NewAPIError) {
	if streamErr == nil {
		return claudeInfo.Usage, nil
	}
	if delivered, tracked := info.StreamStatus.Delivery(); tracked {
		outputDelivered = delivered
	}
	if !outputDelivered || !info.ClientReceivedOutput(c) {
		return nil, streamErr
	}
	logger.LogWarn(c, "claude stream failed after output, settling delivered part: "+common.LocalLogPreview(streamErr.Error()))
	streamErr.SetMessage(common.MessageWithRequestId(streamErr.Error(), c.GetString(common.RequestIdKey)))
	helper.StreamErrorData(c, info.RelayFormat, streamErr)
	completeClaudeStreamUsage(c, info, claudeInfo)
	return claudeInfo.Usage, nil
}

// completeClaudeStreamUsage fills the usage a stream left unreported from the
// streamed content, keeping the billing anomaly marks.
func completeClaudeStreamUsage(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo) {
	if !claudeInfo.GotUpstreamEvent {
		// 上游没交付任何事件（首字前客户端断开 / 上游无响应）：不按本地估算收费，
		// 返回零 usage，由结算层按 0 结算并退回预扣。本地估算对含 base64 的
		// tool_result 会严重虚高，且无法区分缓存命中。
		claudeInfo.Usage = &dto.Usage{}
		common.SetContextKey(c, constant.ContextKeyBillingAnomaly, constant.BillingAnomalyNoUpstreamUsage)
	} else if missingInputUsage, missingOutputUsage := claudeStreamUsageMissing(claudeInfo); missingInputUsage || missingOutputUsage || !claudeInfo.Done {
		if common.DebugEnabled {
			common.SysLog("claude response usage is not complete, maybe upstream error")
		}
		// 只补缺失字段，不整份覆盖——保留 message_start 已拿到的 cache 字段
		fallback := service.ResponseText2Usage(c, claudeInfo.ResponseText.String(), info.UpstreamModelName, info.GetEstimatePromptTokens())
		anomaly := constant.BillingAnomalyOutputEstimated
		if missingOutputUsage ||
			(!claudeInfo.Done && fallback.CompletionTokens > claudeInfo.Usage.CompletionTokens) {
			claudeInfo.Usage.CompletionTokens = fallback.CompletionTokens
		}
		if missingInputUsage {
			claudeInfo.Usage.PromptTokens = fallback.PromptTokens
			anomaly = constant.BillingAnomalyInputEstimated
		}
		claudeInfo.Usage.TotalTokens = claudeInfo.Usage.PromptTokens + claudeInfo.Usage.CompletionTokens
		common.SetContextKey(c, constant.ContextKeyBillingAnomaly, anomaly)
	}
	if claudeInfo.Usage != nil {
		claudeInfo.Usage.UsageSemantic = "anthropic"
	}
}

func ClaudeStreamHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (*dto.Usage, *types.NewAPIError) {
	claudeInfo := &ClaudeResponseInfo{
		ResponseId:   helper.GetResponseID(c),
		Created:      common.GetTimestamp(),
		Model:        info.UpstreamModelName,
		ResponseText: strings.Builder{},
		Usage:        &dto.Usage{},
	}
	if info.RelayFormat == types.RelayFormatClaude || (info.ChannelMeta != nil && info.ChannelSetting.StrictStreamTerminal) {
		claudeInfo.terminal = &relaycommon.StreamTerminal{}
	}
	var responseStream *service.RelayResponseStream
	if info.RelayFormat == types.RelayFormatOpenAI {
		var streamErr error
		responseStream, streamErr = service.NewRelayResponseStream(info, types.RelayFormatClaude, types.RelayFormatOpenAI, service.RelayResponseStreamOptions{
			ID:      claudeInfo.ResponseId,
			Model:   claudeInfo.Model,
			Created: claudeInfo.Created,
		})
		if streamErr != nil {
			return nil, types.NewError(streamErr, types.ErrorCodeBadResponseBody)
		}
	}
	var err *types.NewAPIError
	outputDelivered := false
	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		err = HandleStreamResponseData(c, info, claudeInfo, responseStream, data)
		if err != nil {
			sr.Stop(err)
			return
		}
		if !outputDelivered && HasClaudeStreamOutput(data) {
			outputDelivered = true
		}
	}, helper.WithFirstResponsePredicate(HasClaudeStreamOutput))
	if claudeInfo.terminal != nil {
		info.StreamStatus.RequireTerminal(*claudeInfo.terminal)
	}
	if err == nil && info.ChannelMeta != nil && info.ChannelSetting.StrictStreamTerminal && info.StreamStatus.MissingTerminal() {
		err = types.NewErrorWithStatusCode(fmt.Errorf("Claude stream ended without message_stop"), types.ErrorCodeBadResponse, http.StatusBadGateway)
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonHandlerStop, err)
		info.StreamStatus.RecordError(err.Error())
	}
	if err != nil {
		return SettleStreamErrorAfterOutput(c, info, claudeInfo, outputDelivered, err)
	}
	// 连接已断，勿由转换器补写正常结束帧。调用方负责返回可重试错误或发送流式错误。
	if info.StreamStatus.IsServerSideError() {
		completeClaudeStreamUsage(c, info, claudeInfo)
		return claudeInfo.Usage, nil
	}
	if responseStream != nil {
		finalResponses, streamErr := service.FinalizeRelayResponseStream[dto.ChatCompletionsStreamResponse](c, info, responseStream)
		if streamErr != nil {
			return nil, types.NewError(streamErr, types.ErrorCodeBadResponseBody)
		}
		for _, response := range finalResponses {
			response.Id = claudeInfo.ResponseId
			response.Created = claudeInfo.Created
			response.Model = claudeInfo.Model
			if streamErr = helper.ObjectData(c, response); streamErr != nil {
				return nil, types.NewError(streamErr, types.ErrorCodeBadResponse)
			}
		}
	}

	HandleStreamFinalResponse(c, info, claudeInfo)
	return claudeInfo.Usage, nil
}

func HandleClaudeResponseData(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo, httpResp *http.Response, data []byte) *types.NewAPIError {
	var claudeResponse dto.ClaudeResponse
	err := common.Unmarshal(data, &claudeResponse)
	if err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if claudeError := claudeResponse.GetClaudeError(); claudeError != nil && claudeError.Type != "" {
		return types.WithClaudeError(*claudeError, http.StatusInternalServerError)
	}
	info.ObserveResponseModel(claudeResponse.Model)
	maybeMarkClaudeRefusal(c, claudeResponse.StopReason)
	if claudeInfo.Usage == nil {
		claudeInfo.Usage = &dto.Usage{}
	}
	if claudeResponse.Usage != nil {
		ApplyClaudeResponseUsage(claudeInfo.Usage, claudeResponse.Usage)
	}
	var responseData []byte
	switch info.RelayFormat {
	case types.RelayFormatOpenAI:
		openaiResponse, convErr := service.ConvertClaudeResponseToOpenAI(c, info, &claudeResponse)
		if convErr != nil {
			return types.NewError(convErr, types.ErrorCodeBadResponseBody)
		}
		openaiResponse.Usage = buildOpenAIStyleUsageFromClaudeUsage(claudeInfo.Usage)
		responseData, err = json.Marshal(openaiResponse)
		if err != nil {
			return types.NewError(err, types.ErrorCodeBadResponseBody)
		}
	case types.RelayFormatClaude:
		responseData = data
	}

	if claudeResponse.Usage != nil && claudeResponse.Usage.ServerToolUse != nil && claudeResponse.Usage.ServerToolUse.WebSearchRequests > 0 {
		c.Set("claude_web_search_requests", claudeResponse.Usage.ServerToolUse.WebSearchRequests)
	}

	service.IOCopyBytesGracefully(c, httpResp, responseData)
	return nil
}

func ClaudeHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	claudeInfo := &ClaudeResponseInfo{
		ResponseId:   helper.GetResponseID(c),
		Created:      common.GetTimestamp(),
		Model:        info.UpstreamModelName,
		ResponseText: strings.Builder{},
		Usage:        &dto.Usage{},
	}
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	logger.LogDebug(c, "responseBody: %s", responseBody)
	handleErr := HandleClaudeResponseData(c, info, claudeInfo, resp, responseBody)
	if handleErr != nil {
		return nil, handleErr
	}
	return claudeInfo.Usage, nil
}
