package dto

import (
	"encoding/json"
	"fmt"

	kitutil "eflow.local/new-api/relaykit/relayconvert/kitutil"
	"eflow.local/new-api/relaykit/types"
)

const (
	ResponsesOutputTypeImageGenerationCall = "image_generation_call"
)

type SimpleResponse struct {
	Usage `json:"usage"`
	Error any `json:"error"`
}

// GetOpenAIError 从动态错误类型中提取OpenAIError结构
func (s *SimpleResponse) GetOpenAIError() *types.OpenAIError {
	return GetOpenAIError(s.Error)
}

type TextResponse struct {
	Id      string                     `json:"id"`
	Object  string                     `json:"object"`
	Created int64                      `json:"created"`
	Model   string                     `json:"model"`
	Choices []OpenAITextResponseChoice `json:"choices"`
	Usage   `json:"usage"`
}

type OpenAITextResponseChoice struct {
	Index        int `json:"index"`
	Message      `json:"message"`
	FinishReason string `json:"finish_reason"`
}

type OpenAITextResponse struct {
	Id      string                     `json:"id"`
	Model   string                     `json:"model"`
	Object  string                     `json:"object"`
	Created any                        `json:"created"`
	Choices []OpenAITextResponseChoice `json:"choices"`
	Error   any                        `json:"error,omitempty"`
	Usage   `json:"usage"`
}

// GetOpenAIError 从动态错误类型中提取OpenAIError结构
func (o *OpenAITextResponse) GetOpenAIError() *types.OpenAIError {
	return GetOpenAIError(o.Error)
}

type OpenAIEmbeddingResponseItem struct {
	Object    string    `json:"object"`
	Index     int       `json:"index"`
	Embedding []float64 `json:"embedding"`
}

type OpenAIEmbeddingResponse struct {
	Object string                        `json:"object"`
	Data   []OpenAIEmbeddingResponseItem `json:"data"`
	Model  string                        `json:"model"`
	Usage  `json:"usage"`
}

type FlexibleEmbeddingResponseItem struct {
	Object    string `json:"object"`
	Index     int    `json:"index"`
	Embedding any    `json:"embedding"`
}

type FlexibleEmbeddingResponse struct {
	Object string                          `json:"object"`
	Data   []FlexibleEmbeddingResponseItem `json:"data"`
	Model  string                          `json:"model"`
	Usage  `json:"usage"`
}

type ChatCompletionsStreamResponseChoice struct {
	Delta        ChatCompletionsStreamResponseChoiceDelta `json:"delta,omitempty"`
	Logprobs     *any                                     `json:"logprobs"`
	FinishReason *string                                  `json:"finish_reason"`
	Index        int                                      `json:"index"`
}

type ChatCompletionsStreamResponseChoiceDelta struct {
	Content          *string            `json:"content,omitempty"`
	ReasoningContent *string            `json:"reasoning_content,omitempty"`
	Reasoning        *string            `json:"reasoning,omitempty"`
	Role             string             `json:"role,omitempty"`
	ToolCalls        []ToolCallResponse `json:"tool_calls,omitempty"`
}

func (c *ChatCompletionsStreamResponseChoiceDelta) SetContentString(s string) {
	c.Content = &s
}

func (c *ChatCompletionsStreamResponseChoiceDelta) GetContentString() string {
	if c.Content == nil {
		return ""
	}
	return *c.Content
}

func (c *ChatCompletionsStreamResponseChoiceDelta) GetReasoningContent() string {
	if c.ReasoningContent == nil && c.Reasoning == nil {
		return ""
	}
	if c.ReasoningContent != nil {
		return *c.ReasoningContent
	}
	return *c.Reasoning
}

func (c *ChatCompletionsStreamResponseChoiceDelta) SetReasoningContent(s string) {
	c.ReasoningContent = &s
	//c.Reasoning = &s
}

