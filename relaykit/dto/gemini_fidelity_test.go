package dto

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGeminiDTOKeepsToolsAndGroundingFields(t *testing.T) {
	tools := `[{"googleMaps":{"enableWidget":true}},{"fileSearch":{"fileSearchStoreNames":["s1"]}},{"computerUse":{"environment":"ENVIRONMENT_BROWSER"}}]`
	var decodedTools []GeminiChatTool
	require.NoError(t, json.Unmarshal([]byte(tools), &decodedTools))
	out, err := json.Marshal(decodedTools)
	require.NoError(t, err)
	require.JSONEq(t, tools, string(out))

	grounding := `{"webSearchQueries":["q"],"groundingChunks":[{"web":{"uri":"https://example.com"}}],"groundingSupports":[{"segment":{"text":"a"}}],"searchEntryPoint":{"renderedContent":"<div/>"}}`
	var metadata GeminiGroundingMetadata
	require.NoError(t, json.Unmarshal([]byte(grounding), &metadata))
	out, err = json.Marshal(metadata)
	require.NoError(t, err)
	require.JSONEq(t, grounding, string(out))

	call := `{"id":"fc_1","name":"lookup","args":{"q":"x"},"partialArgs":[{"jsonPath":"$.q","stringValue":"x","willContinue":true}],"willContinue":true}`
	var functionCall FunctionCall
	require.NoError(t, json.Unmarshal([]byte(call), &functionCall))
	out, err = json.Marshal(functionCall)
	require.NoError(t, err)
	require.JSONEq(t, call, string(out))
}

func TestGeminiDTOKeepsArgonContinuationAndMediaProcessing(t *testing.T) {
	camel := `{"contents":[{"role":"user","parts":[{"text":"hi","mediaProcessing":{"mode":"fast"}}]}],"generationConfig":{"mediaProcessing":{"mode":"full"}},"continuationToken":"tok"}`
	var request GeminiChatRequest
	require.NoError(t, json.Unmarshal([]byte(camel), &request))
	out, err := json.Marshal(request)
	require.NoError(t, err)
	require.JSONEq(t, camel, string(out))

	snake := `{"contents":[{"role":"user","parts":[{"text":"hi","media_processing":{"mode":"fast"}}]}],"generationConfig":{"media_processing":{"mode":"full"}},"continuation_token":"tok"}`
	var snakeRequest GeminiChatRequest
	require.NoError(t, json.Unmarshal([]byte(snake), &snakeRequest))
	out, err = json.Marshal(snakeRequest)
	require.NoError(t, err)
	require.JSONEq(t, camel, string(out))

	var candidate GeminiChatCandidate
	require.NoError(t, json.Unmarshal([]byte(`{"content":{"parts":[]},"finishReason":"CONTINUATION","continuationToken":{"t":1}}`), &candidate))
	require.JSONEq(t, `{"t":1}`, string(candidate.ContinuationToken))
}
