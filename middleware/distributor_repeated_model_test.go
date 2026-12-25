package middleware

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/i18n"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// streamedBodyStorage fails Bytes so a disk-cached body is proven to be read
// through readers only.
type streamedBodyStorage struct {
	common.BodyStorage
}

func (streamedBodyStorage) Bytes() ([]byte, error) {
	return nil, errors.New("disk body must be read through readers")
}

func fullyEscapedModelKey() string {
	backslash := string(rune(92))
	return backslash + "u006d" + backslash + "u006f" + backslash + "u0064" + backslash + "u0065" + backslash + "u006c"
}

func TestJSONModelExtractionRejectsRepeatedModelKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	large := strings.Repeat("image-data", 128<<10)
	prefix := `{"model":"model-a",`
	// The repeated key straddles the decoder's read boundary.
	acrossRead := prefix + strings.Repeat(" ", (64<<10)-len(prefix)-3) + `"` + fullyEscapedModelKey() + `":"model-b"}`
	for _, disk := range []bool{false, true} {
		name := "memory"
		if disk {
			name = "file"
		}
		t.Run(name, func(t *testing.T) {
			previous := common.GetDiskCacheConfig()
			t.Cleanup(func() { common.SetDiskCacheConfig(previous) })
			common.SetDiskCacheConfig(common.DiskCacheConfig{Enabled: disk, ThresholdMB: 0, MaxSizeMB: 64, Path: t.TempDir()})
			for _, tt := range []struct {
				name, body, model, group, wantError string
			}{
				{name: "large body", body: `{"model":"model-a","group":"g","input":"` + large + `"}`, model: "model-a", group: "g"},
				{name: "fields after payload", body: `{"input":"` + large + `","model":"model-a","group":"g"}`, model: "model-a", group: "g"},
				{name: "escaped model key", body: `{"` + fullyEscapedModelKey() + `":"model-a"}`, model: "model-a"},
				{name: "nested and quoted models", body: `{"model":"model-a","nested":[{"model":"x"},{"model":"y"}],"text":"\"model\":false","meta":{"model":"z"}}`, model: "model-a"},
				{name: "long unrelated key", body: `{"` + large + `":"x","model":"model-a"}`, model: "model-a"},
				{name: "null model", body: `{"model":null}`},
				{name: "top-level array", body: `[{"model":"a"},{"model":"b"}]`},
				{name: "duplicate model", body: `{"model":"model-a","model":"model-b"}`, wantError: errModelProvidedTwice.Error()},
				{name: "escaped duplicate", body: `{"model":"model-a","` + escapedModelKey + `":"model-b"}`, wantError: errModelProvidedTwice.Error()},
				{name: "case variant duplicate", body: `{"model":"model-a","MODEL":"model-b"}`, wantError: errModelProvidedTwice.Error()},
				{name: "duplicate after payload", body: `{"model":"model-a","input":"` + large + `","model":"model-b"}`, wantError: errModelProvidedTwice.Error()},
				{name: "duplicate key across reads", body: acrossRead, wantError: errModelProvidedTwice.Error()},
				{name: "wrong model type", body: `{"model":false}`, wantError: "field model must be a string"},
				{name: "wrong group type", body: `{"model":"model-a","group":[]}`, wantError: "field group must be a string"},
				{name: "trailing JSON", body: `{"model":"model-a"} {}`, wantError: errInvalidJSONBody.Error()},
				{name: "trailing garbage", body: `{"model":"model-a"} x`, wantError: errInvalidJSONBody.Error()},
				{name: "truncated payload", body: `{"model":"model-a","input":"` + large, wantError: errInvalidJSONBody.Error()},
			} {
				t.Run(tt.name, func(t *testing.T) {
					storage, err := common.CreateBodyStorage([]byte(tt.body))
					require.NoError(t, err)
					t.Cleanup(func() { require.NoError(t, storage.Close()) })
					require.Equal(t, disk, storage.IsDisk())
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(tt.body))
					c.Request.Header.Set("Content-Type", "application/json")
					if disk {
						c.Set(common.KeyBodyStorage, streamedBodyStorage{storage})
					} else {
						c.Set(common.KeyBodyStorage, storage)
					}

					request, err := getModelFromJSONBody(c)
					if tt.wantError != "" {
						require.EqualError(t, err, tt.wantError)
						return
					}
					require.NoError(t, err)
					assert.Equal(t, tt.model, request.Model)
					assert.Equal(t, tt.group, request.Group)
					replayed, err := io.ReadAll(c.Request.Body)
					require.NoError(t, err)
					assert.Equal(t, tt.body, string(replayed))
				})
			}
		})
	}
}

func TestDistributeRejectsRepeatedModelKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Next()
		common.CleanupBodyStorage(c)
	})
	router.Use(Distribute())
	router.POST("/v1/chat/completions", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"cheap","messages":[],"model":"expensive"}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), errModelProvidedTwice.Error())
}

func multipartModelBody(t *testing.T, fields ...[2]string) (string, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, field := range fields {
		require.NoError(t, writer.WriteField(field[0], field[1]))
	}
	part, err := writer.CreateFormFile("image", "image.png")
	require.NoError(t, err)
	_, err = part.Write([]byte("png"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return body.String(), writer.FormDataContentType()
}

// Form bodies name their model through form fields. Image edits and audio
// used to ignore a failed model read and fall back to a default model.
func TestFormModelExtractionRejectsRepeatedModelField(t *testing.T) {
	gin.SetMode(gin.TestMode)
	urlencoded := "application/x-www-form-urlencoded"
	for _, tt := range []struct {
		name, path, body, contentType, model string
		wantRepeated                         bool
	}{
		{name: "multipart single", path: "/v1/images/edits", model: "gpt-image-1"},
		{name: "multipart duplicate", path: "/v1/images/edits", wantRepeated: true},
		// Only the lower-case field names the model; "Model" is ignored.
		{name: "multipart case variant", path: "/v1/images/edits", model: "gpt-image-1"},
		{name: "audio duplicate", path: "/v1/audio/transcriptions", wantRepeated: true},
		{name: "urlencoded duplicate", path: "/v1/images/edits", body: url.Values{"model": {"a", "b"}}.Encode(), contentType: urlencoded, wantRepeated: true},
		{name: "urlencoded single", path: "/v1/images/edits", body: url.Values{"model": {"gpt-image-1"}}.Encode(), contentType: urlencoded, model: "gpt-image-1"},
		{name: "urlencoded upper-case only", path: "/v1/images/edits", body: url.Values{"Model": {"gpt-image-1"}}.Encode(), contentType: urlencoded, model: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body, contentType := tt.body, tt.contentType
			if contentType == "" {
				switch tt.name {
				case "multipart single":
					body, contentType = multipartModelBody(t, [2]string{"model", "gpt-image-1"}, [2]string{"prompt", "p"})
				case "multipart case variant":
					body, contentType = multipartModelBody(t, [2]string{"model", "gpt-image-1"}, [2]string{"Model", "gpt-image-2"})
				default:
					body, contentType = multipartModelBody(t, [2]string{"model", "gpt-image-1"}, [2]string{"model", "gpt-image-2"})
				}
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(body))
			c.Request.Header.Set("Content-Type", contentType)
			t.Cleanup(func() { common.CleanupBodyStorage(c) })

			request, _, err := getModelRequest(c)
			if tt.wantRepeated {
				require.ErrorIs(t, err, errModelProvidedTwice)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.model, request.Model)
		})
	}
}