type ToolCallResponse struct {
	// Index is not nil only in chat completion chunk object
	Index    *int                    `json:"index,omitempty"`
	ID       string                  `json:"id,omitempty"`
	Type     any                     `json:"type"`
	Function FunctionResponse        `json:"function"`
	Custom   *CustomToolCallResponse `json:"custom,omitempty"`
}

type CustomToolCallResponse struct {
	Name  string `json:"name,omitempty"`
	Input string `json:"input"`
}

func (c ToolCallResponse) MarshalJSON() ([]byte, error) {
	if c.Custom != nil && c.Function.Name == "" && c.Function.Description == "" &&
		c.Function.Arguments == "" && c.Function.Parameters == nil {
		return kitutil.Marshal(struct {
			Index  *int                    `json:"index,omitempty"`
			ID     string                  `json:"id,omitempty"`
			Type   any                     `json:"type,omitempty"`
			Custom *CustomToolCallResponse `json:"custom"`
		}{c.Index, c.ID, c.Type, c.Custom})
	}
	type plain ToolCallResponse
	return kitutil.Marshal(plain(c))
}

func (c *ToolCallResponse) SetIndex(i int) {
	c.Index = &i
}

type FunctionResponse struct {
	Description string `json:"description,omitempty"`
	Name        string `json:"name,omitempty"`
	// call function with arguments in JSON format
	Parameters any    `json:"parameters,omitempty"` // request
	Arguments  string `json:"arguments"`            // response
}

type ChatCompletionsStreamResponse struct {
	Id                string                                `json:"id"`
	Object            string                                `json:"object"`
	Created           int64                                 `json:"created"`
	Model             string                                `json:"model"`
	SystemFingerprint *string                               `json:"system_fingerprint"`
	Choices           []ChatCompletionsStreamResponseChoice `json:"choices"`
	Usage             *Usage                                `json:"usage"`
}

func (c *ChatCompletionsStreamResponse) IsFinished() bool {
	if len(c.Choices) == 0 {
		return false
	}
	return c.Choices[0].FinishReason != nil && *c.Choices[0].FinishReason != ""
}

func (c *ChatCompletionsStreamResponse) IsToolCall() bool {
	if len(c.Choices) == 0 {
		return false
	}
	return len(c.Choices[0].Delta.ToolCalls) > 0
}

func (c *ChatCompletionsStreamResponse) GetFirstToolCall() *ToolCallResponse {
	if c.IsToolCall() {
		return &c.Choices[0].Delta.ToolCalls[0]
	}
	return nil
}

func (c *ChatCompletionsStreamResponse) ClearToolCalls() {
	if !c.IsToolCall() {
		return
	}
	for choiceIdx := range c.Choices {
		for callIdx := range c.Choices[choiceIdx].Delta.ToolCalls {
			c.Choices[choiceIdx].Delta.ToolCalls[callIdx].ID = ""
			c.Choices[choiceIdx].Delta.ToolCalls[callIdx].Type = nil
			c.Choices[choiceIdx].Delta.ToolCalls[callIdx].Function.Name = ""
			if custom := c.Choices[choiceIdx].Delta.ToolCalls[callIdx].Custom; custom != nil {
				custom.Name = ""
			}
		}
	}
}

func (c *ChatCompletionsStreamResponse) Copy() *ChatCompletionsStreamResponse {
	choices := make([]ChatCompletionsStreamResponseChoice, len(c.Choices))
	copy(choices, c.Choices)
	return &ChatCompletionsStreamResponse{
		Id:                c.Id,
		Object:            c.Object,
		Created:           c.Created,
		Model:             c.Model,
		SystemFingerprint: c.SystemFingerprint,
		Choices:           choices,
		Usage:             c.Usage,
	}
}

func (c *ChatCompletionsStreamResponse) GetSystemFingerprint() string {
	if c.SystemFingerprint == nil {
		return ""
	}
	return *c.SystemFingerprint
}

func (c *ChatCompletionsStreamResponse) SetSystemFingerprint(s string) {
	c.SystemFingerprint = &s
}

