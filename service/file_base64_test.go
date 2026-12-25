package service

import (
	"bytes"
	stdbase64 "encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/internal/testconfig"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// base64TestPNG uses both URL-safe characters and needs padding.
func base64TestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 5, 4))
	for y := range 4 {
		for x := range 5 {
			img.SetNRGBA(x, y, color.NRGBA{R: byte(255 - x*17), G: byte(250 - y*23), B: byte(248 - (x+y)*19), A: 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	encoded := stdbase64.URLEncoding.EncodeToString(buf.Bytes())
	require.Contains(t, encoded, "-")
	require.Contains(t, encoded, "_")
	require.True(t, strings.HasSuffix(encoded, "="))
	return buf.Bytes()
}

func fileTestContext() *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	return c
}

func TestBase64VariantsAreNormalized(t *testing.T) {
	raw := base64TestPNG(t)
	standard := stdbase64.StdEncoding.EncodeToString(raw)
	urlSafe := stdbase64.URLEncoding.EncodeToString(raw)
	for name, data := range map[string]string{
		"standard":           standard,
		"standard unpadded":  stdbase64.RawStdEncoding.EncodeToString(raw),
		"url-safe":           urlSafe,
		"url-safe unpadded":  stdbase64.RawURLEncoding.EncodeToString(raw),
		"wrapped lines":      standard[:64] + "\r\n" + standard[64:] + "\n",
		"data url, trimmed":  "  data:image/png;base64, " + urlSafe + "\n",
		"data url, unpadded": "data:image/png;base64," + stdbase64.RawURLEncoding.EncodeToString(raw),
	} {
		t.Run(name, func(t *testing.T) {
			c, source := fileTestContext(), types.NewBase64FileSource(data, "image/png")
			config, format, err := GetImageConfig(c, source)
			require.NoError(t, err)
			require.Equal(t, []any{5, 4, "png"}, []any{config.Width, config.Height, format})
			normalized, mimeType, err := GetBase64Data(c, source)
			require.NoError(t, err)
			require.Equal(t, "image/png", mimeType)
			require.Equal(t, standard, normalized)

			config, format, clean, err := DecodeBase64ImageData(data)
			require.NoError(t, err)
			require.Equal(t, []any{5, 4, "png", standard}, []any{config.Width, config.Height, format, clean})
			mimeType, clean, err = DecodeBase64FileData(data)
			require.NoError(t, err)
			require.Equal(t, []string{"image/png", standard}, []string{mimeType, clean})
		})
	}
}

func TestBase64VariantsReachConvertedRequests(t *testing.T) {
	raw := base64TestPNG(t)
	standard := stdbase64.StdEncoding.EncodeToString(raw)
	for name, convert := range base64Conversions() {
		t.Run(name, func(t *testing.T) {
			converted, err := convert("data:image/png;base64," + stdbase64.RawURLEncoding.EncodeToString(raw))
			require.NoError(t, err)
			body, err := common.Marshal(converted)
			require.NoError(t, err)
			require.Contains(t, string(body), `"`+standard+`"`)
		})
	}
}

// base64Conversions sends one image through every request conversion that
// inlines media.
func base64Conversions() map[string]func(url string) (any, error) {
	info := func() *relaycommon.RelayInfo {
		return &relaycommon.RelayInfo{OriginModelName: "m", ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "m"}}
	}
	chat := func(url string) *dto.GeneralOpenAIRequest {
		return &dto.GeneralOpenAIRequest{Model: "m", Messages: []dto.Message{{Role: "user", Content: []any{
			map[string]any{"type": "image_url", "image_url": map[string]any{"url": url}},
		}}}}
	}
	responses := func(url string) *dto.OpenAIResponsesRequest {
		return &dto.OpenAIResponsesRequest{Model: "m", Input: fmt.Appendf(nil, `[{"role":"user","content":[{"type":"input_image","image_url":%q}]}]`, url)}
	}
	return map[string]func(url string) (any, error){
		"chat to claude": func(url string) (any, error) {
			return ConvertOpenAIRequestToClaude(fileTestContext(), info(), chat(url))
		},
		"chat to gemini": func(url string) (any, error) {
			return ConvertOpenAIRequestToGemini(fileTestContext(), info(), chat(url))
		},
		"markdown to gemini": func(url string) (any, error) {
			return ConvertOpenAIRequestToGemini(fileTestContext(), info(), &dto.GeneralOpenAIRequest{Model: "m", Messages: []dto.Message{{Role: "user", Content: []any{
				map[string]any{"type": "text", "text": "![image](" + url + ")"},
			}}}})
		},
		"responses to claude": func(url string) (any, error) {
			return ConvertOpenAIResponsesRequestToClaude(fileTestContext(), info(), responses(url))
		},
		"responses to gemini": func(url string) (any, error) {
			return ConvertOpenAIResponsesRequestToGemini(fileTestContext(), info(), responses(url))
		},
	}
}

func estimateImageTokens(t *testing.T, source types.FileSource, fileType types.FileType) error {
	t.Helper()
	oldCount, oldMedia, oldNotStream := constant.CountToken, constant.GetMediaToken, constant.GetMediaTokenNotStream
	constant.CountToken, constant.GetMediaToken, constant.GetMediaTokenNotStream = true, true, true
	t.Cleanup(func() {
		constant.CountToken, constant.GetMediaToken, constant.GetMediaTokenNotStream = oldCount, oldMedia, oldNotStream
	})
	c := fileTestContext()
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "gpt-4o")
	_, err := EstimateRequestToken(c, &types.TokenCountMeta{Files: []*types.FileMeta{{FileType: fileType, Source: source}}},
		&relaycommon.RelayInfo{RelayFormat: types.RelayFormatOpenAI})
	return err
}

