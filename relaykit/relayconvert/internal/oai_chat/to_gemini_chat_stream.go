package oaichat

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"eflow.local/new-api/relaykit/dto"
	"eflow.local/new-api/relaykit/relayconvert/convmeta"
	kitutil "eflow.local/new-api/relaykit/relayconvert/kitutil"
)

// ChatToGeminiStreamState 把 OpenAI 流里的工具调用分片合成完整调用（参考上游 ChatToGeminiStreamState）。
//
// Gemini 的 functionCall 不可拆分，逐片转发会变成一串没有名字的调用，客户端把它们写进历史后，
// 下一轮请求会被上游拒绝。文本仍即时转发，只有工具调用攒到该 choice 结束。
// 与上游不同：没有名字的调用丢弃而不是让整条流失败；没有结束原因时不补 STOP。
type ChatToGeminiStreamState struct {
	Usage   *dto.Usage
	choices map[int]*geminiPendingTools
}

type geminiPendingTools struct {
	calls   []*geminiPendingTool
	byIndex map[int]*geminiPendingTool
}

type geminiPendingTool struct {
	id, name  string
	arguments strings.Builder
}

func NewChatToGeminiStreamState() *ChatToGeminiStreamState {
	return &ChatToGeminiStreamState{choices: map[int]*geminiPendingTools{}}
}

// ConvertChunk returns nil while there is nothing to send, which includes a
// chunk that only carries tool-call fragments.
func (s *ChatToGeminiStreamState) ConvertChunk(chunk *dto.ChatCompletionsStreamResponse, info convmeta.Meta) *dto.GeminiChatResponse {
	if chunk.Usage != nil {
		s.Usage = chunk.Usage
	}
	visible := *chunk
	visible.Choices = make([]dto.ChatCompletionsStreamResponseChoice, 0, len(chunk.Choices))
	calls := make([][]dto.GeminiPart, 0, len(chunk.Choices))
	for _, choice := range chunk.Choices {
		s.add(choice.Index, choice.Delta.ToolCalls)
		choice.Delta.ToolCalls = nil
		var parts []dto.GeminiPart
		if choice.FinishReason != nil {
			// Some gateways send an empty finish reason on every chunk.
			if strings.TrimSpace(*choice.FinishReason) == "" {
				choice.FinishReason = nil
			} else {
				parts = s.finish(choice.Index, *choice.FinishReason)
			}
		}
		if choice.FinishReason == nil && choice.Delta.GetContentString() == "" {
			continue
		}
		visible.Choices = append(visible.Choices, choice)
		calls = append(calls, parts)
	}
	response := StreamResponseOpenAI2Gemini(&visible, info)
	if response == nil {
		return nil
	}
	for i := range response.Candidates {
		response.Candidates[i].Content.Parts = append(response.Candidates[i].Content.Parts, calls[i]...)
	}
	return response
}

// Finalize sends the calls of a stream that ended without a finish reason. A
// call cut off in the middle of its arguments is an error: the client must
// neither run it nor take the stream as complete.
func (s *ChatToGeminiStreamState) Finalize(info convmeta.Meta) (*dto.GeminiChatResponse, error) {
	indexes := make([]int, 0, len(s.choices))
	for index, pending := range s.choices {
		for _, call := range pending.calls {
			if call.name != "" && !call.complete() {
				return nil, errors.New("stream ended before the tool call was complete")
			}
		}
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)

	response := newGeminiStreamResponse(s.Usage, info, len(indexes))
	for _, index := range indexes {
		if parts := s.finish(index, ""); len(parts) > 0 {
			response.Candidates = append(response.Candidates, dto.GeminiChatCandidate{
				Index:         int64(index),
				SafetyRatings: []dto.GeminiChatSafetyRating{},
				Content:       dto.GeminiChatContent{Role: "model", Parts: parts},
			})
		}
	}
	if len(response.Candidates) == 0 {
		return nil, nil
	}
	return response, nil
}

func (s *ChatToGeminiStreamState) add(choiceIndex int, deltas []dto.ToolCallResponse) {
	if len(deltas) == 0 {
		return
	}
	pending := s.choices[choiceIndex]
	if pending == nil {
		pending = &geminiPendingTools{byIndex: map[int]*geminiPendingTool{}}
		s.choices[choiceIndex] = pending
	}
	for position, delta := range deltas {
		call := pending.find(position, delta)
		if call == nil {
			call = &geminiPendingTool{}
			pending.calls = append(pending.calls, call)
		}
		index := position
		if delta.Index != nil {
			index = *delta.Index
		}
		pending.byIndex[index] = call
		if call.id == "" {
			call.id = delta.ID
		}
		if call.name == "" {
			call.name = strings.TrimSpace(delta.Function.Name)
		}
		call.arguments.WriteString(delta.Function.Arguments)
	}
}

// find returns the call a fragment continues, or nil when it starts a new one.
// Gateways may reuse an index, omit it or omit the ID, so only a fragment with
// a name can start a call where another one is already open.
func (p *geminiPendingTools) find(position int, delta dto.ToolCallResponse) *geminiPendingTool {
	if delta.ID != "" {
		for _, call := range p.calls {
			if call.id == delta.ID {
				return call
			}
		}
	}
	named := strings.TrimSpace(delta.Function.Name) != ""
	index := position
	if delta.Index != nil {
		index = *delta.Index
	} else if !named && delta.ID == "" && len(p.calls) > 0 {
		return p.calls[len(p.calls)-1]
	}
	call := p.byIndex[index]
	if call == nil || !named || call.name == "" {
		return call
	}
	if (delta.ID != "" && call.id != "") || call.complete() {
		return nil
	}
	return call
}

func (t *geminiPendingTool) complete() bool {
	var arguments any
	return kitutil.Unmarshal([]byte(t.arguments.String()), &arguments) == nil
}

// finish takes the calls of a choice that ended.
func (s *ChatToGeminiStreamState) finish(choiceIndex int, finishReason string) []dto.GeminiPart {
	pending := s.choices[choiceIndex]
	if pending == nil {
		return nil
	}
	delete(s.choices, choiceIndex)
	parts := make([]dto.GeminiPart, 0, len(pending.calls))
	for _, call := range pending.calls {
		raw := strings.TrimSpace(call.arguments.String())
		switch {
		case call.name == "":
			kitutil.LogError(fmt.Sprintf("dropped a tool call without a name from a Gemini stream (%d argument bytes)", len(raw)))
			continue
		case finishReason == "length" && raw != "" && !call.complete():
			// Cut off by the token limit; MAX_TOKENS tells the client.
			kitutil.LogError(fmt.Sprintf("dropped a truncated tool call from a Gemini stream (%d argument bytes)", len(raw)))
			continue
		}
		arguments := map[string]any{}
		if raw != "" && raw != "null" {
			if err := kitutil.Unmarshal([]byte(raw), &arguments); err != nil {
				arguments = map[string]any{"arguments": raw}
			}
		}
		parts = append(parts, dto.GeminiPart{FunctionCall: &dto.FunctionCall{FunctionName: call.name, Arguments: arguments}})
	}
	return parts
}
