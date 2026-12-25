package openai

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"eflow.local/new-api/pkg/billingexpr"
	relayconstant "eflow.local/new-api/relay/constant"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type cancelImageWriter struct {
	gin.ResponseWriter
	cancel context.CancelFunc
}

func (w cancelImageWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.cancel()
	return n, err
}

func TestImageSettlementClientDisconnectAfterFirstFrame(t *testing.T) {
	c, w, info := newPendingStreamInfo(t, "/v1/images/generations", types.RelayFormatOpenAIImage)
	info.RelayMode = relayconstant.RelayModeImagesGenerations
	info.PriceData = types.PriceData{UsePrice: true, OtherRatios: map[string]float64{"n": 3}}
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	c.Request = c.Request.WithContext(ctx)
	c.Writer = cancelImageWriter{c.Writer, cancel}
	body := "data: " + `{"type":"image_generation.completed","b64_json":"YQ=="}` + "\n\ndata: [DONE]\n\n"
	_, err := OaiImageStreamHandler(c, info, &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))})
	require.Nil(t, err)
	require.Contains(t, w.Body.String(), "YQ==")
	require.ErrorIs(t, ctx.Err(), context.Canceled)
	require.Nil(t, info.ImageSettlement)
	require.Equal(t, 3.0, info.PriceData.OtherRatios["n"])
}

func TestImageSettlementJSON(t *testing.T) {
	for _, tc := range []struct {
		name, body        string
		requested, billed int
	}{
		{"fewer", `{"data":[{"url":"a"},{"url":"b"},{}]}`, 4, 2},
		{"extra", `{"data":[{"url":"a"},{"url":"b"},{"url":"c"}]}`, 2, 2},
		{"empty", `{"data":[],"usage":{"input_tokens":15}}`, 2, 0},
		{"blank", `{"data":[{"url":""},{"b64_json":"  "}]}`, 2, 0},
		{"dual fields", `{"data":{"url":"a","b64_json":"YQ=="}}`, 3, 1},
		{"paired entries", `{"data":[{"url":"a"},{"b64_json":"YQ=="}]}`, 3, 1},
		{"unknown envelope", `{"result":{"images":2}}`, 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, w, info := newPendingStreamInfo(t, "/v1/images/generations", types.RelayFormatOpenAIImage)
			info.IsStream = false
			info.RelayMode = relayconstant.RelayModeImagesGenerations
			info.PriceData = types.PriceData{UsePrice: true, OtherRatios: map[string]float64{"n": float64(tc.requested), "quality": 2}}
			resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tc.body))}
			_, err := OpenaiHandlerWithUsage(c, info, resp)
			require.Nil(t, err)
			require.Equal(t, tc.body, w.Body.String())
			require.Equal(t, float64(tc.billed), info.PriceData.OtherRatios["n"])
			require.Equal(t, 2., info.PriceData.OtherRatios["quality"])
			if tc.name == "unknown envelope" {
				require.Nil(t, info.ImageSettlement)
			} else {
				require.NotNil(t, info.ImageSettlement)
				require.Equal(t, tc.requested, info.ImageSettlement.Requested)
				require.Equal(t, tc.billed, info.ImageSettlement.Billed)
				if tc.name == "extra" {
					require.Equal(t, 3, info.ImageSettlement.Returned)
				}
			}
		})
	}
}

func TestImageSettlementStream(t *testing.T) {
	for _, tc := range []struct {
		name              string
		requested, billed int
		events            []string
	}{
		{"preview excluded", 3, 1, []string{`{"type":"image_edit.partial_image","b64_json":"x"}`, `{"type":"image_edit.completed","url":"a","b64_json":"a"}`}},
		{"error after image", 3, 3, []string{`{"type":"image_edit.completed","url":"a"}`, `{"type":"error","message":"stopped"}`}},
		{"only preview", 2, 2, []string{`{"type":"image_edit.partial_image","b64_json":"x"}`}},
		{"bad event", 2, 2, []string{`{"type":"image_edit.completed","url":"a"}`, `{broken`}},
		{"empty completed", 2, 0, []string{`{"type":"image_edit.completed","b64_json":""}`}},
		{"extra", 1, 1, []string{`{"type":"image_edit.completed","url":"a"}`, `{"type":"image_edit.completed","url":"b"}`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _, info := newPendingStreamInfo(t, "/v1/images/edits", types.RelayFormatOpenAIImage)
			info.RelayMode = relayconstant.RelayModeImagesEdits
			info.PriceData = types.PriceData{UsePrice: true, OtherRatios: map[string]float64{"n": float64(tc.requested)}}
			body := "data: " + strings.Join(tc.events, "\n\ndata: ") + "\n\ndata: [DONE]\n\n"
			_, err := OaiImageStreamHandler(c, info, &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))})
			require.Nil(t, err)
			require.Equal(t, float64(tc.billed), info.PriceData.OtherRatios["n"])
		})
	}
}

func TestImageSettlementGuards(t *testing.T) {
	for _, mode := range []string{"edit", "token", "expression", "cancelled", "unrelated"} {
		t.Run(mode, func(t *testing.T) {
			c, _, info := newPendingStreamInfo(t, "/v1/images/edits", types.RelayFormatOpenAIImage)
			info.IsStream = false
			info.RelayMode = relayconstant.RelayModeImagesEdits
			info.PriceData = types.PriceData{UsePrice: mode != "token", OtherRatios: map[string]float64{"n": 3}}
			switch mode {
			case "expression":
				info.TieredBillingSnapshot = &billingexpr.BillingSnapshot{}
			case "cancelled":
				ctx, cancel := context.WithCancel(c.Request.Context())
				cancel()
				c.Request = c.Request.WithContext(ctx)
			case "unrelated":
				info.RelayMode = relayconstant.RelayModeChatCompletions
			}
			body := `{"data":[{"b64_json":"YQ=="}],"usage":{"input_tokens":11,"output_tokens":20,"total_tokens":31}}`
			usage, apiErr := OpenaiHandlerWithUsage(c, info, &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))})
			require.Nil(t, apiErr)
			require.Equal(t, 31, usage.TotalTokens)
			if mode == "edit" {
				require.Equal(t, 1., info.PriceData.OtherRatios["n"])
			} else {
				require.Nil(t, info.ImageSettlement)
				require.Equal(t, 3., info.PriceData.OtherRatios["n"])
			}
		})
	}
}
