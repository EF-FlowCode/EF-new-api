package relay

import (
	"errors"
	"net/http"

	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"
)

// newAPIErrorFromParamOverride 按触发方分类参数覆盖失败：条件本身合法、但请求自己的值
// 类型不符时是 400 请求错误，不换渠道重试、也不算渠道错误；其余失败来自渠道的覆盖配置，
// 对所有请求都会失败，仍按渠道错误处理（移植上游 1c63cc8c9）。
func newAPIErrorFromParamOverride(err error) *types.NewAPIError {
	if fixedErr, ok := relaycommon.AsParamOverrideReturnError(err); ok {
		return relaycommon.NewAPIErrorFromParamOverride(fixedErr)
	}
	var valueErr *relaycommon.ParamOverrideRequestValueError
	if errors.As(err, &valueErr) {
		return types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	return types.NewError(err, types.ErrorCodeChannelParamOverrideInvalid, types.ErrOptionWithSkipRetry())
}
