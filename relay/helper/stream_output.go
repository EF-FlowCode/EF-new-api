package helper

import (
	"bytes"
	"encoding/json"
	"strings"

	"eflow.local/new-api/common"
)

// 流式首字判断：首字时间只在第一个真正带输出的块记录（上游 b69778632 的 OpenAI 口径，
// eflow 扩到各协议）。这里放多个渠道共用的判断；只有单个适配器用的放在各自包里。
// 判断只影响首字时间（WithFirstResponsePredicate），不影响空闲超时计时。

// HasNonEmptyJSONValue reports whether a raw JSON value carries content:
// not missing, null, "", [] or {}.
func HasNonEmptyJSONValue(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || bytes.Equal(b, []byte(`""`)) {
		return false
	}
	if len(b) >= 2 && ((b[0] == '[' && b[len(b)-1] == ']') || (b[0] == '{' && b[len(b)-1] == '}')) {
		return len(bytes.TrimSpace(b[1:len(b)-1])) > 0
	}
	return true
}

type openAIChatStreamOutputProbe struct {
	Choices []struct {
		Text  json.RawMessage `json:"text"`
		Delta struct {
			Content          json.RawMessage `json:"content"`
			ReasoningContent json.RawMessage `json:"reasoning_content"`
			Reasoning        json.RawMessage `json:"reasoning"`
			ReasoningDetails json.RawMessage `json:"reasoning_details"`
			Refusal          json.RawMessage `json:"refusal"`
			ToolCalls        json.RawMessage `json:"tool_calls"`
			FunctionCall     json.RawMessage `json:"function_call"`
			Audio            json.RawMessage `json:"audio"`
			Annotations      json.RawMessage `json:"annotations"`
			Images           json.RawMessage `json:"images"`
		} `json:"delta"`
	} `json:"choices"`
}

// HasOpenAIChatStreamOutput reports whether an OpenAI Chat Completions or
// Completions SSE data payload carries generated output rather than role-only,
// empty-content, keepalive, or usage-only metadata (移植上游 b69778632).
func HasOpenAIChatStreamOutput(data string) bool {
	var chunk openAIChatStreamOutputProbe
	if err := common.UnmarshalJsonStr(data, &chunk); err != nil {
		return false
	}
	for _, choice := range chunk.Choices {
		if HasNonEmptyJSONValue(choice.Text) ||
			HasNonEmptyJSONValue(choice.Delta.Content) ||
			HasNonEmptyJSONValue(choice.Delta.ReasoningContent) ||
			HasNonEmptyJSONValue(choice.Delta.Reasoning) ||
			HasNonEmptyJSONValue(choice.Delta.ReasoningDetails) ||
			HasNonEmptyJSONValue(choice.Delta.Refusal) ||
			HasNonEmptyJSONValue(choice.Delta.ToolCalls) ||
			HasNonEmptyJSONValue(choice.Delta.FunctionCall) ||
			HasNonEmptyJSONValue(choice.Delta.Audio) ||
			HasNonEmptyJSONValue(choice.Delta.Annotations) ||
			HasNonEmptyJSONValue(choice.Delta.Images) {
			return true
		}
	}
	return false
}

