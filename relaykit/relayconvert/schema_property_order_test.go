package relayconvert

import (
	"context"
	"encoding/json"
	"testing"

	"eflow.local/new-api/relaykit/dto"
	"eflow.local/new-api/relaykit/relayconvert/convmeta"
	"eflow.local/new-api/relaykit/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Structured outputs and tool arguments are generated in schema property
// order, so every conversion must keep the order the client wrote. The
// properties below are deliberately not in alphabetical order: a schema that
// went through a decoded map would come out as answer, reasoning, zeta.
const orderedToolSchema = `{"type":"object","properties":{"zeta":{"type":"string"},"reasoning":{"type":"string"},"answer":{"type":"string"}},"required":["zeta","reasoning","answer"]}`

var orderedProperties = []string{"zeta", "reasoning", "answer"}

// schemaPropertyOrder returns the keys of the properties object at path.
func schemaPropertyOrder(t *testing.T, encoded []byte, path string) []string {
	t.Helper()
	properties := gjson.GetBytes(encoded, path)
	require.True(t, properties.IsObject(), "%s is not an object in %s", path, encoded)
	keys := make([]string, 0)
	properties.ForEach(func(key, _ gjson.Result) bool {
		keys = append(keys, key.String())
		return true
	})
	return keys
}

func encodeConverted(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	return encoded
}

func decodeChatRequest(t *testing.T, body string) *dto.GeneralOpenAIRequest {
	t.Helper()
	var request dto.GeneralOpenAIRequest
	require.NoError(t, json.Unmarshal([]byte(body), &request))
	return &request
}

func orderedChatBody() string {
	return `{"model":"test-model","max_tokens":256,"messages":[{"role":"user","content":"hi"}],` +
		`"tools":[{"type":"function","function":{"name":"answer","parameters":` + orderedToolSchema + `}}],` +
		`"response_format":{"type":"json_schema","json_schema":{"name":"out","strict":true,"schema":` + orderedToolSchema + `}}}`
}

func TestSchemaPropertyOrderChatToClaude(t *testing.T) {
	meta := &convmeta.Values{ConversionChain: []types.RelayFormat{types.RelayFormatOpenAI}}
	result, err := ConvertRequest(context.Background(), meta, types.RelayFormatClaude, decodeChatRequest(t, orderedChatBody()))
	require.NoError(t, err)
	encoded := encodeConverted(t, result.Value)

	assert.Equal(t, orderedProperties, schemaPropertyOrder(t, encoded, "tools.0.input_schema.properties"))
	assert.Equal(t, []string{"type", "properties", "required"}, schemaPropertyOrder(t, encoded, "tools.0.input_schema"))
}

func TestSchemaPropertyOrderChatToClaudeAddsMissingTypeAfterClientMembers(t *testing.T) {
	body := `{"model":"test-model","max_tokens":256,"messages":[{"role":"user","content":"hi"}],` +
		`"tools":[{"type":"function","function":{"name":"answer","parameters":{"properties":{"zeta":{"type":"string"},"answer":{"type":"string"}}}}}]}`
	meta := &convmeta.Values{ConversionChain: []types.RelayFormat{types.RelayFormatOpenAI}}
	result, err := ConvertRequest(context.Background(), meta, types.RelayFormatClaude, decodeChatRequest(t, body))
	require.NoError(t, err)
	encoded := encodeConverted(t, result.Value)

	assert.Equal(t, []string{"zeta", "answer"}, schemaPropertyOrder(t, encoded, "tools.0.input_schema.properties"))
	assert.Equal(t, "object", gjson.GetBytes(encoded, "tools.0.input_schema.type").String())
}

func TestSchemaPropertyOrderChatToGeminiJSONSchema(t *testing.T) {
	// A type array does not fit Gemini's typed Schema, so the schema goes
	// unchanged in parametersJsonSchema / responseJsonSchema.
	schema := `{"type":"object","properties":{"zeta":{"type":["string","null"]},"reasoning":{"type":"string"},"answer":{"type":"string"}}}`
	body := `{"model":"gemini-3.7-flash","messages":[{"role":"user","content":"hi"}],` +
		`"tools":[{"type":"function","function":{"name":"answer","parameters":` + schema + `}}],` +
		`"response_format":{"type":"json_schema","json_schema":{"name":"out","schema":` + schema + `}}}`
	result, err := ConvertRequest(context.Background(), geminiJSONSchemaMeta(true), types.RelayFormatGemini, decodeChatRequest(t, body))
	require.NoError(t, err)
	encoded := encodeConverted(t, result.Value)

	assert.Equal(t, orderedProperties, schemaPropertyOrder(t, encoded, "tools.0.functionDeclarations.0.parametersJsonSchema.properties"))
	assert.Equal(t, orderedProperties, schemaPropertyOrder(t, encoded, "generationConfig.responseJsonSchema.properties"))
}

func TestSchemaPropertyOrderChatToResponses(t *testing.T) {
	meta := &convmeta.Values{ConversionChain: []types.RelayFormat{types.RelayFormatOpenAI}}
	result, err := ConvertRequest(context.Background(), meta, types.RelayFormatOpenAIResponses, decodeChatRequest(t, orderedChatBody()))
	require.NoError(t, err)
	encoded := encodeConverted(t, result.Value)

	assert.Equal(t, orderedProperties, schemaPropertyOrder(t, encoded, "tools.0.parameters.properties"))
	assert.Equal(t, orderedProperties, schemaPropertyOrder(t, encoded, "text.format.schema.properties"))
}

func TestSchemaPropertyOrderResponsesToChat(t *testing.T) {
	request := &dto.OpenAIResponsesRequest{
		Model: "test-model",
		Input: json.RawMessage(`"hi"`),
		// The custom tool is rewritten as a function; the client's function
		// tool next to it keeps its bytes.
		Tools: json.RawMessage(`[{"type":"function","name":"answer","parameters":` + orderedToolSchema + `},{"type":"custom","name":"exec"}]`),
		Text:  json.RawMessage(`{"format":{"type":"json_schema","name":"out","schema":` + orderedToolSchema + `}}`),
	}
	meta := &convmeta.Values{ConversionChain: []types.RelayFormat{types.RelayFormatOpenAIResponses}}
	result, err := ConvertRequest(context.Background(), meta, types.RelayFormatOpenAI, request)
	require.NoError(t, err)
	encoded := encodeConverted(t, result.Value)

	assert.Equal(t, orderedProperties, schemaPropertyOrder(t, encoded, "tools.0.function.parameters.properties"))
	assert.Equal(t, "exec", gjson.GetBytes(encoded, "tools.1.function.name").String())
	assert.Equal(t, orderedProperties, schemaPropertyOrder(t, encoded, "response_format.json_schema.schema.properties"))
}

func TestSchemaPropertyOrderResponsesToClaude(t *testing.T) {
	request := &dto.OpenAIResponsesRequest{
		Model: "claude-test",
		Input: json.RawMessage(`"hi"`),
		Tools: json.RawMessage(`[{"type":"function","name":"answer","parameters":` + orderedToolSchema + `}]`),
	}
	meta := &convmeta.Values{
		ConversionChain: []types.RelayFormat{types.RelayFormatOpenAIResponses},
		Options:         &convmeta.Options{Claude: convmeta.ClaudeOptions{DefaultMaxTokens: func(string) int { return 1024 }}},
	}
	result, err := ConvertRequest(context.Background(), meta, types.RelayFormatClaude, request)
	require.NoError(t, err)
	encoded := encodeConverted(t, result.Value)

	assert.Equal(t, orderedProperties, schemaPropertyOrder(t, encoded, "tools.0.input_schema.properties"))
}

// Claude 拒绝 input_schema 顶层的 oneOf/anyOf/allOf（Codex Desktop 的 automation_update 工具会触发 400），
// Responses / Chat → Claude 都要展开成一个 object schema。
func TestTopLevelSchemaUnionIsFlattenedForClaude(t *testing.T) {
	const unionSchema = `{"oneOf":[` +
		`{"type":"object","properties":{"id":{"type":"string"},"prompt":{"type":"string"}},"required":["id","prompt"]},` +
		`{"type":"object","properties":{"id":{"type":"string"},"paused":{"type":"boolean"}},"required":["id","paused"]}]}`
	const want = `{"type":"object","properties":{"id":{"type":"string"},"prompt":{"type":"string"},"paused":{"type":"boolean"}},"required":["id"]}`

	t.Run("responses", func(t *testing.T) {
		request := &dto.OpenAIResponsesRequest{
			Model: "claude-test",
			Input: json.RawMessage(`"hi"`),
			Tools: json.RawMessage(`[{"type":"function","name":"automation_update","parameters":` + unionSchema + `}]`),
		}
		meta := &convmeta.Values{
			ConversionChain: []types.RelayFormat{types.RelayFormatOpenAIResponses},
			Options:         &convmeta.Options{Claude: convmeta.ClaudeOptions{DefaultMaxTokens: func(string) int { return 1024 }}},
		}
		result, err := ConvertRequest(context.Background(), meta, types.RelayFormatClaude, request)
		require.NoError(t, err)
		encoded := encodeConverted(t, result.Value)
		assert.JSONEq(t, want, gjson.GetBytes(encoded, "tools.0.input_schema").Raw)
	})

	t.Run("chat", func(t *testing.T) {
		body := `{"model":"claude-test","max_tokens":256,"messages":[{"role":"user","content":"hi"}],` +
			`"tools":[{"type":"function","function":{"name":"automation_update","parameters":` + unionSchema + `}}]}`
		meta := &convmeta.Values{ConversionChain: []types.RelayFormat{types.RelayFormatOpenAI}}
		result, err := ConvertRequest(context.Background(), meta, types.RelayFormatClaude, decodeChatRequest(t, body))
		require.NoError(t, err)
		encoded := encodeConverted(t, result.Value)
		assert.JSONEq(t, want, gjson.GetBytes(encoded, "tools.0.input_schema").Raw)
	})
}

func TestSchemaPropertyOrderClaudeToChat(t *testing.T) {
	var request dto.ClaudeRequest
	require.NoError(t, json.Unmarshal([]byte(`{"model":"claude-test","max_tokens":256,"messages":[{"role":"user","content":"hi"}],`+
		`"tools":[{"name":"answer","input_schema":`+orderedToolSchema+`}]}`), &request))
	meta := &convmeta.Values{ConversionChain: []types.RelayFormat{types.RelayFormatClaude}}
	result, err := ConvertRequest(context.Background(), meta, types.RelayFormatOpenAI, &request)
	require.NoError(t, err)
	encoded := encodeConverted(t, result.Value)

	assert.Equal(t, orderedProperties, schemaPropertyOrder(t, encoded, "tools.0.function.parameters.properties"))
}

func TestSchemaPropertyOrderGeminiToChat(t *testing.T) {
	var request dto.GeminiChatRequest
	require.NoError(t, json.Unmarshal([]byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}],`+
		`"tools":[{"functionDeclarations":[{"name":"answer","parameters":`+orderedToolSchema+`}]}]}`), &request))
	meta := &convmeta.Values{ConversionChain: []types.RelayFormat{types.RelayFormatGemini}, UpstreamModelName: "test-model"}
	result, err := ConvertRequest(context.Background(), meta, types.RelayFormatOpenAI, &request)
	require.NoError(t, err)
	encoded := encodeConverted(t, result.Value)

	assert.Equal(t, orderedProperties, schemaPropertyOrder(t, encoded, "tools.0.function.parameters.properties"))
}

// A request relayed to an OpenAI-compatible upstream is decoded and encoded
// again; the schema bytes must come out as the client sent them.
func TestSchemaPropertyOrderOpenAIPassThrough(t *testing.T) {
	encoded := encodeConverted(t, decodeChatRequest(t, orderedChatBody()))

	assert.Equal(t, orderedProperties, schemaPropertyOrder(t, encoded, "tools.0.function.parameters.properties"))
	assert.Equal(t, orderedProperties, schemaPropertyOrder(t, encoded, "response_format.json_schema.schema.properties"))
}

func TestSchemaPropertyOrderClaudePassThrough(t *testing.T) {
	var request dto.ClaudeRequest
	require.NoError(t, json.Unmarshal([]byte(`{"model":"claude-test","max_tokens":256,"messages":[{"role":"user","content":"hi"}],`+
		`"tools":[{"name":"answer","input_schema":`+orderedToolSchema+`}]}`), &request))
	request.AddTool(&dto.ClaudeWebSearchTool{Type: "web_search_20250305", Name: "web_search"})
	encoded := encodeConverted(t, &request)

	assert.Equal(t, orderedProperties, schemaPropertyOrder(t, encoded, "tools.0.input_schema.properties"))
	assert.Equal(t, "web_search", gjson.GetBytes(encoded, "tools.1.name").String())
}

func TestClaudeRequestNullToolsStayAbsent(t *testing.T) {
	var request dto.ClaudeRequest
	require.NoError(t, json.Unmarshal([]byte(`{"model":"claude-test","tools":null}`), &request))
	assert.Nil(t, request.Tools)
	assert.Nil(t, request.GetTools())
}

func TestFunctionRequestNullParametersStayAbsent(t *testing.T) {
	var function dto.FunctionRequest
	require.NoError(t, json.Unmarshal([]byte(`{"name":"f","parameters":null}`), &function))
	assert.Nil(t, function.Parameters)
	assert.JSONEq(t, `{"name":"f"}`, string(encodeConverted(t, function)))
}
