package gemini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newGeminiEmbeddingTestContext(t *testing.T) (*gin.Context, *relaycommon.RelayInfo) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/embeddings", nil)
	info := &relaycommon.RelayInfo{
		RelayFormat:     types.RelayFormatOpenAI,
		OriginModelName: "gemini-embedding-001",
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "gemini-embedding-001",
		},
	}
	info.SetEstimatePromptTokens(3)
	return c, info
}

func geminiEmbeddingResponse(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestGeminiEmbeddingHandlerBillsUpstreamUsageMetadata(t *testing.T) {
	c, info := newGeminiEmbeddingTestContext(t)
	usage, apiErr := GeminiEmbeddingHandler(c, info, geminiEmbeddingResponse(`{"embeddings":[{"values":[0.1,0.2]}],"usageMetadata":{"promptTokenCount":42,"promptTokenDetails":[{"modality":"TEXT","tokenCount":40},{"modality":"IMAGE","tokenCount":2}]}}`))
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	require.Equal(t, 42, usage.PromptTokens)
	require.Equal(t, 42, usage.TotalTokens)
	require.Equal(t, 0, usage.CompletionTokens)
	require.Equal(t, 40, usage.PromptTokensDetails.TextTokens)
	require.Equal(t, 2, usage.PromptTokensDetails.ImageTokens)
}

func TestGeminiEmbeddingHandlerFallsBackToEstimateWithoutUsageMetadata(t *testing.T) {
	c, info := newGeminiEmbeddingTestContext(t)
	usage, apiErr := GeminiEmbeddingHandler(c, info, geminiEmbeddingResponse(`{"embeddings":[{"values":[0.1]}]}`))
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	require.Equal(t, 3, usage.PromptTokens)
}

func TestNativeGeminiEmbeddingHandlerBillsUpstreamUsageMetadata(t *testing.T) {
	c, info := newGeminiEmbeddingTestContext(t)
	usage, apiErr := NativeGeminiEmbeddingHandler(c, geminiEmbeddingResponse(`{"embedding":{"values":[0.1]},"usageMetadata":{"promptTokenCount":17}}`), info)
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	require.Equal(t, 17, usage.PromptTokens)
	require.Equal(t, 17, usage.TotalTokens)

	c, info = newGeminiEmbeddingTestContext(t)
	info.IsGeminiBatchEmbedding = true
	usage, apiErr = NativeGeminiEmbeddingHandler(c, geminiEmbeddingResponse(`{"embeddings":[{"values":[0.1]},{"values":[0.2]}],"usageMetadata":{"promptTokenCount":25}}`), info)
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	require.Equal(t, 25, usage.PromptTokens)

	c, info = newGeminiEmbeddingTestContext(t)
	usage, apiErr = NativeGeminiEmbeddingHandler(c, geminiEmbeddingResponse(`{"embedding":{"values":[0.1]}}`), info)
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	require.Equal(t, 3, usage.PromptTokens)
}
