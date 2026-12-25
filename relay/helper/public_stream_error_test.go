package helper

import (
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPublicStreamErrorRedactsAndRetainsRequestID(t *testing.T) {
	for _, format := range []types.RelayFormat{types.RelayFormatClaude, types.RelayFormatOpenAI} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
		c.Set(common.RequestIdKey, "req-stream")
		upstream := types.WithOpenAIError(types.OpenAIError{Message: "dial tcp private-service:8080: denied", Type: "upstream_error", Code: "transport"}, 502)
		StreamErrorData(c, format, upstream)
		require.Contains(t, rec.Body.String(), "req-stream")
		require.Contains(t, rec.Body.String(), "Network connection failed")
		require.NotContains(t, rec.Body.String(), "private-service")
		require.Contains(t, upstream.Error(), "private-service")
	}
}
