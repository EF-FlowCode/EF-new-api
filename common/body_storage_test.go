package common

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// useBodyCache switches the request body cache for one test. With disk set,
// bodies of at least thresholdMB go to a cache file; otherwise they stay in
// memory.
func useBodyCache(t *testing.T, disk bool, thresholdMB int) {
	t.Helper()
	previous := GetDiskCacheConfig()
	t.Cleanup(func() { SetDiskCacheConfig(previous) })
	SetDiskCacheConfig(DiskCacheConfig{Enabled: disk, ThresholdMB: thresholdMB, MaxSizeMB: 64, Path: t.TempDir()})
}

func storageModeName(disk bool) string {
	if disk {
		return "file"
	}
	return "memory"
}

// The payload is larger than the 1 MB disk cache threshold, so in file mode
// it is stored the way a large production request is.
func TestReplayableBodiesOverOneStorageKeepOwnCursors(t *testing.T) {
	payload := []byte(`{"model":"test-model","input":"` + strings.Repeat("x", (1<<20)+4<<10) + `"}`)
	for _, disk := range []bool{false, true} {
		t.Run(storageModeName(disk), func(t *testing.T) {
			useBodyCache(t, disk, 1)
			storage, err := CreateBodyStorage(payload)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, storage.Close()) })
			require.Equal(t, disk, storage.IsDisk())

			// The transport may still be writing attempt 1 when the retry loop
			// seeks the shared cursor and attempt 2 forwards the same body.
			first, err := http.NewRequest(http.MethodPost, "https://example.com", NewReplayableBodyReader(storage))
			require.NoError(t, err)
			head := make([]byte, len(payload)/2)
			_, err = io.ReadFull(first.Body, head)
			require.NoError(t, err)
			_, err = storage.Seek(0, io.SeekStart)
			require.NoError(t, err)
			secondBody := NewReplayableBodyReader(storage)
			second, err := http.NewRequest(http.MethodPost, "https://example.com", secondBody)
			require.NoError(t, err)
			sent, err := io.ReadAll(second.Body)
			require.NoError(t, err)
			assert.Equal(t, payload, sent)
			rest, err := io.ReadAll(first.Body)
			require.NoError(t, err)
			assert.Equal(t, payload, append(head, rest...))

			// Closing request bodies, as net/http does, keeps the storage for
			// GetBody replays and later attempts.
			require.NoError(t, first.Body.Close())
			require.NoError(t, second.Body.Close())
			_, err = first.Body.Read(make([]byte, 1))
			assert.ErrorIs(t, err, http.ErrBodyReadAfterClose)
			replay, err := secondBody.NewReader()
			require.NoError(t, err)
			replayed, err := io.ReadAll(replay)
			require.NoError(t, err)
			require.NoError(t, replay.Close())
			assert.Equal(t, payload, replayed)
			again, err := io.ReadAll(NewReplayableBodyReader(storage))
			require.NoError(t, err)
			assert.Equal(t, payload, again)

			require.NoError(t, storage.Close())
			_, err = io.ReadAll(NewReplayableBodyReader(storage))
			assert.ErrorIs(t, err, ErrStorageClosed)
		})
	}
}

func TestReplayableBodyAfterEOFStaysAtEOF(t *testing.T) {
	useBodyCache(t, false, 1)
	storage, err := CreateBodyStorage([]byte(`{"a":1}`))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, storage.Close()) })
	body := NewReplayableBodyReader(storage)
	all, err := io.ReadAll(body)
	require.NoError(t, err)
	require.Equal(t, `{"a":1}`, string(all))
	// A GetBodyStorage call rewinds the shared cursor; this body must not
	// start sending the payload a second time.
	_, err = storage.Seek(0, io.SeekStart)
	require.NoError(t, err)
	n, err := body.Read(make([]byte, 8))
	assert.Zero(t, n)
	assert.ErrorIs(t, err, io.EOF)
}

