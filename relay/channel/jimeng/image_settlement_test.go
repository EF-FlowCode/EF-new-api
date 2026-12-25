package jimeng

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	relaycommon "eflow.local/new-api/relay/common"
	relayconstant "eflow.local/new-api/relay/constant"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// eflow: 即梦请求不带 n，按次定价按实际出图张数结算（参考上游 b373c5fee）。
func TestJimengSettlementUsesDeliveredImages(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, data                  string
		requested, returned, billed int
	}{
		{"fewer urls", `{"image_urls":["https://example.invalid/1",""]}`, 3, 1, 1},
		{"extra", `{"binary_data_base64":["YQ==","Yg=="]}`, 1, 2, 1},
		{"both representations", `{"image_urls":["https://example.invalid/1"],"binary_data_base64":["YQ=="]}`, 2, 1, 1},
		{"empty", `{}`, 2, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
			info := &relaycommon.RelayInfo{
				RelayMode: relayconstant.RelayModeImagesGenerations,
				StartTime: time.Now(),
				PriceData: types.PriceData{UsePrice: true, OtherRatios: map[string]float64{"n": float64(tc.requested)}},
			}
			body := `{"code":10000,"data":` + tc.data + `}`
			_, apiErr := (&Adaptor{}).DoResponse(c, &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, info)
			require.Nil(t, apiErr)
			require.Equal(t, float64(tc.billed), info.PriceData.OtherRatios["n"])
			require.Equal(t, &relaycommon.ImageSettlement{Requested: tc.requested, Returned: tc.returned, Billed: tc.billed}, info.ImageSettlement)
			if tc.returned == 0 {
				require.Contains(t, w.Body.String(), `"data":[]`)
			}
		})
	}
}
