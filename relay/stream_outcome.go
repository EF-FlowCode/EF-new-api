package relay

import (
	"errors"
	"net/http"

	"eflow.local/new-api/common"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/relay/helper"
	"eflow.local/new-api/service"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
)

// 已经成功写出内容的流不能再返回可重试错误，否则会把已交付部分也退款。
func finishRelayStream(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	if err := service.StreamAbortRetryError(c, info); err != nil {
		return err
	}
	if info.StreamInterruptedAfterOutput(c) {
		msg := common.MessageWithRequestId("upstream stream interrupted", c.GetString(common.RequestIdKey))
		helper.StreamErrorData(c, info.RelayFormat, types.NewErrorWithStatusCode(errors.New(msg), types.ErrorCodeBadResponse, http.StatusBadGateway))
	}
	return nil
}
