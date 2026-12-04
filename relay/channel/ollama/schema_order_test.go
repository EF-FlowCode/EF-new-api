package ollama

import (
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// Ollama fills a format schema and tool arguments in schema property order,
// so both reach it as the client wrote them.
func TestOpenAIChatToOllamaKeepsSchemaPropertyOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	schema := `{"type":"object","properties":{"zeta":{"type":"string"},"answer":{"type":"string"}}}`
	var request dto.GeneralOpenAIRequest
	require.NoError(t, common.Unmarshal([]byte(`{"model":"llama3.1","messages":[{"role":"user","content":"hi"}],`+
		`"tools":[{"type":"function","function":{"name":"answer","parameters":`+schema+`}},{"type":"function","function":{"name":"noop"}}],`+
		`"response_format":{"type":"json_schema","json_schema":{"name":"out","schema":`+schema+`}}}`), &request))

	converted, err := openAIChatToOllamaChat(c, &request)
	require.NoError(t, err)
	encoded, err := common.Marshal(converted)
	require.NoError(t, err)

	require.Contains(t, string(encoded), `"format":`+schema)
	require.Contains(t, string(encoded), `"parameters":`+schema)
	require.Contains(t, string(encoded), `{"name":"noop"}`, "a tool without parameters leaves them out")
}
