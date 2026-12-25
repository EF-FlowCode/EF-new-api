package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	relayconstant "eflow.local/new-api/relay/constant"
	"eflow.local/new-api/relay/helper"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func formTestContext(t *testing.T, path, body, contentType string) *gin.Context {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", contentType)
	t.Cleanup(func() { common.CleanupBodyStorage(c) })
	return c
}

// Every reader of a form model takes the exact lower-case field, as OpenAI
// does: the distributor (billing, channel selection), image edit validation
// (PostForm.Get) and audio validation (form decoding) agree on each body.
func TestFormModelReadersAgreeOnFieldName(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tt := range []struct {
		name      string
		fields    [][2]string
		wantModel string
	}{
		{name: "lower-case", fields: [][2]string{{"model", "gpt-image-1"}}, wantModel: "gpt-image-1"},
		{name: "upper-case only", fields: [][2]string{{"Model", "gpt-image-1"}}},
		{name: "all caps only", fields: [][2]string{{"MODEL", "gpt-image-1"}}},
		{name: "lower-case next to a variant", fields: [][2]string{{"Model", "gpt-image-2"}, {"model", "gpt-image-1"}}, wantModel: "gpt-image-1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fields := append([][2]string{{"prompt", "p"}}, tt.fields...)
			body, contentType := multipartModelBody(t, fields...)

			distributed, _, err := getModelRequest(formTestContext(t, "/v1/images/edits", body, contentType))
			require.NoError(t, err)
			assert.Equal(t, tt.wantModel, distributed.Model, "distributor")

			imageRequest, err := helper.GetAndValidOpenAIImageRequest(formTestContext(t, "/v1/images/edits", body, contentType), relayconstant.RelayModeImagesEdits)
			require.NoError(t, err)
			assert.Equal(t, tt.wantModel, imageRequest.Model, "image edit validation")

			audioRequest, err := helper.GetAndValidAudioRequest(formTestContext(t, "/v1/audio/transcriptions", body, contentType), relayconstant.RelayModeAudioTranscription)
			if tt.wantModel == "" {
				require.ErrorContains(t, err, "model is required", "audio validation finds no model either")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantModel, audioRequest.Model, "audio validation")
		})
	}
}
