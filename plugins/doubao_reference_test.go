package plugins

import (
	"testing"

	host "eflow.local/new-api/relay/channel/task/jsplugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A single input_reference / image on /v1/videos becomes the first frame; an
// explicit image list, Ark content or a draft task takes precedence.
func TestDoubaoVideoReferenceImage(t *testing.T) {
	source, err := Source("doubao")
	require.NoError(t, err)
	h, err := host.Compile(source)
	require.NoError(t, err)

	const model = "doubao-seedance-2-0-260128"
	const url = "https://cdn.example/frame.png"
	const invalid = "input_reference or image must be a non-empty string"
	image := func(role string) map[string]any {
		item := map[string]any{"type": "image_url", "image_url": map[string]any{"url": url}}
		if role != "" {
			item["role"] = role
		}
		return item
	}
	draft := map[string]any{"type": "draft_task", "draft_task": map[string]any{"id": "draft_public"}}
	jsonBody := func(fields map[string]any) map[string]any {
		fields["prompt"] = "a cat"
		return map[string]any{"kind": "json", "value": fields}
	}
	form := func(fields map[string][]string) map[string]any {
		fields["prompt"] = []string{"a cat"}
		return map[string]any{"kind": "multipart", "fields": fields}
	}
	for _, tc := range []struct {
		name    string
		body    map[string]any
		origins []any
		want    map[string]any
		wantErr bool
	}{
		{name: "input_reference", body: jsonBody(map[string]any{"input_reference": " " + url + " "}), want: image("first_frame")},
		{name: "image", body: jsonBody(map[string]any{"image": url}), want: image("first_frame")},
		{name: "multipart image", body: form(map[string][]string{"image": {url}}), want: image("first_frame")},
		{name: "text content keeps the reference", body: jsonBody(map[string]any{"image": url, "metadata": map[string]any{"content": []any{map[string]any{"type": "text", "text": "x"}}}}), want: image("first_frame")},
		{name: "null falls back to image", body: jsonBody(map[string]any{"input_reference": nil, "image": url}), want: image("first_frame")},
		{name: "null stays text to video", body: jsonBody(map[string]any{"input_reference": nil})},
		{name: "no reference stays text to video", body: jsonBody(map[string]any{})},
		{name: "array", body: jsonBody(map[string]any{"image": []any{url}}), wantErr: true},
		{name: "object", body: jsonBody(map[string]any{"image": map[string]any{"url": url}}), wantErr: true},
		{name: "false", body: jsonBody(map[string]any{"input_reference": false}), wantErr: true},
		{name: "zero", body: jsonBody(map[string]any{"image": 0}), wantErr: true},
		{name: "empty", body: jsonBody(map[string]any{"input_reference": ""}), wantErr: true},
		{name: "blank multipart", body: form(map[string][]string{"image": {"   "}}), wantErr: true},
		{name: "image list wins", body: jsonBody(map[string]any{"input_reference": url, "image": url, "images": []any{url}}), want: image("")},
		{name: "explicit role wins", body: jsonBody(map[string]any{"image": "https://cdn.example/ignored.png", "metadata": map[string]any{"content": []any{image("last_frame")}}}), want: image("last_frame")},
		{name: "draft task wins", body: jsonBody(map[string]any{"input_reference": url, "metadata": map[string]any{"content": []any{draft}}}),
			origins: []any{map[string]any{"taskId": "draft_public", "upstreamTaskId": "cgt_upstream"}},
			want:    map[string]any{"type": "draft_task", "draft_task": map[string]any{"id": "cgt_upstream"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decoded, err := h.Protocol(t.Context(), "openai_video", "decodeRequest", map[string]any{"model": model, "body": tc.body})
			if tc.wantErr {
				require.ErrorContains(t, err, invalid, "rejected while decoding, so the client gets a 400")
				raw := map[string]any{}
				if value, ok := tc.body["value"].(map[string]any); ok {
					raw = value
				} else {
					raw["image"] = "   "
				}
				_, err = h.Invoke(t.Context(), "buildSubmitRequest", map[string]any{"model": model, "baseUrl": "https://ark.example", "requestBody": raw})
				require.ErrorContains(t, err, invalid)
				return
			}
			require.NoError(t, err)
			intent := decoded.(map[string]any)
			input := map[string]any{"model": model, "upstreamModel": model, "baseUrl": "https://ark.example", "apiKey": "k", "requestBody": intent["requestBody"]}
			if tc.origins != nil {
				input["originTasks"] = tc.origins
			}
			descriptor, err := h.Build(t.Context(), "buildSubmitRequest", input)
			require.NoError(t, err)
			action, content := "text_to_video", []any{map[string]any{"type": "text", "text": "a cat"}}
			if tc.want != nil {
				action, content = "image_to_video", append([]any{tc.want}, content...)
			}
			assert.Equal(t, action, descriptor.Action)
			assert.Equal(t, action, intent["action"])
			assert.Equal(t, content, descriptor.Body.(map[string]any)["content"])
		})
	}
}
