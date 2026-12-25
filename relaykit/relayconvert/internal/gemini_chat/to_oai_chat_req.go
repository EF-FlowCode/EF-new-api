package geminichat

import (
	"encoding/json"
	"fmt"
	"strings"

	"eflow.local/new-api/relaykit/dto"
	"eflow.local/new-api/relaykit/relayconvert/convmeta"
	"eflow.local/new-api/relaykit/relayconvert/internal/jsonutil"
	kitutil "eflow.local/new-api/relaykit/relayconvert/kitutil"
	"eflow.local/new-api/relaykit/relayconvert/reasoning"
)

func GeminiGenerateContentRequestToOpenAIChat(geminiRequest *dto.GeminiChatRequest, info convmeta.Meta) (*dto.GeneralOpenAIRequest, error) {
	modelName := ""
	isStream := false
	if info != nil {
		isStream = info.GetIsStream()
	}
	modelName = convmeta.UpstreamModelName(info)
	openaiRequest := &dto.GeneralOpenAIRequest{
		Model:  modelName,
		Stream: kitutil.GetPointer(isStream),
	}
	sourceModelName := modelName
	if info != nil && info.GetOriginModelName() != "" {
		sourceModelName = info.GetOriginModelName()
	}
	baseSourceModel := sourceModelName
	// Rewrite the native thinkingConfig into the dialect the addressed Gemini
	// model accepts before reading it (upstream 8a11b4305), so an unsupported
	// level or a budget on a level model is converted instead of rejected.
	// eflow normalizes a copy: the client's request is never rewritten here
	// (e827f34aa), only the converted OpenAI request reflects the mapping.
	intentSource := geminiRequest
	if baseSourceModel != "" && geminiRequest.GenerationConfig.ThinkingConfig != nil {
		thinkingConfig := *geminiRequest.GenerationConfig.ThinkingConfig
		generation := dto.GeminiChatGenerationConfig{ThinkingConfig: &thinkingConfig}
		if _, err := reasoning.NormalizeGeminiThinkingConfig(baseSourceModel, &generation); err != nil {
			return nil, reasoning.AsClientError(err)
		}
		intentSource = &dto.GeminiChatRequest{GenerationConfig: generation}
	}
	reasoningIntent, adjustments, err := reasoning.FromGemini(intentSource)
	if err != nil {
		return nil, reasoning.AsClientError(err)
	}
	convmeta.AddReasoningAdjustments(info, adjustments...)
	opts := convmeta.OptionsOf(info)
	preserveSuffix := opts.ShouldPreserveThinkingSuffix(sourceModelName)
	if !preserveSuffix {
		if suffix := reasoning.IntentFromState(convmeta.ReasoningStateOf(info)); !suffix.IsEmpty() {
			reasoningIntent, adjustments, err = reasoning.MergeExplicitAndSuffix(reasoningIntent, suffix, sourceModelName)
			if err != nil {
				return nil, reasoning.AsClientError(err)
			}
			convmeta.AddReasoningAdjustments(info, adjustments...)
		}
	}
	reasoningIntent = reasoning.ResolveGeminiDefault(baseSourceModel, reasoningIntent)
	effectiveEffort := reasoning.EffectiveEffort(reasoningIntent)
	if err := reasoning.ApplyToOpenAIChat(openaiRequest, reasoningIntent); err != nil {
		return nil, reasoning.AsClientError(err)
	}
	if effectiveEffort != "" && info != nil {
		info.SetReasoningEffort(string(effectiveEffort))
	}

	callHistory := newFunctionCallHistory(geminiRequest.Contents)
	var messages []dto.Message
	for _, content := range geminiRequest.Contents {
		message := dto.Message{
			Role: convertGeminiRoleToOpenAI(content.Role),
		}

		var mediaContents []dto.MediaContent
		var toolCalls []dto.ToolCallRequest
		for _, part := range content.Parts {
			if part.Text != "" {
				mediaContent := dto.MediaContent{
					Type: "text",
					Text: part.Text,
				}
				mediaContents = append(mediaContents, mediaContent)
			} else if part.InlineData != nil {
				mediaContent := dto.MediaContent{
					Type: "image_url",
					ImageUrl: &dto.MessageImageUrl{
						Url:      fmt.Sprintf("data:%s;base64,%s", part.InlineData.MimeType, part.InlineData.Data),
						Detail:   "auto",
						MimeType: part.InlineData.MimeType,
					},
				}
				mediaContents = append(mediaContents, mediaContent)
			} else if part.FileData != nil {
				mediaContent := dto.MediaContent{
					Type: "image_url",
					ImageUrl: &dto.MessageImageUrl{
						Url:      part.FileData.FileUri,
						Detail:   "auto",
						MimeType: part.FileData.MimeType,
					},
				}
				mediaContents = append(mediaContents, mediaContent)
			} else if part.FunctionCall != nil {
				if strings.TrimSpace(part.FunctionCall.FunctionName) == "" {
					callHistory.drop(part.FunctionCall)
					continue
				}
				toolCall := dto.ToolCallRequest{
					ID:   callHistory.add(part.FunctionCall),
					Type: "function",
					Function: dto.FunctionRequest{
						Name:      part.FunctionCall.FunctionName,
						Arguments: jsonutil.ToJSONString(part.FunctionCall.Arguments),
					},
				}
				toolCalls = append(toolCalls, toolCall)
			} else if part.FunctionResponse != nil {
				callID, dropped := callHistory.match(part.FunctionResponse)
				if dropped {
					continue
				}
				toolMessage := dto.Message{
					Role:       "tool",
					ToolCallId: callID,
				}
				toolMessage.SetStringContent(jsonutil.ToJSONString(part.FunctionResponse.Response))
				messages = append(messages, toolMessage)
			}
		}

		if len(toolCalls) > 0 {
			message.SetToolCalls(toolCalls)
		}
		if len(mediaContents) == 1 && mediaContents[0].Type == "text" {
			message.Content = mediaContents[0].Text
		} else if len(mediaContents) > 0 {
			message.SetMediaContent(mediaContents)
		}

		if len(message.ParseContent()) > 0 || len(message.ToolCalls) > 0 {
			messages = append(messages, message)
		}
	}

	openaiRequest.Messages = messages

	if geminiRequest.GenerationConfig.Temperature != nil {
		openaiRequest.Temperature = geminiRequest.GenerationConfig.Temperature
	}
	if geminiRequest.GenerationConfig.TopP != nil && *geminiRequest.GenerationConfig.TopP > 0 {
		openaiRequest.TopP = kitutil.GetPointer(*geminiRequest.GenerationConfig.TopP)
	}
	if geminiRequest.GenerationConfig.TopK != nil && *geminiRequest.GenerationConfig.TopK > 0 {
		openaiRequest.TopK = kitutil.GetPointer(int(*geminiRequest.GenerationConfig.TopK))
	}
	if geminiRequest.GenerationConfig.MaxOutputTokens != nil && *geminiRequest.GenerationConfig.MaxOutputTokens > 0 {
		openaiRequest.MaxTokens = kitutil.GetPointer(*geminiRequest.GenerationConfig.MaxOutputTokens)
	}
	if len(geminiRequest.GenerationConfig.StopSequences) > 0 {
		openaiRequest.Stop = geminiRequest.GenerationConfig.StopSequences[:min(len(geminiRequest.GenerationConfig.StopSequences), 4)]
	}
	if geminiRequest.GenerationConfig.CandidateCount != nil && *geminiRequest.GenerationConfig.CandidateCount > 0 {
		openaiRequest.N = kitutil.GetPointer(*geminiRequest.GenerationConfig.CandidateCount)
	}

	if len(geminiRequest.GetTools()) > 0 {
		var tools []dto.ToolCallRequest
		for _, declarations := range geminiRawFunctionDeclarations(geminiRequest.Tools) {
			// Decoded from the client's bytes, so parameters keep their
			// schema property order.
			var functionDeclarations []dto.FunctionRequest
			if err := kitutil.Unmarshal(declarations, &functionDeclarations); err != nil {
				kitutil.LogSystemError(fmt.Sprintf("failed to parse gemini function declarations: %v", err))
				continue
			}
			for _, function := range functionDeclarations {
				openAITool := dto.ToolCallRequest{
					Type: "function",
					Function: dto.FunctionRequest{
						Name:        function.Name,
						Description: function.Description,
						Parameters:  function.Parameters,
					},
				}
				tools = append(tools, openAITool)
			}
		}
		if len(tools) > 0 {
			openaiRequest.Tools = tools
		}
	}

	if geminiRequest.SystemInstructions != nil {
		systemMessage := dto.Message{
			Role:    "system",
			Content: extractTextFromGeminiParts(geminiRequest.SystemInstructions.Parts),
		}
		openaiRequest.Messages = append([]dto.Message{systemMessage}, openaiRequest.Messages...)
	}

	return openaiRequest, nil
}

