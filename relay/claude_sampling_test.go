package relay

import (
	"encoding/json"
	"io"
	"testing"

	"eflow.local/new-api/common"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/stretchr/testify/require"
)

func samplingInfo(origin, upstream string) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		OriginModelName: origin,
		ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: upstream},
	}
}

func readPassThrough(t *testing.T, info *relaycommon.RelayInfo, body string) (map[string]any, bool) {
	t.Helper()
	storage, err := common.CreateBodyStorage([]byte(body))
	require.NoError(t, err)
	defer storage.Close()
	r, closer, err := passThroughRequestBody(info, storage)
	require.NoError(t, err)
	if closer != nil {
		defer closer.Close()
	}
	raw, err := io.ReadAll(r)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out))
	return out, closer != nil
}

func TestPassThroughDropsSamplingForNewClaude(t *testing.T) {
	body := `{"model":"claude-opus-5-5","stream":true,"temperature":0.7,"top_p":1,"top_k":40,"frequency_penalty":0,"messages":[{"role":"user","content":"hi"}]}`
	out, replaced := readPassThrough(t, samplingInfo("claude-opus-5-5", "claude-opus-5-5"), body)
	require.True(t, replaced)
	require.NotContains(t, out, "temperature")
	require.NotContains(t, out, "top_p")
	require.NotContains(t, out, "top_k")
	require.Equal(t, "claude-opus-5-5", out["model"])
	require.Equal(t, true, out["stream"])
	require.Contains(t, out, "frequency_penalty")
	require.Len(t, out["messages"], 1)
}

func TestPassThroughKeepsBodyForOlderClaudeAndOtherModels(t *testing.T) {
	for _, model := range []string{"claude-sonnet-4-6", "gpt-5.5", "qwen-plus"} {
		out, replaced := readPassThrough(t, samplingInfo(model, model), `{"model":"`+model+`","temperature":0.7,"top_p":1}`)
		require.False(t, replaced, model)
		require.Equal(t, 0.7, out["temperature"], model)
	}
}

func TestPassThroughReusesStorageWhenNoSamplingFields(t *testing.T) {
	_, replaced := readPassThrough(t, samplingInfo("claude-opus-5-5", "claude-opus-5-5"), `{"model":"claude-opus-5-5","max_tokens":1024}`)
	require.False(t, replaced)
}

func TestPassThroughUsesClientModelWhenMappingDiffers(t *testing.T) {
	// 透传请求体带的是客户端模型名；映射后的名字只要有一个是新一代 Claude 就去掉
	out, replaced := readPassThrough(t, samplingInfo("my-claude-alias", "claude-sonnet-5-5"), `{"model":"my-claude-alias","temperature":0.2}`)
	require.True(t, replaced)
	require.NotContains(t, out, "temperature")
	out, replaced = readPassThrough(t, samplingInfo("claude-opus-5-5", "upstream-alias"), `{"model":"claude-opus-5-5","temperature":0.2}`)
	require.True(t, replaced)
	require.NotContains(t, out, "temperature")
}

func TestPassThroughOriginalStorageStillReplayable(t *testing.T) {
	// 换渠道重试会重新读同一个 BodyStorage，剥离不能改动原始内容
	body := `{"model":"claude-opus-5-5","temperature":0.7}`
	storage, err := common.CreateBodyStorage([]byte(body))
	require.NoError(t, err)
	defer storage.Close()
	_, closer, err := passThroughRequestBody(samplingInfo("claude-opus-5-5", "claude-opus-5-5"), storage)
	require.NoError(t, err)
	require.NotNil(t, closer)
	closer.Close()
	again, err := storage.Bytes()
	require.NoError(t, err)
	require.JSONEq(t, body, string(again))
}

func TestClaudeSamplingRejectedNilSafe(t *testing.T) {
	require.False(t, claudeSamplingRejected(nil))
	require.True(t, claudeSamplingRejected(&relaycommon.RelayInfo{OriginModelName: "claude-opus-5-5"}))
	require.False(t, claudeSamplingRejected(&relaycommon.RelayInfo{OriginModelName: "claude-opus-4-6"}))
}
