package advancedcustom

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/relay/channel/claude"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/relay/helper"
	relaydto "eflow.local/new-api/relaykit/dto"
	"eflow.local/new-api/relaykit/relayconvert"
	"eflow.local/new-api/service"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
)

// The Responses -> Anthropic Messages route. The Claude adaptor only renders
// Claude or OpenAI Chat responses, so these bridges convert through the
// relaykit response registry, like the Responses -> Gemini route. Usage is
// gathered exactly as the Claude handlers gather it and returned with
// Anthropic semantics for billing; the client sees OpenAI-style usage whose
// input tokens include cache reads and writes.

func advancedCustomClaudeToResponsesHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (any, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(errors.New("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}
	defer service.CloseResponseBodyGracefully(resp)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}
	var claudeResponse dto.ClaudeResponse
	if err := common.Unmarshal(body, &claudeResponse); err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if claudeError := claudeResponse.GetClaudeError(); claudeError != nil && claudeError.Type != "" {
		return nil, types.WithClaudeError(*claudeError, http.StatusInternalServerError)
	}
	info.ObserveResponseModel(claudeResponse.Model)
	claude.MarkClaudeRefusal(c, claudeResponse.StopReason)
	usage := &dto.Usage{}
	claude.ApplyClaudeResponseUsage(usage, claudeResponse.Usage)
	if claudeResponse.Usage != nil && claudeResponse.Usage.ServerToolUse != nil && claudeResponse.Usage.ServerToolUse.WebSearchRequests > 0 {
		c.Set("claude_web_search_requests", claudeResponse.Usage.ServerToolUse.WebSearchRequests)
	}

	responsesResponse, err := service.ConvertClaudeResponseToOpenAIResponses(c, info, &claudeResponse)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if responsesResponse.ID == "" {
		responsesResponse.ID = helper.GetResponseID(c)
	}
	if responsesResponse.Model == "" {
		responsesResponse.Model = info.UpstreamModelName
	}
	openAIUsage := claude.OpenAIStyleUsageFromClaudeUsage(usage)
	responsesResponse.Usage = relayconvert.UsageFromChatUsage(&openAIUsage)

	responseBody, err := common.Marshal(responsesResponse)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
	}
	service.IOCopyBytesGracefully(c, resp, responseBody)
	return usage, nil
}

func advancedCustomClaudeToResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (any, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(errors.New("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}
	defer service.CloseResponseBodyGracefully(resp)

	claudeInfo := &claude.ClaudeResponseInfo{
		ResponseId:   helper.GetResponseID(c),
		Created:      common.GetTimestamp(),
		Model:        info.UpstreamModelName,
		ResponseText: strings.Builder{},
		Usage:        &dto.Usage{},
	}
	responseStream, err := service.NewRelayResponseStream(info, types.RelayFormatClaude, types.RelayFormatOpenAIResponses, service.RelayResponseStreamOptions{
		ID:           claudeInfo.ResponseId,
		Model:        claudeInfo.Model,
		Created:      claudeInfo.Created,
		IncludeUsage: info.ShouldIncludeUsage,
	})
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	var streamErr *types.NewAPIError
	outputDelivered := false
	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		var claudeResponse dto.ClaudeResponse
		if err := common.UnmarshalJsonStr(data, &claudeResponse); err != nil {
			streamErr = types.NewError(fmt.Errorf("unmarshal Claude stream response: %w", err), types.ErrorCodeBadResponseBody)
			sr.Stop(streamErr)
			return
		}
		if claudeError := claudeResponse.GetClaudeError(); claudeError != nil && claudeError.Type != "" {
			streamErr = types.WithClaudeError(*claudeError, http.StatusInternalServerError)
			sr.Stop(streamErr)
			return
		}
		if claudeResponse.Type == "message_start" && claudeResponse.Message != nil {
			info.ObserveResponseModel(claudeResponse.Message.Model)
		}
		if claudeResponse.StopReason != "" {
			claude.MarkClaudeRefusal(c, claudeResponse.StopReason)
		}
		if claudeResponse.Delta != nil && claudeResponse.Delta.StopReason != nil {
			claude.MarkClaudeRefusal(c, *claudeResponse.Delta.StopReason)
		}
		// message_delta carries the cumulative server tool usage.
		if claudeResponse.Type == "message_delta" && claudeResponse.Usage != nil &&
			claudeResponse.Usage.ServerToolUse != nil && claudeResponse.Usage.ServerToolUse.WebSearchRequests > 0 {
			c.Set("claude_web_search_requests", claudeResponse.Usage.ServerToolUse.WebSearchRequests)
		}

		responses, err := service.ConvertRelayStreamChunk[relaydto.ClaudeResponse, dto.ResponsesStreamResponse](c, info, responseStream, &claudeResponse)
		if err != nil {
			streamErr = types.NewError(err, types.ErrorCodeBadResponseBody)
			sr.Stop(streamErr)
			return
		}
		if claudeResponse.Type != "content_block_delta" {
			claude.FormatClaudeResponseInfo(&claudeResponse, nil, claudeInfo)
		}
		if err := writeResponsesStreamEvents(c, responses); err != nil {
			streamErr = types.NewError(err, types.ErrorCodeBadResponse)
			sr.Stop(streamErr)
			return
		}
		if claudeResponse.Type == "content_block_delta" && len(responses) > 0 && !relaycommon.UsageGraceActive(c) {
			claude.FormatClaudeResponseInfo(&claudeResponse, nil, claudeInfo)
		}
		if !outputDelivered && claude.HasClaudeStreamOutput(data) {
			outputDelivered = true
		}
	}, helper.WithFirstResponsePredicate(claude.HasClaudeStreamOutput))
	if streamErr != nil {
		// Same as native Claude streams: before any content reached the
		// client the error goes back for retry and refund; after content was
		// delivered the client gets the error event and the delivered part is
		// settled (group monitoring counts it as interrupted after output).
		usage, apiErr := claude.SettleStreamErrorAfterOutput(c, info, claudeInfo, outputDelivered, streamErr)
		if apiErr != nil {
			return nil, apiErr
		}
		return usage, nil
	}

	// Fills in usage the upstream did not report, exactly as for Claude
	// clients; it writes nothing for a Responses client.
	claude.HandleStreamFinalResponse(c, info, claudeInfo)
	if info.StreamStatus.IsServerSideError() {
		return claudeInfo.Usage, nil
	}
	openAIUsage := claude.OpenAIStyleUsageFromClaudeUsage(claudeInfo.Usage)
	if err := service.SetRelayResponseStreamUsage(responseStream, &openAIUsage); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	finalResponses, err := service.FinalizeRelayResponseStream[dto.ResponsesStreamResponse](c, info, responseStream)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if err := writeResponsesStreamEvents(c, finalResponses); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}
	helper.Done(c)
	return claudeInfo.Usage, nil
}

func writeResponsesStreamEvents(c *gin.Context, responses []*dto.ResponsesStreamResponse) error {
	for _, response := range responses {
		if response == nil {
			continue
		}
		responseData, err := common.Marshal(response)
		if err != nil {
			return err
		}
		if err := helper.ResponseChunkData(c, *response, string(responseData)); err != nil {
			return err
		}
	}
	return nil
}
