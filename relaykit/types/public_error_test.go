package types

import (
	"encoding/json"
	"errors"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestPublicErrorProjection(t *testing.T) {
	for _, e := range []*NewAPIError{
		NewError(errors.New("read tcp [::1]:8080: reset"), ErrorCodeCountTokenFailed),
		WithOpenAIError(OpenAIError{Type: "upstream_error", Message: "failure", Code: map[string]any{"ip": "secret"}, Metadata: json.RawMessage(`{"secret_key":"secret"}`)}, 502),
		WithClaudeError(ClaudeError{Message: "Authorization: Bearer secret", Type: "upstream_error"}, 502),
	} {
		original := e.Error()
		p := e.ForClient("req-12")
		for _, out := range []any{p.ToOpenAIError(), p.ToClaudeError()} {
			raw, err := json.Marshal(out)
			require.NoError(t, err)
			require.NotContains(t, string(raw), "secret")
			require.NotContains(t, string(raw), "8080")
			require.Contains(t, string(raw), "req-12")
		}
		require.Equal(t, original, e.Error())
	}
}
