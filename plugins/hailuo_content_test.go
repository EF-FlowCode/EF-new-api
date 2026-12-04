package plugins

import (
	"net/http"
	"net/http/httptest"
	"testing"

	host "eflow.local/new-api/relay/channel/task/jsplugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// MiniMax serves v1 videos only through the signed download_url of
// /v1/files/retrieve; that link is signed for GET, so HEAD clients get GET too,
// and it is fetched without the channel key.
func TestHailuoArtifactContentFollowsRetrieveLink(t *testing.T) {
	const signedURL = "https://bucket.oss-cn-wulanchabu.aliyuncs.com/video.mp4?Expires=1&OSSAccessKeyId=key&Signature=sig"
	retrieveBodies := map[string]string{
		"file/with space": `{"file":{"file_id":1,"download_url":"` + signedURL + `"},"base_resp":{"status_code":0,"status_msg":"success"}}`,
		"login":           `{"base_resp":{"status_code":1004,"status_msg":"login fail"}}`,
		"missing":         `{"file":{"file_id":3},"base_resp":{"status_code":0,"status_msg":"success"}}`,
		"html":            `<html>gateway error</html>`,
	}
	var retrieved []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/v1/files/retrieve", r.URL.Path)
		assert.Equal(t, "Bearer test-ak", r.Header.Get("Authorization"))
		retrieved = append(retrieved, r.URL.Query().Get("file_id"))
		_, _ = w.Write([]byte(retrieveBodies[r.URL.Query().Get("file_id")]))
	}))
	defer upstream.Close()
	source, err := Source("hailuo")
	require.NoError(t, err)
	h, err := host.Compile(source)
	require.NoError(t, err)
	require.Equal(t, "1.1.4", h.Identity().Version)
	executor := host.Executor{Client: upstream.Client(), ValidateURL: func(string) error { return nil }}

	for _, tc := range []struct {
		fileID  string
		wantErr string
	}{
		{fileID: "file/with space"},
		{fileID: "login", wantErr: "MiniMax file retrieve failed: login fail"},
		{fileID: "missing", wantErr: "artifact_not_found"},
		{fileID: "html", wantErr: "MiniMax file retrieve returned an unexpected response: HTTP 200"},
	} {
		t.Run(tc.fileID, func(t *testing.T) {
			task := map[string]any{"status": "SUCCESS", "data": map[string]any{"file_id": tc.fileID}}
			artifacts, err := h.Invoke(t.Context(), "listArtifacts", task)
			require.NoError(t, err)
			assert.Equal(t, []any{map[string]any{"key": "video", "type": "video", "mimeType": "video/mp4"}}, artifacts)

			input := map[string]any{"baseUrl": upstream.URL, "apiKey": "test-ak", "artifactKey": "video", "data": task["data"], "clientRequest": map[string]any{"method": "HEAD"}}
			descriptor, err := h.Build(executor.WithHookFetch(t.Context(), h, upstream.URL), "buildContentRequest", input)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, host.Descriptor{URL: signedURL, Method: http.MethodGet, Credentialless: true}, descriptor)
		})
	}
	assert.Equal(t, []string{"file/with space", "login", "missing", "html"}, retrieved)

	// MiniMax-H3 tasks keep their direct content URL and need no lookup, so
	// they work without a fetching context.
	h3 := map[string]any{"baseUrl": upstream.URL, "apiKey": "test-ak", "artifactKey": "video", "clientRequest": map[string]any{"method": "GET"},
		"data": map[string]any{"task": map[string]any{"content": map[string]any{"url": "https://cdn.example/h3.mp4"}}}}
	descriptor, err := h.Build(t.Context(), "buildContentRequest", h3)
	require.NoError(t, err)
	assert.Equal(t, host.Descriptor{URL: "https://cdn.example/h3.mp4", Method: http.MethodGet, Credentialless: true}, descriptor)
	assert.Len(t, retrieved, 4)
}
