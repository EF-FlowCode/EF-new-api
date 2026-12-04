package plugins

import (
	"strings"
	"testing"

	host "eflow.local/new-api/relay/channel/task/jsplugin"
	"github.com/stretchr/testify/require"
)

func TestKlingPluginAuthorization(t *testing.T) {
	source, err := Source("kling")
	require.NoError(t, err)
	h, err := host.Compile(source)
	require.NoError(t, err)
	build := func(apiKey string) (string, error) {
		d, err := h.Build(t.Context(), "buildSubmitRequest", map[string]any{
			"upstreamModel": "kling-v1", "baseUrl": "https://api.klingai.com", "apiKey": apiKey,
			"requestBody": map[string]any{"prompt": "a cat"},
		})
		if err != nil {
			return "", err
		}
		return d.Headers["Authorization"], nil
	}

	auth, err := build("  single-key  ")
	require.NoError(t, err)
	require.Equal(t, "Bearer single-key", auth, "a single API key is sent as-is")

	auth, err = build("sk-relay")
	require.NoError(t, err)
	require.Equal(t, "Bearer sk-relay", auth)

	auth, err = build("access|secret")
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(auth, "Bearer ey"), "an accessKey|secretKey pair is signed into a JWT")

	for _, key := range []string{"", "   ", "a|b|c"} {
		_, err = build(key)
		require.Error(t, err, key)
	}
}

// The model, mode and duration Kling receives must be the billed values:
// metadata (the whole body on native routes) cannot swap them after pricing.
func TestKlingMetadataCannotReplaceBilledFields(t *testing.T) {
	source, err := Source("kling")
	require.NoError(t, err)
	h, err := host.Compile(source)
	require.NoError(t, err)
	submit := func(requestBody map[string]any) (map[string]any, map[string]any, error) {
		input := map[string]any{"upstreamModel": "kling-v1", "baseUrl": "https://api.klingai.com", "apiKey": "single-key", "requestBody": requestBody}
		d, err := h.Build(t.Context(), "buildSubmitRequest", input)
		if err != nil {
			return nil, nil, err
		}
		facts, err := h.Usage(t.Context(), "kling-v1", "extractUsage", input)
		if err != nil {
			return nil, nil, err
		}
		body, ok := d.Body.(map[string]any)
		require.True(t, ok)
		return body, facts, nil
	}

	body, facts, err := submit(map[string]any{
		"prompt": "a cat", "duration": 5, "mode": "std",
		"metadata": map[string]any{"model_name": "kling-v2-master", "model": "kling-v2-master", "duration": "10", "mode": "pro", "cfg_scale": 0.8},
	})
	require.NoError(t, err)
	require.Equal(t, "kling-v1", body["model_name"])
	require.Equal(t, "kling-v1", body["model"])
	require.Equal(t, "std", body["mode"])
	require.Equal(t, "10", body["duration"], "metadata.duration is the duration sent")
	require.EqualValues(t, 0.8, body["cfg_scale"], "other metadata fields still reach Kling")
	require.InDelta(t, 0.2*10, facts["units"], 1e-9, "billed units follow the sent model, mode and duration")

	body, facts, err = submit(map[string]any{"prompt": "a cat"})
	require.NoError(t, err)
	require.Equal(t, "5", body["duration"])
	require.InDelta(t, 0.2*5, facts["units"], 1e-9)

	for _, duration := range []any{0, -1, 2.5, "abc", 3601} {
		_, _, err = submit(map[string]any{"prompt": "a cat", "metadata": map[string]any{"duration": duration}})
		require.Error(t, err, duration)
	}
}

// A host-protocol size maps to the nearest Kling text-to-video aspect ratio.
func TestKlingSizeMapsToNearestAspectRatio(t *testing.T) {
	source, err := Source("kling")
	require.NoError(t, err)
	h, err := host.Compile(source)
	require.NoError(t, err)
	build := func(action string, requestBody map[string]any) (map[string]any, error) {
		d, err := h.Build(t.Context(), "buildSubmitRequest", map[string]any{
			"upstreamModel": "kling-v1", "baseUrl": "https://api.klingai.com", "apiKey": "single-key", "action": action, "requestBody": requestBody,
		})
		if err != nil {
			return nil, err
		}
		return d.Body.(map[string]any), nil
	}
	for size, want := range map[string]string{
		"1280x720": "16:9", "1792x1024": "16:9", "720x1280": "9:16", "1024x1792": "9:16", "720x720": "1:1", "1024x1024": "1:1", "1100x1000": "1:1",
	} {
		body, err := build("text_to_video", map[string]any{"prompt": "a cat", "size": size})
		require.NoError(t, err, size)
		require.Equal(t, want, body["aspect_ratio"], size)
	}

	body, err := build("text_to_video", map[string]any{"prompt": "a cat"})
	require.NoError(t, err)
	require.NotContains(t, body, "aspect_ratio", "without a size Kling uses its default")

	body, err = build("image_to_video", map[string]any{"prompt": "a cat", "image": "https://example.com/a.png", "size": "1280x720"})
	require.NoError(t, err)
	require.NotContains(t, body, "aspect_ratio", "image-to-video follows the image")

	body, err = build("text_to_video", map[string]any{"prompt": "a cat", "size": "1280x720", "metadata": map[string]any{"aspect_ratio": "9:16"}})
	require.NoError(t, err)
	require.Equal(t, "9:16", body["aspect_ratio"], "an explicit vendor aspect ratio still wins")

	_, err = build("text_to_video", map[string]any{"prompt": "a cat", "size": "wide"})
	require.Error(t, err)
}
