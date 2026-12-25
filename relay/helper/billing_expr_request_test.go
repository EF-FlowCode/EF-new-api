package helper

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/pkg/billingexpr"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestResolveIncomingBillingExprRequestInput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := []byte(`{"service_tier":"fast"}`)
	for _, tc := range []struct {
		name      string
		frozen    *billingexpr.RequestInput
		readsBody bool
		wantBody  []byte
		wantRead  bool
	}{
		{name: "param expression reads the body", readsBody: true, wantBody: body, wantRead: true},
		{name: "expression without param leaves the body unread"},
		{name: "later param expression reads a body the snapshot skipped", frozen: &billingexpr.RequestInput{}, readsBody: true, wantBody: body, wantRead: true},
		{name: "frozen body is kept", frozen: &billingexpr.RequestInput{Body: []byte(`{"service_tier":"flex"}`)}, readsBody: true, wantBody: []byte(`{"service_tier":"flex"}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			t.Cleanup(func() { common.CleanupBodyStorage(ctx) })
			info := &relaycommon.RelayInfo{
				RequestHeaders:      map[string]string{"Content-Type": "application/json"},
				BillingRequestInput: tc.frozen,
			}

			input, err := ResolveIncomingBillingExprRequestInput(ctx, info, tc.readsBody)
			require.NoError(t, err)
			require.Equal(t, tc.wantBody, input.Body)
			require.Equal(t, "application/json", input.Headers["Content-Type"])
			_, bodyRead := ctx.Get(common.KeyBodyStorage)
			require.Equal(t, tc.wantRead, bodyRead,
				"the request body is read only when a param() expression needs it")
		})
	}
}

func TestBuildBillingExprRequestInputFromRequest(t *testing.T) {
	request := &dto.GeneralOpenAIRequest{
		Model:  "gemini-3.1-pro-preview",
		Stream: lo.ToPtr(true),
		Messages: []dto.Message{
			{
				Role:    "user",
				Content: "hi",
			},
		},
		MaxTokens: lo.ToPtr(uint(3000)),
	}

	input, err := BuildBillingExprRequestInputFromRequest(request, map[string]string{
		"Content-Type": "application/json",
		"X-Test":       "1",
	})
	require.NoError(t, err)
	require.Equal(t, "application/json", input.Headers["Content-Type"])
	require.Equal(t, "1", input.Headers["X-Test"])
	require.True(t, gjson.GetBytes(input.Body, "stream").Bool())
	require.Equal(t, "user", gjson.GetBytes(input.Body, "messages.0.role").String())
	require.Equal(t, float64(3000), gjson.GetBytes(input.Body, "max_tokens").Float())
}
