package geminichat

import (
	"encoding/json"
	"strings"
	"testing"

	"eflow.local/new-api/relaykit/dto"
	kitutil "eflow.local/new-api/relaykit/relayconvert/kitutil"
	"eflow.local/new-api/relaykit/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func renderGeminiTextParts(t *testing.T, texts []string) map[string]string {
	t.Helper()
	parts := make([]dto.GeminiPart, len(texts))
	for i, text := range texts {
		parts[i] = dto.GeminiPart{Text: text}
	}

	response := ResponseGeminiChat2OpenAI("chatcmpl-test", 1, &dto.GeminiChatResponse{Candidates: []dto.GeminiChatCandidate{{
		Content:      dto.GeminiChatContent{Role: "model", Parts: parts},
		FinishReason: kitutil.GetPointer("STOP"),
	}}})
	require.Len(t, response.Choices, 1)

	event, _ := StreamResponseGeminiChat2OpenAI(&dto.GeminiChatResponse{Candidates: []dto.GeminiChatCandidate{{
		Content: dto.GeminiChatContent{Role: "model", Parts: parts},
	}}})
	require.Len(t, event.Choices, 1)

	state := NewGeminiToChatStreamState("chatcmpl-test", 1)
	var streamed strings.Builder
	for _, part := range parts {
		chunks := state.ConvertChunk(&dto.GeminiChatResponse{Candidates: []dto.GeminiChatCandidate{{
			Content: dto.GeminiChatContent{Role: "model", Parts: []dto.GeminiPart{part}},
		}}}, "gemini-test", nil)
		for _, chunk := range chunks {
			for _, choice := range chunk.Choices {
				streamed.WriteString(choice.Delta.GetContentString())
			}
		}
	}

	return map[string]string{
		"non-stream":            response.Choices[0].Message.StringContent(),
		"one stream event":      event.Choices[0].Delta.GetContentString(),
		"stream event per part": streamed.String(),
	}
}

