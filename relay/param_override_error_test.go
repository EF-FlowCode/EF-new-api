package relay

import (
	"net/http"
	"testing"

	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/service"
	"eflow.local/new-api/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 参数覆盖失败：请求自己的值让合法条件无法比较时是请求错误；规则本身非法、
// 会让渠道上每个请求都失败时是渠道错误（移植上游 1c63cc8c9）。
func TestParamOverrideFailureClassification(t *testing.T) {
	condition := func(mode string, value any) map[string]any {
		return map[string]any{"operations": []any{map[string]any{
			"path": "max_tokens", "mode": "set", "value": 512,
			"conditions": []any{map[string]any{"path": "temperature", "mode": mode, "value": value}},
		}}}
	}
	for _, tc := range []struct {
		name      string
		body      string
		override  map[string]any
		code      types.ErrorCode
		status    int
		source    string
		skipRetry bool
	}{
		{name: "numeric rule meets a string request value", body: `{"temperature":"hot"}`, override: condition("gt", 1), code: types.ErrorCodeInvalidRequest, status: http.StatusBadRequest, source: "local", skipRetry: true},
		{name: "equality rule meets a request value of another type", body: `{"temperature":"1"}`, override: condition("full", 1), code: types.ErrorCodeInvalidRequest, status: http.StatusBadRequest, source: "local", skipRetry: true},
		{name: "numeric rule with a non-numeric rule value", body: `{"temperature":2}`, override: condition("gt", "1"), code: types.ErrorCodeChannelParamOverrideInvalid, status: http.StatusInternalServerError, source: "channel", skipRetry: true},
		{name: "unsupported comparison mode", body: `{"temperature":2}`, override: condition("between", 1), code: types.ErrorCodeChannelParamOverrideInvalid, status: http.StatusInternalServerError, source: "channel", skipRetry: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := relaycommon.ApplyParamOverride([]byte(tc.body), tc.override, nil)
			require.Error(t, err)

			apiErr := newAPIErrorFromParamOverride(err)

			assert.Equal(t, tc.code, apiErr.GetErrorCode())
			assert.Equal(t, tc.status, apiErr.StatusCode)
			assert.Equal(t, tc.source, service.RelayErrorSource(apiErr))
			assert.Equal(t, tc.skipRetry, types.IsSkipRetryError(apiErr))
		})
	}
}

func TestParamOverrideRequestValueErrorKeepsConditionPath(t *testing.T) {
	override := map[string]any{"operations": []any{map[string]any{
		"path": "max_tokens", "mode": "set", "value": 512,
		"conditions": []any{map[string]any{"path": "temperature", "mode": "gte", "value": 0.5}},
	}}}
	_, err := relaycommon.ApplyParamOverride([]byte(`{"temperature":"warm"}`), override, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "comparison failed for path temperature")
}
