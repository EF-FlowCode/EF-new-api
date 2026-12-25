package oaichat

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"eflow.local/new-api/relaykit/dto"
	relaymedia "eflow.local/new-api/relaykit/relayconvert/internal/media"
	kitutil "eflow.local/new-api/relaykit/relayconvert/kitutil"
	"eflow.local/new-api/relaykit/relayconvert/reasoning"
	"github.com/samber/lo"
)

func normalizeChatImageURLToString(v any) any {
	switch vv := v.(type) {
	case string:
		return vv
	case map[string]any:
		if url := kitutil.Interface2String(vv["url"]); url != "" {
			return url
		}
		return v
	case dto.MessageImageUrl:
		if vv.Url != "" {
			return vv.Url
		}
		return v
	case *dto.MessageImageUrl:
		if vv != nil && vv.Url != "" {
			return vv.Url
		}
		return v
	default:
		return v
	}
}

func convertChatResponseFormatToResponsesText(reqFormat *dto.ResponseFormat) json.RawMessage {
	if reqFormat == nil || strings.TrimSpace(reqFormat.Type) == "" {
		return nil
	}

	format := map[string]any{
		"type": reqFormat.Type,
	}

	if reqFormat.Type == "json_schema" && len(reqFormat.JsonSchema) > 0 {
		// Members stay raw JSON: the model fills the schema properties in
		// their order, and a decoded map would sort them.
		var chatSchema map[string]json.RawMessage
		if err := kitutil.Unmarshal(reqFormat.JsonSchema, &chatSchema); err == nil {
			for key, value := range chatSchema {
				if key == "type" {
					continue
				}
				format[key] = value
			}

			var nested map[string]json.RawMessage
			if err := kitutil.Unmarshal(chatSchema["json_schema"], &nested); err == nil && nested != nil {
				for key, value := range nested {
					if _, exists := format[key]; !exists {
						format[key] = value
					}
				}
				delete(format, "json_schema")
			}
		} else {
			format["json_schema"] = reqFormat.JsonSchema
		}
	}

	textRaw, _ := kitutil.Marshal(map[string]any{
		"format": format,
	})
	return textRaw
}

func decodeCustomCall(raw json.RawMessage) (dto.CustomToolCallResponse, error) {
	var call dto.CustomToolCallResponse
	if err := kitutil.Unmarshal(raw, &call); err != nil {
		return call, fmt.Errorf("invalid custom tool call: %w", err)
	}
	call.Name = strings.TrimSpace(call.Name)
	if call.Name == "" {
		return call, errors.New("custom tool call is missing name")
	}
	return call, nil
}

