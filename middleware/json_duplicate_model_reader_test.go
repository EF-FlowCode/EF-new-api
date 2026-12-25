package middleware

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/tidwall/gjson"
)

// escapedModelKey spells model with its "e" as a JSON unicode escape. The
// backslash is built from its code point so the escape survives any tooling
// that rewrites source text.
var escapedModelKey = "mod" + string(rune(92)) + "u0065l"

// Records how the two JSON readers on the relay path resolve a repeated
// top-level model key. The distributor reads the model with gjson (billing,
// channel selection); request validation and conversion decode the body with
// encoding/json, and pass-through channels forward the raw body. Any body for
// which they disagree must be rejected before routing.
func TestJSONReadersDisagreeOnRepeatedModelKey(t *testing.T) {
	type decoded struct {
		Model string `json:"model"`
	}
	for _, tc := range []struct {
		name      string
		body      string
		gjsonWant string
		jsonWant  string
	}{
		{name: "plain duplicate", body: `{"model":"cheap","model":"expensive"}`, gjsonWant: "cheap", jsonWant: "expensive"},
		{name: "escaped duplicate", body: `{"model":"cheap","` + escapedModelKey + `":"expensive"}`, gjsonWant: "cheap", jsonWant: "expensive"},
		{name: "escaped first", body: `{"` + escapedModelKey + `":"cheap","model":"expensive"}`, gjsonWant: "cheap", jsonWant: "expensive"},
		{name: "case variant", body: `{"model":"cheap","Model":"expensive"}`, gjsonWant: "cheap", jsonWant: "expensive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.gjsonWant, gjson.GetManyBytes([]byte(tc.body), "model", "group")[0].String(), "gjson keeps the first matching key")
			var got decoded
			assert.NoError(t, json.Unmarshal([]byte(tc.body), &got))
			assert.Equal(t, tc.jsonWant, got.Model, "encoding/json keeps the last key, matched case-insensitively")
		})
	}
}
