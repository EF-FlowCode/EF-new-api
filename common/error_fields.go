package common

import (
	"encoding/json"
	"strings"

	"eflow.local/new-api/relaykit/relayconvert/kitutil"
	"github.com/tidwall/gjson"
)

func PublicErrorText(message string) string { return kitutil.PublicErrorText(message) }

// PublicErrorFieldsJSON protects diagnostic fields in stored records. Keep
// other fields byte-for-byte, including configured URLs and large integers.
func PublicErrorFieldsJSON(raw string) string {
	if raw == "" {
		return raw
	}
	if !json.Valid(StringToByteSlice(raw)) {
		if PublicErrorText(raw) != raw {
			return "{}"
		}
		return raw
	}

	var out strings.Builder
	last := 0
	replace := func(value gjson.Result, replacement string) {
		out.WriteString(raw[last:value.Index])
		out.WriteString(replacement)
		last = value.Index + len(value.Raw)
	}
	var visit func(gjson.Result, bool)
	visit = func(value gjson.Result, diagnostic bool) {
		switch value.Type {
		case gjson.JSON:
			value.ForEach(func(key, child gjson.Result) bool {
				switch strings.ToLower(key.Str) {
				case "error", "errors", "error_code", "error_type", "end_error", "plugin_errors", "database_error", "error_message", "errormessage", "error_details", "diagnostic",
					"last_error", "lasterror", "error_description", "reason", "fail_reason", "failreason",
					"status_reason", "reject_reason", "message", "detail", "description", "content_parts", "message_params", "message_key", "upstream_error_code", "upstream_error_type":
					visit(child, true)
				case "api_key", "apikey", "api-key", "authorization", "x-api-key", "access_token", "refresh_token", "password", "client_secret", "secret_key", "token":
					replace(child, `"[redacted]"`)
				case "address", "host", "hostname", "ip", "port", "url", "endpoint":
					// A transport error can be the object itself, with the
					// connection coordinates alongside its message.
					message := value.Get("message").Str
					if diagnostic || PublicErrorText(message) != message {
						replace(child, "null")
					}
				case "result":
					// Task APIs also use result for a successful asset URL.
					if child.Type == gjson.String && !strings.HasPrefix(child.Str, "http://") && !strings.HasPrefix(child.Str, "https://") && !strings.HasPrefix(child.Str, "data:") {
						visit(child, true)
					} else {
						visit(child, diagnostic)
					}
				default:
					visit(child, diagnostic)
				}
				return true
			})
		case gjson.String:
			if diagnostic {
				if public := PublicErrorText(value.Str); public != value.Str {
					quoted, _ := json.Marshal(public)
					replace(value, string(quoted))
				}
			}
		}
	}
	root := gjson.Parse(raw)
	visit(root, root.Type == gjson.String)
	if last == 0 {
		return raw
	}
	out.WriteString(raw[last:])
	return out.String()
}
