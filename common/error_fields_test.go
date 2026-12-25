package common

import (
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestPublicErrorFields(t *testing.T) {
	raw := `{"total":9007199254740993,"url":"https://configured.example/file","stream_status":{"end_error":"read tcp 10.0.0.1:1234: reset","errors":["authorization: Bearer dummy-value","normal"]},"error":{"api_key":"dummy-value","port":7272},"result":"https://assets.example/file"}`
	out := PublicErrorFieldsJSON(raw)
	require.True(t, json.Valid([]byte(out)), out)
	for _, secret := range []string{"dummy-value", "10.0.0.1", "7272"} {
		require.NotContains(t, out, secret)
	}
	for _, normal := range []string{"normal", "9007199254740993", "https://configured.example/file", "https://assets.example/file"} {
		require.Contains(t, out, normal)
	}
	require.Equal(t, out, PublicErrorFieldsJSON(out))
}

func TestPublicErrorPreserveIDAndMessage(t *testing.T) {
	for _, e := range []error{&url.Error{Op: "Post", URL: "https://user:private@host.test", Err: errors.New("closed")}, NewMessage("Bad {{value}}", map[string]any{"value": "Bearer private"})} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("GET", "/", nil)
		c.Set(RequestIdKey, "req-7")
		ApiErrorStatus(c, 400, e, gin.H{"detail": "api_key=private"})
		require.Equal(t, 400, rec.Code)
		require.Contains(t, rec.Body.String(), "req-7")
		require.Contains(t, rec.Body.String(), "message_key")
		require.NotContains(t, rec.Body.String(), "private")
	}
}

func TestPublicErrorRetainsCommittedResult(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	original := NewMessage("Already saved, cache error: {{error}}", map[string]any{"error": "dial tcp 10.0.0.1:3000: connection refused"})
	ApiError(c, original)
	require.Contains(t, w.Body.String(), "Already saved, cache error: {{error}}")
	require.Contains(t, w.Body.String(), "Already saved, cache error: Network connection failed")
	require.NotContains(t, w.Body.String(), "10.0.0.1")
	require.Contains(t, original.Error(), "10.0.0.1")
}
