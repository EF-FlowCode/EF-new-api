package relay

import (
	"testing"

	"eflow.local/new-api/relay/channel/deepseek"
	"eflow.local/new-api/relay/channel/openai"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestFinalizeResponsesRequestRunsChannelHook(t *testing.T) {
	const body = `{"model":"deepseek-flash","vendor_extension":"kept","input":[{"type":"function_call","call_id":"c1","name":"lookup","arguments":"{}"}]}`
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelBaseUrl: "https://API.DEEPSEEK.COM:443/v1"}}

	out, err := finalizeResponsesRequest(&deepseek.Adaptor{}, info, []byte(body))
	require.NoError(t, err)
	assert.Equal(t, "reasoning", gjson.GetBytes(out, "input.0.type").String())
	assert.Equal(t, " ", gjson.GetBytes(out, "input.0.content.0.text").String())
	assert.Equal(t, "function_call", gjson.GetBytes(out, "input.1.type").String())
	assert.Equal(t, "kept", gjson.GetBytes(out, "vendor_extension").String())

	// Adaptors without the hook keep the body byte-for-byte.
	out, err = finalizeResponsesRequest(&openai.Adaptor{}, info, []byte(body))
	require.NoError(t, err)
	assert.Equal(t, body, string(out))
}
