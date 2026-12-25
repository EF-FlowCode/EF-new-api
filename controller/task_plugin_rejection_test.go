package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// An upstream refusal of the channel's own credentials or balance must not
// reach the caller as 401/402/403: clients renew their token and resubmit.
func TestRespondTaskErrorMapsRejectedChannelAuthStatus(t *testing.T) {
	for _, tc := range []struct {
		code       string
		status     int
		wantStatus int
	}{
		{"plugin_submission_rejected", http.StatusUnauthorized, http.StatusBadGateway},
		{"plugin_submission_rejected", http.StatusPaymentRequired, http.StatusBadGateway},
		{"plugin_submission_rejected", http.StatusForbidden, http.StatusBadGateway},
		{"plugin_submission_rejected", http.StatusServiceUnavailable, http.StatusServiceUnavailable},
		{"plugin_submission_rejected", http.StatusBadRequest, http.StatusBadRequest},
		{"some_other_error", http.StatusUnauthorized, http.StatusUnauthorized},
	} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("POST", "/doubao/api/v3/contents/generations/tasks", nil)
		respondTaskError(c, &dto.TaskError{Code: tc.code, StatusCode: tc.status, Message: "rejected", Data: map[string]any{"task_id": "task1"}})
		require.Equal(t, tc.wantStatus, rec.Code, "%s %d", tc.code, tc.status)
		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Equal(t, tc.code, body["code"])
		require.Equal(t, map[string]any{"task_id": "task1"}, body["data"])
	}
}