type pendingFunctionCall struct {
	id   string
	name string
}

// functionCallHistory gives every call of a Gemini history a unique ID and
// pairs results with calls (参考上游 0ed497f06). The client's own IDs win. A
// result without a known ID takes the oldest unanswered call of the same name:
// parallel results may arrive in any order, and same-name calls carry no
// stronger identity than their order.
type functionCallHistory struct {
	reservedIDs map[string]bool
	resultIDs   map[string]bool
	pending     []pendingFunctionCall
	nextID      int
}

func newFunctionCallHistory(contents []dto.GeminiChatContent) *functionCallHistory {
	history := &functionCallHistory{reservedIDs: map[string]bool{}, resultIDs: map[string]bool{}}
	for _, content := range contents {
		for _, part := range content.Parts {
			if part.FunctionCall != nil && part.FunctionCall.ID != "" {
				history.reservedIDs[part.FunctionCall.ID] = true
			}
			if part.FunctionResponse != nil {
				if id := kitutil.JsonRawMessageToString(part.FunctionResponse.ID); id != "" {
					history.reservedIDs[id] = true
					history.resultIDs[id] = true
				}
			}
		}
	}
	return history
}

func (h *functionCallHistory) add(call *dto.FunctionCall) string {
	id := call.ID
	if id == "" {
		id = h.newID()
	}
	h.pending = append(h.pending, pendingFunctionCall{id: id, name: call.FunctionName})
	return id
}

