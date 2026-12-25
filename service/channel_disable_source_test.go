package service

import (
	"errors"
	"net/http"
	"testing"

	"eflow.local/new-api/setting/operation_setting"
	"eflow.local/new-api/types"
	"github.com/stretchr/testify/assert"
)

// 自动禁用只对能说明渠道问题的失败生效。new-api 在没有上游应答时自己产生的错误
// 不禁用渠道，即使文本命中禁用关键词；上游凭证错误与渠道错误仍然禁用（移植上游 1c63cc8c9）。
func TestShouldDisableChannelIgnoresLocalErrors(t *testing.T) {
	policy := operation_setting.GetChannelFailurePolicy()
	policy.AutomaticDisableChannelEnabled = true
	policy.AutomaticDisableKeywords = []string{"your credit balance is too low", "permission denied"}
	policy.AutomaticDisableStatusCodes = []operation_setting.StatusCodeRange{{Start: 401, End: 401}}

	upstreamKeyErr := types.WithOpenAIError(types.OpenAIError{Message: "Incorrect API key provided", Type: "invalid_request_error", Code: "invalid_api_key"}, http.StatusUnauthorized)
	for _, tc := range []struct {
		name        string
		err         *types.NewAPIError
		source      string
		wantDisable bool
	}{
		{name: "upstream invalid key", err: upstreamKeyErr, source: "upstream", wantDisable: true},
		{name: "upstream keyword in a 403 response", err: types.NewOpenAIError(errors.New("Permission denied"), types.ErrorCodeBadResponseStatusCode, http.StatusForbidden), source: "upstream", wantDisable: true},
		{name: "upstream keyword in an adaptor-parsed body", err: types.NewError(errors.New("Your credit balance is too low"), types.ErrorCodeBadResponseBody), source: "upstream", wantDisable: true},
		{name: "transport failure", err: types.NewError(errors.New("dial tcp: connection refused"), types.ErrorCodeDoRequestFailed), source: "transport", wantDisable: false},
		{name: "channel key error", err: types.NewError(errors.New("invalid auth"), types.ErrorCodeChannelInvalidKey), source: "channel", wantDisable: true},
		{name: "local 401 from request conversion", err: types.NewErrorWithStatusCode(errors.New("bad image"), types.ErrorCodeConvertRequestFailed, http.StatusUnauthorized), source: "local", wantDisable: false},
		{name: "local error carrying a disable keyword from client input", err: types.NewError(errors.New("fetch https://x.invalid/Permission denied failed"), types.ErrorCodeConvertRequestFailed), source: "local", wantDisable: false},
		{name: "override condition type mismatch", err: types.NewErrorWithStatusCode(errors.New("comparison failed for path temperature"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry()), source: "local", wantDisable: false},
		{name: "local wrapper around an upstream key error", err: types.NewErrorWithStatusCode(upstreamKeyErr, types.ErrorCodeInvalidRequest, http.StatusUnauthorized), source: "upstream", wantDisable: true},
		{name: "client closed request", err: types.NewClientClosedRequestError(errors.New("context canceled")), source: "local", wantDisable: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.source, RelayErrorSource(tc.err))
			assert.Equal(t, tc.wantDisable, ShouldDisableChannelWithPolicy(tc.err, policy))
		})
	}

	policy.AutomaticDisableChannelEnabled = false
	assert.False(t, ShouldDisableChannelWithPolicy(upstreamKeyErr, policy), "自动禁用关闭时一律不禁用")
}
