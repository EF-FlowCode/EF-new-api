package relay

import (
	"io"

	"eflow.local/new-api/common"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/relaykit/relayconvert/reasoning"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// eflow: new-generation Claude models (Opus 4.7 onward, every major ≥5) answer
// temperature/top_p/top_k with a 400. Chat→Claude conversion already drops
// them, but a channel with body pass-through or a confirmed native Chat
// protocol forwards the client's body as-is, so clients that send OpenAI
// defaults (the playground, Cherry Studio) always failed there. Dropping
// parameters that can only produce a 400 cannot break a request that would
// otherwise succeed, so this is the one exception to "pass-through is untouched".

var claudeSamplingFields = []string{"temperature", "top_p", "top_k"}

// claudeSamplingRejected checks both the mapped and the client-sent model: a
// pass-through body still carries the client's name, not the mapping.
func claudeSamplingRejected(info *relaycommon.RelayInfo) bool {
	if info == nil {
		return false
	}
	if info.ChannelMeta != nil && reasoning.ClaudeRejectsSampling(info.UpstreamModelName) {
		return true
	}
	return reasoning.ClaudeRejectsSampling(info.OriginModelName)
}

// stripClaudeSamplingFromBody removes the sampling fields from a pass-through
// body. It returns nil when nothing needs to change so the caller keeps the
// original storage untouched.
func stripClaudeSamplingFromBody(info *relaycommon.RelayInfo, storage common.BodyStorage) ([]byte, error) {
	if !claudeSamplingRejected(info) {
		return nil, nil
	}
	data, err := storage.Bytes()
	if err != nil {
		return nil, err
	}
	present := false
	for _, f := range claudeSamplingFields {
		if gjson.GetBytes(data, f).Exists() {
			present = true
			break
		}
	}
	if !present {
		return nil, nil
	}
	out := append([]byte(nil), data...)
	for _, f := range claudeSamplingFields {
		if out, err = sjson.DeleteBytes(out, f); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// passThroughRequestBody builds the upstream body for pass-through mode,
// dropping Claude sampling fields when the model rejects them. The returned
// closer is nil when the original storage is reused (its owner closes it).
func passThroughRequestBody(info *relaycommon.RelayInfo, storage common.BodyStorage) (io.Reader, io.Closer, error) {
	stripped, err := stripClaudeSamplingFromBody(info, storage)
	if err != nil {
		return nil, nil, err
	}
	if stripped == nil {
		return common.NewReplayableBodyReader(storage), nil, nil
	}
	body, closer, err := relaycommon.NewOutboundJSONBody(stripped)
	if err != nil {
		return nil, nil, err
	}
	return body, closer, nil
}
