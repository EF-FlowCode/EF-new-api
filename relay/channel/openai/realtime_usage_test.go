package openai

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/service"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

// realtimeTestPair 返回一对已连接的 websocket：near 交给被测代码，far 由测试扮演对端。
func realtimeTestPair(t *testing.T) (near, far *websocket.Conn) {
	t.Helper()
	accepted := make(chan *websocket.Conn, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err == nil {
			accepted <- conn
		}
	}))
	t.Cleanup(server.Close)
	far, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	require.NoError(t, err)
	near = <-accepted
	t.Cleanup(func() { _ = near.Close(); _ = far.Close() })
	return near, far
}

func runRealtime(t *testing.T, usePrice bool, frames ...string) *dto.RealtimeUsage {
	t.Helper()
	gin.SetMode(gin.TestMode)
	clientNear, clientFar := realtimeTestPair(t)
	targetNear, targetFar := realtimeTestPair(t)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/realtime", nil)
	info := &relaycommon.RelayInfo{
		UserId: 1, IsFirstRequest: true, ClientWs: clientNear, TargetWs: targetNear,
		OriginModelName: "realtime-test",
		ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "realtime-test"},
		PriceData:       types.PriceData{UsePrice: usePrice},
	}
	go func() { // 客户端只收不发
		for {
			if _, _, err := clientFar.ReadMessage(); err != nil {
				return
			}
		}
	}()
	for _, frame := range frames {
		require.NoError(t, targetFar.WriteMessage(websocket.TextMessage, []byte(frame)))
	}
	require.NoError(t, targetFar.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second)))
	apiErr, usage := OpenaiRealtimeHandler(c, info)
	require.Nil(t, apiErr)
	return usage
}

const (
	realtimeDelta    = `{"type":"response.audio_transcript.delta","delta":"hello realtime world"}`
	realtimeReported = `{"type":"response.done","response":{"usage":{"total_tokens":30,"input_tokens":20,"output_tokens":10,"input_token_details":{"text_tokens":20,"video_tokens":7},"output_token_details":{"text_tokens":10}}}}`
	realtimeNoUsage  = `{"type":"response.done","response":{}}`
)

// 中途预扣失败时该段已经累加进会话总量，收尾不得再加一次（参考上游 ecb04deef）。
func TestRealtimeFailedReserveCountsSegmentOnce(t *testing.T) {
	db := testdb.OpenMySQL8(t, &model.User{}, &model.Token{})
	oldDB, oldRedis := model.DB, common.RedisEnabled
	model.DB, common.RedisEnabled = db, false
	t.Cleanup(func() { model.DB, common.RedisEnabled = oldDB, oldRedis })

	want, _, err := service.CountTokenRealtime(&relaycommon.RelayInfo{}, dto.RealtimeEvent{Type: dto.RealtimeEventResponseAudioTranscriptionDelta, Delta: "hello realtime world"}, "realtime-test")
	require.NoError(t, err)
	require.Positive(t, want)

	// 用户不存在，PreWssConsumeQuota 必然报错。
	usage := runRealtime(t, false, realtimeDelta, realtimeReported)
	require.Equal(t, 30, usage.TotalTokens, "reported segment")
	require.Equal(t, 20, usage.InputTokenDetails.TextTokens)
	require.Equal(t, 10, usage.OutputTokenDetails.TextTokens)

	usage = runRealtime(t, false, realtimeDelta, realtimeNoUsage)
	require.Equal(t, want, usage.TotalTokens, "locally counted segment")
	require.Equal(t, want, usage.OutputTokens)
}

func TestRealtimeUsageAccumulatesSegmentsAndTail(t *testing.T) {
	tail := runRealtime(t, true, realtimeDelta)
	require.Positive(t, tail.TotalTokens)

	usage := runRealtime(t, true, realtimeDelta, realtimeReported, realtimeDelta, realtimeNoUsage, realtimeDelta)
	require.Equal(t, 30+2*tail.TotalTokens, usage.TotalTokens)
	require.Equal(t, 20, usage.InputTokens)
	require.Equal(t, 10+2*tail.OutputTokens, usage.OutputTokens)
	require.Zero(t, usage.InputTokenDetails.VideoTokens)
}

// 没有 response 字段的 response.done 走本地计数，不再空指针。
func TestRealtimeResponseDoneWithoutResponse(t *testing.T) {
	tail := runRealtime(t, true, realtimeDelta)
	usage := runRealtime(t, true, realtimeDelta, `{"type":"response.done"}`, realtimeDelta)
	require.Equal(t, 2*tail.TotalTokens, usage.TotalTokens)
}

// 客户端突然断开时上游还在推送：收尾与两个读协程并发，返回后的用量不得再变（配合 -race 运行）。
func TestRealtimeFinishIsolatedFromReaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	clientNear, clientFar := realtimeTestPair(t)
	targetNear, targetFar := realtimeTestPair(t)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/realtime", nil)
	info := &relaycommon.RelayInfo{
		IsFirstRequest: true, ClientWs: clientNear, TargetWs: targetNear, OriginModelName: "realtime-test",
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "realtime-test"},
		PriceData:   types.PriceData{UsePrice: true},
	}
	discard := func(conn *websocket.Conn) {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}
	go discard(clientFar)
	go discard(targetFar)
	upstreamDone := make(chan struct{})
	go func() {
		defer close(upstreamDone)
		for range 200 {
			for _, frame := range []string{`{"type":"session.updated","session":{"output_audio_format":"pcm16"}}`, realtimeDelta, realtimeNoUsage} {
				if targetFar.WriteMessage(websocket.TextMessage, []byte(frame)) != nil {
					return
				}
			}
		}
	}()
	go func() {
		for range 50 {
			if clientFar.WriteMessage(websocket.TextMessage, []byte(`{"type":"session.update","session":{"instructions":"be brief","tools":[{"type":"function","name":"f"}]}}`)) != nil {
				return
			}
		}
		_ = clientFar.Close()
	}()
	apiErr, usage := OpenaiRealtimeHandler(c, info)
	require.Nil(t, apiErr)
	settled, tools := *usage, info.RealtimeTools
	<-upstreamDone
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, settled, *usage)
	require.Equal(t, tools, info.RealtimeTools)
}