// drop leaves a call without a name out of the converted request, which
// upstreams reject. eflow 修复前的流会把一个调用拆成多个，后面几个没有名字，客户端
// 已把它们存进历史；连同结果一起去掉，这些会话才能继续。
func (h *functionCallHistory) drop(call *dto.FunctionCall) {
	h.pending = append(h.pending, pendingFunctionCall{id: call.ID})
}

// match returns the ID of the call a result answers, or dropped when that call
// was left out and the result has to go with it.
func (h *functionCallHistory) match(response *dto.GeminiFunctionResponse) (callID string, dropped bool) {
	id := kitutil.JsonRawMessageToString(response.ID)
	if id != "" {
		for i, call := range h.pending {
			if call.id == id {
				return h.take(i)
			}
		}
	}
	// A dropped call has an empty name, so a result without a name takes one of
	// those first, and a named result only when no call has its name.
	for _, name := range []string{response.Name, ""} {
		for i, call := range h.pending {
			// A call another result names by ID is not up for grabs.
			if call.name == name && !h.resultIDs[call.id] {
				return h.take(i)
			}
		}
	}
	if response.Name == "" {
		for i, call := range h.pending {
			if !h.resultIDs[call.id] {
				return h.take(i)
			}
		}
	}
	if id != "" {
		return id, false
	}
	return h.newID(), false
}

func (h *functionCallHistory) take(i int) (callID string, dropped bool) {
	call := h.pending[i]
	h.pending = append(h.pending[:i], h.pending[i+1:]...)
	return call.id, call.name == ""
}

func (h *functionCallHistory) newID() string {
	for {
		h.nextID++
		if id := fmt.Sprintf("call_%d", h.nextID); !h.reservedIDs[id] {
			return id
		}
	}
}

func convertGeminiRoleToOpenAI(geminiRole string) string {
	switch geminiRole {
	case "user":
		return "user"
	case "model":
		return "assistant"
	case "function":
		return "function"
	default:
		return "user"
	}
}

func extractTextFromGeminiParts(parts []dto.GeminiPart) string {
	texts := make([]string, 0)
	for _, part := range parts {
		if part.Text != "" {
			texts = append(texts, part.Text)
		}
	}
	return strings.Join(texts, "\n")
}

// geminiRawFunctionDeclarations returns each tool's functionDeclarations as
// the client wrote them, reading a tools array or a single tool object as
// GetTools does. dto.GeminiChatTool decodes them into maps, which would sort
// the schema properties when encoded again.
func geminiRawFunctionDeclarations(raw json.RawMessage) []json.RawMessage {
	type rawTool struct {
		FunctionDeclarations json.RawMessage `json:"functionDeclarations"`
	}
	var tools []rawTool
	switch kitutil.GetJsonType(raw) {
	case "array":
		if err := kitutil.Unmarshal(raw, &tools); err != nil {
			return nil
		}
	case "object":
		var tool rawTool
		if err := kitutil.Unmarshal(raw, &tool); err != nil {
			return nil
		}
		tools = []rawTool{tool}
	default:
		return nil
	}
	declarations := make([]json.RawMessage, 0, len(tools))
	for _, tool := range tools {
		if len(tool.FunctionDeclarations) == 0 || kitutil.GetJsonType(tool.FunctionDeclarations) == "null" {
			continue
		}
		declarations = append(declarations, tool.FunctionDeclarations)
	}
	return declarations
}