func ChatCompletionsRequestToResponsesRequest(req *dto.GeneralOpenAIRequest) (*dto.OpenAIResponsesRequest, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if req.Model == "" {
		return nil, errors.New("model is required")
	}
	if lo.FromPtrOr(req.N, 1) > 1 {
		return nil, fmt.Errorf("n>1 is not supported in responses compatibility mode")
	}

	var instructionsParts []string
	inputItems := make([]map[string]any, 0, len(req.Messages))
	customCallIDs := make(map[string]bool)

	for _, msg := range req.Messages {
		role := strings.TrimSpace(msg.Role)
		if role == "" {
			continue
		}

		if role == "tool" || role == "function" {
			callID := strings.TrimSpace(msg.ToolCallId)

			var output any
			if msg.Content == nil {
				output = ""
			} else if msg.IsStringContent() {
				output = msg.StringContent()
			} else {
				if b, err := kitutil.Marshal(msg.Content); err == nil {
					output = string(b)
				} else {
					output = fmt.Sprintf("%v", msg.Content)
				}
			}

			if callID == "" {
				inputItems = append(inputItems, map[string]any{
					"role":    "user",
					"content": fmt.Sprintf("[tool_output_missing_call_id] %v", output),
				})
				continue
			}

			outputType := "function_call_output"
			if customCallIDs[callID] {
				outputType = "custom_tool_call_output"
			}
			inputItems = append(inputItems, map[string]any{
				"type":    outputType,
				"call_id": callID,
				"output":  output,
			})
			continue
		}

		// Prefer mapping system/developer messages into `instructions`.
		if role == "system" || role == "developer" {
			if msg.Content == nil {
				continue
			}
			if msg.IsStringContent() {
				if s := strings.TrimSpace(msg.StringContent()); s != "" {
					instructionsParts = append(instructionsParts, s)
				}
				continue
			}
			parts := msg.ParseContent()
			var sb strings.Builder
			for _, part := range parts {
				if part.Type == dto.ContentTypeText && strings.TrimSpace(part.Text) != "" {
					if sb.Len() > 0 {
						sb.WriteString("\n")
					}
					sb.WriteString(part.Text)
				}
			}
			if s := strings.TrimSpace(sb.String()); s != "" {
				instructionsParts = append(instructionsParts, s)
			}
			continue
		}

		item := map[string]any{"role": role}
		switch {
		case msg.Content == nil:
			item["content"] = ""
		case msg.IsStringContent():
			item["content"] = msg.StringContent()
		default:
			parts := msg.ParseContent()
			contentParts := make([]map[string]any, 0, len(parts))
			for _, part := range parts {
				switch part.Type {
				case dto.ContentTypeText:
					textType := "input_text"
					if role == "assistant" {
						textType = "output_text"
					}
					contentParts = append(contentParts, map[string]any{
						"type": textType,
						"text": part.Text,
					})
				case dto.ContentTypeImageURL:
					var sourceDetail string
					if img := part.GetImageMedia(); img != nil {
						sourceDetail = img.Detail
					}
					// Message parsing fills a missing detail with "high", so "high"
					// cannot be told apart from no hint. Keep the Responses default
					// for it rather than force high-resolution billing on every image.
					if strings.EqualFold(strings.TrimSpace(sourceDetail), "high") {
						sourceDetail = ""
					}
					contentParts = append(contentParts, map[string]any{
						"type":      "input_image",
						"image_url": normalizeChatImageURLToString(part.ImageUrl),
						"detail":    relaymedia.ResponsesImageDetail(sourceDetail),
					})
				case dto.ContentTypeInputAudio:
					contentParts = append(contentParts, map[string]any{
						"type":        "input_audio",
						"input_audio": part.InputAudio,
					})
				case dto.ContentTypeFile:
					// Responses takes the file fields on the input_file part itself.
					inputFile := map[string]any{"type": "input_file"}
					if file := part.GetFile(); file != nil {
						if file.FileName != "" {
							inputFile["filename"] = file.FileName
						}
						if file.FileData != "" {
							inputFile["file_data"] = file.FileData
						}
						if file.FileId != "" {
							inputFile["file_id"] = file.FileId
						}
					}
					contentParts = append(contentParts, inputFile)
				case dto.ContentTypeVideoUrl:
					contentParts = append(contentParts, map[string]any{
						"type":      "input_video",
						"video_url": part.VideoUrl,
					})
				default:
					contentParts = append(contentParts, map[string]any{
						"type": part.Type,
					})
				}
			}
			item["content"] = contentParts
		}
		inputItems = append(inputItems, item)
		if role != "assistant" {
			continue
		}
		for _, tc := range msg.ParseToolCalls() {
			callID := strings.TrimSpace(tc.ID)
			if callID == "" {
				continue
			}
			switch tc.Type {
			case "", "function":
				if name := strings.TrimSpace(tc.Function.Name); name != "" {
					inputItems = append(inputItems, map[string]any{"type": "function_call", "call_id": callID, "name": name, "arguments": tc.Function.Arguments})
				}
			case dto.CustomType:
				custom, err := decodeCustomCall(tc.Custom)
				if err != nil {
					return nil, err
				}
				customCallIDs[callID] = true
				inputItems = append(inputItems, map[string]any{"type": "custom_tool_call", "call_id": callID, "name": custom.Name, "input": custom.Input})
			}
		}
	}

	inputRaw, err := kitutil.Marshal(inputItems)
	if err != nil {
		return nil, err
	}

	var instructionsRaw json.RawMessage
	if len(instructionsParts) > 0 {
		instructions := strings.Join(instructionsParts, "\n\n")
		instructionsRaw, _ = kitutil.Marshal(instructions)
	}

	var toolsRaw json.RawMessage
	if req.Tools != nil {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, tool := range req.Tools {
			switch tool.Type {
			case dto.CustomType:
				var custom map[string]json.RawMessage
				if err := kitutil.Unmarshal(tool.Custom, &custom); err != nil {
					return nil, fmt.Errorf("invalid custom tool: %w", err)
				}
				var name string
				if kitutil.Unmarshal(custom["name"], &name) != nil || strings.TrimSpace(name) == "" {
					return nil, errors.New("custom tool is missing name")
				}
				m := map[string]any{"type": dto.CustomType}
				for key, value := range custom {
					if key != "type" {
						m[key] = value
					}
				}
				tools = append(tools, m)
			case "function":
				tools = append(tools, map[string]any{
					"type":        "function",
					"name":        tool.Function.Name,
					"description": tool.Function.Description,
					"parameters":  tool.Function.Parameters,
				})
			default:
				// Best-effort: keep original tool shape for unknown types.
				var m map[string]any
				if b, err := kitutil.Marshal(tool); err == nil {
					_ = kitutil.Unmarshal(b, &m)
				}
				if len(m) == 0 {
					m = map[string]any{"type": tool.Type}
				}
				tools = append(tools, m)
			}
		}
		toolsRaw, _ = kitutil.Marshal(tools)
	}

	var toolChoiceRaw json.RawMessage
	if req.ToolChoice != nil {
		switch v := req.ToolChoice.(type) {
		case string:
			toolChoiceRaw, _ = kitutil.Marshal(v)
		default:
			var m map[string]any
			if b, err := kitutil.Marshal(v); err == nil {
				_ = kitutil.Unmarshal(b, &m)
			}
			if m == nil {
				toolChoiceRaw, _ = kitutil.Marshal(v)
			} else if t, _ := m["type"].(string); t == "function" || t == dto.CustomType {
				// Chat: {"type":"function","function":{"name":"..."}}
				// Responses: {"type":"function","name":"..."}
				if name, ok := m["name"].(string); ok && name != "" {
					toolChoiceRaw, _ = kitutil.Marshal(map[string]any{
						"type": t,
						"name": name,
					})
				} else if fn, ok := m[t].(map[string]any); ok {
					if name, ok := fn["name"].(string); ok && name != "" {
						toolChoiceRaw, _ = kitutil.Marshal(map[string]any{
							"type": t,
							"name": name,
						})
					} else {
						toolChoiceRaw, _ = kitutil.Marshal(v)
					}
				} else {
					toolChoiceRaw, _ = kitutil.Marshal(v)
				}
			} else {
				toolChoiceRaw, _ = kitutil.Marshal(v)
			}
		}
	}

	var parallelToolCallsRaw json.RawMessage
	if req.ParallelTooCalls != nil {
		parallelToolCallsRaw, _ = kitutil.Marshal(*req.ParallelTooCalls)
	}

	var frequencyPenaltyRaw, presencePenaltyRaw json.RawMessage
	if req.FrequencyPenalty != nil {
		frequencyPenaltyRaw, _ = kitutil.Marshal(req.FrequencyPenalty)
	}
	if req.PresencePenalty != nil {
		presencePenaltyRaw, _ = kitutil.Marshal(req.PresencePenalty)
	}

	var promptCacheKeyRaw json.RawMessage
	if req.PromptCacheKey != "" {
		promptCacheKeyRaw, _ = kitutil.Marshal(req.PromptCacheKey)
	}

	textRaw := convertChatResponseFormatToResponsesText(req.ResponseFormat)

	maxOutputTokens := lo.FromPtrOr(req.MaxTokens, uint(0))
	maxCompletionTokens := lo.FromPtrOr(req.MaxCompletionTokens, uint(0))
	if maxCompletionTokens > maxOutputTokens {
		maxOutputTokens = maxCompletionTokens
	}
	// OpenAI Responses API rejects max_output_tokens < 16 when explicitly provided.
	//if maxOutputTokens > 0 && maxOutputTokens < 16 {
	//	maxOutputTokens = 16
	//}

	var topP *float64
	if req.TopP != nil {
		topP = kitutil.GetPointer(lo.FromPtr(req.TopP))
	}

	out := &dto.OpenAIResponsesRequest{
		Model:             req.Model,
		Input:             inputRaw,
		Instructions:      instructionsRaw,
		Stream:            req.Stream,
		Temperature:       req.Temperature,
		Text:              textRaw,
		ToolChoice:        toolChoiceRaw,
		Tools:             toolsRaw,
		TopP:              topP,
		FrequencyPenalty:  frequencyPenaltyRaw,
		PresencePenalty:   presencePenaltyRaw,
		User:              req.User,
		ParallelToolCalls: parallelToolCallsRaw,
		Store:             req.Store,
		Metadata:          req.Metadata,
		PromptCacheKey:    promptCacheKeyRaw,
		EnableThinking:    req.EnableThinking,
		ThinkingBudget:    req.ThinkingBudget,
	}
	if req.MaxTokens != nil || req.MaxCompletionTokens != nil {
		out.MaxOutputTokens = lo.ToPtr(maxOutputTokens)
	}

	if req.ReasoningEffort != "" {
		out.Reasoning = &dto.Reasoning{
			Effort:  req.ReasoningEffort,
			Summary: "detailed",
		}
	}

	if req.ReasoningConversion != nil {
		// No Meta reaches this pivot step; conflicts resolved here are not recorded.
		intent, _, err := reasoning.FromOpenAIChat(req)
		if err != nil {
			return nil, reasoning.AsClientError(err)
		}
		if err := reasoning.ApplyToOpenAIResponses(out, intent); err != nil {
			return nil, reasoning.AsClientError(err)
		}
	}
	return out, nil
}
