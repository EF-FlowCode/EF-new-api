package dto

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResponsesOutputMarshalKeepsExplicitEmptyContentAndSummary(t *testing.T) {
	data, err := json.Marshal(ResponsesOutput{Type: "message", ID: "msg_1", Status: "in_progress", Role: "assistant", Content: []ResponsesOutputContent{}})
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"message","id":"msg_1","status":"in_progress","role":"assistant","content":[]}`, string(data))

	data, err = json.Marshal(ResponsesOutput{Type: "reasoning", ID: "rs_1", Status: "in_progress", Summary: []ResponsesReasoningSummaryPart{}})
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"reasoning","id":"rs_1","status":"in_progress","summary":[]}`, string(data))

	// summary is required on a reasoning item, so a nil summary is still sent as [].
	data, err = json.Marshal(ResponsesOutput{Type: "reasoning", ID: "rs_2", Status: "in_progress"})
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"reasoning","id":"rs_2","status":"in_progress","summary":[]}`, string(data))

	// nil slices stay omitted so tool call items do not grow content/summary keys.
	data, err = json.Marshal(ResponsesOutput{Type: "function_call", ID: "fc_1", Status: "completed", CallId: "call_1", Name: "f", Arguments: json.RawMessage(`"{}"`)})
	require.NoError(t, err)
	require.Equal(t, `{"type":"function_call","id":"fc_1","status":"completed","call_id":"call_1","name":"f","arguments":"{}"}`, string(data))
}

// TestResponsesOutputJSONMirrorsResponsesOutput guards the custom marshaller
// against drift: every ResponsesOutput field must exist in the wire mirror
// with the same name, order and tag.
func TestResponsesOutputJSONMirrorsResponsesOutput(t *testing.T) {
	src := reflect.TypeOf(ResponsesOutput{})
	wire := reflect.TypeOf(responsesOutputJSON{})
	require.Equal(t, src.NumField(), wire.NumField())
	for i := 0; i < src.NumField(); i++ {
		require.Equal(t, src.Field(i).Name, wire.Field(i).Name)
		require.Equal(t, src.Field(i).Tag, wire.Field(i).Tag)
	}
}

func TestInputTokenDetailsCacheWrite12hTokens(t *testing.T) {
	var usage Usage
	require.NoError(t, json.Unmarshal([]byte(`{"input_tokens":1000,"output_tokens":10,"input_tokens_details":{"cached_tokens":0,"cache_write_tokens":300,"cache_write_tokens_details":{"ttl_30m_tokens":200,"ttl_12h_tokens":100}}}`), &usage))
	require.NotNil(t, usage.InputTokensDetails)
	details := *usage.InputTokensDetails
	require.Equal(t, 100, details.CacheWrite12hTokens())

	clone := details.Clone()
	clone.CacheWriteTokensDetails.TTL12hTokens = 7
	require.Equal(t, 100, details.CacheWriteTokensDetails.TTL12hTokens, "clone must not alias the original")

	// The 12h subset never exceeds the reported cache-write total, and
	// negative upstream values never lower a charge.
	require.Equal(t, 300, InputTokenDetails{CacheWriteTokens: 300, CacheWriteTokensDetails: &CacheWriteTokenDetails{TTL12hTokens: 900}}.CacheWrite12hTokens())
	require.Equal(t, 0, InputTokenDetails{CacheWriteTokens: 300, CacheWriteTokensDetails: &CacheWriteTokenDetails{TTL12hTokens: -5}}.CacheWrite12hTokens())
	require.Equal(t, 0, InputTokenDetails{CacheWriteTokens: 300}.CacheWrite12hTokens())

	require.True(t, HasOpenAIUsageTokens(&Usage{PromptTokensDetails: InputTokenDetails{CacheWriteTokensDetails: &CacheWriteTokenDetails{TTL12hTokens: 1}}}))
}

func TestInputTokenDetailsCachedTokensDetailsKeepPresenceAndClone(t *testing.T) {
	var details InputTokenDetails
	require.NoError(t, json.Unmarshal([]byte(`{"cached_tokens":300,"image_tokens":600,"cached_tokens_details":{"image_tokens":200,"text_tokens":0}}`), &details))
	require.NotNil(t, details.CachedTokensDetails)
	require.Equal(t, 200, *details.CachedTokensDetails.ImageTokens)
	require.Equal(t, 0, *details.CachedTokensDetails.TextTokens, "explicit zero is kept")
	require.Nil(t, details.CachedTokensDetails.AudioTokens, "missing count stays absent")

	clone := details.Clone()
	*clone.CachedTokensDetails.ImageTokens = 1
	require.Equal(t, 200, *details.CachedTokensDetails.ImageTokens, "clone must not alias the original")
}
