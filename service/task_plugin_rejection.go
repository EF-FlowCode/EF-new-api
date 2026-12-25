package service

import (
	"strings"
	"unicode/utf8"

	"eflow.local/new-api/common"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
)

// eflow: statuses that, together with a structured error body and no task
// identity, mean the provider refused the submission before accepting it.
// 500, 502, 504, 408, 409 and gateway/CDN codes stay ambiguous: they can be
// produced after the provider already accepted the request.
var pluginRejectionStatuses = map[int]bool{
	400: true, 401: true, 402: true, 403: true, 404: true, 405: true,
	413: true, 415: true, 422: true, 429: true,
	501: true, 503: true,
}

// Messages that hint at a lost response rather than a refusal.
var pluginAmbiguousHints = []string{"timeout", "timed out", "deadline", "context canceled", "connection reset", "eof"}

const pluginRejectionReasonLimit = 300

const pluginCDNChallengeReason = "upstream CDN challenge blocked the request before it reached the provider"

// PluginCDNChallenge reports a Cloudflare challenge page ("cf-mitigated:
// challenge"). The CDN serves it instead of forwarding the request, so the
// provider never saw the submission. Its body is HTML, not a structured error,
// but the outcome is just as definite as an explicit refusal (eflow).
func PluginCDNChallenge(response host.Response) bool {
	if !pluginRejectionStatuses[response.Status] {
		return false
	}
	for k, v := range response.Headers {
		if strings.EqualFold(k, "Cf-Mitigated") && strings.EqualFold(strings.TrimSpace(v), "challenge") {
			return true
		}
	}
	return false
}

// PluginSubmitRejection classifies a saved non-2xx submit response. It returns
// a user-safe reason and true only for an explicit, structured refusal that
// carries no upstream task identity, or a CDN challenge page. Everything else
// stays SUBMIT_UNKNOWN.
func PluginSubmitRejection(response host.Response) (string, bool) {
	if !pluginRejectionStatuses[response.Status] {
		return "", false
	}
	if PluginCDNChallenge(response) {
		return pluginCDNChallengeReason, true
	}
	body, ok := response.Body.(map[string]any)
	if !ok || pluginBodyHasTaskIdentity(body) {
		return "", false
	}
	message := pluginStructuredErrorMessage(body)
	if message == "" {
		return "", false
	}
	lower := strings.ToLower(message)
	for _, hint := range pluginAmbiguousHints {
		if strings.Contains(lower, hint) {
			return "", false
		}
	}
	return SafePluginRejectionReason(message), true
}

// pluginStructuredErrorMessage accepts {"error":{"message":...}},
// {"error":"..."} and {"code":...,"message":...}; anything else is not a
// structured error.
func pluginStructuredErrorMessage(body map[string]any) string {
	switch e := body["error"].(type) {
	case map[string]any:
		if m, ok := e["message"].(string); ok {
			return strings.TrimSpace(m)
		}
		return ""
	case string:
		return strings.TrimSpace(e)
	}
	m, ok := body["message"].(string)
	if !ok {
		return ""
	}
	switch code := body["code"].(type) {
	case string:
		if strings.TrimSpace(code) == "" {
			return ""
		}
	case float64:
		if code == 0 {
			return ""
		}
	default:
		return ""
	}
	return strings.TrimSpace(m)
}

func pluginBodyHasTaskIdentity(body map[string]any) bool {
	if pluginHasIdentityKey(body) {
		return true
	}
	for _, key := range []string{"data", "output", "result", "task"} {
		if nested, ok := body[key].(map[string]any); ok && pluginHasIdentityKey(nested) {
			return true
		}
	}
	return false
}

func pluginHasIdentityKey(m map[string]any) bool {
	for _, key := range []string{"id", "task_id", "taskId", "taskID"} {
		switch v := m[key].(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				return true
			}
		case float64:
			return true
		}
	}
	return false
}

// SafePluginRejectionReason masks URLs, domains and IPs and bounds the length
// before a provider message reaches a client, a task or a log.
func SafePluginRejectionReason(message string) string {
	message = strings.Join(strings.Fields(common.MaskSensitiveInfo(message)), " ")
	if utf8.RuneCountInString(message) > pluginRejectionReasonLimit {
		runes := []rune(message)
		message = string(runes[:pluginRejectionReasonLimit]) + "…"
	}
	return message
}
