package gemini

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/pkg/billingexpr"
	relaycommon "eflow.local/new-api/relay/common"
	relayconstant "eflow.local/new-api/relay/constant"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// eflow: Imagen 按次定价按实际出图张数结算（参考上游 b373c5fee），多出的图不加收。
func TestImagenSettlementUsesDeliveredImages(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const image = `{"mimeType":"image/png","bytesBase64Encoded":"YQ=="}`
	const filtered = `{"raiFilteredReason":"blocked by policy"}`
	for _, tc := range []struct {
		name                        string
		mode                        string
		predictions                 string
		requested, returned, billed int
	}{
		{"filtered and blank", "", image + `,` + filtered + `,{}`, 3, 1, 1},
		{"all filtered", "", filtered + `,` + filtered, 2, 0, 0},
		{"same count", "", image + `,` + image, 2, 2, 2},
		{"extra", "", image + `,` + image + `,` + image, 2, 3, 2},
		{"token priced", "token", image, 3, -1, 3},
		{"expression priced", "expression", image, 3, -1, 3},
		{"client gone", "cancelled", image, 3, -1, 3},
		{"not an image endpoint", "chat", image, 3, -1, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
			info := &relaycommon.RelayInfo{
				RelayMode:   relayconstant.RelayModeImagesGenerations,
				ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "imagen-4.0-generate-001"},
				PriceData:   types.PriceData{UsePrice: tc.mode != "token", OtherRatios: map[string]float64{"n": float64(tc.requested), "quality": 2}},
			}
			switch tc.mode {
			case "expression":
				info.TieredBillingSnapshot = &billingexpr.BillingSnapshot{}
			case "cancelled":
				ctx, cancel := context.WithCancel(c.Request.Context())
				cancel()
				c.Request = c.Request.WithContext(ctx)
			case "chat":
				info.RelayMode = relayconstant.RelayModeChatCompletions
			}
			body := `{"predictions":[` + tc.predictions + `]}`
			usage, apiErr := (&Adaptor{}).DoResponse(c, &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, info)
			require.Nil(t, apiErr)
			require.Equal(t, float64(tc.billed), info.PriceData.OtherRatios["n"])
			require.Equal(t, 2.0, info.PriceData.OtherRatios["quality"])
			if tc.returned < 0 {
				require.Nil(t, info.ImageSettlement)
				return
			}
			require.Equal(t, &relaycommon.ImageSettlement{Requested: tc.requested, Returned: tc.returned, Billed: tc.billed}, info.ImageSettlement)
			require.Equal(t, 258*tc.returned, usage.(*dto.Usage).TotalTokens)
			reason := common.GetContextKeyString(c, constant.ContextKeyAdminRejectReason)
			if tc.name == "all filtered" {
				// 成功的空结果：不计费，也不报错触发换渠道重试；原因只给管理员。
				require.Equal(t, http.StatusOK, w.Code)
				require.Contains(t, w.Body.String(), `"data":[]`)
				require.NotContains(t, w.Body.String(), "blocked by policy")
				require.Contains(t, reason, "blocked by policy")
			} else {
				require.Empty(t, reason)
			}
		})
	}
}
