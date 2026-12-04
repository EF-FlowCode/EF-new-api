package ollama

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"eflow.local/new-api/dto"
	"eflow.local/new-api/relay/channel"
	"eflow.local/new-api/relay/channel/openai"
	relaycommon "eflow.local/new-api/relay/common"
	relayconstant "eflow.local/new-api/relay/constant"
	"eflow.local/new-api/types"

	"github.com/gin-gonic/gin"
)

type Adaptor struct {
}

func (a *Adaptor) ConvertGeminiRequest(*gin.Context, *relaycommon.RelayInfo, *dto.GeminiChatRequest) (any, error) {
	return nil, errors.New("not implemented")
}

func (a *Adaptor) ConvertClaudeRequest(c *gin.Context, info *relaycommon.RelayInfo, request *dto.ClaudeRequest) (any, error) {
	openaiAdaptor := openai.Adaptor{}
	openaiRequest, err := openaiAdaptor.ConvertClaudeRequest(c, info, request)
	if err != nil {
		return nil, err
	}
	openaiRequest.(*dto.GeneralOpenAIRequest).StreamOptions = &dto.StreamOptions{
		IncludeUsage: true,
	}
	if useOpenAIChat(info) {
		// Claude -> OpenAI, sent as-is to the OpenAI-compatible chat endpoint.
		return openaiRequest, nil
	}
	// map to ollama chat request (Claude -> OpenAI -> Ollama chat)
	return openAIChatToOllamaChat(c, openaiRequest.(*dto.GeneralOpenAIRequest))
}

func isGenerateRequest(info *relaycommon.RelayInfo) bool {
	return strings.Contains(info.RequestURLPath, "/v1/completions") || info.RelayMode == relayconstant.RelayModeCompletions
}

// useOpenAIChat reports whether chat completions go to Ollama's
// OpenAI-compatible /v1/chat/completions instead of the native /api/chat.
// /api/generate always keeps the native protocol.
func useOpenAIChat(info *relaycommon.RelayInfo) bool {
	return info.ChannelOtherSettings.OllamaOpenAIChat && !isGenerateRequest(info)
}

func (a *Adaptor) ConvertAudioRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.AudioRequest) (io.Reader, error) {
	return nil, errors.New("not implemented")
}

func (a *Adaptor) ConvertImageRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.ImageRequest) (any, error) {
	return nil, errors.New("not implemented")
}

func (a *Adaptor) Init(info *relaycommon.RelayInfo) {
	// OpenAI-compatible chat responses are handled by the OpenAI adaptor, which
	// relies on the thinking-to-content state initialized here.
	(&openai.Adaptor{}).Init(info)
}

func (a *Adaptor) GetRequestURL(info *relaycommon.RelayInfo) (string, error) {
	if info.RelayMode == relayconstant.RelayModeEmbeddings {
		return info.ChannelBaseUrl + "/api/embed", nil
	}
	if info.RelayMode == relayconstant.RelayModeResponses {
		return info.ChannelBaseUrl + "/v1/responses", nil
	}
	if info.RelayMode == relayconstant.RelayModeResponsesCompact {
		return "", errors.New("responses compact is not supported by Ollama")
	}
	if isGenerateRequest(info) {
		return info.ChannelBaseUrl + "/api/generate", nil
	}
	if useOpenAIChat(info) {
		return info.ChannelBaseUrl + "/v1/chat/completions", nil
	}
	return info.ChannelBaseUrl + "/api/chat", nil
}

func (a *Adaptor) SetupRequestHeader(c *gin.Context, req *http.Header, info *relaycommon.RelayInfo) error {
	channel.SetupApiRequestHeader(info, c, req)
	req.Set("Authorization", "Bearer "+info.ApiKey)
	return nil
}

func (a *Adaptor) ConvertOpenAIRequest(c *gin.Context, info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) (any, error) {
	if request == nil {
		return nil, errors.New("request is nil")
	}
	// decide generate or chat
	if isGenerateRequest(info) {
		return openAIToGenerate(c, request)
	}
	if useOpenAIChat(info) {
		return (&openai.Adaptor{}).ConvertOpenAIRequest(c, info, request)
	}
	return openAIChatToOllamaChat(c, request)
}

func (a *Adaptor) ConvertRerankRequest(c *gin.Context, relayMode int, request dto.RerankRequest) (any, error) {
	return nil, nil
}

func (a *Adaptor) ConvertEmbeddingRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.EmbeddingRequest) (any, error) {
	return requestOpenAI2Embeddings(request), nil
}

func (a *Adaptor) ConvertOpenAIResponsesRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.OpenAIResponsesRequest) (any, error) {
	adaptor := openai.Adaptor{}
	return adaptor.ConvertOpenAIResponsesRequest(c, info, request)
}

func (a *Adaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (any, error) {
	return channel.DoApiRequest(a, c, info, requestBody)
}

func (a *Adaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (usage any, err *types.NewAPIError) {
	switch info.RelayMode {
	case relayconstant.RelayModeEmbeddings:
		return ollamaEmbeddingHandler(c, info, resp)
	case relayconstant.RelayModeResponses:
		adaptor := openai.Adaptor{}
		return adaptor.DoResponse(c, resp, info)
	default:
		if useOpenAIChat(info) {
			adaptor := openai.Adaptor{}
			return adaptor.DoResponse(c, resp, info)
		}
		if info.IsStream {
			return ollamaStreamHandler(c, info, resp)
		}
		return ollamaChatHandler(c, info, resp)
	}
}

func (a *Adaptor) GetModelList() []string {
	return ModelList
}

func (a *Adaptor) GetChannelName() string {
	return ChannelName
}