func TestMemoryStorageBytesHasNoSpareCapacity(t *testing.T) {
	useBodyCache(t, false, 1)
	data := make([]byte, 4, 64)
	copy(data, "abcd")
	storage, err := CreateBodyStorage(data)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, storage.Close()) })
	first, err := storage.Bytes()
	require.NoError(t, err)
	second, err := storage.Bytes()
	require.NoError(t, err)
	require.Equal(t, len(first), cap(first))
	a := append(first, 'x')
	b := append(second, 'y')
	assert.Equal(t, "abcdx", string(a))
	assert.Equal(t, "abcdy", string(b))
	again, err := storage.Bytes()
	require.NoError(t, err)
	assert.Equal(t, "abcd", string(again))
}

// The file is larger than the 1 MB disk cache threshold, so in file mode the
// upload is parsed from the cache file instead of being read back into memory.
func TestMultipartBodyStorageReplaysFilesAndFields(t *testing.T) {
	previousLimit := constant.MaxFileDownloadMB
	t.Cleanup(func() { constant.MaxFileDownloadMB = previousLimit })
	constant.MaxFileDownloadMB = 1
	fileContents := bytes.Repeat([]byte("image"), 300000)
	var payload bytes.Buffer
	writer := multipart.NewWriter(&payload)
	require.NoError(t, writer.WriteField("tag", "one"))
	require.NoError(t, writer.WriteField("tag", "two"))
	part, err := writer.CreateFormFile("image", "image.png")
	require.NoError(t, err)
	_, err = part.Write(fileContents)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	for _, disk := range []bool{false, true} {
		t.Run(storageModeName(disk), func(t *testing.T) {
			useBodyCache(t, disk, 1)
			storage, err := CreateBodyStorage(payload.Bytes())
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, storage.Close()) })
			require.Equal(t, disk, storage.IsDisk())
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", bytes.NewReader(payload.Bytes()))
			c.Request.Header.Set("Content-Type", writer.FormDataContentType())
			c.Set(KeyBodyStorage, storage)
			form, err := ParseMultipartFormReusable(c)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, form.RemoveAll()) })
			assert.Equal(t, []string{"one", "two"}, form.Value["tag"])
			require.Len(t, form.File["image"], 1)
			file, err := form.File["image"][0].Open()
			require.NoError(t, err)
			actual, err := io.ReadAll(file)
			require.NoError(t, err)
			require.NoError(t, file.Close())
			assert.Equal(t, fileContents, actual)
			// Upstream rebuilding may have replaced the multipart boundary.
			c.Request.Header.Set("Content-Type", "multipart/form-data; boundary=outbound")
			var fields map[string]any
			require.NoError(t, UnmarshalBodyReusable(c, &fields))
			assert.Equal(t, map[string]any{"tag": []any{"one", "two"}}, fields)
			replay, err := io.ReadAll(c.Request.Body)
			require.NoError(t, err)
			assert.Equal(t, payload.Bytes(), replay)
		})
	}
}

func TestReusableJSONBodyRequiresOneCompleteValue(t *testing.T) {
	for _, contentType := range []string{"application/json", "multipart/form-data"} {
		for _, disk := range []bool{false, true} {
			for _, suffix := range []string{" \n\t", " {}", " null", " garbage"} {
				t.Run(contentType+"/"+storageModeName(disk)+"/"+suffix, func(t *testing.T) {
					useBodyCache(t, disk, 1)
					body := `{"ignored":"` + strings.Repeat("a", (1<<20)+256<<10) + `","n":0}` + suffix
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/body", strings.NewReader(body))
					c.Request.Header.Set("Content-Type", contentType)
					t.Cleanup(func() { CleanupBodyStorage(c) })
					var decoded struct {
						N *uint `json:"n"`
					}
					err := UnmarshalBodyReusable(c, &decoded)
					storage, storageErr := GetBodyStorage(c)
					require.NoError(t, storageErr)
					require.Equal(t, disk, storage.IsDisk())
					if strings.TrimSpace(suffix) != "" {
						require.Error(t, err)
						return
					}
					require.NoError(t, err)
					require.NotNil(t, decoded.N)
					assert.Zero(t, *decoded.N)
					replay, err := io.ReadAll(c.Request.Body)
					require.NoError(t, err)
					assert.Equal(t, body, string(replay))
				})
			}
		}
	}
}
