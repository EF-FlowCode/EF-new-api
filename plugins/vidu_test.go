package plugins

import (
	"testing"

	host "eflow.local/new-api/relay/channel/task/jsplugin"
	"github.com/stretchr/testify/require"
)

// The model, duration and resolution Vidu receives must be the billed values;
// metadata still carries the other Vidu fields.
func TestViduMetadataCannotReplaceBilledFields(t *testing.T) {
	source, err := Source("vidu")
	require.NoError(t, err)
	h, err := host.Compile(source)
	require.NoError(t, err)
	input := map[string]any{
		"upstreamModel": "vidu2.0", "baseUrl": "https://api.vidu.com", "apiKey": "key",
		"requestBody": map[string]any{
			"prompt": "a cat",
			"metadata": map[string]any{
				"model": "viduq2", "duration": 8, "resolution": "1080p", "seed": 7, "bgm": true,
			},
		},
	}
	d, err := h.Build(t.Context(), "buildSubmitRequest", input)
	require.NoError(t, err)
	body, ok := d.Body.(map[string]any)
	require.True(t, ok)
	require.Equal(t, "vidu2.0", body["model"])
	require.EqualValues(t, 4, body["duration"])
	require.Equal(t, "1080p", body["resolution"])
	require.EqualValues(t, 7, body["seed"], "other metadata fields still reach Vidu")
	require.Equal(t, true, body["bgm"])

	facts, err := h.Usage(t.Context(), "vidu2.0", "extractUsage", input)
	require.NoError(t, err)
	require.EqualValues(t, body["duration"], facts["duration"])
	require.Equal(t, body["resolution"], facts["resolution"])
}
