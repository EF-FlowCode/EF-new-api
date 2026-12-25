package openai

import (
	"strings"

	"github.com/tidwall/gjson"
)

func nonBlankImageField(v gjson.Result) bool {
	return v.Type == gjson.String && strings.TrimSpace(v.Str) != ""
}

func hasImagePayload(event string) bool {
	return nonBlankImageField(gjson.Get(event, "url")) || nonBlankImageField(gjson.Get(event, "b64_json"))
}

// Some gateways supply a URL and the matching Base64 in separate entries.
// Follow upstream 07578faf2: take the larger count, never sum the formats.
// Missing/non-container data does not establish an empty generation.
func imageResponseCount(body []byte) (int, bool) {
	data := gjson.GetBytes(body, "data")
	if data.IsObject() {
		if nonBlankImageField(data.Get("url")) || nonBlankImageField(data.Get("b64_json")) {
			return 1, true
		}
		return 0, true
	}
	if !data.IsArray() {
		return 0, false
	}
	urls, b64s := 0, 0
	data.ForEach(func(_, item gjson.Result) bool {
		if nonBlankImageField(item.Get("url")) {
			urls++
		}
		if nonBlankImageField(item.Get("b64_json")) {
			b64s++
		}
		return true
	})
	return max(urls, b64s), true
}