type ChatCompletionsStreamResponseSimple struct {
	Choices []ChatCompletionsStreamResponseChoice `json:"choices"`
	Usage   *Usage                                `json:"usage"`
}

type CompletionsStreamResponse struct {
	Choices []struct {
		Text         string `json:"text"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
}

type Usage struct {
	PromptTokens         int           `json:"prompt_tokens"`
	CompletionTokens     int           `json:"completion_tokens"`
	TotalTokens          int           `json:"total_tokens"`
	PromptCacheHitTokens int           `json:"prompt_cache_hit_tokens,omitempty"`
	UsageSemantic        string        `json:"usage_semantic,omitempty"`
	UsageSource          string        `json:"usage_source,omitempty"`
	BillingUsage         *BillingUsage `json:"-"`

	PromptTokensDetails    InputTokenDetails  `json:"prompt_tokens_details"`
	CompletionTokenDetails OutputTokenDetails `json:"completion_tokens_details"`
	InputTokens            int                `json:"input_tokens"`
	OutputTokens           int                `json:"output_tokens"`
	InputTokensDetails     *InputTokenDetails `json:"input_tokens_details"`
	// OutputTokensDetails 是 Images API 等 input/output 形态 usage 的输出明细
	// （output_tokens_details），由各图片路径并入 CompletionTokenDetails。
	OutputTokensDetails *OutputTokenDetails `json:"output_tokens_details,omitempty"`

	// claude cache 1h
	ClaudeCacheCreation5mTokens int `json:"claude_cache_creation_5_m_tokens"`
	ClaudeCacheCreation1hTokens int `json:"claude_cache_creation_1_h_tokens"`

	// OpenRouter Params
	Cost any `json:"cost,omitempty"`
}

type OpenAIVideoResponse struct {
	Id        string `json:"id" example:"file-abc123"`
	Object    string `json:"object" example:"file"`
	Bytes     int64  `json:"bytes" example:"120000"`
	CreatedAt int64  `json:"created_at" example:"1677610602"`
	ExpiresAt int64  `json:"expires_at" example:"1677614202"`
	Filename  string `json:"filename" example:"mydata.jsonl"`
	Purpose   string `json:"purpose" example:"fine-tune"`
}

type InputTokenDetails struct {
	CachedTokens         int `json:"cached_tokens"`
	CachedCreationTokens int `json:"cached_creation_tokens,omitempty"`
	// CacheWriteTokens is OpenAI's native cache-write count, reported as
	// prompt_tokens_details.cache_write_tokens (Chat Completions) or
	// input_tokens_details.cache_write_tokens (Responses). It is billed at the
	// cache-creation price.
	CacheWriteTokens int `json:"cache_write_tokens,omitempty"`
	TextTokens       int `json:"text_tokens"`
	AudioTokens      int `json:"audio_tokens"`
	ImageTokens      int `json:"image_tokens"`
	VideoTokens      int `json:"video_tokens,omitempty"`
	// CacheCreationInputTokens is the cache-write count OpenAI-compatible
	// explicit-cache upstreams (e.g. Alibaba Bailian) report as
	// prompt_tokens_details.cache_creation_input_tokens. It is already included
	// in prompt_tokens. Billing takes the larger of this value,
	// CacheWriteTokens, and CachedCreationTokens, and does not add them.
	CacheCreationInputTokens int `json:"cache_creation_input_tokens,omitempty"`
	// CacheWriteTokensDetails is OpenAI's split of the cache writes by
	// lifetime (Responses input_tokens_details.cache_write_tokens_details).
	CacheWriteTokensDetails *CacheWriteTokenDetails `json:"cache_write_tokens_details,omitempty"`
	// CachedTokensDetails splits cached_tokens by modality (OpenAI-compatible
	// image usage). Only an expression pricing img_cr reads it.
	CachedTokensDetails *CachedTokenDetails `json:"cached_tokens_details,omitempty"`
}

// CachedTokenDetails describes subsets of cached_tokens. Pointers distinguish
// a missing count from an explicit zero.
type CachedTokenDetails struct {
	TextTokens  *int `json:"text_tokens,omitempty"`
	ImageTokens *int `json:"image_tokens,omitempty"`
	AudioTokens *int `json:"audio_tokens,omitempty"`
}

func (d *CachedTokenDetails) HasTokens() bool {
	return d != nil && (d.TextTokens != nil && *d.TextTokens != 0 ||
		d.ImageTokens != nil && *d.ImageTokens != 0 || d.AudioTokens != nil && *d.AudioTokens != 0)
}

// CacheWriteTokenDetails is OpenAI's split of cache writes by lifetime. The
// two counts do not overlap and sum to cache_write_tokens.
type CacheWriteTokenDetails struct {
	TTL30mTokens int `json:"ttl_30m_tokens"`
	TTL12hTokens int `json:"ttl_12h_tokens"`
}

func (d *CacheWriteTokenDetails) HasTokens() bool {
	return d != nil && (d.TTL30mTokens != 0 || d.TTL12hTokens != 0)
}

// Clone returns a copy whose nested details do not alias the original.
func (d InputTokenDetails) Clone() InputTokenDetails {
	if d.CachedTokensDetails != nil {
		cached := *d.CachedTokensDetails
		for _, count := range []**int{&cached.TextTokens, &cached.ImageTokens, &cached.AudioTokens} {
			if *count != nil {
				value := **count
				*count = &value
			}
		}
		d.CachedTokensDetails = &cached
	}
	if d.CacheWriteTokensDetails != nil {
		cacheWrite := *d.CacheWriteTokensDetails
		d.CacheWriteTokensDetails = &cacheWrite
	}
	return d
}

// CacheWrite12hTokens returns the 12-hour subset of the cache writes, bounded
// by CacheCreationTokensTotal so it never bills more writes than reported.
func (d InputTokenDetails) CacheWrite12hTokens() int {
	if d.CacheWriteTokensDetails == nil {
		return 0
	}
	return min(max(d.CacheWriteTokensDetails.TTL12hTokens, 0), d.CacheCreationTokensTotal())
}

// CacheCreationTokensTotal returns the cache-write token count regardless of
// which field the upstream reported it in. Claude-derived conversions populate
// CachedCreationTokens, OpenAI reports cache_write_tokens, and OpenAI-compatible
// explicit cache reports cache_creation_input_tokens. All are billed at the
// cache-creation price. When more than one is present the larger value wins so
// the same tokens are never double-counted. Negative upstream values are
// clamped to zero so they can never lower a charge.
func (d InputTokenDetails) CacheCreationTokensTotal() int {
	total := max(d.CacheWriteTokens, d.CachedCreationTokens, d.CacheCreationInputTokens)
	if total < 0 {
		return 0
	}
	return total
}

type OutputTokenDetails struct {
	TextTokens      int `json:"text_tokens"`
	AudioTokens     int `json:"audio_tokens"`
	ImageTokens     int `json:"image_tokens"`
	ReasoningTokens int `json:"reasoning_tokens"`
}

type OpenAIResponsesResponse struct {
	ID                 string             `json:"id"`
	Object             string             `json:"object"`
	CreatedAt          int                `json:"created_at"`
	Status             json.RawMessage    `json:"status"`
	Error              any                `json:"error,omitempty"`
	IncompleteDetails  *IncompleteDetails `json:"incomplete_details,omitempty"`
	Instructions       json.RawMessage    `json:"instructions"`
	MaxOutputTokens    int                `json:"max_output_tokens"`
	Model              string             `json:"model"`
	Output             []ResponsesOutput  `json:"output"`
	ParallelToolCalls  bool               `json:"parallel_tool_calls"`
	PreviousResponseID json.RawMessage    `json:"previous_response_id"`
	Reasoning          *Reasoning         `json:"reasoning"`
	Store              bool               `json:"store"`
	Temperature        float64            `json:"temperature"`
	ToolChoice         json.RawMessage    `json:"tool_choice"`
	Tools              []map[string]any   `json:"tools"`
	TopP               float64            `json:"top_p"`
	Truncation         json.RawMessage    `json:"truncation"`
	Usage              *Usage             `json:"usage"`
	User               json.RawMessage    `json:"user"`
	Metadata           json.RawMessage    `json:"metadata"`
}

// GetOpenAIError 从动态错误类型中提取OpenAIError结构
func (o *OpenAIResponsesResponse) GetOpenAIError() *types.OpenAIError {
	return GetOpenAIError(o.Error)
}

func (o *OpenAIResponsesResponse) HasImageGenerationCall() bool {
	for _, output := range o.Output {
		if output.Type == ResponsesOutputTypeImageGenerationCall {
			return true
		}
	}
	return false
}

func (o *OpenAIResponsesResponse) GetQuality() string {
	for _, output := range o.Output {
		if output.Type == ResponsesOutputTypeImageGenerationCall {
			return output.Quality
		}
	}
	return ""
}

func (o *OpenAIResponsesResponse) GetSize() string {
	for _, output := range o.Output {
		if output.Type == ResponsesOutputTypeImageGenerationCall {
			return output.Size
		}
	}
	return ""
}

type IncompleteDetails struct {
	Reason string `json:"reason"`
}

type ResponsesOutput struct {
	Input     json.RawMessage                 `json:"input,omitempty"`
	Summary   []ResponsesReasoningSummaryPart `json:"summary,omitempty"`
	Type      string                          `json:"type"`
	ID        string                          `json:"id"`
	Status    string                          `json:"status"`
	Role      string                          `json:"role,omitempty"`
	Content   []ResponsesOutputContent        `json:"content,omitempty"`
	Quality   string                          `json:"quality,omitempty"`
	Size      string                          `json:"size,omitempty"`
	Result    string                          `json:"result,omitempty"`
	CallId    string                          `json:"call_id,omitempty"`
	Name      string                          `json:"name,omitempty"`
	Arguments json.RawMessage                 `json:"arguments,omitempty"`
}

// responsesOutputJSON mirrors ResponsesOutput field for field (same order and
// tags) except that Summary and Content are pointers: an explicitly empty slice
// is serialized as [] while nil stays omitted. Stream output_item.added events
// must carry "content": [] / "summary": [] because the official SDK stream
// accumulators append parts to them, yet function_call and other items must
// not grow a content key.
type responsesOutputJSON struct {
	Input     json.RawMessage                  `json:"input,omitempty"`
	Summary   *[]ResponsesReasoningSummaryPart `json:"summary,omitempty"`
	Type      string                           `json:"type"`
	ID        string                           `json:"id"`
	Status    string                           `json:"status"`
	Role      string                           `json:"role,omitempty"`
	Content   *[]ResponsesOutputContent        `json:"content,omitempty"`
	Quality   string                           `json:"quality,omitempty"`
	Size      string                           `json:"size,omitempty"`
	Result    string                           `json:"result,omitempty"`
	CallId    string                           `json:"call_id,omitempty"`
	Name      string                           `json:"name,omitempty"`
	Arguments json.RawMessage                  `json:"arguments,omitempty"`
}

func (r ResponsesOutput) MarshalJSON() ([]byte, error) {
	out := responsesOutputJSON{
		Input:     r.Input,
		Type:      r.Type,
		ID:        r.ID,
		Status:    r.Status,
		Role:      r.Role,
		Quality:   r.Quality,
		Size:      r.Size,
		Result:    r.Result,
		CallId:    r.CallId,
		Name:      r.Name,
		Arguments: r.Arguments,
	}
	if r.Summary != nil {
		out.Summary = &r.Summary
	} else if r.Type == "reasoning" {
		// The Responses schema requires summary on every reasoning item, even
		// before any summary text exists; strict clients reject the item and
		// every summary event that follows when it is missing.
		out.Summary = &[]ResponsesReasoningSummaryPart{}
	}
	if r.Content != nil {
		out.Content = &r.Content
	}
	return json.Marshal(out)
}

// ArgumentsString returns function call arguments in the string form expected by Chat Completions.
func (r *ResponsesOutput) ArgumentsString() string {
	if r == nil {
		return ""
	}
	if r.Type == "custom_tool_call" && len(r.Input) > 0 {
		return ResponsesArgumentsString(r.Input)
	}
	return ResponsesArgumentsString(r.Arguments)
}

// ResponsesArgumentsString returns function call arguments in the string form expected by Chat Completions.
func ResponsesArgumentsString(arguments json.RawMessage) string {
	return kitutil.JsonRawMessageToString(arguments)
}

type ResponsesOutputContent struct {
	Type        string `json:"type"`
	Text        string `json:"text"`
	Annotations []any  `json:"annotations"`
}

type ResponsesReasoningSummaryPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
	// Annotations is only set for output_text parts carried by stream
	// content_part events; nil keeps summary_text parts unchanged.
	Annotations *[]any `json:"annotations,omitempty"`
}

const (
	BuildInToolWebSearchPreview = "web_search_preview"
	BuildInToolWebSearch        = "web_search"
	BuildInToolFileSearch       = "file_search"
	BuildInToolGoogleSearch     = "google_search"
	BuildInToolImageGeneration  = "image_generation"
)

const (
	BuildInCallWebSearchCall  = "web_search_call"
	BuildInCallFileSearchCall = "file_search_call"
	BuildInCallFunctionCall   = "function_call"
	BuildInCallToolUse        = "tool_use"
)

const (
	ResponsesOutputTypeItemAdded = "response.output_item.added"
	ResponsesOutputTypeItemDone  = "response.output_item.done"
)

// ResponsesStreamResponse 用于处理 /v1/responses 流式响应
type ResponsesStreamResponse struct {
	SequenceNumber *int                     `json:"sequence_number,omitempty"`
	Arguments      *string                  `json:"arguments,omitempty"`
	Input          *string                  `json:"input,omitempty"`
	Name           string                   `json:"name,omitempty"`
	Text           *string                  `json:"text,omitempty"`
	Type           string                   `json:"type"`
	Response       *OpenAIResponsesResponse `json:"response,omitempty"`
	Delta          string                   `json:"delta,omitempty"`
	Item           *ResponsesOutput         `json:"item,omitempty"`
	// - response.function_call_arguments.delta
	// - response.function_call_arguments.done
	OutputIndex  *int                           `json:"output_index,omitempty"`
	ContentIndex *int                           `json:"content_index,omitempty"`
	SummaryIndex *int                           `json:"summary_index,omitempty"`
	ItemID       string                         `json:"item_id,omitempty"`
	Part         *ResponsesReasoningSummaryPart `json:"part,omitempty"`
}

// GetOpenAIError 从动态错误类型中提取OpenAIError结构
func GetOpenAIError(errorField any) *types.OpenAIError {
	if errorField == nil {
		return nil
	}

	switch err := errorField.(type) {
	case types.OpenAIError:
		return &err
	case *types.OpenAIError:
		return err
	case map[string]any:
		// 处理从JSON解析来的map结构
		openaiErr := &types.OpenAIError{}
		if errType, ok := err["type"].(string); ok {
			openaiErr.Type = errType
		}
		if errMsg, ok := err["message"].(string); ok {
			openaiErr.Message = errMsg
		}
		if errParam, ok := err["param"].(string); ok {
			openaiErr.Param = errParam
		}
		if errCode, ok := err["code"]; ok {
			openaiErr.Code = errCode
		}
		return openaiErr
	case string:
		// 处理简单字符串错误
		return &types.OpenAIError{
			Type:    "error",
			Message: err,
		}
	default:
		// 未知类型，尝试转换为字符串
		return &types.OpenAIError{
			Type:    "unknown_error",
			Message: fmt.Sprintf("%v", err),
		}
	}
}