func requireStatus(t *testing.T, err error, status int) {
	t.Helper()
	require.Error(t, err)
	apiErr := types.NewError(err, types.ErrorCodeConvertRequestFailed)
	require.Equal(t, status, apiErr.StatusCode, err.Error())
	require.Equal(t, status == http.StatusBadRequest, apiErr.IsSkipRetry())
}

func TestInvalidInlineMediaIsBadRequest(t *testing.T) {
	corrupt := strings.Repeat("A", 75) + "!" + strings.Repeat("A", 20)
	notImage := stdbase64.StdEncoding.EncodeToString([]byte("not a valid image payload"))

	_, _, err := GetBase64Data(fileTestContext(), types.NewBase64FileSource(corrupt, "image/png"))
	requireStatus(t, err, http.StatusBadRequest)
	var offset stdbase64.CorruptInputError
	require.True(t, errors.As(err, &offset))
	require.EqualValues(t, 75, offset)

	for _, data := range []string{"", corrupt, notImage} {
		_, _, _, err = DecodeBase64ImageData(data)
		requireStatus(t, err, http.StatusBadRequest)
	}
	for _, data := range []string{corrupt, notImage} {
		requireStatus(t, estimateImageTokens(t, types.NewBase64FileSource(data, "image/png"), types.FileTypeImage), http.StatusBadRequest)
	}
	requireStatus(t, estimateImageTokens(t, types.NewBase64FileSource(corrupt, ""), ""), http.StatusBadRequest)
	for name, convert := range base64Conversions() {
		t.Run(name, func(t *testing.T) {
			_, err := convert("data:image/png;base64," + corrupt)
			requireStatus(t, err, http.StatusBadRequest)
		})
	}
}

// A download that fails or returns something else is not the client's payload.
func TestRemoteMediaFailureIsNotBadRequest(t *testing.T) {
	useDownloadTestServerAccess(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/html.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("<html>busy</html>"))
		case "/octet":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("<html>busy</html>"))
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer upstream.Close()

	_, _, err := GetBase64Data(fileTestContext(), types.NewURLFileSource(upstream.URL+"/missing"))
	require.ErrorContains(t, err, "status code: 502")
	requireStatus(t, err, http.StatusInternalServerError)
	_, _, err = GetImageConfig(fileTestContext(), types.NewURLFileSource(upstream.URL+"/html.png"))
	require.ErrorContains(t, err, "failed to decode image config")
	requireStatus(t, err, http.StatusInternalServerError)
	_, _, err = GetImageFromUrl(upstream.URL + "/octet")
	requireStatus(t, err, http.StatusInternalServerError)
	requireStatus(t, estimateImageTokens(t, types.NewURLFileSource(upstream.URL+"/missing"), ""), http.StatusInternalServerError)
	for _, name := range []string{"chat to claude", "chat to gemini", "responses to claude", "responses to gemini"} {
		_, err := base64Conversions()[name](upstream.URL + "/missing")
		requireStatus(t, err, http.StatusInternalServerError)
	}
}

// useDownloadTestServerAccess lets the shared download client reach httptest.
func useDownloadTestServerAccess(t *testing.T) {
	t.Helper()
	testconfig.Set(t, "fetch_setting", map[string]string{"enable_ssrf_protection": "false"})
	oldClient, oldProtected := httpClient, ssrfProtectedHTTPClient
	t.Cleanup(func() { httpClient, ssrfProtectedHTTPClient = oldClient, oldProtected })
	InitHttpClient()
	oldLimit := constant.MaxFileDownloadMB
	t.Cleanup(func() { constant.MaxFileDownloadMB = oldLimit })
	constant.MaxFileDownloadMB = 1
}
