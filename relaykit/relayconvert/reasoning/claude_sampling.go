package reasoning

import (
	"regexp"
	"strconv"
	"strings"
)

// claudeVersionPattern pulls "<family>-<major>[-<minor>]" out of current-style
// Claude names (claude-opus-4-7, claude-sonnet-5-5-thinking, us.anthropic.claude-opus-5).
// Legacy names that put the version first (claude-3-5-sonnet) do not match.
var claudeVersionPattern = regexp.MustCompile(`claude-([a-z]+)-(\d+)(?:-(\d+))?`)

// ClaudeRejectsSampling reports whether a Claude model returns 400 for
// temperature/top_p/top_k, so the gateway must drop them instead of passing
// OpenAI-style defaults through. Decided by version rather than a model list
// so later releases are covered without code changes: every family from major
// version 5 on (Sonnet 6, new family names, ...), plus Opus 4.7 and later.
func ClaudeRejectsSampling(model string) bool {
	m := claudeVersionPattern.FindStringSubmatch(strings.ToLower(lastModelPathSegment(model)))
	if m == nil {
		return false
	}
	family := m[1]
	major, err := strconv.Atoi(m[2])
	if err != nil {
		return false
	}
	minor := 0
	// A dated snapshot suffix (claude-opus-4-20250514) is not a minor version.
	if m[3] != "" && len(m[3]) <= 2 {
		minor, _ = strconv.Atoi(m[3])
	}
	switch {
	case major >= 5:
		return true
	case major == 4:
		return family == "opus" && minor >= 7
	}
	return false
}