func TestGeminiToChatJoinsTextPartsVerbatim(t *testing.T) {
	for _, tt := range []struct {
		name  string
		texts []string
		want  string
		json  bool
	}{
		{name: "split word", texts: []string{"hel", "lo"}, want: "hello"},
		{name: "empty part", texts: []string{"a", "", "b"}, want: "ab"},
		{name: "newline only", texts: []string{"\n"}, want: "\n"},
		{name: "newline part", texts: []string{"a", "\n", "b"}, want: "a\nb"},
		{name: "trailing newline", texts: []string{"a\n", "b"}, want: "a\nb"},
		{name: "consecutive newline parts", texts: []string{"a", "\n", "\n", "b"}, want: "a\n\nb"},
		{name: "crlf part", texts: []string{"a", "\r\n", "b"}, want: "a\r\nb"},
		{name: "spaces backslashes and unicode", texts: []string{"  路径 C:\\", "temp\\n ", "😀\t"}, want: "  路径 C:\\temp\\n 😀\t"},
		{name: "json split in key", texts: []string{`{"reply`, `":"你好","reactions":[]}`}, want: `{"reply":"你好","reactions":[]}`, json: true},
		{name: "json split in chinese value", texts: []string{`{"reply":"你`, `好","reactions":[]}`}, want: `{"reply":"你好","reactions":[]}`, json: true},
		{name: "json split in number", texts: []string{`{"count":12`, `345}`}, want: `{"count":12345}`, json: true},
		{name: "json split in escape", texts: []string{`{"quote":"say \`, `"hi\"\u4f`, `60"}`}, want: `{"quote":"say \"hi\"\u4f60"}`, json: true},
		{name: "json split at whitespace boundary", texts: []string{`{"a":1,`, `"b":[1,2]}`}, want: `{"a":1,"b":[1,2]}`, json: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for form, got := range renderGeminiTextParts(t, tt.texts) {
				assert.Equal(t, tt.want, got, form)
				if tt.json {
					assert.True(t, json.Valid([]byte(got)), form)
				}
			}
		})
	}
}

func TestGeminiToChatRestoresJSONSplitAtEveryCharacterBoundary(t *testing.T) {
	const original = `{"reply":"你好，\"世界\"\n","reactions":[],"count":-12.5e3}`
	require.True(t, json.Valid([]byte(original)))
	for offset := range original {
		if offset == 0 {
			continue
		}
		for form, got := range renderGeminiTextParts(t, []string{original[:offset], original[offset:]}) {
			assert.Equal(t, original, got, "split at byte %d, %s", offset, form)
		}
	}
}

func TestGeminiToChatSeparatesOnlyStructuredBlocks(t *testing.T) {
	image := dto.GeminiPart{InlineData: &dto.GeminiInlineData{MimeType: "image/png", Data: "iVBO"}}
	code := dto.GeminiPart{ExecutableCode: &dto.GeminiPartExecutableCode{Language: "python", Code: "print(1)"}}
	output := dto.GeminiPart{CodeExecutionResult: &dto.GeminiPartCodeExecutionResult{Outcome: "OUTCOME_OK", Output: "1"}}
	call := dto.GeminiPart{FunctionCall: &dto.FunctionCall{ID: "call_weather", FunctionName: "get_weather", Arguments: map[string]any{"city": "Paris"}}}
	for _, tt := range []struct {
		name       string
		parts      []dto.GeminiPart
		want       string
		wantStream string
		toolCalls  int
	}{
		{
			name:       "text around image",
			parts:      []dto.GeminiPart{{Text: "See"}, {Text: " this:"}, image, {Text: "Done"}, {Text: "."}},
			want:       "See this:\n![image](data:image/png;base64,iVBO)\nDone.",
			wantStream: "See this:\n![image](data:image/png;base64,iVBO)\nDone.",
		},
		{
			name:       "empty text beside image",
			parts:      []dto.GeminiPart{{Text: ""}, image, {Text: ""}, {Text: "ok"}},
			want:       "![image](data:image/png;base64,iVBO)\nok",
			wantStream: "![image](data:image/png;base64,iVBO)\nok",
		},
		{
			name:       "code execution",
			parts:      []dto.GeminiPart{{Text: "Run"}, {Text: "ning:"}, code, output, {Text: "Result"}, {Text: " is 1."}},
			want:       "Running:\n```python\nprint(1)\n```\n```output\n1\n```\nResult is 1.",
			wantStream: "Running:\n```python\nprint(1)\n```\n\n```output\n1\n```\n\nResult is 1.",
		},
		{
			name:       "text around tool call",
			parts:      []dto.GeminiPart{{Text: "Checking"}, call, {Text: " weather."}},
			want:       "Checking weather.",
			wantStream: "Checking weather.",
			toolCalls:  1,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			response := ResponseGeminiChat2OpenAI("chatcmpl-test", 1, &dto.GeminiChatResponse{Candidates: []dto.GeminiChatCandidate{{
				Content:      dto.GeminiChatContent{Role: "model", Parts: tt.parts},
				FinishReason: kitutil.GetPointer("STOP"),
			}}})
			require.Len(t, response.Choices, 1)
			choice := response.Choices[0]
			assert.Equal(t, tt.want, choice.Message.StringContent())
			assert.Len(t, choice.Message.ParseToolCalls(), tt.toolCalls)
			wantFinish := types.FinishReasonStop
			if tt.toolCalls > 0 {
				wantFinish = types.FinishReasonToolCalls
			}
			assert.Equal(t, wantFinish, choice.FinishReason)

			event, _ := StreamResponseGeminiChat2OpenAI(&dto.GeminiChatResponse{Candidates: []dto.GeminiChatCandidate{{
				Content: dto.GeminiChatContent{Role: "model", Parts: tt.parts},
			}}})
			require.Len(t, event.Choices, 1)
			assert.Equal(t, tt.wantStream, event.Choices[0].Delta.GetContentString())
			assert.Len(t, event.Choices[0].Delta.ToolCalls, tt.toolCalls)
		})
	}
}

func TestGeminiToChatKeepsCandidateTextIndependent(t *testing.T) {
	candidates := []dto.GeminiChatCandidate{
		{Index: 0, Content: dto.GeminiChatContent{Role: "model", Parts: []dto.GeminiPart{{Text: `{"a`}, {Text: `":1}`}}}},
		{Index: 1, Content: dto.GeminiChatContent{Role: "model", Parts: []dto.GeminiPart{{Text: "x"}, {Text: "\n"}}}},
	}
	want := map[int]string{0: `{"a":1}`, 1: "x\n"}

	response := ResponseGeminiChat2OpenAI("chatcmpl-test", 1, &dto.GeminiChatResponse{Candidates: candidates})
	require.Len(t, response.Choices, 2)
	for _, choice := range response.Choices {
		assert.Equal(t, want[choice.Index], choice.Message.StringContent())
	}

	event, _ := StreamResponseGeminiChat2OpenAI(&dto.GeminiChatResponse{Candidates: candidates})
	require.Len(t, event.Choices, 2)
	for _, choice := range event.Choices {
		assert.Equal(t, want[choice.Index], choice.Delta.GetContentString())
	}
}

type streamedChatChunk struct {
	content   string
	toolCalls int
	finish    string
	hasUsage  bool
}

func convertGeminiStream(t *testing.T, events []dto.GeminiChatCandidate, usageOnLast bool) []streamedChatChunk {
	t.Helper()
	state := NewGeminiToChatStreamState("chatcmpl-test", 1)
	var got []streamedChatChunk
	collect := func(chunks []*dto.ChatCompletionsStreamResponse) {
		for _, chunk := range chunks {
			require.Len(t, chunk.Choices, 1)
			choice := chunk.Choices[0]
			item := streamedChatChunk{
				content:   choice.Delta.GetContentString(),
				toolCalls: len(choice.Delta.ToolCalls),
				hasUsage:  chunk.Usage != nil,
			}
			if choice.FinishReason != nil {
				item.finish = *choice.FinishReason
				assert.Nil(t, choice.Delta.Content, "terminal chunk has an empty delta")
				assert.Empty(t, choice.Delta.ToolCalls, "terminal chunk has an empty delta")
			}
			got = append(got, item)
		}
	}
	for index, event := range events {
		var usage *dto.Usage
		if usageOnLast && index == len(events)-1 {
			usage = &dto.Usage{PromptTokens: 3, CompletionTokens: 5, TotalTokens: 8}
		}
		collect(state.ConvertChunk(&dto.GeminiChatResponse{Candidates: []dto.GeminiChatCandidate{event}}, "gemini-test", usage))
	}
	collect(state.Finalize("gemini-test"))
	return got
}

func TestGeminiToChatStreamEmitsFinishReasonOnlyInTerminalChunk(t *testing.T) {
	call := func(name string) dto.GeminiPart {
		return dto.GeminiPart{FunctionCall: &dto.FunctionCall{FunctionName: name, Arguments: map[string]any{"q": name}}}
	}
	text := func(s string) dto.GeminiChatContent {
		return dto.GeminiChatContent{Role: "model", Parts: []dto.GeminiPart{{Text: s}}}
	}
	for _, tt := range []struct {
		name        string
		events      []dto.GeminiChatCandidate
		usageOnLast bool
		want        []streamedChatChunk
	}{
		{
			name: "text then stop with usage",
			events: []dto.GeminiChatCandidate{
				{Content: text("Hel")},
				{Content: text("lo"), FinishReason: kitutil.GetPointer("STOP")},
			},
			usageOnLast: true,
			want: []streamedChatChunk{
				{content: "Hel"},
				{content: "lo", hasUsage: true},
				{finish: types.FinishReasonStop, hasUsage: true},
			},
		},
		{
			name: "tool calls in separate chunks finish once with tool_calls",
			events: []dto.GeminiChatCandidate{
				{Content: dto.GeminiChatContent{Role: "model", Parts: []dto.GeminiPart{call("a")}}},
				{Content: dto.GeminiChatContent{Role: "model", Parts: []dto.GeminiPart{call("b")}}, FinishReason: kitutil.GetPointer("STOP")},
			},
			want: []streamedChatChunk{
				{toolCalls: 1},
				{toolCalls: 1},
				{finish: types.FinishReasonToolCalls},
			},
		},
		{
			name: "max tokens moves to terminal chunk as length",
			events: []dto.GeminiChatCandidate{
				{Content: text("partial"), FinishReason: kitutil.GetPointer("MAX_TOKENS")},
			},
			want: []streamedChatChunk{
				{content: "partial"},
				{finish: types.FinishReasonLength},
			},
		},
		{
			name: "safety with tool call keeps content_filter",
			events: []dto.GeminiChatCandidate{
				{Content: dto.GeminiChatContent{Role: "model", Parts: []dto.GeminiPart{call("a")}}, FinishReason: kitutil.GetPointer("SAFETY")},
			},
			want: []streamedChatChunk{
				{toolCalls: 1},
				{finish: types.FinishReasonContentFilter},
			},
		},
		{
			name: "empty final chunk only produces terminal chunk",
			events: []dto.GeminiChatCandidate{
				{Content: text("ok")},
				{Content: dto.GeminiChatContent{Role: "model"}, FinishReason: kitutil.GetPointer("STOP")},
			},
			usageOnLast: true,
			want: []streamedChatChunk{
				{content: "ok"},
				{finish: types.FinishReasonStop, hasUsage: true},
			},
		},
		{
			name: "unspecified finish reason is ignored until finalize",
			events: []dto.GeminiChatCandidate{
				{Content: text("x"), FinishReason: kitutil.GetPointer("FINISH_REASON_UNSPECIFIED")},
			},
			want: []streamedChatChunk{
				{content: "x"},
				{finish: types.FinishReasonStop},
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, convertGeminiStream(t, tt.events, tt.usageOnLast))
		})
	}
}

func TestGeminiToChatStreamOmitsEmptyContentOnNonTextChunks(t *testing.T) {
	event, _ := StreamResponseGeminiChat2OpenAI(&dto.GeminiChatResponse{Candidates: []dto.GeminiChatCandidate{{
		Content: dto.GeminiChatContent{Role: "model", Parts: []dto.GeminiPart{{FunctionCall: &dto.FunctionCall{FunctionName: "a", Arguments: map[string]any{}}}}},
	}}})
	require.Len(t, event.Choices, 1)
	assert.Nil(t, event.Choices[0].Delta.Content)
	assert.Nil(t, event.Choices[0].FinishReason)
	assert.Len(t, event.Choices[0].Delta.ToolCalls, 1)
}
