package relay

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	relaycommon "eflow.local/new-api/relay/common"
	relayconstant "eflow.local/new-api/relay/constant"
	"eflow.local/new-api/relay/helper"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadOutboundImageQuantity(t *testing.T) {
	escapedN := string(rune(92)) + "u006e"
	for _, tt := range []struct {
		name, body string
		want       uint
		wantErr    string
	}{
		{name: "missing", body: `{"model":"m","prompt":"p"}`, want: 1},
		{name: "explicit", body: `{"model":"m","n":3}`, want: 3},
		{name: "zero keeps one", body: `{"n":0}`, want: 1},
		{name: "null keeps one", body: `{"n":null}`, want: 1},
		{name: "escaped key", body: `{"` + escapedN + `":2}`, want: 2},
		{name: "nested n is not the quantity", body: `{"parameters":{"n":4},"n":1}`, want: 1},
		{name: "upper-case key is ignored by the upstream", body: `{"N":4}`, want: 1},
		{name: "after a large payload", body: `{"image":"` + strings.Repeat("A", 1<<20) + `","n":2}`, want: 2},
		{name: "duplicate", body: `{"n":1,"n":4}`, wantErr: "n must be provided once"},
		{name: "escaped duplicate", body: `{"n":4,"` + escapedN + `":1}`, wantErr: "n must be provided once"},
		{name: "case variant", body: `{"n":4,"N":1}`, wantErr: "n must be provided once"},
		{name: "string", body: `{"n":"2"}`, wantErr: "n must be an integer"},
		{name: "fraction", body: `{"n":2.5}`, wantErr: "n must be an integer"},
		{name: "not an object", body: `[{"n":1}]`, wantErr: "JSON object"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := readOutboundImageQuantity(strings.NewReader(tt.body))
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// The billed count comes from request validation, the outbound count from the
// pass-through body; both run on the same bytes here, in memory and from a
// disk-cached body larger than the 1 MB threshold.
func TestPassThroughImageQuantityMatchesBilledCount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	payload := strings.Repeat("A", (1<<20)+1024)
	for _, disk := range []bool{false, true} {
		name := "memory"
		if disk {
			name = "file"
		}
		t.Run(name, func(t *testing.T) {
			previous := common.GetDiskCacheConfig()
			t.Cleanup(func() { common.SetDiskCacheConfig(previous) })
			common.SetDiskCacheConfig(common.DiskCacheConfig{Enabled: disk, ThresholdMB: 1, MaxSizeMB: 64, Path: t.TempDir()})
			for _, tt := range []struct {
				name, body  string
				channelType int
				wantErr     string
			}{
				{name: "matching n", body: `{"model":"gpt-image-1","prompt":"p","n":2}`},
				{name: "default n", body: `{"model":"gpt-image-1","prompt":"p"}`},
				// Validation keeps the last key: billed 1, an upstream reading the
				// first would make 4.
				{name: "repeated n", body: `{"model":"gpt-image-1","prompt":"p","n":4,"n":1}`, wantErr: "n must be provided once"},
				// encoding/json reads "N" as n: billed 4, the upstream makes 1.
				{name: "upper-case n", body: `{"model":"gpt-image-1","prompt":"p","N":4}`, wantErr: "the upstream would receive n=1 but 4 image(s) are billed"},
				// The larger Ali parameters.n is reserved (84fad3e53); a non-Ali
				// upstream only reads the top-level n.
				{name: "Ali parameters on another channel", body: `{"model":"wanx","prompt":"p","n":1,"parameters":{"n":4}}`, wantErr: "the upstream would receive n=1 but 4 image(s) are billed"},
				{name: "Ali channel settles on the reported count", body: `{"model":"wanx","prompt":"p","n":1,"parameters":{"n":4}}`, channelType: constant.ChannelTypeAli},
			} {
				t.Run(tt.name, func(t *testing.T) {
					body := strings.Replace(tt.body, `"prompt":"p"`, `"prompt":"p","image":"`+payload+`"`, 1)
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", strings.NewReader(body))
					c.Request.Header.Set("Content-Type", "application/json")
					t.Cleanup(func() { common.CleanupBodyStorage(c) })
					common.SetContextKey(c, constant.ContextKeyChannelType, tt.channelType)

					request, err := helper.GetAndValidOpenAIImageRequest(c, relayconstant.RelayModeImagesGenerations)
					require.NoError(t, err)
					storage, err := common.GetBodyStorage(c)
					require.NoError(t, err)
					require.Equal(t, disk, storage.IsDisk())
					info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: tt.channelType}}
					billed := uint(1)
					if request.N != nil {
						billed = *request.N
					}

					err = checkPassThroughImageQuantity(c, info, storage, billed)
					if tt.wantErr != "" {
						require.Error(t, err)
						assert.Contains(t, err.Error(), tt.wantErr)
						return
					}
					require.NoError(t, err)
				})
			}
		})
	}
}

func TestPassThroughImageEditRejectsRepeatedNField(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tt := range []struct {
		name    string
		values  []string
		wantErr bool
	}{
		{name: "single", values: []string{"2"}},
		{name: "repeated", values: []string{"1", "4"}, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			require.NoError(t, writer.WriteField("model", "gpt-image-1"))
			for _, value := range tt.values {
				require.NoError(t, writer.WriteField("n", value))
			}
			part, err := writer.CreateFormFile("image", "image.png")
			require.NoError(t, err)
			_, err = part.Write([]byte("png"))
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", bytes.NewReader(body.Bytes()))
			c.Request.Header.Set("Content-Type", writer.FormDataContentType())
			t.Cleanup(func() { common.CleanupBodyStorage(c) })
			storage, err := common.GetBodyStorage(c)
			require.NoError(t, err)
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeOpenAI}}

			err = checkPassThroughImageQuantity(c, info, storage, 1)
			if tt.wantErr {
				require.ErrorContains(t, err, "n must be provided once")
				return
			}
			require.NoError(t, err)
		})
	}
}
