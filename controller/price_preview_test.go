package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPricePreviewRule(t *testing.T) {
	sample := pricePreviewRequest{Input: 5000, Output: 1000, Cached: 3000}
	expr := `len < 4096 ? tier("low", p * 2 + c * 6) : tier("high", p * 4 + c * 10 + cr * 1)`
	for _, source := range []string{expr, "v2:(" + expr + ") / 1000000"} {
		result := previewModelPrice(sample, pricePreviewRule{Mode: "tiered_expr", Expression: source})
		require.Empty(t, result.Reason)
		require.Equal(t, "high", result.Tier)
		require.InDelta(t, 0.021, *result.Amount, 1e-9)
	}
	for _, source := range []string{"v2:bad(", "v2:-1", "v2:tier(\"invalid\", p/0)"} {
		require.Equal(t, "invalid", previewModelPrice(sample, pricePreviewRule{Mode: "tiered_expr", Expression: source}).Reason)
	}
	require.Equal(t, "context", previewModelPrice(sample, pricePreviewRule{Mode: "tiered_expr", Expression: `v2:param("mode") == "a" ? 1 : 2`}).Reason)
}

func TestPricePreviewMalformedSourceIsolation(t *testing.T) {
	converted, skipped, err := decodeSyncPricingItems([]byte(`[
 {"model_name":"free","quota_type":1,"model_price":0},
 {"model_name":"missing","quota_type":1},
 {"model_name":"invalid","quota_type":0,"model_ratio":"oops","completion_ratio":1},
 {"model_name":"valid","quota_type":0,"model_ratio":2,"completion_ratio":0},
 {"model_name":"missing-expr","billing_mode":"tiered_expr","quota_type":0,"model_ratio":0,"completion_ratio":0}
 ]`))
	require.NoError(t, err)
	require.Equal(t, []string{"missing", "invalid", "missing-expr"}, skipped)
	require.Equal(t, map[string]any{"free": float64(0)}, converted["model_price"])
	require.Equal(t, map[string]any{"valid": float64(2)}, converted["model_ratio"])
	var dropped []string
	result, err := convertOpenRouterToRatioData(strings.NewReader(`{"data":[{"id":"partial","pricing":{"prompt":"0.1"}},{"id":"free","pricing":{"prompt":"0","completion":"0"}}]}`), &dropped)
	require.NoError(t, err)
	require.Equal(t, []string{"partial"}, dropped)
	require.Equal(t, map[string]any{"free": float64(0)}, result["model_ratio"])
}

func TestPricePreviewMixedBatch(t *testing.T) {
	for _, tc := range []struct {
		input  string
		status int
	}{
		{`{"input":123,"cached":124,"rules":[{"mode":"price","price":1}]}`, 400},
		{`{"input":-1,"rules":[{"mode":"price","price":1}]}`, 400},
		{`{"rules":[{"mode":"price","price":0},{"mode":"price","price":1.5},{"mode":"tiered_expr","expression":"invalid("}]}`, 200},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/option/price-preview", strings.NewReader(tc.input))
		PreviewModelPrices(c)
		require.Equal(t, tc.status, w.Code)
		if tc.status == 200 {
			require.Contains(t, w.Body.String(), `"amount":0`)
			require.Contains(t, w.Body.String(), `"amount":1.5`)
			require.Contains(t, w.Body.String(), `"reason":"invalid"`)
		}
	}
}