type geminiStreamOutputProbe struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text                json.RawMessage `json:"text"`
				FunctionCall        json.RawMessage `json:"functionCall"`
				InlineData          json.RawMessage `json:"inlineData"`
				FileData            json.RawMessage `json:"fileData"`
				ExecutableCode      json.RawMessage `json:"executableCode"`
				CodeExecutionResult json.RawMessage `json:"codeExecutionResult"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
}

// HasGeminiStreamOutput reports whether a Gemini streamGenerateContent data
// payload carries generated output in any candidate part. Chunks with only
// usageMetadata, a thoughtSignature, empty text, a finishReason or a
// promptFeedback do not; thought text does, like OpenAI reasoning_content.
func HasGeminiStreamOutput(data string) bool {
	var chunk geminiStreamOutputProbe
	if err := common.UnmarshalJsonStr(data, &chunk); err != nil {
		return false
	}
	for _, candidate := range chunk.Candidates {
		for _, part := range candidate.Content.Parts {
			if HasNonEmptyJSONValue(part.Text) ||
				HasNonEmptyJSONValue(part.FunctionCall) ||
				HasNonEmptyJSONValue(part.InlineData) ||
				HasNonEmptyJSONValue(part.FileData) ||
				HasNonEmptyJSONValue(part.ExecutableCode) ||
				HasNonEmptyJSONValue(part.CodeExecutionResult) {
				return true
			}
		}
	}
	return false
}

type responsesOutputItemProbe struct {
	Type    string `json:"type"`
	Content []struct {
		Text    json.RawMessage `json:"text"`
		Refusal json.RawMessage `json:"refusal"`
	} `json:"content"`
	Summary []struct {
		Text json.RawMessage `json:"text"`
	} `json:"summary"`
}

type responsesStreamOutputProbe struct {
	Type            string                    `json:"type"`
	Delta           json.RawMessage           `json:"delta"`
	PartialImageB64 json.RawMessage           `json:"partial_image_b64"`
	Item            *responsesOutputItemProbe `json:"item"`
	Response        *struct {
		Output []responsesOutputItemProbe `json:"output"`
	} `json:"response"`
}

// responsesItemHasOutput: a tool or built-in call item is output by itself
// (like an OpenAI tool_calls chunk carrying only the name); a message or a
// reasoning item counts once it has text.
func responsesItemHasOutput(item *responsesOutputItemProbe) bool {
	if item == nil {
		return false
	}
	switch item.Type {
	case "":
		return false
	case "message":
		for _, part := range item.Content {
			if HasNonEmptyJSONValue(part.Text) || HasNonEmptyJSONValue(part.Refusal) {
				return true
			}
		}
		return false
	case "reasoning":
		for _, part := range item.Summary {
			if HasNonEmptyJSONValue(part.Text) {
				return true
			}
		}
		for _, part := range item.Content {
			if HasNonEmptyJSONValue(part.Text) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

// HasResponsesStreamOutput reports whether an OpenAI Responses SSE event
// carries generated output: any non-empty *.delta (text, refusal, reasoning,
// tool arguments, audio, transcript), a partial image, a text annotation, an
// output item that is a call or has text, or a terminal response whose output
// has content (upstreams that send no deltas). response.created /
// in_progress, empty output_item / content_part events, and errors do not.
func HasResponsesStreamOutput(data string) bool {
	var event responsesStreamOutputProbe
	if err := common.UnmarshalJsonStr(data, &event); err != nil {
		return false
	}
	switch {
	case strings.HasSuffix(event.Type, ".delta"):
		return HasNonEmptyJSONValue(event.Delta)
	case event.Type == "response.image_generation_call.partial_image":
		return HasNonEmptyJSONValue(event.PartialImageB64)
	case event.Type == "response.output_text.annotation.added":
		return true
	case event.Type == "response.output_item.added" || event.Type == "response.output_item.done":
		return responsesItemHasOutput(event.Item)
	case event.Type == "response.completed" || event.Type == "response.incomplete" || event.Type == "response.done":
		if event.Response == nil {
			return false
		}
		for i := range event.Response.Output {
			if responsesItemHasOutput(&event.Response.Output[i]) {
				return true
			}
		}
	}
	return false
}

// HasImageStreamOutput reports whether an image generation / edit SSE event
// (image_generation.partial_image, image_generation.completed, image_edit.*)
// carries image data.
func HasImageStreamOutput(data string) bool {
	var event struct {
		B64JSON         json.RawMessage `json:"b64_json"`
		URL             json.RawMessage `json:"url"`
		PartialImageB64 json.RawMessage `json:"partial_image_b64"`
	}
	if err := common.UnmarshalJsonStr(data, &event); err != nil {
		return false
	}
	return HasNonEmptyJSONValue(event.B64JSON) || HasNonEmptyJSONValue(event.URL) || HasNonEmptyJSONValue(event.PartialImageB64)
}

// HasSpeechStreamOutput reports whether an OpenAI speech (TTS) SSE event
// carries audio: speech.audio.delta has a non-empty "audio"; speech.audio.done
// with only usage does not.
func HasSpeechStreamOutput(data string) bool {
	var event struct {
		Audio json.RawMessage `json:"audio"`
		Delta json.RawMessage `json:"delta"`
	}
	if err := common.UnmarshalJsonStr(data, &event); err != nil {
		return false
	}
	return HasNonEmptyJSONValue(event.Audio) || HasNonEmptyJSONValue(event.Delta)
}

type claudeStreamOutputProbe struct {
	Type         string `json:"type"`
	ContentBlock *struct {
		Type     string          `json:"type"`
		Text     json.RawMessage `json:"text"`
		Thinking json.RawMessage `json:"thinking"`
	} `json:"content_block"`
	Delta *struct {
		Text        json.RawMessage `json:"text"`
		Thinking    json.RawMessage `json:"thinking"`
		PartialJSON json.RawMessage `json:"partial_json"`
		Citation    json.RawMessage `json:"citation"`
	} `json:"delta"`
}

// HasClaudeStreamOutput reports whether a Claude Messages SSE data payload
// carries generated output: a non-empty text / thinking / tool-input /
// citation delta, or a content block that is output by itself (tool_use,
// server tool results, redacted thinking, or a start block with text).
// AWS Bedrock reads the same events and shares it.
func HasClaudeStreamOutput(data string) bool {
	var event claudeStreamOutputProbe
	if err := common.UnmarshalJsonStr(data, &event); err != nil {
		return false
	}
	switch event.Type {
	case "content_block_delta":
		if event.Delta == nil {
			return false
		}
		return HasNonEmptyJSONValue(event.Delta.Text) ||
			HasNonEmptyJSONValue(event.Delta.Thinking) ||
			HasNonEmptyJSONValue(event.Delta.PartialJSON) ||
			HasNonEmptyJSONValue(event.Delta.Citation)
	case "content_block_start":
		if event.ContentBlock == nil {
			return false
		}
		switch event.ContentBlock.Type {
		case "text":
			return HasNonEmptyJSONValue(event.ContentBlock.Text)
		case "thinking":
			return HasNonEmptyJSONValue(event.ContentBlock.Thinking)
		case "":
			return false
		default:
			return true
		}
	}
	return false
}
