package service

import (
	"net/http/httptest"
	"testing"

	relaycommon "eflow.local/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// 思考参数冲突按上游口径（8a11b4305）消解后，标记只进 admin_info，不暴露给普通用户字段。
func TestGenerateTextOtherInfoRecordsReasoningAdjustmentsForAdmins(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)

	info := &relaycommon.RelayInfo{ReasoningAdjustments: []string{"native_overrode_standard"}, ChannelMeta: &relaycommon.ChannelMeta{}}
	other := GenerateTextOtherInfo(c, info, 1, 1, 1, 0, 0, 0, 1)
	adminInfo, ok := other["admin_info"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, []string{"native_overrode_standard"}, adminInfo["reasoning_adjustments"])
	require.NotContains(t, other, "reasoning_adjustments")

	other = GenerateTextOtherInfo(c, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{}}, 1, 1, 1, 0, 0, 0, 1)
	adminInfo, ok = other["admin_info"].(map[string]any)
	require.True(t, ok)
	require.NotContains(t, adminInfo, "reasoning_adjustments")
}
