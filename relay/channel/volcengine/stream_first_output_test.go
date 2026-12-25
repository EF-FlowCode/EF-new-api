package volcengine

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// eflow 自加（参照上游 b69778632）：火山 TTS websocket 流原来不记首字，现在在第一段非空音频记录；
// 前端结果帧等非音频帧不算。
func TestVolcengineTTSWebSocket_FirstResponseAtFirstAudio(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
		send := func(msgType MsgType, flag MsgTypeFlagBits, seq int32, payload []byte) {
			msg, _ := NewMessage(msgType, flag)
			msg.Sequence = seq
			msg.Payload = payload
			frame, _ := msg.Marshal()
			_ = conn.WriteMessage(websocket.BinaryMessage, frame)
		}
		send(MsgTypeFrontEndResultServer, MsgTypeFlagNoSeq, 0, []byte(`{"phonemes":[]}`))
		time.Sleep(80 * time.Millisecond)
		send(MsgTypeAudioOnlyServer, MsgTypeFlagPositiveSeq, 1, []byte("audio-1"))
		send(MsgTypeAudioOnlyServer, MsgTypeFlagNegativeSeq, -2, []byte("audio-2"))
	}))
	defer server.Close()

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/audio/speech", nil)
	info := relaycommon.GenRelayInfoOpenAIAudio(c, &dto.AudioRequest{Model: "tts"})
	info.IsStream = true
	info.ChannelMeta = &relaycommon.ChannelMeta{ApiKey: "app|token", UpstreamModelName: "tts"}
	require.True(t, info.IsFirstResponsePending())

	usage, apiErr := handleTTSWebSocketResponse(c, "ws"+strings.TrimPrefix(server.URL, "http"), VolcengineTTSRequest{}, info, "mp3")
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.Equal(t, "audio-1audio-2", recorder.Body.String())
	assert.True(t, info.HasSendResponse())
	assert.GreaterOrEqual(t, info.FirstResponseTime.Sub(info.StartTime), 70*time.Millisecond)
}
