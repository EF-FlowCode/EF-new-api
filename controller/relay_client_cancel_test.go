package controller

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/setting/operation_setting"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClientClosedRelayErrorClassification(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upstreamErr := types.NewErrorWithStatusCode(errors.New("do request failed"), types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
	policy := operation_setting.GetChannelFailurePolicy()

	live, _ := gin.CreateTestContext(httptest.NewRecorder())
	live.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	got, gone := clientClosedRelayError(live, upstreamErr)
	require.False(t, gone, "a connected client keeps normal failure handling")
	require.Same(t, upstreamErr, got)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	closed, _ := gin.CreateTestContext(httptest.NewRecorder())
	closed.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil).WithContext(ctx)
	got, gone = clientClosedRelayError(closed, upstreamErr)
	require.True(t, gone)
	require.True(t, types.IsClientClosedRequestError(got))
	require.Equal(t, types.StatusClientClosedRequest, got.StatusCode)
	require.True(t, got.IsSkipRetry())
	require.False(t, types.IsRecordErrorLog(got), "client cancellation is not an error-log entry")
	require.ErrorIs(t, got, upstreamErr.Err, "the cause is kept for the log line")

	_, gone = clientClosedRelayError(closed, nil)
	require.False(t, gone, "success is never reclassified")

	forced := types.NewErrorWithStatusCode(errors.New("x"), types.ErrorCodeChannelNoAvailableKey, http.StatusBadGateway)
	forced.SetForceRetry(true)
	require.True(t, shouldRetry(live, forced, 3, policy))
	require.False(t, shouldRetry(closed, forced, 3, policy), "no retry, not even forced, once the client left")
	require.False(t, shouldRetry(closed, upstreamErr, 3, policy))
}
